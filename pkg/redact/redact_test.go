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
