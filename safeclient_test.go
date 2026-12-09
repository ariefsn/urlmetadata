package urlmetadata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "0.1.2.3", "224.0.0.1", "255.255.255.255", "192.0.2.1", "198.18.0.1", "240.0.0.1",
		"::1", "::", "fe80::1", "fc00::1", "fd12:3456::1", "ff02::1", "::ffff:127.0.0.1",
		"::ffff:10.0.0.1", "::ffff:169.254.169.254", "64:ff9b::a00:1", "2001:db8::1",
	}
	allowed := []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "2606:4700:4700::1111", "::ffff:8.8.8.8"}
	for _, s := range blocked {
		if !IsBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s should be blocked", s)
		}
	}
	for _, s := range allowed {
		if IsBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
	if !IsBlockedIP(netip.Addr{}) {
		t.Error("invalid addr should be blocked")
	}
}

func TestDialControl(t *testing.T) {
	if err := dialControl("tcp", "127.0.0.1:80", nil); !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("loopback: %v", err)
	}
	if err := dialControl("tcp", "garbage", nil); !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("garbage: %v", err)
	}
	if err := dialControl("tcp", "[2606:4700:4700::1111]:443", nil); err != nil {
		t.Errorf("public: %v", err)
	}
}

func TestSafeClient(t *testing.T) {
	hops := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/loop":
			hops++
			http.Redirect(w, r, "/loop", http.StatusFound)
		case r.URL.Path == "/ftp":
			http.Redirect(w, r, "ftp://example.com/", http.StatusFound)
		case r.URL.Path == "/slow":
			time.Sleep(300 * time.Millisecond)
		default:
			w.Write([]byte("ok"))
		}
	}))
	defer srv.Close()
	get := func(c *http.Client, path string) error {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+path, nil)
		res, err := c.Do(req)
		if err == nil {
			res.Body.Close()
		}
		return err
	}

	if err := get(SafeClient(), "/"); !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("default must block loopback: %v", err)
	}
	if err := get(SafeClient(WithAllowPrivate()), "/"); err != nil {
		t.Errorf("allow private: %v", err)
	}
	err := get(SafeClient(WithAllowPrivate(), WithMaxRedirects(2)), "/loop")
	if err == nil || !strings.Contains(err.Error(), "stopped after 2 redirects") || hops != 3 {
		t.Errorf("redirects: err=%v hops=%d", err, hops)
	}
	if err := get(SafeClient(WithAllowPrivate()), "/ftp"); !errors.Is(err, ErrInvalidURL) {
		t.Errorf("ftp redirect: %v", err)
	}
	if err := get(SafeClient(WithAllowPrivate(), WithTimeout(50*time.Millisecond)), "/slow"); err == nil {
		t.Error("timeout: want error")
	}
	if c := SafeClient(); c.Transport.(*http.Transport).Proxy != nil {
		t.Error("proxy from environment must be disabled")
	}
}
