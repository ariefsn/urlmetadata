package urlmetadata

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	// ErrStatus is returned (wrapped in *StatusError) for non-2xx responses.
	ErrStatus = errors.New("urlmetadata: unexpected HTTP status")
	// ErrNotHTML is returned when the response is not text/html or application/xhtml+xml.
	ErrNotHTML = errors.New("urlmetadata: response is not HTML")
	// ErrInvalidURL is returned for input NormalizeURL rejects.
	ErrInvalidURL = errors.New("urlmetadata: invalid URL")
)

// StatusError carries the HTTP status of a non-2xx response. errors.Is(err, ErrStatus) is true.
type StatusError struct {
	Code    int
	URL     string
	Network *UrlMetadataNetwork
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: %d %s (%s)", ErrStatus.Error(), e.Code, http.StatusText(e.Code), e.URL)
}

func (e *StatusError) Unwrap() error { return ErrStatus }

// DefaultMaxBytes is the default cap on how much of the document is read.
const DefaultMaxBytes int64 = 1 << 20

// UrlMetadataParseOptions configures Parse. The zero value is safe: SafeClient, 1 MiB cap,
// network tracing on, meta refresh followed once.
type UrlMetadataParseOptions struct {
	// Body keeps the raw (decompressed, truncated) HTML in UrlMetadata.Body.
	Body bool
	// Client used for every request. Default: a shared SafeClient().
	Client *http.Client
	// Context for Parse. ParseContext's argument takes precedence.
	Context context.Context
	// UserAgent header. Default: "urlmetadata/<Version> (+https://github.com/ariefsn/urlmetadata)".
	UserAgent string
	// AcceptLanguage header, e.g. "id,en;q=0.8".
	AcceptLanguage string
	// MaxBytes read from the document. Default DefaultMaxBytes (1 MiB).
	MaxBytes int64
	// Retries on 5xx responses and timeouts, with exponential backoff from 200ms.
	Retries int
	// AllowIP accepts IP-literal hosts in the input URL (the client still blocks private IPs).
	AllowIP bool
	// HTTPFallback retries with http:// when https:// fails to connect.
	HTTPFallback bool
	// NoFollowMetaRefresh disables following <meta http-equiv="refresh"> on pages without a title.
	NoFollowMetaRefresh bool
	// NoTrace disables network timing (UrlMetadata.Network).
	NoTrace bool
	// FetchManifest downloads and parses the Web App Manifest into WebManifest.
	FetchManifest bool
	// ProbeImages checks the best image and icon (reachable, content type, dimensions).
	ProbeImages bool
	// ProbeAssets times render-blocking stylesheets and scripts in <head> (up to 20).
	ProbeAssets bool
	// CheckHTTPRedirect requests http://host/ to see whether it redirects to https.
	CheckHTTPRedirect bool
}

var defaultClient = sync.OnceValue(func() *http.Client { return SafeClient() })

func (o *UrlMetadataParseOptions) defaults() {
	if o.Client == nil {
		o.Client = defaultClient()
	}
	if o.UserAgent == "" {
		o.UserAgent = "urlmetadata/" + Version + " (+https://github.com/ariefsn/urlmetadata)"
	}
	if o.MaxBytes <= 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.Retries < 0 {
		o.Retries = 0
	}
}

// Parse fetches rawURL and returns its metadata. rawURL may be a bare domain ("example.com"); it is
// normalised with NormalizeURL first.
func Parse(rawURL string, opts ...UrlMetadataParseOptions) (*UrlMetadata, error) {
	ctx := context.Background()
	if len(opts) > 0 && opts[0].Context != nil {
		ctx = opts[0].Context
	}
	return ParseContext(ctx, rawURL, opts...)
}

// ParseContext is Parse with an explicit context.
func ParseContext(ctx context.Context, rawURL string, opts ...UrlMetadataParseOptions) (*UrlMetadata, error) {
	var opt UrlMetadataParseOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	opt.defaults()

	u, err := NormalizeURL(rawURL, NormalizeOptions{AllowIP: opt.AllowIP})
	if err != nil {
		return nil, err
	}

	m, err := fetchAndParse(ctx, u, opt)
	if err != nil && opt.HTTPFallback && u.Scheme == "https" && fallbackWorthy(ctx, err) {
		hu := *u
		hu.Scheme = "http"
		if m2, err2 := fetchAndParse(ctx, &hu, opt); err2 == nil {
			m2.warn("https failed, fell back to http: " + oneLine(err.Error()))
			m, err = m2, nil
		}
	}
	if err != nil {
		return nil, err
	}

	if !opt.NoFollowMetaRefresh && m.MetaRefresh != "" && m.Title == "" && m.OpenGraph.Title == "" && m.MetaRefresh != m.URL {
		if ru, err := url.Parse(m.MetaRefresh); err == nil && (ru.Scheme == "http" || ru.Scheme == "https") {
			if m2, err := fetchAndParse(ctx, ru, opt); err == nil {
				m2.MetaRefresh = m.MetaRefresh
				m2.Warnings = append(append(m.Warnings, "followed meta refresh to "+ru.String()), m2.Warnings...)
				m = m2
			} else {
				m.warn("meta refresh not followed: " + oneLine(err.Error()))
			}
		}
	}

	enrich(ctx, m, opt)
	return m, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func fallbackWorthy(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	return !errors.Is(err, ErrStatus) && !errors.Is(err, ErrNotHTML) && !errors.Is(err, ErrBlockedAddress) &&
		!errors.Is(err, ErrInvalidURL)
}

// enrich runs the optional follow-up requests. The manifest goes first because BestIcon may use it.
func enrich(ctx context.Context, m *UrlMetadata, opt UrlMetadataParseOptions) {
	if opt.FetchManifest && m.Manifest != "" {
		wm, err := FetchManifest(ctx, opt.Client, m.Manifest)
		if err != nil {
			m.warn("manifest: " + oneLine(err.Error()))
		} else {
			wm.resolve(m.Manifest)
			m.WebManifest = wm
		}
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	run := func(fn func()) {
		wg.Add(1)
		go func() { defer wg.Done(); fn() }()
	}
	if opt.ProbeImages {
		if img := m.BestImage(); img != "" {
			run(func() {
				info := ProbeImage(ctx, opt.Client, img)
				mu.Lock()
				m.ImageInfo = info
				mu.Unlock()
			})
		}
		if ic := m.bestIconURL(); ic != "" {
			run(func() {
				info := ProbeImage(ctx, opt.Client, ic)
				mu.Lock()
				m.IconInfo = info
				mu.Unlock()
			})
		}
	}
	if opt.ProbeAssets && len(m.assetRefs) > 0 {
		run(func() {
			assets := probeAssets(ctx, opt.Client, m.URL, m.assetRefs, opt.UserAgent)
			mu.Lock()
			m.Assets = assets
			mu.Unlock()
		})
	}
	if opt.CheckHTTPRedirect && m.Network != nil && strings.HasPrefix(m.URL, "https://") {
		run(func() {
			v, ok := checkHTTPRedirect(ctx, opt.Client, m.URL, opt.UserAgent)
			if ok {
				mu.Lock()
				m.Network.HTTPRedirectsToHTTPS = &v
				mu.Unlock()
			}
		})
	}
	wg.Wait()
}

type fetchResult struct {
	res       *http.Response
	body      []byte
	truncated bool
	network   *UrlMetadataNetwork
}

// fetch performs one GET (with retries) and reads up to maxBytes of the decompressed body.
func fetch(ctx context.Context, u *url.URL, opt UrlMetadataParseOptions, maxBytes int64, accept string) (*fetchResult, error) {
	var lastErr error
	for attempt := 0; attempt <= opt.Retries; attempt++ {
		if attempt > 0 {
			d := time.Duration(200*(1<<(attempt-1))) * time.Millisecond
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(d):
			}
		}
		fr, err := fetchOnce(ctx, u, opt, maxBytes, accept)
		if err == nil {
			return fr, nil
		}
		lastErr = err
		if !retryable(err) || ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}

func retryable(err error) bool {
	var se *StatusError
	if errors.As(err, &se) {
		return se.Code >= 500
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func fetchOnce(ctx context.Context, u *url.URL, opt UrlMetadataParseOptions, maxBytes int64, accept string) (*fetchResult, error) {
	tr := &tracer{}
	rctx := ctx
	if !opt.NoTrace {
		rctx = tr.context(ctx)
	}
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}
	req.Header.Set("User-Agent", opt.UserAgent)
	req.Header.Set("Accept", accept)
	// Asking for gzip explicitly keeps Content-Encoding visible for diagnostics; we decode it.
	req.Header.Set("Accept-Encoding", "gzip")
	if opt.AcceptLanguage != "" {
		req.Header.Set("Accept-Language", opt.AcceptLanguage)
	}

	res, err := opt.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	var body io.Reader = res.Body
	if strings.EqualFold(res.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(res.Body)
		if err != nil {
			return nil, fmt.Errorf("urlmetadata: gzip: %w", err)
		}
		defer gz.Close()
		body = gz
	}

	fr := &fetchResult{res: res}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		b, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
		if err != nil && len(b) == 0 {
			return nil, err
		}
		if int64(len(b)) > maxBytes {
			b = b[:maxBytes]
			fr.truncated = true
		}
		fr.body = b
	}
	end := time.Now()
	if !opt.NoTrace {
		fr.network = tr.build(res, end, int64(len(fr.body)))
	}

	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, &StatusError{Code: res.StatusCode, URL: res.Request.URL.String(), Network: fr.network}
	}
	return fr, nil
}

const htmlAccept = "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5"

func isHTML(contentType string, body []byte) (string, bool) {
	ct := contentType
	if strings.TrimSpace(ct) == "" {
		ct = http.DetectContentType(body)
	}
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return ct, false
	}
	return ct, mt == "text/html" || mt == "application/xhtml+xml"
}

func fetchAndParse(ctx context.Context, u *url.URL, opt UrlMetadataParseOptions) (*UrlMetadata, error) {
	fr, err := fetch(ctx, u, opt, opt.MaxBytes, htmlAccept)
	if err != nil {
		return nil, err
	}
	res := fr.res
	ct, ok := isHTML(res.Header.Get("Content-Type"), fr.body)
	if !ok {
		return nil, fmt.Errorf("%w: %s (%s)", ErrNotHTML, ct, res.Request.URL)
	}

	m, err := ParseHTMLWithContentType(bytes.NewReader(fr.body), res.Request.URL, ct)
	if err != nil {
		return nil, err
	}
	m.URL = res.Request.URL.String()
	m.StatusCode = res.StatusCode
	m.ContentType = ct
	m.LastModified = res.Header.Get("Last-Modified")
	m.XRobotsTag = strings.Join(res.Header.Values("X-Robots-Tag"), ", ")
	m.Truncated = fr.truncated
	m.Network = fr.network
	if fr.truncated {
		m.warn(fmt.Sprintf("document truncated at %d bytes", opt.MaxBytes))
	}
	if opt.Body {
		m.Body = string(fr.body)
	}
	return m, nil
}

// TraceRequest fetches rawURL once (up to 1 MiB) and returns only the network diagnostic. A nil
// client means the shared SafeClient. For non-2xx responses the network report is still
// returned together with a *StatusError.
func TraceRequest(ctx context.Context, client *http.Client, rawURL string) (*UrlMetadataNetwork, error) {
	opt := UrlMetadataParseOptions{Client: client}
	opt.defaults()
	u, err := NormalizeURL(rawURL, NormalizeOptions{AllowIP: true})
	if err != nil {
		return nil, err
	}
	fr, err := fetchOnce(ctx, u, opt, opt.MaxBytes, "*/*")
	if err != nil {
		var se *StatusError
		if errors.As(err, &se) {
			return se.Network, err
		}
		return nil, err
	}
	return fr.network, nil
}

// checkHTTPRedirect requests the http:// variant of pageURL without following redirects.
func checkHTTPRedirect(ctx context.Context, client *http.Client, pageURL, ua string) (bool, bool) {
	u, err := url.Parse(pageURL)
	if err != nil {
		return false, false
	}
	u.Scheme = "http"
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return false, false
	}
	req.Header.Set("User-Agent", ua)
	res, err := c.Do(req)
	if err != nil {
		return false, false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	_ = res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		loc, err := res.Location()
		return err == nil && loc.Scheme == "https", true
	}
	return false, true
}
