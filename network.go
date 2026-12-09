package urlmetadata

import (
	"context"
	"crypto/tls"
	"math"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"
)

// NetworkTiming holds phase durations in milliseconds. DNS, Connect, TLS, TTFB and Download
// describe the final request; Redirect is the time spent on earlier hops; Total covers everything
// from the first request to the last body byte.
type NetworkTiming struct {
	DNS      float64 `json:"dnsMs"`
	Connect  float64 `json:"connectMs"`
	TLS      float64 `json:"tlsMs"`
	TTFB     float64 `json:"ttfbMs"`
	Download float64 `json:"downloadMs"`
	Redirect float64 `json:"redirectMs"`
	Total    float64 `json:"totalMs"`
}

// NetworkHop is one redirect response in the chain before the final document.
type NetworkHop struct {
	URL      string  `json:"url"`
	Status   int     `json:"status"`
	Location string  `json:"location,omitempty"`
	TotalMs  float64 `json:"totalMs"`
}

// NetworkTLS describes the negotiated TLS connection and the leaf certificate.
type NetworkTLS struct {
	Version         string    `json:"version"`
	Cipher          string    `json:"cipher"`
	ALPN            string    `json:"alpn,omitempty"`
	CertSubject     string    `json:"certSubject,omitempty"`
	CertIssuer      string    `json:"certIssuer,omitempty"`
	CertNotAfter    time.Time `json:"certNotAfter,omitempty"`
	DaysUntilExpiry int       `json:"daysUntilExpiry"`
}

// NetworkResponse summarises response headers relevant to performance and caching.
type NetworkResponse struct {
	ContentLength   int64  `json:"contentLength"`
	BytesRead       int64  `json:"bytesRead"`
	ContentEncoding string `json:"contentEncoding,omitempty"`
	CacheControl    string `json:"cacheControl,omitempty"`
	ETag            string `json:"etag,omitempty"`
	LastModified    string `json:"lastModified,omitempty"`
	Server          string `json:"server,omitempty"`
	HSTS            string `json:"hsts,omitempty"`
	ContentType     string `json:"contentType,omitempty"`
}

// UrlMetadataNetwork is the network diagnostic for fetching the document.
type UrlMetadataNetwork struct {
	Timing     NetworkTiming   `json:"timing"`
	Slowest    string          `json:"slowest"`
	Redirects  []NetworkHop    `json:"redirects,omitempty"`
	RemoteAddr string          `json:"remoteAddr,omitempty"`
	Protocol   string          `json:"protocol,omitempty"`
	ConnReused bool            `json:"connReused"`
	TLS        *NetworkTLS     `json:"tls,omitempty"`
	Response   NetworkResponse `json:"response"`
	// HTTPRedirectsToHTTPS is set when the CheckHTTPRedirect option ran: whether http://host/
	// redirects to https.
	HTTPRedirectsToHTTPS *bool `json:"httpRedirectsToHttps,omitempty"`
}

// AssetInfo is the result of probing a render-blocking or other <head> asset.
type AssetInfo struct {
	URL            string  `json:"url"`
	Kind           string  `json:"kind"`
	RenderBlocking bool    `json:"renderBlocking"`
	ThirdParty     bool    `json:"thirdParty"`
	Status         int     `json:"status,omitempty"`
	Size           int64   `json:"size,omitempty"`
	Encoding       string  `json:"encoding,omitempty"`
	CacheControl   string  `json:"cacheControl,omitempty"`
	TotalMs        float64 `json:"totalMs"`
	Error          string  `json:"error,omitempty"`
}

type hopTiming struct {
	start, dnsStart, dnsDone, connStart, connDone, tlsStart, tlsDone, wrote, firstByte time.Time
	reused                                                                             bool
	remote                                                                             string
}

type tracer struct {
	mu   sync.Mutex
	hops []*hopTiming
}

func (t *tracer) cur() *hopTiming {
	if len(t.hops) == 0 {
		t.hops = append(t.hops, &hopTiming{start: time.Now()})
	}
	return t.hops[len(t.hops)-1]
}

func (t *tracer) with(fn func(h *hopTiming)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fn(t.cur())
}

func (t *tracer) context(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(string) {
			t.mu.Lock()
			t.hops = append(t.hops, &hopTiming{start: time.Now()})
			t.mu.Unlock()
		},
		DNSStart: func(httptrace.DNSStartInfo) { t.with(func(h *hopTiming) { h.dnsStart = time.Now() }) },
		DNSDone:  func(httptrace.DNSDoneInfo) { t.with(func(h *hopTiming) { h.dnsDone = time.Now() }) },
		ConnectStart: func(string, string) {
			t.with(func(h *hopTiming) {
				if h.connStart.IsZero() {
					h.connStart = time.Now()
				}
			})
		},
		ConnectDone: func(_, _ string, err error) {
			if err == nil {
				t.with(func(h *hopTiming) { h.connDone = time.Now() })
			}
		},
		TLSHandshakeStart: func() { t.with(func(h *hopTiming) { h.tlsStart = time.Now() }) },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { t.with(func(h *hopTiming) { h.tlsDone = time.Now() }) },
		GotConn: func(info httptrace.GotConnInfo) {
			t.with(func(h *hopTiming) {
				h.reused = info.Reused
				if info.Conn != nil {
					h.remote = info.Conn.RemoteAddr().String()
				}
			})
		},
		WroteRequest:         func(httptrace.WroteRequestInfo) { t.with(func(h *hopTiming) { h.wrote = time.Now() }) },
		GotFirstResponseByte: func() { t.with(func(h *hopTiming) { h.firstByte = time.Now() }) },
	})
}

func ms(a, b time.Time) float64 {
	if a.IsZero() || b.IsZero() || b.Before(a) {
		return 0
	}
	return math.Round(float64(b.Sub(a))/float64(time.Millisecond)*10) / 10
}

// build assembles the network report once the body has been read (end).
func (t *tracer) build(res *http.Response, end time.Time, bytesRead int64) *UrlMetadataNetwork {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := &UrlMetadataNetwork{}
	if len(t.hops) == 0 {
		return n
	}
	first, last := t.hops[0], t.hops[len(t.hops)-1]

	// Redirect chain from the response's request history.
	var chain []*http.Response
	// Earlier responses in the chain were already closed by http.Client when it followed them.
	for r := res.Request; r != nil && r.Response != nil; r = r.Response.Request {
		chain = append([]*http.Response{r.Response}, chain...) //nolint:bodyclose // closed by http.Client
	}
	for i, prev := range chain {
		hop := NetworkHop{URL: prev.Request.URL.String(), Status: prev.StatusCode, Location: prev.Header.Get("Location")}
		if i+1 < len(t.hops) {
			hop.TotalMs = ms(t.hops[i].start, t.hops[i+1].start)
		}
		n.Redirects = append(n.Redirects, hop)
	}

	wait := last.wrote
	if wait.IsZero() {
		wait = last.start
	}
	n.Timing = NetworkTiming{
		DNS:      ms(last.dnsStart, last.dnsDone),
		Connect:  ms(last.connStart, last.connDone),
		TLS:      ms(last.tlsStart, last.tlsDone),
		TTFB:     ms(wait, last.firstByte),
		Download: ms(last.firstByte, end),
		Redirect: ms(first.start, last.start),
		Total:    ms(first.start, end),
	}
	n.Slowest = slowestPhase(n.Timing)
	n.RemoteAddr = last.remote
	n.ConnReused = last.reused
	n.Protocol = res.Proto

	if cs := res.TLS; cs != nil {
		ti := &NetworkTLS{
			Version: tls.VersionName(cs.Version),
			Cipher:  tls.CipherSuiteName(cs.CipherSuite),
			ALPN:    cs.NegotiatedProtocol,
		}
		if len(cs.PeerCertificates) > 0 {
			c := cs.PeerCertificates[0]
			ti.CertSubject = c.Subject.CommonName
			ti.CertIssuer = c.Issuer.CommonName
			if ti.CertIssuer == "" && len(c.Issuer.Organization) > 0 {
				ti.CertIssuer = c.Issuer.Organization[0]
			}
			ti.CertNotAfter = c.NotAfter
			ti.DaysUntilExpiry = int(math.Floor(time.Until(c.NotAfter).Hours() / 24))
		}
		n.TLS = ti
	}

	h := res.Header
	n.Response = NetworkResponse{
		ContentLength:   res.ContentLength,
		BytesRead:       bytesRead,
		ContentEncoding: strings.ToLower(h.Get("Content-Encoding")),
		CacheControl:    h.Get("Cache-Control"),
		ETag:            h.Get("ETag"),
		LastModified:    h.Get("Last-Modified"),
		Server:          h.Get("Server"),
		HSTS:            h.Get("Strict-Transport-Security"),
		ContentType:     h.Get("Content-Type"),
	}
	return n
}

func slowestPhase(t NetworkTiming) string {
	phases := []struct {
		name string
		v    float64
	}{
		{"redirect", t.Redirect}, {"dns", t.DNS}, {"connect", t.Connect}, {"tls", t.TLS},
		{"ttfb", t.TTFB}, {"download", t.Download},
	}
	best, bestV := "", 0.0
	for _, p := range phases {
		if p.v > bestV {
			best, bestV = p.name, p.v
		}
	}
	return best
}
