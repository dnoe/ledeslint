package frame

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const sample1998B = "LEDES1998B[]\n" +
	"INVOICE_DATE|INVOICE_NUMBER|CLIENT_ID|LAW_FIRM_MATTER_ID|INVOICE_TOTAL|BILLING_START_DATE|BILLING_END_DATE|INVOICE_DESCRIPTION|LINE_ITEM_NUMBER|EXP/FEE/INV_ADJ_TYPE|LINE_ITEM_NUMBER_OF_UNITS|LINE_ITEM_ADJUSTMENT_AMOUNT|LINE_ITEM_TOTAL|LINE_ITEM_DATE|LINE_ITEM_TASK_CODE|LINE_ITEM_EXPENSE_CODE|LINE_ITEM_ACTIVITY_CODE|TIMEKEEPER_ID|LINE_ITEM_DESCRIPTION|LAW_FIRM_ID|LINE_ITEM_UNIT_COST|TIMEKEEPER_NAME|TIMEKEEPER_CLASSIFICATION|CLIENT_MATTER_ID[]\n" +
	"20261130|INV-2026-8841|ACME-01|M-0419|1320.00|20261101|20261130|Nov Legal Services|1|F|2.4000|0.00|1320.00|20261112|L310||A103|TK-104|Draft interrogatory responses (1.6); confer with client re hold (0.8).|94-3182910|550.0000|J. Vance|PT|CLM-992814[]\n"

func TestDecimalAndBigIntMath(t *testing.T) {
	u, err := ParseScaledE4("2.4000")
	if err != nil || u != 24000 {
		t.Fatalf("ParseScaledE4(2.4000) = %d, %v", u, err)
	}
	if got := FormatScaledE4(u); got != "2.4000" {
		t.Fatalf("FormatScaledE4 = %q", got)
	}
	r, err := ParseScaledE4("550.0000")
	if err != nil || r != 5500000 {
		t.Fatalf("ParseScaledE4(550.0000) = %d, %v", r, err)
	}
	tot := CalcLineTotalMinor(u, r, 0, 2, RoundingHalfUp)
	if tot != 132000 {
		t.Fatalf("CalcLineTotalMinor = %d, want 132000", tot)
	}
	if got := FormatMinor(tot, 2); got != "1320.00" {
		t.Fatalf("FormatMinor = %q", got)
	}

	// Half-up vs Half-even tie breaking: 0.005 -> 0.01 (half_up) vs 0.00 (half_even)
	// units = 0.1000 (1000), rate = 0.0500 (500) => 0.005 USD => 0.5 cents
	hu := CalcLineTotalMinor(1000, 500, 0, 2, RoundingHalfUp)
	he := CalcLineTotalMinor(1000, 500, 0, 2, RoundingHalfEven)
	if hu != 1 || he != 0 {
		t.Fatalf("tie breaking failed: half_up=%d half_even=%d (want 1, 0)", hu, he)
	}
	// 0.3000 * 0.0500 = 0.015 => 1.5 cents => half_even rounds to 2 (even)
	he2 := CalcLineTotalMinor(3000, 500, 0, 2, RoundingHalfEven)
	if he2 != 2 {
		t.Fatalf("half_even(1.5 cents) = %d, want 2", he2)
	}

	// BigInt overflow-safe path: 1,000,000.0000 units * 200.0000 rate = 200,000,000.00 USD = 20,000,000,000 cents
	bigU, _ := ParseScaledE4("1000000.0000")
	bigR, _ := ParseScaledE4("200.0000")
	bigTot := CalcLineTotalMinor(bigU, bigR, 0, 2, RoundingHalfUp)
	if bigTot != 20_000_000_000 {
		t.Fatalf("bigTot = %d, want 20000000000", bigTot)
	}

	// ISO 4217 minor scales
	if CurrencyMinorScale("JPY") != 0 || CurrencyMinorScale("KWD") != 3 || CurrencyMinorScale("EUR") != 2 {
		t.Fatalf("unexpected CurrencyMinorScale")
	}
	jpyTot := CalcLineTotalMinor(25000, 10000000, 0, 0, RoundingHalfUp) // 2.5 * 1000 JPY = 2500
	if jpyTot != 2500 {
		t.Fatalf("jpyTot = %d, want 2500", jpyTot)
	}
}

func TestParse1998BAndBOMAndMojibake(t *testing.T) {
	// With UTF-8 BOM and Windows-1252 smart quote 0x92 and em-dash 0x97
	dirty := append([]byte{0xEF, 0xBB, 0xBF}, []byte(strings.ReplaceAll(sample1998B, "Nov Legal Services", "Nov\x97Client\x92s Services"))...)

	docStrict, err := Parse(dirty, ParseOptions{RepairMojibake: false})
	if err != nil {
		t.Fatalf("Parse strict: %v", err)
	}
	if !docStrict.HadBOM || !docStrict.HadMojibake {
		t.Fatalf("expected HadBOM and HadMojibake true")
	}
	foundEnc := false
	for _, d := range docStrict.Diagnostics {
		if d.Code == "ERR_NON_ASCII_ENCODING" {
			foundEnc = true
		}
	}
	if !foundEnc {
		t.Fatalf("expected ERR_NON_ASCII_ENCODING diagnostic, got %+v", docStrict.Diagnostics)
	}

	docRepaired, err := Parse(dirty, ParseOptions{RepairMojibake: true})
	if err != nil {
		t.Fatalf("Parse repaired: %v", err)
	}
	if len(docRepaired.Diagnostics) != 0 {
		t.Fatalf("expected 0 diagnostics after mojibake repair, got %+v", docRepaired.Diagnostics)
	}
	if got := docRepaired.Invoices[0].Description; got != "Nov--Client's Services" {
		t.Fatalf("repaired description = %q, want %q", got, "Nov--Client's Services")
	}
}

func TestUnescapedPipeHeuristic(t *testing.T) {
	dirty := strings.Replace(sample1998B, "Draft interrogatory responses (1.6); confer with client re hold (0.8).", "Draft brief | review exhibit A | confer with client", 1)

	docStrict, err := Parse([]byte(dirty), ParseOptions{RepairPipes: false})
	if err != nil {
		t.Fatalf("Parse strict pipe: %v", err)
	}
	foundPipe := false
	for _, d := range docStrict.Diagnostics {
		if d.Code == "ERR_UNESCAPED_PIPE_IN_DESCRIPTION" && d.Column > 0 {
			foundPipe = true
		}
	}
	if !foundPipe {
		t.Fatalf("expected ERR_UNESCAPED_PIPE_IN_DESCRIPTION with column offset, got %+v", docStrict.Diagnostics)
	}

	docRepaired, err := Parse([]byte(dirty), ParseOptions{RepairPipes: true})
	if err != nil {
		t.Fatalf("Parse repaired pipe: %v", err)
	}
	if len(docRepaired.Diagnostics) != 0 {
		t.Fatalf("expected 0 diagnostics after pipe repair, got %+v", docRepaired.Diagnostics)
	}
	li := docRepaired.Invoices[0].LineItems[0]
	if li.Description != "Draft brief review exhibit A confer with client" {
		t.Fatalf("repaired desc = %q", li.Description)
	}
	if li.RateE4 != 5500000 || li.TimekeeperClass != "PT" {
		t.Fatalf("anchored trailing columns shifted: rate=%d class=%q", li.RateE4, li.TimekeeperClass)
	}
}

func TestXMLFirewallAndStreamingParse(t *testing.T) {
	dtdBomb := []byte(`<?xml version="1.0"?><!DOCTYPE lolz [<!ENTITY lol "lol">]><ledesxm></ledesxm>`)
	_, err := Parse(dtdBomb, ParseOptions{})
	if !errors.Is(err, ErrXMLDTDProhibited) {
		t.Fatalf("expected ErrXMLDTDProhibited, got %v", err)
	}

	deep := strings.Repeat("<a>", 20) + strings.Repeat("</a>", 20)
	_, err = Parse([]byte(`<?xml version="1.0"?><ledesxm xmlns="http://www.ledes.org/ledesxml2.1">`+deep+`</ledesxm>`), ParseOptions{})
	if !errors.Is(err, ErrXMLDepthExceeded) {
		t.Fatalf("expected ErrXMLDepthExceeded, got %v", err)
	}

	xml21 := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<ledesxm xmlns="http://www.ledes.org/ledesxml2.1" version="2.1">
  <firm>
    <lf_id>94-3182910</lf_id>
    <lf_name>Vance LLP</lf_name>
    <client>
      <cl_id>ACME-EU</cl_id>
      <matter>
        <lf_matter_id>M-2026-1</lf_matter_id>
        <invoice>
          <invoice_info>
            <inv_id>INV-XML-1</inv_id>
            <inv_date>2026-11-30</inv_date>
            <inv_start_date>2026-11-01</inv_start_date>
            <inv_end_date>2026-11-30</inv_end_date>
            <inv_currency>EUR</inv_currency>
            <inv_total_net_due>1200.00</inv_total_net_due>
            <regulatory_statement>Reverse Charge EU VAT Art. 196</regulatory_statement>
            <extend_header vendor="legaltracker" name="matter_phase">discovery</extend_header>
          </invoice_info>
          <fee type="F">
            <line_item_number>1</line_item_number>
            <charge_date>2026-11-15</charge_date>
            <tk_id>TK-1</tk_id>
            <tk_name>A. Counsel</tk_name>
            <tk_level>PT</tk_level>
            <task_code>L310</task_code>
            <activity_code>A103</activity_code>
            <charge_desc>Draft European discovery memorandum and review exhibits.</charge_desc>
            <units>2.0000</units>
            <rate>500.0000</rate>
            <total_amount>1000.00</total_amount>
            <tax>
              <tx_rate>0.200000</tx_rate>
              <tx_amt>200.00</tx_amt>
              <tx_type>VAT</tx_type>
            </tax>
          </fee>
        </invoice>
      </matter>
    </client>
  </firm>
</ledesxm>`)

	doc, err := Parse(xml21, ParseOptions{})
	if err != nil {
		t.Fatalf("Parse XML 2.1: %v", err)
	}
	if doc.Dialect != DialectXML21 {
		t.Fatalf("Dialect = %s, want %s", doc.Dialect, DialectXML21)
	}
	inv := doc.Invoices[0]
	if inv.Currency != "EUR" || inv.ReportedTotalMinor != 120000 || inv.ComputedTaxMinor != 20000 {
		t.Fatalf("unexpected XML invoice totals: %+v", inv)
	}
	if len(inv.RegulatoryStatements) != 1 || len(inv.ExtendHeaders) != 1 {
		t.Fatalf("expected regulatory_statement and extend_header")
	}
}

func FuzzParseLEDES(f *testing.F) {
	f.Add([]byte(sample1998B))
	f.Add([]byte(`<?xml version="1.0"?><ledesxm><firm><client><matter><invoice><invoice_info><inv_id>1</inv_id></invoice_info></invoice></matter></client></firm></ledesxm>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 256*1024 {
			return
		}
		doc, err := Parse(data, ParseOptions{RepairMojibake: true, RepairPipes: true})
		if err == nil && doc != nil && len(doc.Invoices) > 0 {
			_, _ = Format(doc, doc.Dialect)
		}
	})
}

func TestScanXMLFirewallZeroAllocAndLimits(t *testing.T) {
	bigValid := []byte(`<?xml version="1.0"?><ledesxm>` + strings.Repeat("<fee><charge_desc>ok</charge_desc></fee>", 500) + `</ledesxm>`)
	allocs := testing.AllocsPerRun(50, func() {
		if err := ScanXMLFirewall(bigValid); err != nil {
			t.Fatalf("unexpected firewall err: %v", err)
		}
	})
	if allocs != 0 {
		t.Fatalf("ScanXMLFirewall allocated %v times, want 0", allocs)
	}

	for _, payload := range [][]byte{
		[]byte(`<?xml version="1.0"?><!doctype foo><ledesxm/>`),
		[]byte(`<ledesxm><!EnTiTy x "y"></ledesxm>`),
		[]byte(`<ledesxm><!entity`),
	} {
		if err := ScanXMLFirewall(payload); !errors.Is(err, ErrXMLDTDProhibited) {
			t.Fatalf("ScanXMLFirewall(%q) = %v, want ErrXMLDTDProhibited", payload, err)
		}
	}

	// Compact <fee/> bomb exceeding custom MaxLineItems and default MaxInvoices.
	xmlBomb := []byte(`<?xml version="1.0"?><ledesxm xmlns="http://www.ledes.org/ledesxml2.1"><firm><client><matter><invoice><invoice_info><inv_id>1</inv_id></invoice_info>` +
		strings.Repeat("<fee/>", 5001) +
		`</invoice></matter></client></firm></ledesxm>`)
	if _, err := Parse(xmlBomb, ParseOptions{MaxLineItems: 5000}); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge for >5000 XML line items, got %v", err)
	}

	// Compact <invoice/> bomb exceeding MaxInvoices.
	var invXML strings.Builder
	invXML.WriteString(`<?xml version="1.0"?><ledesxm xmlns="http://www.ledes.org/ledesxml2.1"><firm><client><matter>`)
	for i := 0; i < MaxInvoices+1; i++ {
		invXML.WriteString(`<invoice><invoice_info><inv_id>I</inv_id></invoice_info></invoice>`)
	}
	invXML.WriteString(`</matter></client></firm></ledesxm>`)
	if _, err := Parse([]byte(invXML.String()), ParseOptions{}); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge for >MaxInvoices XML, got %v", err)
	}

	// Pipe line-item cap via MaxLineItems override.
	lines := strings.Split(strings.TrimSpace(sample1998B), "\n")
	pipeHeader := lines[0] + "\n" + lines[1] + "\n"
	pipeBomb := pipeHeader + strings.Repeat(lines[2]+"\n", 12)
	if _, err := Parse([]byte(pipeBomb), ParseOptions{MaxLineItems: 10}); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge for >10 pipe rows, got %v", err)
	}
}

func TestInvalidDecimalsEmitDiagnosticsAndHeaderRedacted(t *testing.T) {
	// Malformed XML decimals must emit ERR_INVALID_DECIMAL (never silently zero to valid $0.00).
	badXML := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<ledesxm xmlns="http://www.ledes.org/ledesxml2.1" version="2.1">
  <firm><lf_id>1</lf_id><client><cl_id>1</cl_id><matter><lf_matter_id>1</lf_matter_id>
    <invoice>
      <invoice_info>
        <inv_id>INV-BAD-DEC</inv_id>
        <inv_currency>USD</inv_currency>
        <inv_net_total>$1,000.00</inv_net_total>
        <inv_tax_total>100,00</inv_tax_total>
        <inv_total_net_due>$1,100.00</inv_total_net_due>
      </invoice_info>
      <fee type="F">
        <line_item_number>1</line_item_number>
        <units>1,000.00</units>
        <rate>$500.00</rate>
        <adjustment_amount>bad</adjustment_amount>
        <total_amount>$1,000.00</total_amount>
        <tax>
          <tx_rate>20%</tx_rate>
          <tx_amt>$100.00</tx_amt>
        </tax>
      </fee>
    </invoice>
  </matter></client></firm>
</ledesxm>`)
	doc, err := Parse(badXML, ParseOptions{})
	if err != nil {
		t.Fatalf("Parse badXML: %v", err)
	}
	errFields := make(map[string]bool)
	for _, d := range doc.Diagnostics {
		if d.Code == "ERR_INVALID_DECIMAL" {
			errFields[d.Field] = true
		}
	}
	for _, want := range []string{"inv_net_total", "inv_tax_total", "inv_total_net_due", "units", "rate", "adjustment_amount", "total_amount", "tx_rate", "tx_amt"} {
		if !errFields[want] {
			t.Fatalf("missing ERR_INVALID_DECIMAL for XML field %q; got fields=%v", want, errFields)
		}
	}

	// Malformed 98BI pipe tax/net decimals must also emit ERR_INVALID_DECIMAL.
	bad98BI := "LEDES98BI[]\n" +
		strings.Join(Headers98BI, "|") + "[]\n" +
		"20261130|INV-1|C1|M1|1200.00|20261101|20261130|desc|1|F|2.0000|0.00|1000.00|20261112|L310||A103|TK1|work|LF1|500.0000|Name|PT|CM1|PO1|TAX1|Matter|$200.00|$1,000.00|USD|L|F|O|Firm|A1||City|ST|12345|US|Client|A1||City|ST|12345|US|20%|$200.00|VAT|200.00[]\n"
	pdoc, err := Parse([]byte(bad98BI), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse bad98BI: %v", err)
	}
	pFields := make(map[string]bool)
	for _, d := range pdoc.Diagnostics {
		if d.Code == "ERR_INVALID_DECIMAL" {
			pFields[d.Field] = true
		}
	}
	for _, want := range []string{"INVOICE_NET_TOTAL", "INVOICE_TAX_TOTAL", "LINE_ITEM_TAX_RATE", "LINE_ITEM_TAX_TOTAL"} {
		if !pFields[want] {
			t.Fatalf("missing ERR_INVALID_DECIMAL for pipe field %q; got fields=%v", want, pFields)
		}
	}

	// ErrMalformedHeader must not echo raw line-1 content.
	secretLine1 := "SECRET_BEARER_TOKEN_XYZ\nheader[]\n"
	_, herr := ParsePipeDocument([]byte(secretLine1), Dialect1998B, ParseOptions{})
	if !errors.Is(herr, ErrMalformedHeader) {
		t.Fatalf("expected ErrMalformedHeader, got %v", herr)
	}
	if strings.Contains(herr.Error(), "SECRET_BEARER_TOKEN_XYZ") {
		t.Fatalf("ErrMalformedHeader leaked raw line-1 text: %v", herr)
	}
}

func Test98BIV2TaxInclusiveMathAndCol52(t *testing.T) {
	hdr := strings.Join(Headers98BIV2, "|") + "[]"
	if Headers98BIV2[51] != "INVOICE_TAX_CURRENCY" {
		t.Fatalf("Headers98BIV2[51] = %q, want INVOICE_TAX_CURRENCY", Headers98BIV2[51])
	}
	raw := "LEDES98BI V2[]\n" + hdr + "\n" +
		"20261130|INV-PLN-1|CL-1|M-1|720.00|20261101|20261130|EU Services|1|F|2.0000|0.00|720.00|20261115|L310||A103|TK-1|Draft discovery memorandum and review exhibits.|LF-1|300.0000|J. Vance|PT|CLM-1|PO-1|TX-1|Matter|120.00|600.00|EUR|Vance|Jane|O|Firm|A1||City|ST|00-001|PL|Client|A1||City|ST|1040|BE|0.200000|120.00|VAT|120.00|PLN[]\n"

	doc, err := Parse([]byte(raw), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse 98BI V2: %v", err)
	}
	if len(doc.Diagnostics) != 0 {
		t.Fatalf("expected 0 diagnostics, got %+v", doc.Diagnostics)
	}
	inv := doc.Invoices[0]
	if inv.InvoiceTaxCurrency != "PLN" || inv.ComputedNetMinor != 60000 || inv.ComputedTaxMinor != 12000 || inv.ReportedTotalMinor != 72000 {
		t.Fatalf("unexpected 98BI V2 invoice: %+v", inv)
	}
	if inv.LineItems[0].ComputedTotalMinor != 72000 || !inv.LineItems[0].TaxInclusive {
		t.Fatalf("unexpected 98BI V2 line item: %+v", inv.LineItems[0])
	}
	if diags := ValidateMath(doc, RoundingHalfUp); len(diags) != 0 {
		t.Fatalf("expected 0 ValidateMath diagnostics, got %+v", diags)
	}

	// Convert 1998B/XML -> 98BI V2 adds tax into tax-inclusive LINE_ITEM_TOTAL and defaults col 52 to currency.
	xmlDoc, err := Parse([]byte(`<?xml version="1.0"?><ledesxmlebilling2.1 xmlns="http://www.ledes.org/ledes21.xsd" version="2.1"><firm><lf_id>LF-1</lf_id><client><cl_id>CL-1</cl_id><matter><lf_matter_id>M-1</lf_matter_id><invoice><invoice_info><inv_id>INV-1</inv_id><inv_date>2026-11-30</inv_date><inv_start_date>2026-11-01</inv_start_date><inv_end_date>2026-11-30</inv_end_date><inv_currency>EUR</inv_currency><inv_net_total>1000.00</inv_net_total><inv_tax_total>200.00</inv_tax_total><inv_total_net_due>1200.00</inv_total_net_due></invoice_info><fee type="F"><line_item_number>1</line_item_number><charge_date>2026-11-15</charge_date><tk_id>TK-1</tk_id><tk_level>PT</tk_level><task_code>L310</task_code><activity_code>A103</activity_code><charge_desc>Draft motion.</charge_desc><units>2.0000</units><rate>500.0000</rate><total_amount>1000.00</total_amount><tax><tx_rate>0.200000</tx_rate><tx_amt>200.00</tx_amt><tx_type>VAT</tx_type></tax></fee></invoice></matter></client></firm></ledesxmlebilling2.1>`), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse XML: %v", err)
	}
	pipeBytes, err := Format(xmlDoc, Dialect98BIV2)
	if err != nil {
		t.Fatalf("Format 98BI V2: %v", err)
	}
	reparsed, err := Parse(pipeBytes, ParseOptions{})
	if err != nil {
		t.Fatalf("Re-parse 98BI V2: %v", err)
	}
	if diags := ValidateMath(reparsed, RoundingHalfUp); len(diags) != 0 {
		t.Fatalf("converted 98BI V2 ValidateMath failed: %+v\n%s", diags, string(pipeBytes))
	}
	if reparsed.Invoices[0].InvoiceTaxCurrency != "EUR" || reparsed.Invoices[0].LineItems[0].ReportedTotalMinor != 120000 {
		t.Fatalf("converted 98BI V2 mismatch: %+v", reparsed.Invoices[0])
	}
}

func TestXML21RootOrderMultiTaxInvAdjAndSanitize(t *testing.T) {
	// Pipe/newline injection via XML -> 1998B must be sanitized across every column including dates.
	xmlInj := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<ledesxmlebilling2.1 xmlns="http://www.ledes.org/ledes21.xsd" version="2.1">
  <firm><lf_id>LF-1</lf_id><client><cl_id>CL-1</cl_id><matter><lf_matter_id>M-1</lf_matter_id>
    <invoice>
      <invoice_info>
        <inv_id>INV-INJ</inv_id>
        <inv_date>20261130|FAKE[]
</inv_date>
        <inv_start_date>2026-11-01</inv_start_date>
        <inv_end_date>2026-11-30</inv_end_date>
        <inv_currency>USD</inv_currency>
        <inv_total_net_due>500.00</inv_total_net_due>
      </invoice_info>
      <fee type="F">
        <line_item_number>1</line_item_number>
        <charge_date>2026-11-15</charge_date>
        <tk_id>TK-1</tk_id>
        <tk_level>PT</tk_level>
        <task_code>L310</task_code>
        <activity_code>A103</activity_code>
        <charge_desc>Work</charge_desc>
        <units>1.0000</units>
        <rate>500.0000</rate>
        <total_amount>500.00</total_amount>
      </fee>
    </invoice>
  </matter></client></firm>
</ledesxmlebilling2.1>`)
	doc, err := Parse(xmlInj, ParseOptions{})
	if err != nil {
		t.Fatalf("Parse xmlInj: %v", err)
	}
	out, err := Format(doc, Dialect1998B)
	if err != nil {
		t.Fatalf("Format 1998B: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 3 {
		t.Fatalf("pipe/newline injection created extra rows (%d):\n%s", len(lines), string(out))
	}
	if strings.Contains(lines[2], "FAKE[]") || strings.Count(lines[2], "|") != 23 {
		t.Fatalf("unsanitized pipe/bracket in 1998B row:\n%s", lines[2])
	}

	// HTML with LEDES in title must return ErrUnknownDialect.
	if _, err := DetectDialect([]byte(`<html><title>LEDES Guide</title></html>`)); !errors.Is(err, ErrUnknownDialect) {
		t.Fatalf("expected ErrUnknownDialect for HTML, got %v", err)
	}

	// Overflow check on CalcLineTotalMinorChecked & CalcTaxMinorChecked
	if _, ok := CalcLineTotalMinorChecked(999999999999999999, 999999999999999999, 0, 2, RoundingHalfUp); ok {
		t.Fatalf("expected CalcLineTotalMinorChecked overflow")
	}
	if _, ok := CalcTaxMinorChecked(9000000000000000000, 2000000, RoundingHalfUp); ok {
		t.Fatalf("expected CalcTaxMinorChecked overflow")
	}
	if _, ok := AddInt64Checked(9223372036854775807, 1); ok {
		t.Fatalf("expected AddInt64Checked overflow")
	}
	// Long raw numeric input should be truncated in error message.
	_, perr := ParseScaledE4("SECRET_CONFIDENTIAL_NARRATIVE_TEXT_SHOULD_NOT_LEAK")
	if perr == nil || strings.Contains(perr.Error(), "SHOULD_NOT_LEAK") {
		t.Fatalf("ParseScaledE4 leaked long input: %v", perr)
	}
}

func TestFormatRejectsEmptyAndPreservesRoundTripBounds(t *testing.T) {
	allDialects := []Dialect{Dialect1998B, Dialect98BI, Dialect98BIV2, DialectXML20, DialectXML21}
	pipeDialects := []Dialect{Dialect1998B, Dialect98BI, Dialect98BIV2}

	// 1. Document with zero invoices must fail with ErrTruncatedRow across all dialects.
	emptyDoc := &Document{Dialect: Dialect1998B}
	for _, target := range allDialects {
		if out, err := Format(emptyDoc, target); !errors.Is(err, ErrTruncatedRow) {
			t.Fatalf("Format(emptyDoc, %s): got (%q, %v), want ErrTruncatedRow", target, string(out), err)
		}
	}

	// 2. Pipe document with header + truncated row (0 parsed invoices, >=1 diagnostic) must fail Format with ErrTruncatedRow.
	hdrOnlyWithTruncRow := "LEDES1998B[]\n" + strings.Join(Headers1998B, "|") + "[]\ntruncated_without_brackets\n"
	parsedTrunc, err := Parse([]byte(hdrOnlyWithTruncRow), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse(hdrOnlyWithTruncRow): %v", err)
	}
	if len(parsedTrunc.Invoices) != 0 || len(parsedTrunc.Diagnostics) == 0 {
		t.Fatalf("expected 0 invoices + diagnostics, got %d invoices, %d diags", len(parsedTrunc.Invoices), len(parsedTrunc.Diagnostics))
	}
	for _, target := range allDialects {
		if out, ferr := Format(parsedTrunc, target); !errors.Is(ferr, ErrTruncatedRow) {
			t.Fatalf("Format(parsedTrunc, %s): got (%q, %v), want ErrTruncatedRow", target, string(out), ferr)
		}
	}

	// 3. XML invoice with 0 line items: formats/re-parses in XML dialects, rejects pipe dialects with ErrTruncatedRow.
	xmlZeroLines := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<ledesxmlebilling2.1 xmlns="http://www.ledes.org/ledes21.xsd" version="2.1">
  <firm><lf_id>LF-1</lf_id><client><cl_id>CL-1</cl_id><matter><lf_matter_id>M-1</lf_matter_id>
    <invoice>
      <invoice_info>
        <inv_id>INV-ZERO</inv_id>
        <inv_date>2026-11-30</inv_date>
        <inv_total_net_due>0.00</inv_total_net_due>
      </invoice_info>
    </invoice>
  </matter></client></firm>
</ledesxmlebilling2.1>`)
	zeroLineDoc, err := Parse(xmlZeroLines, ParseOptions{})
	if err != nil {
		t.Fatalf("Parse(xmlZeroLines): %v", err)
	}
	for _, target := range pipeDialects {
		if out, ferr := Format(zeroLineDoc, target); !errors.Is(ferr, ErrTruncatedRow) {
			t.Fatalf("Format(zeroLineDoc, %s): got (%q, %v), want ErrTruncatedRow", target, string(out), ferr)
		}
	}
	for _, target := range []Dialect{DialectXML20, DialectXML21} {
		outXML, ferr := Format(zeroLineDoc, target)
		if ferr != nil {
			t.Fatalf("Format(zeroLineDoc, %s): %v", target, ferr)
		}
		if reDoc, rerr := Parse(outXML, ParseOptions{}); rerr != nil || len(reDoc.Invoices) != 1 {
			t.Fatalf("re-parse(zeroLineDoc, %s) failed: doc=%v err=%v", target, reDoc, rerr)
		}
	}

	// 4. FormatPipeDocument strips NUL bytes and nested "[[]]" so formatted output always re-parses cleanly.
	pipeSanDoc := &Document{
		Dialect: Dialect1998B,
		Invoices: []Invoice{{
			InvoiceNumber:      "INV\x00-[[]]-1",
			InvoiceDate:        "2026-11-30",
			BillingStartDate:   "2026-11-01",
			BillingEndDate:     "2026-11-30",
			Currency:           "USD",
			MinorScale:         2,
			ClientID:           "CL-1",
			LawFirmID:          "LF-1",
			LawFirmMatterID:    "M-1",
			ReportedTotalMinor: 50000,
			ComputedNetMinor:   50000,
			LineItems: []LineItem{{
				LineNumber:         1,
				Type:               "F",
				Date:               "2026-11-15",
				UnitsE4:            10000,
				RateE4:             5000000,
				ReportedTotalMinor: 50000,
				ComputedTotalMinor: 50000,
				TimekeeperID:       "TK-1",
				TimekeeperClass:    "PT",
				TaskCode:           "L310",
				ActivityCode:       "A103",
				Description:        "Work\x00 [[]] done",
			}},
		}},
	}
	sanOut, err := Format(pipeSanDoc, Dialect1998B)
	if err != nil {
		t.Fatalf("Format(pipeSanDoc): %v", err)
	}
	if bytes.IndexByte(sanOut, 0) >= 0 {
		t.Fatalf("FormatPipeDocument left NUL byte in output")
	}
	if reSan, rerr := Parse(sanOut, ParseOptions{}); rerr != nil || len(reSan.Invoices) != 1 || strings.Contains(reSan.Invoices[0].LineItems[0].Description, "[]") {
		t.Fatalf("re-parse sanitized pipe failed: err=%v out=%q", rerr, string(sanOut))
	}

	// 5. FormatXMLDocument guards oversized attributes/text and falls back to child elements for oversized extend_header attributes.
	oversizedTypeDoc := &Document{
		Dialect: DialectXML21,
		Invoices: []Invoice{{
			InvoiceNumber:      "INV-BIG-ATTR",
			InvoiceDate:        "2026-11-30",
			ClientID:           "CL-1",
			LawFirmID:          "LF-1",
			LawFirmMatterID:    "M-1",
			ReportedTotalMinor: 10000,
			ComputedNetMinor:   10000,
			LineItems: []LineItem{{
				LineNumber:         1,
				Type:               strings.Repeat("F", MaxXMLAttrBytes+1),
				Date:               "2026-11-15",
				ReportedTotalMinor: 10000,
				Description:        "Work",
			}},
		}},
	}
	if _, err := Format(oversizedTypeDoc, DialectXML21); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge for oversized li.Type attribute, got %v", err)
	}

	bigExtVal := strings.Repeat("V", MaxXMLAttrBytes+100)
	bigExtDoc := &Document{
		Dialect: DialectXML21,
		Invoices: []Invoice{{
			InvoiceNumber:      "INV-EXT",
			InvoiceDate:        "2026-11-30",
			ClientID:           "CL-1",
			LawFirmID:          "LF-1",
			LawFirmMatterID:    "M-1",
			ReportedTotalMinor: 10000,
			ComputedNetMinor:   10000,
			ExtendHeaders: []ExtendHeader{{
				Vendor:   "ACME",
				App:      "BILLING",
				Sequence: "1",
				Name:     bigExtVal,
				Value:    "ok",
			}},
			LineItems: []LineItem{{
				LineNumber:         1,
				Type:               "F",
				Date:               "2026-11-15",
				ReportedTotalMinor: 10000,
				Description:        "Work",
			}},
		}},
	}
	extOut, err := Format(bigExtDoc, DialectXML21)
	if err != nil {
		t.Fatalf("Format(bigExtDoc): %v", err)
	}
	reExt, err := Parse(extOut, ParseOptions{})
	if err != nil {
		t.Fatalf("re-parse(bigExtDoc) failed: %v", err)
	}
	if len(reExt.Invoices[0].ExtendHeaders) != 1 || reExt.Invoices[0].ExtendHeaders[0].Name != bigExtVal || reExt.Invoices[0].ExtendHeaders[0].Value != "ok" {
		t.Fatalf("extend_header child fallback round-trip mismatch: %+v", reExt.Invoices[0].ExtendHeaders)
	}

	oversizedTextDoc := &Document{
		Dialect: DialectXML21,
		Invoices: []Invoice{{
			InvoiceNumber:      "INV-BIG-TXT",
			InvoiceDate:        "2026-11-30",
			ClientID:           "CL-1",
			LawFirmID:          "LF-1",
			LawFirmMatterID:    "M-1",
			ReportedTotalMinor: 10000,
			ComputedNetMinor:   10000,
			LineItems: []LineItem{{
				LineNumber:         1,
				Type:               "F",
				Date:               "2026-11-15",
				ReportedTotalMinor: 10000,
				// Invalid UTF-8 bytes expand 1->3 bytes (U+FFFD) inside xml.EscapeText
				Description: strings.Repeat("\xff", MaxXMLTokenSize/2),
			}},
		}},
	}
	if _, err := Format(oversizedTextDoc, DialectXML21); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge for U+FFFD-expanded text > MaxXMLTokenSize, got %v", err)
	}
}

func TestDecimalPrecisionCurrencyAndTaxValidation(t *testing.T) {
	// ParseScaledE4 rejects non-zero digits past 4 fractional places, allows trailing zeros.
	if _, err := ParseScaledE4("1.23456"); err == nil {
		t.Fatalf("expected ParseScaledE4 to reject 5th non-zero fractional digit")
	}
	if v, err := ParseScaledE4("1.234500"); err != nil || v != 12345 {
		t.Fatalf("expected ParseScaledE4(1.234500)=12345, got %d err=%v", v, err)
	}

	// 10-decimal tax rate precision: $1,000,000.00 * 0.0887525 = $88,752.50 (8875250 cents)
	r10, err := ParseScaledE10("0.0887525")
	if err != nil || r10 != 887525000 {
		t.Fatalf("ParseScaledE10(0.0887525) = %d err=%v", r10, err)
	}
	taxCents, ok := CalcTaxMinorE10Checked(100_000_000, r10, RoundingHalfUp)
	if !ok || taxCents != 8_875_250 {
		t.Fatalf("CalcTaxMinorE10Checked = %d (%v), want 8875250", taxCents, ok)
	}

	// ISO 4217 currency validation in both pipe and XML.
	badCurPipe := "LEDES98BI V2[]\n" + strings.Join(Headers98BIV2, "|") + "[]\n" +
		"20261130|INV-1|CL-1|M-1|100.00|20261101|20261130|Work|1|F|1.0000|0.00|100.00|20261115|L310||A103|TK-1|Desc.|LF-1|100.0000|N|PT|CM-1||||0.00|100.00|ZZZ||||||||||||||||||0.000000|0.00||0.00|ZZZ[]\n"
	badDoc, err := Parse([]byte(badCurPipe), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse badCurPipe: %v", err)
	}
	curErrs := 0
	for _, d := range badDoc.Diagnostics {
		if d.Code == "ERR_INVALID_CURRENCY" {
			curErrs++
		}
	}
	if curErrs != 2 {
		t.Fatalf("expected 2 ERR_INVALID_CURRENCY diagnostics (INVOICE_CURRENCY + INVOICE_TAX_CURRENCY), got %d: %+v", curErrs, badDoc.Diagnostics)
	}

	// ValidateMath rejects non-zero tax at 0% rate and sub-tax sum mismatches.
	zeroRateTaxDoc := &Document{
		Dialect: Dialect98BIV2,
		Invoices: []Invoice{{
			InvoiceNumber: "INV-ZTAX",
			Currency:      "USD",
			MinorScale:    2,
			LineItems: []LineItem{{
				LineNumber:         1,
				Type:               "F",
				UnitsE4:            10000,
				RateE4:             1000000,
				ReportedTotalMinor: 11000,
				TaxInclusive:       true,
				TaxRateE6:          0,
				TaxTotalMinor:      1000,
			}},
		}},
	}
	diags := ValidateMath(zeroRateTaxDoc, RoundingHalfUp)
	foundZeroRateErr := false
	for _, d := range diags {
		if d.Code == "ERR_LINE_TAX_MISMATCH" {
			foundZeroRateErr = true
		}
	}
	if !foundZeroRateErr {
		t.Fatalf("expected ERR_LINE_TAX_MISMATCH for non-zero tax at 0%% rate, got %+v", diags)
	}
}

func TestXMLFeaturesDiscountAddressesExtendDataCharsetCompoundTaxAnd22(t *testing.T) {
	// Test <discount>, <lf_address>/<cl_address>, <extend_data>, ISO-8859-1 prolog, <tax_on_tax>, header+line tax dedup, and XML 2.2.
	isoXML := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?>\n" +
		"<ledesxmlebilling2.1 xmlns=\"http://www.ledes.org/ledes21.xsd\" version=\"2.1\">\n" +
		"  <firm><lf_id>LF-1</lf_id><lf_address><address_1>100 Main St</address_1><city>Munich</city><state_province>BY</state_province><zip_postal_code>80331</zip_postal_code><country>DE</country></lf_address>\n" +
		"    <client><cl_id>CL-1</cl_id><cl_address><address_1>200 Elm</address_1><city>Toronto</city><state_province>ON</state_province><zip_postal_code>M5V</zip_postal_code><country>CA</country></cl_address>\n" +
		"      <invoice>\n" +
		"        <invoice_info>\n" +
		"          <inv_id>INV-XML-FEAT</inv_id><inv_date>2026-11-30</inv_date><inv_start_date>2026-11-01</inv_start_date><inv_end_date>2026-11-30</inv_end_date>\n" +
		"          <inv_currency>CAD</inv_currency><inv_net_total>900.00</inv_net_total><inv_tax_total>134.78</inv_tax_total><inv_total_net_due>1034.78</inv_total_net_due>\n" +
		"          <extend_header vendor=\"ACME\" app=\"EBILL\" sequence=\"1\"><extend_data><ext_name>matter_ref</ext_name><ext_value>REF-99</ext_value></extend_data></extend_header>\n" +
		"        </invoice_info>\n" +
		"        <tax><tx_amt>134.78</tx_amt></tax>\n" +
		"        <matter><lf_matter_id>M-1</lf_matter_id>\n" +
		"          <fee type=\"F\">\n" +
		"            <line_item_number>1</line_item_number><charge_date>2026-11-15</charge_date><tk_id>TK-1</tk_id><tk_level>PT</tk_level>\n" +
		"            <charge_desc>Review M\xfcller contract.</charge_desc><units>1.0000</units><rate>1000.0000</rate><discount>-100.00</discount><total_amount>900.00</total_amount>\n" +
		"            <tax><tx_rate>0.050000</tx_rate><tx_amt>45.00</tx_amt><tx_type>GST</tx_type></tax>\n" +
		"            <tax><tx_rate>0.095000</tx_rate><tx_amt>89.78</tx_amt><tx_type>QST</tx_type><tax_on_tax>Y</tax_on_tax></tax>\n" +
		"          </fee>\n" +
		"        </matter>\n" +
		"      </invoice></client></firm></ledesxmlebilling2.1>"
	doc, err := Parse([]byte(isoXML), ParseOptions{RepairMojibake: true})
	if err != nil {
		t.Fatalf("Parse isoXML: %v", err)
	}
	inv := doc.Invoices[0]
	if inv.LawFirmState != "BY" || inv.LawFirmPostcode != "80331" || inv.ClientState != "ON" || inv.ClientPostcode != "M5V" {
		t.Fatalf("lf_address/cl_address lost: firm=%+v client=%+v", inv.LawFirmState, inv.ClientState)
	}
	if len(inv.ExtendHeaders) != 1 || inv.ExtendHeaders[0].Name != "matter_ref" || inv.ExtendHeaders[0].Value != "REF-99" {
		t.Fatalf("extend_data lost: %+v", inv.ExtendHeaders)
	}
	if inv.ComputedTaxMinor != 13478 {
		t.Fatalf("expected deduplicated ComputedTaxMinor=13478 (not double-counted), got %d", inv.ComputedTaxMinor)
	}
	if inv.LineItems[0].AdjustmentMinor != -10000 || !strings.Contains(inv.LineItems[0].Description, "Müller") {
		t.Fatalf("<discount> or ISO-8859-1 repair lost: %+v", inv.LineItems[0])
	}
	if diags := ValidateMath(doc, RoundingHalfUp); len(diags) != 0 {
		t.Fatalf("ValidateMath failed on compound QST + <discount>: %+v", diags)
	}

	// XML 2.2 detection & formatting.
	xml22 := `<?xml version="1.0" encoding="UTF-8"?><ledesxm version="2.2"><firm><lf_id>LF-1</lf_id><client><cl_id>CL-1</cl_id><matter><lf_matter_id>M-1</lf_matter_id><invoice><invoice_info><inv_id>I22</inv_id><inv_date>2026-11-30</inv_date><inv_start_date>2026-11-01</inv_start_date><inv_end_date>2026-11-30</inv_end_date><inv_currency>USD</inv_currency><inv_net_total>100.00</inv_net_total><inv_tax_total>0.00</inv_tax_total><inv_total_net_due>100.00</inv_total_net_due></invoice_info><fee type="F"><line_item_number>1</line_item_number><charge_date>2026-11-15</charge_date><tk_id>TK-1</tk_id><tk_level>PT</tk_level><charge_desc>Work.</charge_desc><units>1.0000</units><rate>100.0000</rate><total_amount>100.00</total_amount></fee></invoice></matter></client></firm></ledesxm>`
	d22, err := Parse([]byte(xml22), ParseOptions{})
	if err != nil || d22.Dialect != DialectXML22 {
		t.Fatalf("expected DialectXML22, got dialect=%s err=%v", d22.Dialect, err)
	}
	out22, err := Format(d22, DialectXML22)
	if err != nil || !strings.Contains(string(out22), "<ledesxmlebilling2.2") {
		t.Fatalf("Format DialectXML22 failed: err=%v out=%s", err, string(out22))
	}

	// Fixed-fee XML -> 1998B synthesizes 1.0000 units and rate=base_amount.
	fixedXML := `<?xml version="1.0" encoding="UTF-8"?><ledesxmlebilling2.1 xmlns="http://www.ledes.org/ledes21.xsd" version="2.1"><firm><lf_id>LF-1</lf_id><client><cl_id>CL-1</cl_id><matter><lf_matter_id>M-1</lf_matter_id><invoice><invoice_info><inv_id>I-FIX</inv_id><inv_date>2026-11-30</inv_date><inv_start_date>2026-11-01</inv_start_date><inv_end_date>2026-11-30</inv_end_date><inv_currency>USD</inv_currency><inv_net_total>500.00</inv_net_total><inv_tax_total>0.00</inv_tax_total><inv_total_net_due>500.00</inv_total_net_due></invoice_info><fee type="F"><line_item_number>1</line_item_number><charge_date>2026-11-15</charge_date><charge_type>F</charge_type><tk_id>TK-1</tk_id><tk_level>PT</tk_level><task_code>L110</task_code><activity_code>A101</activity_code><charge_desc>Fixed fee.</charge_desc><base_amount>500.00</base_amount><total_amount>500.00</total_amount></fee></invoice></matter></client></firm></ledesxmlebilling2.1>`
	fixDoc, err := Parse([]byte(fixedXML), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse fixedXML: %v", err)
	}
	pipeFixed, err := Format(fixDoc, Dialect1998B)
	if err != nil {
		t.Fatalf("Format fixedXML -> 1998B: %v", err)
	}
	reFixed, err := Parse(pipeFixed, ParseOptions{})
	if err != nil {
		t.Fatalf("re-parse pipeFixed: %v\n%s", err, string(pipeFixed))
	}
	if diags := ValidateMath(reFixed, RoundingHalfUp); len(diags) != 0 {
		t.Fatalf("fixed-fee 1998B failed ValidateMath: %+v\n%s", diags, string(pipeFixed))
	}

	// Negative rate normalizes to non-negative <rate> in XML.
	negDoc := &Document{
		Dialect: DialectXML21,
		Invoices: []Invoice{{
			InvoiceNumber: "I-NEG", InvoiceDate: "2026-11-30", ClientID: "CL-1", LawFirmID: "LF-1", LawFirmMatterID: "M-1",
			ReportedTotalMinor: -50000, ComputedNetMinor: -50000,
			LineItems: []LineItem{{
				LineNumber: 1, Type: "F", Date: "2026-11-15", TimekeeperID: "TK-1", TimekeeperClass: "PT",
				UnitsE4: 10000, RateE4: -5000000, ReportedTotalMinor: -50000,
			}},
		}},
	}
	negOut, err := Format(negDoc, DialectXML21)
	if err != nil {
		t.Fatalf("Format negDoc: %v", err)
	}
	if !strings.Contains(string(negOut), "<units>-1.0000</units>") || !strings.Contains(string(negOut), "<rate>500.0000</rate>") || !strings.Contains(string(negOut), "<charge_desc>N/A</charge_desc>") {
		t.Fatalf("expected non-negative <rate> and required <charge_desc>, got:\n%s", string(negOut))
	}
}

func TestPipe98BIV2ASCIITranslitMultilineAndStrayPipes(t *testing.T) {
	// Formatting UTF-8 (including ¶, £, Œ) to 98BI V2 must emit clean ASCII that re-parses with 0 diagnostics.
	utf8XML := `<?xml version="1.0" encoding="UTF-8"?><ledesxmlebilling2.1 xmlns="http://www.ledes.org/ledes21.xsd" version="2.1"><firm><lf_id>LF-1</lf_id><lf_name>Müller LLP</lf_name><client><cl_id>CL-1</cl_id><matter><lf_matter_id>M-1</lf_matter_id><invoice><invoice_info><inv_id>I-U8</inv_id><inv_date>2026-11-30</inv_date><inv_start_date>2026-11-01</inv_start_date><inv_end_date>2026-11-30</inv_end_date><inv_currency>GBP</inv_currency><inv_net_total>100.00</inv_net_total><inv_tax_total>0.00</inv_tax_total><inv_total_net_due>100.00</inv_total_net_due></invoice_info><fee type="F"><line_item_number>1</line_item_number><charge_date>2026-11-15</charge_date><tk_id>TK-1</tk_id><tk_level>PT</tk_level><charge_desc>Review ¶ 14 and Œuvres £100.</charge_desc><units>1.0000</units><rate>100.0000</rate><total_amount>100.00</total_amount></fee></invoice></matter></client></firm></ledesxmlebilling2.1>`
	uDoc, err := Parse([]byte(utf8XML), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse utf8XML: %v", err)
	}
	v2Out, err := Format(uDoc, Dialect98BIV2)
	if err != nil {
		t.Fatalf("Format 98BIV2: %v", err)
	}
	reV2, err := Parse(v2Out, ParseOptions{})
	if err != nil {
		t.Fatalf("re-parse 98BIV2: %v", err)
	}
	if len(reV2.Diagnostics) != 0 {
		t.Fatalf("expected 0 diagnostics on 98BIV2 ASCII-transliterated roundtrip, got %+v\n%s", reV2.Diagnostics, string(v2Out))
	}
	desc := reV2.Invoices[0].LineItems[0].Description
	if !strings.Contains(desc, "Para.") || !strings.Contains(desc, "OEuvres") || !strings.Contains(desc, "GBP") {
		t.Fatalf("expected Para./OEuvres/GBP transliteration, got %q", desc)
	}

	// Stray pipe outside col 19 (e.g. in INVOICE_DESCRIPTION col 8) must fail anchoring rather than shifting columns.
	hdr := strings.Join(Headers1998B, "|") + "[]"
	badCol8 := "LEDES1998B[]\n" + hdr + "\n" +
		"20261130|INV-1|CL-1|M-1|100.00|20261101|20261130|Inv|Desc|1|F|1.0000|0.00|100.00|20261115|L310||A103|TK-1|Clean desc|LF-1|100.0000|N|PT|CM-1[]\n"
	col8Doc, err := Parse([]byte(badCol8), ParseOptions{RepairPipes: true})
	if err != nil {
		t.Fatalf("Parse badCol8: %v", err)
	}
	if len(col8Doc.Invoices) != 0 || len(col8Doc.Diagnostics) == 0 || col8Doc.Diagnostics[0].Code != "ERR_ROW_TOO_MANY_COLUMNS" {
		t.Fatalf("expected ERR_ROW_TOO_MANY_COLUMNS for stray pipe in col 8, got invoices=%d diags=%+v", len(col8Doc.Invoices), col8Doc.Diagnostics)
	}
}

func TestIsBlockBilledSharedDetector(t *testing.T) {
	// Semicolon inside parens/entities should NOT trigger block billing.
	if IsBlockBilled("Draft brief under (15 U.S.C. § 78j; 17 C.F.R. § 240.10b-5) and M&amp;A schedule.", 20000) {
		t.Fatalf("false positive on semicolon inside parens/HTML entity")
	}
	// Bracketed and minute sub-allocations that sum to unitsE4 should pass.
	if IsBlockBilled("Draft motion [1.5 hrs]; confer with client (30 mins).", 20000) {
		t.Fatalf("false positive on [1.5 hrs] + (30 mins) = 2.0h")
	}
	// Section numbers exceeding unitsE4 should NOT count as valid sub-allocations.
	if !IsBlockBilled("Review Section (4.2); draft amendment to Section (7.1).", 15000) {
		t.Fatalf("expected block-billing detection on statutory section numbers")
	}
}

func TestHardeningScalePanicsAndDoS(t *testing.T) {
	// 1. FormatDecimalScaled must never panic, wrap, or spin on extreme scales.
	for _, sc := range []int{-5, 0, 2, 18, 19, 64, 1 << 30} {
		got := FormatDecimalScaled(12345, sc)
		if got == "" {
			t.Fatalf("FormatDecimalScaled(12345, %d) returned empty string", sc)
		}
	}

	// 2. Reordered pipe header with LINE_ITEM_DESCRIPTION in the last column + extra '|' must not panic.
	reordered := append([]string(nil), Headers1998B...)
	reordered[18], reordered[23] = reordered[23], reordered[18]
	pipe := "LEDES1998B[]\n" + strings.Join(reordered, "|") + "[]\n" +
		strings.Repeat("x|", 26) + "tail[]\n"
	doc, err := Parse([]byte(pipe), ParseOptions{})
	if err != nil {
		t.Fatalf("unexpected parse error on reordered pipe: %v", err)
	}
	hasMalformed := false
	hasTooMany := false
	for _, d := range doc.Diagnostics {
		if d.Code == "ERR_MALFORMED_HEADER" {
			hasMalformed = true
		}
		if d.Code == "ERR_ROW_TOO_MANY_COLUMNS" {
			hasTooMany = true
		}
	}
	if !hasMalformed || !hasTooMany {
		t.Fatalf("expected ERR_MALFORMED_HEADER and ERR_ROW_TOO_MANY_COLUMNS, got %+v", doc.Diagnostics)
	}

	// 3. 256 KiB nested "[[" + "]]" description in FormatPipeDocument runs in O(N).
	nested := strings.Repeat("[", 64*1024) + strings.Repeat("]", 64*1024)
	nestDoc := &Document{
		Dialect: Dialect1998B,
		Invoices: []Invoice{{
			InvoiceNumber:      "INV-NEST",
			InvoiceDate:        "2026-11-30",
			BillingStartDate:   "2026-11-01",
			BillingEndDate:     "2026-11-30",
			Currency:           "USD",
			MinorScale:         2,
			ClientID:           "C1",
			LawFirmID:          "LF1",
			LawFirmMatterID:    "M1",
			ReportedTotalMinor: 10000,
			LineItems: []LineItem{{
				LineNumber:         1,
				Type:               "F",
				Date:               "2026-11-15",
				UnitsE4:            10000,
				RateE4:             1000000,
				ReportedTotalMinor: 10000,
				ComputedTotalMinor: 10000,
				Description:        nested,
			}},
		}},
	}
	if out, err := Format(nestDoc, Dialect1998B); err != nil || bytes.Contains(out, []byte("[][]")) {
		t.Fatalf("Format nested brackets failed: err=%v len=%d", err, len(out))
	}

	// 4. Adversarial XML <tax/> flood fails fast with ErrPayloadTooLarge.
	var xmlBuf strings.Builder
	xmlBuf.WriteString(`<?xml version="1.0"?><ledesxmlebilling2.1 xmlns="http://www.ledes.org/ledes21.xsd" version="2.1"><firm><lf_id>LF1</lf_id><client><cl_id>CL1</cl_id><invoice><invoice_info><inv_id>INV1</inv_id><inv_date>2026-11-30</inv_date><inv_start_date>2026-11-01</inv_start_date><inv_end_date>2026-11-30</inv_end_date><inv_currency>USD</inv_currency><inv_net_total>100.00</inv_net_total><inv_tax_total>0.00</inv_tax_total><inv_total_net_due>100.00</inv_total_net_due></invoice_info><matter><lf_matter_id>M1</lf_matter_id><fee><line_item_number>1</line_item_number><charge_date>2026-11-15</charge_date><tk_id>T1</tk_id><tk_level>PT</tk_level><units>1.0000</units><rate>100.0000</rate><total_amount>100.00</total_amount>`)
	for i := 0; i < 64; i++ {
		xmlBuf.WriteString(`<tax><tx_rate>0</tx_rate><tx_amt>0</tx_amt></tax>`)
	}
	xmlBuf.WriteString(`</fee></matter></invoice></client></firm></ledesxmlebilling2.1>`)
	if _, err := Parse([]byte(xmlBuf.String()), ParseOptions{MaxInvoices: 1, MaxLineItems: 1}); err == nil || !strings.Contains(err.Error(), "ERR_PAYLOAD_TOO_LARGE") {
		t.Fatalf("expected ErrPayloadTooLarge on <tax/> flood, got %v", err)
	}
}
