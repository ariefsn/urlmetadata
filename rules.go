package urlmetadata

import (
	"fmt"
	"net/url"
	"strings"
)

type checkCtx struct {
	m *UrlMetadata
	t CheckThresholds
}

type rule struct {
	id       string
	category string
	weight   int
	// needs reports whether the data the rule depends on was collected; nil means always.
	needs func(m *UrlMetadata) bool
	fn    func(c *checkCtx) []Finding
}

func f(id string, sev Severity, msg, current, expected, rec string) []Finding {
	return []Finding{{ID: id, Severity: sev, Message: msg, Current: current, Expected: expected, Recommendation: rec}}
}

func hasNetwork(m *UrlMetadata) bool { return m.Network != nil }
func hasURL(m *UrlMetadata) bool     { return m.URL != "" }
func hasImageProbe(m *UrlMetadata) bool {
	return m.ImageInfo != nil && m.ImageInfo.Url == m.OpenGraph.Image && m.OpenGraph.Image != ""
}
func hasIconProbe(m *UrlMetadata) bool { return m.IconInfo != nil }
func hasAssets(m *UrlMetadata) bool    { return m.Assets != nil }

func hostOf(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
}

func sameURL(a, b string) bool {
	return strings.TrimSuffix(a, "/") == strings.TrimSuffix(b, "/")
}

func robotsDirectives(m *UrlMetadata) string {
	return strings.ToLower(m.Robots + "," + m.XRobotsTag)
}

var rules = []rule{
	// ---- basic ----
	{id: "title", category: "basic", weight: 3, fn: func(c *checkCtx) []Finding {
		t, n := c.m.Title, runeLen(c.m.Title)
		exp := fmt.Sprintf("%d-%d characters", c.t.TitleMin, c.t.TitleMax)
		switch {
		case t == "":
			return f("title.missing", SeverityError, "The page has no <title>.", "", exp,
				"Add a unique, descriptive <title> with the main keyword near the start.")
		case n < c.t.TitleMin:
			return f("title.too_short", SeverityWarning, "The title is too short to describe the page.", fmt.Sprintf("%d characters", n), exp,
				"Expand the title with the main keyword and the brand.")
		case n > c.t.TitleMax:
			return f("title.too_long", SeverityWarning, "The title is likely truncated in search results.", fmt.Sprintf("%d characters", n), exp,
				"Shorten the title; keep the important words first.")
		}
		return nil
	}},
	{id: "description", category: "basic", weight: 3, fn: func(c *checkCtx) []Finding {
		d, n := c.m.Description, runeLen(c.m.Description)
		exp := fmt.Sprintf("%d-%d characters", c.t.DescriptionMin, c.t.DescriptionMax)
		switch {
		case d == "":
			return f("description.missing", SeverityError, "The page has no meta description.", "", exp,
				`Add <meta name="description"> summarising the page with a call to action.`)
		case n < c.t.DescriptionMin:
			return f("description.too_short", SeverityWarning, "The meta description is short.", fmt.Sprintf("%d characters", n), exp,
				"Describe the page's value in one or two full sentences.")
		case n > c.t.DescriptionMax:
			return f("description.too_long", SeverityWarning, "The meta description is likely truncated in search results.", fmt.Sprintf("%d characters", n), exp,
				"Shorten the description; put the key message first.")
		}
		return nil
	}},
	{id: "title.same_as_description", category: "basic", weight: 1, fn: func(c *checkCtx) []Finding {
		if c.m.Title != "" && strings.EqualFold(strings.TrimSpace(c.m.Title), strings.TrimSpace(c.m.Description)) {
			return f("title.same_as_description", SeverityInfo, "The title and description are identical.", c.m.Title, "",
				"Use the description to add information the title does not carry.")
		}
		return nil
	}},
	{id: "lang", category: "basic", weight: 1, fn: func(c *checkCtx) []Finding {
		if c.m.Lang == "" {
			return f("lang.missing", SeverityWarning, "The document language is not declared.", "", `<html lang="...">`,
				`Set <html lang="en"> (or the page's language) for accessibility and search engines.`)
		}
		return nil
	}},
	{id: "viewport", category: "basic", weight: 2, fn: func(c *checkCtx) []Finding {
		v := strings.ToLower(c.m.ViewPort)
		switch {
		case v == "":
			return f("viewport.missing", SeverityWarning, "No viewport meta tag: the page is not mobile-friendly.", "", "width=device-width, initial-scale=1",
				`Add <meta name="viewport" content="width=device-width, initial-scale=1">.`)
		case !strings.Contains(v, "width=device-width"):
			return f("viewport.not_responsive", SeverityWarning, "The viewport does not use the device width.", c.m.ViewPort, "width=device-width, initial-scale=1",
				"Use width=device-width so the layout adapts to mobile screens.")
		}
		return nil
	}},
	{id: "charset", category: "basic", weight: 1, fn: func(c *checkCtx) []Finding {
		if c.m.Charset != "" && c.m.Charset != "utf-8" {
			return f("charset.not_utf8", SeverityInfo, "The page is not encoded as UTF-8.", c.m.Charset, "utf-8",
				`Serve the page as UTF-8 and declare <meta charset="utf-8">.`)
		}
		return nil
	}},

	// ---- indexing ----
	{id: "https", category: "indexing", weight: 3, needs: hasURL, fn: func(c *checkCtx) []Finding {
		if strings.HasPrefix(c.m.URL, "http://") {
			return f("https.missing", SeverityError, "The page is served over plain HTTP.", c.m.URL, "https://",
				"Serve the site over HTTPS and redirect HTTP to HTTPS.")
		}
		return nil
	}},
	{id: "status", category: "indexing", weight: 2, needs: func(m *UrlMetadata) bool { return m.StatusCode != 0 }, fn: func(c *checkCtx) []Finding {
		if c.m.StatusCode != 200 {
			return f("status.not_200", SeverityWarning, "The page did not answer 200 OK.", fmt.Sprint(c.m.StatusCode), "200",
				"Return 200 for indexable pages.")
		}
		return nil
	}},
	{id: "canonical", category: "indexing", weight: 2, fn: func(c *checkCtx) []Finding {
		switch {
		case c.m.Canonical == "":
			return f("canonical.missing", SeverityWarning, "No canonical URL is declared.", "", `<link rel="canonical" href="...">`,
				"Add a self-referencing canonical link to avoid duplicate-content issues.")
		case c.m.URL != "" && hostOf(c.m.Canonical) != hostOf(c.m.URL):
			return f("canonical.other_host", SeverityWarning, "The canonical URL points to another host.", c.m.Canonical, hostOf(c.m.URL),
				"Make sure this is intended; otherwise point the canonical to this site.")
		}
		return nil
	}},
	{id: "robots", category: "indexing", weight: 3, fn: func(c *checkCtx) []Finding {
		r := robotsDirectives(c.m)
		var out []Finding
		if strings.Contains(r, "noindex") || strings.Contains(r, "none") {
			out = append(out, f("robots.noindex", SeverityError, "The page asks search engines not to index it.", strings.Trim(r, ","), "index",
				"Remove noindex (meta robots or X-Robots-Tag) if the page should appear in search.")...)
		}
		if strings.Contains(r, "nofollow") {
			out = append(out, f("robots.nofollow", SeverityWarning, "Links on the page are not followed by search engines.", strings.Trim(r, ","), "follow",
				"Remove nofollow unless it is intended.")...)
		}
		return out
	}},
	{id: "meta_refresh", category: "indexing", weight: 1, fn: func(c *checkCtx) []Finding {
		if c.m.MetaRefresh != "" {
			return f("meta_refresh.present", SeverityWarning, "The page redirects with <meta http-equiv=refresh>.", c.m.MetaRefresh, "HTTP 301",
				"Use a server-side 301 redirect instead.")
		}
		return nil
	}},

	// ---- opengraph ----
	{id: "og.basic", category: "opengraph", weight: 3, fn: func(c *checkCtx) []Finding {
		og := c.m.OpenGraph
		var out []Finding
		if og.Title == "" {
			out = append(out, f("og.title.missing", SeverityWarning, "og:title is missing; shares fall back to <title>.", "", "og:title",
				`Add <meta property="og:title" content="...">.`)...)
		}
		if og.Description == "" {
			out = append(out, f("og.description.missing", SeverityWarning, "og:description is missing.", "", "og:description",
				`Add <meta property="og:description" content="...">.`)...)
		}
		if og.Image == "" {
			out = append(out, f("og.image.missing", SeverityError, "og:image is missing: link previews will have no image.", "", "1200x630 image",
				`Add <meta property="og:image" content="https://.../og.png"> (1200x630).`)...)
		}
		if og.Url == "" {
			out = append(out, f("og.url.missing", SeverityInfo, "og:url is missing.", "", "og:url",
				"Add og:url with the canonical URL.")...)
		}
		if og.Type == "" {
			out = append(out, f("og.type.missing", SeverityInfo, "og:type is missing.", "", "website / article",
				`Add <meta property="og:type" content="website">.`)...)
		}
		if og.SiteName == "" {
			out = append(out, f("og.site_name.missing", SeverityInfo, "og:site_name is missing.", "", "og:site_name",
				"Add og:site_name with the brand name.")...)
		}
		return out
	}},
	{id: "og.image.alt", category: "opengraph", weight: 1, needs: func(m *UrlMetadata) bool { return m.OpenGraph.Image != "" }, fn: func(c *checkCtx) []Finding {
		if c.m.OpenGraph.ImageAlt == "" {
			return f("og.image.alt.missing", SeverityInfo, "og:image has no alt text.", "", "og:image:alt",
				"Add og:image:alt describing the image for accessibility.")
		}
		return nil
	}},
	{id: "og.image.relative", category: "opengraph", weight: 2, needs: func(m *UrlMetadata) bool { return m.OpenGraph.Image != "" }, fn: func(c *checkCtx) []Finding {
		if !strings.HasPrefix(c.m.OpenGraph.Image, "http://") && !strings.HasPrefix(c.m.OpenGraph.Image, "https://") {
			return f("og.image.relative", SeverityWarning, "og:image is not an absolute URL; most crawlers ignore it.", c.m.OpenGraph.Image, "https://...",
				"Use an absolute https URL for og:image.")
		}
		return nil
	}},
	{id: "og.url.canonical", category: "opengraph", weight: 1, needs: func(m *UrlMetadata) bool { return m.OpenGraph.Url != "" && m.Canonical != "" }, fn: func(c *checkCtx) []Finding {
		if !sameURL(c.m.OpenGraph.Url, c.m.Canonical) {
			return f("og.url.mismatch_canonical", SeverityInfo, "og:url differs from the canonical URL.", c.m.OpenGraph.Url, c.m.Canonical,
				"Use the same URL for og:url and the canonical link.")
		}
		return nil
	}},
	{id: "og.image.probe", category: "opengraph", weight: 3, needs: hasImageProbe, fn: func(c *checkCtx) []Finding {
		i := c.m.ImageInfo
		if !i.OK {
			return f("og.image.unreachable", SeverityError, "og:image cannot be loaded.", i.Error, "an image/* response",
				"Fix the og:image URL so it returns an image with status 200.")
		}
		var out []Finding
		if i.Width > 0 && (i.Width < c.t.OGImageMinWidth || i.Height < c.t.OGImageMinHeight) {
			out = append(out, f("og.image.too_small", SeverityWarning, "og:image is smaller than recommended for large previews.",
				fmt.Sprintf("%dx%d", i.Width, i.Height), fmt.Sprintf("%dx%d", c.t.OGImageMinWidth, c.t.OGImageMinHeight),
				"Use a 1200x630 (1.91:1) image.")...)
		}
		if i.Size > c.t.OGImageMaxBytes {
			out = append(out, f("og.image.too_large", SeverityWarning, "og:image is heavy and may be skipped by some crawlers.",
				fmt.Sprintf("%d bytes", i.Size), fmt.Sprintf("<= %d bytes", c.t.OGImageMaxBytes),
				"Compress the image (JPEG/WebP, ~200-500 KB).")...)
		}
		if i.TotalMs > c.t.SlowAssetMs {
			out = append(out, f("og.image.slow", SeverityInfo, "og:image loads slowly.", fmt.Sprintf("%.0f ms", i.TotalMs), fmt.Sprintf("< %.0f ms", c.t.SlowAssetMs),
				"Serve the image from a CDN.")...)
		}
		return out
	}},

	// ---- twitter ----
	{id: "twitter.card", category: "twitter", weight: 2, fn: func(c *checkCtx) []Finding {
		card := strings.ToLower(c.m.Twitter.Card)
		switch card {
		case "":
			return f("twitter.card.missing", SeverityWarning, "twitter:card is missing.", "", "summary_large_image",
				`Add <meta name="twitter:card" content="summary_large_image">.`)
		case "summary", "summary_large_image", "app", "player":
			return nil
		}
		return f("twitter.card.invalid", SeverityWarning, "twitter:card has an unknown value.", c.m.Twitter.Card, "summary | summary_large_image | app | player",
			"Use one of the supported card types.")
	}},
	{id: "twitter.image", category: "twitter", weight: 1, fn: func(c *checkCtx) []Finding {
		if c.m.Twitter.Image == "" && c.m.OpenGraph.Image == "" {
			return f("twitter.image.missing", SeverityWarning, "Neither twitter:image nor og:image is set.", "", "twitter:image or og:image",
				"Add og:image (X/Twitter falls back to it).")
		}
		return nil
	}},

	// ---- icons ----
	{id: "icon", category: "icons", weight: 2, fn: func(c *checkCtx) []Finding {
		for _, ic := range c.m.Icons {
			for _, r := range strings.Fields(ic.Rel) {
				if r == "icon" {
					return nil
				}
			}
		}
		return f("icon.missing", SeverityWarning, "No <link rel=\"icon\"> is declared; browsers guess /favicon.ico.", c.m.Favicon, `<link rel="icon">`,
			`Add <link rel="icon" href="/favicon.svg" type="image/svg+xml"> and a PNG fallback.`)
	}},
	{id: "icon.apple_touch", category: "icons", weight: 1, fn: func(c *checkCtx) []Finding {
		for _, ic := range c.m.Icons {
			if strings.Contains(ic.Rel, "apple-touch-icon") {
				return nil
			}
		}
		return f("icon.apple_touch.missing", SeverityInfo, "No apple-touch-icon (used by iOS and many link previews).", "", "180x180 PNG",
			`Add <link rel="apple-touch-icon" href="/apple-touch-icon.png"> (180x180).`)
	}},
	{id: "icon.large", category: "icons", weight: 1, fn: func(c *checkCtx) []Finding {
		for _, ic := range c.m.Icons {
			if iconScore(ic) >= 192 && !strings.Contains(ic.Rel, "mask-icon") {
				return nil
			}
		}
		if c.m.WebManifest != nil {
			for _, mi := range c.m.WebManifest.Icons {
				if iconScore(UrlMetadataIconData{Sizes: mi.Sizes, Type: mi.Type, Href: mi.Src}) >= 192 {
					return nil
				}
			}
		}
		return f("icon.large.missing", SeverityInfo, "No icon of 192px or larger is declared.", "", "192x192 and 512x512",
			"Provide 192x192 and 512x512 icons (in the manifest or as <link rel=icon sizes>).")
	}},
	{id: "manifest", category: "icons", weight: 1, fn: func(c *checkCtx) []Finding {
		if c.m.Manifest == "" {
			return f("manifest.missing", SeverityInfo, "No Web App Manifest is linked.", "", `<link rel="manifest">`,
				"Add a site.webmanifest with name, icons and theme_color.")
		}
		return nil
	}},
	{id: "theme_color", category: "icons", weight: 1, fn: func(c *checkCtx) []Finding {
		if c.m.ThemeColor == "" {
			return f("theme_color.missing", SeverityInfo, "No theme-color is set.", "", `<meta name="theme-color">`,
				"Add a theme-color matching the brand for mobile browser UI.")
		}
		return nil
	}},
	{id: "icon.probe", category: "icons", weight: 2, needs: hasIconProbe, fn: func(c *checkCtx) []Finding {
		i := c.m.IconInfo
		if !i.OK {
			return f("icon.unreachable", SeverityError, "The best icon cannot be loaded.", i.Url+": "+i.Error, "an image/* response",
				"Fix the icon URL so it returns an image with status 200.")
		}
		if i.TotalMs > c.t.SlowAssetMs {
			return f("icon.slow", SeverityInfo, "The icon loads slowly.", fmt.Sprintf("%.0f ms", i.TotalMs), fmt.Sprintf("< %.0f ms", c.t.SlowAssetMs),
				"Serve icons with long-lived caching from a CDN.")
		}
		return nil
	}},

	// ---- structured data ----
	{id: "jsonld", category: "structured_data", weight: 2, fn: func(c *checkCtx) []Finding {
		var out []Finding
		for _, w := range c.m.Warnings {
			if strings.Contains(w, "JSON-LD") {
				out = append(out, f("jsonld.invalid", SeverityWarning, "A JSON-LD block is not valid JSON and is ignored by search engines.", "", "valid JSON",
					"Validate the structured data (e.g. with the Rich Results Test).")...)
				break
			}
		}
		if len(c.m.JSONLD) == 0 {
			out = append(out, f("jsonld.missing", SeverityInfo, "No JSON-LD structured data found in <head>.", "", "Organization / WebSite",
				`Add <script type="application/ld+json"> with Organization and WebSite data.`)...)
		} else if c.m.Organization.Name == "" {
			out = append(out, f("jsonld.organization.missing", SeverityInfo, "No Organization or WebSite node in JSON-LD.", strings.Join(c.m.JSONLDTypes(), ", "), "Organization",
				"Add an Organization node with name, url and logo.")...)
		}
		return out
	}},

	// ---- i18n ----
	{id: "hreflang", category: "i18n", weight: 1, needs: func(m *UrlMetadata) bool { return len(m.Alternates) > 0 }, fn: func(c *checkCtx) []Finding {
		self, xdef := false, false
		for _, a := range c.m.Alternates {
			if strings.EqualFold(a.Hreflang, "x-default") {
				xdef = true
			}
			if sameURL(a.Href, c.m.URL) || (c.m.Canonical != "" && sameURL(a.Href, c.m.Canonical)) {
				self = true
			}
		}
		var out []Finding
		if !self {
			out = append(out, f("hreflang.self_missing", SeverityWarning, "hreflang alternates do not include this page.", "", "a self-referencing hreflang",
				"Add an hreflang link for the page's own language pointing to itself.")...)
		}
		if !xdef {
			out = append(out, f("hreflang.x_default_missing", SeverityInfo, "No x-default hreflang.", "", `hreflang="x-default"`,
				"Add an x-default alternate for users whose language is not listed.")...)
		}
		return out
	}},

	// ---- performance ----
	{id: "perf.ttfb", category: "performance", weight: 3, needs: hasNetwork, fn: func(c *checkCtx) []Finding {
		v := c.m.Network.Timing.TTFB
		cur := fmt.Sprintf("%.0f ms", v)
		switch {
		case v > c.t.TTFBErrorMs:
			return f("perf.ttfb.slow", SeverityError, "The server is very slow to respond (time to first byte).", cur, fmt.Sprintf("< %.0f ms", c.t.TTFBWarnMs),
				"Cache rendered pages, add a CDN, or profile slow backend queries.")
		case v > c.t.TTFBWarnMs:
			return f("perf.ttfb.slow", SeverityWarning, "The server is slow to respond (time to first byte).", cur, fmt.Sprintf("< %.0f ms", c.t.TTFBWarnMs),
				"Cache rendered pages or put a CDN in front of the origin.")
		}
		return nil
	}},
	{id: "perf.total", category: "performance", weight: 2, needs: hasNetwork, fn: func(c *checkCtx) []Finding {
		t := c.m.Network.Timing
		if t.Total > c.t.TotalWarnMs {
			return f("perf.total.slow", SeverityWarning, fmt.Sprintf("Loading the HTML took long; the slowest phase is %s.", c.m.Network.Slowest),
				fmt.Sprintf("%.0f ms", t.Total), fmt.Sprintf("< %.0f ms", c.t.TotalWarnMs),
				"Look at the slowest phase: redirects, DNS, TLS, server time (ttfb) or download size.")
		}
		return nil
	}},
	{id: "perf.redirects", category: "performance", weight: 2, needs: hasNetwork, fn: func(c *checkCtx) []Finding {
		n := len(c.m.Network.Redirects)
		if n == 0 {
			return nil
		}
		var chain []string
		for _, h := range c.m.Network.Redirects {
			chain = append(chain, fmt.Sprintf("%s (%d)", h.URL, h.Status))
		}
		chain = append(chain, c.m.URL)
		sev := SeverityInfo
		if n > 1 {
			sev = SeverityWarning
		}
		return f("perf.redirects.chain", sev, fmt.Sprintf("The URL goes through %d redirect(s) before the page.", n), strings.Join(chain, " -> "), "0-1 redirects",
			"Link and redirect straight to the final URL (scheme + host + trailing slash in one hop).")
	}},
	{id: "perf.http_to_https", category: "performance", weight: 2, needs: func(m *UrlMetadata) bool { return m.Network != nil && m.Network.HTTPRedirectsToHTTPS != nil }, fn: func(c *checkCtx) []Finding {
		if !*c.m.Network.HTTPRedirectsToHTTPS {
			return f("perf.http_to_https.missing", SeverityWarning, "http:// does not redirect to https://.", "", "301 to https",
				"Redirect all HTTP requests to HTTPS with a 301.")
		}
		return nil
	}},
	{id: "perf.compression", category: "performance", weight: 2, needs: hasNetwork, fn: func(c *checkCtx) []Finding {
		r := c.m.Network.Response
		if r.ContentEncoding == "" && r.BytesRead > 1024 {
			return f("perf.compression.missing", SeverityWarning, "The HTML is served uncompressed.", "identity", "gzip or br",
				"Enable gzip or Brotli compression for text/html.")
		}
		return nil
	}},
	{id: "perf.html_size", category: "performance", weight: 1, needs: hasNetwork, fn: func(c *checkCtx) []Finding {
		size := c.m.Network.Response.BytesRead
		if cl := c.m.Network.Response.ContentLength; cl > size {
			size = cl
		}
		if size > c.t.HTMLMaxBytes || c.m.Truncated {
			return f("perf.html.too_large", SeverityWarning, "The HTML document is large.", fmt.Sprintf("%d bytes", size), fmt.Sprintf("<= %d bytes", c.t.HTMLMaxBytes),
				"Move inline scripts/styles/data out of the HTML and paginate long content.")
		}
		return nil
	}},
	{id: "perf.http2", category: "performance", weight: 1, needs: func(m *UrlMetadata) bool { return m.Network != nil && m.Network.TLS != nil }, fn: func(c *checkCtx) []Finding {
		if strings.HasPrefix(c.m.Network.Protocol, "HTTP/1") {
			return f("perf.http2.missing", SeverityInfo, "The server does not use HTTP/2 or HTTP/3.", c.m.Network.Protocol, "HTTP/2",
				"Enable HTTP/2 on the server or CDN.")
		}
		return nil
	}},
	{id: "perf.tls", category: "performance", weight: 2, needs: func(m *UrlMetadata) bool { return m.Network != nil && m.Network.TLS != nil }, fn: func(c *checkCtx) []Finding {
		tl := c.m.Network.TLS
		var out []Finding
		if tl.Version == "TLS 1.0" || tl.Version == "TLS 1.1" || strings.HasPrefix(tl.Version, "SSL") {
			out = append(out, f("perf.tls.outdated", SeverityError, "The server negotiates an outdated TLS version.", tl.Version, "TLS 1.2+",
				"Disable TLS 1.0/1.1 and enable TLS 1.3.")...)
		}
		if !tl.CertNotAfter.IsZero() {
			switch {
			case tl.DaysUntilExpiry <= c.t.CertErrorDays:
				out = append(out, f("perf.cert.expiring", SeverityError, "The TLS certificate expires very soon.", fmt.Sprintf("%d days", tl.DaysUntilExpiry), fmt.Sprintf("> %d days", c.t.CertWarnDays),
					"Renew the certificate now and automate renewal.")...)
			case tl.DaysUntilExpiry <= c.t.CertWarnDays:
				out = append(out, f("perf.cert.expiring", SeverityWarning, "The TLS certificate expires soon.", fmt.Sprintf("%d days", tl.DaysUntilExpiry), fmt.Sprintf("> %d days", c.t.CertWarnDays),
					"Check that automatic renewal works.")...)
			}
		}
		if c.m.Network.Response.HSTS == "" {
			out = append(out, f("perf.hsts.missing", SeverityInfo, "No Strict-Transport-Security header.", "", "max-age=31536000",
				"Send HSTS so browsers skip the HTTP->HTTPS redirect.")...)
		}
		return out
	}},
	{id: "perf.cache", category: "performance", weight: 1, needs: hasNetwork, fn: func(c *checkCtx) []Finding {
		r := c.m.Network.Response
		if r.CacheControl == "" && r.ETag == "" && r.LastModified == "" {
			return f("perf.cache.missing", SeverityInfo, "The HTML has no caching headers.", "", "Cache-Control / ETag",
				"Send Cache-Control (and ETag or Last-Modified) so CDNs and browsers can revalidate.")
		}
		return nil
	}},
	{id: "perf.assets", category: "performance", weight: 2, needs: hasAssets, fn: func(c *checkCtx) []Finding {
		var out []Finding
		blocking, third := 0, 0
		var broken, slow, uncompressed, nocache []string
		for _, a := range c.m.Assets {
			if a.RenderBlocking {
				blocking++
			}
			if a.ThirdParty {
				third++
			}
			switch {
			case a.Error != "" || a.Status >= 400:
				broken = append(broken, a.URL)
				continue
			case a.TotalMs > c.t.SlowAssetMs:
				slow = append(slow, fmt.Sprintf("%s (%.0f ms)", a.URL, a.TotalMs))
			}
			if a.Encoding == "" && a.Size > 1024 {
				uncompressed = append(uncompressed, a.URL)
			}
			if a.CacheControl == "" {
				nocache = append(nocache, a.URL)
			}
		}
		if len(broken) > 0 {
			out = append(out, f("perf.asset.broken", SeverityError, "Some <head> assets fail to load.", strings.Join(broken, ", "), "HTTP 200",
				"Fix or remove the broken stylesheet/script references.")...)
		}
		if blocking > c.t.MaxRenderBlocking {
			out = append(out, f("perf.render_blocking.too_many", SeverityWarning, "Many render-blocking stylesheets/scripts in <head>.", fmt.Sprint(blocking), fmt.Sprintf("<= %d", c.t.MaxRenderBlocking),
				"Bundle CSS, inline critical CSS, and add defer/async to scripts.")...)
		}
		if third > c.t.MaxThirdParty {
			out = append(out, f("perf.third_party.too_many", SeverityInfo, "Many third-party assets in <head>.", fmt.Sprint(third), fmt.Sprintf("<= %d", c.t.MaxThirdParty),
				"Self-host critical assets or load third-party scripts later.")...)
		}
		if len(slow) > 0 {
			out = append(out, f("perf.asset.slow", SeverityWarning, "Some <head> assets load slowly.", strings.Join(slow, ", "), fmt.Sprintf("< %.0f ms", c.t.SlowAssetMs),
				"Serve assets from a CDN and preconnect to third-party origins.")...)
		}
		if len(uncompressed) > 0 {
			out = append(out, f("perf.asset.uncompressed", SeverityInfo, "Some text assets are served uncompressed.", strings.Join(uncompressed, ", "), "gzip or br",
				"Enable compression for CSS and JavaScript.")...)
		}
		if len(nocache) > 0 {
			out = append(out, f("perf.asset.no_cache", SeverityInfo, "Some assets have no Cache-Control header.", strings.Join(nocache, ", "), "Cache-Control: max-age=31536000, immutable",
				"Use fingerprinted file names with long-lived caching.")...)
		}
		return out
	}},
}
