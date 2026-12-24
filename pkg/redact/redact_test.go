package redact

import (
	"strings"
	"testing"

	"github.com/dnoe/ledeslint/pkg/frame"
)

func TestPrivilegeSafeMathPreservingRedactor(t *testing.T) {
	in := "LEDES1998B[]\n" +
		"INVOICE_DATE|INVOICE_NUMBER|CLIENT_ID|LAW_FIRM_MATTER_ID|INVOICE_TOTAL|BILLING_START_DATE|BILLING_END_DATE|INVOICE_DESCRIPTION|LINE_ITEM_NUMBER|EXP/FEE/INV_ADJ_TYPE|LINE_ITEM_NUMBER_OF_UNITS|LINE_ITEM_ADJUSTMENT_AMOUNT|LINE_ITEM_TOTAL|LINE_ITEM_DATE|LINE_ITEM_TASK_CODE|LINE_ITEM_EXPENSE_CODE|LINE_ITEM_ACTIVITY_CODE|TIMEKEEPER_ID|LINE_ITEM_DESCRIPTION|LAW_FIRM_ID|LINE_ITEM_UNIT_COST|TIMEKEEPER_NAME|TIMEKEEPER_CLASSIFICATION|CLIENT_MATTER_ID[]\n" +
		"20261130|INV-2026-8841|ACME-CORP-01|M-2026-0419|1320.00|20261101|20261130|Project Falcon Acquisition|1|F|2.4000|0.00|1320.00|20261112|L310||A103|TK-104|Draft responses to Acme merger interrogatories (1.6); confer with Jane Doe re whistleblower hold (0.8).|94-3182910|550.0000|J. Vance|PT|CLM-992814[]\n"

	out1, err := Redact([]byte(in), Options{Salt: "test-salt"})
	if err != nil {
		t.Fatalf("Redact: %v", err)
	}
	out2, err := Redact([]byte(in), Options{Salt: "test-salt"})
	if err != nil {
		t.Fatalf("Redact determinism: %v", err)
	}
	if string(out1) != string(out2) {
		t.Fatalf("redaction not deterministic")
	}

	s := string(out1)
	for _, secret := range []string{"ACME-CORP-01", "Falcon", "whistleblower", "Jane", "Doe", "Vance", "94-3182910", "CLM-992814", "M-2026-0419"} {
		if strings.Contains(s, secret) {
			t.Fatalf("redacted output leaked sensitive token %q:\n%s", secret, s)
		}
	}

	doc, err := frame.Parse(out1, frame.ParseOptions{})
	if err != nil {
		t.Fatalf("re-parse redacted output: %v", err)
	}
	li := doc.Invoices[0].LineItems[0]
	if li.UnitsE4 != 24000 || li.RateE4 != 5500000 || li.ReportedTotalMinor != 132000 {
		t.Fatalf("math mutated by redactor: %+v", li)
	}
	if li.TaskCode != "L310" || li.ActivityCode != "A103" || li.TimekeeperClass != "PT" {
		t.Fatalf("UTBMS/class mutated by redactor: %+v", li)
	}
	if !strings.Contains(li.Description, "(1.6);") || !strings.Contains(li.Description, "(0.8).") {
		t.Fatalf("clause boundaries or (0.x) markers lost: %q", li.Description)
	}
	if len(strings.Fields(li.Description)) != len(strings.Fields("Draft responses to Acme merger interrogatories (1.6); confer with Jane Doe re whistleblower hold (0.8).")) {
		t.Fatalf("token count altered: got %d, want %d (%q)", len(strings.Fields(li.Description)), len(strings.Fields("Draft responses to Acme merger interrogatories (1.6); confer with Jane Doe re whistleblower hold (0.8).")), li.Description)
	}
}

func TestRedactCompletenessUTF8AndAbbreviations(t *testing.T) {
	// Abbreviations like U.S., Inc., Corp., LLC., v., Sec., No. must NOT reset clauseStart to an action verb.
	nar := RedactNarrative("s1", "Analyze U.S. Inc. Corp. LLC. v. Sec. No. 5 and étude Élysée filing.")
	toks := strings.Fields(nar)
	if len(toks) != 13 {
		t.Fatalf("token count altered: got %d (%q)", len(toks), nar)
	}
	// First token is an action verb; tokens right after U.S., Inc., Corp., LLC., v., Sec., No. must NOT be action verbs!
	actionSet := map[string]bool{"Draft": true, "Analyze": true, "Prepare": true, "Evaluate": true, "Revise": true, "Examine": true, "Compile": true, "Assess": true}
	for i := 1; i < len(toks); i++ {
		w := strings.TrimRight(toks[i], ".,;")
		if actionSet[w] {
			t.Fatalf("abbreviation prematurely triggered clauseStart action verb %q at token %d in %q", w, i, nar)
		}
	}
	// Lowercase UTF-8 "étude" (toks[10]) must stay lowercase; uppercase UTF-8 "Élysée" (toks[11]) must be capitalized.
	if w := toks[10]; w[0] < 'a' || w[0] > 'z' {
		t.Fatalf("lowercase UTF-8 word turned uppercase: %q in %q", w, nar)
	}
	if w := toks[11]; w[0] < 'A' || w[0] > 'Z' {
		t.Fatalf("uppercase UTF-8 word not capitalized: %q in %q", w, nar)
	}

	// InvoiceNumber, postcodes, RegulatoryStatements, and ExtendHeaders[].Value must be masked.
	xmlIn := `<?xml version="1.0" encoding="UTF-8"?>
<ledesxmlebilling2.1 xmlns="http://www.ledes.org/ledes21.xsd" version="2.1">
  <firm><lf_id>LF-SECRET</lf_id><zip>10001</zip><client><cl_id>CL-SECRET</cl_id><zip>60601</zip><matter><lf_matter_id>M-SECRET</lf_matter_id>
    <invoice>
      <invoice_info>
        <inv_id>INV-SECRET-99</inv_id>
        <inv_date>2026-11-30</inv_date>
        <inv_start_date>2026-11-01</inv_start_date>
        <inv_end_date>2026-11-30</inv_end_date>
        <inv_currency>USD</inv_currency>
        <inv_net_total>500.00</inv_net_total>
        <inv_tax_total>0.00</inv_tax_total>
        <inv_total_net_due>500.00</inv_total_net_due>
        <regulatory_statement>SecretMergerDeal disclosure</regulatory_statement>
        <extend_header vendor="lt" name="project">FalconDealSecret</extend_header>
      </invoice_info>
      <fee type="F">
        <line_item_number>1</line_item_number>
        <charge_date>2026-11-15</charge_date>
        <tk_id>TK-1</tk_id>
        <tk_level>PT</tk_level>
        <task_code>L310</task_code>
        <activity_code>A103</activity_code>
        <charge_desc>Review confidential brief.</charge_desc>
        <units>1.0000</units>
        <rate>500.0000</rate>
        <total_amount>500.00</total_amount>
      </fee>
    </invoice>
  </matter></client></firm>
</ledesxmlebilling2.1>`
	redOut, err := Redact([]byte(xmlIn), Options{Salt: "s"})
	if err != nil {
		t.Fatalf("Redact XML: %v", err)
	}
	rs := string(redOut)
	for _, secret := range []string{"INV-SECRET-99", "10001", "60601", "SecretMergerDeal", "FalconDealSecret", "CL-SECRET", "LF-SECRET", "M-SECRET"} {
		if strings.Contains(rs, secret) {
			t.Fatalf("redacted XML leaked %q:\n%s", secret, rs)
		}
	}
}

func TestRedactEdgeCasesNIT650(t *testing.T) {
	nar := RedactNarrative("salt1", "Draft Acme motion (1.6 hrs);review confidential;memo with Jones.")
	if !strings.Contains(nar, "(1.6 hrs);") {
		t.Fatalf("(1.6 hrs) marker corrupted: %q", nar)
	}
	if strings.Contains(nar, "Acme") || strings.Contains(nar, "confidential") || strings.Contains(nar, "Jones") || !strings.Contains(nar, ";") {
		t.Fatalf("a;b internal semicolon leaked or lost delimiter: %q", nar)
	}

	// Verify 48-bit (12 hex chars) maskID and preservation of explicit bad "0.00" INVOICE_TOTAL.
	id := maskID("salt", "invoice_number", "INV", "INV-1")
	if len(strings.TrimPrefix(id, "INV-")) != 12 {
		t.Fatalf("expected 48-bit (12 hex char) maskID, got %q", id)
	}
	badTotIn := "LEDES1998B[]\n" +
		strings.Join(frame.Headers1998B, "|") + "[]\n" +
		"20261130|INV-BAD|CL-1|M-1|0.00|20261101|20261130|Secret Project|1|F|1.0000|0.00|500.00|20261112|L310||A103|TK-1|Draft Secret brief (1.0).|LF-1|500.0000|J. Doe|PT|CM-1[]\n"
	redBad, err := Redact([]byte(badTotIn), Options{Salt: "s"})
	if err != nil {
		t.Fatalf("Redact bad total: %v", err)
	}
	rDoc, err := frame.Parse(redBad, frame.ParseOptions{})
	if err != nil {
		t.Fatalf("re-parse redacted bad total: %v", err)
	}
	if rDoc.Invoices[0].ReportedTotalMinor != 0 || rDoc.Invoices[0].ReportedTotalRaw != "0.00" {
		t.Fatalf("expected explicit bad 0.00 total to be preserved after Redact, got %+v", rDoc.Invoices[0])
	}
}

func TestRedactParenthesizedNumbersMultilineExtendHeadersAndRandomSalt(t *testing.T) {
	nar := RedactNarrative("salt-x", "Call (412)555-0199 re SSN (123456789) and (1)whistleblower-Jane-Doe.\n(1.5)\nSecretProject")
	for _, secret := range []string{"412", "555-0199", "123456789", "whistleblower", "Jane", "Doe", "SecretProject"} {
		if strings.Contains(nar, secret) {
			t.Fatalf("RedactNarrative leaked %q in %q", secret, nar)
		}
	}
	if !strings.Contains(nar, "\n(1.5)\n") {
		t.Fatalf("expected newline preservation around (1.5), got %q", nar)
	}

	// Empty Salt generates a fresh non-deterministic random salt per Redact call.
	in := "LEDES1998B[]\n" +
		strings.Join(frame.Headers1998B, "|") + "[]\n" +
		"20261130|INV-1|CL-1|M-1|500.00|20261101|20261130|Proj|1|F|1.0000|0.00|500.00|20261112|L310||A103|TK-1|Draft Secret brief (1.0).|LF-1|500.0000|J. Doe|PT|CM-1[]\n"
	r1, err := Redact([]byte(in), Options{})
	if err != nil {
		t.Fatalf("Redact random salt 1: %v", err)
	}
	r2, err := Redact([]byte(in), Options{})
	if err != nil {
		t.Fatalf("Redact random salt 2: %v", err)
	}
	if string(r1) == string(r2) {
		t.Fatalf("expected empty Salt to use unique per-run random salt")
	}

	// ExtendHeader Vendor/App/Name/Value must all be masked.
	doc := &frame.Document{
		Dialect: frame.DialectXML21,
		Invoices: []frame.Invoice{{
			InvoiceNumber: "INV-1",
			ExtendHeaders: []frame.ExtendHeader{{
				Vendor: "SecretVendor", App: "SecretApp", Name: "SecretKey", Value: "SecretVal",
			}},
		}},
	}
	rd := RedactDocument(doc, Options{Salt: "fixed"})
	eh := rd.Invoices[0].ExtendHeaders[0]
	for _, s := range []string{"SecretVendor", "SecretApp", "SecretKey", "SecretVal"} {
		if strings.Contains(eh.Vendor+eh.App+eh.Name+eh.Value, s) {
			t.Fatalf("ExtendHeader leaked %q: %+v", s, eh)
		}
	}
}

func TestRedactNarrativeTrailingPunctuationLinear(t *testing.T) {
	// 256 KiB single punctuation run must complete in linear time without quadratic allocation.
	input := "word" + strings.Repeat(".,", 128*1024)
	out := RedactNarrative("fixed", input)
	if !strings.HasSuffix(out, ".,") {
		t.Fatalf("expected trailing punctuation preserved, got tail %q", out)
	}
}
