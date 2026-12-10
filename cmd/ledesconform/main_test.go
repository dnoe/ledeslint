package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dnoe/ledeslint/conformance"
)

func TestLedesConformVersion(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"--version"}, &out, &errBuf); code != 0 {
		t.Fatalf("expected 0, got %d (%s)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "ledesconform") {
		t.Fatalf("unexpected version output: %s", out.String())
	}
}

func TestLedesConformOfflineTextAndJSON(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"--offline"}, &out, &errBuf); code != 0 {
		t.Fatalf("--offline failed (code=%d): stdout=%s stderr=%s", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "offline/valid_1998b") || !strings.Contains(out.String(), "failed=0") {
		t.Fatalf("unexpected offline text output:\n%s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--offline", "--format", "json", "--filter", "valid_xml21_jpy_currency_order"}, &out, &errBuf); code != 0 {
		t.Fatalf("--offline --format json failed (code=%d): %s", code, errBuf.String())
	}
	var rep conformance.SuiteReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, out.String())
	}
	if rep.Passed != 1 || rep.Failed != 0 || len(rep.Results) != 1 || rep.Results[0].Name != "offline/valid_xml21_jpy_currency_order" {
		t.Fatalf("unexpected filtered report: %+v", rep)
	}
}

func TestLedesConformUnknownProfileAndRequireAuth(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"--profile", "bogus"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 for unknown profile, got %d", code)
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--profile", "parse", "--require-auth", "--api-key", ""}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 for --require-auth without key, got %d", code)
	}
}

func TestLedesConformLivePublicProfileMock(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html>ledeshook</html>`))
	})
	mux.HandleFunc("/llms.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ledeshook"))
	})
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("Sitemap: https://ledeshook.dev/sitemap.xml\n"))
	})
	mux.HandleFunc("/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"openapi":"3.1.0"}`))
	})
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<urlset></urlset>`))
	})
	mux.HandleFunc("/varz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusForbidden)
	})
	mux.HandleFunc("/statusz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusForbidden)
	})
	mux.HandleFunc("/v1/parse", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	mux.HandleFunc("/v1/generate", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	mux.HandleFunc("/v1/convert", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	mux.HandleFunc("/v1/usage", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	mux.HandleFunc("/v1/demo/inspect", func(w http.ResponseWriter, r *http.Request) {
		var buf [4096]byte
		n, _ := r.Body.Read(buf[:])
		if strings.Contains(string(buf[:n]), "<!DOCTYPE") {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"error_code":"ERR_XML_DTD_PROHIBITED"}`))
			return
		}
		_, _ = w.Write([]byte(`{"valid":true}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	var out, errBuf bytes.Buffer
	code := run([]string{"--base-url", srv.URL, "--web-url", srv.URL, "--profile", "public"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("public profile failed (code=%d):\nstdout=%s\nstderr=%s", code, out.String(), errBuf.String())
	}
}
