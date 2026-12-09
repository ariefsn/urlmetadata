package urlmetadata

import (
	"encoding/json"
	"slices"
	"strings"
)

var orgTypes = []string{
	"organization", "corporation", "localbusiness", "newsmediaorganization",
	"educationalorganization", "governmentorganization", "ngo", "onlinebusiness", "onlinestore",
}

// JSONLDTypes returns the distinct @type values found across all JSON-LD blocks, in order.
func (m *UrlMetadata) JSONLDTypes() []string {
	var out []string
	for _, raw := range m.JSONLD {
		var v any
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		walkJSONLD(v, func(n map[string]any) {
			for _, t := range nodeTypes(n) {
				if !slices.Contains(out, t) {
					out = append(out, t)
				}
			}
		})
	}
	return out
}

// extractOrganization fills m.Organization from the first Organization-like node, falling back to
// a WebSite node for the name and URL.
func extractOrganization(m *UrlMetadata) {
	var org, site map[string]any
	for _, raw := range m.JSONLD {
		var v any
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		walkJSONLD(v, func(n map[string]any) {
			for _, t := range nodeTypes(n) {
				lt := strings.ToLower(t)
				if org == nil && slices.Contains(orgTypes, lt) {
					org = n
				}
				if site == nil && lt == "website" {
					site = n
				}
			}
		})
	}
	pick := org
	if pick == nil {
		pick = site
	}
	if pick == nil {
		return
	}
	if ts := nodeTypes(pick); len(ts) > 0 {
		m.Organization.Type = ts[0]
	}
	m.Organization.Name = str(pick["name"])
	m.Organization.Url = str(pick["url"])
	m.Organization.Logo = imageURL(pick["logo"])
	if m.Organization.Logo == "" {
		m.Organization.Logo = imageURL(pick["image"])
	}
	if org != nil && site != nil {
		if m.Organization.Name == "" {
			m.Organization.Name = str(site["name"])
		}
		if m.Organization.Url == "" {
			m.Organization.Url = str(site["url"])
		}
	}
}

func walkJSONLD(v any, fn func(map[string]any)) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			walkJSONLD(e, fn)
		}
	case map[string]any:
		if _, ok := x["@type"]; ok {
			fn(x)
		}
		if g, ok := x["@graph"]; ok {
			walkJSONLD(g, fn)
		}
		// Nested publisher / author organizations.
		for _, k := range []string{"publisher", "author", "provider", "brand"} {
			if c, ok := x[k]; ok {
				walkJSONLD(c, fn)
			}
		}
	}
}

func nodeTypes(n map[string]any) []string {
	switch t := n["@type"].(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, e := range t {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []any:
		if len(x) > 0 {
			return str(x[0])
		}
	}
	return ""
}

func imageURL(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []any:
		if len(x) > 0 {
			return imageURL(x[0])
		}
	case map[string]any:
		if s := str(x["url"]); s != "" {
			return s
		}
		return str(x["contentUrl"])
	}
	return ""
}
