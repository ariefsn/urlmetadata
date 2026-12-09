package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	urlmetadata "github.com/ariefsn/url-metadata"
)

func server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/404" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html lang="en"><head><title>CLI Test</title><meta name="description" content="desc">
			<link rel="icon" href="/i.svg"><link rel="stylesheet" href="/a.css"></head></html>`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestCLIModes(t *testing.T) {
	srv := server(t)

	code, out, _ := runCLI("-allow-private", srv.URL)
	var m urlmetadata.UrlMetadata
	if code != 0 || json.Unmarshal([]byte(out), &m) != nil || m.Title != "CLI Test" {
		t.Fatalf("default: code=%d out=%s", code, out)
	}

	code, out, _ = runCLI("-allow-private", "-best", "-compact", srv.URL)
	if code != 0 || strings.Count(out, "\n") != 1 || !strings.Contains(out, `"icon":"`+srv.URL+`/i.svg"`) {
		t.Errorf("best: code=%d out=%s", code, out)
	}

	code, out, _ = runCLI("-allow-private", "-check", "-assets", srv.URL)
	var rep urlmetadata.CheckReport
	if code != 0 || json.Unmarshal([]byte(out), &rep) != nil || len(rep.Findings) == 0 {
		t.Errorf("check: code=%d out=%s", code, out)
	}

	code, out, _ = runCLI("-allow-private", "-trace", "-assets", srv.URL)
	if code != 0 || !strings.Contains(out, "ttfb") || !strings.Contains(out, "asset stylesheet") {
		t.Errorf("trace: code=%d out=%s", code, out)
	}

	code, out, _ = runCLI("-allow-private", "-best", srv.URL+"/a", srv.URL+"/b")
	var many []map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &many) != nil || len(many) != 2 {
		t.Errorf("many: code=%d out=%s", code, out)
	}
}

func TestCLIErrors(t *testing.T) {
	srv := server(t)
	if code, _, errs := runCLI(); code != 2 || !strings.Contains(errs, "usage") {
		t.Errorf("no args: %d %s", code, errs)
	}
	if code, _, _ := runCLI("-nope"); code != 2 {
		t.Errorf("bad flag: %d", code)
	}
	if code, out, _ := runCLI("-version"); code != 0 || !strings.Contains(out, urlmetadata.Version) {
		t.Errorf("version: %d %s", code, out)
	}
	if code, _, errs := runCLI(srv.URL); code != 1 || !strings.Contains(errs, "IP address host not allowed") {
		t.Errorf("ip without -allow-private: %d %s", code, errs)
	}
	code, out, errs := runCLI("-allow-private", "-best", srv.URL, srv.URL+"/404")
	if code != 1 || !strings.Contains(errs, "404") || !strings.Contains(out, "CLI Test") {
		t.Errorf("partial failure: %d %s %s", code, out, errs)
	}
}

func TestPrintTraceWithoutNetwork(t *testing.T) {
	var b bytes.Buffer
	printTrace(&b, &urlmetadata.UrlMetadata{URL: "https://x"})
	if !strings.Contains(b.String(), "no network data") {
		t.Error(b.String())
	}
}
