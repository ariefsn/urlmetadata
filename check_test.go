package urlmetadata

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "update golden files")

func findingIDs(r *CheckReport) map[string]Severity {
	out := map[string]Severity{}
	for _, f := range r.Findings {
		out[f.ID] = f.Severity
	}
	return out
}

func goodMeta(t *testing.T) *UrlMetadata {
	t.Helper()
	b, err := os.ReadFile("testdata/full.html")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseHTML(bytes.NewReader(b), mustURL(t, "https://shop.example.com/"))
	if err != nil {
		t.Fatal(err)
	}
	m.URL = "https://shop.example.com/"
	m.StatusCode = 200
	m.Warnings = nil // the fixture's invalid JSON-LD block is tested separately
	return m
}

func TestCheckGoodPageHasFewFindings(t *testing.T) {
	r := Check(goodMeta(t))
	ids := findingIDs(r)
	for id, sev := range ids {
		if sev != SeverityInfo {
			t.Errorf("unexpected %s finding %s", sev, id)
		}
	}
	if r.Score < 90 {
		t.Errorf("score = %d, findings = %v", r.Score, ids)
	}
	if r.Summary.Passed == 0 || r.Summary.Skipped == 0 {
		t.Errorf("summary = %+v skipped=%v", r.Summary, r.Skipped)
	}
	if r.Facts.BestIcon != "https://shop.example.com/icon.svg" || r.Facts.TitleLength != 29 {
		t.Errorf("facts = %+v", r.Facts)
	}
}

func TestCheckEmptyPage(t *testing.T) {
	m := &UrlMetadata{URL: "http://e.com/", StatusCode: 404, Favicon: "http://e.com/favicon.ico"}
	r := m.Check()
	ids := findingIDs(r)
	for _, id := range []string{
		"title.missing", "description.missing", "lang.missing", "viewport.missing", "https.missing",
		"status.not_200", "canonical.missing", "og.title.missing", "og.image.missing", "twitter.card.missing",
		"twitter.image.missing", "icon.missing", "icon.apple_touch.missing", "icon.large.missing",
		"manifest.missing", "theme_color.missing", "jsonld.missing",
	} {
		if _, ok := ids[id]; !ok {
			t.Errorf("missing finding %s", id)
		}
	}
	if r.Score >= 50 {
		t.Errorf("score = %d", r.Score)
	}
	if r.Findings[0].Severity != SeverityError || r.Findings[len(r.Findings)-1].Severity != SeverityInfo {
		t.Error("findings must be sorted by severity")
	}
	for _, f := range r.Findings {
		if f.Category == "" || f.Message == "" || f.Recommendation == "" {
			t.Errorf("incomplete finding %+v", f)
		}
	}
}

func TestCheckRules(t *testing.T) {
	long := strings.Repeat("a", 70)
	tests := []struct {
		name   string
		mutate func(m *UrlMetadata)
		want   string
		sev    Severity
	}{
		{"title short", func(m *UrlMetadata) { m.Title = "Hi" }, "title.too_short", SeverityWarning},
		{"title long", func(m *UrlMetadata) { m.Title = long }, "title.too_long", SeverityWarning},
		{"desc short", func(m *UrlMetadata) { m.Description = "short" }, "description.too_short", SeverityWarning},
		{"desc long", func(m *UrlMetadata) { m.Description = strings.Repeat("d", 200) }, "description.too_long", SeverityWarning},
		{"same", func(m *UrlMetadata) { m.Description = m.Title }, "title.same_as_description", SeverityInfo},
		{"viewport", func(m *UrlMetadata) { m.ViewPort = "width=1024" }, "viewport.not_responsive", SeverityWarning},
		{"charset", func(m *UrlMetadata) { m.Charset = "windows-1252" }, "charset.not_utf8", SeverityInfo},
		{"canonical host", func(m *UrlMetadata) { m.Canonical = "https://other.com/" }, "canonical.other_host", SeverityWarning},
		{"noindex", func(m *UrlMetadata) { m.Robots = "noindex" }, "robots.noindex", SeverityError},
		{"x-robots none", func(m *UrlMetadata) { m.XRobotsTag = "none" }, "robots.noindex", SeverityError},
		{"nofollow", func(m *UrlMetadata) { m.Robots = "index, nofollow" }, "robots.nofollow", SeverityWarning},
		{"meta refresh", func(m *UrlMetadata) { m.MetaRefresh = "https://shop.example.com/x" }, "meta_refresh.present", SeverityWarning},
		{"og desc", func(m *UrlMetadata) { m.OpenGraph.Description = "" }, "og.description.missing", SeverityWarning},
		{"og url", func(m *UrlMetadata) { m.OpenGraph.Url = "" }, "og.url.missing", SeverityInfo},
		{"og type", func(m *UrlMetadata) { m.OpenGraph.Type = "" }, "og.type.missing", SeverityInfo},
		{"og site", func(m *UrlMetadata) { m.OpenGraph.SiteName = "" }, "og.site_name.missing", SeverityInfo},
		{"og alt", func(m *UrlMetadata) { m.OpenGraph.ImageAlt = "" }, "og.image.alt.missing", SeverityInfo},
		{"og relative", func(m *UrlMetadata) { m.OpenGraph.Image = "/og.jpg" }, "og.image.relative", SeverityWarning},
		{"og url mismatch", func(m *UrlMetadata) { m.OpenGraph.Url = "https://shop.example.com/other" }, "og.url.mismatch_canonical", SeverityInfo},
		{"twitter card", func(m *UrlMetadata) { m.Twitter.Card = "big" }, "twitter.card.invalid", SeverityWarning},
		{"jsonld invalid", func(m *UrlMetadata) { m.Warnings = []string{"invalid JSON-LD block ignored"} }, "jsonld.invalid", SeverityWarning},
		{"jsonld no org", func(m *UrlMetadata) { m.Organization = UrlMetadataOrganization{} }, "jsonld.organization.missing", SeverityInfo},
		{"hreflang self", func(m *UrlMetadata) {
			m.Alternates = []UrlMetadataAlternate{{Hreflang: "id", Href: "https://shop.example.com/id/"}}
		}, "hreflang.self_missing", SeverityWarning},
		{"hreflang x-default", func(m *UrlMetadata) {
			m.Alternates = []UrlMetadataAlternate{{Hreflang: "en", Href: "https://shop.example.com"}}
		}, "hreflang.x_default_missing", SeverityInfo},
		{"og probe broken", func(m *UrlMetadata) {
			m.ImageInfo = &UrlMetadataImageInfo{Url: m.OpenGraph.Image, Error: "HTTP 404"}
		}, "og.image.unreachable", SeverityError},
		{"og probe small", func(m *UrlMetadata) {
			m.ImageInfo = &UrlMetadataImageInfo{Url: m.OpenGraph.Image, OK: true, Width: 600, Height: 315}
		}, "og.image.too_small", SeverityWarning},
		{"og probe heavy", func(m *UrlMetadata) {
			m.ImageInfo = &UrlMetadataImageInfo{Url: m.OpenGraph.Image, OK: true, Size: 3 << 20}
		}, "og.image.too_large", SeverityWarning},
		{"og probe slow", func(m *UrlMetadata) {
			m.ImageInfo = &UrlMetadataImageInfo{Url: m.OpenGraph.Image, OK: true, TotalMs: 2500}
		}, "og.image.slow", SeverityInfo},
		{"icon broken", func(m *UrlMetadata) { m.IconInfo = &UrlMetadataImageInfo{Url: "x", Error: "boom"} }, "icon.unreachable", SeverityError},
		{"icon slow", func(m *UrlMetadata) { m.IconInfo = &UrlMetadataImageInfo{Url: "x", OK: true, TotalMs: 5000} }, "icon.slow", SeverityInfo},
		{"ttfb warn", func(m *UrlMetadata) { m.Network = &UrlMetadataNetwork{Timing: NetworkTiming{TTFB: 1000}} }, "perf.ttfb.slow", SeverityWarning},
		{"ttfb error", func(m *UrlMetadata) { m.Network = &UrlMetadataNetwork{Timing: NetworkTiming{TTFB: 2500}} }, "perf.ttfb.slow", SeverityError},
		{"total", func(m *UrlMetadata) {
			m.Network = &UrlMetadataNetwork{Timing: NetworkTiming{Total: 4000, Download: 3500}, Slowest: "download"}
		}, "perf.total.slow", SeverityWarning},
		{"one redirect", func(m *UrlMetadata) {
			m.Network = &UrlMetadataNetwork{Redirects: []NetworkHop{{URL: "http://shop.example.com/", Status: 301}}}
		}, "perf.redirects.chain", SeverityInfo},
		{"redirect chain", func(m *UrlMetadata) {
			m.Network = &UrlMetadataNetwork{Redirects: []NetworkHop{{URL: "http://a", Status: 301}, {URL: "https://a", Status: 301}}}
		}, "perf.redirects.chain", SeverityWarning},
		{"http no https redirect", func(m *UrlMetadata) {
			f := false
			m.Network = &UrlMetadataNetwork{HTTPRedirectsToHTTPS: &f}
		}, "perf.http_to_https.missing", SeverityWarning},
		{"uncompressed", func(m *UrlMetadata) {
			m.Network = &UrlMetadataNetwork{Response: NetworkResponse{BytesRead: 50000}}
		}, "perf.compression.missing", SeverityWarning},
		{"html large", func(m *UrlMetadata) {
			m.Network = &UrlMetadataNetwork{Response: NetworkResponse{ContentLength: 900 << 10, ContentEncoding: "gzip"}}
		}, "perf.html.too_large", SeverityWarning},
		{"truncated", func(m *UrlMetadata) { m.Network = &UrlMetadataNetwork{}; m.Truncated = true }, "perf.html.too_large", SeverityWarning},
		{"http1", func(m *UrlMetadata) {
			m.Network = &UrlMetadataNetwork{Protocol: "HTTP/1.1", TLS: &NetworkTLS{Version: "TLS 1.3"}, Response: NetworkResponse{HSTS: "max-age=1"}}
		}, "perf.http2.missing", SeverityInfo},
		{"old tls", func(m *UrlMetadata) {
			m.Network = &UrlMetadataNetwork{Protocol: "HTTP/2.0", TLS: &NetworkTLS{Version: "TLS 1.0"}}
		}, "perf.tls.outdated", SeverityError},
		{"cert soon", func(m *UrlMetadata) {
			m.Network = &UrlMetadataNetwork{TLS: &NetworkTLS{Version: "TLS 1.3", CertNotAfter: time.Now().Add(240 * time.Hour), DaysUntilExpiry: 10}}
		}, "perf.cert.expiring", SeverityWarning},
		{"cert now", func(m *UrlMetadata) {
			m.Network = &UrlMetadataNetwork{TLS: &NetworkTLS{Version: "TLS 1.3", CertNotAfter: time.Now().Add(24 * time.Hour), DaysUntilExpiry: 1}}
		}, "perf.cert.expiring", SeverityError},
		{"hsts", func(m *UrlMetadata) { m.Network = &UrlMetadataNetwork{TLS: &NetworkTLS{Version: "TLS 1.3"}} }, "perf.hsts.missing", SeverityInfo},
		{"cache", func(m *UrlMetadata) { m.Network = &UrlMetadataNetwork{} }, "perf.cache.missing", SeverityInfo},
		{"asset broken", func(m *UrlMetadata) { m.Assets = []AssetInfo{{URL: "/x.js", Status: 404}} }, "perf.asset.broken", SeverityError},
		{"render blocking", func(m *UrlMetadata) {
			for i := 0; i < 6; i++ {
				m.Assets = append(m.Assets, AssetInfo{RenderBlocking: true, Status: 200, CacheControl: "max-age=1"})
			}
		}, "perf.render_blocking.too_many", SeverityWarning},
		{"third party", func(m *UrlMetadata) {
			for i := 0; i < 4; i++ {
				m.Assets = append(m.Assets, AssetInfo{ThirdParty: true, Status: 200, CacheControl: "max-age=1"})
			}
		}, "perf.third_party.too_many", SeverityInfo},
		{"asset slow", func(m *UrlMetadata) {
			m.Assets = []AssetInfo{{URL: "/a.css", Status: 200, TotalMs: 1500, CacheControl: "x"}}
		}, "perf.asset.slow", SeverityWarning},
		{"asset uncompressed", func(m *UrlMetadata) {
			m.Assets = []AssetInfo{{URL: "/a.css", Status: 200, Size: 9000, CacheControl: "x"}}
		}, "perf.asset.uncompressed", SeverityInfo},
		{"asset no cache", func(m *UrlMetadata) { m.Assets = []AssetInfo{{URL: "/a.css", Status: 200}} }, "perf.asset.no_cache", SeverityInfo},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := goodMeta(t)
			tc.mutate(m)
			ids := findingIDs(Check(m))
			sev, ok := ids[tc.want]
			if !ok {
				t.Fatalf("finding %s not reported; got %v", tc.want, ids)
			}
			if sev != tc.sev {
				t.Errorf("severity = %s, want %s", sev, tc.sev)
			}
		})
	}
}

func TestCheckPassingNetwork(t *testing.T) {
	m := goodMeta(t)
	tr := true
	m.Network = &UrlMetadataNetwork{
		Timing:               NetworkTiming{TTFB: 100, Total: 300},
		Protocol:             "HTTP/2.0",
		TLS:                  &NetworkTLS{Version: "TLS 1.3", CertNotAfter: time.Now().Add(90 * 24 * time.Hour), DaysUntilExpiry: 90},
		Response:             NetworkResponse{ContentEncoding: "br", CacheControl: "max-age=60", HSTS: "max-age=31536000", BytesRead: 20000},
		HTTPRedirectsToHTTPS: &tr,
	}
	m.Assets = []AssetInfo{{URL: "https://shop.example.com/app.css", Kind: "stylesheet", RenderBlocking: true, Status: 200, Encoding: "br", CacheControl: "max-age=1", Size: 5000, TotalMs: 40}}
	m.ImageInfo = &UrlMetadataImageInfo{Url: m.OpenGraph.Image, OK: true, Width: 1200, Height: 630, Size: 100000, TotalMs: 50}
	m.IconInfo = &UrlMetadataImageInfo{Url: "https://shop.example.com/icon.svg", OK: true, TotalMs: 20}
	r := Check(m)
	for _, f := range r.Findings {
		if strings.HasPrefix(f.ID, "perf.") || strings.HasPrefix(f.ID, "og.image") || strings.HasPrefix(f.ID, "icon.") {
			t.Errorf("unexpected %s", f.ID)
		}
	}
	if len(r.Skipped) != 1 || r.Skipped[0] != "hreflang" { // no alternates on this page
		t.Errorf("skipped = %v", r.Skipped)
	}
	n := r.Facts.Network
	if n == nil || n.RenderBlocking != 1 || *n.CertDaysLeft != 90 || len(n.SlowestAssets) != 1 {
		t.Errorf("network facts = %+v", n)
	}
}

func TestCheckOptions(t *testing.T) {
	m := &UrlMetadata{}
	r := Check(m, CheckOptions{Disable: []string{"title", "og.image.missing", "perf", ""}})
	ids := findingIDs(r)
	for id := range ids {
		if strings.HasPrefix(id, "title.") || id == "og.image.missing" {
			t.Errorf("%s should be disabled", id)
		}
	}
	if _, ok := ids["og.title.missing"]; !ok {
		t.Error("og.title.missing should remain")
	}

	g := goodMeta(t)
	g.Title = strings.Repeat("x", 65)
	if _, ok := findingIDs(Check(g, CheckOptions{Thresholds: CheckThresholds{TitleMax: 70}}))["title.too_long"]; ok {
		t.Error("custom threshold ignored")
	}
}

func TestCheckScoreWithNoRules(t *testing.T) {
	var all []string
	for _, r := range rules {
		all = append(all, r.id)
	}
	r := Check(&UrlMetadata{}, CheckOptions{Disable: all})
	if r.Score != 100 || len(r.Findings) != 0 {
		t.Errorf("score=%d findings=%d", r.Score, len(r.Findings))
	}
}

func TestCheckGolden(t *testing.T) {
	m := goodMeta(t)
	m.Title = "Shop"
	m.OpenGraph.ImageAlt = ""
	m.Network = &UrlMetadataNetwork{
		Timing:    NetworkTiming{DNS: 12, Connect: 30, TLS: 45, TTFB: 950, Download: 20, Redirect: 120, Total: 1177},
		Slowest:   "ttfb",
		Redirects: []NetworkHop{{URL: "http://shop.example.com/", Status: 301, Location: "https://shop.example.com/", TotalMs: 120}},
		Protocol:  "HTTP/1.1",
		Response:  NetworkResponse{BytesRead: 40000, ContentLength: -1},
	}
	got, err := Check(m).JSON()
	if err != nil {
		t.Fatal(err)
	}
	const path = "testdata/check_golden.json"
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -run TestCheckGolden -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("golden mismatch; run go test -run TestCheckGolden -update\n%s", got)
	}
	var v map[string]any
	if err := json.Unmarshal(got, &v); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"score", "summary", "findings", "facts"} {
		if _, ok := v[k]; !ok {
			t.Errorf("missing key %s", k)
		}
	}
}
