package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
}

func mustJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
