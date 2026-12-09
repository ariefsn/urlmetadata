package urlmetadata

import (
	"bytes"
	"errors"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
)

func mustURL(t testing.TB, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func parse(t testing.TB, doc, base string) *UrlMetadata {
	t.Helper()
	var b *url.URL
	if base != "" {
		b = mustURL(t, base)
	}
	m, err := ParseHTML(strings.NewReader(doc), b)
	if err != nil {
		t.Fatalf("ParseHTML: %v", err)
	}
	return m
}

func TestParseHTMLTable(t *testing.T) {
	const base = "https://example.com/blog/post"
	tests := []struct {
		name  string
		doc   string
		check func(t *testing.T, m *UrlMetadata)
	}{
		{
			name: "relative icon and og:image are resolved",
			doc:  `<head><link rel="icon" href="/favicon.png"><meta property="og:image" content="img/og.png"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Icon.Icon.Href, "https://example.com/favicon.png")
				eq(t, m.OpenGraph.Image, "https://example.com/blog/img/og.png")
				eq(t, m.OpenGraph.Images[0].Url, "https://example.com/blog/img/og.png")
				eq(t, m.Favicon, "")
			},
		},
		{
			name: "shortcut icon and case-insensitive rel",
			doc:  `<head><link rel="Shortcut Icon" href="/x.ico" type="image/x-icon"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Icon.Icon.Href, "https://example.com/x.ico")
				eq(t, m.Icons[0].Rel, "shortcut icon")
				eq(t, m.Icons[0].Type, "image/x-icon")
			},
		},
		{
			name: "several icon sizes are all kept, first wins for legacy field",
			doc: `<head>
				<link rel="icon" sizes="16x16" href="/16.png">
				<link rel="icon" sizes="192x192" href="/192.png">
				<link rel="icon" sizes="32x32" href="/32.png">
				<link rel="mask-icon" href="/mask.svg" color="#000">
				<link rel="alternate icon" href="/alt.png" type="image/png"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				if len(m.Icons) != 5 {
					t.Fatalf("icons = %d, want 5", len(m.Icons))
				}
				eq(t, m.Icon.Icon.Href, "https://example.com/16.png")
				eq(t, m.Icons[1].Sizes, "192x192")
				eq(t, m.Icon.IconMask.Href, "https://example.com/mask.svg")
				eq(t, m.Icon.IconMask.Color, "#000")
				eq(t, m.Icon.IconAlt.Href, "https://example.com/alt.png")
				eq(t, m.BestIcon().Href, "https://example.com/192.png")
			},
		},
		{
			name: "uppercase meta names and properties",
			doc: `<head><meta name="Description" content=" Hello "><meta property="OG:title" content="OG">
				<meta content="Reversed" name="TWITTER:TITLE"><META NAME="THEME-COLOR" CONTENT="#fff"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Description, "Hello")
				eq(t, m.OpenGraph.Title, "OG")
				eq(t, m.Twitter.Title, "Reversed")
				eq(t, m.ThemeColor, "#fff")
			},
		},
		{
			name: "base href changes resolution",
			doc:  `<head><base href="https://cdn.example.net/assets/"><link rel="icon" href="i.png"><meta property="og:image" content="/og.png"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Icons[0].Href, "https://cdn.example.net/assets/i.png")
				eq(t, m.OpenGraph.Image, "https://cdn.example.net/og.png")
			},
		},
		{
			name: "base after links still applies",
			doc:  `<head><link rel="icon" href="i.png"><base href="/sub/"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Icons[0].Href, "https://example.com/sub/i.png")
			},
		},
		{
			name: "no head element",
			doc:  `<title>Bare</title><meta name="description" content="d"><body><meta name="author" content="ignored">`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Title, "Bare")
				eq(t, m.Description, "d")
				eq(t, m.Author, "")
			},
		},
		{
			name: "multiline title is trimmed and collapsed",
			doc:  "<head><title>\n  Hello\n\t  World  &amp; more \n</title><title>second</title></head>",
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Title, "Hello World & more")
			},
		},
		{
			name: "MsApp and AppleApp",
			doc: `<head><meta name="msapplication-TileImage" content="/tile.png"><meta name="msapplication-TileColor" content="#da532c">
				<meta name="apple-mobile-web-app-capable" content="yes"><meta name="apple-mobile-web-app-status-bar-style" content="black">
				<meta name="apple-mobile-web-app-title" content="App"><link rel="apple-touch-icon" sizes="180x180" href="/apple.png"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.MsApp.TileImage, "https://example.com/tile.png")
				eq(t, m.MsApp.TileColor, "#da532c")
				eq(t, m.AppleApp.AppleMobileWebAppCapable, "yes")
				eq(t, m.AppleApp.AppleMobileWebAppStatusBarStyle, "black")
				eq(t, m.AppleApp.AppleMobileWebAppTitle, "App")
				eq(t, m.AppleApp.AppleMobileWebAppIcon, "https://example.com/apple.png")
				eq(t, m.Twitter.AppGooglePlay.Url, "")
			},
		},
		{
			name: "favicon fallback when no rel=icon",
			doc:  `<head><link rel="apple-touch-icon" href="/a.png"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Favicon, "https://example.com/favicon.ico")
				eq(t, m.BestIcon().Href, "https://example.com/a.png")
			},
		},
		{
			name: "multiple og:image with structured properties",
			doc: `<head><meta property="og:image" content="/a.png"><meta property="og:image:width" content="1200">
				<meta property="og:image:height" content="630"><meta property="og:image:alt" content="A">
				<meta property="og:image" content="/b.png"><meta property="og:image:width" content="600">
				<meta property="og:image:secure_url" content="https://s.example.com/b.png"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				og := m.OpenGraph
				if len(og.Images) != 2 {
					t.Fatalf("images = %d", len(og.Images))
				}
				eq(t, og.Image, "https://example.com/a.png")
				eq(t, og.ImageWidth, "1200")
				eq(t, og.ImageAlt, "A")
				eq(t, og.ImageSecureUrl, "")
				eq(t, og.Images[1].Width, "600")
				eq(t, og.Images[1].SecureUrl, "https://s.example.com/b.png")
			},
		},
		{
			name: "og:image:url then og:image do not duplicate",
			doc:  `<head><meta property="og:image:width" content="10"><meta property="og:image" content="/a.png"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				if len(m.OpenGraph.Images) != 1 {
					t.Fatalf("images = %+v", m.OpenGraph.Images)
				}
				eq(t, m.OpenGraph.Images[0].Width, "10")
			},
		},
		{
			name: "article, video, audio",
			doc: `<head><meta property="article:published_time" content="2026-01-01"><meta property="article:modified_time" content="2026-01-02">
				<meta property="article:author" content="Ana"><meta property="article:section" content="Tech">
				<meta property="article:tag" content="go"><meta property="article:tag" content="seo">
				<meta property="og:video" content="/v.mp4"><meta property="og:video:type" content="video/mp4"><meta property="og:video:width" content="640">
				<meta property="og:video:height" content="360"><meta property="og:video:secure_url" content="https://example.com/v.mp4">
				<meta property="og:audio" content="/a.mp3"><meta property="og:audio:type" content="audio/mpeg"><meta property="og:audio:secure_url" content="https://example.com/a.mp3"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				a := m.OpenGraph.Article
				eq(t, a.PublishedTime, "2026-01-01")
				eq(t, a.ModifiedTime, "2026-01-02")
				eq(t, a.Author, "Ana")
				eq(t, a.Section, "Tech")
				if !reflect.DeepEqual(a.Tags, []string{"go", "seo"}) {
					t.Errorf("tags = %v", a.Tags)
				}
				eq(t, m.OpenGraph.Videos[0].Url, "https://example.com/v.mp4")
				eq(t, m.OpenGraph.Videos[0].Type, "video/mp4")
				eq(t, m.OpenGraph.Videos[0].Height, "360")
				eq(t, m.OpenGraph.Audios[0].Type, "audio/mpeg")
				eq(t, m.OpenGraph.Audios[0].SecureUrl, "https://example.com/a.mp3")
			},
		},
		{
			name: "feeds, oembed, hreflang, canonical, amp, manifest, lang, keywords",
			doc: `<html lang="en-US"><head>
				<link rel="alternate" type="application/rss+xml" title="RSS" href="/feed.xml">
				<link rel="alternate" type="application/atom+xml" href="/atom.xml">
				<link rel="alternate" type="application/json+oembed" href="/oembed?format=json">
				<link rel="alternate" hreflang="id" href="/id/"><link rel="alternate" hreflang="x-default" href="/">
				<link rel="canonical" href="/blog/post"><link rel="amphtml" href="/amp/post"><link rel="manifest" href="/site.webmanifest">
				<meta name="keywords" content="go, seo , ,metadata"><meta name="author" content="Me"><meta name="robots" content="index,follow">
				<meta name="generator" content="Hugo"><meta property="fb:app_id" content="123"><meta name="twitter:image:src" content="/t.png">
				<meta name="twitter:url" content="/tw"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Lang, "en-US")
				eq(t, m.Feeds[0].Href, "https://example.com/feed.xml")
				eq(t, m.Feeds[0].Title, "RSS")
				eq(t, m.Feeds[1].Type, "application/atom+xml")
				eq(t, m.OEmbed[0].Href, "https://example.com/oembed?format=json")
				eq(t, m.Alternates[0].Href, "https://example.com/id/")
				eq(t, m.Alternates[1].Hreflang, "x-default")
				eq(t, m.Canonical, "https://example.com/blog/post")
				eq(t, m.AMP, "https://example.com/amp/post")
				eq(t, m.Manifest, "https://example.com/site.webmanifest")
				if !reflect.DeepEqual(m.Keywords, []string{"go", "seo", "metadata"}) {
					t.Errorf("keywords = %q", m.Keywords)
				}
				eq(t, m.Author, "Me")
				eq(t, m.Robots, "index,follow")
				eq(t, m.Generator, "Hugo")
				eq(t, m.FacebookAppID, "123")
				eq(t, m.Twitter.Image, "https://example.com/t.png")
				eq(t, m.Twitter.Url, "https://example.com/tw")
			},
		},
		{
			name: "meta refresh and content-language",
			doc:  `<head><meta http-equiv="refresh" content="0; URL='/next'"><meta http-equiv="Content-Language" content="id"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.MetaRefresh, "https://example.com/next")
				eq(t, m.Lang, "id")
			},
		},
		{
			name: "render-blocking assets are recorded",
			doc: `<head><link rel="stylesheet" href="/a.css"><link rel="stylesheet" href="/p.css" media="print">
				<link rel="alternate stylesheet" href="/alt.css"><script src="/s.js"></script>
				<script src="/d.js" defer></script><script type="module" src="/m.js"></script><script async src="https://cdn.x.com/a.js"></script></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				var got []string
				for _, a := range m.assetRefs {
					got = append(got, a.kind+":"+a.url+":"+boolStr(a.renderBlocking))
				}
				want := []string{
					"stylesheet:https://example.com/a.css:true",
					"stylesheet:https://example.com/p.css:false",
					"script:https://example.com/s.js:true",
					"script:https://example.com/d.js:false",
					"script:https://example.com/m.js:false",
					"script:https://cdn.x.com/a.js:false",
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("assets =\n%v\nwant\n%v", got, want)
				}
			},
		},
		{
			name: "first value wins and empty values are ignored",
			doc:  `<head><meta name="description" content=""><meta name="description" content="one"><meta name="description" content="two"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Description, "one")
			},
		},
		{
			name: "data URI icon stays as is",
			doc:  `<head><link rel="icon" href="data:image/png;base64,AAAA"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Icons[0].Href, "data:image/png;base64,AAAA")
			},
		},
		{
			name: "unterminated title",
			doc:  `<head><title>Open`,
			check: func(t *testing.T, m *UrlMetadata) {
				eq(t, m.Title, "Open")
			},
		},
		{
			name: "link without href or rel is ignored",
			doc:  `<head><link rel="icon"><link href="/x.png"><link rel="preload" href="/f.woff2"></head>`,
			check: func(t *testing.T, m *UrlMetadata) {
				if len(m.Icons) != 0 || len(m.assetRefs) != 0 {
					t.Errorf("icons=%v assets=%v", m.Icons, m.assetRefs)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.check(t, parse(t, tc.doc, base))
		})
	}
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func eq(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParseHTMLNilBase(t *testing.T) {
	m := parse(t, `<head><link rel="icon" href="/i.png"><meta property="og:image" content="og.png"></head>`, "")
	eq(t, m.Icons[0].Href, "/i.png")
	eq(t, m.OpenGraph.Image, "og.png")
	eq(t, m.Favicon, "")

	m = parse(t, `<head><base href="https://b.example/x/"><link rel="icon" href="i.png"></head>`, "")
	eq(t, m.Icons[0].Href, "https://b.example/x/i.png")

	m = parse(t, `<head><meta name="x" content="y"></head>`, "")
	eq(t, m.Favicon, "")
	m = parse(t, `<head></head>`, "https://a.example/p?q=1")
	eq(t, m.Favicon, "https://a.example/favicon.ico")
}

func TestParseHTMLCharset(t *testing.T) {
	// "Café – Menü" in windows-1252: é=0xE9, en dash=0x96, ü=0xFC.
	win := []byte("<html><head><title>Caf\xe9 \x96 Men\xfc</title></head></html>")
	m, err := ParseHTMLWithContentType(bytes.NewReader(win), nil, "text/html; charset=windows-1252")
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "Café – Menü")
	eq(t, m.Charset, "windows-1252")

	// Declared through <meta charset> only.
	latin := []byte(`<html><head><meta charset="iso-8859-1"><title>Ol` + "\xe1" + `</title></head></html>`)
	m, err = ParseHTML(bytes.NewReader(latin), nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "Olá")

	m = parse(t, "<head><title>日本語</title></head>", "")
	eq(t, m.Title, "日本語")
	eq(t, m.Charset, "utf-8")

	// Undeclared pure ASCII is UTF-8, not the windows-1252 fallback.
	m = parse(t, "<title>Hi</title>", "")
	eq(t, m.Charset, "utf-8")

	// Undeclared non-UTF-8 bytes still fall back to windows-1252.
	m, err = ParseHTML(bytes.NewReader([]byte("<title>Caf\xe9</title>")), nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "Café")
	eq(t, m.Charset, "windows-1252")

	// A multi-byte rune split at the 1024-byte sniff boundary is still UTF-8.
	doc := "<title>" + strings.Repeat("a", 1024-7-1) + "é</title>"
	m = parse(t, doc, "")
	eq(t, m.Charset, "utf-8")
	if !strings.HasSuffix(m.Title, "é") {
		t.Errorf("title tail = %q", m.Title[len(m.Title)-4:])
	}
}

func TestParseHTMLFixtures(t *testing.T) {
	b, err := os.ReadFile("testdata/full.html")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseHTML(bytes.NewReader(b), mustURL(t, "https://shop.example.com/"))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m.Title, "Example Shop — Handmade goods")
	eq(t, m.BestTitle(), "Example Shop")
	eq(t, m.Organization.Name, "Example Shop Ltd")
	eq(t, m.Organization.Logo, "https://shop.example.com/logo.png")
	eq(t, m.BestIcon().Href, "https://shop.example.com/icon.svg")
	if len(m.JSONLD) != 2 {
		t.Errorf("jsonld = %d", len(m.JSONLD))
	}
	if len(m.Warnings) != 1 {
		t.Errorf("warnings = %v", m.Warnings)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestParseHTMLErrors(t *testing.T) {
	if _, err := ParseHTML(nil, nil); err == nil {
		t.Error("nil reader: want error")
	}
	if _, err := ParseHTML(errReader{}, nil); err == nil {
		t.Error("read error: want error")
	}
}

func FuzzParseHTML(f *testing.F) {
	f.Add(`<head><title>x</title><link rel="icon" href="/a"><meta property="og:image" content="b"></head>`)
	f.Add(`<base href="::"><link rel=" icon " href="%zz">`)
	f.Add(`<script type="application/ld+json">{"@graph":[{"@type":"Organization","logo":{"url":"/l"}}]}</script>`)
	f.Add("<meta http-equiv=refresh content=\"0;url=\">")
	base := mustURL(f, "https://example.com/a/b")
	f.Fuzz(func(t *testing.T, doc string) {
		m, err := ParseHTML(strings.NewReader(doc), base)
		if err != nil {
			return
		}
		_ = m.BestIcon()
		_ = m.BestImage()
		_ = Check(m)
	})
}

func BenchmarkParseHTML(b *testing.B) {
	doc, err := os.ReadFile("testdata/full.html")
	if err != nil {
		b.Fatal(err)
	}
	base := mustURL(b, "https://shop.example.com/")
	b.ReportAllocs()
	b.SetBytes(int64(len(doc)))
	for b.Loop() {
		if _, err := ParseHTML(bytes.NewReader(doc), base); err != nil {
			b.Fatal(err)
		}
	}
}
