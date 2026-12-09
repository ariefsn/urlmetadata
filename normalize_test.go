package urlmetadata

import (
	"errors"
	"testing"
)

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		in, want string
		opt      NormalizeOptions
		bad      bool
	}{
		{in: "Example.COM", want: "https://example.com/"},
		{in: "  example.com/Path?q=1#frag  ", want: "https://example.com/Path?q=1"},
		{in: "http://example.com:80/", want: "http://example.com/"},
		{in: "https://example.com:443", want: "https://example.com/"},
		{in: "https://example.com:8443/x", want: "https://example.com:8443/x"},
		{in: "example.com.", want: "https://example.com/"},
		{in: "//cdn.example.com/a", want: "https://cdn.example.com/a"},
		{in: "HTTPS://Bücher.example/", want: "https://xn--bcher-kva.example/"},
		{in: "例え.jp", want: "https://xn--r8jz45g.jp/"},
		{in: "example.com", opt: NormalizeOptions{DefaultScheme: "http"}, want: "http://example.com/"},
		{in: "10.0.0.1", opt: NormalizeOptions{AllowIP: true}, want: "https://10.0.0.1/"},
		{in: "http://[::1]:8080/", opt: NormalizeOptions{AllowIP: true}, want: "http://[::1]:8080/"},
		{in: "http://[::1]/", opt: NormalizeOptions{AllowIP: true}, want: "http://[::1]/"},
		{in: "", bad: true},
		{in: "   ", bad: true},
		{in: "ftp://example.com", bad: true},
		{in: "javascript:alert(1)", bad: true},
		{in: "https://user:pass@example.com", bad: true},
		{in: "https://", bad: true},
		{in: "10.0.0.1", bad: true},
		{in: "http://[::1]/", bad: true},
		{in: "example.com:99999", bad: true},
		{in: "example.com:abc", bad: true},
		{in: "https://exa mple.com", bad: true},
		{in: "https://xn--a.com", bad: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			u, err := NormalizeURL(tc.in, tc.opt)
			if tc.bad {
				if err == nil {
					t.Fatalf("want error, got %s", u)
				}
				if !errors.Is(err, ErrInvalidURL) {
					t.Fatalf("error %v does not wrap ErrInvalidURL", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if u.String() != tc.want {
				t.Errorf("got %s, want %s", u, tc.want)
			}
		})
	}
}
