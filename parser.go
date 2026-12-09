package urlmetadata

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// ParseHTML reads the document's <head> from r and stops at <body>. base is the URL the page was
// served from (after redirects); relative URLs in the result are resolved against it, honouring
// <base href>. A nil base leaves URLs as written. The character encoding is sniffed from the
// document (BOM, <meta charset>); use ParseHTMLWithContentType to pass the Content-Type header.
func ParseHTML(r io.Reader, base *url.URL) (*UrlMetadata, error) {
	return ParseHTMLWithContentType(r, base, "")
}

// ParseHTMLWithContentType is ParseHTML with the response's Content-Type header, which is used to
// pick the character encoding (e.g. "text/html; charset=windows-1252").
func ParseHTMLWithContentType(r io.Reader, base *url.URL, contentType string) (*UrlMetadata, error) {
	if r == nil {
		return nil, errors.New("urlmetadata: nil reader")
	}
	br := bufio.NewReaderSize(r, 1024)
	peek, err := br.Peek(1024)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return nil, err
	}
	enc, name, certain := charset.DetermineEncoding(peek, contentType)
	// Without a declaration the HTML spec falls back to windows-1252; prefer UTF-8 when the bytes
	// are valid UTF-8 (pure ASCII included).
	if !certain && validUTF8Prefix(peek) {
		name = "utf-8"
	}

	var src io.Reader = br
	if name != "utf-8" {
		src = enc.NewDecoder().Reader(br)
	}

	p := &parser{m: new(UrlMetadata), base: base}
	p.m.Charset = name
	if err := p.run(src); err != nil {
		return nil, err
	}
	p.finish()
	return p.m, nil
}

type parser struct {
	m        *UrlMetadata
	base     *url.URL
	baseHref string

	titleDone bool
	inTitle   bool
	title     strings.Builder

	inJSONLD bool
	jsonld   strings.Builder
}

func (p *parser) run(r io.Reader) error {
	z := html.NewTokenizer(r)
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if errors.Is(z.Err(), io.EOF) {
				return nil
			}
			return z.Err()
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data == "body" {
				return nil
			}
			p.startTag(t, tt == html.SelfClosingTagToken)
		case html.EndTagToken:
			t := z.Token()
			switch t.Data {
			case "title":
				if p.inTitle {
					p.inTitle = false
					p.titleDone = true
					p.m.Title = collapseSpace(p.title.String())
				}
			case "script":
				if p.inJSONLD {
					p.inJSONLD = false
					p.addJSONLD(p.jsonld.String())
					p.jsonld.Reset()
				}
			}
		case html.TextToken:
			if p.inTitle {
				p.title.Write(z.Text())
			} else if p.inJSONLD {
				p.jsonld.Write(z.Text())
			}
		}
	}
}

func (p *parser) startTag(t html.Token, selfClosing bool) {
	switch t.Data {
	case "html":
		if v := attr(t, "lang"); v != "" && p.m.Lang == "" {
			p.m.Lang = strings.TrimSpace(v)
		}
	case "base":
		if v := strings.TrimSpace(attr(t, "href")); v != "" && p.baseHref == "" {
			p.baseHref = v
		}
	case "title":
		if !p.titleDone && !selfClosing {
			p.inTitle = true
			p.title.Reset()
		}
	case "meta":
		p.meta(t)
	case "link":
		p.link(t)
	case "script":
		typ := strings.ToLower(strings.TrimSpace(attr(t, "type")))
		if strings.Contains(typ, "ld+json") {
			if !selfClosing {
				p.inJSONLD = true
				p.jsonld.Reset()
			}
			return
		}
		if src := strings.TrimSpace(attr(t, "src")); src != "" {
			blocking := !hasAttr(t, "async") && !hasAttr(t, "defer") && typ != "module"
			p.m.assetRefs = append(p.m.assetRefs, assetRef{url: src, kind: "script", renderBlocking: blocking})
		}
	}
}

func (p *parser) meta(t html.Token) {
	content := attr(t, "content")
	if eq := strings.ToLower(strings.TrimSpace(attr(t, "http-equiv"))); eq != "" {
		switch eq {
		case "refresh":
			if u := parseRefresh(content); u != "" && p.m.MetaRefresh == "" {
				p.m.MetaRefresh = u
			}
		case "content-language":
			if p.m.Lang == "" {
				p.m.Lang = strings.TrimSpace(content)
			}
		}
	}

	seen := map[string]bool{}
	for _, key := range []string{"property", "name"} {
		k := strings.ToLower(strings.TrimSpace(attr(t, key)))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		if h, ok := metaHandlers[k]; ok {
			h(p.m, strings.TrimSpace(content))
		}
	}
}

func (p *parser) link(t html.Token) {
	href := strings.TrimSpace(attr(t, "href"))
	if href == "" {
		return
	}
	rels := strings.Fields(strings.ToLower(attr(t, "rel")))
	if len(rels) == 0 {
		return
	}
	has := func(s string) bool { return slices.Contains(rels, s) }
	typ := strings.TrimSpace(attr(t, "type"))
	ltyp := strings.ToLower(typ)

	isIcon := has("icon") || has("apple-touch-icon") || has("apple-touch-icon-precomposed") || has("mask-icon")
	if isIcon {
		d := UrlMetadataIconData{
			Rel:   strings.Join(rels, " "),
			Type:  typ,
			Href:  href,
			Sizes: strings.TrimSpace(attr(t, "sizes")),
			Color: strings.TrimSpace(attr(t, "color")),
		}
		p.m.Icons = append(p.m.Icons, d)
		legacy := UrlMetadataIconData{Type: d.Type, Href: d.Href, Color: d.Color}
		switch {
		case has("mask-icon"):
			if p.m.Icon.IconMask.Href == "" {
				p.m.Icon.IconMask = legacy
			}
		case has("apple-touch-icon"), has("apple-touch-icon-precomposed"):
			setFirst(&p.m.AppleApp.AppleMobileWebAppIcon, href)
		case has("alternate") && has("icon"):
			if p.m.Icon.IconAlt.Href == "" {
				p.m.Icon.IconAlt = legacy
			}
		case has("icon"):
			if p.m.Icon.Icon.Href == "" {
				p.m.Icon.Icon = legacy
			}
		}
		return
	}

	switch {
	case has("canonical"):
		setFirst(&p.m.Canonical, href)
	case has("amphtml"):
		setFirst(&p.m.AMP, href)
	case has("manifest"):
		setFirst(&p.m.Manifest, href)
	case has("stylesheet") && !has("alternate"):
		media := strings.ToLower(strings.TrimSpace(attr(t, "media")))
		blocking := media == "" || media == "all" || media == "screen"
		p.m.assetRefs = append(p.m.assetRefs, assetRef{url: href, kind: "stylesheet", renderBlocking: blocking})
	case has("alternate"):
		title := strings.TrimSpace(attr(t, "title"))
		switch {
		case strings.Contains(ltyp, "oembed"):
			p.m.OEmbed = append(p.m.OEmbed, UrlMetadataLink{Type: typ, Title: title, Href: href})
		case strings.Contains(ltyp, "rss"), strings.Contains(ltyp, "atom"), strings.Contains(ltyp, "feed+json"):
			p.m.Feeds = append(p.m.Feeds, UrlMetadataLink{Type: typ, Title: title, Href: href})
		default:
			if hl := strings.TrimSpace(attr(t, "hreflang")); hl != "" {
				p.m.Alternates = append(p.m.Alternates, UrlMetadataAlternate{Hreflang: hl, Href: href})
			}
		}
	}
}

func (p *parser) addJSONLD(s string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return
	}
	if !json.Valid([]byte(s)) {
		p.m.warn("invalid JSON-LD block ignored")
		return
	}
	p.m.JSONLD = append(p.m.JSONLD, json.RawMessage(s))
}

// finish runs after tokenizing: JSON-LD extraction, URL resolution and the favicon fallback.
func (p *parser) finish() {
	m := p.m
	if p.inTitle { // unterminated <title>
		m.Title = collapseSpace(p.title.String())
	}
	extractOrganization(m)

	eff := p.base
	if p.baseHref != "" {
		if bu, err := url.Parse(p.baseHref); err == nil {
			if eff != nil {
				eff = eff.ResolveReference(bu)
			} else if bu.IsAbs() {
				eff = bu
			}
		}
	}
	res := func(s *string) { *s = resolve(eff, *s) }

	for i := range m.Icons {
		res(&m.Icons[i].Href)
	}
	res(&m.Icon.Icon.Href)
	res(&m.Icon.IconMask.Href)
	res(&m.Icon.IconAlt.Href)
	res(&m.AppleApp.AppleMobileWebAppIcon)
	res(&m.MsApp.TileImage)

	og := &m.OpenGraph
	res(&og.Url)
	res(&og.Image)
	res(&og.ImageSecureUrl)
	for i := range og.Images {
		res(&og.Images[i].Url)
		res(&og.Images[i].SecureUrl)
	}
	for i := range og.Videos {
		res(&og.Videos[i].Url)
		res(&og.Videos[i].SecureUrl)
	}
	for i := range og.Audios {
		res(&og.Audios[i].Url)
		res(&og.Audios[i].SecureUrl)
	}
	res(&m.Twitter.Image)
	res(&m.Twitter.Url)
	res(&m.Canonical)
	res(&m.AMP)
	res(&m.Manifest)
	res(&m.MetaRefresh)
	res(&m.Organization.Url)
	res(&m.Organization.Logo)
	for i := range m.Alternates {
		res(&m.Alternates[i].Href)
	}
	for i := range m.Feeds {
		res(&m.Feeds[i].Href)
	}
	for i := range m.OEmbed {
		res(&m.OEmbed[i].Href)
	}
	for i := range m.assetRefs {
		res(&m.assetRefs[i].url)
	}

	// Browsers fall back to {origin}/favicon.ico when no rel="icon" link exists.
	hasIcon := false
	for _, ic := range m.Icons {
		for r := range strings.FieldsSeq(ic.Rel) {
			if r == "icon" {
				hasIcon = true
			}
		}
	}
	origin := p.base
	if origin == nil {
		origin = eff
	}
	if !hasIcon && origin != nil && (origin.Scheme == "http" || origin.Scheme == "https") && origin.Host != "" {
		m.Favicon = origin.Scheme + "://" + origin.Host + "/favicon.ico"
	}
}

func resolve(base *url.URL, s string) string {
	s = strings.TrimSpace(s)
	if s == "" || base == nil {
		return s
	}
	ref, err := url.Parse(s)
	if err != nil {
		return s
	}
	return base.ResolveReference(ref).String()
}

// parseRefresh extracts the URL from a meta refresh value such as "0; url=/next".
func parseRefresh(content string) string {
	_, rest, ok := strings.Cut(content, ";")
	if !ok {
		_, rest, ok = strings.Cut(content, ",")
		if !ok {
			return ""
		}
	}
	rest = strings.TrimSpace(rest)
	if len(rest) >= 4 && strings.EqualFold(rest[:3], "url") {
		rest = strings.TrimSpace(rest[3:])
		rest = strings.TrimPrefix(rest, "=")
		rest = strings.TrimSpace(rest)
	}
	rest = strings.Trim(rest, `'"`)
	return strings.TrimSpace(rest)
}

func attr(t html.Token, key string) string {
	for _, a := range t.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasAttr(t html.Token, key string) bool {
	for _, a := range t.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

// validUTF8Prefix reports whether b is valid UTF-8, ignoring a rune cut off at the end.
func validUTF8Prefix(b []byte) bool {
	for i := 0; i < utf8.UTFMax && len(b) > 0; i++ {
		if utf8.Valid(b) {
			return true
		}
		b = b[:len(b)-1]
	}
	return utf8.Valid(b)
}

func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

func setFirst(dst *string, v string) {
	if *dst == "" && v != "" {
		*dst = v
	}
}
