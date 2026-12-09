// Command urlmetadata prints metadata, an SEO/performance check, or network timing for URLs.
//
//	urlmetadata [flags] <url> [url...]
//	urlmetadata -best example.com
//	urlmetadata -check -probe -assets example.com
//	urlmetadata -trace example.com
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	urlmetadata "github.com/ariefsn/urlmetadata"
)

type summary struct {
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	SiteName    string `json:"siteName"`
	Image       string `json:"image,omitempty"`
	Icon        string `json:"icon,omitempty"`
	ThemeColor  string `json:"themeColor,omitempty"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("urlmetadata", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		timeout      = fs.Duration("timeout", 10*time.Second, "request timeout")
		ua           = fs.String("ua", "", "User-Agent header")
		lang         = fs.String("lang", "", "Accept-Language header")
		maxBytes     = fs.Int64("max-bytes", urlmetadata.DefaultMaxBytes, "maximum HTML bytes to read")
		retries      = fs.Int("retries", 0, "retries on 5xx and timeouts")
		manifest     = fs.Bool("manifest", false, "fetch the Web App Manifest")
		probe        = fs.Bool("probe", false, "probe the best image and icon")
		assets       = fs.Bool("assets", false, "probe render-blocking <head> assets")
		httpRedirect = fs.Bool("http-redirect", false, "check that http:// redirects to https://")
		allowPrivate = fs.Bool("allow-private", false, "allow private/loopback addresses (unsafe)")
		httpFallback = fs.Bool("http-fallback", false, "retry with http:// when https:// fails")
		best         = fs.Bool("best", false, "print only the best title/description/image/icon")
		check        = fs.Bool("check", false, "print the Check report (SEO, previews, icons, performance)")
		trace        = fs.Bool("trace", false, "print a network timing table")
		compact      = fs.Bool("compact", false, "print JSON on one line")
		concurrency  = fs.Int("concurrency", 4, "parallel requests when several URLs are given")
		version      = fs.Bool("version", false, "print the version and exit")
	)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: urlmetadata [flags] <url> [url...]\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *version {
		fmt.Fprintln(stdout, "urlmetadata", urlmetadata.Version)
		return 0
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return 2
	}

	copts := []urlmetadata.SafeClientOption{urlmetadata.WithTimeout(*timeout)}
	if *allowPrivate {
		copts = append(copts, urlmetadata.WithAllowPrivate())
	}
	opt := urlmetadata.UrlMetadataParseOptions{
		Client:            urlmetadata.SafeClient(copts...),
		UserAgent:         *ua,
		AcceptLanguage:    *lang,
		MaxBytes:          *maxBytes,
		Retries:           *retries,
		AllowIP:           *allowPrivate,
		HTTPFallback:      *httpFallback,
		FetchManifest:     *manifest || *check,
		ProbeImages:       *probe,
		ProbeAssets:       *assets,
		CheckHTTPRedirect: *httpRedirect,
	}

	ctx := context.Background()
	code := 0
	var outs []any
	for _, r := range urlmetadata.ParseMany(ctx, fs.Args(), *concurrency, opt) {
		m, err := r.Meta, r.Err
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", r.URL, err)
			code = 1
			continue
		}
		switch {
		case *trace:
			printTrace(stdout, m)
			continue
		case *check:
			outs = append(outs, urlmetadata.Check(m))
		case *best:
			s := summary{URL: m.URL, Title: m.BestTitle(), Description: m.BestDescription(),
				SiteName: m.BestSiteName(), Image: m.BestImage(), ThemeColor: m.ThemeColor}
			if ic := m.BestIcon(); ic != nil {
				s.Icon = ic.Href
			}
			outs = append(outs, s)
		default:
			outs = append(outs, m)
		}
	}
	if len(outs) > 0 {
		var v any = outs
		if len(outs) == 1 {
			v = outs[0]
		}
		enc := json.NewEncoder(stdout)
		if !*compact {
			enc.SetIndent("", "  ")
		}
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	return code
}

func printTrace(w io.Writer, m *urlmetadata.UrlMetadata) {
	n := m.Network
	fmt.Fprintf(w, "%s\n", m.URL)
	if n == nil {
		fmt.Fprintln(w, "  (no network data)")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	t := n.Timing
	for _, r := range []struct {
		name string
		v    float64
	}{
		{"redirect", t.Redirect}, {"dns", t.DNS}, {"connect", t.Connect}, {"tls", t.TLS},
		{"ttfb", t.TTFB}, {"download", t.Download}, {"total", t.Total},
	} {
		mark := ""
		if r.name == n.Slowest {
			mark = "  <- slowest"
		}
		fmt.Fprintf(tw, "  %s\t%.1f ms\t%s\n", r.name, r.v, mark)
	}
	_ = tw.Flush()
	for _, h := range n.Redirects {
		fmt.Fprintf(w, "  redirect %d %s -> %s (%.1f ms)\n", h.Status, h.URL, h.Location, h.TotalMs)
	}
	var info []string
	if n.Protocol != "" {
		info = append(info, n.Protocol)
	}
	if n.TLS != nil {
		info = append(info, fmt.Sprintf("%s, cert expires in %d days", n.TLS.Version, n.TLS.DaysUntilExpiry))
	}
	if n.Response.ContentEncoding != "" {
		info = append(info, "encoding "+n.Response.ContentEncoding)
	}
	info = append(info, fmt.Sprintf("%d bytes", n.Response.BytesRead))
	fmt.Fprintf(w, "  %s, %s\n", n.RemoteAddr, strings.Join(info, ", "))
	for _, a := range m.Assets {
		fmt.Fprintf(w, "  asset %-10s %7.1f ms  %d  %s\n", a.Kind, a.TotalMs, a.Status, a.URL)
	}
}
