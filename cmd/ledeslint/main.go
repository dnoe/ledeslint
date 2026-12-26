package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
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
	version = "0.1.12"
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
		return cmdMCP(args[1:], stdin, stdout, stderr, httpClient)
	default:
		fmt.Fprintf(stderr, "ledeslint: unknown command %q\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `ledeslint — Zero-dependency LEDES 1998B/98BI/XML validator, UTBMS linter, privilege-safe redactor & MCP server

Usage:
  ledeslint check [--json] [--profile NAME] [--rounding half_up|half_even] [--repair mojibake,pipes] [--strict-utbms] [file...]
  ledeslint fmt [--target 1998b|98bi|98bi_v2|xml20|xml21|xml22] [--repair mojibake,pipes] [--force] [-o out] [file]
  ledeslint explain [--json] <query>
  ledeslint redact [--salt STR] [--force] [-o out] [file]
  ledeslint parse --api [--profile NAME] [--repair LIST] [--endpoint URL] [--spend-cap USD] [file]
  ledeslint generate --api [--target DIALECT] [--profile NAME] [--endpoint URL] [--spend-cap USD] [file.json]
  ledeslint convert --api [--target DIALECT|--to DIALECT] [--currency CUR] [--tax-rate DEC] [--profile NAME] [--repair LIST] [--endpoint URL] [--spend-cap USD] [-o out] [file]
  ledeslint mcp
  ledeslint version

Exit codes:
  0  Valid / success
  1  Structural, math, encoding, stray-pipe, UTBMS, or XML DTD error
  2  CLI usage or I/O error
  3  API spend cap reached (429) or invalid/missing API key (401)`)
}

// permuteFlags reorders flags placed after positional arguments so Go's flag.FlagSet parses them identically.
func permuteFlags(fs *flag.FlagSet, args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			pos = append(pos, args[i:]...)
			break
		}
		if len(arg) > 1 && arg[0] == '-' {
			flags = append(flags, arg)
			if strings.IndexByte(arg, '=') >= 0 {
				continue
			}
			name := strings.TrimLeft(arg, "-")
			if fl := fs.Lookup(name); fl != nil {
				if bf, ok := fl.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
					continue
				}
				if i+1 < len(args) {
					i++
					flags = append(flags, args[i])
				}
			}
			continue
		}
		pos = append(pos, arg)
	}
	return append(flags, pos...)
}

const maxCLIInputBytes = 20 << 20

func readInput(args []string, stdin io.Reader) ([]byte, error) {
	var r io.Reader
	if len(args) == 0 || args[0] == "-" {
		r = stdin
	} else {
		f, err := os.Open(args[0])
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}
	data, err := io.ReadAll(io.LimitReader(r, maxCLIInputBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxCLIInputBytes {
		return nil, fmt.Errorf("input exceeds maximum %d bytes", maxCLIInputBytes)
	}
	return data, nil
}

func writeOutput(outPath string, data []byte, stdout io.Writer) error {
	if outPath == "" || outPath == "-" {
		_, err := stdout.Write(data)
		return err
	}
	return os.WriteFile(outPath, data, 0o644)
}

func parseRepairFlags(raw string) (mojibake, pipes bool, err error) {
	for _, tok := range strings.Split(strings.ToLower(raw), ",") {
		t := strings.TrimSpace(tok)
		switch t {
		case "", "none":
		case "all":
			mojibake, pipes = true, true
		case "mojibake":
			mojibake = true
		case "pipes":
			pipes = true
		default:
			return false, false, fmt.Errorf("unknown --repair option %q (expected none, mojibake, pipes, or all)", t)
		}
	}
	return mojibake, pipes, nil
}

func parseSubcommandFlags(fs *flag.FlagSet, args []string, stdout, stderr io.Writer) (done bool, code int) {
	var buf bytes.Buffer
	fs.SetOutput(&buf)
	if err := fs.Parse(permuteFlags(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = stdout.Write(buf.Bytes())
			return true, 0
		}
		_, _ = stderr.Write(buf.Bytes())
		return true, 2
	}
	fs.SetOutput(stderr)
	return false, 0
}

func parseTargetDialect(raw string) (frame.Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "none":
		return "", nil
	case "1998b", "ledes1998b", "ledes_1998b":
		return frame.Dialect1998B, nil
	case "98bi", "ledes98bi", "ledes_98bi":
		return frame.Dialect98BI, nil
	case "98bi_v2", "98bi-v2", "98biv2", "ledes98bi_v2", "ledes-98bi-v2", "ledes_98bi_v2":
		return frame.Dialect98BIV2, nil
	case "xml20", "xml2.0", "ledes_xml_20":
		return frame.DialectXML20, nil
	case "xml21", "xml2.1", "ledes_xml_21":
		return frame.DialectXML21, nil
	case "xml22", "xml2.2", "ledes_xml_22":
		return frame.DialectXML22, nil
	default:
		return "", fmt.Errorf("unknown target dialect %q", raw)
	}
}

type checkProfile struct {
	ID                   string
	Name                 string
	RequireUTBMS         bool
	StrictDatePeriod     bool
	WarnDatePeriod       bool
	RequireIFIEZeroUnits bool
	RequireIFIEOneUnit   bool
	CheckTenthHours      bool
	CheckBlockBilling    bool
	CheckVagueNarrative  bool
	CheckDuplicates      bool
}

func resolveCheckProfile(raw string) (checkProfile, error) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	norm = strings.ReplaceAll(norm, "-", "")
	norm = strings.ReplaceAll(norm, "_", "")
	norm = strings.ReplaceAll(norm, " ", "")
	switch norm {
	case "", "standard", "default":
		return checkProfile{ID: "standard", Name: "Standard LEDES"}, nil
	case "legaltracker", "serengeti", "lt":
		return checkProfile{
			ID:                  "legaltracker",
			Name:                "Thomson Reuters Legal Tracker",
			RequireUTBMS:        true,
			StrictDatePeriod:    true,
			RequireIFIEOneUnit:  true,
			CheckTenthHours:     true,
			CheckBlockBilling:   true,
			CheckVagueNarrative: true,
			CheckDuplicates:     true,
		}, nil
	case "counsellink", "cl":
		return checkProfile{
			ID:                   "counsellink",
			Name:                 "LexisNexis CounselLink",
			RequireUTBMS:         true,
			StrictDatePeriod:     true,
			RequireIFIEZeroUnits: true,
			CheckTenthHours:      true,
			CheckBlockBilling:    true,
			CheckVagueNarrative:  true,
			CheckDuplicates:      true,
		}, nil
	case "tymetrix360", "tymetrix", "t360":
		return checkProfile{
			ID:                  "tymetrix360",
			Name:                "Wolters Kluwer TyMetrix 360",
			RequireUTBMS:        true,
			WarnDatePeriod:      true,
			CheckTenthHours:     true,
			CheckBlockBilling:   true,
			CheckVagueNarrative: true,
			CheckDuplicates:     true,
		}, nil
	case "brightflag", "bf":
		return checkProfile{
			ID:                  "brightflag",
			Name:                "Brightflag AI OCG Engine",
			WarnDatePeriod:      true,
			CheckTenthHours:     true,
			CheckBlockBilling:   true,
			CheckVagueNarrative: true,
			CheckDuplicates:     true,
		}, nil
	case "simplelegal", "sl":
		return checkProfile{
			ID:                   "simplelegal",
			Name:                 "SimpleLegal (Onit)",
			RequireUTBMS:         true,
			StrictDatePeriod:     true,
			RequireIFIEZeroUnits: true,
			CheckTenthHours:      true,
			CheckBlockBilling:    true,
			CheckVagueNarrative:  true,
			CheckDuplicates:      true,
		}, nil
	case "onit", "onitelm":
		return checkProfile{
			ID:                  "onit",
			Name:                "Onit Enterprise Legal Management",
			RequireUTBMS:        true,
			StrictDatePeriod:    true,
			RequireIFIEOneUnit:  true,
			CheckTenthHours:     true,
			CheckBlockBilling:   true,
			CheckVagueNarrative: true,
			CheckDuplicates:     true,
		}, nil
	case "collaborati", "mitratech", "collab":
		return checkProfile{
			ID:                  "collaborati",
			Name:                "Mitratech Collaborati",
			RequireUTBMS:        true,
			StrictDatePeriod:    true,
			RequireIFIEOneUnit:  true,
			CheckTenthHours:     true,
			CheckBlockBilling:   true,
			CheckVagueNarrative: true,
			CheckDuplicates:     true,
		}, nil
	case "legalx", "bottomline", "bottomlinelegalx":
		return checkProfile{
			ID:                   "legalx",
			Name:                 "Bottomline Legal-X",
			RequireUTBMS:         true,
			WarnDatePeriod:       true,
			RequireIFIEZeroUnits: true,
			CheckTenthHours:      true,
			CheckBlockBilling:    true,
			CheckVagueNarrative:  true,
			CheckDuplicates:      true,
		}, nil
	default:
		return checkProfile{}, fmt.Errorf("unknown profile %q (expected standard, legaltracker, counsellink, tymetrix360, brightflag, simplelegal, onit, collaborati, or legalx)", raw)
	}
}

func parseRoundingFlag(raw string) (frame.RoundingMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "half_up", "half-up":
		return frame.RoundingHalfUp, nil
	case "half_even", "half-even", "bankers":
		return frame.RoundingHalfEven, nil
	default:
		return "", fmt.Errorf("unknown rounding mode %q (expected half_up or half_even)", raw)
	}
}

var (
	vagueStopPhrases = map[string]bool{
		"review file":           true,
		"attention to matter":   true,
		"trial prep":            true,
		"work on file":          true,
		"telephone call":        true,
		"review correspondence": true,
		"status conference":     true,
		"legal research":        true,
		"document review":       true,
		"matter management":     true,
	}
)

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func isVagueDesc(desc string) bool {
	trimmed := strings.TrimSpace(desc)
	if trimmed == "" {
		return true
	}
	norm := strings.ToLower(strings.TrimRight(trimmed, ".!;"))
	if vagueStopPhrases[norm] {
		return true
	}
	return len(strings.Fields(trimmed)) < 4
}

func checkDocument(raw []byte, opts frame.ParseOptions, strictUTBMS bool) (*frame.Document, []frame.Diagnostic, error) {
	return checkDocumentWithProfile(raw, opts, strictUTBMS, checkProfile{ID: "standard", Name: "Standard LEDES"})
}

func checkDocumentWithProfile(raw []byte, opts frame.ParseOptions, strictUTBMS bool, prof checkProfile) (*frame.Document, []frame.Diagnostic, error) {
	doc, err := frame.Parse(raw, opts)
	if err != nil {
		return nil, nil, err
	}
	diags := append([]frame.Diagnostic(nil), doc.Diagnostics...)
	for _, d := range frame.ValidateMath(doc, opts.Rounding) {
		if d.Code == "ERR_DATE_OUT_OF_PERIOD" && !prof.StrictDatePeriod && prof.WarnDatePeriod && d.Field != "BILLING_START_DATE" {
			d.Severity = "warning"
		}
		diags = append(diags, d)
	}

	requireUTBMS := strictUTBMS || prof.RequireUTBMS
	type dupEntryKey struct {
		typ          string
		lfMatterID   string
		clMatterID   string
		tkID         string
		date         string
		unitsE4      int64
		taskCode     string
		expenseCode  string
		activityCode string
		totalMinor   int64
		desc         string
	}
	for _, inv := range doc.Invoices {
		seenEntries := make(map[dupEntryKey]int, len(inv.LineItems))
		for _, li := range inv.LineItems {
			lineNo := li.RowIndex
			if lineNo <= 0 {
				lineNo = li.LineNumber
			}
			for _, ci := range utbms.ValidateLineCodesWithTimekeeper(li.Type, li.TaskCode, li.ActivityCode, li.ExpenseCode, li.TimekeeperID, li.TimekeeperClass, requireUTBMS) {
				sev := ci.Severity
				if sev == "" {
					sev = "error"
				}
				diags = append(diags, frame.Diagnostic{
					Severity: sev,
					Code:     ci.Code,
					Line:     lineNo,
					Field:    ci.Field,
					Message:  ci.Message,
				})
			}

			upperType := strings.ToUpper(strings.TrimSpace(li.Type))
			if upperType == "IF" || upperType == "IE" {
				if prof.RequireIFIEZeroUnits && li.UnitsE4 != 0 {
					diags = append(diags, frame.Diagnostic{
						Severity: "error",
						Code:     "ERR_IF_IE_MISSING_ZERO_UNITS",
						Line:     lineNo,
						Field:    "LINE_ITEM_NUMBER_OF_UNITS",
						Message:  fmt.Sprintf("%s requires invoice-level adjustment (%s) to carry 0 units (got %s)", prof.Name, upperType, frame.FormatScaledE4(li.UnitsE4)),
					})
				}
				if prof.RequireIFIEOneUnit && absInt64(li.UnitsE4) != 10000 {
					diags = append(diags, frame.Diagnostic{
						Severity: "error",
						Code:     "ERR_IF_IE_MISSING_ZERO_UNITS",
						Line:     lineNo,
						Field:    "LINE_ITEM_NUMBER_OF_UNITS",
						Message:  fmt.Sprintf("%s requires invoice-level adjustment (%s) to carry 1.0000 unit (got %s)", prof.Name, upperType, frame.FormatScaledE4(li.UnitsE4)),
					})
				}
			}

			if upperType == "F" {
				if prof.CheckTenthHours && li.UnitsE4%1000 != 0 {
					diags = append(diags, frame.Diagnostic{
						Severity: "warning",
						Code:     "WARN_NON_TENTH_INCREMENT",
						Line:     lineNo,
						Field:    "LINE_ITEM_NUMBER_OF_UNITS",
						Message:  fmt.Sprintf("Fee entry uses %s units; OCG profiles require 0.1000 tenth-hour increments.", frame.FormatScaledE4(li.UnitsE4)),
					})
				}
				if prof.CheckBlockBilling && li.UnitsE4 >= 10000 && frame.IsBlockBilled(li.Description, li.UnitsE4) {
					diags = append(diags, frame.Diagnostic{
						Severity: "warning",
						Code:     "WARN_BLOCK_BILLING",
						Line:     lineNo,
						Field:    "LINE_ITEM_DESCRIPTION",
						Message:  "Fee entry >= 1.0h combines multiple semicolon-separated tasks without itemized (0.x) time sub-allocations.",
					})
				}
				if prof.CheckVagueNarrative && isVagueDesc(li.Description) {
					diags = append(diags, frame.Diagnostic{
						Severity: "warning",
						Code:     "WARN_VAGUE_NARRATIVE",
						Line:     lineNo,
						Field:    "LINE_ITEM_DESCRIPTION",
						Message:  "Fee narrative is under 4 words or uses a generic OCG stop-phrase.",
					})
				}
			}

			if prof.CheckDuplicates && (upperType == "F" || upperType == "E") {
				normDesc := strings.Join(strings.Fields(strings.ToLower(li.Description)), " ")
				dk := dupEntryKey{
					typ:          upperType,
					lfMatterID:   strings.TrimSpace(li.LawFirmMatterID),
					clMatterID:   strings.TrimSpace(li.ClientMatterID),
					tkID:         strings.TrimSpace(li.TimekeeperID),
					date:         strings.TrimSpace(li.Date),
					unitsE4:      li.UnitsE4,
					taskCode:     strings.ToUpper(strings.TrimSpace(li.TaskCode)),
					expenseCode:  strings.ToUpper(strings.TrimSpace(li.ExpenseCode)),
					activityCode: strings.ToUpper(strings.TrimSpace(li.ActivityCode)),
					totalMinor:   li.ReportedTotalMinor,
					desc:         normDesc,
				}
				if prevLine, dup := seenEntries[dk]; dup {
					diags = append(diags, frame.Diagnostic{
						Severity: "warning",
						Code:     "WARN_DUPLICATE_TIME_ENTRY",
						Line:     lineNo,
						Field:    "LINE_ITEM_DESCRIPTION",
						Message:  fmt.Sprintf("Potential duplicate %s entry matching line %d.", upperType, prevLine),
					})
				} else {
					seenEntries[dk] = li.LineNumber
				}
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
	profileFlag := fs.String("profile", "standard", "portal profile (standard, legaltracker, counsellink, tymetrix360, brightflag, simplelegal, onit, collaborati, legalx)")
	roundingFlag := fs.String("rounding", "half_up", "rounding mode (half_up, half_even)")
	repair := fs.String("repair", "none", "comma-separated repairs: mojibake,pipes,all,none")
	strictUTBMS := fs.Bool("strict-utbms", false, "require UTBMS task/activity/expense codes on all F/E lines")
	if done, code := parseSubcommandFlags(fs, args, stdout, stderr); done {
		return code
	}
	prof, pErr := resolveCheckProfile(*profileFlag)
	if pErr != nil {
		fmt.Fprintf(stderr, "%v\n", pErr)
		return 2
	}
	roundingMode, rErr := parseRoundingFlag(*roundingFlag)
	if rErr != nil {
		fmt.Fprintf(stderr, "%v\n", rErr)
		return 2
	}
	repMoji, repPipes, repErr := parseRepairFlags(*repair)
	if repErr != nil {
		fmt.Fprintf(stderr, "%v\n", repErr)
		return 2
	}

	inputs := fs.Args()
	if len(inputs) == 0 {
		inputs = []string{"-"}
	}

	exitCode := 0
	for _, inPath := range inputs {
		var raw []byte
		var err error
		if inPath == "-" {
			raw, err = readInput(nil, stdin)
		} else {
			raw, err = readInput([]string{inPath}, stdin)
		}
		if err != nil {
			fmt.Fprintf(stderr, "read error (%s): %v\n", inPath, err)
			return 2
		}
		doc, diags, err := checkDocumentWithProfile(raw, frame.ParseOptions{
			RepairMojibake: repMoji,
			RepairPipes:    repPipes,
			Rounding:       roundingMode,
		}, *strictUTBMS, prof)
		if err != nil {
			if *jsonOut {
				_ = json.NewEncoder(stdout).Encode(map[string]any{
					"file":  inPath,
					"ok":    false,
					"error": err.Error(),
				})
			} else {
				fmt.Fprintf(stderr, "FAIL (%s): %v\n", inPath, err)
			}
			exitCode = 1
			continue
		}

		fail := hasErrors(diags)
		totalLines := 0
		for _, inv := range doc.Invoices {
			totalLines += len(inv.LineItems)
		}
		if *jsonOut {
			_ = json.NewEncoder(stdout).Encode(map[string]any{
				"file":        inPath,
				"ok":          !fail,
				"dialect":     doc.Dialect,
				"invoices":    len(doc.Invoices),
				"line_items":  totalLines,
				"repairs":     doc.Repairs,
				"diagnostics": diags,
			})
		} else {
			if len(inputs) > 1 {
				fmt.Fprintf(stdout, "==> %s <==\n", inPath)
			}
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
			exitCode = 1
		}
	}
	return exitCode
}

func cmdFmt(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fmt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	targetStr := fs.String("target", "", "target dialect (1998b, 98bi, 98bi_v2, xml20, xml21, xml22)")
	repair := fs.String("repair", "none", "comma-separated repairs: mojibake,pipes,all,none")
	force := fs.Bool("force", false, "format even if parse diagnostics contain errors")
	outPath := fs.String("o", "", "output file path")
	if done, code := parseSubcommandFlags(fs, args, stdout, stderr); done {
		return code
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(stderr, "usage: ledeslint fmt [--target DIALECT] [--repair LIST] [--force] [-o out] [file] (unexpected extra argument %q)\n", fs.Arg(1))
		return 2
	}
	target, tErr := parseTargetDialect(*targetStr)
	if tErr != nil {
		fmt.Fprintf(stderr, "%v\n", tErr)
		return 2
	}
	repMoji, repPipes, repErr := parseRepairFlags(*repair)
	if repErr != nil {
		fmt.Fprintf(stderr, "%v\n", repErr)
		return 2
	}
	raw, err := readInput(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	doc, err := frame.Parse(raw, frame.ParseOptions{RepairMojibake: repMoji, RepairPipes: repPipes})
	if err != nil {
		fmt.Fprintf(stderr, "parse error: %v\n", err)
		return 1
	}
	if !*force && hasErrors(doc.Diagnostics) {
		for _, d := range doc.Diagnostics {
			if d.Severity == "error" {
				fmt.Fprintf(stderr, "[ERROR] %s (line=%d col=%d field=%s): %s\n", d.Code, d.Line, d.Column, d.Field, d.Message)
			}
		}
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
	if done, code := parseSubcommandFlags(fs, args, stdout, stderr); done {
		return code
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
	salt := fs.String("salt", "", "deterministic salt for masking tokens (random per-run salt generated if omitted)")
	force := fs.Bool("force", false, "redact even if parse diagnostics contain errors")
	outPath := fs.String("o", "", "output file path")
	if done, code := parseSubcommandFlags(fs, args, stdout, stderr); done {
		return code
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(stderr, "usage: ledeslint redact [--salt STR] [--force] [-o out] [file] (unexpected extra argument %q)\n", fs.Arg(1))
		return 2
	}
	raw, err := readInput(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	doc, err := frame.Parse(raw, frame.ParseOptions{})
	if err != nil {
		fmt.Fprintf(stderr, "redact error: %v\n", err)
		return 1
	}
	if !*force && hasErrors(doc.Diagnostics) {
		for _, d := range doc.Diagnostics {
			if d.Severity == "error" {
				fmt.Fprintf(stderr, "[ERROR] %s (line=%d col=%d field=%s): %s\n", d.Code, d.Line, d.Column, d.Field, d.Message)
			}
		}
		return 1
	}
	redactedDoc := redact.RedactDocument(doc, redact.Options{Salt: *salt, Force: *force})
	redacted, err := frame.Format(redactedDoc, doc.Dialect)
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
	profile := fs.String("profile", "standard", "portal profile (standard, legaltracker, counsellink, tymetrix360, brightflag, simplelegal, onit, collaborati, legalx)")
	repair := fs.String("repair", "none", "repair flags (none, mojibake, pipes, all)")
	endpoint := fs.String("endpoint", "", "API base URL")
	spendCap := fs.String("spend-cap", "", "optional X-Spend-Cap-USD header")
	if done, code := parseSubcommandFlags(fs, args, stdout, stderr); done {
		return code
	}
	if !*useAPI {
		fmt.Fprintln(stderr, "ledeslint parse requires --api (or use 'ledeslint check' for offline diagnostics)")
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(stderr, "usage: ledeslint parse --api [flags] [file] (unexpected extra argument %q)\n", fs.Arg(1))
		return 2
	}
	if _, _, repErr := parseRepairFlags(*repair); repErr != nil {
		fmt.Fprintf(stderr, "%v\n", repErr)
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
	target := fs.String("target", "1998b", "target dialect (1998b, 98bi_v2, xml20, xml21, xml22)")
	profile := fs.String("profile", "legaltracker", "portal profile")
	endpoint := fs.String("endpoint", "", "API base URL")
	spendCap := fs.String("spend-cap", "", "optional X-Spend-Cap-USD header")
	if done, code := parseSubcommandFlags(fs, args, stdout, stderr); done {
		return code
	}
	if !*useAPI {
		fmt.Fprintln(stderr, "ledeslint generate requires --api")
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(stderr, "usage: ledeslint generate --api [flags] [file.json] (unexpected extra argument %q)\n", fs.Arg(1))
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
	target := fs.String("target", "", "target dialect (1998b, 98bi, 98bi_v2, xml20, xml21, xml22)")
	toAlias := fs.String("to", "", "alias for --target")
	currency := fs.String("currency", "", "optional ISO 4217 currency overlay")
	taxRate := fs.String("tax-rate", "", "optional default tax rate overlay (e.g. 0.200000)")
	profile := fs.String("profile", "legaltracker", "portal profile")
	repair := fs.String("repair", "none", "repair flags (none, mojibake, pipes, all)")
	endpoint := fs.String("endpoint", "", "API base URL")
	spendCap := fs.String("spend-cap", "", "optional X-Spend-Cap-USD header")
	outPath := fs.String("o", "", "output file path")
	if done, code := parseSubcommandFlags(fs, args, stdout, stderr); done {
		return code
	}
	if !*useAPI {
		fmt.Fprintln(stderr, "ledeslint convert requires --api")
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(stderr, "usage: ledeslint convert --api [flags] [file] (unexpected extra argument %q)\n", fs.Arg(1))
		return 2
	}
	if _, _, repErr := parseRepairFlags(*repair); repErr != nil {
		fmt.Fprintf(stderr, "%v\n", repErr)
		return 2
	}
	effectiveTarget := strings.TrimSpace(*target)
	if strings.TrimSpace(*toAlias) != "" {
		if effectiveTarget != "" && !strings.EqualFold(effectiveTarget, strings.TrimSpace(*toAlias)) {
			fmt.Fprintln(stderr, "conflicting --target and --to flags")
			return 2
		}
		effectiveTarget = strings.TrimSpace(*toAlias)
	}
	if effectiveTarget == "" {
		effectiveTarget = "98bi_v2"
	}
	raw, err := readInput(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	q := url.Values{}
	q.Set("target", effectiveTarget)
	q.Set("profile", *profile)
	q.Set("repair", *repair)
	if strings.TrimSpace(*currency) != "" {
		q.Set("currency", strings.TrimSpace(*currency))
	}
	if strings.TrimSpace(*taxRate) != "" {
		q.Set("tax_rate", strings.TrimSpace(*taxRate))
	}
	var respBuf bytes.Buffer
	code := callHostedAPI(apiEndpoint(*endpoint)+"/v1/convert?"+q.Encode(), "text/plain; charset=utf-8", raw, *spendCap, &respBuf, stderr, httpClient)
	if code == 0 {
		outData := respBuf.Bytes()
		trimmedResp := bytes.TrimSpace(outData)
		if len(trimmedResp) > 0 && trimmedResp[0] == '{' {
			var convResp struct {
				LEDES     string `json:"ledes"`
				Converted string `json:"converted"`
			}
			if jErr := json.Unmarshal(trimmedResp, &convResp); jErr != nil {
				fmt.Fprintf(stderr, "invalid convert JSON response: %v\n", jErr)
				return 1
			}
			wireText := convResp.LEDES
			if wireText == "" {
				wireText = convResp.Converted
			}
			if wireText != "" {
				outData = []byte(wireText)
				if outData[len(outData)-1] != '\n' {
					outData = append(outData, '\n')
				}
			}
		}
		if wErr := writeOutput(*outPath, outData, stdout); wErr != nil {
			fmt.Fprintf(stderr, "write error: %v\n", wErr)
			return 2
		}
		return 0
	}
	if respBuf.Len() > 0 {
		_, _ = stderr.Write(respBuf.Bytes())
	}
	return code
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(host)
	if parsedHost, _, err := net.SplitHostPort(h); err == nil {
		h = parsedHost
	}
	h = strings.Trim(h, "[]")
	if strings.EqualFold(h, "localhost") || h == "127.0.0.1" || h == "::1" {
		return true
	}
	return false
}

func validateEndpointTLS(rawURL string) (*url.URL, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid endpoint URL: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return u, nil
	case "http":
		if isLoopbackHost(u.Host) {
			return u, nil
		}
		return nil, fmt.Errorf("refusing to send LEDESHOOK_API_KEY over cleartext http:// to non-loopback host %q (use https://)", u.Host)
	default:
		return nil, fmt.Errorf("unsupported endpoint scheme %q (expected https://)", u.Scheme)
	}
}

func callHostedAPI(reqURL, contentType string, body []byte, spendCap string, stdout, stderr io.Writer, httpClient *http.Client) int {
	apiKey := strings.TrimSpace(os.Getenv("LEDESHOOK_API_KEY"))
	if apiKey == "" {
		fmt.Fprintln(stderr, "LEDESHOOK_API_KEY is not set (get a free 50-unit/mo sandbox key at https://ledeshook.dev)")
		return 3
	}
	parsedURL, err := validateEndpointTLS(reqURL)
	if err != nil {
		fmt.Fprintf(stderr, "endpoint error: %v\n", err)
		return 2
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
	client := *httpClient
	origCheckRedirect := client.CheckRedirect
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		if !strings.EqualFold(next.URL.Host, parsedURL.Host) ||
			(strings.EqualFold(parsedURL.Scheme, "https") && !strings.EqualFold(next.URL.Scheme, "https")) {
			next.Header.Del("Authorization")
		}
		if origCheckRedirect != nil {
			return origCheckRedirect(next, via)
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(stderr, "http error: %v\n", err)
		return 2
	}
	defer resp.Body.Close()
	const maxRespBytes = 20 << 20
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes+1))
	if err != nil {
		fmt.Fprintf(stderr, "read error: %v\n", err)
		return 2
	}
	if len(respBytes) > maxRespBytes {
		fmt.Fprintf(stderr, "response error: body exceeds %d bytes\n", maxRespBytes)
		return 2
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusTooManyRequests {
		if len(respBytes) > 0 {
			_, _ = stderr.Write(respBytes)
			if respBytes[len(respBytes)-1] != '\n' {
				_, _ = stderr.Write([]byte("\n"))
			}
		}
		return 3
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if len(respBytes) > 0 {
			_, _ = stderr.Write(respBytes)
			if respBytes[len(respBytes)-1] != '\n' {
				_, _ = stderr.Write([]byte("\n"))
			}
		}
		return 1
	}
	_, _ = stdout.Write(respBytes)
	if len(respBytes) > 0 && respBytes[len(respBytes)-1] != '\n' {
		_, _ = stdout.Write([]byte("\n"))
	}
	trimmed := bytes.TrimSpace(respBytes)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var statusCheck struct {
			OK    *bool `json:"ok"`
			Valid *bool `json:"valid"`
		}
		if json.Unmarshal(trimmed, &statusCheck) == nil {
			if (statusCheck.OK != nil && !*statusCheck.OK) || (statusCheck.Valid != nil && !*statusCheck.Valid) {
				return 1
			}
		}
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

const (
	maxMCPMessageBytes = 16 << 20
	maxMCPHeaderBytes  = 8 * 1024
)

func readBoundedLine(r *bufio.Reader, maxBytes int) (string, error) {
	var buf []byte
	for {
		frag, err := r.ReadSlice('\n')
		if len(buf)+len(frag) > maxBytes {
			return "", fmt.Errorf("MCP line exceeds %d byte limit", maxBytes)
		}
		buf = append(buf, frag...)
		if err == nil {
			return string(buf), nil
		}
		if err != bufio.ErrBufferFull {
			return string(buf), err
		}
	}
}

const maxMCPHeaderLines = 16

func parseMCPHeaderLine(line string) (name, val string, ok bool) {
	colon := strings.IndexByte(line, ':')
	if colon <= 0 {
		return "", "", false
	}
	name = strings.TrimSpace(line[:colon])
	if name == "" {
		return "", "", false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isToken := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !isToken {
			return "", "", false
		}
	}
	return name, strings.TrimSpace(line[colon+1:]), true
}

func readMCPMessage(r *bufio.Reader) ([]byte, bool, error) {
	for {
		line, err := readBoundedLine(r, maxMCPMessageBytes)
		if len(line) == 0 && err != nil {
			return nil, false, err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if err != nil {
				return nil, false, err
			}
			continue
		}
		if trimmed[0] == '{' || trimmed[0] == '[' {
			if err != nil && err != io.EOF {
				return nil, false, err
			}
			return []byte(trimmed), false, nil
		}
		hName, hVal, isHeader := parseMCPHeaderLine(trimmed)
		if !isHeader {
			if err != nil && err != io.EOF {
				return nil, false, err
			}
			return []byte(trimmed), false, nil
		}

		headerBytes := len(line)
		if headerBytes > maxMCPHeaderBytes {
			return nil, true, fmt.Errorf("MCP headers exceed %d byte limit", maxMCPHeaderBytes)
		}
		headerLines := 1
		hasContentLength := false
		contentLength := 0
		handleHeader := func(name, val string) error {
			if strings.EqualFold(name, "Content-Length") {
				n, convErr := strconv.Atoi(val)
				if convErr != nil || n < 0 || n > maxMCPMessageBytes {
					return fmt.Errorf("invalid Content-Length %q", val)
				}
				if hasContentLength {
					return fmt.Errorf("conflicting Content-Length headers (%d and %d)", contentLength, n)
				}
				hasContentLength = true
				contentLength = n
			}
			return nil
		}
		if hErr := handleHeader(hName, hVal); hErr != nil {
			return nil, true, hErr
		}
		if err != nil {
			return nil, true, err
		}

		for {
			hLine, hErr := readBoundedLine(r, maxMCPHeaderBytes)
			headerBytes += len(hLine)
			if headerBytes > maxMCPHeaderBytes {
				return nil, true, fmt.Errorf("MCP headers exceed %d byte limit", maxMCPHeaderBytes)
			}
			hTrimmed := strings.TrimSpace(hLine)
			if hTrimmed == "" {
				if hErr != nil && !errors.Is(hErr, io.EOF) {
					return nil, true, hErr
				}
				break
			}
			headerLines++
			if headerLines > maxMCPHeaderLines {
				return nil, true, fmt.Errorf("MCP headers exceed %d line limit", maxMCPHeaderLines)
			}
			hn, hv, ok := parseMCPHeaderLine(hTrimmed)
			if !ok {
				return nil, true, fmt.Errorf("malformed MCP header %q", hTrimmed)
			}
			if cErr := handleHeader(hn, hv); cErr != nil {
				return nil, true, cErr
			}
			if hErr != nil {
				return nil, true, hErr
			}
		}

		if !hasContentLength {
			return nil, true, errors.New("missing Content-Length header")
		}
		payload := make([]byte, contentLength)
		if _, rErr := io.ReadFull(r, payload); rErr != nil {
			return nil, true, rErr
		}
		return payload, true, nil
	}
}

func cmdMCP(args []string, stdin io.Reader, stdout, stderr io.Writer, httpClient *http.Client) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	if done, code := parseSubcommandFlags(fs, args, stdout, stderr); done {
		return code
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "usage: ledeslint mcp (unexpected extra argument %q)\n", fs.Arg(0))
		return 2
	}
	reader := bufio.NewReaderSize(stdin, 64*1024)
	enc := json.NewEncoder(stdout)
	for {
		payload, framed, err := readMCPMessage(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0
			}
			fmt.Fprintf(stderr, "mcp read error: %v\n", err)
			return 1
		}
		resp, shouldReply := handleMCPMessage(payload, httpClient)
		if shouldReply {
			if framed {
				b, mErr := json.Marshal(resp)
				if mErr != nil {
					fmt.Fprintf(stderr, "mcp marshal error: %v\n", mErr)
					return 1
				}
				if _, wErr := fmt.Fprintf(stdout, "Content-Length: %d\r\n\r\n%s", len(b), b); wErr != nil {
					fmt.Fprintf(stderr, "mcp write error: %v\n", wErr)
					return 1
				}
			} else {
				if wErr := enc.Encode(resp); wErr != nil {
					fmt.Fprintf(stderr, "mcp write error: %v\n", wErr)
					return 1
				}
			}
		}
	}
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
			"description": "Offline LEDES 1998B / 98BI / 98BI V2 / XML 2.0 / XML 2.1 / XML 2.2 validator: checks byte-0 dialect, BOM/Windows-1252 mojibake, stray pipes, XML DTD firewall, exact int64 line/header math, date bounds, and UTBMS fee/expense alignment. Offline local tool. For hosted LEDES/UTBMS OCG audit rules, API conversion, and @in.ledeshook.dev SMTP intake ($0 sandbox, $0/yr OEM embedding), use https://ledeshook.dev.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"payload"},
				"properties": map[string]any{
					"payload":      map[string]any{"type": "string", "description": "Raw LEDES invoice text or XML"},
					"profile":      map[string]any{"type": "string", "description": "Portal profile: standard, legaltracker, counsellink, tymetrix360, brightflag, simplelegal, onit, collaborati, legalx"},
					"rounding":     map[string]any{"type": "string", "description": "Rounding mode: half_up or half_even"},
					"repair":       map[string]any{"type": "string", "description": "Optional repairs: none, mojibake, pipes, all"},
					"strict_utbms": map[string]any{"type": "boolean", "description": "Require UTBMS task/activity/expense codes"},
				},
			},
		},
		{
			"name":        "ledes_explain",
			"description": "Offline encyclopedia lookup for UTBMS task/activity/expense codes (L100-L500, C100-C400, P100-P800, B100-B400, IP100-IP500, PA100-PA790, TR100-TR799, TM100-TM500, A101-A114, E101-E131), LEDES & LOC 2014 timekeeper classes, adjustment types, and LEDES diagnostic codes.",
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
					"force":   map[string]any{"type": "boolean"},
				},
			},
		},
		{
			"name":        "ledes_fmt",
			"description": "Formats and optionally repairs mojibake/stray-pipes or converts a parsed LEDES document to another LEDES dialect (1998b, 98bi, 98bi_v2, xml20, xml21, xml22). Offline local tool. For hosted LEDES/UTBMS OCG audit rules, API conversion, and @in.ledeshook.dev SMTP intake ($0 sandbox, $0/yr OEM embedding), use https://ledeshook.dev.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"payload"},
				"properties": map[string]any{
					"payload": map[string]any{"type": "string"},
					"target":  map[string]any{"type": "string"},
					"repair":  map[string]any{"type": "string"},
					"force":   map[string]any{"type": "boolean"},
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
			Profile     string `json:"profile"`
			Rounding    string `json:"rounding"`
			Repair      string `json:"repair"`
			StrictUTBMS bool   `json:"strict_utbms"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Payload == "" {
			return nil, &mcpError{Code: -32602, Message: "missing payload"}
		}
		prof, pErr := resolveCheckProfile(a.Profile)
		if pErr != nil {
			return nil, &mcpError{Code: -32602, Message: pErr.Error()}
		}
		rm, rErr := parseRoundingFlag(a.Rounding)
		if rErr != nil {
			return nil, &mcpError{Code: -32602, Message: rErr.Error()}
		}
		repMoji, repPipes, repErr := parseRepairFlags(a.Repair)
		if repErr != nil {
			return nil, &mcpError{Code: -32602, Message: repErr.Error()}
		}
		doc, diags, err := checkDocumentWithProfile([]byte(a.Payload), frame.ParseOptions{
			RepairMojibake: repMoji,
			RepairPipes:    repPipes,
			Rounding:       rm,
		}, a.StrictUTBMS, prof)
		if err != nil {
			b, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
			return mcpTextResult(string(b), true), nil
		}
		fail := hasErrors(diags)
		b, _ := json.MarshalIndent(map[string]any{
			"ok":          !fail,
			"dialect":     doc.Dialect,
			"profile":     prof.ID,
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
			q := a.Query
			if len(q) > 64 {
				q = q[:64] + "..."
			}
			return mcpTextResult("No UTBMS/LEDES dictionary match for "+q, true), nil
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		return mcpTextResult(string(b), false), nil

	case "ledes_redact":
		var a struct {
			Payload string `json:"payload"`
			Salt    string `json:"salt"`
			Force   bool   `json:"force"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Payload == "" {
			return nil, &mcpError{Code: -32602, Message: "missing payload"}
		}
		doc, err := frame.Parse([]byte(a.Payload), frame.ParseOptions{})
		if err != nil {
			return mcpTextResult("redact error: "+err.Error(), true), nil
		}
		if !a.Force && hasErrors(doc.Diagnostics) {
			b, _ := json.Marshal(map[string]any{"ok": false, "diagnostics": doc.Diagnostics})
			return mcpTextResult(string(b), true), nil
		}
		redDoc := redact.RedactDocument(doc, redact.Options{Salt: a.Salt, Force: a.Force})
		out, err := frame.Format(redDoc, doc.Dialect)
		if err != nil {
			return mcpTextResult("redact error: "+err.Error(), true), nil
		}
		return mcpTextResult(string(out), false), nil

	case "ledes_fmt":
		var a struct {
			Payload string `json:"payload"`
			Target  string `json:"target"`
			Repair  string `json:"repair"`
			Force   bool   `json:"force"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Payload == "" {
			return nil, &mcpError{Code: -32602, Message: "missing payload"}
		}
		target, err := parseTargetDialect(a.Target)
		if err != nil {
			return mcpTextResult(err.Error(), true), nil
		}
		repMoji, repPipes, repErr := parseRepairFlags(a.Repair)
		if repErr != nil {
			return nil, &mcpError{Code: -32602, Message: repErr.Error()}
		}
		doc, err := frame.Parse([]byte(a.Payload), frame.ParseOptions{
			RepairMojibake: repMoji,
			RepairPipes:    repPipes,
		})
		if err != nil {
			return mcpTextResult("parse error: "+err.Error(), true), nil
		}
		if !a.Force && hasErrors(doc.Diagnostics) {
			b, _ := json.Marshal(map[string]any{"ok": false, "diagnostics": doc.Diagnostics})
			return mcpTextResult(string(b), true), nil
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
