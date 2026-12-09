package urlmetadata

import (
	"net/url"
	"path"
	"strconv"
	"strings"
)

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

// BestTitle returns og:title, twitter:title, <title>, apple-mobile-web-app-title or og:site_name,
// whichever is set first.
func (m *UrlMetadata) BestTitle() string {
	return firstNonEmpty(m.OpenGraph.Title, m.Twitter.Title, m.Title, m.AppleApp.AppleMobileWebAppTitle, m.OpenGraph.SiteName)
}

// BestDescription returns og:description, twitter:description or the meta description.
func (m *UrlMetadata) BestDescription() string {
	return firstNonEmpty(m.OpenGraph.Description, m.Twitter.Description, m.Description)
}

// BestSiteName returns og:site_name, the JSON-LD organization name, the apple web app title or the
// host name without "www.".
func (m *UrlMetadata) BestSiteName() string {
	host := ""
	if u, err := url.Parse(m.URL); err == nil {
		host = strings.TrimPrefix(u.Hostname(), "www.")
	}
	return firstNonEmpty(m.OpenGraph.SiteName, m.Organization.Name, m.AppleApp.AppleMobileWebAppTitle, host)
}

func probedBad(info *UrlMetadataImageInfo, u string) bool {
	return info != nil && info.Url == u && !info.OK
}

// BestImage returns a preview image: og:image (its secure_url when the image is plain http),
// twitter:image, the JSON-LD logo, or the largest apple-touch-icon. Images a probe found broken
// are skipped.
func (m *UrlMetadata) BestImage() string {
	og := m.OpenGraph
	var cands []string
	for _, img := range og.Images {
		if strings.HasPrefix(img.Url, "http://") && img.SecureUrl != "" {
			cands = append(cands, img.SecureUrl)
		}
		cands = append(cands, img.Url)
	}
	if len(og.Images) == 0 {
		if strings.HasPrefix(og.Image, "http://") && og.ImageSecureUrl != "" {
			cands = append(cands, og.ImageSecureUrl)
		}
		cands = append(cands, og.Image)
	}
	cands = append(cands, m.Twitter.Image, m.Organization.Logo)
	var apple *UrlMetadataIconData
	for i, ic := range m.Icons {
		if strings.Contains(ic.Rel, "apple-touch-icon") && (apple == nil || iconScore(ic) > iconScore(*apple)) {
			apple = &m.Icons[i]
		}
	}
	if apple != nil {
		cands = append(cands, apple.Href)
	}
	for _, c := range cands {
		if c != "" && !probedBad(m.ImageInfo, c) {
			return c
		}
	}
	return ""
}

// iconScore ranks icons: vector (SVG or sizes="any") first, then the largest declared size.
func iconScore(ic UrlMetadataIconData) int {
	if strings.EqualFold(ic.Sizes, "any") || strings.Contains(strings.ToLower(ic.Type), "svg") ||
		strings.EqualFold(path.Ext(strings.SplitN(ic.Href, "?", 2)[0]), ".svg") {
		return 10000
	}
	best := 0
	for _, s := range strings.Fields(strings.ToLower(ic.Sizes)) {
		if s == "any" {
			return 10000
		}
		w, h, ok := strings.Cut(s, "x")
		if !ok {
			continue
		}
		wi, _ := strconv.Atoi(w)
		hi, _ := strconv.Atoi(h)
		if d := max(wi, hi); d > best {
			best = d
		}
	}
	if best == 0 {
		if strings.Contains(ic.Rel, "apple-touch-icon") {
			return 180 // Apple's default size
		}
		return 16
	}
	return best
}

// IconSize returns the largest pixel size declared in an icon's sizes attribute (0 if none, 10000
// for vector icons).
func IconSize(ic UrlMetadataIconData) int {
	if strings.TrimSpace(ic.Sizes) == "" && !strings.Contains(strings.ToLower(ic.Type), "svg") {
		return 0
	}
	return iconScore(ic)
}

// BestIcon returns the best icon for display: vector icons first, then the largest declared size;
// mask-icons (monochrome) are skipped. It falls back to the largest Web App Manifest icon (when
// fetched) and then to the /favicon.ico fallback. It returns nil when nothing is known.
func (m *UrlMetadata) BestIcon() *UrlMetadataIconData {
	var best *UrlMetadataIconData
	for i, ic := range m.Icons {
		if strings.Contains(ic.Rel, "mask-icon") || ic.Href == "" || probedBad(m.IconInfo, ic.Href) {
			continue
		}
		if best == nil || iconScore(ic) > iconScore(*best) {
			best = &m.Icons[i]
		}
	}
	if best != nil {
		c := *best
		return &c
	}
	if m.WebManifest != nil {
		var mb *UrlMetadataIconData
		for _, mi := range m.WebManifest.Icons {
			if strings.Contains(mi.Purpose, "monochrome") || mi.Src == "" || probedBad(m.IconInfo, mi.Src) {
				continue
			}
			ic := UrlMetadataIconData{Rel: "manifest", Type: mi.Type, Href: mi.Src, Sizes: mi.Sizes}
			if mb == nil || iconScore(ic) > iconScore(*mb) {
				mb = &ic
			}
		}
		if mb != nil {
			return mb
		}
	}
	if m.Favicon != "" && !probedBad(m.IconInfo, m.Favicon) {
		return &UrlMetadataIconData{Rel: "icon", Href: m.Favicon}
	}
	return nil
}

func (m *UrlMetadata) bestIconURL() string {
	if ic := m.BestIcon(); ic != nil {
		return ic.Href
	}
	return ""
}
