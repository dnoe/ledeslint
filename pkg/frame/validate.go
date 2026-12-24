package frame

import (
	"fmt"
	"strings"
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

func parseASCII4(s string) (int, bool) {
	a, b, c, d := s[0]-'0', s[1]-'0', s[2]-'0', s[3]-'0'
	if a > 9 || b > 9 || c > 9 || d > 9 {
		return 0, false
	}
	return int(a)*1000 + int(b)*100 + int(c)*10 + int(d), true
}

func parseASCII2(s string) (int, bool) {
	a, b := s[0]-'0', s[1]-'0'
	if a > 9 || b > 9 {
		return 0, false
	}
	return int(a)*10 + int(b), true
}

func isValidYMD(y, m, d int) bool {
	if y < 1000 || m < 1 || m > 12 || d < 1 {
		return false
	}
	var dim int
	switch m {
	case 2:
		if (y%4 == 0 && y%100 != 0) || y%400 == 0 {
			dim = 29
		} else {
			dim = 28
		}
	case 4, 6, 9, 11:
		dim = 30
	default:
		dim = 31
	}
	return d <= dim
}

func isValidCompactDate(raw string) bool {
	s := strings.TrimSpace(raw)
	if len(s) != 8 {
		return false
	}
	y, ok1 := parseASCII4(s[0:4])
	m, ok2 := parseASCII2(s[4:6])
	d, ok3 := parseASCII2(s[6:8])
	return ok1 && ok2 && ok3 && isValidYMD(y, m, d)
}

func isValidFlexibleDate(raw string) bool {
	s := strings.TrimSpace(raw)
	if len(s) == 8 {
		y, ok1 := parseASCII4(s[0:4])
		m, ok2 := parseASCII2(s[4:6])
		d, ok3 := parseASCII2(s[6:8])
		return ok1 && ok2 && ok3 && isValidYMD(y, m, d)
	}
	return isISODateStr(s)
}

func isISODateStr(s string) bool {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return false
	}
	y, ok1 := parseASCII4(s[0:4])
	m, ok2 := parseASCII2(s[5:7])
	d, ok3 := parseASCII2(s[8:10])
	return ok1 && ok2 && ok3 && isValidYMD(y, m, d)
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

		hasStart := isISODateStr(inv.BillingStartDate)
		hasEnd := isISODateStr(inv.BillingEndDate)
		hasInvDate := isISODateStr(inv.InvoiceDate)
		if hasStart && hasEnd && inv.BillingStartDate > inv.BillingEndDate {
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_DATE_OUT_OF_PERIOD",
				Field:    "BILLING_START_DATE",
				Message:  fmt.Sprintf("invoice %s BILLING_START_DATE (%s) exceeds BILLING_END_DATE (%s)", inv.InvoiceNumber, inv.BillingStartDate, inv.BillingEndDate),
			})
		}
		if hasEnd && hasInvDate && inv.BillingEndDate > inv.InvoiceDate {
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
			var lineNet int64
			var netOK bool
			if strings.EqualFold(li.ChargeType, "F") && li.RateE4 == 0 && (li.BaseAmountRaw != "" || li.BaseAmountMinor != 0) {
				lineNet, netOK = AddInt64Checked(li.BaseAmountMinor, li.AdjustmentMinor)
			} else {
				lineNet, netOK = CalcLineTotalMinorChecked(li.UnitsE4, li.RateE4, li.AdjustmentMinor, ms, rounding)
			}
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
				diff, diffOK := SubInt64Checked(li.ReportedTotalMinor, expectedLineTotal)
				if !diffOK {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Code:     "ERR_DECIMAL_OVERFLOW",
						Line:     lineNo,
						Field:    "LINE_ITEM_TOTAL",
						Message:  fmt.Sprintf("line %d total delta overflows int64", li.LineNumber),
					})
				} else {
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
				var subTaxSum int64
				subTaxOverflow := false
				hasSubRate := false
				for _, lt := range li.Taxes {
					rateE10 := EffectiveTaxRateE10(lt.RateE10, lt.RateE6)
					if rateE10 != 0 {
						hasSubRate = true
						ltBase := taxBase
						if lt.TaxOnTax {
							var baseOK bool
							ltBase, baseOK = AddInt64Checked(taxBase, subTaxSum)
							if !baseOK {
								diags = append(diags, Diagnostic{
									Severity: "error",
									Code:     "ERR_DECIMAL_OVERFLOW",
									Line:     lineNo,
									Field:    "LINE_ITEM_TAX_TOTAL",
									Message:  fmt.Sprintf("line %d compound tax base overflows int64", li.LineNumber),
								})
								ltBase = taxBase
							}
						}
						expLT, ok := CalcTaxMinorE10Checked(ltBase, rateE10, rounding)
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
					} else if lt.TotalMinor != 0 {
						diags = append(diags, Diagnostic{
							Severity: "error",
							Code:     "ERR_LINE_TAX_MISMATCH",
							Line:     lineNo,
							Field:    "LINE_ITEM_TAX_TOTAL",
							Message: fmt.Sprintf("line %d (%s) tax %s: non-zero tax %s reported with 0 tax rate",
								li.LineNumber, cur, lt.Type,
								FormatMinor(lt.TotalMinor, ms)),
						})
					}
					var addOK bool
					subTaxSum, addOK = AddInt64Checked(subTaxSum, lt.TotalMinor)
					if !addOK {
						subTaxOverflow = true
					}
				}
				if subTaxOverflow {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Code:     "ERR_DECIMAL_OVERFLOW",
						Line:     lineNo,
						Field:    "LINE_ITEM_TAX_TOTAL",
						Message:  fmt.Sprintf("line %d sub-tax sum overflows int64", li.LineNumber),
					})
				} else if subTaxSum != li.TaxTotalMinor {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Code:     "ERR_LINE_TAX_MISMATCH",
						Line:     lineNo,
						Field:    "LINE_ITEM_TAX_TOTAL",
						Message: fmt.Sprintf("line %d (%s) tax: sum of sub-taxes (%s) != line tax_total (%s)",
							li.LineNumber, cur,
							FormatMinor(subTaxSum, ms),
							FormatMinor(li.TaxTotalMinor, ms)),
					})
				} else if !hasSubRate && li.TaxTotalMinor != 0 {
					diags = append(diags, Diagnostic{
						Severity: "error",
						Code:     "ERR_LINE_TAX_MISMATCH",
						Line:     lineNo,
						Field:    "LINE_ITEM_TAX_TOTAL",
						Message: fmt.Sprintf("line %d (%s) tax: non-zero tax %s reported with 0 tax rate",
							li.LineNumber, cur,
							FormatMinor(li.TaxTotalMinor, ms)),
					})
				}
			} else if rateE10 := EffectiveTaxRateE10(li.TaxRateE10, li.TaxRateE6); rateE10 != 0 {
				expTax, ok := CalcTaxMinorE10Checked(taxBase, rateE10, rounding)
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
			} else if li.TaxTotalMinor != 0 {
				diags = append(diags, Diagnostic{
					Severity: "error",
					Code:     "ERR_LINE_TAX_MISMATCH",
					Line:     lineNo,
					Field:    "LINE_ITEM_TAX_TOTAL",
					Message: fmt.Sprintf("line %d (%s) tax: non-zero tax %s reported with 0 tax rate",
						li.LineNumber, cur,
						FormatMinor(li.TaxTotalMinor, ms)),
				})
			}

			if hasStart && hasEnd && isISODateStr(li.Date) {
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

			var netAddOK, taxAddOK bool
			computedNetSum, netAddOK = AddInt64Checked(computedNetSum, lineReportedNet)
			computedTaxSum, taxAddOK = AddInt64Checked(computedTaxSum, li.TaxTotalMinor)
			if !netAddOK || !taxAddOK {
				diags = append(diags, Diagnostic{
					Severity: "error",
					Code:     "ERR_DECIMAL_OVERFLOW",
					Line:     lineNo,
					Field:    "INVOICE_TOTAL",
					Message:  fmt.Sprintf("invoice %s cumulative sum overflows int64", inv.InvoiceNumber),
				})
			}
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

		sameTaxCurrency := inv.InvoiceTaxCurrency == "" || strings.EqualFold(inv.InvoiceTaxCurrency, cur)
		if inv.ReportedHeaderTaxRaw != "" && sameTaxCurrency && inv.ReportedHeaderTaxMinor != taxTotal {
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
