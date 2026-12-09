<h1 align="center">
  <img src="assets/logo.svg" alt="urlmetadata" width="560">
</h1>

<p align="center">
  <a href="https://pkg.go.dev/github.com/ariefsn/urlmetadata"><img src="https://pkg.go.dev/badge/github.com/ariefsn/urlmetadata.svg" alt="Go Reference"></a>
  <a href="https://github.com/ariefsn/urlmetadata/actions/workflows/ci.yml"><img src="https://github.com/ariefsn/urlmetadata/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/ariefsn/urlmetadata/releases"><img src="https://img.shields.io/github/v/release/ariefsn/urlmetadata" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT License"></a>
</p>

Fetch and parse a web page's metadata (title, description, Open Graph, Twitter cards, icons,
JSON-LD, manifest), audit it for SEO and performance, and measure the network. It is safe to use
on URLs typed by users. It ships as a Go library and as a CLI.

## Features

- **Safe by default.** The default `SafeClient` refuses loopback, private, link-local
  (including cloud metadata at `169.254.169.254`) and other non-public IPs after DNS resolution,
  on every redirect. It also applies timeouts, caps the size it reads, and ignores proxy
  environment variables.
- **Bring your own client.** `ParseHTML(reader, baseURL)` parses a response you fetched yourself.
- **Correct parsing:**
  - case-insensitive meta names;
  - `rel` token lists such as `shortcut icon`;
  - every icon kept together with its `sizes`;
  - relative URLs resolved, honouring `<base href>`;
  - charset decoding (windows-1252, iso-8859-1, …);
  - whitespace in the title collapsed;
  - parsing stops at `<body>`.
- **Everything in `<head>`:**
  - title, description, keywords, author, robots, canonical, `lang`, AMP, manifest, feeds
    (RSS/Atom/JSON), oEmbed and hreflang alternates;
  - Open Graph: several images, video, audio and `article:*`;
  - Twitter cards, Apple, Microsoft tiles and `theme-color`;
  - JSON-LD, with the Organization name and logo extracted.
- **Helpers:** `BestTitle`, `BestDescription`, `BestImage`, `BestIcon`, `BestSiteName`, with
  sensible fallbacks.
- **Optional follow-ups:** fetch the Web App Manifest, probe the image and icon (reachable,
  type, pixel size), and time the render-blocking `<head>` assets.
- **Network diagnostics:**
  - time spent in DNS, connect, TLS, TTFB and download;
  - the redirect chain;
  - protocol, TLS version and certificate expiry;
  - compression, caching headers and HSTS.
- **`Check`:** a deterministic audit of SEO, previews, icons, structured data, i18n and
  performance. It produces stable rule IDs and a score, as JSON ready for a UI or for an LLM.
- **More:** `NormalizeURL` for user input, `ParseMany` for batches, retries, a meta-refresh
  follow, and an http fallback.

## Install

Library:

```sh
go get github.com/ariefsn/urlmetadata
```

The package name is `urlmetadata`:

```go
import urlmetadata "github.com/ariefsn/urlmetadata"
```

CLI:

```sh
go install github.com/ariefsn/urlmetadata/cmd/urlmetadata@latest
```

Prebuilt binaries for Linux, macOS and Windows are on the
[releases page](https://github.com/ariefsn/urlmetadata/releases).

## Quick start

```go
meta, err := urlmetadata.Parse("github.com/ariefsn") // bare domains are fine
if err != nil {
	log.Fatal(err)
}
fmt.Println(meta.BestTitle())       // "ariefsn - Overview"
fmt.Println(meta.BestDescription())
fmt.Println(meta.BestImage())       // absolute URL
if icon := meta.BestIcon(); icon != nil {
	fmt.Println(icon.Href)          // https://github.githubassets.com/favicons/favicon.svg
}
fmt.Println(meta.ThemeColor)
```

### With your own HTTP client

Use `ParseHTML` when you already fetch the page, for example with your own dial policy,
proxy, cache or rate limit:

```go
res, err := client.Do(req)
// ... check res.StatusCode and Content-Type ...
meta, err := urlmetadata.ParseHTMLWithContentType(
	io.LimitReader(res.Body, 1<<20), // cap what you read
	res.Request.URL,                 // final URL after redirects: relative URLs resolve against it
	res.Header.Get("Content-Type"),  // charset hint
)
```

`ParseHTML(r, base)` is the same call without the content type; it sniffs the charset from the
document. A nil `base` leaves URLs exactly as written.

## Options

`Parse(url, opts)` and `ParseContext(ctx, url, opts)` accept `UrlMetadataParseOptions`. The zero
value is safe.

| Option | Default | |
|---|---|---|
| `Client` | shared `SafeClient()` | HTTP client for every request |
| `Context` | `context.Background()` | used by `Parse` (ParseContext takes it as an argument) |
| `UserAgent` | `urlmetadata/v1.0.0 (+https://github.com/ariefsn/urlmetadata)` | |
| `AcceptLanguage` | none | e.g. `"id,en;q=0.8"` |
| `MaxBytes` | 1 MiB | HTML bytes read; `Truncated` is set when the cap is hit |
| `Retries` | 0 | retries on 5xx and timeouts, with exponential backoff from 200 ms |
| `AllowIP` | false | accept IP-literal input such as `http://1.2.3.4/` |
| `HTTPFallback` | false | retry with `http://` when `https://` cannot connect |
| `NoFollowMetaRefresh` | false | by default a `<meta http-equiv=refresh>` is followed once when the page has no title |
| `NoTrace` | false | skip network timing |
| `FetchManifest` | false | download the Web App Manifest into `WebManifest` |
| `ProbeImages` | false | probe `BestImage()` and `BestIcon()` into `ImageInfo` / `IconInfo` |
| `ProbeAssets` | false | time up to 20 stylesheets and scripts in `<head>` into `Assets` |
| `CheckHTTPRedirect` | false | check that `http://host/` redirects to https |
| `Body` | false | keep the decompressed, capped HTML in `Body` |

Parse fails with these errors (use `errors.Is`):

| Error | When |
|---|---|
| `ErrInvalidURL` | input rejected by `NormalizeURL`, or a redirect to a non-http(s) scheme |
| `ErrBlockedAddress` | `SafeClient` refused a non-public IP |
| `ErrStatus` | a non-2xx response (`*StatusError` carries `Code`, `URL` and the network report) |
| `ErrNotHTML` | the content type is not `text/html` or `application/xhtml+xml` |

## Security

Fetching user-supplied URLs on a server is a classic SSRF vector. The default client:

- checks **every resolved IP at dial time**, so DNS rebinding and redirects to internal hosts are
  refused. It blocks loopback, RFC 1918, link-local and `169.254.169.254`, CGNAT, multicast,
  unspecified, NAT64, documentation and reserved ranges, and IPv4-mapped IPv6 forms of all of
  these. See `IsBlockedIP`.
- ignores `HTTP_PROXY` / `HTTPS_PROXY`;
- follows at most 5 redirects, to http(s) only;
- times out after 10 s;
- caps reads: HTML 1 MiB, manifest 256 KiB, image probes 64 KiB.

```go
client := urlmetadata.SafeClient(
	urlmetadata.WithTimeout(5*time.Second),
	urlmetadata.WithMaxRedirects(3),
)
meta, err := urlmetadata.Parse(input, urlmetadata.UrlMetadataParseOptions{Client: client})
```

`WithAllowPrivate()` turns the check off. Use it only for tests or trusted input. If you pass
your own client, its dial policy is your responsibility. See [SECURITY.md](SECURITY.md).

## What you get

### Icons and the favicon fallback

- `Icons` holds **every** icon-like link (`icon`, `shortcut icon`, `apple-touch-icon`,
  `mask-icon`) in document order, with `Rel`, `Type`, `Sizes` and the resolved `Href`.
- `Icon.Icon`, `Icon.IconMask` and `Icon.IconAlt` keep the **first** match of each kind, for
  compatibility with v0.
- `Favicon` is set to `{origin}/favicon.ico` **only when the page declares no `rel="icon"`**,
  which is what browsers fall back to. Probe it before showing it if you need to be sure.
- `BestIcon()` picks SVG or `sizes="any"` first, then the largest declared size, and skips
  mask-icons. It then falls back to the largest manifest icon (when fetched) and finally to
  `Favicon`. Icons a probe found broken are skipped.
- `IconSize(icon)` returns the largest declared pixel size.

### Text and images

| Helper | Order |
|---|---|
| `BestTitle()` | `og:title` → `twitter:title` → `<title>` → apple web app title → `og:site_name` |
| `BestDescription()` | `og:description` → `twitter:description` → meta description |
| `BestImage()` | `og:image` (its `secure_url` if the image is plain http) → `twitter:image` → JSON-LD logo → largest apple-touch-icon |
| `BestSiteName()` | `og:site_name` → JSON-LD organization name → apple web app title → host without `www.` |

### Structured data

`JSONLD` holds each valid `application/ld+json` block as raw JSON; invalid blocks add a warning.
`Organization` is filled from the first Organization-like node (Organization, Corporation,
LocalBusiness, NewsMediaOrganization, …, including `publisher` and `author` nodes), falling back
to WebSite. `JSONLDTypes()` lists every `@type`.

### Network

With tracing on (the default), `Network` reports:

```json
{
  "timing": { "dnsMs": 5.6, "connectMs": 48.6, "tlsMs": 74.9, "ttfbMs": 91.9, "downloadMs": 151.1, "redirectMs": 0, "totalMs": 373.3 },
  "slowest": "download",
  "redirects": [{ "url": "http://example.com/", "status": 301, "location": "https://example.com/", "totalMs": 120 }],
  "remoteAddr": "20.205.243.166:443",
  "protocol": "HTTP/2.0",
  "tls": { "version": "TLS 1.3", "cipher": "TLS_AES_128_GCM_SHA256", "alpn": "h2", "certIssuer": "...", "daysUntilExpiry": 49 },
  "response": { "contentLength": -1, "bytesRead": 539744, "contentEncoding": "gzip", "cacheControl": "max-age=0, private, must-revalidate", "hsts": "max-age=31536000" }
}
```

`TraceRequest(ctx, client, url)` returns only this report. These figures cover the HTML document
and the assets you choose to probe. They are not a full page load: there is no JavaScript
execution and no Core Web Vitals.

## Check: SEO and performance audit

```go
meta, _ := urlmetadata.Parse("example.com", urlmetadata.UrlMetadataParseOptions{
	FetchManifest: true, ProbeImages: true, ProbeAssets: true, CheckHTTPRedirect: true,
})
report := urlmetadata.Check(meta) // or meta.Check()
b, _ := report.JSON()
```

`Check` is deterministic and makes no network calls of its own. Rules whose data was not
collected (for example the image probe) are listed in `skipped` instead of failing.

| Category | Rules (finding IDs) |
|---|---|
| basic | `title.missing / too_short / too_long`, `description.*`, `title.same_as_description`, `lang.missing`, `viewport.missing / not_responsive`, `charset.not_utf8` |
| indexing | `https.missing`, `status.not_200`, `canonical.missing / other_host`, `robots.noindex / nofollow`, `meta_refresh.present` |
| opengraph | `og.title / description / image / url / type / site_name.missing`, `og.image.alt.missing`, `og.image.relative`, `og.url.mismatch_canonical`, `og.image.unreachable / too_small / too_large / slow` |
| twitter | `twitter.card.missing / invalid`, `twitter.image.missing` |
| icons | `icon.missing`, `icon.apple_touch.missing`, `icon.large.missing`, `manifest.missing`, `theme_color.missing`, `icon.unreachable / slow` |
| structured_data | `jsonld.missing / invalid`, `jsonld.organization.missing` |
| i18n | `hreflang.self_missing`, `hreflang.x_default_missing` |
| performance | `perf.ttfb.slow`, `perf.total.slow`, `perf.redirects.chain`, `perf.http_to_https.missing`, `perf.compression.missing`, `perf.html.too_large`, `perf.http2.missing`, `perf.tls.outdated`, `perf.cert.expiring`, `perf.hsts.missing`, `perf.cache.missing`, `perf.asset.broken / slow / uncompressed / no_cache`, `perf.render_blocking.too_many`, `perf.third_party.too_many` |

`CheckOptions{Disable: []string{"perf", "og.image.alt"}}` turns rules off by ID prefix, and
`Thresholds` changes the limits (title 10–60, description 50–160, og:image 1200×630, TTFB
800/1800 ms, and so on).

The report (abbreviated):

```json
{
  "url": "https://github.com/",
  "score": 93,
  "summary": { "errors": 0, "warnings": 4, "infos": 3, "passed": 30, "skipped": 0 },
  "findings": [
    {
      "id": "title.too_long",
      "category": "basic",
      "severity": "warning",
      "message": "The title is likely truncated in search results.",
      "current": "70 characters",
      "expected": "10-60 characters",
      "recommendation": "Shorten the title; keep the important words first."
    }
  ],
  "facts": {
    "title": "GitHub · Change is constant. GitHub keeps you ahead. · GitHub · GitHub",
    "titleLength": 70,
    "bestImage": "https://github.githubassets.com/assets/…",
    "network": { "timing": { "ttfbMs": 91.9, "totalMs": 373.3 }, "slowest": "download", "redirectCount": 0, "protocol": "HTTP/2.0" }
  }
}
```

### Sending the report to an LLM

The library never calls an LLM. The report is designed so you can pass it to one: `facts` gives
context without the raw HTML, and the IDs are stable. An example prompt:

```text
You are an SEO consultant. Below is an automated audit of a web page as JSON.
1. Summarise the three changes with the biggest impact, in plain language.
2. For each finding, write the exact HTML or server change to make.
3. Suggest a better title (max 60 chars) and meta description (max 160 chars)
   based on facts.title, facts.description and facts.bestDescription.
Answer in Indonesian.

<report>
{{report JSON}}
</report>
```

## More API

```go
// Normalise user input: adds https://, lowercases, punycodes IDNs, drops default ports and
// fragments, and rejects userinfo, non-http(s) schemes and IP literals (unless AllowIP).
u, err := urlmetadata.NormalizeURL("Bücher.example:443/#top") // https://xn--bcher-kva.example/

// Many URLs, bounded concurrency, results in input order.
results := urlmetadata.ParseMany(ctx, []string{"a.com", "b.com"}, 4, opts)

// Building blocks.
manifest, err := urlmetadata.FetchManifest(ctx, client, meta.Manifest)
info := urlmetadata.ProbeImage(ctx, client, meta.BestImage()) // OK, ContentType, Width, Height, Size, TotalMs
net, err := urlmetadata.TraceRequest(ctx, client, "example.com")
blocked := urlmetadata.IsBlockedIP(netip.MustParseAddr("169.254.169.254")) // true
```

## CLI

```text
urlmetadata [flags] <url> [url...]

  -best           print only the best title/description/image/icon
  -check          print the Check report (also fetches the manifest)
  -trace          print a network timing table
  -probe          probe the best image and icon
  -assets         probe render-blocking <head> assets
  -manifest       fetch the Web App Manifest
  -http-redirect  check that http:// redirects to https://
  -http-fallback  retry with http:// when https:// fails
  -lang           Accept-Language header
  -ua             User-Agent header
  -timeout        request timeout (default 10s)
  -max-bytes      maximum HTML bytes to read (default 1 MiB)
  -retries        retries on 5xx and timeouts
  -concurrency    parallel requests for several URLs (default 4)
  -compact        print JSON on one line
  -allow-private  allow private/loopback addresses (unsafe)
  -version        print the version
```

```sh
$ urlmetadata -best github.com/ariefsn
{
  "url": "https://github.com/ariefsn",
  "title": "ariefsn - Overview",
  "description": "…",
  "siteName": "GitHub",
  "image": "https://avatars.githubusercontent.com/u/33569737?v=4?s=400",
  "icon": "https://github.githubassets.com/favicons/favicon.svg",
  "themeColor": "#1e2327"
}

$ urlmetadata -trace github.com
https://github.com/
    redirect    0.0 ms
         dns    5.6 ms
     connect   48.6 ms
         tls   74.9 ms
        ttfb   91.9 ms
    download  151.1 ms  <- slowest
       total  373.3 ms
  20.205.243.166:443, HTTP/2.0, TLS 1.3, cert expires in 49 days, encoding gzip, 539744 bytes

$ urlmetadata -check -probe -assets example.com > report.json
```

The exit code is 1 when any URL fails; results for the other URLs are still printed.

## Upgrading from v0

- The module path is unchanged: `github.com/ariefsn/urlmetadata`. Just bump to `@v1.0.0`.
- `Parse` no longer uses `http.DefaultClient`: it uses `SafeClient`, a 1 MiB cap, and returns
  errors for non-2xx and non-HTML responses. Pass `AllowIP: true` and
  `Client: SafeClient(WithAllowPrivate())` for local development servers.
- `Icon.*` now keep the first match instead of the last; use `Icons` or `BestIcon()` for all.
- All URL fields are resolved to absolute URLs.
- `Body: true` no longer empties the metadata, and `\r` is no longer rewritten.

## Development

```sh
make test    # go test -race ./...
make cover   # coverage summary
make lint    # gofmt, go vet, golangci-lint
make fuzz    # 30s fuzzing of ParseHTML
make golden  # refresh testdata/check_golden.json
```

### Releasing

Releases are automatic. To publish a new version:

1. Bump `Version` in [version.go](version.go) (e.g. `v1.1.0`).
2. Add a `## [1.1.0] - YYYY-MM-DD` section to [CHANGELOG.md](CHANGELOG.md). A test fails if it is
   missing.
3. Push to `main`.

The [Release workflow](.github/workflows/release.yml) sees that `v1.1.0` has no tag yet. It runs
the tests, creates and pushes the tag, publishes a GitHub Release (with the CHANGELOG section as
notes and CLI binaries for Linux, macOS and Windows), and warms the Go module proxy. Pushes whose
version is already tagged do nothing.

See [CHANGELOG.md](CHANGELOG.md) for release notes. MIT licensed, see [LICENSE](LICENSE).

The logo and icon are in [assets/](assets/): `logo.svg` (wordmark), `icon.svg` (256×256
square, usable as an avatar) and `social-preview.png` / `.svg` (1280×640, the repository's social
preview image).
