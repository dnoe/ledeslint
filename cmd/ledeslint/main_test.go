package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

const valid1998B = "LEDES1998B[]\n" +
	"INVOICE_DATE|INVOICE_NUMBER|CLIENT_ID|LAW_FIRM_MATTER_ID|INVOICE_TOTAL|BILLING_START_DATE|BILLING_END_DATE|INVOICE_DESCRIPTION|LINE_ITEM_NUMBER|EXP/FEE/INV_ADJ_TYPE|LINE_ITEM_NUMBER_OF_UNITS|LINE_ITEM_ADJUSTMENT_AMOUNT|LINE_ITEM_TOTAL|LINE_ITEM_DATE|LINE_ITEM_TASK_CODE|LINE_ITEM_EXPENSE_CODE|LINE_ITEM_ACTIVITY_CODE|TIMEKEEPER_ID|LINE_ITEM_DESCRIPTION|LAW_FIRM_ID|LINE_ITEM_UNIT_COST|TIMEKEEPER_NAME|TIMEKEEPER_CLASSIFICATION|CLIENT_MATTER_ID[]\n" +
	"20261130|INV-2026-8841|ACME-01|M-0419|1320.00|20261101|20261130|Nov Legal Services|1|F|2.4000|0.00|1320.00|20261112|L310||A103|TK-104|Draft interrogatory responses (1.6); confer with client re hold (0.8).|94-3182910|550.0000|J. Vance|PT|CLM-992814[]\n"

func TestCLISubcommandsAndMCP(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"check", "--json"}, strings.NewReader(valid1998B), &out, &errBuf, nil)
	if code != 0 {
		t.Fatalf("check returned %d: stdout=%s stderr=%s", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"explain", "--json", "L310"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != 0 || !strings.Contains(out.String(), "Written Discovery") {
		t.Fatalf("explain failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"redact", "--salt", "abc"}, strings.NewReader(valid1998B), &out, &errBuf, nil)
	if code != 0 || strings.Contains(out.String(), "ACME-01") || strings.Contains(out.String(), "J. Vance") {
		t.Fatalf("redact failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// MCP initialize + tools/list + tools/call
	mcpIn := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ledes_explain","arguments":{"query":"A103"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"ledes_check","arguments":{"payload":` + mustJSONString(valid1998B) + `}}}`,
	}, "\n") + "\n"

	out.Reset()
	errBuf.Reset()
	code = run([]string{"mcp"}, strings.NewReader(mcpIn), &out, &errBuf, nil)
	if code != 0 {
		t.Fatalf("mcp returned %d: stderr=%s", code, errBuf.String())
	}
	s := out.String()
	for _, want := range []string{"ledes_check", "ledes_explain", "ledes_redact", "ledes_fmt", "Draft/revise"} {
		if !strings.Contains(s, want) {
			t.Fatalf("mcp output missing %q:\n%s", want, s)
		}
	}
}

func TestAPIParseAndConvert(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer lds_test_123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"schema":"ledeshook.invoice/v1","valid":true}`))
	}))
	defer srv.Close()

	t.Setenv("LEDESHOOK_API_KEY", "lds_test_123")
	var out, errBuf bytes.Buffer
	code := run([]string{"parse", "--api", "--endpoint", srv.URL}, strings.NewReader(valid1998B), &out, &errBuf, srv.Client())
	if code != 0 || !strings.Contains(out.String(), "ledeshook.invoice/v1") {
		t.Fatalf("parse --api failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// convert --api --to --currency --tax-rate aliases
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("target") != "98bi_v2" || q.Get("currency") != "GBP" || q.Get("tax_rate") != "0.200000" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("OK_CONVERTED\n"))
	}))
	defer srv2.Close()

	out.Reset()
	errBuf.Reset()
	code = run([]string{"convert", "--api", "--to", "98bi_v2", "--currency", "GBP", "--tax-rate", "0.200000", "--endpoint", srv2.URL}, strings.NewReader(valid1998B), &out, &errBuf, srv2.Client())
	if code != 0 || !strings.Contains(out.String(), "OK_CONVERTED") {
		t.Fatalf("convert --to failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
}

func TestCLICheckProfilesRoundingAndMCPContentLength(t *testing.T) {
	// --profile=legaltracker + --rounding=half_even
	var out, errBuf bytes.Buffer
	code := run([]string{"check", "--profile=legaltracker", "--rounding=half_up", "--json"}, strings.NewReader(valid1998B), &out, &errBuf, nil)
	if code != 0 {
		t.Fatalf("check --profile=legaltracker failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// Legal Tracker IF with 2.0000 units must fail ERR_IF_IE_MISSING_ZERO_UNITS, while (1.6 hrs); ... (0.8 hrs) must NOT warn WARN_BLOCK_BILLING,
	// and Rule 12(b)(6); Rule 37(a)(1) MUST warn WARN_BLOCK_BILLING.
	ltPayload := "LEDES1998B[]\n" +
		"INVOICE_DATE|INVOICE_NUMBER|CLIENT_ID|LAW_FIRM_MATTER_ID|INVOICE_TOTAL|BILLING_START_DATE|BILLING_END_DATE|INVOICE_DESCRIPTION|LINE_ITEM_NUMBER|EXP/FEE/INV_ADJ_TYPE|LINE_ITEM_NUMBER_OF_UNITS|LINE_ITEM_ADJUSTMENT_AMOUNT|LINE_ITEM_TOTAL|LINE_ITEM_DATE|LINE_ITEM_TASK_CODE|LINE_ITEM_EXPENSE_CODE|LINE_ITEM_ACTIVITY_CODE|TIMEKEEPER_ID|LINE_ITEM_DESCRIPTION|LAW_FIRM_ID|LINE_ITEM_UNIT_COST|TIMEKEEPER_NAME|TIMEKEEPER_CLASSIFICATION|CLIENT_MATTER_ID[]\n" +
		"20261130|INV-LT-1|ACME-01|M-1|900.00|20261101|20261130|Desc|1|F|2.4000|0.00|240.00|20261112|L310||A103|TK-1|Draft brief (1.6 hrs); review exhibits (0.8 hrs).|LF-1|100.0000|J. Vance|PT|CLM-1[]\n" +
		"20261130|INV-LT-1|ACME-01|M-1|900.00|20261101|20261130|Desc|2|F|2.0000|0.00|200.00|20261113|L310||A103|TK-1|Motion under Rule 12(b)(6); oppose motion under Rule 37(a)(1).|LF-1|100.0000|J. Vance|PT|CLM-1[]\n" +
		"20261130|INV-LT-1|ACME-01|M-1|900.00|20261101|20261130|Desc|3|IF|2.0000|460.00|460.00|20261114|L310||A103|||Fixed adjustment.|LF-1|0.0000|||CLM-1[]\n"
	out.Reset()
	errBuf.Reset()
	code = run([]string{"check", "--profile=legaltracker", "--json"}, strings.NewReader(ltPayload), &out, &errBuf, nil)
	if code != 1 {
		t.Fatalf("expected exit 1 for IF=2.0 on legaltracker, got %d: %s", code, out.String())
	}
	if !strings.Contains(out.String(), "ERR_IF_IE_MISSING_ZERO_UNITS") || !strings.Contains(out.String(), "WARN_BLOCK_BILLING") {
		t.Fatalf("missing expected legaltracker diagnostics:\n%s", out.String())
	}
	// Ensure line 1 (rowIndex 3) with (1.6 hrs); (0.8 hrs) did not emit WARN_BLOCK_BILLING.
	var parsed struct {
		Diagnostics []struct {
			Code string `json:"code"`
			Line int    `json:"line"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal check json: %v", err)
	}
	for _, d := range parsed.Diagnostics {
		if d.Code == "WARN_BLOCK_BILLING" && d.Line == 3 {
			t.Fatalf("false WARN_BLOCK_BILLING on (1.6 hrs); (0.8 hrs) line")
		}
	}

	// Content-Length framed MCP ping + notification
	msg1 := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	msg2 := `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	mcpFramed := "Content-Length: " + strconv.Itoa(len(msg1)) + "\r\n\r\n" + msg1 +
		"Content-Length: " + strconv.Itoa(len(msg2)) + "\r\n\r\n" + msg2
	out.Reset()
	errBuf.Reset()
	code = run([]string{"mcp"}, strings.NewReader(mcpFramed), &out, &errBuf, nil)
	if code != 0 || !strings.Contains(out.String(), "Content-Length:") || !strings.Contains(out.String(), `"result":{}`) {
		t.Fatalf("framed MCP failed: code=%d out=%q err=%s", code, out.String(), errBuf.String())
	}
}

func mustJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestConvertJSONExtractionAndMCPProfileRounding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"ledes":"LEDES1998B[]\nCONVERTED[]"}`))
	}))
	defer srv.Close()

	t.Setenv("LEDESHOOK_API_KEY", "lds_test_123")
	var out, errBuf bytes.Buffer
	code := run([]string{"convert", "--api", "--target", "1998b", "--endpoint", srv.URL}, strings.NewReader(valid1998B), &out, &errBuf, srv.Client())
	if code != 0 || strings.Contains(out.String(), `"ledes"`) || !strings.Contains(out.String(), "LEDES1998B[]") {
		t.Fatalf("expected convert --api to write wire text, got code=%d out=%q err=%s", code, out.String(), errBuf.String())
	}

	// MCP ledes_check supports profile=legaltracker & rounding=half_even.
	checkReq := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"ledes_check","arguments":{"payload":` +
		mustJSONString(valid1998B) + `,"profile":"legaltracker","rounding":"half_even"}}}` + "\n"
	out.Reset()
	errBuf.Reset()
	code = run([]string{"mcp"}, strings.NewReader(checkReq), &out, &errBuf, nil)
	if code != 0 || !strings.Contains(out.String(), "legaltracker") {
		t.Fatalf("MCP ledes_check with profile failed: code=%d out=%q err=%s", code, out.String(), errBuf.String())
	}

	// Bounded MCP line reader rejects lines > maxMCPMessageBytes.
	oversize := strings.Repeat("A", maxMCPMessageBytes+32) + "\n"
	if _, _, err := readMCPMessage(bufio.NewReaderSize(strings.NewReader(oversize), 64*1024)); err == nil {
		t.Fatalf("expected readMCPMessage to reject oversized unbounded line")
	}
}
