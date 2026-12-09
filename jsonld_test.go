package urlmetadata

import (
	"reflect"
	"testing"
)

func TestJSONLD(t *testing.T) {
	const base = "https://e.com/"
	tests := []struct {
		name  string
		doc   string
		org   UrlMetadataOrganization
		types []string
		warns int
	}{
		{
			name:  "single object with string logo",
			doc:   `<script type="application/ld+json">{"@type":"Organization","name":"Acme","url":"/","logo":"/logo.png"}</script>`,
			org:   UrlMetadataOrganization{Type: "Organization", Name: "Acme", Url: "https://e.com/", Logo: "https://e.com/logo.png"},
			types: []string{"Organization"},
		},
		{
			name: "array with multiple types and ImageObject",
			doc: `<script type="application/ld+json">[{"@type":"BreadcrumbList"},
				{"@type":["LocalBusiness","Store"],"name":["Shop"],"logo":[{"@type":"ImageObject","contentUrl":"https://cdn.e.com/l.png"}]}]</script>`,
			org:   UrlMetadataOrganization{Type: "LocalBusiness", Name: "Shop", Logo: "https://cdn.e.com/l.png"},
			types: []string{"BreadcrumbList", "LocalBusiness", "Store"},
		},
		{
			name: "graph: organization wins over website, website fills gaps",
			doc: `<script type="application/LD+JSON">{"@graph":[{"@type":"WebSite","name":"Site","url":"https://e.com/"},
				{"@type":"Organization","image":"/img.png"}]}</script>`,
			org:   UrlMetadataOrganization{Type: "Organization", Name: "Site", Url: "https://e.com/", Logo: "https://e.com/img.png"},
			types: []string{"WebSite", "Organization"},
		},
		{
			name:  "website only",
			doc:   `<script type="application/ld+json">{"@type":"WebSite","name":"Only"}</script>`,
			org:   UrlMetadataOrganization{Type: "WebSite", Name: "Only"},
			types: []string{"WebSite"},
		},
		{
			name:  "nested publisher",
			doc:   `<script type="application/ld+json">{"@type":"Article","publisher":{"@type":"NewsMediaOrganization","name":"News","logo":{"url":"/n.png"}}}</script>`,
			org:   UrlMetadataOrganization{Type: "NewsMediaOrganization", Name: "News", Logo: "https://e.com/n.png"},
			types: []string{"Article", "NewsMediaOrganization"},
		},
		{
			name:  "invalid and empty blocks",
			doc:   `<script type="application/ld+json">{oops</script><script type="application/ld+json">  </script><script type="application/ld+json"/>`,
			warns: 1,
		},
		{
			name: "no type, number logo",
			doc:  `<script type="application/ld+json">{"name":"x","logo":5}</script>`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := parse(t, "<head>"+tc.doc+"</head>", base)
			if m.Organization != tc.org {
				t.Errorf("org = %+v\nwant  %+v", m.Organization, tc.org)
			}
			if got := m.JSONLDTypes(); !reflect.DeepEqual(got, tc.types) {
				t.Errorf("types = %v, want %v", got, tc.types)
			}
			if len(m.Warnings) != tc.warns {
				t.Errorf("warnings = %v", m.Warnings)
			}
		})
	}
}

func TestJSONLDHelpers(t *testing.T) {
	if str(42) != "" || str([]any{}) != "" || imageURL(nil) != "" || imageURL([]any{}) != "" {
		t.Error("empty values")
	}
	if nodeTypes(map[string]any{"@type": 3}) != nil {
		t.Error("non-string type")
	}
	m := &UrlMetadata{JSONLD: nil}
	if m.JSONLDTypes() != nil {
		t.Error("no blocks")
	}
}
