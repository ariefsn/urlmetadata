package urlmetadata

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	_ "image/gif"  // register decoder
	_ "image/jpeg" // register decoder
	_ "image/png"  // register decoder
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp" // register decoder
	"golang.org/x/net/publicsuffix"
)

const probeBytes = 64 << 10

// ProbeImage checks that imageURL is reachable and is an image, reading at most 64 KiB to get its
// dimensions (PNG, JPEG, GIF, WebP, ICO). A nil client means the shared SafeClient. It never
// returns nil; failures are reported in OK and Error.
func ProbeImage(ctx context.Context, client *http.Client, imageURL string) *UrlMetadataImageInfo {
	info := &UrlMetadataImageInfo{Url: imageURL}
	if client == nil {
		client = defaultClient()
	}
	u, err := url.Parse(imageURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		info.Error = "not an http(s) URL"
		return info
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	req.Header.Set("User-Agent", "urlmetadata/"+Version)
	req.Header.Set("Accept", "image/avif,image/webp,image/*,*/*;q=0.5")
	req.Header.Set("Range", "bytes=0-"+strconv.Itoa(probeBytes-1))
	res, err := client.Do(req)
	if err != nil {
		info.TotalMs = ms(start, time.Now())
		info.Error = oneLine(err.Error())
		return info
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, probeBytes))
	info.TotalMs = ms(start, time.Now())
	info.Status = res.StatusCode
	info.Size = totalSize(res)

	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		info.Error = "HTTP " + strconv.Itoa(res.StatusCode)
		return info
	}
	ct := res.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(ct)
	if mt == "" || mt == "application/octet-stream" || mt == "binary/octet-stream" {
		mt = http.DetectContentType(b)
	}
	info.ContentType = mt
	if !strings.HasPrefix(mt, "image/") {
		info.Error = "not an image: " + mt
		return info
	}
	info.OK = true

	switch {
	case mt == "image/svg+xml":
		// Vector: no intrinsic pixel size.
	case mt == "image/x-icon" || mt == "image/vnd.microsoft.icon":
		info.Width, info.Height = icoSize(b)
	default:
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil {
			info.Width, info.Height = cfg.Width, cfg.Height
		} else if w, h := icoSize(b); w > 0 {
			info.Width, info.Height = w, h
		}
	}
	return info
}

// totalSize reads the full size from Content-Range ("bytes 0-65535/123456") or Content-Length.
func totalSize(res *http.Response) int64 {
	if cr := res.Header.Get("Content-Range"); cr != "" {
		if i := strings.LastIndexByte(cr, '/'); i >= 0 {
			if n, err := strconv.ParseInt(cr[i+1:], 10, 64); err == nil {
				return n
			}
		}
	}
	if res.ContentLength > 0 {
		return res.ContentLength
	}
	return 0
}

// icoSize returns the largest entry of an ICO directory.
func icoSize(b []byte) (int, int) {
	if len(b) < 6 || binary.LittleEndian.Uint16(b[0:]) != 0 || binary.LittleEndian.Uint16(b[2:]) != 1 {
		return 0, 0
	}
	n := int(binary.LittleEndian.Uint16(b[4:]))
	bw, bh := 0, 0
	for i := 0; i < n; i++ {
		off := 6 + i*16
		if off+2 > len(b) {
			break
		}
		w, h := int(b[off]), int(b[off+1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		if w*h > bw*bh {
			bw, bh = w, h
		}
	}
	return bw, bh
}

const maxAssets = 20

// probeAssets times up to 20 <head> assets with HEAD (falling back to a 1-byte ranged GET).
func probeAssets(ctx context.Context, client *http.Client, pageURL string, refs []assetRef, ua string) []AssetInfo {
	if len(refs) > maxAssets {
		refs = refs[:maxAssets]
	}
	pageSite := siteOf(pageURL)
	out := make([]AssetInfo, len(refs))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, r := range refs {
		out[i] = AssetInfo{URL: r.url, Kind: r.kind, RenderBlocking: r.renderBlocking}
		s := siteOf(r.url)
		out[i].ThirdParty = s != "" && pageSite != "" && s != pageSite
		wg.Add(1)
		go func(a *AssetInfo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			probeAsset(ctx, client, a, ua)
		}(&out[i])
	}
	wg.Wait()
	return out
}

func probeAsset(ctx context.Context, client *http.Client, a *AssetInfo, ua string) {
	u, err := url.Parse(a.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		a.Error = "not an http(s) URL"
		return
	}
	do := func(method string, ranged bool) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, a.URL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Accept-Encoding", "gzip, br")
		if ranged {
			req.Header.Set("Range", "bytes=0-0")
		}
		return client.Do(req)
	}
	start := time.Now()
	res, err := do(http.MethodHead, false)
	if err == nil && (res.StatusCode == http.StatusMethodNotAllowed || res.StatusCode == http.StatusNotImplemented) {
		res.Body.Close()
		res, err = do(http.MethodGet, true)
	}
	a.TotalMs = ms(start, time.Now())
	if err != nil {
		a.Error = oneLine(err.Error())
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4<<10))
	res.Body.Close()
	a.Status = res.StatusCode
	a.Size = totalSize(res)
	a.Encoding = strings.ToLower(res.Header.Get("Content-Encoding"))
	a.CacheControl = res.Header.Get("Cache-Control")
}

// siteOf returns the registrable domain (eTLD+1) of rawURL's host, or the host itself.
func siteOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	if h == "" {
		return ""
	}
	if s, err := publicsuffix.EffectiveTLDPlusOne(h); err == nil {
		return s
	}
	return h
}
