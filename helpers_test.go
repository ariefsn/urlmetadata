package urlmetadata

import "testing"

func TestBestTextHelpers(t *testing.T) {
	m := &UrlMetadata{URL: "https://www.example.com/x"}
	eq(t, m.BestTitle(), "")
	eq(t, m.BestSiteName(), "example.com")

	m.OpenGraph.SiteName = "Site"
	eq(t, m.BestTitle(), "Site")
	m.AppleApp.AppleMobileWebAppTitle = "Apple"
	eq(t, m.BestTitle(), "Apple")
	m.Title = " Title "
	eq(t, m.BestTitle(), "Title")
	m.Twitter.Title = "TW"
	eq(t, m.BestTitle(), "TW")
	m.OpenGraph.Title = "OG"
	eq(t, m.BestTitle(), "OG")

	m.Description = "d"
	eq(t, m.BestDescription(), "d")
	m.Twitter.Description = "td"
	eq(t, m.BestDescription(), "td")
	m.OpenGraph.Description = "od"
	eq(t, m.BestDescription(), "od")

	m2 := &UrlMetadata{Organization: UrlMetadataOrganization{Name: "Org"}}
	eq(t, m2.BestSiteName(), "Org")
	eq(t, m.BestSiteName(), "Site")
}

func TestBestImage(t *testing.T) {
	m := &UrlMetadata{}
	eq(t, m.BestImage(), "")

	m.Icons = []UrlMetadataIconData{
		{Rel: "apple-touch-icon", Href: "https://e.com/a120.png", Sizes: "120x120"},
		{Rel: "apple-touch-icon", Href: "https://e.com/a.png"},
		{Rel: "icon", Href: "https://e.com/i.png", Sizes: "512x512"},
	}
	eq(t, m.BestImage(), "https://e.com/a.png") // apple default size 180 beats 120

	m.Organization.Logo = "https://e.com/logo.png"
	eq(t, m.BestImage(), "https://e.com/logo.png")
	m.Twitter.Image = "https://e.com/tw.png"
	eq(t, m.BestImage(), "https://e.com/tw.png")

	// Legacy flat fields only (no Images slice), plain http with secure_url.
	m.OpenGraph.Image = "http://e.com/og.png"
	m.OpenGraph.ImageSecureUrl = "https://e.com/og.png"
	eq(t, m.BestImage(), "https://e.com/og.png")

	m.OpenGraph.Images = []UrlMetadataOGImage{{Url: "http://e.com/1.png", SecureUrl: "https://s.e.com/1.png"}, {Url: "https://e.com/2.png"}}
	eq(t, m.BestImage(), "https://s.e.com/1.png")

	// A failed probe skips the candidate.
	m.ImageInfo = &UrlMetadataImageInfo{Url: "https://s.e.com/1.png", OK: false}
	eq(t, m.BestImage(), "http://e.com/1.png")
}

func TestBestIcon(t *testing.T) {
	m := &UrlMetadata{}
	if m.BestIcon() != nil {
		t.Fatal("want nil")
	}
	m.Favicon = "https://e.com/favicon.ico"
	eq(t, m.BestIcon().Href, "https://e.com/favicon.ico")
	m.IconInfo = &UrlMetadataImageInfo{Url: "https://e.com/favicon.ico"}
	if m.BestIcon() != nil {
		t.Error("broken favicon should not be returned")
	}

	m.WebManifest = &UrlMetadataManifest{Icons: []ManifestIcon{
		{Src: "https://e.com/192.png", Sizes: "192x192"},
		{Src: "https://e.com/mono.png", Sizes: "1024x1024", Purpose: "monochrome"},
		{Src: "https://e.com/512.png", Sizes: "512x512"},
	}}
	ic := m.BestIcon()
	eq(t, ic.Href, "https://e.com/512.png")
	eq(t, ic.Rel, "manifest")

	m.Icons = []UrlMetadataIconData{
		{Rel: "mask-icon", Href: "https://e.com/mask.svg"},
		{Rel: "icon", Href: "https://e.com/16.png", Sizes: "16x16"},
		{Rel: "icon", Href: "https://e.com/multi.ico", Sizes: "16x16 48x48"},
		{Rel: "icon", Href: ""},
	}
	eq(t, m.BestIcon().Href, "https://e.com/multi.ico")
	m.Icons = append(m.Icons, UrlMetadataIconData{Rel: "icon", Href: "https://e.com/i.svg?v=2"})
	eq(t, m.BestIcon().Href, "https://e.com/i.svg?v=2")

	// Returned value is a copy.
	m.BestIcon().Href = "changed"
	eq(t, m.Icons[4].Href, "https://e.com/i.svg?v=2")
}

func TestIconSize(t *testing.T) {
	tests := []struct {
		ic   UrlMetadataIconData
		want int
	}{
		{UrlMetadataIconData{}, 0},
		{UrlMetadataIconData{Sizes: "32x32"}, 32},
		{UrlMetadataIconData{Sizes: "16x16 64X48"}, 64},
		{UrlMetadataIconData{Sizes: "any"}, 10000},
		{UrlMetadataIconData{Sizes: "16x16 any"}, 10000},
		{UrlMetadataIconData{Type: "image/svg+xml"}, 10000},
		{UrlMetadataIconData{Sizes: "bogus"}, 16},
	}
	for _, tc := range tests {
		if got := IconSize(tc.ic); got != tc.want {
			t.Errorf("IconSize(%+v) = %d, want %d", tc.ic, got, tc.want)
		}
	}
}
