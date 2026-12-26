package frame

import (
	"bytes"
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"
)

func TestScanXMLFirewallRejectsAttrBombZeroAlloc(t *testing.T) {
	// ~10 MiB element containing ~1.4M empty attributes (a="").
	var buf bytes.Buffer
	buf.WriteString("<ledesxmlebilling2.1><fee")
	for i := 0; i < 1500000; i++ {
		buf.WriteString(` a=""`)
	}
	buf.WriteString("/></ledesxmlebilling2.1>")
	raw := buf.Bytes()

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := ScanXMLFirewall(raw)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge, got %v", err)
	}
	allocDelta := after.TotalAlloc - before.TotalAlloc
	if allocDelta > 1<<20 {
		t.Fatalf("expected <1 MiB allocated in ScanXMLFirewall, got %d bytes", allocDelta)
	}
}

func TestScanXMLFirewallAttrBytesAndCharRunCaps(t *testing.T) {
	// Oversized attribute value.
	bigAttr := `<ledesxmlebilling2.1><fee a="` + strings.Repeat("x", MaxXMLAttrBytes+1) + `"/></ledesxmlebilling2.1>`
	if err := ScanXMLFirewall([]byte(bigAttr)); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge for oversized attr bytes, got %v", err)
	}
	// Oversized char data token run.
	bigText := `<ledesxmlebilling2.1><fee>` + strings.Repeat("y", MaxXMLTokenSize+1) + `</fee></ledesxmlebilling2.1>`
	if err := ScanXMLFirewall([]byte(bigText)); err == nil || !strings.Contains(err.Error(), "ERR_XML_TOKEN_TOO_LARGE") {
		t.Fatalf("expected ERR_XML_TOKEN_TOO_LARGE, got %v", err)
	}
	// Oversized CDATA run.
	bigCDATA := `<ledesxmlebilling2.1><fee><![CDATA[` + strings.Repeat("z", MaxXMLTokenSize+1) + `]]></fee></ledesxmlebilling2.1>`
	if err := ScanXMLFirewall([]byte(bigCDATA)); err == nil || !strings.Contains(err.Error(), "ERR_XML_TOKEN_TOO_LARGE") {
		t.Fatalf("expected ERR_XML_TOKEN_TOO_LARGE for CDATA, got %v", err)
	}
}

func TestPipeBlankToJPYCurrencyTransition(t *testing.T) {
	makeRow := func(lineNum, date, cur string) string {
		cols := make([]string, len(Headers98BIV2))
		set := func(name, val string) {
			for i, h := range Headers98BIV2 {
				if h == name {
					cols[i] = val
					return
				}
			}
		}
		set("INVOICE_DATE", "20260115")
		set("INVOICE_NUMBER", "INV-1")
		set("CLIENT_ID", "CL1")
		set("LAW_FIRM_MATTER_ID", "M1")
		set("INVOICE_TOTAL", "100.00")
		set("BILLING_START_DATE", "20260101")
		set("BILLING_END_DATE", "20260131")
		set("INVOICE_DESCRIPTION", "Desc")
		set("LINE_ITEM_NUMBER", lineNum)
		set("EXP/FEE/INV_ADJ_TYPE", "F")
		set("LINE_ITEM_NUMBER_OF_UNITS", "1.0000")
		set("LINE_ITEM_ADJUSTMENT_AMOUNT", "0.00")
		set("LINE_ITEM_TOTAL", "100.00")
		set("LINE_ITEM_DATE", date)
		set("LINE_ITEM_TASK_CODE", "L110")
		set("LINE_ITEM_ACTIVITY_CODE", "A101")
		set("TIMEKEEPER_ID", "TK1")
		set("LINE_ITEM_DESCRIPTION", "Work")
		set("LAW_FIRM_ID", "LF1")
		set("LINE_ITEM_UNIT_COST", "100.00")
		set("TIMEKEEPER_NAME", "Alice")
		set("TIMEKEEPER_CLASSIFICATION", "PT")
		set("CLIENT_MATTER_ID", "CM1")
		set("INVOICE_CURRENCY", cur)
		return strings.Join(cols, "|") + "[]"
	}
	raw := strings.Join([]string{
		"LEDES98BI V2[]",
		strings.Join(Headers98BIV2, "|") + "[]",
		makeRow("1", "20260110", ""),
		makeRow("2", "20260111", "JPY"),
	}, "\n")
	doc, err := Parse([]byte(raw), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	found := false
	for _, d := range doc.Diagnostics {
		if d.Code == "ERR_HEADER_SUM_MISMATCH" && d.Field == "INVOICE_CURRENCY" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected ERR_HEADER_SUM_MISMATCH on blank->JPY INVOICE_CURRENCY transition, got %+v", doc.Diagnostics)
	}
}

func TestFormatCheckedInt64Overflow(t *testing.T) {
	doc := &Document{
		Dialect: Dialect1998B,
		Invoices: []Invoice{
			{
				InvoiceNumber: "OVF-1",
				InvoiceDate:   "2026-01-15",
				Currency:      "USD",
				MinorScale:    2,
				ClientID:      "C1",
				LawFirmID:     "F1",
				LineItems: []LineItem{
					{LineNumber: 1, Type: "F", ReportedTotalMinor: math.MaxInt64},
					{LineNumber: 2, Type: "F", ReportedTotalMinor: 1},
				},
			},
		},
	}
	if _, err := FormatPipeDocument(doc, Dialect1998B); err == nil {
		t.Fatal("expected overflow error in FormatPipeDocument")
	}
	if _, err := FormatXMLDocument(doc, DialectXML21); err == nil {
		t.Fatal("expected overflow error in FormatXMLDocument")
	}
}

func TestSingleByteCP1252UndefinedMapsToReplacementChar(t *testing.T) {
	raw := []byte{0x81, 0x8D, 0x8F, 0x90, 0x9D}
	r := newSingleByteUTF8Reader(bytes.NewReader(raw), true)
	out := make([]byte, 64)
	n, _ := r.Read(out)
	got := string(out[:n])
	want := "\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD"
	if got != want {
		t.Fatalf("undefined CP1252 bytes mapped to %q, want %q", got, want)
	}
}

func TestXMLNestedExpenseInsideFeeFlagsError(t *testing.T) {
	raw := `<?xml version="1.0" encoding="UTF-8"?>
<ledesxmlebilling2.1>
  <firm><lf_id>F1</lf_id>
    <client><cl_id>C1</cl_id>
      <invoice>
        <invoice_info><inv_id>I1</inv_id><inv_date>20260115</inv_date><inv_total_net_due>100.00</inv_total_net_due></invoice_info>
        <matter><lf_matter_id>M1</lf_matter_id>
          <fee><line_item_number>1</line_item_number><tk_id>T1</tk_id><tk_level>PT</tk_level><units>1</units><rate>100</rate><total_amount>100.00</total_amount>
            <expense><adjustment_amount>-25.00</adjustment_amount></expense>
          </fee>
        </matter>
      </invoice>
    </client>
  </firm>
</ledesxmlebilling2.1>`
	doc, err := Parse([]byte(raw), ParseOptions{})
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if doc.Invoices[0].LineItems[0].AdjustmentMinor != 0 {
		t.Fatalf("nested <expense> adjustment leaked into parent <fee>: %d", doc.Invoices[0].LineItems[0].AdjustmentMinor)
	}
	found := false
	for _, d := range doc.Diagnostics {
		if d.Code == "ERR_XML_NESTING" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected ERR_XML_NESTING diagnostic, got %+v", doc.Diagnostics)
	}
}
