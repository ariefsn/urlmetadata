# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [1.0.0] - 2026-12-10

First stable release. The fetcher is now safe to use on URLs typed by users, the parser is exported, and
the library gains an audit (`Check`), network diagnostics and a CLI.

### Added

- `ParseHTML(r, base)` and `ParseHTMLWithContentType(r, base, contentType)` parse a response you
  fetched yourself; relative URLs are resolved against `base`, honouring `<base href>`.
- `SafeClient` (with `WithTimeout`, `WithMaxRedirects`, `WithAllowPrivate`) and `IsBlockedIP`:
  - blocks loopback, private, link-local (cloud metadata), CGNAT, multicast and reserved
    addresses at dial time, on every redirect;
  - ignores proxy environment variables.
- `ParseContext` and new options: `Client`, `Context`, `UserAgent`, `AcceptLanguage`,
  `MaxBytes` (default 1 MiB), `Retries`, `AllowIP`, `HTTPFallback`, `NoFollowMetaRefresh`,
  `NoTrace`, `FetchManifest`, `ProbeImages`, `ProbeAssets`, `CheckHTTPRedirect`.
- Sentinel errors `ErrInvalidURL`, `ErrBlockedAddress`, `ErrStatus` (with `*StatusError`) and
  `ErrNotHTML`.
- `NormalizeURL` for user input: adds a scheme, lowercases, punycodes IDNs, drops default ports
  and fragments, and rejects userinfo, non-http(s) schemes and IP literals.
- `ParseMany` for bounded-concurrency batches.
- New fields:
  - `URL`, `StatusCode`, `ContentType`, `Charset`, `Lang`, `Canonical`, `AMP`, `Manifest`,
    `MetaRefresh`, `Keywords`, `Author`, `Robots`, `Generator`, `FacebookAppID`;
  - `Alternates` (hreflang), `Feeds`, `OEmbed`, `Icons` (all icons with `Rel` and `Sizes`) and
    `Favicon` (the `/favicon.ico` fallback);
  - `LastModified`, `XRobotsTag`, `Truncated`, `Warnings`.
- Open Graph: `Images` (several images with their structured properties), `Videos`, `Audios` and
  `Article` (`article:*`). Twitter: `twitter:url` and the `twitter:image:src` alias.
- JSON-LD: `JSONLD` raw blocks, `JSONLDTypes()`, and `Organization` (name, url, logo) from
  Organization-like or WebSite nodes.
- Helpers: `BestTitle`, `BestDescription`, `BestImage`, `BestIcon`, `BestSiteName`, `IconSize`.
- `FetchManifest` and `WebManifest`; `ProbeImage` (reachability, content type, width and height
  for PNG, JPEG, GIF, WebP and ICO) and the `ImageInfo` / `IconInfo` fields.
- Network diagnostics in `Network`:
  - DNS, connect, TLS, TTFB and download timing, plus the slowest phase;
  - the redirect chain with timing;
  - protocol, TLS version, cipher and certificate expiry;
  - compression, cache headers and HSTS.
  `TraceRequest` returns the network report alone.
- `Assets`: timing, size, compression and caching of render-blocking and third-party `<head>`
  assets.
- `Check` / `(*UrlMetadata).Check`: a deterministic audit (basic SEO, indexing, Open Graph,
  Twitter, icons, structured data, i18n, performance) with stable finding IDs, a 0–100 score,
  `facts` for context, configurable thresholds and rule disabling. Its JSON output is designed
  to be passed to an LLM.
- CLI `cmd/urlmetadata` with these modes: full metadata, `-best`, `-check` and `-trace`. Prebuilt
  binaries are published on each release.
- Tests (about 96% coverage), a fuzz target, a benchmark, godoc examples, CI, golangci-lint and
  Dependabot.
- Automatic releases: a push to `main` whose `Version` (version.go) is not tagged yet is tested,
  tagged, and published as a GitHub Release with CLI binaries (goreleaser).
- `LICENSE` (MIT) and `SECURITY.md`.

### Changed

- **The module path is now `github.com/ariefsn/url-metadata`** (it matches the repository; the
  v0.0.2 path `github.com/ariefsn/urlmetadata` did not). The package name is still
  `urlmetadata`.
- `Parse` uses `SafeClient` with a 10 s timeout instead of `http.DefaultClient`. It reads at
  most 1 MiB, sends a User-Agent, and accepts bare domains.
- `Parse` returns an error for non-2xx responses and for non-HTML content types.
- Meta `name`/`property` values are matched case-insensitively, and `rel` is matched as a
  token list.
- For scalar fields and the legacy `Icon.*` fields, the first value wins (it used to be the
  last).
- All URL fields are resolved to absolute URLs.
- The `go` directive is now 1.27, and `golang.org/x/net` has been updated.

### Fixed

- `Body: true` emptied every metadata field (the body was read twice).
- `\r` was rewritten to `\r\n`, which turned existing `\r\n` into `\r\n\n`.
- The "Ms App" block parsed `twitter:app:url:googleplay` again: `MsApp` is now filled from
  `msapplication-TileImage` and `msapplication-TileColor`.
- `AppleApp` was never filled. The `apple-mobile-web-app-*` meta tags and
  `apple-touch-icon` are now read.
- `rel="shortcut icon"` and `rel="Icon"` were not recognised.
- Uppercase meta names such as `name="Description"` and `property="OG:title"` were missed.
- Several `<link rel="icon">` tags kept only the last one.
- Relative icon and image URLs were returned unresolved.
- Non-UTF-8 pages (windows-1252, iso-8859-1) came out garbled.
- Only the first text token of `<title>` was kept, untrimmed.
- The README install path did not match the module path.

### Removed

- The `\r` to `\r\n` rewrite of `Body`.

## [0.0.2] - 2024-01-13

### Changed

- Module path set to `github.com/ariefsn/urlmetadata` (was `urlmetadata`); the example imports it.

## [0.0.1] - 2024-01-13

### Added

- Initial release: `Parse(url, opts)` with title, description, Open Graph, Twitter card, icon,
  theme-color, color-scheme and viewport extraction.

[1.0.0]: https://github.com/ariefsn/url-metadata/compare/v0.0.2...v1.0.0
[0.0.2]: https://github.com/ariefsn/url-metadata/compare/v0.0.1...v0.0.2
[0.0.1]: https://github.com/ariefsn/url-metadata/releases/tag/v0.0.1
