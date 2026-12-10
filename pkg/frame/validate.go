package frame

import (
	"fmt"
	"strings"
	"time"
)

func previewDiagStr(raw string) string {
	s := strings.TrimSpace(raw)
	count := 0
	for i := range s {
		if count == 24 {
			return s[:i] + "..."
		}
		count++
	}
	return s
}

func isValidCompactDate(raw string) bool {
	s := strings.TrimSpace(raw)
	if len(s) != 8 {
		return false
	}
	_, err := time.Parse("20060102", s)
	return err == nil
}

func isValidFlexibleDate(raw string) bool {
	s := strings.TrimSpace(raw)
	if len(s) == 8 {
		_, err := time.Parse("20060102", s)
		return err == nil
	}
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		_, err := time.Parse("2006-01-02", s)
		return err == nil
	}
	return false
}

func isISODateStr(s string) bool {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// ValidateMath checks line-item math, line tax math, invoice net/tax/total sums, and
// billing period bounds across a parsed Document, returning deterministic diagnostics.
// Handles both tax-exclusive (1998B, XML) and tax-inclusive (98BI, 98BI V2) dialects.
func ValidateMath(doc *Document, rounding RoundingMode) []Diagnostic {
	if doc == nil {
		return nil
	}
	if rounding == "" {
		rounding = RoundingHalfUp
	}

	var diags []Diagnostic
	for _, inv := range doc.Invoices {
		ms := inv.MinorScale
		if inv.Currency != "" {
			ms = CurrencyMinorScale(inv.Currency)
		} else if ms == 0 {
			ms = 2
		}
		cur := strings.TrimSpace(inv.Currency)
		if cur == "" {
			cur = "USD"
		}

		if inv.ReportedTotalConflict {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_HEADER_SUM_MISMATCH",
				Field:    "INVOICE_TOTAL",
				Message:  fmt.Sprintf("invoice %s has inconsistent INVOICE_TOTAL values across rows", inv.InvoiceNumber),
			})
		}

		if isISODateStr(inv.BillingStartDate) && isISODateStr(inv.BillingEndDate) && inv.BillingStartDate > inv.BillingEndDate {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_DATE_OUT_OF_PERIOD",
				Field:    "BILLING_START_DATE",
				Message:  fmt.Sprintf("invoice %s BILLING_START_DATE (%s) exceeds BILLING_END_DATE (%s)", inv.InvoiceNumber, inv.BillingStartDate, inv.BillingEndDate),
			})
		}
		if isISODateStr(inv.BillingEndDate) && isISODateStr(inv.InvoiceDate) && inv.BillingEndDate > inv.InvoiceDate {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_DATE_OUT_OF_PERIOD",
				Field:    "BILLING_END_DATE",
				Message:  fmt.Sprintf("invoice %s BILLING_END_DATE (%s) exceeds INVOICE_DATE (%s)", inv.InvoiceNumber, inv.BillingEndDate, inv.InvoiceDate),
			})
		}

		var computedNetSum int64
		var computedTaxSum int64
		for _, li := range inv.LineItems {
			lineNo := li.RowIndex
			if lineNo <= 0 {
				lineNo = li.LineNumber
			}
			lineNet, netOK := CalcLineTotalMinorChecked(li.UnitsE4, li.RateE4, li.AdjustmentMinor, ms, rounding)
			if !netOK {
				diags = append(diags, Diagnostic{
					Severity: "error",
					Code:     "ERR_DECIMAL_OVERFLOW",
					Line:     lineNo,
					Field:    "LINE_ITEM_TOTAL",
					Message:  fmt.Sprintf("line %d total overflows int64", li.LineNumber),
				})
				continue
			}

			expectedLineTotal := lineNet
			taxInclusive := li.TaxInclusive
			if taxInclusive {
				var ok bool
				expectedLineTotal, ok = AddInt64Checked(lineNet, li.TaxTotalMinor)
				if !ok {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Code:     "ERR_DECIMAL_OVERFLOW",
						Line:     lineNo,
						Field:    "LINE_ITEM_TOTAL",
						Message:  fmt.Sprintf("line %d tax-inclusive total overflows int64", li.LineNumber),
					})
					continue
				}
			}

			if expectedLineTotal != li.ReportedTotalMinor {
				diff := li.ReportedTotalMinor - expectedLineTotal
				diags = append(diags, Diagnostic{
					Severity: "error",
					Code:     "ERR_LINE_MATH_MISMATCH",
					Line:     lineNo,
					Field:    "LINE_ITEM_TOTAL",
					Message: fmt.Sprintf("line %d (%s): computed %s != reported %s (delta %s %s)",
						li.LineNumber, cur,
						FormatMinor(expectedLineTotal, ms),
						FormatMinor(li.ReportedTotalMinor, ms),
						FormatMinor(diff, ms), cur),
				})
			}

			// Tax base for line tax is pre-tax net (round(units * rate) + adj).
			taxBase := lineNet
			lineReportedNet := li.ReportedTotalMinor
			if taxInclusive {
				var ok bool
				lineReportedNet, ok = SubInt64Checked(li.ReportedTotalMinor, li.TaxTotalMinor)
				if !ok {
					lineReportedNet = lineNet
				}
			}
			if len(li.Taxes) > 0 {
				for _, lt := range li.Taxes {
					if lt.RateE6 != 0 {
						expLT, ok := CalcTaxMinorChecked(taxBase, lt.RateE6, rounding)
						if !ok {
							diags = append(diags, Diagnostic{
								Severity: "error",
								Code:     "ERR_DECIMAL_OVERFLOW",
								Line:     lineNo,
								Field:    "LINE_ITEM_TAX_TOTAL",
								Message:  fmt.Sprintf("line %d tax calculation overflows int64", li.LineNumber),
							})
						} else if expLT != lt.TotalMinor {
							diags = append(diags, Diagnostic{
								Severity: "error",
								Code:     "ERR_LINE_TAX_MISMATCH",
								Line:     lineNo,
								Field:    "LINE_ITEM_TAX_TOTAL",
								Message: fmt.Sprintf("line %d (%s) tax %s: computed %s != reported %s",
									li.LineNumber, cur, lt.Type,
									FormatMinor(expLT, ms),
									FormatMinor(lt.TotalMinor, ms)),
							})
						}
					}
				}
			} else if li.TaxRateE6 != 0 {
				expTax, ok := CalcTaxMinorChecked(taxBase, li.TaxRateE6, rounding)
				if !ok {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Code:     "ERR_DECIMAL_OVERFLOW",
						Line:     lineNo,
						Field:    "LINE_ITEM_TAX_TOTAL",
						Message:  fmt.Sprintf("line %d tax calculation overflows int64", li.LineNumber),
					})
				} else if expTax != li.TaxTotalMinor {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Code:     "ERR_LINE_TAX_MISMATCH",
						Line:     lineNo,
						Field:    "LINE_ITEM_TAX_TOTAL",
						Message: fmt.Sprintf("line %d (%s) tax: computed %s != reported %s",
							li.LineNumber, cur,
							FormatMinor(expTax, ms),
							FormatMinor(li.TaxTotalMinor, ms)),
					})
				}
			}

			if isISODateStr(li.Date) && isISODateStr(inv.BillingStartDate) && isISODateStr(inv.BillingEndDate) {
				if li.Date < inv.BillingStartDate || li.Date > inv.BillingEndDate {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Code:     "ERR_DATE_OUT_OF_PERIOD",
						Line:     lineNo,
						Field:    "LINE_ITEM_DATE",
						Message:  fmt.Sprintf("line %d date %s outside billing period [%s, %s]", li.LineNumber, li.Date, inv.BillingStartDate, inv.BillingEndDate),
					})
				}
			}

			computedNetSum, _ = AddInt64Checked(computedNetSum, lineReportedNet)
			computedTaxSum, _ = AddInt64Checked(computedTaxSum, li.TaxTotalMinor)
		}

		// Reconcile against invoice ComputedNetMinor / ComputedTaxMinor (also includes header-level XML <tax> if any).
		netTotal := inv.ComputedNetMinor
		taxTotal := inv.ComputedTaxMinor
		if len(inv.LineItems) > 0 && netTotal == 0 && computedNetSum != 0 {
			netTotal = computedNetSum
		}
		if len(inv.LineItems) > 0 && taxTotal == 0 && computedTaxSum != 0 {
			taxTotal = computedTaxSum
		}

		if inv.ReportedNetTotalRaw != "" && inv.ReportedNetTotalMinor != netTotal {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_HEADER_SUM_MISMATCH",
				Field:    "INVOICE_NET_TOTAL",
				Message: fmt.Sprintf("invoice %s: computed net (%s) != reported INVOICE_NET_TOTAL (%s)",
					inv.InvoiceNumber,
					FormatMinor(netTotal, ms),
					FormatMinor(inv.ReportedNetTotalMinor, ms)),
			})
		}

		if inv.ReportedTaxTotalRaw != "" && inv.ReportedTaxTotalMinor != taxTotal {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_HEADER_SUM_MISMATCH",
				Field:    "INVOICE_TAX_TOTAL",
				Message: fmt.Sprintf("invoice %s: computed tax (%s) != reported INVOICE_TAX_TOTAL (%s)",
					inv.InvoiceNumber,
					FormatMinor(taxTotal, ms),
					FormatMinor(inv.ReportedTaxTotalMinor, ms)),
			})
		}

		if inv.ReportedHeaderTaxRaw != "" && inv.ReportedHeaderTaxMinor != taxTotal {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_HEADER_SUM_MISMATCH",
				Field:    "INVOICE_REPORTED_TAX_TOTAL",
				Message: fmt.Sprintf("invoice %s: computed tax (%s) != INVOICE_REPORTED_TAX_TOTAL (%s)",
					inv.InvoiceNumber,
					FormatMinor(taxTotal, ms),
					FormatMinor(inv.ReportedHeaderTaxMinor, ms)),
			})
		}

		expectedInvTotal, ok := AddInt64Checked(netTotal, taxTotal)
		if !ok {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_DECIMAL_OVERFLOW",
				Field:    "INVOICE_TOTAL",
				Message:  fmt.Sprintf("invoice %s expected total overflows int64", inv.InvoiceNumber),
			})
		} else if inv.ReportedTotalRaw != "" && expectedInvTotal != inv.ReportedTotalMinor {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_HEADER_SUM_MISMATCH",
				Field:    "INVOICE_TOTAL",
				Message: fmt.Sprintf("invoice %s: net+tax (%s) != reported INVOICE_TOTAL (%s)",
					inv.InvoiceNumber,
					FormatMinor(expectedInvTotal, ms),
					FormatMinor(inv.ReportedTotalMinor, ms)),
			})
		}
	}
	return diags
}
