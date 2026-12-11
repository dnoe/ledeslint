package frame

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/dnoe/ledeslint/pkg/utbms"
)

func TestXMLChargeTypeBaseAmountDiscountsTKSumMultiMatterAndUTF8(t *testing.T) {
	xmlPayload := `<?xml version="1.0" encoding="UTF-8"?>
<ledesxmlebilling2.1 xmlns="http://www.ledes.org/ledes21.xsd" version="2.1">
  <firm>
    <lf_id>LF-XML-99</lf_id>
    <lf_name>Müller &amp; Partners GmbH €</lf_name>
    <client>
      <cl_id>CL-XML-99</cl_id>
      <invoice>
        <invoice_info>
          <inv_id>INV-MULTI-21</inv_id>
          <inv_date>2026-11-30</inv_date>
          <inv_start_date>2026-11-01</inv_start_date>
          <inv_end_date>2026-11-30</inv_end_date>
          <inv_net_total>2350</inv_net_total>
          <inv_tax_total>0</inv_tax_total>
          <inv_total_net_due>2350</inv_total_net_due>
        </invoice_info>
        <tksum>
          <tk_id>TK-PAT</tk_id>
          <tk_fname>Anna</tk_fname>
          <tk_lname>Müller</tk_lname>
          <tk_level>Partner</tk_level>
        </tksum>
        <inv_disc_cred>
          <charge_date>2026-11-30</charge_date>
          <inv_disc_cred_amount>-50</inv_disc_cred_amount>
          <disc_cred_desc>Early payment credit €</disc_cred_desc>
        </inv_disc_cred>
        <matter>
          <lf_matter_id>MATTER-ONE</lf_matter_id>
          <cl_matter_id>CM-ONE</cl_matter_id>
          <fee>
            <line_item_number>1</line_item_number>
            <charge_date>2026-11-10</charge_date>
            <charge_type>U</charge_type>
            <tk_id>TK-PAT</tk_id>
            <task_code>L310</task_code>
            <activity_code>A103</activity_code>
            <charge_desc>Draft Müller brief for Munich hearing (2.0).</charge_desc>
            <units>2.0000</units>
            <rate>1000.0000</rate>
            <item_disc_cred_amount>-100</item_disc_cred_amount>
            <total_amount>1900</total_amount>
          </fee>
        </matter>
        <matter>
          <lf_matter_id>MATTER-TWO</lf_matter_id>
          <cl_matter_id>CM-TWO</cl_matter_id>
          <fee>
            <line_item_number>2</line_item_number>
            <charge_date>2026-11-12</charge_date>
            <charge_type>F</charge_type>
            <tk_id>TK-PAR</tk_id>
            <tk_level>Paralegal</tk_level>
            <task_code>L110</task_code>
            <activity_code>A101</activity_code>
            <charge_desc>Fixed-fee filing bundle in Tokyo €500.</charge_desc>
            <base_amount>500</base_amount>
            <total_amount>500</total_amount>
          </fee>
        </matter>
        <invoice_info>
          <inv_currency>JPY</inv_currency>
        </invoice_info>
      </invoice>
    </client>
  </firm>
</ledesxmlebilling2.1>`

	// Valid UTF-8 XML must NOT trigger ERR_NON_ASCII_ENCODING or corrupt XML markup under RepairMojibake=true.
	for _, repair := range []bool{false, true} {
		doc, err := Parse([]byte(xmlPayload), ParseOptions{RepairMojibake: repair})
		if err != nil {
			t.Fatalf("Parse(repair=%v): %v", repair, err)
		}
		if len(doc.Diagnostics) != 0 {
			t.Fatalf("unexpected Parse diagnostics (repair=%v): %+v", repair, doc.Diagnostics)
		}
		if diags := ValidateMath(doc, RoundingHalfUp); len(diags) != 0 {
			t.Fatalf("ValidateMath failed (repair=%v): %+v", repair, diags)
		}
		inv := doc.Invoices[0]
		if inv.Currency != "JPY" || inv.MinorScale != 0 || inv.ReportedTotalMinor != 2350 {
			t.Fatalf("unexpected late JPY scaling: %+v", inv)
		}
		if len(inv.LineItems) != 3 {
			t.Fatalf("expected 3 line items (inv_disc_cred + 2 fees), got %d", len(inv.LineItems))
		}
		var seenM1, seenM2, seenIF bool
		for _, li := range inv.LineItems {
			if issues := utbms.ValidateLineCodesWithTimekeeper(li.Type, li.TaskCode, li.ActivityCode, li.ExpenseCode, li.TimekeeperID, li.TimekeeperClass, false); len(issues) != 0 {
				t.Fatalf("utbms rejected XML line %d (%s / tk=%s): %+v", li.LineNumber, li.Type, li.TimekeeperClass, issues)
			}
			switch li.LawFirmMatterID {
			case "MATTER-ONE":
				if li.Type == "F" {
					seenM1 = true
					if li.ChargeType != "U" || li.AdjustmentMinor != -100 || li.TimekeeperClass != "PARTNER" || li.TimekeeperLast != "Müller" {
						t.Fatalf("matter 1 fee mismatch: %+v", li)
					}
				}
			case "MATTER-TWO":
				seenM2 = true
				if li.ChargeType != "F" || li.BaseAmountMinor != 500 || li.TimekeeperClass != "PARALEGAL" {
					t.Fatalf("matter 2 fixed fee mismatch: %+v", li)
				}
			}
			if li.Type == "IF" && li.ReportedTotalMinor == -50 {
				seenIF = true
			}
		}
		if !seenM1 || !seenM2 || !seenIF {
			t.Fatalf("missing expected lines: m1=%v m2=%v if=%v", seenM1, seenM2, seenIF)
		}

		// Round-trip FormatXMLDocument must emit <invoice> -> <matter> nesting preserving both matters.
		formatted, err := Format(doc, DialectXML21)
		if err != nil {
			t.Fatalf("Format XML 2.1: %v", err)
		}
		xmlText := string(formatted)
		if strings.Index(xmlText, "<invoice>") > strings.Index(xmlText, "<matter>") {
			t.Fatalf("expected <invoice> wrapping <matter>, got:\n%s", xmlText)
		}
		if !strings.Contains(xmlText, "<lf_matter_id>MATTER-ONE</lf_matter_id>") || !strings.Contains(xmlText, "<lf_matter_id>MATTER-TWO</lf_matter_id>") {
			t.Fatalf("multi-matter lost in FormatXMLDocument:\n%s", xmlText)
		}
		rtDoc, err := Parse(formatted, ParseOptions{})
		if err != nil {
			t.Fatalf("round-trip Parse failed: %v\n%s", err, xmlText)
		}
		if diags := ValidateMath(rtDoc, RoundingHalfUp); len(diags) != 0 {
			t.Fatalf("round-trip ValidateMath failed: %+v", diags)
		}
	}

	// Verify Windows-1252 non-UTF-8 inside XML tag text repairs to UTF-8 without breaking XML structure.
	rawWin1252XML := []byte("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<ledesxmlebilling2.1><firm><lf_id>LF1</lf_id><client><cl_id>CL1</cl_id><invoice><invoice_info><inv_id>I1</inv_id><inv_date>2026-11-30</inv_date><inv_total_net_due>100.00</inv_total_net_due></invoice_info><matter><lf_matter_id>M1</lf_matter_id><fee><line_item_number>1</line_item_number><charge_date>2026-11-15</charge_date><tk_id>TK1</tk_id><tk_level>PT</tk_level><charge_desc>\x93Quoted \x80 work\x94</charge_desc><units>1.0000</units><rate>100.0000</rate><total_amount>100.00</total_amount></fee></matter></invoice></client></firm></ledesxmlebilling2.1>")
	repairedDoc, err := Parse(rawWin1252XML, ParseOptions{RepairMojibake: true})
	if err != nil {
		t.Fatalf("Parse Windows-1252 repaired XML failed: %v", err)
	}
	if !strings.Contains(repairedDoc.Invoices[0].LineItems[0].Description, "\u201CQuoted \u20AC work\u201D") {
		t.Fatalf("unexpected repaired XML description: %q", repairedDoc.Invoices[0].LineItems[0].Description)
	}

	// Verify XML ERR_MISSING_REQUIRED_FIELD enforcement.
	missingXML := []byte(`<?xml version="1.0"?><ledesxmlebilling2.1><firm><client><invoice><invoice_info><inv_id>I1</inv_id></invoice_info><matter><fee><line_item_number>1</line_item_number></fee></matter></invoice></client></firm></ledesxmlebilling2.1>`)
	missingDoc, err := Parse(missingXML, ParseOptions{})
	if err != nil {
		t.Fatalf("Parse missingXML failed: %v", err)
	}
	missingFields := make(map[string]bool)
	for _, d := range missingDoc.Diagnostics {
		if d.Code == "ERR_MISSING_REQUIRED_FIELD" {
			missingFields[d.Field] = true
		}
	}
	for _, req := range []string{"INVOICE_DATE", "CLIENT_ID", "LAW_FIRM_ID", "LAW_FIRM_MATTER_ID", "INVOICE_TOTAL", "LINE_ITEM_TOTAL", "TIMEKEEPER_ID"} {
		if !missingFields[req] {
			t.Fatalf("expected ERR_MISSING_REQUIRED_FIELD for %s, got %v", req, missingFields)
		}
	}
}

func TestParseMinorAndCrossCurrencyTaxAnd1998BDowngrade(t *testing.T) {
	if _, err := ParseMinor("2500.40", 0); err == nil {
		t.Fatalf("expected ParseMinor to reject non-zero sub-minor digit for JPY scale 0")
	}
	if v, err := ParseMinor("2500.00", 0); err != nil || v != 2500 {
		t.Fatalf("expected ParseMinor(2500.00, 0) = 2500, got %d (err=%v)", v, err)
	}

	// Cross-currency EUR/JPY 98BI V2 tax currency must scale INVOICE_REPORTED_TAX_TOTAL by INVOICE_TAX_CURRENCY
	// and must not fail ValidateMath comparing JPY tax units to EUR tax total.
	hdr := strings.Join(Headers98BIV2, "|") + "[]"
	rawV2 := "LEDES98BI V2[]\n" + hdr + "\n" +
		"20261130|INV-FX-1|CL-1|M-1|1200.00|20261101|20261130|Cross FX|1|F|2.0000|0.00|1200.00|20261115|L310||A103|TK-1|Draft FX memo (2.0).|LF-1|500.0000|J. Vance|PT|CM-1|PO-1|TX1|FX Matter|200.00|1000.00|EUR|Vance|Jane|O|Firm|A1||City|ST|00001|PL|Client|A1||City|ST|1000|BE|0.200000|200.00|VAT|30000|JPY[]\n"
	docFX, err := Parse([]byte(rawV2), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse FX 98BI V2: %v", err)
	}
	if len(docFX.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics on FX 98BI V2: %+v", docFX.Diagnostics)
	}
	if docFX.Invoices[0].ReportedHeaderTaxMinor != 30000 {
		t.Fatalf("expected JPY scale-0 ReportedHeaderTaxMinor=30000, got %d", docFX.Invoices[0].ReportedHeaderTaxMinor)
	}
	if diags := ValidateMath(docFX, RoundingHalfUp); len(diags) != 0 {
		t.Fatalf("expected 0 ValidateMath diagnostics on FX 98BI V2, got %+v", diags)
	}

	// Converting taxed 98BI V2 -> 1998B must produce reconciled net totals (no ERR_HEADER_SUM_MISMATCH).
	out1998B, err := Format(docFX, Dialect1998B)
	if err != nil {
		t.Fatalf("Format 1998B: %v", err)
	}
	reDoc, err := Parse(out1998B, ParseOptions{})
	if err != nil {
		t.Fatalf("re-parse 1998B: %v", err)
	}
	if diags := ValidateMath(reDoc, RoundingHalfUp); len(diags) != 0 {
		t.Fatalf("downgraded 1998B failed ValidateMath: %+v\n%s", diags, string(out1998B))
	}
}

func TestMultiFirmPipeBatchMultilineCRAndDateDeduplication(t *testing.T) {
	hdr := strings.Join(Headers1998B, "|") + "[]"
	// Two distinct law firms sharing INVOICE_NUMBER="#1001" + CR-only line endings + multiline [] row
	payload := strings.Join([]string{
		"LEDES1998B[]",
		hdr,
		"20261130|#1001|CL-A|M-A|500.00|20261101|20261130|Firm A|1|F|1.0000|0.00|500.00|20261110|L310||A103|TK-1|First line of",
		"multiline description (1.0).|LF-ALPHA|500.0000|A. Alpha|PT|CM-A[]",
		"20261130|#1001|CL-B|M-B|700.00|20261101|20261130|Firm B|1|F|1.0000|0.00|700.00|20261110|L310||A103|TK-2|Firm Beta single line work (1.0).|LF-BETA|700.0000|B. Beta|AS|CM-B[]",
	}, "\r") + "\r"

	doc, err := Parse([]byte(payload), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse multi-firm CR multiline pipe: %v", err)
	}
	if len(doc.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", doc.Diagnostics)
	}
	if len(doc.Invoices) != 2 {
		t.Fatalf("expected 2 separate invoices for same #1001 across distinct firms, got %d", len(doc.Invoices))
	}
	if !strings.Contains(doc.Invoices[0].LineItems[0].Description, "First line of multiline description") {
		t.Fatalf("multiline [] description lost: %q", doc.Invoices[0].LineItems[0].Description)
	}
	if diags := ValidateMath(doc, RoundingHalfUp); len(diags) != 0 {
		t.Fatalf("ValidateMath multi-firm failed: %+v", diags)
	}

	// Inverted billing period must emit ERR_DATE_OUT_OF_PERIOD exactly once across Parse + ValidateMath.
	invPeriod := "LEDES1998B[]\n" + hdr + "\n" +
		"20261130|INV-P|CL-1|M-1|500.00|20261125|20261105|Inv|1|F|1.0000|0.00|500.00|20261110|L310||A103|TK-1|Draft work item (1.0).|LF-1|500.0000|Name|PT|CM-1[]\n"
	pDoc, err := Parse([]byte(invPeriod), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse inverted period: %v", err)
	}
	allDiags := append(append([]Diagnostic(nil), pDoc.Diagnostics...), ValidateMath(pDoc, RoundingHalfUp)...)
	periodErrs := 0
	for _, d := range allDiags {
		if d.Code == "ERR_DATE_OUT_OF_PERIOD" && d.Field == "BILLING_START_DATE" {
			periodErrs++
		}
	}
	if periodErrs != 1 {
		t.Fatalf("expected exactly 1 ERR_DATE_OUT_OF_PERIOD for BILLING_START_DATE, got %d: %+v", periodErrs, allDiags)
	}
}

func TestMath128BitFastPathAndHalfEvenEdgeCases(t *testing.T) {
	// Large values exceeding 32-bit products across scales 0, 2, 3 and RoundingHalfEven.
	got, ok := CalcLineTotalMinorChecked(2500000000, 150000000, 0, 2, RoundingHalfEven) // 250000.0000 * 15000.0000 * 100
	if !ok || got != 375000000000 {
		t.Fatalf("128-bit CalcLineTotalMinorChecked = %d (%v), want 375000000000", got, ok)
	}
	// Tie-breaking HalfEven vs HalfUp: 0.0100 * 0.5000 * 100 -> 0.5 cents -> HalfEven=0, HalfUp=1
	if v, ok := CalcLineTotalMinorChecked(100, 5000, 0, 2, RoundingHalfEven); !ok || v != 0 {
		t.Fatalf("HalfEven 0.5 -> %d (%v), want 0", v, ok)
	}
	if v, ok := CalcLineTotalMinorChecked(100, 5000, 0, 2, RoundingHalfUp); !ok || v != 1 {
		t.Fatalf("HalfUp 0.5 -> %d (%v), want 1", v, ok)
	}
	// Overflow must fail safely (rateE4=2_000_000 -> 200.0000, so MaxInt64 * 200 * 100 / 10^8 > MaxInt64)
	if _, ok := CalcLineTotalMinorChecked(math.MaxInt64, 2000000, 0, 2, RoundingHalfUp); ok {
		t.Fatalf("expected overflow on MaxInt64 * 200")
	}
	if _, ok := CalcTaxMinorChecked(math.MaxInt64, 2000000, RoundingHalfUp); ok {
		t.Fatalf("expected tax overflow on MaxInt64 * 2.0")
	}
}

func BenchmarkParseAndValidate50k(b *testing.B) {
	var sb strings.Builder
	sb.Grow(50000 * 180)
	sb.WriteString("LEDES1998B[]\n")
	sb.WriteString(strings.Join(Headers1998B, "|"))
	sb.WriteString("[]\n")
	for i := 1; i <= 50000; i++ {
		fmt.Fprintf(&sb, "20261130|INV-50K|CL-1|M-1|25000000.00|20261101|20261130|Benchmark|")
		fmt.Fprintf(&sb, "%d|F|1.0000|0.00|500.00|20261115|L310||A103|TK-1|Draft discovery memorandum for hearing (1.0).|LF-1|500.0000|J. Vance|PT|CM-1[]\n", i)
	}
	payload := []byte(sb.String())

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := Parse(payload, ParseOptions{})
		if err != nil {
			b.Fatalf("Parse failed: %v", err)
		}
		if diags := ValidateMath(doc, RoundingHalfUp); len(diags) != 0 {
			b.Fatalf("ValidateMath failed: %+v", diags[:1])
		}
	}
}
