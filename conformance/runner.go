package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dnoe/ledeslint/pkg/frame"
	"github.com/dnoe/ledeslint/pkg/redact"
	"github.com/dnoe/ledeslint/pkg/utbms"
)

func resolveProfiles(cfg Config) ([]string, error) {
	raw := cfg.Profiles
	if len(raw) == 0 {
		if strings.TrimSpace(cfg.APIKey) != "" {
			raw = []string{ProfileAll}
		} else {
			raw = []string{ProfilePublic}
		}
	}
	seen := make(map[string]bool)
	var out []string
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, item := range raw {
		for _, tok := range strings.Split(item, ",") {
			p := strings.ToLower(strings.TrimSpace(tok))
			switch p {
			case "":
				continue
			case ProfilePublic, ProfileNegative, ProfileParse, ProfileGenerate, ProfileConvert:
				add(p)
			case ProfileAll:
				add(ProfilePublic)
				add(ProfileNegative)
				add(ProfileParse)
				add(ProfileGenerate)
				add(ProfileConvert)
			default:
				return nil, fmt.Errorf("unknown conformance profile %q", p)
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no valid conformance profiles selected")
	}
	return out, nil
}

func hasProfile(list []string, target string) bool {
	for _, p := range list {
		if p == target {
			return true
		}
	}
	return false
}

func matchesFilter(filter, name string) bool {
	if strings.TrimSpace(filter) == "" {
		return true
	}
	return strings.Contains(strings.ToLower(name), strings.ToLower(strings.TrimSpace(filter)))
}

// RunOffline validates all embedded golden fixtures against pkg/frame, pkg/utbms, and pkg/redact.
func RunOffline(cfg Config) (*SuiteReport, error) {
	rep := &SuiteReport{
		BaseURL:   "offline",
		WebURL:    "offline",
		Profiles:  []string{"offline"},
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	addResult := func(cr CaseResult) {
		rep.Results = append(rep.Results, cr)
		switch cr.Status {
		case "pass":
			rep.Passed++
		case "fail":
			rep.Failed++
		case "skip":
			rep.Skipped++
		}
	}

	for _, tc := range offlineCases {
		if !matchesFilter(cfg.Filter, tc.Name) {
			continue
		}
		start := time.Now()
		cr := CaseResult{Name: tc.Name, Profile: "offline"}
		raw, err := EmbeddedTestdata.ReadFile(tc.Fixture)
		if err != nil {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("read fixture %s: %v", tc.Fixture, err)
			cr.DurationMs = time.Since(start).Milliseconds()
			addResult(cr)
			continue
		}
		if err := evalOfflineCase(tc, raw); err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
		} else {
			cr.Status = "pass"
		}
		cr.DurationMs = time.Since(start).Milliseconds()
		addResult(cr)
	}

	return rep, nil
}

func evalOfflineCase(tc offlineCase, raw []byte) error {
	switch tc.Expectation {
	case expectXMLDTDBlocked:
		_, derr := frame.DetectDialect(raw)
		if !errors.Is(derr, frame.ErrXMLDTDProhibited) {
			return fmt.Errorf("DetectDialect: expected ErrXMLDTDProhibited, got %v", derr)
		}
		_, perr := frame.Parse(raw, frame.ParseOptions{})
		if !errors.Is(perr, frame.ErrXMLDTDProhibited) {
			return fmt.Errorf("Parse: expected ErrXMLDTDProhibited, got %v", perr)
		}
		return nil

	case expectValid:
		d, err := frame.DetectDialect(raw)
		if err != nil {
			return fmt.Errorf("DetectDialect: %w", err)
		}
		if d != tc.ExpectedDialect {
			return fmt.Errorf("DetectDialect = %q, want %q", d, tc.ExpectedDialect)
		}
		doc, err := frame.Parse(raw, frame.ParseOptions{})
		if err != nil {
			return fmt.Errorf("Parse: %w", err)
		}
		for _, diag := range doc.Diagnostics {
			if diag.Severity == "error" || (!tc.AllowWarnings && diag.Severity == "warning") {
				return fmt.Errorf("unexpected parse diagnostic: %+v", diag)
			}
		}
		if tc.WantDiagCode != "" && !hasDiagCode(doc.Diagnostics, tc.WantDiagCode) {
			return fmt.Errorf("expected diagnostic %s, got %+v", tc.WantDiagCode, doc.Diagnostics)
		}
		if err := verifyDocumentMathAndUTBMS(doc, true); err != nil {
			return err
		}
		formatted, err := frame.Format(doc, doc.Dialect)
		if err != nil {
			return fmt.Errorf("Format(%s): %w", doc.Dialect, err)
		}
		reparsed, err := frame.Parse(formatted, frame.ParseOptions{})
		if err != nil {
			return fmt.Errorf("re-parse formatted: %w", err)
		}
		if err := verifyDocumentMathAndUTBMS(reparsed, true); err != nil {
			return fmt.Errorf("formatted roundtrip: %w", err)
		}
		if len(doc.Invoices) > 0 && len(reparsed.Invoices) > 0 && doc.Invoices[0].InvoiceTaxCurrency != "" {
			if reparsed.Invoices[0].InvoiceTaxCurrency != doc.Invoices[0].InvoiceTaxCurrency {
				return fmt.Errorf("formatted roundtrip lost InvoiceTaxCurrency: got %q, want %q", reparsed.Invoices[0].InvoiceTaxCurrency, doc.Invoices[0].InvoiceTaxCurrency)
			}
		}
		redacted, err := redact.Redact(raw, redact.Options{Salt: "conformance-salt"})
		if err != nil {
			return fmt.Errorf("redact.Redact: %w", err)
		}
		redDoc, err := frame.Parse(redacted, frame.ParseOptions{})
		if err != nil {
			return fmt.Errorf("re-parse redacted: %w", err)
		}
		if err := verifyDocumentMathAndUTBMS(redDoc, true); err != nil {
			return fmt.Errorf("redacted math/UTBMS drift: %w", err)
		}
		if len(doc.Invoices) > 0 && len(redDoc.Invoices) > 0 {
			if doc.Invoices[0].ReportedTotalMinor != redDoc.Invoices[0].ReportedTotalMinor {
				return fmt.Errorf("redactor altered ReportedTotalMinor: %d != %d", redDoc.Invoices[0].ReportedTotalMinor, doc.Invoices[0].ReportedTotalMinor)
			}
			if doc.Invoices[0].ClientID != "" && doc.Invoices[0].ClientID == redDoc.Invoices[0].ClientID {
				return fmt.Errorf("redactor failed to mask ClientID %q", doc.Invoices[0].ClientID)
			}
			if doc.Invoices[0].InvoiceNumber != "" && doc.Invoices[0].InvoiceNumber == redDoc.Invoices[0].InvoiceNumber {
				return fmt.Errorf("redactor failed to mask InvoiceNumber %q", doc.Invoices[0].InvoiceNumber)
			}
		}
		return nil

	case expectParseError:
		_, perr := frame.Parse(raw, frame.ParseOptions{})
		if perr == nil {
			return fmt.Errorf("expected parse error %v, got nil", tc.WantErr)
		}
		if tc.WantErr != nil && !errors.Is(perr, tc.WantErr) {
			return fmt.Errorf("Parse: expected %v, got %v", tc.WantErr, perr)
		}
		return nil

	case expectDiagCodes:
		doc, err := frame.Parse(raw, frame.ParseOptions{})
		if err != nil {
			return fmt.Errorf("Parse: %w", err)
		}
		diags := append([]frame.Diagnostic(nil), doc.Diagnostics...)
		diags = append(diags, frame.ValidateMath(doc, frame.RoundingHalfUp)...)
		for _, inv := range doc.Invoices {
			for _, li := range inv.LineItems {
				for _, iss := range utbms.ValidateLineCodesWithTimekeeper(li.Type, li.TaskCode, li.ActivityCode, li.ExpenseCode, li.TimekeeperID, li.TimekeeperClass, true) {
					sev := iss.Severity
					if sev == "" {
						sev = "error"
					}
					diags = append(diags, frame.Diagnostic{
						Severity: sev,
						Code:     iss.Code,
						Line:     li.RowIndex,
						Field:    iss.Field,
						Message:  iss.Message,
					})
				}
			}
		}
		for _, wantCode := range tc.WantDiagCodes {
			if !hasDiagCode(diags, wantCode) {
				return fmt.Errorf("expected diagnostic code %q in %+v", wantCode, diags)
			}
		}
		return nil

	case expectMathDrift:
		doc, err := frame.Parse(raw, frame.ParseOptions{})
		if err != nil {
			return fmt.Errorf("Parse: %w", err)
		}
		if err := verifyDocumentMathAndUTBMS(doc, true); err == nil {
			return errors.New("expected math mismatch error, got none")
		}
		var foundDrift bool
		for _, inv := range doc.Invoices {
			for _, li := range inv.LineItems {
				if li.ComputedTotalMinor != li.ReportedTotalMinor {
					foundDrift = true
				}
			}
		}
		if !foundDrift {
			return errors.New("expected ComputedTotalMinor != ReportedTotalMinor on at least one line item")
		}
		return nil

	case expectUTBMSMismatch:
		doc, err := frame.Parse(raw, frame.ParseOptions{})
		if err != nil {
			return fmt.Errorf("Parse: %w", err)
		}
		var foundMismatch bool
		for _, inv := range doc.Invoices {
			for _, li := range inv.LineItems {
				for _, iss := range utbms.ValidateLineCodes(li.Type, li.TaskCode, li.ActivityCode, li.ExpenseCode, li.TimekeeperClass, true) {
					if iss.Code == "ERR_UTBMS_TYPE_MISMATCH" {
						foundMismatch = true
					}
				}
			}
		}
		if !foundMismatch {
			return errors.New("expected ERR_UTBMS_TYPE_MISMATCH from utbms.ValidateLineCodes")
		}
		return nil

	case expectMojibakeRepair:
		strictDoc, err := frame.Parse(raw, frame.ParseOptions{RepairMojibake: false})
		if err != nil {
			return fmt.Errorf("Parse(strict): %w", err)
		}
		if !strictDoc.HadBOM || !strictDoc.HadMojibake {
			return fmt.Errorf("expected HadBOM=true and HadMojibake=true, got %v/%v", strictDoc.HadBOM, strictDoc.HadMojibake)
		}
		if !hasDiagCode(strictDoc.Diagnostics, "ERR_NON_ASCII_ENCODING") {
			return fmt.Errorf("expected ERR_NON_ASCII_ENCODING in strict mode, got %+v", strictDoc.Diagnostics)
		}
		repairedDoc, err := frame.Parse(raw, frame.ParseOptions{RepairMojibake: true})
		if err != nil {
			return fmt.Errorf("Parse(repair): %w", err)
		}
		if len(repairedDoc.Diagnostics) > 0 {
			return fmt.Errorf("expected 0 diagnostics after mojibake repair, got %+v", repairedDoc.Diagnostics)
		}
		if len(repairedDoc.Repairs) == 0 {
			return errors.New("expected non-empty Repairs after mojibake repair")
		}
		return verifyDocumentMathAndUTBMS(repairedDoc, true)

	case expectPipeRepair:
		strictDoc, err := frame.Parse(raw, frame.ParseOptions{RepairPipes: false})
		if err != nil {
			return fmt.Errorf("Parse(strict): %w", err)
		}
		var foundPipe bool
		for _, d := range strictDoc.Diagnostics {
			if d.Code == "ERR_UNESCAPED_PIPE_IN_DESCRIPTION" && d.Column > 0 {
				foundPipe = true
			}
		}
		if !foundPipe {
			return fmt.Errorf("expected ERR_UNESCAPED_PIPE_IN_DESCRIPTION with Column > 0, got %+v", strictDoc.Diagnostics)
		}
		repairedDoc, err := frame.Parse(raw, frame.ParseOptions{RepairPipes: true})
		if err != nil {
			return fmt.Errorf("Parse(repair): %w", err)
		}
		if len(repairedDoc.Diagnostics) > 0 {
			return fmt.Errorf("expected 0 diagnostics after pipe repair, got %+v", repairedDoc.Diagnostics)
		}
		if len(repairedDoc.Repairs) == 0 {
			return errors.New("expected non-empty Repairs after pipe repair")
		}
		return verifyDocumentMathAndUTBMS(repairedDoc, true)

	default:
		return fmt.Errorf("unknown offline expectation %q", tc.Expectation)
	}
}

func verifyDocumentMathAndUTBMS(doc *frame.Document, strictUTBMS bool) error {
	if doc == nil || len(doc.Invoices) == 0 {
		return errors.New("document has no invoices")
	}
	for _, d := range doc.Diagnostics {
		if d.Severity == "error" {
			return fmt.Errorf("%s: %s", d.Code, d.Message)
		}
	}
	for _, d := range frame.ValidateMath(doc, frame.RoundingHalfUp) {
		if d.Severity == "error" {
			return fmt.Errorf("%s: %s", d.Code, d.Message)
		}
	}
	for _, inv := range doc.Invoices {
		for _, li := range inv.LineItems {
			issues := utbms.ValidateLineCodesWithTimekeeper(li.Type, li.TaskCode, li.ActivityCode, li.ExpenseCode, li.TimekeeperID, li.TimekeeperClass, strictUTBMS)
			for _, iss := range issues {
				if iss.Severity != "warning" {
					return fmt.Errorf("line %d UTBMS error %s: %s", li.LineNumber, iss.Code, iss.Message)
				}
			}
		}
	}
	return nil
}

func hasDiagCode(diags []frame.Diagnostic, code string) bool {
	for _, d := range diags {
		if d.Code == code {
			return true
		}
	}
	return false
}

// Run executes the requested HTTP conformance profiles against cfg.BaseURL and cfg.WebURL.
func Run(ctx context.Context, cfg Config) (*SuiteReport, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		cfg.BaseURL = "https://api.ledeshook.dev"
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if strings.TrimSpace(cfg.WebURL) == "" {
		if strings.HasPrefix(cfg.BaseURL, "https://api.ledeshook.dev") {
			cfg.WebURL = "https://ledeshook.dev"
		} else {
			cfg.WebURL = cfg.BaseURL
		}
	}
	cfg.WebURL = strings.TrimRight(strings.TrimSpace(cfg.WebURL), "/")

	profiles, err := resolveProfiles(cfg)
	if err != nil {
		return nil, err
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	if strings.TrimSpace(cfg.UserAgent) == "" {
		cfg.UserAgent = "ledesconform/0.1.0"
	}

	needsAuth := false
	for _, p := range profiles {
		if p != ProfilePublic {
			needsAuth = true
			break
		}
	}
	if cfg.RequireAuth && needsAuth && strings.TrimSpace(cfg.APIKey) == "" {
		return nil, errors.New("--require-auth specified but APIKey is empty")
	}

	rep := &SuiteReport{
		BaseURL:   cfg.BaseURL,
		WebURL:    cfg.WebURL,
		Profiles:  profiles,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}

	addResult := func(cr CaseResult) {
		rep.Results = append(rep.Results, cr)
		switch cr.Status {
		case "pass":
			rep.Passed++
		case "fail":
			rep.Failed++
		case "skip":
			rep.Skipped++
		}
		rep.TotalUnitsBilled += cr.UnitsBilled
	}

	if hasProfile(profiles, ProfilePublic) {
		runPublicChecks(ctx, cfg, addResult)
	}

	if needsAuth && strings.TrimSpace(cfg.APIKey) == "" {
		addResult(CaseResult{
			Name:    "auth_profiles_skipped",
			Profile: strings.Join(profiles, ","),
			Status:  "skip",
			Reason:  "LEDESHOOK_API_KEY not provided; authenticated profiles skipped",
		})
		return rep, nil
	}

	if hasProfile(profiles, ProfileNegative) {
		runNegativeChecks(ctx, cfg, addResult)
	}
	if hasProfile(profiles, ProfileParse) {
		runParseChecks(ctx, cfg, addResult)
	}
	if hasProfile(profiles, ProfileGenerate) {
		runGenerateChecks(ctx, cfg, addResult)
	}
	if hasProfile(profiles, ProfileConvert) {
		runConvertChecks(ctx, cfg, addResult)
	}

	return rep, nil
}

func isLoopbackURLHost(host string) bool {
	h := strings.TrimSpace(host)
	if idx := strings.LastIndexByte(h, ':'); idx > 0 && !strings.HasPrefix(h, "[") {
		h = h[:idx]
	}
	h = strings.Trim(h, "[]")
	return strings.EqualFold(h, "localhost") || h == "127.0.0.1" || h == "::1"
}

func doReq(ctx context.Context, cfg Config, method, fullURL, contentType string, body []byte, auth bool) (int, http.Header, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, reader)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("User-Agent", cfg.UserAgent)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	client := cfg.HTTPClient
	if auth && strings.TrimSpace(cfg.APIKey) != "" {
		if strings.EqualFold(req.URL.Scheme, "http") && !isLoopbackURLHost(req.URL.Host) {
			return 0, nil, nil, fmt.Errorf("refusing to transmit API key over cleartext http:// to %q (use https://)", req.URL.Host)
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.APIKey))
		origHost := req.URL.Host
		origScheme := req.URL.Scheme
		cp := *client
		origRedirect := cp.CheckRedirect
		cp.CheckRedirect = func(next *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if !strings.EqualFold(next.URL.Host, origHost) ||
				(strings.EqualFold(origScheme, "https") && !strings.EqualFold(next.URL.Scheme, "https")) {
				next.Header.Del("Authorization")
			}
			if origRedirect != nil {
				return origRedirect(next, via)
			}
			return nil
		}
		client = &cp
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	const maxRespBytes = 20 << 20
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes+1))
	if err != nil {
		return resp.StatusCode, resp.Header, nil, err
	}
	if len(respBytes) > maxRespBytes {
		return resp.StatusCode, resp.Header, nil, fmt.Errorf("response body exceeds %d bytes", maxRespBytes)
	}
	return resp.StatusCode, resp.Header, respBytes, nil
}

func runPublicChecks(ctx context.Context, cfg Config, add func(CaseResult)) {
	for _, tc := range publicHTTPCases {
		if !matchesFilter(cfg.Filter, tc.Name) {
			continue
		}
		start := time.Now()
		base := cfg.BaseURL
		if tc.Target == "web" {
			base = cfg.WebURL
		}
		var bodyBytes []byte
		ct := ""
		if tc.Method == http.MethodPost {
			ct = "text/plain; charset=utf-8"
			bodyBytes = []byte("LEDES1998B[]\n")
		}
		code, hdr, body, err := doReq(ctx, cfg, tc.Method, base+tc.Path, ct, bodyBytes, false)
		cr := CaseResult{Name: tc.Name, Profile: ProfilePublic, DurationMs: time.Since(start).Milliseconds()}
		if err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			add(cr)
			continue
		}
		if code != tc.WantStatus {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("expected HTTP %d, got %d (%s)", tc.WantStatus, code, strings.TrimSpace(string(body)))
			add(cr)
			continue
		}
		if tc.WantSubstr != "" && !bytes.Contains(body, []byte(tc.WantSubstr)) {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("response missing %q", tc.WantSubstr)
			add(cr)
			continue
		}
		if tc.NoStore {
			cc := strings.ToLower(hdr.Get("Cache-Control"))
			if !strings.Contains(cc, "no-store") {
				cr.Status = "fail"
				cr.Reason = fmt.Sprintf("missing Cache-Control: no-store (got %q)", cc)
				add(cr)
				continue
			}
		}
		cr.Status = "pass"
		add(cr)
	}

	for _, tc := range demoCases {
		if !matchesFilter(cfg.Filter, tc.Name) {
			continue
		}
		start := time.Now()
		cr := CaseResult{Name: tc.Name, Profile: ProfilePublic}
		raw, err := EmbeddedTestdata.ReadFile(tc.Fixture)
		if err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			cr.DurationMs = time.Since(start).Milliseconds()
			add(cr)
			continue
		}
		code, _, body, err := doReq(ctx, cfg, http.MethodPost, cfg.BaseURL+"/v1/demo/inspect", "text/plain; charset=utf-8", raw, false)
		cr.DurationMs = time.Since(start).Milliseconds()
		if err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			add(cr)
			continue
		}
		if !statusIn(code, tc.WantStatuses) {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("expected HTTP %v, got %d (%s)", tc.WantStatuses, code, strings.TrimSpace(string(body)))
			add(cr)
			continue
		}
		if tc.WantSubstr != "" && !bytes.Contains(body, []byte(tc.WantSubstr)) {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("response missing %q: %s", tc.WantSubstr, strings.TrimSpace(string(body)))
			add(cr)
			continue
		}
		if !tc.ExpectInvalid && tc.WantDialect != "" {
			if err := verifyJSONDialect(body, tc.WantDialect); err != nil {
				cr.Status = "fail"
				cr.Reason = err.Error()
				add(cr)
				continue
			}
		}
		cr.Status = "pass"
		add(cr)
	}
}

func runNegativeChecks(ctx context.Context, cfg Config, add func(CaseResult)) {
	for _, tc := range negativeCases {
		if !matchesFilter(cfg.Filter, tc.Name) {
			continue
		}
		start := time.Now()
		cr := CaseResult{Name: tc.Name, Profile: ProfileNegative}
		var raw []byte
		if tc.Fixture != "" {
			var err error
			raw, err = EmbeddedTestdata.ReadFile(tc.Fixture)
			if err != nil {
				cr.Status = "fail"
				cr.Reason = err.Error()
				cr.DurationMs = time.Since(start).Milliseconds()
				add(cr)
				continue
			}
		} else {
			raw = []byte(tc.RawBody)
		}
		code, hdr, body, err := doReq(ctx, cfg, tc.Method, cfg.BaseURL+tc.Path, tc.ContentType, raw, true)
		cr.DurationMs = time.Since(start).Milliseconds()
		cr.UnitsBilled = parseUnitsHeader(hdr)
		if err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			add(cr)
			continue
		}
		if !statusIn(code, tc.WantStatuses) {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("expected HTTP %v, got %d (%s)", tc.WantStatuses, code, strings.TrimSpace(string(body)))
			add(cr)
			continue
		}
		if tc.WantCode != "" && !bytes.Contains(body, []byte(tc.WantCode)) {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("expected diagnostic/error code %q in %s", tc.WantCode, strings.TrimSpace(string(body)))
			add(cr)
			continue
		}
		cr.Status = "pass"
		add(cr)
	}
}

func runParseChecks(ctx context.Context, cfg Config, add func(CaseResult)) {
	for _, tc := range parseCases {
		if !matchesFilter(cfg.Filter, tc.Name) {
			continue
		}
		start := time.Now()
		cr := CaseResult{Name: tc.Name, Profile: ProfileParse}
		raw, err := EmbeddedTestdata.ReadFile(tc.Fixture)
		if err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			cr.DurationMs = time.Since(start).Milliseconds()
			add(cr)
			continue
		}
		code, hdr, body, err := doReq(ctx, cfg, http.MethodPost, cfg.BaseURL+tc.Path, "text/plain; charset=utf-8", raw, true)
		cr.DurationMs = time.Since(start).Milliseconds()
		cr.UnitsBilled = parseUnitsHeader(hdr)
		if err != nil || code != http.StatusOK {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("expected HTTP 200, got %d (%s) err=%v", code, strings.TrimSpace(string(body)), err)
			add(cr)
			continue
		}
		if err := verifyJSONValidAndDialect(body, tc.WantDialect); err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			add(cr)
			continue
		}
		cr.Status = "pass"
		add(cr)
	}
}

func runGenerateChecks(ctx context.Context, cfg Config, add func(CaseResult)) {
	for _, tc := range generateCases {
		if !matchesFilter(cfg.Filter, tc.Name) {
			continue
		}
		start := time.Now()
		cr := CaseResult{Name: tc.Name, Profile: ProfileGenerate}
		code, hdr, body, err := doReq(ctx, cfg, http.MethodPost, cfg.BaseURL+tc.Path, "application/json", []byte(tc.PayloadJSON), true)
		cr.DurationMs = time.Since(start).Milliseconds()
		cr.UnitsBilled = parseUnitsHeader(hdr)
		if err != nil || code != http.StatusOK {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("expected HTTP 200, got %d (%s) err=%v", code, strings.TrimSpace(string(body)), err)
			add(cr)
			continue
		}
		payload, err := extractLEDESPayload(body)
		if err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			add(cr)
			continue
		}
		doc, err := frame.Parse(payload, frame.ParseOptions{})
		if err != nil {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("generated payload failed frame.Parse: %v", err)
			add(cr)
			continue
		}
		if doc.Dialect != tc.WantDialect {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("generated dialect %q != %q", doc.Dialect, tc.WantDialect)
			add(cr)
			continue
		}
		if err := verifyDocumentMathAndUTBMS(doc, true); err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			add(cr)
			continue
		}
		if tc.WantCur != "" && len(doc.Invoices) > 0 && doc.Invoices[0].Currency != tc.WantCur {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("currency %q != %q", doc.Invoices[0].Currency, tc.WantCur)
			add(cr)
			continue
		}
		cr.Status = "pass"
		add(cr)
	}
}

func runConvertChecks(ctx context.Context, cfg Config, add func(CaseResult)) {
	for _, tc := range convertCases {
		if !matchesFilter(cfg.Filter, tc.Name) {
			continue
		}
		start := time.Now()
		cr := CaseResult{Name: tc.Name, Profile: ProfileConvert}
		raw, err := EmbeddedTestdata.ReadFile(tc.Fixture)
		if err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			cr.DurationMs = time.Since(start).Milliseconds()
			add(cr)
			continue
		}
		code, hdr, body, err := doReq(ctx, cfg, http.MethodPost, cfg.BaseURL+tc.Path, "text/plain; charset=utf-8", raw, true)
		cr.DurationMs = time.Since(start).Milliseconds()
		cr.UnitsBilled = parseUnitsHeader(hdr)
		if err != nil || code != http.StatusOK {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("expected HTTP 200, got %d (%s) err=%v", code, strings.TrimSpace(string(body)), err)
			add(cr)
			continue
		}
		payload, err := extractLEDESPayload(body)
		if err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			add(cr)
			continue
		}
		doc, err := frame.Parse(payload, frame.ParseOptions{})
		if err != nil {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("converted payload failed frame.Parse: %v", err)
			add(cr)
			continue
		}
		if doc.Dialect != tc.WantDialect {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("converted dialect %q != %q", doc.Dialect, tc.WantDialect)
			add(cr)
			continue
		}
		if err := verifyDocumentMathAndUTBMS(doc, true); err != nil {
			cr.Status = "fail"
			cr.Reason = err.Error()
			add(cr)
			continue
		}
		if tc.WantCurrency != "" && len(doc.Invoices) > 0 && doc.Invoices[0].Currency != tc.WantCurrency {
			cr.Status = "fail"
			cr.Reason = fmt.Sprintf("converted currency %q != %q", doc.Invoices[0].Currency, tc.WantCurrency)
			add(cr)
			continue
		}
		cr.Status = "pass"
		add(cr)
	}
}

func statusIn(code int, want []int) bool {
	for _, w := range want {
		if code == w {
			return true
		}
	}
	return false
}

func parseUnitsHeader(hdr http.Header) int64 {
	raw := strings.TrimSpace(hdr.Get("X-Meter-Units"))
	if raw == "" {
		return 0
	}
	u, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || u < 0 {
		return 0
	}
	return u
}

func extractJSONDialect(m map[string]any) string {
	if d, ok := m["source_dialect"].(string); ok && d != "" {
		return d
	}
	if d, ok := m["dialect"].(string); ok && d != "" {
		return d
	}
	return ""
}

func verifyJSONDialect(body []byte, want frame.Dialect) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return fmt.Errorf("invalid JSON response: %w", err)
	}
	if d := extractJSONDialect(m); d != "" && frame.Dialect(d) != want {
		return fmt.Errorf("dialect = %q, want %q", d, want)
	}
	return nil
}

func verifyJSONValidAndDialect(body []byte, want frame.Dialect) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return fmt.Errorf("invalid JSON response: %w", err)
	}
	if valid, ok := m["valid"].(bool); ok && !valid {
		return fmt.Errorf("expected valid=true, got false: %s", strings.TrimSpace(string(body)))
	}
	if okFlag, ok := m["ok"].(bool); ok && !okFlag {
		return fmt.Errorf("expected ok=true, got false: %s", strings.TrimSpace(string(body)))
	}
	if want != "" {
		if d := extractJSONDialect(m); d != "" && frame.Dialect(d) != want {
			return fmt.Errorf("dialect = %q, want %q", d, want)
		}
	}
	return nil
}

func extractLEDESPayload(body []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, errors.New("empty response payload")
	}
	if trimmed[0] != '{' {
		return body, nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("invalid JSON response: %w", err)
	}
	for _, key := range []string{"ledes", "payload", "output", "text", "xml", "content"} {
		if s, ok := m[key].(string); ok && strings.TrimSpace(s) != "" {
			return []byte(s), nil
		}
	}
	return nil, fmt.Errorf("JSON response missing LEDES output field: %s", string(trimmed))
}

// FormatText formats a SuiteReport as human-readable diagnostic output.
func FormatText(rep *SuiteReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "ledesconform: %s (web: %s) profiles=%s\n", rep.BaseURL, rep.WebURL, strings.Join(rep.Profiles, ","))
	for _, r := range rep.Results {
		mark := "PASS"
		switch r.Status {
		case "fail":
			mark = "FAIL"
		case "skip":
			mark = "SKIP"
		}
		line := fmt.Sprintf("  [%s] %-38s (%s, %dms, units=%d)", mark, r.Name, r.Profile, r.DurationMs, r.UnitsBilled)
		if r.Reason != "" {
			line += " — " + r.Reason
		}
		b.WriteString(line + "\n")
	}
	fmt.Fprintf(&b, "Summary: passed=%d failed=%d skipped=%d total_units_billed=%d\n",
		rep.Passed, rep.Failed, rep.Skipped, rep.TotalUnitsBilled)
	return b.String()
}
