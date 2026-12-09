package urlmetadata

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testOpts() UrlMetadataParseOptions {
	return UrlMetadataParseOptions{Client: SafeClient(WithAllowPrivate()), AllowIP: true}
}

func pngBytes(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.White)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func writeHTML(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, body)
}

func TestParseBasic(t *testing.T) {
	var gotUA, gotLang string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotLang = r.Header.Get("User-Agent"), r.Header.Get("Accept-Language")
		w.Header().Set("Last-Modified", "Mon, 01 Jan 2026 00:00:00 GMT")
		w.Header().Add("X-Robots-Tag", "noarchive")
		writeHTML(w, `<html lang="en"><head><title>Hi</title><link rel="icon" href="/i.png"></head><body>x</body></html>`)
	}))
	defer srv.Close()

	opt := testOpts()
	opt.AcceptLanguage = "id"
	m, err := Parse(srv.URL, opt)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "Hi")
	eq(t, m.URL, srv.URL+"/")
	eq(t, m.Icons[0].Href, srv.URL+"/i.png")
	eq(t, m.LastModified, "Mon, 01 Jan 2026 00:00:00 GMT")
	eq(t, m.XRobotsTag, "noarchive")
	eq(t, m.Body, "")
	if m.StatusCode != 200 || !strings.HasPrefix(m.ContentType, "text/html") {
		t.Errorf("status=%d ct=%q", m.StatusCode, m.ContentType)
	}
	if !strings.HasPrefix(gotUA, "urlmetadata/"+Version) {
		t.Errorf("UA = %q", gotUA)
	}
	eq(t, gotLang, "id")
	if m.Network == nil || m.Network.Timing.Total <= 0 || m.Network.Protocol != "HTTP/1.1" {
		t.Errorf("network = %+v", m.Network)
	}
}

func TestParseBodyOptionKeepsMetadata(t *testing.T) {
	doc := "<head><title>T</title>\r\n<meta name=description content=d></head>"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeHTML(w, doc) }))
	defer srv.Close()
	opt := testOpts()
	opt.Body = true
	m, err := Parse(srv.URL, opt)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "T")
	eq(t, m.Description, "d")
	eq(t, m.Body, doc) // \r\n is kept as is
}

func TestParseErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/404":
			http.NotFound(w, r)
		case "/pdf":
			w.Header().Set("Content-Type", "application/pdf")
			fmt.Fprint(w, "%PDF-1.4")
		case "/bad-ct":
			w.Header().Set("Content-Type", "text/html; ===")
			fmt.Fprint(w, "<title>x</title>")
		case "/sniff":
			w.Header()["Content-Type"] = nil
			fmt.Fprint(w, "<!DOCTYPE html><title>Sniffed</title>")
		case "/badgzip":
			w.Header().Set("Content-Encoding", "gzip")
			fmt.Fprint(w, "not gzip")
		}
	}))
	defer srv.Close()

	_, err := Parse(srv.URL+"/404", testOpts())
	var se *StatusError
	if !errors.Is(err, ErrStatus) || !errors.As(err, &se) || se.Code != 404 || se.Network == nil {
		t.Errorf("404: err = %v", err)
	}
	if !strings.Contains(err.Error(), "404 Not Found") {
		t.Errorf("message = %q", err)
	}

	if _, err := Parse(srv.URL+"/pdf", testOpts()); !errors.Is(err, ErrNotHTML) {
		t.Errorf("pdf: err = %v", err)
	}
	if _, err := Parse(srv.URL+"/bad-ct", testOpts()); !errors.Is(err, ErrNotHTML) {
		t.Errorf("bad content type: err = %v", err)
	}
	if _, err := Parse(srv.URL+"/badgzip", testOpts()); err == nil {
		t.Error("bad gzip: want error")
	}
	m, err := Parse(srv.URL+"/sniff", testOpts())
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "Sniffed")

	if _, err := Parse("ftp://x", testOpts()); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("ftp: err = %v", err)
	}
	if _, err := Parse(""); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("empty: err = %v", err)
	}
}

func TestParseDefaultClientBlocksLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeHTML(w, "<title>x</title>") }))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":")+1:]

	_, err := Parse(srv.URL, UrlMetadataParseOptions{AllowIP: true})
	if !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("ip: err = %v", err)
	}
	_, err = Parse("http://localhost:" + port + "/")
	if !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("localhost: err = %v", err)
	}
}

func TestParseTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, "<head><title>Big</title></head>"+strings.Repeat("x", 5000))
	}))
	defer srv.Close()
	opt := testOpts()
	opt.MaxBytes = 100
	opt.Body = true
	m, err := Parse(srv.URL, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Truncated || len(m.Body) != 100 || len(m.Warnings) != 1 {
		t.Errorf("truncated=%v body=%d warnings=%v", m.Truncated, len(m.Body), m.Warnings)
	}
	eq(t, m.Title, "Big")
}

func TestParseRedirectAndGzip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			http.Redirect(w, r, "/docs/", http.StatusMovedPermanently)
		case "/docs/":
			if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				t.Error("gzip not requested")
			}
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			fmt.Fprint(gz, `<head><title>Docs</title><link rel="icon" href="i.png"></head>`+strings.Repeat(" ", 2000))
			gz.Close()
		}
	}))
	defer srv.Close()
	m, err := Parse(srv.URL, testOpts())
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "Docs")
	eq(t, m.URL, srv.URL+"/docs/")
	eq(t, m.Icons[0].Href, srv.URL+"/docs/i.png")
	n := m.Network
	if len(n.Redirects) != 1 || n.Redirects[0].Status != 301 || n.Redirects[0].Location != "/docs/" {
		t.Errorf("redirects = %+v", n.Redirects)
	}
	eq(t, n.Response.ContentEncoding, "gzip")
	if n.Response.BytesRead < 2000 {
		t.Errorf("bytes read = %d", n.Response.BytesRead)
	}
}

func TestParseRetries(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeHTML(w, "<title>ok</title>")
	}))
	defer srv.Close()

	if _, err := Parse(srv.URL, testOpts()); !errors.Is(err, ErrStatus) {
		t.Fatalf("no retries: err = %v", err)
	}
	opt := testOpts()
	opt.Retries = 2
	m, err := Parse(srv.URL, opt)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "ok")
	if hits.Load() != 2 { // one 503 from the first call, then 200
		t.Errorf("hits = %d", hits.Load())
	}
}

func TestParseRetriesStopOn4xxAndCancel(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/404" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	opt := testOpts()
	opt.Retries = 3
	_, _ = Parse(srv.URL+"/404", opt)
	if hits.Load() != 1 {
		t.Errorf("4xx retried: hits = %d", hits.Load())
	}

	ctx, cancel := context.WithCancel(context.Background())
	opt.Context = ctx
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	opt.Retries = 10
	if _, err := Parse(srv.URL+"/502", opt); err == nil {
		t.Error("want error after cancel")
	}
}

func TestParseContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		writeHTML(w, "<title>slow</title>")
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := ParseContext(ctx, srv.URL, testOpts()); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
}

func TestParseMetaRefresh(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			writeHTML(w, `<meta http-equiv="refresh" content="0;url=/real">`)
		case "/real":
			writeHTML(w, `<title>Real</title>`)
		case "/loop":
			writeHTML(w, `<meta http-equiv="refresh" content="0;url=/loop2">`)
		case "/loop2":
			writeHTML(w, `<meta http-equiv="refresh" content="0;url=/loop">`)
		case "/titled":
			writeHTML(w, `<title>Parked</title><meta http-equiv="refresh" content="0;url=/real">`)
		case "/broken":
			writeHTML(w, `<meta http-equiv="refresh" content="0;url=/nope">`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	m, err := Parse(srv.URL, testOpts())
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "Real")
	eq(t, m.MetaRefresh, srv.URL+"/real")
	if len(m.Warnings) == 0 || !strings.Contains(m.Warnings[0], "followed meta refresh") {
		t.Errorf("warnings = %v", m.Warnings)
	}

	m, err = Parse(srv.URL+"/loop", testOpts())
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.URL, srv.URL+"/loop2") // followed exactly once

	m, _ = Parse(srv.URL+"/titled", testOpts())
	eq(t, m.Title, "Parked")

	m, _ = Parse(srv.URL+"/broken", testOpts())
	if len(m.Warnings) == 0 || !strings.Contains(m.Warnings[0], "not followed") {
		t.Errorf("warnings = %v", m.Warnings)
	}

	opt := testOpts()
	opt.NoFollowMetaRefresh = true
	m, _ = Parse(srv.URL, opt)
	eq(t, m.Title, "")
}

func TestParseHTTPFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeHTML(w, "<title>plain</title>") }))
	defer srv.Close()
	hostport := strings.TrimPrefix(srv.URL, "http://")

	if _, err := Parse(hostport, testOpts()); err == nil {
		t.Fatal("https against a plain server should fail")
	}
	opt := testOpts()
	opt.HTTPFallback = true
	m, err := Parse(hostport, opt)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "plain")
	if !strings.HasPrefix(m.URL, "http://") || len(m.Warnings) == 0 {
		t.Errorf("url=%s warnings=%v", m.URL, m.Warnings)
	}
}

func TestParseEnrich(t *testing.T) {
	og := pngBytes(t, 1200, 630)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			writeHTML(w, `<head><title>E</title><meta property="og:image" content="/og.png">
				<link rel="manifest" href="/m/site.webmanifest"><link rel="stylesheet" href="/a.css">
				<script src="/s.js"></script><script src="/missing.js" async></script></head>`)
		case "/og.png", "/m/icon-512.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(og)
		case "/m/site.webmanifest":
			w.Header().Set("Content-Type", "application/manifest+json")
			fmt.Fprint(w, `{"name":" Shop ","short_name":"S","start_url":"../","icons":[{"src":"icon-512.png","sizes":"512x512","type":"image/png"},{"src":"mono.png","sizes":"1024x1024","purpose":"monochrome"}]}`)
		case "/a.css":
			if r.Method != http.MethodHead {
				t.Errorf("asset method = %s", r.Method)
			}
			w.Header().Set("Cache-Control", "max-age=60")
			w.Header().Set("Content-Length", "5000")
		case "/s.js":
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Range", "bytes 0-0/9000")
			w.WriteHeader(http.StatusPartialContent)
			w.Write([]byte("x"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	opt := testOpts()
	opt.FetchManifest = true
	opt.ProbeImages = true
	opt.ProbeAssets = true
	m, err := Parse(srv.URL, opt)
	if err != nil {
		t.Fatal(err)
	}
	wm := m.WebManifest
	if wm == nil || wm.Name != "Shop" || wm.Icons[0].Src != srv.URL+"/m/icon-512.png" || wm.StartURL != srv.URL+"/" {
		t.Fatalf("manifest = %+v", wm)
	}
	eq(t, m.BestIcon().Href, srv.URL+"/m/icon-512.png")
	if m.ImageInfo == nil || !m.ImageInfo.OK || m.ImageInfo.Width != 1200 || m.ImageInfo.Height != 630 {
		t.Errorf("image info = %+v", m.ImageInfo)
	}
	if m.IconInfo == nil || !m.IconInfo.OK || m.IconInfo.Width != 1200 {
		t.Errorf("icon info = %+v", m.IconInfo)
	}
	if len(m.Assets) != 3 {
		t.Fatalf("assets = %+v", m.Assets)
	}
	a, s, miss := m.Assets[0], m.Assets[1], m.Assets[2]
	if a.Size != 5000 || a.CacheControl != "max-age=60" || !a.RenderBlocking || a.ThirdParty {
		t.Errorf("css = %+v", a)
	}
	if s.Size != 9000 || s.Status != 206 {
		t.Errorf("js = %+v", s)
	}
	if miss.Status != 404 || miss.RenderBlocking {
		t.Errorf("missing = %+v", miss)
	}
}

func TestParseManifestFailureWarns(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/m.json" {
			fmt.Fprint(w, "{bad")
			return
		}
		writeHTML(w, `<link rel="manifest" href="/m.json"><link rel="manifest" href="/other.json">`)
	}))
	defer srv.Close()
	opt := testOpts()
	opt.FetchManifest = true
	m, err := Parse(srv.URL, opt)
	if err != nil {
		t.Fatal(err)
	}
	if m.WebManifest != nil || len(m.Warnings) != 1 || !strings.HasPrefix(m.Warnings[0], "manifest:") {
		t.Errorf("manifest=%v warnings=%v", m.WebManifest, m.Warnings)
	}
	if _, err := FetchManifest(context.Background(), nil, "file:///etc/passwd"); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("file manifest: %v", err)
	}
}

func TestCheckHTTPRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/plain" {
			writeHTML(w, "ok")
			return
		}
		http.Redirect(w, r, "https://"+r.Host+r.URL.Path, http.StatusMovedPermanently)
	}))
	defer srv.Close()
	c := SafeClient(WithAllowPrivate())
	https := strings.Replace(srv.URL, "http://", "https://", 1)
	v, ok := checkHTTPRedirect(context.Background(), c, https+"/", "ua")
	if !ok || !v {
		t.Errorf("redirecting: v=%v ok=%v", v, ok)
	}
	v, ok = checkHTTPRedirect(context.Background(), c, https+"/plain", "ua")
	if !ok || v {
		t.Errorf("plain: v=%v ok=%v", v, ok)
	}
	if _, ok := checkHTTPRedirect(context.Background(), c, "https://127.0.0.1:1/", "ua"); ok {
		t.Error("unreachable: ok should be false")
	}
	if _, ok := checkHTTPRedirect(context.Background(), c, "%zz", "ua"); ok {
		t.Error("bad url: ok should be false")
	}
}

func TestParseCheckHTTPRedirectTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeHTML(w, "<title>tls</title>") }))
	defer srv.Close()
	c := srv.Client()
	opt := UrlMetadataParseOptions{Client: c, AllowIP: true, CheckHTTPRedirect: true}
	m, err := Parse(srv.URL, opt)
	if err != nil {
		t.Fatal(err)
	}
	n := m.Network
	if n.TLS == nil || n.TLS.Version == "" || n.TLS.CertNotAfter.IsZero() || n.Timing.TLS <= 0 {
		t.Errorf("tls = %+v timing = %+v", n.TLS, n.Timing)
	}
	// Plain HTTP on the TLS port gets a 400 from Go's server: not a redirect to https.
	if n.HTTPRedirectsToHTTPS == nil || *n.HTTPRedirectsToHTTPS {
		t.Errorf("http redirect = %v", n.HTTPRedirectsToHTTPS)
	}
}

func TestTraceRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(120 * time.Millisecond)
		}
		if r.URL.Path == "/404" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, "hello")
	}))
	defer srv.Close()
	c := SafeClient(WithAllowPrivate())
	n, err := TraceRequest(context.Background(), c, srv.URL+"/slow")
	if err != nil {
		t.Fatal(err)
	}
	if n.Timing.TTFB < 100 || n.Slowest != "ttfb" {
		t.Errorf("timing = %+v slowest = %s", n.Timing, n.Slowest)
	}
	if n.Response.BytesRead != 5 || n.RemoteAddr == "" {
		t.Errorf("response = %+v remote=%q", n.Response, n.RemoteAddr)
	}
	n, err = TraceRequest(context.Background(), c, srv.URL+"/404")
	if !errors.Is(err, ErrStatus) || n == nil {
		t.Errorf("404: n=%v err=%v", n, err)
	}
	if _, err := TraceRequest(context.Background(), c, "gopher://x"); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("bad url: %v", err)
	}
	if _, err := TraceRequest(context.Background(), c, "http://127.0.0.1:1/"); err == nil {
		t.Error("unreachable: want error")
	}
}

func TestParseNoTrace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeHTML(w, "<title>x</title>") }))
	defer srv.Close()
	opt := testOpts()
	opt.NoTrace = true
	m, err := Parse(srv.URL, opt)
	if err != nil {
		t.Fatal(err)
	}
	if m.Network != nil {
		t.Errorf("network = %+v", m.Network)
	}
}
