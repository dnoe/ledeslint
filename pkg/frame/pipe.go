package frame

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Headers1998B defines the exact 24 canonical LEDES 1998B column names.
var Headers1998B = []string{
	"INVOICE_DATE",
	"INVOICE_NUMBER",
	"CLIENT_ID",
	"LAW_FIRM_MATTER_ID",
	"INVOICE_TOTAL",
	"BILLING_START_DATE",
	"BILLING_END_DATE",
	"INVOICE_DESCRIPTION",
	"LINE_ITEM_NUMBER",
	"EXP/FEE/INV_ADJ_TYPE",
	"LINE_ITEM_NUMBER_OF_UNITS",
	"LINE_ITEM_ADJUSTMENT_AMOUNT",
	"LINE_ITEM_TOTAL",
	"LINE_ITEM_DATE",
	"LINE_ITEM_TASK_CODE",
	"LINE_ITEM_EXPENSE_CODE",
	"LINE_ITEM_ACTIVITY_CODE",
	"TIMEKEEPER_ID",
	"LINE_ITEM_DESCRIPTION",
	"LAW_FIRM_ID",
	"LINE_ITEM_UNIT_COST",
	"TIMEKEEPER_NAME",
	"TIMEKEEPER_CLASSIFICATION",
	"CLIENT_MATTER_ID",
}

// Headers98BI defines the 51 canonical LEDES 98BI columns.
var Headers98BI = append(append([]string(nil), Headers1998B...),
	"PO_NUMBER",
	"CLIENT_TAX_ID",
	"MATTER_NAME",
	"INVOICE_TAX_TOTAL",
	"INVOICE_NET_TOTAL",
	"INVOICE_CURRENCY",
	"TIMEKEEPER_LAST_NAME",
	"TIMEKEEPER_FIRST_NAME",
	"ACCOUNT_TYPE",
	"LAW_FIRM_NAME",
	"LAW_FIRM_ADDRESS_1",
	"LAW_FIRM_ADDRESS_2",
	"LAW_FIRM_CITY",
	"LAW_FIRM_STATEorREGION",
	"LAW_FIRM_POSTCODE",
	"LAW_FIRM_COUNTRY",
	"CLIENT_NAME",
	"CLIENT_ADDRESS_1",
	"CLIENT_ADDRESS_2",
	"CLIENT_CITY",
	"CLIENT_STATEorREGION",
	"CLIENT_POSTCODE",
	"CLIENT_COUNTRY",
	"LINE_ITEM_TAX_RATE",
	"LINE_ITEM_TAX_TOTAL",
	"LINE_ITEM_TAX_TYPE",
	"INVOICE_REPORTED_TAX_TOTAL",
)

// Headers98BIV2 defines the 52 canonical LEDES 98BI V2 columns.
var Headers98BIV2 = append(append([]string(nil), Headers98BI...),
	"MATTER_TAX_ID",
)

const descColIndex = 18

// NormalizeDate converts YYYYMMDD to YYYY-MM-DD when valid 8-digit date, or returns trimmed input.
func NormalizeDate(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 8 {
		allDigits := true
		for i := 0; i < 8; i++ {
			if s[i] < '0' || s[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return s[0:4] + "-" + s[4:6] + "-" + s[6:8]
		}
	}
	return s
}

// CompactDate converts YYYY-MM-DD back to YYYYMMDD for pipe-delimited LEDES output.
func CompactDate(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		return s[0:4] + s[5:7] + s[8:10]
	}
	return s
}

func ParsePipeDocument(raw []byte, dialect Dialect, opts ParseOptions) (*Document, error) {
	doc := &Document{
		Dialect:  dialect,
		RawBytes: len(raw),
	}

	stripped, hadBOM := StripBOM(raw)
	doc.HadBOM = hadBOM
	if hadBOM && opts.RepairMojibake {
		doc.Repairs = append(doc.Repairs, "stripped UTF-8 BOM")
	}

	cleaned, encDiags, hadMojibake, encRepairs := ScanAndRepairEncoding(stripped, opts.RepairMojibake)
	doc.HadMojibake = hadMojibake
	doc.Diagnostics = append(doc.Diagnostics, encDiags...)
	doc.Repairs = append(doc.Repairs, encRepairs...)

	pos := 0
	lineNum := 0
	nextLine := func() (indexedLine, bool) {
		for pos < len(cleaned) {
			nl := bytes.IndexByte(cleaned[pos:], '\n')
			var lineBytes []byte
			if nl < 0 {
				lineBytes = cleaned[pos:]
				pos = len(cleaned)
			} else {
				lineBytes = cleaned[pos : pos+nl]
				pos += nl + 1
			}
			lineNum++
			lineBytes = bytes.TrimSuffix(lineBytes, []byte{'\r'})
			if len(bytes.TrimSpace(lineBytes)) == 0 {
				continue
			}
			return indexedLine{lineNum: lineNum, text: string(lineBytes)}, true
		}
		return indexedLine{}, false
	}

	verLn, ok := nextLine()
	if !ok {
		return nil, ErrMalformedHeader
	}
	verLine := strings.TrimSpace(verLn.text)

	expectedVer := "LEDES1998B[]"
	canonicalHeaders := Headers1998B
	switch dialect {
	case Dialect1998B:
		expectedVer = "LEDES1998B[]"
		canonicalHeaders = Headers1998B
	case Dialect98BI:
		expectedVer = "LEDES98BI[]"
		canonicalHeaders = Headers98BI
	case Dialect98BIV2:
		expectedVer = "LEDES98BI V2[]"
		canonicalHeaders = Headers98BIV2
	default:
		return nil, ErrUnknownDialect
	}

	if !strings.EqualFold(verLine, expectedVer) {
		return nil, fmt.Errorf("%w: expected %s", ErrMalformedHeader, expectedVer)
	}

	hdrLine, ok := nextLine()
	if !ok {
		return nil, fmt.Errorf("%w: missing column header row", ErrMalformedHeader)
	}
	if !strings.HasSuffix(strings.TrimSpace(hdrLine.text), "[]") {
		return nil, fmt.Errorf("%w: header row line %d must end with []", ErrMalformedHeader, hdrLine.lineNum)
	}
	hdrBody := strings.TrimSuffix(strings.TrimSpace(hdrLine.text), "[]")
	headers := strings.Split(hdrBody, "|")
	for i := range headers {
		headers[i] = strings.TrimSpace(headers[i])
	}
	doc.Headers = headers

	expectedCols := len(canonicalHeaders)
	if dialect == Dialect98BIV2 && len(headers) == len(Headers98BI) {
		// Some 98BI V2 emitters use 51 columns without MATTER_TAX_ID; validate count carefully.
		doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
			Severity: "warning",
			Code:     "WARN_HEADER_COL_COUNT",
			Line:     hdrLine.lineNum,
			Message:  fmt.Sprintf("LEDES98BI V2 header has %d columns (canonical V2 defines %d)", len(headers), len(Headers98BIV2)),
		})
		expectedCols = len(headers)
	} else if len(headers) != expectedCols {
		return nil, fmt.Errorf("%w: expected %d header columns for %s, got %d", ErrMalformedHeader, expectedCols, dialect, len(headers))
	}

	// Build column index map (case-insensitive)
	colIdx := make(map[string]int, len(headers))
	for i, h := range headers {
		colIdx[strings.ToUpper(h)] = i
	}
	// Verify required core columns exist
	for _, req := range []string{"INVOICE_NUMBER", "INVOICE_TOTAL", "LINE_ITEM_NUMBER", "LINE_ITEM_TOTAL", "LINE_ITEM_DESCRIPTION"} {
		if _, ok := colIdx[req]; !ok {
			return nil, fmt.Errorf("%w: missing required column %s", ErrMalformedHeader, req)
		}
	}

	invoiceMap := make(map[string]int)
	rounding := opts.Rounding
	if rounding == "" {
		rounding = RoundingHalfUp
	}

	maxInv, maxLines := EffectiveLimits(opts)
	totalLineItems := 0
	repairedPipeCount := 0
	for ln, ok := nextLine(); ok; ln, ok = nextLine() {
		trimmed := strings.TrimSpace(ln.text)
		if trimmed == "" {
			continue
		}
		totalLineItems++
		if totalLineItems > maxLines {
			return nil, fmt.Errorf("%w: line item count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
		}
		if !strings.HasSuffix(trimmed, "[]") {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_MISSING_ROW_TERMINATOR",
				Line:     ln.lineNum,
				Column:   len(trimmed) + 1,
				Message:  fmt.Sprintf("row at line %d missing trailing [] terminator", ln.lineNum),
			})
			continue
		}

		body := strings.TrimSuffix(trimmed, "[]")
		fields := strings.Split(body, "|")

		if len(fields) < expectedCols {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_ROW_TOO_FEW_COLUMNS",
				Line:     ln.lineNum,
				Message:  fmt.Sprintf("line %d has %d columns, expected %d", ln.lineNum, len(fields), expectedCols),
			})
			continue
		}

		if len(fields) > expectedCols {
			tailCols := expectedCols - (descColIndex + 1)
			if len(fields) > descColIndex+tailCols {
				// Anchor first 18 columns (0..17) and trailing tailCols columns to isolate stray pipes inside LINE_ITEM_DESCRIPTION (col 18).
				midEnd := len(fields) - tailCols
				// Column offset of the first stray pipe inside LINE_ITEM_DESCRIPTION (after field 18's first segment)
				colOffset := 1
				for f := 0; f <= descColIndex; f++ {
					colOffset += len(fields[f]) + 1
				}
				descParts := fields[descColIndex:midEnd]
				recovered := make([]string, 0, expectedCols)
				recovered = append(recovered, fields[:descColIndex]...)
				if opts.RepairPipes {
					cleanParts := make([]string, 0, len(descParts))
					for _, p := range descParts {
						if t := strings.TrimSpace(p); t != "" {
							cleanParts = append(cleanParts, t)
						}
					}
					recovered = append(recovered, strings.Join(cleanParts, " "))
					repairedPipeCount++
				} else {
					recovered = append(recovered, strings.Join(descParts, "|"))
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_UNESCAPED_PIPE_IN_DESCRIPTION",
						Line:     ln.lineNum,
						Column:   colOffset,
						Field:    "LINE_ITEM_DESCRIPTION",
						Message:  fmt.Sprintf("unescaped '|' character(s) inside LINE_ITEM_DESCRIPTION at line %d, col %d (%d extra pipes isolated via fixed-column anchoring)", ln.lineNum, colOffset, len(fields)-expectedCols),
					})
				}
				recovered = append(recovered, fields[midEnd:]...)
				fields = recovered
			}
		}

		get := func(name string) string {
			if i, ok := colIdx[name]; ok && i < len(fields) {
				return strings.TrimSpace(fields[i])
			}
			return ""
		}

		invNum := get("INVOICE_NUMBER")
		currency := strings.ToUpper(get("INVOICE_CURRENCY"))
		if currency == "" {
			currency = "USD"
		}
		minorScale := CurrencyMinorScale(currency)

		invIdx, exists := invoiceMap[invNum]
		if !exists {
			if len(doc.Invoices) >= maxInv {
				return nil, fmt.Errorf("%w: invoice count exceeds maximum (%d)", ErrPayloadTooLarge, maxInv)
			}
			invTotalRaw := get("INVOICE_TOTAL")
			invTotalMinor, err := ParseMinor(invTotalRaw, minorScale)
			if err != nil && invTotalRaw != "" {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_INVALID_DECIMAL",
					Line:     ln.lineNum,
					Field:    "INVOICE_TOTAL",
					Message:  fmt.Sprintf("invalid INVOICE_TOTAL %q: %v", invTotalRaw, err),
				})
			}
			netRaw := get("INVOICE_NET_TOTAL")
			var netMinor int64
			if netRaw != "" {
				var nErr error
				netMinor, nErr = ParseMinor(netRaw, minorScale)
				if nErr != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    "INVOICE_NET_TOTAL",
						Message:  fmt.Sprintf("invalid INVOICE_NET_TOTAL %q: %v", netRaw, nErr),
					})
				}
			}
			taxField := "INVOICE_TAX_TOTAL"
			taxRaw := get("INVOICE_TAX_TOTAL")
			if taxRaw == "" {
				taxRaw = get("INVOICE_REPORTED_TAX_TOTAL")
				if taxRaw != "" {
					taxField = "INVOICE_REPORTED_TAX_TOTAL"
				}
			}
			var taxMinor int64
			if taxRaw != "" {
				var txErr error
				taxMinor, txErr = ParseMinor(taxRaw, minorScale)
				if txErr != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    taxField,
						Message:  fmt.Sprintf("invalid %s %q: %v", taxField, taxRaw, txErr),
					})
				}
			}

			inv := Invoice{
				InvoiceNumber:         invNum,
				InvoiceDate:           NormalizeDate(get("INVOICE_DATE")),
				BillingStartDate:      NormalizeDate(get("BILLING_START_DATE")),
				BillingEndDate:        NormalizeDate(get("BILLING_END_DATE")),
				Description:           get("INVOICE_DESCRIPTION"),
				Currency:              currency,
				MinorScale:            minorScale,
				ClientID:              get("CLIENT_ID"),
				ClientName:            get("CLIENT_NAME"),
				ClientTaxID:           get("CLIENT_TAX_ID"),
				ClientAddress1:        get("CLIENT_ADDRESS_1"),
				ClientAddress2:        get("CLIENT_ADDRESS_2"),
				ClientCity:            get("CLIENT_CITY"),
				ClientState:           get("CLIENT_STATEORREGION"),
				ClientPostcode:        get("CLIENT_POSTCODE"),
				ClientCountry:         get("CLIENT_COUNTRY"),
				LawFirmID:             get("LAW_FIRM_ID"),
				LawFirmName:           get("LAW_FIRM_NAME"),
				LawFirmRegNum:         get("LAW_FIRM_REG_NUM"),
				LawFirmAddress1:       get("LAW_FIRM_ADDRESS_1"),
				LawFirmAddress2:       get("LAW_FIRM_ADDRESS_2"),
				LawFirmCity:           get("LAW_FIRM_CITY"),
				LawFirmState:          get("LAW_FIRM_STATEORREGION"),
				LawFirmPostcode:       get("LAW_FIRM_POSTCODE"),
				LawFirmCountry:        get("LAW_FIRM_COUNTRY"),
				LawFirmMatterID:       get("LAW_FIRM_MATTER_ID"),
				ClientMatterID:        get("CLIENT_MATTER_ID"),
				MatterName:            get("MATTER_NAME"),
				MatterTaxID:           get("MATTER_TAX_ID"),
				PONumber:              get("PO_NUMBER"),
				AccountType:           get("ACCOUNT_TYPE"),
				ReportedTotalMinor:    invTotalMinor,
				ReportedTotalRaw:      invTotalRaw,
				ReportedNetTotalMinor: netMinor,
				ReportedTaxTotalMinor: taxMinor,
			}
			doc.Invoices = append(doc.Invoices, inv)
			invIdx = len(doc.Invoices) - 1
			invoiceMap[invNum] = invIdx
		} else {
			// Check repeated INVOICE_TOTAL consistency across rows of the same invoice
			invTotalRaw := get("INVOICE_TOTAL")
			if invTotalRaw != "" {
				invTotalMinor, err := ParseMinor(invTotalRaw, doc.Invoices[invIdx].MinorScale)
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    "INVOICE_TOTAL",
						Message:  fmt.Sprintf("invalid INVOICE_TOTAL %q: %v", invTotalRaw, err),
					})
				} else if invTotalMinor != doc.Invoices[invIdx].ReportedTotalMinor {
					doc.Invoices[invIdx].ReportedTotalConflict = true
				}
			}
		}

		curInv := &doc.Invoices[invIdx]
		ms := curInv.MinorScale

		lineNumRaw := get("LINE_ITEM_NUMBER")
		lineNum, _ := strconv.Atoi(lineNumRaw)

		unitsRaw := get("LINE_ITEM_NUMBER_OF_UNITS")
		unitsE4, uErr := ParseScaledE4(unitsRaw)
		if uErr != nil && unitsRaw != "" {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_INVALID_DECIMAL",
				Line:     ln.lineNum,
				Field:    "LINE_ITEM_NUMBER_OF_UNITS",
				Message:  fmt.Sprintf("invalid LINE_ITEM_NUMBER_OF_UNITS %q: %v", unitsRaw, uErr),
			})
		}

		rateRaw := get("LINE_ITEM_UNIT_COST")
		rateE4, rErr := ParseScaledE4(rateRaw)
		if rErr != nil && rateRaw != "" {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_INVALID_DECIMAL",
				Line:     ln.lineNum,
				Field:    "LINE_ITEM_UNIT_COST",
				Message:  fmt.Sprintf("invalid LINE_ITEM_UNIT_COST %q: %v", rateRaw, rErr),
			})
		}

		adjRaw := get("LINE_ITEM_ADJUSTMENT_AMOUNT")
		var adjMinor int64
		if adjRaw != "" {
			var aErr error
			adjMinor, aErr = ParseMinor(adjRaw, ms)
			if aErr != nil {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_INVALID_DECIMAL",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_ADJUSTMENT_AMOUNT",
					Message:  fmt.Sprintf("invalid LINE_ITEM_ADJUSTMENT_AMOUNT %q: %v", adjRaw, aErr),
				})
			}
		}

		totRaw := get("LINE_ITEM_TOTAL")
		totMinor, tErr := ParseMinor(totRaw, ms)
		if tErr != nil && totRaw != "" {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_INVALID_DECIMAL",
				Line:     ln.lineNum,
				Field:    "LINE_ITEM_TOTAL",
				Message:  fmt.Sprintf("invalid LINE_ITEM_TOTAL %q: %v", totRaw, tErr),
			})
		}

		var taxRateE6, taxTotMinor int64
		taxRateRaw := get("LINE_ITEM_TAX_RATE")
		if taxRateRaw != "" {
			var trErr error
			taxRateE6, trErr = ParseScaledE6(taxRateRaw)
			if trErr != nil {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_INVALID_DECIMAL",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_TAX_RATE",
					Message:  fmt.Sprintf("invalid LINE_ITEM_TAX_RATE %q: %v", taxRateRaw, trErr),
				})
			}
		}
		taxTotRaw := get("LINE_ITEM_TAX_TOTAL")
		if taxTotRaw != "" {
			var ttErr error
			taxTotMinor, ttErr = ParseMinor(taxTotRaw, ms)
			if ttErr != nil {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_INVALID_DECIMAL",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_TAX_TOTAL",
					Message:  fmt.Sprintf("invalid LINE_ITEM_TAX_TOTAL %q: %v", taxTotRaw, ttErr),
				})
			}
		}

		computedTot := CalcLineTotalMinor(unitsE4, rateE4, adjMinor, ms, rounding)

		descColOffset := 1
		for f := 0; f < descColIndex && f < len(fields); f++ {
			descColOffset += len(fields[f]) + 1
		}

		li := LineItem{
			RowIndex:           ln.lineNum,
			LineNumber:         lineNum,
			LineNumberRaw:      lineNumRaw,
			Type:               strings.ToUpper(get("EXP/FEE/INV_ADJ_TYPE")),
			Date:               NormalizeDate(get("LINE_ITEM_DATE")),
			UnitsE4:            unitsE4,
			UnitsRaw:           unitsRaw,
			RateE4:             rateE4,
			RateRaw:            rateRaw,
			AdjustmentMinor:    adjMinor,
			AdjustmentRaw:      adjRaw,
			ReportedTotalMinor: totMinor,
			TotalRaw:           totRaw,
			ComputedTotalMinor: computedTot,
			TaskCode:           strings.ToUpper(get("LINE_ITEM_TASK_CODE")),
			ExpenseCode:        strings.ToUpper(get("LINE_ITEM_EXPENSE_CODE")),
			ActivityCode:       strings.ToUpper(get("LINE_ITEM_ACTIVITY_CODE")),
			TimekeeperID:       get("TIMEKEEPER_ID"),
			TimekeeperName:     get("TIMEKEEPER_NAME"),
			TimekeeperFirst:    get("TIMEKEEPER_FIRST_NAME"),
			TimekeeperLast:     get("TIMEKEEPER_LAST_NAME"),
			TimekeeperClass:    strings.ToUpper(get("TIMEKEEPER_CLASSIFICATION")),
			Description:        get("LINE_ITEM_DESCRIPTION"),
			DescColOffset:      descColOffset,
			TaxRateE6:          taxRateE6,
			TaxRateRaw:         taxRateRaw,
			TaxTotalMinor:      taxTotMinor,
			TaxTotalRaw:        taxTotRaw,
			TaxType:            strings.ToUpper(get("LINE_ITEM_TAX_TYPE")),
			RawFields:          fields,
		}
		curInv.LineItems = append(curInv.LineItems, li)
		curInv.ComputedNetMinor += totMinor
		curInv.ComputedTaxMinor += taxTotMinor
	}

	if repairedPipeCount > 0 {
		doc.Repairs = append(doc.Repairs, fmt.Sprintf("sanitized unescaped '|' characters in %d line description(s)", repairedPipeCount))
	}

	if len(doc.Invoices) == 0 && len(doc.Diagnostics) == 0 {
		return nil, ErrTruncatedRow
	}

	return doc, nil
}

// FormatPipeDocument serializes a Document into deterministic 1998B, 98BI, or 98BI V2 text.
func FormatPipeDocument(doc *Document, target Dialect) ([]byte, error) {
	if doc == nil {
		return nil, ErrUnknownDialect
	}
	var ver string
	var hdrs []string
	switch target {
	case Dialect1998B:
		ver = "LEDES1998B[]"
		hdrs = Headers1998B
	case Dialect98BI:
		ver = "LEDES98BI[]"
		hdrs = Headers98BI
	case Dialect98BIV2:
		ver = "LEDES98BI V2[]"
		hdrs = Headers98BIV2
	default:
		return nil, fmt.Errorf("unsupported pipe target dialect %q", target)
	}

	sanitizeField := func(s string) string {
		s = strings.ReplaceAll(s, "|", " ")
		s = strings.ReplaceAll(s, "\r", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		s = strings.ReplaceAll(s, "[]", "")
		if target == Dialect1998B {
			cleaned, _, _, _ := ScanAndRepairEncoding([]byte(s), true)
			s = string(cleaned)
		}
		return strings.TrimSpace(s)
	}

	var buf bytes.Buffer
	buf.WriteString(ver)
	buf.WriteByte('\n')
	buf.WriteString(strings.Join(hdrs, "|"))
	buf.WriteString("[]\n")

	for _, inv := range doc.Invoices {
		ms := inv.MinorScale
		if ms == 0 && inv.Currency != "" {
			ms = CurrencyMinorScale(inv.Currency)
		} else if inv.Currency == "" {
			ms = 2
		}
		cur := inv.Currency
		if cur == "" {
			cur = "USD"
		}
		invTot := inv.ReportedTotalMinor
		if invTot == 0 && len(inv.LineItems) > 0 {
			for _, li := range inv.LineItems {
				invTot += li.ReportedTotalMinor + li.TaxTotalMinor
			}
		}

		for idx, li := range inv.LineItems {
			lineNum := li.LineNumber
			if lineNum <= 0 {
				lineNum = idx + 1
			}
			unitsStr := li.UnitsRaw
			if unitsStr == "" {
				unitsStr = FormatScaledE4(li.UnitsE4)
			}
			rateStr := li.RateRaw
			if rateStr == "" {
				rateStr = FormatScaledE4(li.RateE4)
			}
			adjStr := li.AdjustmentRaw
			if adjStr == "" {
				adjStr = FormatMinor(li.AdjustmentMinor, ms)
			}
			totStr := li.TotalRaw
			if totStr == "" {
				totStr = FormatMinor(li.ReportedTotalMinor, ms)
			}

			row := make([]string, len(hdrs))
			row[0] = CompactDate(inv.InvoiceDate)
			row[1] = sanitizeField(inv.InvoiceNumber)
			row[2] = sanitizeField(inv.ClientID)
			row[3] = sanitizeField(inv.LawFirmMatterID)
			row[4] = FormatMinor(invTot, ms)
			row[5] = CompactDate(inv.BillingStartDate)
			row[6] = CompactDate(inv.BillingEndDate)
			row[7] = sanitizeField(inv.Description)
			row[8] = strconv.Itoa(lineNum)
			row[9] = sanitizeField(li.Type)
			row[10] = unitsStr
			row[11] = adjStr
			row[12] = totStr
			row[13] = CompactDate(li.Date)
			row[14] = sanitizeField(li.TaskCode)
			row[15] = sanitizeField(li.ExpenseCode)
			row[16] = sanitizeField(li.ActivityCode)
			row[17] = sanitizeField(li.TimekeeperID)
			row[18] = sanitizeField(li.Description)
			row[19] = sanitizeField(inv.LawFirmID)
			row[20] = rateStr
			row[21] = sanitizeField(li.TimekeeperName)
			row[22] = sanitizeField(li.TimekeeperClass)
			row[23] = sanitizeField(inv.ClientMatterID)

			if len(hdrs) >= 51 {
				row[24] = sanitizeField(inv.PONumber)
				row[25] = sanitizeField(inv.ClientTaxID)
				row[26] = sanitizeField(inv.MatterName)
				row[27] = FormatMinor(inv.ComputedTaxMinor, ms)
				row[28] = FormatMinor(inv.ComputedNetMinor, ms)
				row[29] = sanitizeField(cur)
				row[30] = sanitizeField(li.TimekeeperLast)
				row[31] = sanitizeField(li.TimekeeperFirst)
				row[32] = sanitizeField(inv.AccountType)
				row[33] = sanitizeField(inv.LawFirmName)
				row[34] = sanitizeField(inv.LawFirmAddress1)
				row[35] = sanitizeField(inv.LawFirmAddress2)
				row[36] = sanitizeField(inv.LawFirmCity)
				row[37] = sanitizeField(inv.LawFirmState)
				row[38] = sanitizeField(inv.LawFirmPostcode)
				row[39] = sanitizeField(inv.LawFirmCountry)
				row[40] = sanitizeField(inv.ClientName)
				row[41] = sanitizeField(inv.ClientAddress1)
				row[42] = sanitizeField(inv.ClientAddress2)
				row[43] = sanitizeField(inv.ClientCity)
				row[44] = sanitizeField(inv.ClientState)
				row[45] = sanitizeField(inv.ClientPostcode)
				row[46] = sanitizeField(inv.ClientCountry)
				if li.TaxRateRaw != "" {
					row[47] = li.TaxRateRaw
				} else if li.TaxRateE6 != 0 {
					row[47] = FormatScaledE6(li.TaxRateE6)
				}
				if li.TaxTotalRaw != "" {
					row[48] = li.TaxTotalRaw
				} else if li.TaxTotalMinor != 0 || li.TaxRateE6 != 0 {
					row[48] = FormatMinor(li.TaxTotalMinor, ms)
				}
				row[49] = sanitizeField(li.TaxType)
				row[50] = FormatMinor(inv.ReportedTaxTotalMinor, ms)
			}
			if len(hdrs) >= 52 {
				row[51] = sanitizeField(firstNonEmptyStr(inv.MatterTaxID, inv.LawFirmRegNum))
			}

			buf.WriteString(strings.Join(row, "|"))
			buf.WriteString("[]\n")
		}
	}

	return buf.Bytes(), nil
}

type indexedLine struct {
	lineNum int
	text    string
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
