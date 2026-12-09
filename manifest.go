package urlmetadata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ManifestIcon is one entry of a Web App Manifest "icons" array.
type ManifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes,omitempty"`
	Type    string `json:"type,omitempty"`
	Purpose string `json:"purpose,omitempty"`
}

// UrlMetadataManifest is the subset of a Web App Manifest relevant to previews.
type UrlMetadataManifest struct {
	Name            string         `json:"name,omitempty"`
	ShortName       string         `json:"short_name,omitempty"`
	Description     string         `json:"description,omitempty"`
	StartURL        string         `json:"start_url,omitempty"`
	Display         string         `json:"display,omitempty"`
	ThemeColor      string         `json:"theme_color,omitempty"`
	BackgroundColor string         `json:"background_color,omitempty"`
	Icons           []ManifestIcon `json:"icons,omitempty"`
}

const maxManifestBytes = 256 << 10

// FetchManifest downloads and decodes a Web App Manifest (at most 256 KiB). A nil client means the
// shared SafeClient. Icon src and start_url are resolved against manifestURL.
func FetchManifest(ctx context.Context, client *http.Client, manifestURL string) (*UrlMetadataManifest, error) {
	u, err := url.Parse(manifestURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%w: manifest %q", ErrInvalidURL, manifestURL)
	}
	opt := UrlMetadataParseOptions{Client: client, NoTrace: true}
	opt.defaults()
	fr, err := fetch(ctx, u, opt, maxManifestBytes, "application/manifest+json,application/json;q=0.9,*/*;q=0.5")
	if err != nil {
		return nil, err
	}
	var wm UrlMetadataManifest
	if err := json.Unmarshal(fr.body, &wm); err != nil {
		return nil, fmt.Errorf("urlmetadata: manifest JSON: %w", err)
	}
	wm.resolve(fr.res.Request.URL.String())
	return &wm, nil
}

func (wm *UrlMetadataManifest) resolve(base string) {
	b, err := url.Parse(base)
	if err != nil {
		return
	}
	for i := range wm.Icons {
		wm.Icons[i].Src = resolve(b, wm.Icons[i].Src)
	}
	if wm.StartURL != "" {
		wm.StartURL = resolve(b, wm.StartURL)
	}
	wm.Name = strings.TrimSpace(wm.Name)
	wm.ShortName = strings.TrimSpace(wm.ShortName)
}
