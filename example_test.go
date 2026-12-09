package urlmetadata_test

import (
	"fmt"
	"net/url"
	"strings"

	urlmetadata "github.com/ariefsn/url-metadata"
)

func ExampleParseHTML() {
	doc := `<html><head>
		<title> Example </title>
		<link rel="shortcut icon" href="/favicon.png" sizes="32x32">
		<link rel="icon" href="/icon-192.png" sizes="192x192">
		<meta property="og:image" content="/og.png">
	</head><body></body></html>`

	// With your own *http.Client: ParseHTML(io.LimitReader(res.Body, 1<<20), res.Request.URL)
	base, _ := url.Parse("https://example.com/blog/")
	m, err := urlmetadata.ParseHTML(strings.NewReader(doc), base)
	if err != nil {
		panic(err)
	}
	fmt.Println(m.Title)
	fmt.Println(m.BestImage())
	fmt.Println(m.BestIcon().Href)
	// Output:
	// Example
	// https://example.com/og.png
	// https://example.com/icon-192.png
}

func ExampleNormalizeURL() {
	u, _ := urlmetadata.NormalizeURL("  Example.COM:443/#top ")
	fmt.Println(u)
	// Output: https://example.com/
}

func ExampleCheck() {
	m, _ := urlmetadata.ParseHTML(strings.NewReader(`<title>Hi</title>`), nil)
	r := urlmetadata.Check(m, urlmetadata.CheckOptions{Disable: []string{"icon", "manifest", "theme_color", "jsonld", "twitter", "og", "lang", "viewport", "canonical"}})
	for _, f := range r.Findings {
		fmt.Println(f.Severity, f.ID)
	}
	// Output:
	// error description.missing
	// warning title.too_short
}

func ExampleSafeClient() {
	// SafeClient refuses loopback, private and cloud-metadata addresses at dial time.
	_, err := urlmetadata.Parse("http://localhost/", urlmetadata.UrlMetadataParseOptions{
		Client: urlmetadata.SafeClient(),
	})
	fmt.Println(err != nil)
	// Output: true
}
