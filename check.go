package urlmetadata

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
	"unicode/utf8"
)

// Severity of a Check finding.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

// Finding is one problem or suggestion. ID is stable (e.g. "og.image.missing") so a UI or an LLM
// can map and translate it.
type Finding struct {
	ID             string   `json:"id"`
	Category       string   `json:"category"`
	Severity       Severity `json:"severity"`
	Message        string   `json:"message"`
	Current        string   `json:"current,omitempty"`
	Expected       string   `json:"expected,omitempty"`
	Recommendation string   `json:"recommendation,omitempty"`
}

// CheckSummary counts findings by severity and the rules that passed.
type CheckSummary struct {
	Errors   int `json:"errors"`
	Warnings int `json:"warnings"`
	Infos    int `json:"infos"`
	Passed   int `json:"passed"`
	Skipped  int `json:"skipped"`
}

// CheckThresholds tunes the numeric rules. Zero fields use the defaults shown.
type CheckThresholds struct {
	TitleMin, TitleMax             int     // 10, 60 characters
	DescriptionMin, DescriptionMax int     // 50, 160 characters
	OGImageMinWidth                int     // 1200
	OGImageMinHeight               int     // 630
	OGImageMaxBytes                int64   // 1 MiB
	TTFBWarnMs, TTFBErrorMs        float64 // 800, 1800
	TotalWarnMs                    float64 // 3000
	HTMLMaxBytes                   int64   // 500 KB
	CertWarnDays, CertErrorDays    int     // 14, 3
	MaxRenderBlocking              int     // 5
	MaxThirdParty                  int     // 3
	SlowAssetMs                    float64 // 1000
}

func (t *CheckThresholds) defaults() {
	set := func(p *int, v int) {
		if *p <= 0 {
			*p = v
		}
	}
	setf := func(p *float64, v float64) {
		if *p <= 0 {
			*p = v
		}
	}
	set(&t.TitleMin, 10)
	set(&t.TitleMax, 60)
	set(&t.DescriptionMin, 50)
	set(&t.DescriptionMax, 160)
	set(&t.OGImageMinWidth, 1200)
	set(&t.OGImageMinHeight, 630)
	if t.OGImageMaxBytes <= 0 {
		t.OGImageMaxBytes = 1 << 20
	}
	setf(&t.TTFBWarnMs, 800)
	setf(&t.TTFBErrorMs, 1800)
	setf(&t.TotalWarnMs, 3000)
	if t.HTMLMaxBytes <= 0 {
		t.HTMLMaxBytes = 500 << 10
	}
	set(&t.CertWarnDays, 14)
	set(&t.CertErrorDays, 3)
	set(&t.MaxRenderBlocking, 5)
	set(&t.MaxThirdParty, 3)
	setf(&t.SlowAssetMs, 1000)
}

// CheckOptions configures Check.
type CheckOptions struct {
	// Disable skips rules whose rule ID or finding ID starts with one of these prefixes, e.g.
	// "perf" or "og.image.alt".
	Disable    []string
	Thresholds CheckThresholds
}

// CheckFacts are the key values the findings were computed from, so a reader (or an LLM) has the
// context without the raw HTML.
type CheckFacts struct {
	URL               string                `json:"url,omitempty"`
	StatusCode        int                   `json:"statusCode,omitempty"`
	Title             string                `json:"title"`
	TitleLength       int                   `json:"titleLength"`
	Description       string                `json:"description"`
	DescriptionLength int                   `json:"descriptionLength"`
	Lang              string                `json:"lang,omitempty"`
	Charset           string                `json:"charset,omitempty"`
	Canonical         string                `json:"canonical,omitempty"`
	Robots            string                `json:"robots,omitempty"`
	Keywords          []string              `json:"keywords,omitempty"`
	OpenGraph         map[string]string     `json:"openGraph,omitempty"`
	Twitter           map[string]string     `json:"twitter,omitempty"`
	BestTitle         string                `json:"bestTitle,omitempty"`
	BestDescription   string                `json:"bestDescription,omitempty"`
	BestImage         string                `json:"bestImage,omitempty"`
	BestIcon          string                `json:"bestIcon,omitempty"`
	IconCount         int                   `json:"iconCount"`
	ImageInfo         *UrlMetadataImageInfo `json:"imageInfo,omitempty"`
	IconInfo          *UrlMetadataImageInfo `json:"iconInfo,omitempty"`
	Hreflangs         []string              `json:"hreflangs,omitempty"`
	JSONLDTypes       []string              `json:"jsonLdTypes,omitempty"`
	Manifest          string                `json:"manifest,omitempty"`
	ThemeColor        string                `json:"themeColor,omitempty"`
	Network           *CheckNetworkFacts    `json:"network,omitempty"`
	Warnings          []string              `json:"warnings,omitempty"`
}

// CheckNetworkFacts summarises UrlMetadata.Network and Assets.
type CheckNetworkFacts struct {
	Timing           NetworkTiming `json:"timing"`
	Slowest          string        `json:"slowest"`
	RedirectCount    int           `json:"redirectCount"`
	Protocol         string        `json:"protocol,omitempty"`
	TLSVersion       string        `json:"tlsVersion,omitempty"`
	CertDaysLeft     *int          `json:"certDaysLeft,omitempty"`
	ContentEncoding  string        `json:"contentEncoding,omitempty"`
	HTMLBytes        int64         `json:"htmlBytes"`
	RenderBlocking   int           `json:"renderBlocking,omitempty"`
	ThirdPartyAssets int           `json:"thirdPartyAssets,omitempty"`
	SlowestAssets    []AssetInfo   `json:"slowestAssets,omitempty"`
}

// CheckReport is the result of Check. Marshal it (or call JSON) to send it to a UI or an LLM.
type CheckReport struct {
	URL      string       `json:"url,omitempty"`
	Score    int          `json:"score"`
	Summary  CheckSummary `json:"summary"`
	Findings []Finding    `json:"findings"`
	// Skipped lists rule IDs that need data that was not collected (e.g. ProbeImages, ProbeAssets).
	Skipped []string   `json:"skipped,omitempty"`
	Facts   CheckFacts `json:"facts"`
}

// JSON returns the report as indented JSON.
func (r *CheckReport) JSON() ([]byte, error) { return json.MarshalIndent(r, "", "  ") }

// Check audits m with deterministic SEO, social preview, icon, structured data, i18n and
// performance rules. Rules that need data Parse did not collect (probes, network) are listed in
// Skipped instead of failing. Check never calls an external service.
func Check(m *UrlMetadata, opts ...CheckOptions) *CheckReport {
	var opt CheckOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	opt.Thresholds.defaults()
	rep := &CheckReport{URL: m.URL, Findings: []Finding{}}
	c := &checkCtx{m: m, t: opt.Thresholds}

	disabled := func(id string) bool {
		for _, p := range opt.Disable {
			if p != "" && strings.HasPrefix(id, p) {
				return true
			}
		}
		return false
	}

	var total, lost float64
	for _, r := range rules {
		if disabled(r.id) {
			continue
		}
		if r.needs != nil && !r.needs(m) {
			rep.Skipped = append(rep.Skipped, r.id)
			continue
		}
		var fs []Finding
		for _, f := range r.fn(c) {
			if disabled(f.ID) {
				continue
			}
			f.Category = r.category
			fs = append(fs, f)
		}
		w := float64(r.weight)
		total += w
		if len(fs) == 0 {
			rep.Summary.Passed++
			continue
		}
		worst := 0.0
		for _, f := range fs {
			switch f.Severity {
			case SeverityError:
				rep.Summary.Errors++
				worst = math.Max(worst, 1)
			case SeverityWarning:
				rep.Summary.Warnings++
				worst = math.Max(worst, 0.6)
			default:
				rep.Summary.Infos++
				worst = math.Max(worst, 0.25)
			}
		}
		lost += w * worst
		rep.Findings = append(rep.Findings, fs...)
	}
	rep.Summary.Skipped = len(rep.Skipped)
	if total > 0 {
		rep.Score = int(math.Round(100 * (total - lost) / total))
	} else {
		rep.Score = 100
	}
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		return sevRank(rep.Findings[i].Severity) < sevRank(rep.Findings[j].Severity)
	})
	rep.Facts = buildFacts(m)
	return rep
}

// Check is a shorthand for the package-level Check(m, opts...).
func (m *UrlMetadata) Check(opts ...CheckOptions) *CheckReport { return Check(m, opts...) }

func sevRank(s Severity) int {
	switch s {
	case SeverityError:
		return 0
	case SeverityWarning:
		return 1
	}
	return 2
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func buildFacts(m *UrlMetadata) CheckFacts {
	f := CheckFacts{
		URL:               m.URL,
		StatusCode:        m.StatusCode,
		Title:             m.Title,
		TitleLength:       runeLen(m.Title),
		Description:       m.Description,
		DescriptionLength: runeLen(m.Description),
		Lang:              m.Lang,
		Charset:           m.Charset,
		Canonical:         m.Canonical,
		Robots:            strings.Trim(strings.Join([]string{m.Robots, m.XRobotsTag}, ", "), ", "),
		Keywords:          m.Keywords,
		BestTitle:         m.BestTitle(),
		BestDescription:   m.BestDescription(),
		BestImage:         m.BestImage(),
		IconCount:         len(m.Icons),
		ImageInfo:         m.ImageInfo,
		IconInfo:          m.IconInfo,
		JSONLDTypes:       m.JSONLDTypes(),
		Manifest:          m.Manifest,
		ThemeColor:        m.ThemeColor,
		Warnings:          m.Warnings,
	}
	if ic := m.BestIcon(); ic != nil {
		f.BestIcon = ic.Href
	}
	og := map[string]string{
		"title": m.OpenGraph.Title, "description": m.OpenGraph.Description, "image": m.OpenGraph.Image,
		"imageAlt": m.OpenGraph.ImageAlt, "url": m.OpenGraph.Url, "type": m.OpenGraph.Type,
		"siteName": m.OpenGraph.SiteName, "locale": m.OpenGraph.Locale,
	}
	f.OpenGraph = compactMap(og)
	f.Twitter = compactMap(map[string]string{
		"card": m.Twitter.Card, "title": m.Twitter.Title, "description": m.Twitter.Description,
		"image": m.Twitter.Image, "site": m.Twitter.SiteName,
	})
	for _, a := range m.Alternates {
		f.Hreflangs = append(f.Hreflangs, a.Hreflang)
	}
	if n := m.Network; n != nil {
		nf := &CheckNetworkFacts{
			Timing:          n.Timing,
			Slowest:         n.Slowest,
			RedirectCount:   len(n.Redirects),
			Protocol:        n.Protocol,
			ContentEncoding: n.Response.ContentEncoding,
			HTMLBytes:       n.Response.BytesRead,
		}
		if n.TLS != nil {
			nf.TLSVersion = n.TLS.Version
			d := n.TLS.DaysUntilExpiry
			nf.CertDaysLeft = &d
		}
		assets := append([]AssetInfo(nil), m.Assets...)
		for _, a := range assets {
			if a.RenderBlocking {
				nf.RenderBlocking++
			}
			if a.ThirdParty {
				nf.ThirdPartyAssets++
			}
		}
		sort.SliceStable(assets, func(i, j int) bool { return assets[i].TotalMs > assets[j].TotalMs })
		if len(assets) > 3 {
			assets = assets[:3]
		}
		nf.SlowestAssets = assets
		f.Network = nf
	}
	return f
}

func compactMap(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		if v != "" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
