package urlmetadata

import "encoding/json"

// UrlMetadataIconData is one icon-like <link> found in the document head.
type UrlMetadataIconData struct {
	Rel   string `json:"rel,omitempty"`
	Type  string `json:"type"`
	Href  string `json:"href"`
	Sizes string `json:"sizes,omitempty"`
	Color string `json:"color"`
}

// UrlMetadataIcon keeps the first match per icon kind. Use UrlMetadata.Icons for every icon.
type UrlMetadataIcon struct {
	Icon     UrlMetadataIconData `json:"icon"`
	IconMask UrlMetadataIconData `json:"iconMask"`
	IconAlt  UrlMetadataIconData `json:"iconAlt"`
}

// UrlMetadataOGImage is one og:image entry together with its structured properties.
type UrlMetadataOGImage struct {
	Url       string `json:"url"`
	SecureUrl string `json:"secureUrl,omitempty"`
	Type      string `json:"type,omitempty"`
	Width     string `json:"width,omitempty"`
	Height    string `json:"height,omitempty"`
	Alt       string `json:"alt,omitempty"`
}

// UrlMetadataOGMedia is an og:video or og:audio entry.
type UrlMetadataOGMedia struct {
	Url       string `json:"url"`
	SecureUrl string `json:"secureUrl,omitempty"`
	Type      string `json:"type,omitempty"`
	Width     string `json:"width,omitempty"`
	Height    string `json:"height,omitempty"`
}

// UrlMetadataArticle holds article:* OpenGraph properties.
type UrlMetadataArticle struct {
	PublishedTime string   `json:"publishedTime,omitempty"`
	ModifiedTime  string   `json:"modifiedTime,omitempty"`
	Author        string   `json:"author,omitempty"`
	Section       string   `json:"section,omitempty"`
	Tags          []string `json:"tags,omitempty"`
}

type UrlMetadataOpenGraph struct {
	Url            string               `json:"url"`
	Locale         string               `json:"locale"`
	Title          string               `json:"title"`
	Type           string               `json:"type"`
	Description    string               `json:"description"`
	Image          string               `json:"image"`
	ImageType      string               `json:"imageType"`
	ImageAlt       string               `json:"imageAlt"`
	ImageWidth     string               `json:"imageWidth"`
	ImageHeight    string               `json:"imageHeight"`
	ImageSecureUrl string               `json:"imageSecureUrl"`
	SiteName       string               `json:"siteName"`
	Images         []UrlMetadataOGImage `json:"images,omitempty"`
	Videos         []UrlMetadataOGMedia `json:"videos,omitempty"`
	Audios         []UrlMetadataOGMedia `json:"audios,omitempty"`
	Article        UrlMetadataArticle   `json:"article"`
}

type UrlMetadataTwitter struct {
	Url           string         `json:"url"`
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	Image         string         `json:"image"`
	ImageAlt      string         `json:"imageAlt"`
	SiteName      string         `json:"siteName"`
	Card          string         `json:"card"`
	Creator       string         `json:"creator"`
	CreatorId     string         `json:"creatorId"`
	AppIphone     UrlMetadataApp `json:"appIphone"`
	AppIpad       UrlMetadataApp `json:"appIpad"`
	AppGooglePlay UrlMetadataApp `json:"appGooglePlay"`
}

type UrlMetadataApp struct {
	Id   string `json:"id"`
	Name string `json:"name"`
	Url  string `json:"url"`
}

type UrlMetadataMsApp struct {
	TileImage string `json:"tileImage"`
	TileColor string `json:"tileColor"`
}

type UrlMetadataAppleApp struct {
	AppleMobileWebAppCapable        string `json:"appleMobileWebAppCapable"`
	AppleMobileWebAppStatusBarStyle string `json:"appleMobileWebAppStatusBarStyle"`
	AppleMobileWebAppTitle          string `json:"appleMobileWebAppTitle"`
	AppleMobileWebAppIcon           string `json:"appleMobileWebAppIcon"`
}

// UrlMetadataLink is a typed <link> such as a feed or an oEmbed endpoint.
type UrlMetadataLink struct {
	Type  string `json:"type,omitempty"`
	Title string `json:"title,omitempty"`
	Href  string `json:"href"`
}

// UrlMetadataAlternate is a <link rel="alternate" hreflang="..."> entry.
type UrlMetadataAlternate struct {
	Hreflang string `json:"hreflang"`
	Href     string `json:"href"`
}

// UrlMetadataOrganization is taken from JSON-LD Organization / WebSite / LocalBusiness nodes.
type UrlMetadataOrganization struct {
	Type string `json:"type,omitempty"`
	Name string `json:"name,omitempty"`
	Url  string `json:"url,omitempty"`
	Logo string `json:"logo,omitempty"`
}

// UrlMetadataImageInfo is the result of probing an image URL.
type UrlMetadataImageInfo struct {
	Url         string  `json:"url"`
	OK          bool    `json:"ok"`
	Status      int     `json:"status,omitempty"`
	ContentType string  `json:"contentType,omitempty"`
	Width       int     `json:"width,omitempty"`
	Height      int     `json:"height,omitempty"`
	Size        int64   `json:"size,omitempty"`
	TotalMs     float64 `json:"totalMs"`
	Error       string  `json:"error,omitempty"`
}

type UrlMetadata struct {
	// URL is the final URL the document was served from (after redirects).
	URL         string                `json:"url,omitempty"`
	StatusCode  int                   `json:"statusCode,omitempty"`
	ContentType string                `json:"contentType,omitempty"`
	Icon        UrlMetadataIcon       `json:"icon"`
	Icons       []UrlMetadataIconData `json:"icons,omitempty"`
	// Favicon is {origin}/favicon.ico, set only when the document declares no icon link.
	Favicon       string                  `json:"favicon,omitempty"`
	Title         string                  `json:"title"`
	Description   string                  `json:"description"`
	Keywords      []string                `json:"keywords,omitempty"`
	Author        string                  `json:"author,omitempty"`
	Robots        string                  `json:"robots,omitempty"`
	Generator     string                  `json:"generator,omitempty"`
	Lang          string                  `json:"lang,omitempty"`
	Charset       string                  `json:"charset,omitempty"`
	Canonical     string                  `json:"canonical,omitempty"`
	AMP           string                  `json:"amp,omitempty"`
	Manifest      string                  `json:"manifest,omitempty"`
	MetaRefresh   string                  `json:"metaRefresh,omitempty"`
	FacebookAppID string                  `json:"facebookAppId,omitempty"`
	Alternates    []UrlMetadataAlternate  `json:"alternates,omitempty"`
	Feeds         []UrlMetadataLink       `json:"feeds,omitempty"`
	OEmbed        []UrlMetadataLink       `json:"oembed,omitempty"`
	OpenGraph     UrlMetadataOpenGraph    `json:"openGraph"`
	Twitter       UrlMetadataTwitter      `json:"twitter"`
	JSONLD        []json.RawMessage       `json:"jsonLd,omitempty"`
	Organization  UrlMetadataOrganization `json:"organization"`
	Body          string                  `json:"body"`
	ViewPort      string                  `json:"viewPort"`
	ThemeColor    string                  `json:"themeColor"`
	ColorScheme   string                  `json:"colorScheme"`
	AppleApp      UrlMetadataAppleApp     `json:"appleApp"`
	MsApp         UrlMetadataMsApp        `json:"msApp"`
	HostName      string                  `json:"hostName"`

	// Fetch-only fields, filled by Parse.
	LastModified string                `json:"lastModified,omitempty"`
	XRobotsTag   string                `json:"xRobotsTag,omitempty"`
	Truncated    bool                  `json:"truncated,omitempty"`
	WebManifest  *UrlMetadataManifest  `json:"webManifest,omitempty"`
	ImageInfo    *UrlMetadataImageInfo `json:"imageInfo,omitempty"`
	IconInfo     *UrlMetadataImageInfo `json:"iconInfo,omitempty"`
	Network      *UrlMetadataNetwork   `json:"network,omitempty"`
	Assets       []AssetInfo           `json:"assets,omitempty"`
	Warnings     []string              `json:"warnings,omitempty"`

	// internal parse state
	assetRefs []assetRef
}

type assetRef struct {
	url            string
	kind           string
	renderBlocking bool
}

func (m *UrlMetadata) warn(s string) { m.Warnings = append(m.Warnings, s) }
