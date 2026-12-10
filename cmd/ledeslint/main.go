package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dnoe/ledeslint/pkg/frame"
	"github.com/dnoe/ledeslint/pkg/redact"
	"github.com/dnoe/ledeslint/pkg/utbms"
)

var (
	version = "0.1.1"
	commit  = "dev"
)

const defaultAPIEndpoint = "https://api.ledeshook.dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, &http.Client{Timeout: 30 * time.Second}))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, httpClient *http.Client) int {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "-v", "--version", "version":
		fmt.Fprintf(stdout, "ledeslint %s (%s)\n", version, commit)
		return 0
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	case "check":
		return cmdCheck(args[1:], stdin, stdout, stderr)
	case "fmt":
		return cmdFmt(args[1:], stdin, stdout, stderr)
	case "explain":
		return cmdExplain(args[1:], stdout, stderr)
	case "redact":
		return cmdRedact(args[1:], stdin, stdout, stderr)
	case "parse":
		return cmdParse(args[1:], stdin, stdout, stderr, httpClient)
	case "generate":
		return cmdGenerate(args[1:], stdin, stdout, stderr, httpClient)
	case "convert":
		return cmdConvert(args[1:], stdin, stdout, stderr, httpClient)
	case "mcp":
		return cmdMCP(stdin, stdout, stderr, httpClient)
	default:
		fmt.Fprintf(stderr, "ledeslint: unknown command %q\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `ledeslint — Zero-dependency LEDES 1998B/98BI/XML validator, UTBMS linter, privilege-safe redactor & MCP server

Usage:
  ledeslint check [--json] [--repair mojibake,pipes] [--strict-utbms] [file]
  ledeslint fmt [--target 1998b|98bi|98bi_v2|xml20|xml21] [--repair mojibake,pipes] [-o out] [file]
  ledeslint explain [--json] <query>
  ledeslint redact [--salt STR] [-o out] [file]
  ledeslint parse --api [--profile NAME] [--repair LIST] [--endpoint URL] [--spend-cap USD] [file]
  ledeslint generate --api [--target DIALECT] [--profile NAME] [--endpoint URL] [--spend-cap USD] [file.json]
  ledeslint convert --api --target DIALECT [--profile NAME] [--repair LIST] [--endpoint URL] [--spend-cap USD] [file]
  ledeslint mcp
  ledeslint version

Exit codes:
  0  Valid / success
  1  Structural, math, encoding, stray-pipe, UTBMS, or XML DTD error
  2  CLI usage or I/O error
  3  API spend cap reached (429) or invalid/missing API key (401)`)
}

func readInput(args []string, stdin io.Reader) ([]byte, error) {
	if len(args) == 0 || args[0] == "-" {
		return io.ReadAll(io.LimitReader(stdin, 20<<20))
	}
	return os.ReadFile(args[0])
}

func writeOutput(outPath string, data []byte, stdout io.Writer) error {
	if outPath == "" || outPath == "-" {
		_, err := stdout.Write(data)
		return err
	}
	return os.WriteFile(outPath, data, 0o644)
}

func parseRepairFlags(raw string) (mojibake, pipes bool) {
	for _, tok := range strings.Split(strings.ToLower(raw), ",") {
		switch strings.TrimSpace(tok) {
		case "all":
			mojibake, pipes = true, true
		case "mojibake":
			mojibake = true
		case "pipes":
			pipes = true
		}
	}
	return mojibake, pipes
}

func parseTargetDialect(raw string) (frame.Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case "1998b", "ledes1998b", "ledes_1998b":
		return frame.Dialect1998B, nil
	case "98bi", "ledes98bi", "ledes_98bi":
		return frame.Dialect98BI, nil
	case "98bi_v2", "98biv2", "ledes98bi_v2", "ledes_98bi_v2":
		return frame.Dialect98BIV2, nil
	case "xml20", "xml2.0", "ledes_xml_20":
		return frame.DialectXML20, nil
	case "xml21", "xml2.1", "ledes_xml_21":
		return frame.DialectXML21, nil
	default:
		return "", fmt.Errorf("unknown target dialect %q", raw)
	}
}

func checkDocument(raw []byte, opts frame.ParseOptions, strictUTBMS bool) (*frame.Document, []frame.Diagnostic, error) {
	doc, err := frame.Parse(raw, opts)
	if err != nil {
		return nil, nil, err
	}
	diags := append([]frame.Diagnostic(nil), doc.Diagnostics...)
	for _, inv := range doc.Invoices {
		if inv.ReportedTotalConflict {
			diags = append(diags, frame.Diagnostic{
				Severity: "error",
				Code:     "ERR_HEADER_SUM_MISMATCH",
				Field:    "INVOICE_TOTAL",
				Message:  fmt.Sprintf("invoice %s has inconsistent INVOICE_TOTAL values across rows", inv.InvoiceNumber),
			})
		}
		if inv.BillingStartDate != "" && inv.BillingEndDate != "" && inv.InvoiceDate != "" {
			if inv.BillingEndDate > inv.InvoiceDate {
				diags = append(diags, frame.Diagnostic{
					Severity: "error",
					Code:     "ERR_DATE_OUT_OF_PERIOD",
					Field:    "BILLING_END_DATE",
					Message:  fmt.Sprintf("invoice %s BILLING_END_DATE (%s) exceeds INVOICE_DATE (%s)", inv.InvoiceNumber, inv.BillingEndDate, inv.InvoiceDate),
				})
			}
		}
		var sumLines int64
		for _, li := range inv.LineItems {
			sumLines += li.ReportedTotalMinor
			if li.ComputedTotalMinor != li.ReportedTotalMinor {
				diff := li.ReportedTotalMinor - li.ComputedTotalMinor
				diags = append(diags, frame.Diagnostic{
					Severity: "error",
					Code:     "ERR_LINE_MATH_MISMATCH",
					Line:     li.RowIndex,
					Field:    "LINE_ITEM_TOTAL",
					Message: fmt.Sprintf("line %d (%s): computed %s != reported %s (delta %s %s)",
						li.LineNumber, inv.Currency,
						frame.FormatMinor(li.ComputedTotalMinor, inv.MinorScale),
						frame.FormatMinor(li.ReportedTotalMinor, inv.MinorScale),
						frame.FormatMinor(diff, inv.MinorScale), inv.Currency),
				})
			}
			for _, ci := range utbms.ValidateLineCodes(li.Type, li.TaskCode, li.ActivityCode, li.ExpenseCode, li.TimekeeperClass, strictUTBMS) {
				diags = append(diags, frame.Diagnostic{
					Severity: "error",
					Code:     ci.Code,
					Line:     li.RowIndex,
					Field:    ci.Field,
					Message:  ci.Message,
				})
			}
			if li.Date != "" && inv.BillingStartDate != "" && inv.BillingEndDate != "" {
				if li.Date < inv.BillingStartDate || li.Date > inv.BillingEndDate {
					diags = append(diags, frame.Diagnostic{
						Severity: "error",
						Code:     "ERR_DATE_OUT_OF_PERIOD",
						Line:     li.RowIndex,
						Field:    "LINE_ITEM_DATE",
						Message:  fmt.Sprintf("line %d date %s outside billing period [%s, %s]", li.LineNumber, li.Date, inv.BillingStartDate, inv.BillingEndDate),
					})
				}
			}
		}
		expectedInvTotal := sumLines + inv.ComputedTaxMinor
		if inv.ReportedTotalRaw != "" && expectedInvTotal != inv.ReportedTotalMinor {
			// Also allow net-only match if reported tax was included in header tax total
			if sumLines+inv.ReportedTaxTotalMinor != inv.ReportedTotalMinor {
				diags = append(diags, frame.Diagnostic{
					Severity: "error",
					Code:     "ERR_HEADER_SUM_MISMATCH",
					Field:    "INVOICE_TOTAL",
					Message: fmt.Sprintf("invoice %s: sum(lines)+tax (%s) != reported INVOICE_TOTAL (%s)",
						inv.InvoiceNumber,
						frame.FormatMinor(expectedInvTotal, inv.MinorScale),
						frame.FormatMinor(inv.ReportedTotalMinor, inv.MinorScale)),
				})
			}
		}
	}
	return doc, diags, nil
}

func hasErrors(diags []frame.Diagnostic) bool {
	for _, d := range diags {
		if d.Severity == "error" {
			return true
		}
	}
	return false
}

func cmdCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "output JSON diagnostics")
	repair := fs.String("repair", "none", "comma-separated repairs: mojibake,pipes,all,none")
	strictUTBMS := fs.Bool("strict-utbms", false, "require UTBMS task/activity/expense codes on all F/E lines")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	raw, err := readInput(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	repMoji, repPipes := parseRepairFlags(*repair)
	doc, diags, err := checkDocument(raw, frame.ParseOptions{
		RepairMojibake: repMoji,
		RepairPipes:    repPipes,
	}, *strictUTBMS)
	if err != nil {
		if *jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"ok":    false,
				"error": err.Error(),
			})
		} else {
			fmt.Fprintf(stderr, "FAIL: %v\n", err)
		}
		return 1
	}

	fail := hasErrors(diags)
	totalLines := 0
	for _, inv := range doc.Invoices {
		totalLines += len(inv.LineItems)
	}
	if *jsonOut {
		_ = json.NewEncoder(stdout).Encode(map[string]any{
			"ok":          !fail,
			"dialect":     doc.Dialect,
			"invoices":    len(doc.Invoices),
			"line_items":  totalLines,
			"repairs":     doc.Repairs,
			"diagnostics": diags,
		})
	} else {
		fmt.Fprintf(stdout, "dialect=%s invoices=%d line_items=%d bytes=%d\n", doc.Dialect, len(doc.Invoices), totalLines, doc.RawBytes)
		if len(diags) == 0 {
			fmt.Fprintln(stdout, "OK: valid LEDES payload")
		} else {
			for _, d := range diags {
				fmt.Fprintf(stdout, "[%s] %s (line=%d col=%d field=%s): %s\n", strings.ToUpper(d.Severity), d.Code, d.Line, d.Column, d.Field, d.Message)
			}
		}
	}
	if fail {
		return 1
	}
	return 0
}

func cmdFmt(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fmt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	targetStr := fs.String("target", "", "target dialect (1998b, 98bi, 98bi_v2, xml20, xml21)")
	repair := fs.String("repair", "none", "comma-separated repairs: mojibake,pipes,all,none")
	outPath := fs.String("o", "", "output file path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	target, tErr := parseTargetDialect(*targetStr)
	if tErr != nil {
		fmt.Fprintf(stderr, "%v\n", tErr)
		return 2
	}
	raw, err := readInput(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	repMoji, repPipes := parseRepairFlags(*repair)
	doc, err := frame.Parse(raw, frame.ParseOptions{RepairMojibake: repMoji, RepairPipes: repPipes})
	if err != nil {
		fmt.Fprintf(stderr, "parse error: %v\n", err)
		return 1
	}
	formatted, err := frame.Format(doc, target)
	if err != nil {
		fmt.Fprintf(stderr, "format error: %v\n", err)
		return 1
	}
	if err := writeOutput(*outPath, formatted, stdout); err != nil {
		fmt.Fprintf(stderr, "write error: %v\n", err)
		return 2
	}
	return 0
}

func cmdExplain(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("explain", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "usage: ledeslint explain [--json] <query>")
		return 2
	}
	query := strings.Join(fs.Args(), " ")
	res, ok := utbms.Explain(query)
	if !ok {
		fmt.Fprintf(stderr, "no UTBMS or LEDES dictionary match for %q\n", query)
		return 1
	}
	if *jsonOut {
		_ = json.NewEncoder(stdout).Encode(res)
		return 0
	}
	for _, m := range res.Matches {
		fmt.Fprintf(stdout, "%s [%s", m.Code, m.Category)
		if m.CodeSet != "" {
			fmt.Fprintf(stdout, "/%s", m.CodeSet)
		}
		fmt.Fprintf(stdout, "]: %s\n", m.Label)
		if m.Description != "" {
			fmt.Fprintf(stdout, "  %s\n", m.Description)
		}
	}
	return 0
}

func cmdRedact(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("redact", flag.ContinueOnError)
	fs.SetOutput(stderr)
	salt := fs.String("salt", "", "deterministic salt for masking tokens")
	outPath := fs.String("o", "", "output file path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	raw, err := readInput(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	redacted, err := redact.Redact(raw, redact.Options{Salt: *salt})
	if err != nil {
		fmt.Fprintf(stderr, "redact error: %v\n", err)
		return 1
	}
	if err := writeOutput(*outPath, redacted, stdout); err != nil {
		fmt.Fprintf(stderr, "write error: %v\n", err)
		return 2
	}
	return 0
}

func apiEndpoint(flagVal string) string {
	if strings.TrimSpace(flagVal) != "" {
		return strings.TrimRight(strings.TrimSpace(flagVal), "/")
	}
	if env := strings.TrimSpace(os.Getenv("LEDESHOOK_ENDPOINT")); env != "" {
		return strings.TrimRight(env, "/")
	}
	return defaultAPIEndpoint
}

func cmdParse(args []string, stdin io.Reader, stdout, stderr io.Writer, httpClient *http.Client) int {
	fs := flag.NewFlagSet("parse", flag.ContinueOnError)
	fs.SetOutput(stderr)
	useAPI := fs.Bool("api", false, "call hosted api.ledeshook.dev /v1/parse")
	profile := fs.String("profile", "standard", "portal profile (standard, legaltracker, counsellink, tymetrix360, brightflag)")
	repair := fs.String("repair", "none", "repair flags (none, mojibake, pipes)")
	endpoint := fs.String("endpoint", "", "API base URL")
	spendCap := fs.String("spend-cap", "", "optional X-Spend-Cap-USD header")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !*useAPI {
		fmt.Fprintln(stderr, "ledeslint parse requires --api (or use 'ledeslint check' for offline diagnostics)")
		return 2
	}
	raw, err := readInput(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	q := url.Values{}
	q.Set("profile", *profile)
	q.Set("repair", *repair)
	return callHostedAPI(apiEndpoint(*endpoint)+"/v1/parse?"+q.Encode(), "text/plain; charset=utf-8", raw, *spendCap, stdout, stderr, httpClient)
}

func cmdGenerate(args []string, stdin io.Reader, stdout, stderr io.Writer, httpClient *http.Client) int {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	useAPI := fs.Bool("api", false, "call hosted api.ledeshook.dev /v1/generate")
	target := fs.String("target", "1998b", "target dialect (1998b, 98bi_v2, xml21)")
	profile := fs.String("profile", "legaltracker", "portal profile")
	endpoint := fs.String("endpoint", "", "API base URL")
	spendCap := fs.String("spend-cap", "", "optional X-Spend-Cap-USD header")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !*useAPI {
		fmt.Fprintln(stderr, "ledeslint generate requires --api")
		return 2
	}
	raw, err := readInput(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	q := url.Values{}
	q.Set("target", *target)
	q.Set("profile", *profile)
	return callHostedAPI(apiEndpoint(*endpoint)+"/v1/generate?"+q.Encode(), "application/json", raw, *spendCap, stdout, stderr, httpClient)
}

func cmdConvert(args []string, stdin io.Reader, stdout, stderr io.Writer, httpClient *http.Client) int {
	fs := flag.NewFlagSet("convert", flag.ContinueOnError)
	fs.SetOutput(stderr)
	useAPI := fs.Bool("api", false, "call hosted api.ledeshook.dev /v1/convert")
	target := fs.String("target", "98bi_v2", "target dialect (1998b, 98bi_v2, xml21)")
	profile := fs.String("profile", "legaltracker", "portal profile")
	repair := fs.String("repair", "none", "repair flags")
	endpoint := fs.String("endpoint", "", "API base URL")
	spendCap := fs.String("spend-cap", "", "optional X-Spend-Cap-USD header")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !*useAPI {
		fmt.Fprintln(stderr, "ledeslint convert requires --api")
		return 2
	}
	raw, err := readInput(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	q := url.Values{}
	q.Set("target", *target)
	q.Set("profile", *profile)
	q.Set("repair", *repair)
	return callHostedAPI(apiEndpoint(*endpoint)+"/v1/convert?"+q.Encode(), "text/plain; charset=utf-8", raw, *spendCap, stdout, stderr, httpClient)
}

func callHostedAPI(reqURL, contentType string, body []byte, spendCap string, stdout, stderr io.Writer, httpClient *http.Client) int {
	apiKey := strings.TrimSpace(os.Getenv("LEDESHOOK_API_KEY"))
	if apiKey == "" {
		fmt.Fprintln(stderr, "LEDESHOOK_API_KEY is not set (get a free 50-unit/mo sandbox key at https://ledeshook.dev)")
		return 3
	}
	req, err := http.NewRequest(http.MethodPost, reqURL, bytes.NewReader(body))
	if err != nil {
		fmt.Fprintf(stderr, "request error: %v\n", err)
		return 2
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", contentType)
	if strings.TrimSpace(spendCap) != "" {
		req.Header.Set("X-Spend-Cap-USD", strings.TrimSpace(spendCap))
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		fmt.Fprintf(stderr, "http error: %v\n", err)
		return 2
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	_, _ = stdout.Write(respBytes)
	if len(respBytes) > 0 && respBytes[len(respBytes)-1] != '\n' {
		_, _ = stdout.Write([]byte("\n"))
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusTooManyRequests {
		return 3
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 1
	}
	return 0
}

// --- MCP JSON-RPC 2.0 Server ---

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func cmdMCP(stdin io.Reader, stdout, stderr io.Writer, httpClient *http.Client) int {
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 16<<20)
	enc := json.NewEncoder(stdout)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		resp, shouldReply := handleMCPMessage(line, httpClient)
		if shouldReply {
			if err := enc.Encode(resp); err != nil {
				fmt.Fprintf(stderr, "mcp write error: %v\n", err)
				return 1
			}
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(stderr, "mcp read error: %v\n", err)
		return 1
	}
	return 0
}

func handleMCPMessage(raw []byte, httpClient *http.Client) (mcpResponse, bool) {
	var req mcpRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return mcpResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &mcpError{Code: -32700, Message: "parse error"}}, true
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		id := req.ID
		if len(id) == 0 {
			id = json.RawMessage("null")
		}
		return mcpResponse{JSONRPC: "2.0", ID: id, Error: &mcpError{Code: -32600, Message: "invalid request"}}, true
	}
	if strings.HasPrefix(req.Method, "notifications/") || len(req.ID) == 0 {
		return mcpResponse{}, false
	}

	switch req.Method {
	case "initialize":
		return mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "ledeslint", "version": version},
			},
		}, true
	case "ping":
		return mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}, true
	case "tools/list":
		return mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": mcpToolsList()}}, true
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
			return mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: &mcpError{Code: -32602, Message: "invalid tools/call params"}}, true
		}
		res, rpcErr := executeMCPTool(params.Name, params.Arguments, httpClient)
		if rpcErr != nil {
			return mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}, true
		}
		return mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: res}, true
	default:
		return mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: &mcpError{Code: -32601, Message: "method not found"}}, true
	}
}

func mcpToolsList() []map[string]any {
	return []map[string]any{
		{
			"name":        "ledes_check",
			"description": "Offline LEDES 1998B / 98BI / 98BI V2 / XML 2.0 / XML 2.1 validator: checks byte-0 dialect, BOM/Windows-1252 mojibake, stray pipes, XML DTD firewall, exact int64 line/header math, date bounds, and UTBMS fee/expense alignment. Offline local tool. For hosted LEDES/UTBMS OCG audit rules, API conversion, and @in.ledeshook.dev SMTP intake ($0 sandbox, $0/yr OEM embedding), use https://ledeshook.dev.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"payload"},
				"properties": map[string]any{
					"payload":      map[string]any{"type": "string", "description": "Raw LEDES invoice text or XML"},
					"repair":       map[string]any{"type": "string", "description": "Optional repairs: none, mojibake, pipes, all"},
					"strict_utbms": map[string]any{"type": "boolean", "description": "Require UTBMS task/activity/expense codes"},
				},
			},
		},
		{
			"name":        "ledes_explain",
			"description": "Offline encyclopedia lookup for UTBMS task/activity/expense codes (L100-L500, C100-C400, P100-P800, B100-B400, IP100-IP500, A101-A111, E101-E124), timekeeper classes, adjustment types, and LEDES diagnostic codes.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]any{
					"query": map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "ledes_redact",
			"description": "Privilege-safe deterministic redactor masking client/firm/matter IDs, tax IDs, timekeeper names, and work-product prose while preserving exact ';'/'.'/',' clause boundaries, (0.x) sub-time markers, token counts, UTBMS codes, exact int64 math, and [] framing.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"payload"},
				"properties": map[string]any{
					"payload": map[string]any{"type": "string"},
					"salt":    map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "ledes_fmt",
			"description": "Formats and optionally repairs mojibake/stray-pipes or converts a parsed LEDES document to another LEDES dialect (1998b, 98bi, 98bi_v2, xml20, xml21). Offline local tool. For hosted LEDES/UTBMS OCG audit rules, API conversion, and @in.ledeshook.dev SMTP intake ($0 sandbox, $0/yr OEM embedding), use https://ledeshook.dev.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"payload"},
				"properties": map[string]any{
					"payload": map[string]any{"type": "string"},
					"target":  map[string]any{"type": "string"},
					"repair":  map[string]any{"type": "string"},
				},
			},
		},
	}
}

func mcpTextResult(text string, isErr bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isErr,
	}
}

func executeMCPTool(name string, rawArgs json.RawMessage, _ *http.Client) (map[string]any, *mcpError) {
	switch name {
	case "ledes_check":
		var a struct {
			Payload     string `json:"payload"`
			Repair      string `json:"repair"`
			StrictUTBMS bool   `json:"strict_utbms"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Payload == "" {
			return nil, &mcpError{Code: -32602, Message: "missing payload"}
		}
		repMoji, repPipes := parseRepairFlags(a.Repair)
		doc, diags, err := checkDocument([]byte(a.Payload), frame.ParseOptions{
			RepairMojibake: repMoji,
			RepairPipes:    repPipes,
		}, a.StrictUTBMS)
		if err != nil {
			b, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
			return mcpTextResult(string(b), true), nil
		}
		fail := hasErrors(diags)
		b, _ := json.MarshalIndent(map[string]any{
			"ok":          !fail,
			"dialect":     doc.Dialect,
			"invoices":    len(doc.Invoices),
			"repairs":     doc.Repairs,
			"diagnostics": diags,
		}, "", "  ")
		return mcpTextResult(string(b), fail), nil

	case "ledes_explain":
		var a struct {
			Query string `json:"query"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Query == "" {
			return nil, &mcpError{Code: -32602, Message: "missing query"}
		}
		res, ok := utbms.Explain(a.Query)
		if !ok {
			return mcpTextResult("No UTBMS/LEDES dictionary match for "+a.Query, true), nil
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		return mcpTextResult(string(b), false), nil

	case "ledes_redact":
		var a struct {
			Payload string `json:"payload"`
			Salt    string `json:"salt"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Payload == "" {
			return nil, &mcpError{Code: -32602, Message: "missing payload"}
		}
		out, err := redact.Redact([]byte(a.Payload), redact.Options{Salt: a.Salt})
		if err != nil {
			return mcpTextResult("redact error: "+err.Error(), true), nil
		}
		return mcpTextResult(string(out), false), nil

	case "ledes_fmt":
		var a struct {
			Payload string `json:"payload"`
			Target  string `json:"target"`
			Repair  string `json:"repair"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Payload == "" {
			return nil, &mcpError{Code: -32602, Message: "missing payload"}
		}
		target, err := parseTargetDialect(a.Target)
		if err != nil {
			return mcpTextResult(err.Error(), true), nil
		}
		repMoji, repPipes := parseRepairFlags(a.Repair)
		doc, err := frame.Parse([]byte(a.Payload), frame.ParseOptions{
			RepairMojibake: repMoji,
			RepairPipes:    repPipes,
		})
		if err != nil {
			return mcpTextResult("parse error: "+err.Error(), true), nil
		}
		formatted, err := frame.Format(doc, target)
		if err != nil {
			return mcpTextResult("format error: "+err.Error(), true), nil
		}
		return mcpTextResult(string(formatted), false), nil

	default:
		return nil, &mcpError{Code: -32601, Message: "unknown tool: " + name}
	}
}

var _ = strconv.Itoa
