package redact

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dnoe/ledeslint/pkg/frame"
)

func FuzzRedactLEDES(f *testing.F) {
	f.Add([]byte("LEDES1998B[]\nINVOICE_DATE|INVOICE_NUMBER|CLIENT_ID|LAW_FIRM_MATTER_ID|INVOICE_TOTAL|BILLING_START_DATE|BILLING_END_DATE|INVOICE_DESCRIPTION|LINE_ITEM_NUMBER|EXP/FEE/INV_ADJ_TYPE|LINE_ITEM_NUMBER_OF_UNITS|LINE_ITEM_ADJUSTMENT_AMOUNT|LINE_ITEM_TOTAL|LINE_ITEM_DATE|LINE_ITEM_TASK_CODE|LINE_ITEM_EXPENSE_CODE|LINE_ITEM_ACTIVITY_CODE|TIMEKEEPER_ID|LINE_ITEM_DESCRIPTION|LAW_FIRM_ID|LINE_ITEM_UNIT_COST|TIMEKEEPER_NAME|TIMEKEEPER_CLASSIFICATION|CLIENT_MATTER_ID[]\n20261130|INV-2026-8841|ACME-CORP-01|M-2026-0419|1320.00|20261101|20261130|Project Falcon|1|F|2.4000|0.00|1320.00|20261112|L310||A103|TK-104|Draft confidential whistleblower memo (1.6).|94-3182910|550.0000|J. Vance|PT|CLM-992814[]\n"), "salt-1")
	if entries, err := os.ReadDir(filepath.Join("..", "..", "conformance", "testdata")); err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			if b, rerr := os.ReadFile(filepath.Join("..", "..", "conformance", "testdata", ent.Name())); rerr == nil && len(b) > 0 && len(b) <= 32*1024 {
				f.Add(b, "seed-salt")
			}
		}
	}

	f.Fuzz(func(t *testing.T, raw []byte, salt string) {
		if len(raw) > 128*1024 || len(salt) > 128 {
			return
		}
		opts := Options{Salt: salt}
		out1, err1 := Redact(raw, opts)
		out2, err2 := Redact(raw, opts)
		if (err1 != nil) != (err2 != nil) {
			t.Fatalf("Redact determinism error mismatch: %v vs %v", err1, err2)
		}
		origDoc, origErr := frame.Parse(raw, frame.ParseOptions{})
		if err1 == nil {
			if salt != "" && string(out1) != string(out2) {
				t.Fatalf("Redact output non-deterministic")
			}
			if origErr == nil && len(origDoc.Invoices) > 0 {
				if doc, perr := frame.Parse(out1, frame.ParseOptions{}); perr != nil {
					t.Fatalf("redacted LEDES failed frame.Parse: %v\n%s", perr, string(out1))
				} else if len(doc.Invoices) != len(origDoc.Invoices) {
					t.Fatalf("redacted invoice count mismatch: %d vs %d", len(doc.Invoices), len(origDoc.Invoices))
				}
			}
			if origErr == nil && origDoc != nil {
				d1 := RedactDocument(origDoc, opts)
				d2 := RedactDocument(origDoc, opts)
				if (d1 == nil) != (d2 == nil) {
					t.Fatalf("RedactDocument nil mismatch")
				}
			}
		}

		// Privilege/PII leak invariant: sensitive terms must never leak verbatim into RedactNarrative output.
		if len(raw) <= 2048 {
			narInput := "confidential whistleblower 123-45-6789 " + string(raw)
			redNar1 := RedactNarrative(salt, narInput)
			redNar2 := RedactNarrative(salt, narInput)
			if redNar1 != redNar2 {
				t.Fatalf("RedactNarrative non-deterministic")
			}
			for _, secret := range []string{"confidential", "whistleblower", "123-45-6789"} {
				if strings.Contains(strings.ToLower(redNar1), secret) {
					t.Fatalf("RedactNarrative leaked %q in %q", secret, redNar1)
				}
			}
		}
	})
}
