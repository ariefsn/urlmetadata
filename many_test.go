package urlmetadata

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseMany(t *testing.T) {
	var inflight, peak atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := inflight.Add(1)
		defer inflight.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		if r.URL.Path == "/bad" {
			http.NotFound(w, r)
			return
		}
		writeHTML(w, fmt.Sprintf("<title>%s</title>", r.URL.Path))
	}))
	defer srv.Close()

	urls := []string{srv.URL + "/a", srv.URL + "/bad", srv.URL + "/c", srv.URL + "/d", srv.URL + "/e", "ftp://x"}
	res := ParseMany(context.Background(), urls, 2, testOpts())
	if len(res) != len(urls) {
		t.Fatalf("len = %d", len(res))
	}
	for i, r := range res {
		if r.URL != urls[i] {
			t.Errorf("order: %d = %s", i, r.URL)
		}
	}
	eq(t, res[0].Meta.Title, "/a")
	eq(t, res[4].Meta.Title, "/e")
	if !errors.Is(res[1].Err, ErrStatus) || res[1].Error == "" || res[1].Meta != nil {
		t.Errorf("bad = %+v", res[1])
	}
	if !errors.Is(res[5].Err, ErrInvalidURL) {
		t.Errorf("ftp = %+v", res[5])
	}
	if peak.Load() > 2 {
		t.Errorf("peak concurrency = %d", peak.Load())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res = ParseMany(ctx, urls[:3], 0, testOpts())
	for _, r := range res {
		if !errors.Is(r.Err, context.Canceled) {
			t.Errorf("cancelled: %+v", r)
		}
	}
	if len(ParseMany(context.Background(), nil, 3)) != 0 {
		t.Error("empty input")
	}
}
