package frame

import (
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
