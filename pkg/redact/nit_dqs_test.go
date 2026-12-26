package redact

import (
	"strings"
	"testing"

	"github.com/dnoe/ledeslint/pkg/frame"
)

func TestRedactFailClosedWhenForceFalse(t *testing.T) {
	// Malformed decimal triggers ERR_INVALID_DECIMAL diagnostic.
	bad := strings.Join([]string{
		"LEDES1998B[]",
		strings.Join(frame.Headers1998B, "|") + "[]",
		"20260115|INV-1|CL1|M1|100.00|20260101|20260131|Desc|1|F|1.0000|0.00|NOTANUM|20260110|L110||A101|TK1|Work|LF1|100.00|Alice|PT|CM1[]",
	}, "\n")
	if _, err := Redact([]byte(bad), Options{Salt: "s", Force: false}); err == nil {
		t.Fatal("expected Redact(Force:false) to fail closed on document with error diagnostics")
	}
	if _, err := Redact([]byte(bad), Options{Salt: "s", Force: true}); err != nil {
		t.Fatalf("expected Redact(Force:true) to succeed, got %v", err)
	}
}

func TestRedactScrubsNonAllowlistedChargeAndTaxTypeAndTaxesRaw(t *testing.T) {
	doc := &frame.Document{
		Dialect: frame.DialectXML21,
		Invoices: []frame.Invoice{
			{
				InvoiceNumber: "1",
				LineItems: []frame.LineItem{
					{
						LineNumber: 1,
						Type:       "F",
						ChargeType: "SECRET_CHARGE",
						TaxType:    "SECRET_TAX",
						Taxes: []frame.LineTax{
							{Type: "CLIENT_SPECIFIC_TAX", RateRaw: "SECRET_RATE", TotalRaw: "SECRET_AMT"},
							{Type: "VAT", RateRaw: "0.20", TotalRaw: "20.00"},
						},
					},
				},
			},
		},
	}
	out := RedactDocument(doc, Options{Salt: "salt1", Force: true})
	li := out.Invoices[0].LineItems[0]
	if li.ChargeType == "SECRET_CHARGE" {
		t.Fatal("expected non-allowlisted ChargeType to be masked")
	}
	if li.TaxType == "SECRET_TAX" {
		t.Fatal("expected non-allowlisted TaxType to be masked")
	}
	if li.Taxes[0].Type == "CLIENT_SPECIFIC_TAX" {
		t.Fatal("expected non-allowlisted Taxes[0].Type to be masked")
	}
	if li.Taxes[0].RateRaw != "" || li.Taxes[0].TotalRaw != "" {
		t.Fatalf("expected Taxes[0].*Raw cleared on Force:true, got %+v", li.Taxes[0])
	}
	if li.Taxes[1].Type != "VAT" {
		t.Fatalf("expected allowlisted VAT preserved, got %q", li.Taxes[1].Type)
	}
}
