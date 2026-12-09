package urlmetadata

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

// NormalizeOptions configures NormalizeURL.
type NormalizeOptions struct {
	// AllowIP accepts IP-literal hosts such as http://10.0.0.1/. Off by default.
	AllowIP bool
	// DefaultScheme is used when the input has none. Default "https".
	DefaultScheme string
}

// NormalizeURL turns user input such as "Example.com", "www.例え.jp/path" or
// "http://example.com:80/#x" into a canonical absolute URL: it trims, adds a scheme, lowercases
// and punycodes the host, drops default ports and the fragment, and sets "/" as the empty path.
// It rejects userinfo, schemes other than http/https, empty hosts and (unless AllowIP is set) IP
// literals.
func NormalizeURL(input string, opts ...NormalizeOptions) (*url.URL, error) {
	var opt NormalizeOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.DefaultScheme == "" {
		opt.DefaultScheme = "https"
	}

	s := strings.TrimSpace(input)
	if s == "" {
		return nil, fmt.Errorf("%w: empty", ErrInvalidURL)
	}
	if strings.HasPrefix(s, "//") {
		s = opt.DefaultScheme + ":" + s
	} else if !strings.Contains(s, "://") {
		s = opt.DefaultScheme + "://" + s
	}

	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%w: scheme %q not allowed", ErrInvalidURL, u.Scheme)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: userinfo not allowed", ErrInvalidURL)
	}

	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return nil, fmt.Errorf("%w: missing host", ErrInvalidURL)
	}
	port := u.Port()

	if ip, err := netip.ParseAddr(host); err == nil {
		if !opt.AllowIP {
			return nil, fmt.Errorf("%w: IP address host not allowed", ErrInvalidURL)
		}
		host = ip.String()
	} else {
		ascii, err := idna.Lookup.ToASCII(host)
		if err != nil {
			return nil, fmt.Errorf("%w: host %q: %v", ErrInvalidURL, host, err)
		}
		host = ascii
	}

	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("%w: bad port %q", ErrInvalidURL, port)
		}
		if (u.Scheme == "http" && n == 80) || (u.Scheme == "https" && n == 443) {
			port = ""
		}
	}
	if port != "" {
		u.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	} else {
		u.Host = host
	}

	u.Fragment = ""
	u.RawFragment = ""
	if u.Path == "" {
		u.Path = "/"
		u.RawPath = ""
	}
	return u, nil
}
