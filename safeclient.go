package urlmetadata

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrBlockedAddress is returned when SafeClient refuses to connect to a non-public IP address.
var ErrBlockedAddress = errors.New("urlmetadata: blocked non-public address")

type safeClientConfig struct {
	timeout      time.Duration
	maxRedirects int
	allowPrivate bool
}

// SafeClientOption configures SafeClient.
type SafeClientOption func(*safeClientConfig)

// WithTimeout sets the overall request timeout (default 10s).
func WithTimeout(d time.Duration) SafeClientOption {
	return func(c *safeClientConfig) { c.timeout = d }
}

// WithMaxRedirects sets how many redirects are followed (default 5).
func WithMaxRedirects(n int) SafeClientOption {
	return func(c *safeClientConfig) { c.maxRedirects = n }
}

// WithAllowPrivate disables the address check. Only use it for tests or trusted input.
func WithAllowPrivate() SafeClientOption {
	return func(c *safeClientConfig) { c.allowPrivate = true }
}

var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // CGNAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64 can reach IPv4 internals
	netip.MustParsePrefix("2001:db8::/32"),
}

// IsBlockedIP reports whether SafeClient refuses to dial ip: loopback, private, link-local
// (including 169.254.169.254 cloud metadata), CGNAT, multicast, unspecified, documentation and
// reserved ranges. IPv4-mapped IPv6 addresses are checked as IPv4.
func IsBlockedIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return true
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if ip.Is4() && ip == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func dialControl(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, address)
	}
	if IsBlockedIP(ap.Addr()) {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, ap.Addr())
	}
	return nil
}

// SafeClient returns an *http.Client for fetching untrusted URLs. It checks every resolved IP at
// dial time (so DNS rebinding and redirects to internal hosts are refused), ignores proxy
// environment variables, follows at most 5 redirects to http(s) URLs only, and times out after
// 10 seconds by default.
func SafeClient(opts ...SafeClientOption) *http.Client {
	cfg := safeClientConfig{timeout: 10 * time.Second, maxRedirects: 5}
	for _, o := range opts {
		o(&cfg)
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	if !cfg.allowPrivate {
		dialer.Control = dialControl
	}
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: cfg.timeout,
		ExpectContinueTimeout: time.Second,
		// Old TLS versions are accepted so Check can report them instead of failing the fetch.
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS10}, //nolint:gosec
	}
	maxRedirects := cfg.maxRedirects
	return &http.Client{
		Timeout:   cfg.timeout,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return fmt.Errorf("urlmetadata: stopped after %d redirects", maxRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("%w: redirect to scheme %q", ErrInvalidURL, req.URL.Scheme)
			}
			return nil
		},
	}
}
