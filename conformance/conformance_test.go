package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dnoe/ledeslint/pkg/frame"
	"github.com/dnoe/ledeslint/pkg/utbms"
)

func TestOfflineConformance(t *testing.T) {
	rep, err := RunOffline(Config{})
	if err != nil {
		t.Fatalf("RunOffline failed: %v", err)
	}
	t.Log("\n" + FormatText(rep))
	if rep.Failed > 0 {
		t.Fatalf("offline conformance had %d failure(s)", rep.Failed)
	}
	if rep.Passed != len(offlineCases) {
		t.Fatalf("expected %d passed cases, got %d", len(offlineCases), rep.Passed)
	}
}

func TestEmbeddedFixturesIntegrity(t *testing.T) {
	var count int
	err := fs.WalkDir(EmbeddedTestdata, "testdata", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		count++
		raw, err := EmbeddedTestdata.ReadFile(path)
		if err != nil {
			return err
		}
		if len(raw) == 0 {
			t.Errorf("fixture %s is empty", path)
		}
		for _, forbidden := range []string{"lds_live_", "sk_live_", "rk_live_", "SG."} {
			if strings.Contains(string(raw), forbidden) {
				t.Errorf("fixture %s contains forbidden token %q", path, forbidden)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
	if count < 50 {
		t.Fatalf("expected at least 50 embedded fixtures, got %d", count)
	}
}

func TestLiveConformanceRunnerWithMockServer(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`<html><title>ledeshook</title></html>`))
	})
	mux.HandleFunc("/llms.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("# ledeshook\n"))
	})
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("User-agent: *\nSitemap: https://ledeshook.dev/sitemap.xml\n"))
	})
	mux.HandleFunc("/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"openapi":"3.1.0","info":{"title":"ledeshook"}}`))
	})
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0"?><urlset></urlset>`))
	})
	mux.HandleFunc("/varz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusForbidden)
	})
	mux.HandleFunc("/statusz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusForbidden)
	})
	mux.HandleFunc("/v1/usage", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer lds_test_mock" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"units_used":0}`))
	})
	mux.HandleFunc("/v1/demo/inspect", func(w http.ResponseWriter, r *http.Request) {
		handleParseLike(w, r, false)
	})
	mux.HandleFunc("/v1/parse", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer lds_test_mock" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Meter-Units", "1")
		handleParseLike(w, r, true)
	})
	mux.HandleFunc("/v1/generate", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer lds_test_mock" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Meter-Units", "1")
		target := r.URL.Query().Get("target")
		var doc *frame.Document
		switch target {
		case "1998b":
			raw, _ := EmbeddedTestdata.ReadFile("testdata/valid_1998b.txt")
			doc, _ = frame.Parse(raw, frame.ParseOptions{})
		case "98bi_v2":
			raw, _ := EmbeddedTestdata.ReadFile("testdata/valid_98bi_v2_eur_vat.txt")
			doc, _ = frame.Parse(raw, frame.ParseOptions{})
		case "xml21":
			raw, _ := EmbeddedTestdata.ReadFile("testdata/valid_xml21.xml")
			doc, _ = frame.Parse(raw, frame.ParseOptions{})
		default:
			http.Error(w, "unknown target", http.StatusBadRequest)
			return
		}
		out, err := frame.Format(doc, doc.Dialect)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "ledes": string(out)})
	})
	mux.HandleFunc("/v1/convert", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer lds_test_mock" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Meter-Units", "1")
		var body []byte
		if r.Body != nil {
			defer r.Body.Close()
			buf := make([]byte, 1<<20)
			n, _ := r.Body.Read(buf)
			body = buf[:n]
		}
		repair := r.URL.Query().Get("repair")
		opts := frame.ParseOptions{
			RepairMojibake: strings.Contains(repair, "mojibake") || strings.Contains(repair, "all"),
			RepairPipes:    strings.Contains(repair, "pipes") || strings.Contains(repair, "all"),
		}
		doc, err := frame.Parse(body, opts)
		if err != nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		var target frame.Dialect
		switch r.URL.Query().Get("target") {
		case "1998b":
			target = frame.Dialect1998B
		case "98bi_v2":
			target = frame.Dialect98BIV2
		case "xml21":
			target = frame.DialectXML21
		}
		out, err := frame.Format(doc, target)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write(out)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	rep, err := Run(context.Background(), Config{
		BaseURL:     srv.URL,
		WebURL:      srv.URL,
		APIKey:      "lds_test_mock",
		Profiles:    []string{ProfileAll},
		RequireAuth: true,
		HTTPClient:  srv.Client(),
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	t.Log("\n" + FormatText(rep))
	if rep.Failed > 0 {
		t.Fatalf("expected 0 failures against mock server, got %d", rep.Failed)
	}
	if rep.Skipped > 0 {
		t.Fatalf("expected 0 skips, got %d", rep.Skipped)
	}
	if rep.TotalUnitsBilled == 0 {
		t.Fatalf("expected TotalUnitsBilled > 0")
	}
}

func handleParseLike(w http.ResponseWriter, r *http.Request, checkMathAndUTBMS bool) {
	if r.Body == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	defer r.Body.Close()
	buf := make([]byte, 1<<20)
	var body []byte
	for {
		n, err := r.Body.Read(buf)
		if n > 0 {
			body = append(body, buf[:n]...)
		}
		if err != nil {
			break
		}
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"valid": false, "error_code": "ERR_EMPTY_PAYLOAD"})
		return
	}
	repair := r.URL.Query().Get("repair")
	opts := frame.ParseOptions{
		RepairMojibake: strings.Contains(repair, "mojibake") || strings.Contains(repair, "all"),
		RepairPipes:    strings.Contains(repair, "pipes") || strings.Contains(repair, "all"),
	}
	doc, err := frame.Parse(body, opts)
	if err != nil {
		code := "ERR_PARSE"
		if errors.Is(err, frame.ErrXMLDTDProhibited) {
			code = "ERR_XML_DTD_PROHIBITED"
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{"valid": false, "error_code": code, "error": err.Error()})
		return
	}
	diags := append([]frame.Diagnostic(nil), doc.Diagnostics...)
	if checkMathAndUTBMS {
		diags = append(diags, frame.ValidateMath(doc, frame.RoundingHalfUp)...)
		for _, inv := range doc.Invoices {
			for _, li := range inv.LineItems {
				for _, iss := range utbms.ValidateLineCodesWithTimekeeper(li.Type, li.TaskCode, li.ActivityCode, li.ExpenseCode, li.TimekeeperID, li.TimekeeperClass, true) {
					sev := iss.Severity
					if sev == "" {
						sev = "error"
					}
					diags = append(diags, frame.Diagnostic{Severity: sev, Code: iss.Code, Message: iss.Message})
				}
			}
		}
	}
	hasErr := false
	for _, d := range diags {
		if d.Severity == "error" {
			hasErr = true
			break
		}
	}
	if hasErr {
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"valid":       !hasErr,
		"dialect":     doc.Dialect,
		"diagnostics": diags,
	})
}

func TestVerifyJSONDialectSourceDialect(t *testing.T) {
	if err := verifyJSONDialect([]byte(`{"source_dialect":"ledes_1998b"}`), frame.Dialect98BIV2); err == nil {
		t.Fatalf("expected verifyJSONDialect to reject mismatched source_dialect")
	}
	if err := verifyJSONValidAndDialect([]byte(`{"valid":true,"source_dialect":"ledes_98bi_v2"}`), frame.DialectXML21); err == nil {
		t.Fatalf("expected verifyJSONValidAndDialect to reject mismatched source_dialect")
	}
	if err := verifyJSONValidAndDialect([]byte(`{"valid":true,"source_dialect":"ledes_xml_21"}`), frame.DialectXML21); err != nil {
		t.Fatalf("verifyJSONValidAndDialect unexpected error: %v", err)
	}
}

func TestLiveConformance(t *testing.T) {
	baseURL := strings.TrimSpace(os.Getenv("LEDESHOOK_E2E_URL"))
	if baseURL == "" {
		t.Skip("set LEDESHOOK_E2E_URL to run live protocol conformance tests")
	}
	webURL := strings.TrimSpace(os.Getenv("LEDESHOOK_E2E_WEB_URL"))
	apiKey := strings.TrimSpace(os.Getenv("LEDESHOOK_API_KEY"))
	profEnv := strings.TrimSpace(os.Getenv("LEDESHOOK_E2E_PROFILE"))
	var profiles []string
	if profEnv != "" {
		profiles = strings.Split(profEnv, ",")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	rep, err := Run(ctx, Config{
		BaseURL:     baseURL,
		WebURL:      webURL,
		APIKey:      apiKey,
		Profiles:    profiles,
		RequireAuth: apiKey != "",
	})
	if err != nil {
		t.Fatalf("conformance.Run failed: %v", err)
	}
	t.Log("\n" + FormatText(rep))
	if rep.Failed > 0 {
		t.Fatalf("%d conformance case(s) failed", rep.Failed)
	}
}
