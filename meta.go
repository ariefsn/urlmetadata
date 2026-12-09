package urlmetadata

import "strings"

type metaHandler func(m *UrlMetadata, v string)

func first(get func(m *UrlMetadata) *string) metaHandler {
	return func(m *UrlMetadata, v string) { setFirst(get(m), v) }
}

// lastImage returns the og:image entry structured properties attach to, creating one if needed.
func lastImage(m *UrlMetadata) *UrlMetadataOGImage {
	if len(m.OpenGraph.Images) == 0 {
		m.OpenGraph.Images = append(m.OpenGraph.Images, UrlMetadataOGImage{})
	}
	return &m.OpenGraph.Images[len(m.OpenGraph.Images)-1]
}

func lastMedia(list *[]UrlMetadataOGMedia) *UrlMetadataOGMedia {
	if len(*list) == 0 {
		*list = append(*list, UrlMetadataOGMedia{})
	}
	return &(*list)[len(*list)-1]
}

func newImage(m *UrlMetadata, v string) {
	if v == "" {
		return
	}
	og := &m.OpenGraph
	// og:image after og:image:url for the same image would duplicate; only append when the last
	// entry already has a URL.
	if n := len(og.Images); n > 0 && og.Images[n-1].Url == "" {
		og.Images[n-1].Url = v
	} else {
		og.Images = append(og.Images, UrlMetadataOGImage{Url: v})
	}
	setFirst(&og.Image, v)
}

func imageProp(set func(img *UrlMetadataOGImage, v string), legacy func(og *UrlMetadataOpenGraph) *string) metaHandler {
	return func(m *UrlMetadata, v string) {
		if v == "" {
			return
		}
		img := lastImage(m)
		set(img, v)
		// Legacy flat fields describe the first image only.
		if len(m.OpenGraph.Images) == 1 && legacy != nil {
			setFirst(legacy(&m.OpenGraph), v)
		}
	}
}

func newMedia(list func(og *UrlMetadataOpenGraph) *[]UrlMetadataOGMedia) metaHandler {
	return func(m *UrlMetadata, v string) {
		if v == "" {
			return
		}
		l := list(&m.OpenGraph)
		if n := len(*l); n > 0 && (*l)[n-1].Url == "" {
			(*l)[n-1].Url = v
			return
		}
		*l = append(*l, UrlMetadataOGMedia{Url: v})
	}
}

func mediaProp(list func(og *UrlMetadataOpenGraph) *[]UrlMetadataOGMedia, set func(md *UrlMetadataOGMedia, v string)) metaHandler {
	return func(m *UrlMetadata, v string) {
		if v == "" {
			return
		}
		set(lastMedia(list(&m.OpenGraph)), v)
	}
}

func videos(og *UrlMetadataOpenGraph) *[]UrlMetadataOGMedia { return &og.Videos }
func audios(og *UrlMetadataOpenGraph) *[]UrlMetadataOGMedia { return &og.Audios }

// metaHandlers maps a lowercased meta name/property to the field it fills. The first non-empty
// value wins for scalar fields.
var metaHandlers = map[string]metaHandler{
	// Root
	"description":  first(func(m *UrlMetadata) *string { return &m.Description }),
	"author":       first(func(m *UrlMetadata) *string { return &m.Author }),
	"robots":       first(func(m *UrlMetadata) *string { return &m.Robots }),
	"generator":    first(func(m *UrlMetadata) *string { return &m.Generator }),
	"hostname":     first(func(m *UrlMetadata) *string { return &m.HostName }),
	"theme-color":  first(func(m *UrlMetadata) *string { return &m.ThemeColor }),
	"color-scheme": first(func(m *UrlMetadata) *string { return &m.ColorScheme }),
	"viewport":     first(func(m *UrlMetadata) *string { return &m.ViewPort }),
	"fb:app_id":    first(func(m *UrlMetadata) *string { return &m.FacebookAppID }),
	"keywords": func(m *UrlMetadata, v string) {
		if len(m.Keywords) > 0 {
			return
		}
		for _, k := range strings.Split(v, ",") {
			if k = strings.TrimSpace(k); k != "" {
				m.Keywords = append(m.Keywords, k)
			}
		}
	},

	// OpenGraph
	"og:url":         first(func(m *UrlMetadata) *string { return &m.OpenGraph.Url }),
	"og:locale":      first(func(m *UrlMetadata) *string { return &m.OpenGraph.Locale }),
	"og:title":       first(func(m *UrlMetadata) *string { return &m.OpenGraph.Title }),
	"og:type":        first(func(m *UrlMetadata) *string { return &m.OpenGraph.Type }),
	"og:description": first(func(m *UrlMetadata) *string { return &m.OpenGraph.Description }),
	"og:site_name":   first(func(m *UrlMetadata) *string { return &m.OpenGraph.SiteName }),
	"og:image":       newImage,
	"og:image:url":   newImage,
	"og:image:secure_url": imageProp(func(i *UrlMetadataOGImage, v string) { setFirst(&i.SecureUrl, v) },
		func(og *UrlMetadataOpenGraph) *string { return &og.ImageSecureUrl }),
	"og:image:type": imageProp(func(i *UrlMetadataOGImage, v string) { setFirst(&i.Type, v) },
		func(og *UrlMetadataOpenGraph) *string { return &og.ImageType }),
	"og:image:width": imageProp(func(i *UrlMetadataOGImage, v string) { setFirst(&i.Width, v) },
		func(og *UrlMetadataOpenGraph) *string { return &og.ImageWidth }),
	"og:image:height": imageProp(func(i *UrlMetadataOGImage, v string) { setFirst(&i.Height, v) },
		func(og *UrlMetadataOpenGraph) *string { return &og.ImageHeight }),
	"og:image:alt": imageProp(func(i *UrlMetadataOGImage, v string) { setFirst(&i.Alt, v) },
		func(og *UrlMetadataOpenGraph) *string { return &og.ImageAlt }),
	"og:video":            newMedia(videos),
	"og:video:url":        newMedia(videos),
	"og:video:secure_url": mediaProp(videos, func(md *UrlMetadataOGMedia, v string) { setFirst(&md.SecureUrl, v) }),
	"og:video:type":       mediaProp(videos, func(md *UrlMetadataOGMedia, v string) { setFirst(&md.Type, v) }),
	"og:video:width":      mediaProp(videos, func(md *UrlMetadataOGMedia, v string) { setFirst(&md.Width, v) }),
	"og:video:height":     mediaProp(videos, func(md *UrlMetadataOGMedia, v string) { setFirst(&md.Height, v) }),
	"og:audio":            newMedia(audios),
	"og:audio:url":        newMedia(audios),
	"og:audio:secure_url": mediaProp(audios, func(md *UrlMetadataOGMedia, v string) { setFirst(&md.SecureUrl, v) }),
	"og:audio:type":       mediaProp(audios, func(md *UrlMetadataOGMedia, v string) { setFirst(&md.Type, v) }),

	// Article
	"article:published_time": first(func(m *UrlMetadata) *string { return &m.OpenGraph.Article.PublishedTime }),
	"article:modified_time":  first(func(m *UrlMetadata) *string { return &m.OpenGraph.Article.ModifiedTime }),
	"article:author":         first(func(m *UrlMetadata) *string { return &m.OpenGraph.Article.Author }),
	"article:section":        first(func(m *UrlMetadata) *string { return &m.OpenGraph.Article.Section }),
	"article:tag": func(m *UrlMetadata, v string) {
		if v != "" {
			m.OpenGraph.Article.Tags = append(m.OpenGraph.Article.Tags, v)
		}
	},

	// Twitter
	"twitter:card":                first(func(m *UrlMetadata) *string { return &m.Twitter.Card }),
	"twitter:url":                 first(func(m *UrlMetadata) *string { return &m.Twitter.Url }),
	"twitter:title":               first(func(m *UrlMetadata) *string { return &m.Twitter.Title }),
	"twitter:description":         first(func(m *UrlMetadata) *string { return &m.Twitter.Description }),
	"twitter:site":                first(func(m *UrlMetadata) *string { return &m.Twitter.SiteName }),
	"twitter:creator":             first(func(m *UrlMetadata) *string { return &m.Twitter.Creator }),
	"twitter:creator:id":          first(func(m *UrlMetadata) *string { return &m.Twitter.CreatorId }),
	"twitter:image":               first(func(m *UrlMetadata) *string { return &m.Twitter.Image }),
	"twitter:image:src":           first(func(m *UrlMetadata) *string { return &m.Twitter.Image }),
	"twitter:image:alt":           first(func(m *UrlMetadata) *string { return &m.Twitter.ImageAlt }),
	"twitter:app:name:iphone":     first(func(m *UrlMetadata) *string { return &m.Twitter.AppIphone.Name }),
	"twitter:app:id:iphone":       first(func(m *UrlMetadata) *string { return &m.Twitter.AppIphone.Id }),
	"twitter:app:url:iphone":      first(func(m *UrlMetadata) *string { return &m.Twitter.AppIphone.Url }),
	"twitter:app:name:ipad":       first(func(m *UrlMetadata) *string { return &m.Twitter.AppIpad.Name }),
	"twitter:app:id:ipad":         first(func(m *UrlMetadata) *string { return &m.Twitter.AppIpad.Id }),
	"twitter:app:url:ipad":        first(func(m *UrlMetadata) *string { return &m.Twitter.AppIpad.Url }),
	"twitter:app:name:googleplay": first(func(m *UrlMetadata) *string { return &m.Twitter.AppGooglePlay.Name }),
	"twitter:app:id:googleplay":   first(func(m *UrlMetadata) *string { return &m.Twitter.AppGooglePlay.Id }),
	"twitter:app:url:googleplay":  first(func(m *UrlMetadata) *string { return &m.Twitter.AppGooglePlay.Url }),

	// Microsoft
	"msapplication-tileimage": first(func(m *UrlMetadata) *string { return &m.MsApp.TileImage }),
	"msapplication-tilecolor": first(func(m *UrlMetadata) *string { return &m.MsApp.TileColor }),

	// Apple
	"apple-mobile-web-app-capable":          first(func(m *UrlMetadata) *string { return &m.AppleApp.AppleMobileWebAppCapable }),
	"apple-mobile-web-app-status-bar-style": first(func(m *UrlMetadata) *string { return &m.AppleApp.AppleMobileWebAppStatusBarStyle }),
	"apple-mobile-web-app-title":            first(func(m *UrlMetadata) *string { return &m.AppleApp.AppleMobileWebAppTitle }),
}
