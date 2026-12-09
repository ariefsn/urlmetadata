package urlmetadata

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
)

func icoBytes(sizes ...int) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	for _, s := range sizes {
		e := make([]byte, 16)
		if s < 256 {
			e[0], e[1] = byte(s), byte(s)
		}
		b.Write(e)
	}
	return b.Bytes()
}

func TestProbeImage(t *testing.T) {
	var jpg, gf bytes.Buffer
	jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil)
	gif.Encode(&gf, image.NewPaletted(image.Rect(0, 0, 8, 9), color.Palette{color.Black, color.White}), nil)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "" {
			t.Error("probe should send a Range header")
		}
		switch r.URL.Path {
		case "/a.png":
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Range", "bytes 0-65535/123456")
			w.WriteHeader(http.StatusPartialContent)
			w.Write(pngBytes(t, 64, 32))
		case "/a.jpg":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write(jpg.Bytes())
		case "/a.gif":
			w.Header().Set("Content-Type", "image/gif")
			w.Write(gf.Bytes())
		case "/favicon.ico":
			w.Header().Set("Content-Type", "image/x-icon")
			w.Write(icoBytes(16, 32, 256))
		case "/ico-as-png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(icoBytes(48))
		case "/a.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := SafeClient(WithAllowPrivate())
	ctx := context.Background()

	tests := []struct {
		path      string
		ok        bool
		w, h      int
		ct        string
		size      int64
		errSubstr string
	}{
		{"/a.png", true, 64, 32, "image/png", 123456, ""},
		{"/a.jpg", true, 40, 30, "image/jpeg", 0, ""},
		{"/a.gif", true, 8, 9, "image/gif", 0, ""},
		{"/favicon.ico", true, 256, 256, "image/x-icon", 0, ""},
		{"/ico-as-png", true, 48, 48, "image/png", 0, ""},
		{"/a.svg", true, 0, 0, "image/svg+xml", 0, ""},
		{"/page", false, 0, 0, "text/html", 0, "not an image"},
		{"/missing.png", false, 0, 0, "", 0, "HTTP 404"},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			i := ProbeImage(ctx, c, srv.URL+tc.path)
			if i.OK != tc.ok || i.Width != tc.w || i.Height != tc.h || i.ContentType != tc.ct {
				t.Errorf("got %+v", i)
			}
			if tc.size > 0 && i.Size != tc.size {
				t.Errorf("size = %d", i.Size)
			}
			if tc.errSubstr != "" && !bytes.Contains([]byte(i.Error), []byte(tc.errSubstr)) {
				t.Errorf("error = %q", i.Error)
			}
		})
	}

	if i := ProbeImage(ctx, nil, "data:image/png;base64,AA"); i.OK || i.Error == "" {
		t.Errorf("data uri = %+v", i)
	}
	if i := ProbeImage(ctx, c, "http://127.0.0.1:1/x.png"); i.OK || i.Error == "" {
		t.Errorf("unreachable = %+v", i)
	}
	if i := ProbeImage(ctx, nil, srv.URL+"/a.png"); i.OK || i.Error == "" {
		t.Errorf("default client must block loopback: %+v", i)
	}
}

func TestIcoSize(t *testing.T) {
	if w, h := icoSize([]byte("nope")); w != 0 || h != 0 {
		t.Error("short input")
	}
	if w, _ := icoSize(icoBytes(16, 64)); w != 64 {
		t.Errorf("w = %d", w)
	}
	trunc := icoBytes(16, 32)[:6+16+1]
	if w, _ := icoSize(trunc); w != 16 {
		t.Errorf("truncated directory w = %d", w)
	}
}

func TestSiteOf(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.example.co.uk/a": "example.co.uk",
		"https://cdn.example.com/x":   "example.com",
		"http://localhost:8080/":      "localhost",
		"%zz":                         "",
		"/relative":                   "",
	} {
		if got := siteOf(in); got != want {
			t.Errorf("siteOf(%q) = %q, want %q", in, got, want)
		}
	}
}
