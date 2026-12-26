package frame

import (
	"bytes"
	"fmt"
	"math"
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
	"INVOICE_TAX_CURRENCY",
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
	var pushback *indexedLine
	nextPhysicalLine := func() (indexedLine, bool) {
		if pushback != nil {
			ln := *pushback
			pushback = nil
			return ln, true
		}
		for pos < len(cleaned) {
			nl := bytes.IndexAny(cleaned[pos:], "\r\n")
			var lineBytes []byte
			if nl < 0 {
				lineBytes = cleaned[pos:]
				pos = len(cleaned)
			} else {
				lineBytes = cleaned[pos : pos+nl]
				delim := cleaned[pos+nl]
				pos += nl + 1
				if delim == '\r' && pos < len(cleaned) && cleaned[pos] == '\n' {
					pos++
				}
			}
			lineNum++
			if len(bytes.TrimSpace(lineBytes)) == 0 {
				continue
			}
			return indexedLine{lineNum: lineNum, text: string(lineBytes)}, true
		}
		return indexedLine{}, false
	}

	verLn, ok := nextPhysicalLine()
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

	hdrLine, ok := nextPhysicalLine()
	if !ok {
		return nil, fmt.Errorf("%w: missing column header row", ErrMalformedHeader)
	}
	if !strings.HasSuffix(strings.TrimSpace(hdrLine.text), "[]") {
		return nil, fmt.Errorf("%w: header row line %d must end with []", ErrMalformedHeader, hdrLine.lineNum)
	}
	hdrBody := strings.TrimSuffix(strings.TrimSpace(hdrLine.text), "[]")
	if strings.Count(hdrBody, "|") > len(canonicalHeaders)+64 {
		return nil, fmt.Errorf("%w: excessive pipe delimiters in header", ErrPayloadTooLarge)
	}
	headers := strings.Split(hdrBody, "|")
	for i := range headers {
		headers[i] = strings.TrimSpace(headers[i])
	}
	doc.Headers = headers

	expectedCols := len(canonicalHeaders)
	if dialect == Dialect98BIV2 && len(headers) == len(Headers98BI) {
		// Some 98BI V2 emitters use 51 columns without INVOICE_TAX_CURRENCY; validate count carefully.
		doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
			Severity: "warning",
			Code:     "WARN_HEADER_COL_COUNT",
			Line:     hdrLine.lineNum,
			Message:  fmt.Sprintf("LEDES98BI V2 header has %d columns (canonical V2 defines %d)", len(headers), len(Headers98BIV2)),
		})
		expectedCols = len(headers)
	} else if dialect == Dialect98BI && len(headers) == len(Headers98BI)-1 {
		// Legacy 98BI V1 defines 50 columns ending at LINE_ITEM_TAX_TYPE.
		doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
			Severity: "warning",
			Code:     "WARN_HEADER_COL_COUNT",
			Line:     hdrLine.lineNum,
			Message:  fmt.Sprintf("LEDES98BI header has %d columns (extended 98BI defines %d)", len(headers), len(Headers98BI)),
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
	// Validate canonical header names and positional order.
	headerMismatch := false
	for i := 0; i < len(headers) && i < len(canonicalHeaders); i++ {
		if dialect == Dialect98BIV2 && i == 51 && strings.EqualFold(headers[i], "MATTER_TAX_ID") {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "warning",
				Code:     "WARN_DEPRECATED_COLUMN",
				Line:     hdrLine.lineNum,
				Column:   i + 1,
				Field:    "MATTER_TAX_ID",
				Message:  "header column MATTER_TAX_ID is deprecated; LEDES 98BI V2 column 52 is INVOICE_TAX_CURRENCY",
			})
			continue
		}
		if !strings.EqualFold(headers[i], canonicalHeaders[i]) {
			headerMismatch = true
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_MALFORMED_HEADER",
				Line:     hdrLine.lineNum,
				Column:   i + 1,
				Field:    canonicalHeaders[i],
				Message:  fmt.Sprintf("header column %d is %q, expected %s", i+1, previewDiagStr(headers[i]), canonicalHeaders[i]),
			})
		}
	}

	type invoiceKey struct {
		lawFirmID string
		clientID  string
		invNum    string
	}
	type headerSnapshot struct {
		invDate     string
		startDate   string
		endDate     string
		currency    string
		netRaw      string
		taxRaw      string
		headerTax   string
		taxCurrency string
		conflictMap map[string]bool
	}
	invoiceMap := make(map[invoiceKey]int)
	invSnapshots := make(map[int]*headerSnapshot)
	seenLineNums := make(map[int]map[int]bool)
	descIdx, hasDescCol := colIdx["LINE_ITEM_DESCRIPTION"]
	if !hasDescCol {
		descIdx = descColIndex
	}
	rounding := opts.Rounding
	if rounding == "" {
		rounding = RoundingHalfUp
	}

	maxInv, maxLines := EffectiveLimits(opts)
	totalLineItems := 0
	repairedPipeCount := 0
	taxInclusive := IsTaxInclusiveDialect(dialect)

	checkDateField := func(lineNo int, field, raw string) string {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return ""
		}
		if !isValidCompactDate(trimmed) {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_INVALID_DATE",
				Line:     lineNo,
				Field:    field,
				Message:  fmt.Sprintf("invalid %s %q (expected YYYYMMDD calendar date)", field, previewDiagStr(trimmed)),
			})
			return trimmed
		}
		return NormalizeDate(trimmed)
	}
	requireNonEmpty := func(lineNo int, field, val string) {
		if strings.TrimSpace(val) == "" {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_MISSING_REQUIRED_FIELD",
				Line:     lineNo,
				Field:    field,
				Message:  fmt.Sprintf("missing required field %s at line %d", field, lineNo),
			})
		}
	}

	const maxMultilineJoinLines = 64
	const maxMultilineRecordBytes = 256 * 1024

	looksLikeRowStart := func(s string) bool {
		if len(s) < 9 || s[8] != '|' {
			return false
		}
		for i := 0; i < 8; i++ {
			if s[i] < '0' || s[i] > '9' {
				return false
			}
		}
		return strings.Count(s, "|") >= 3
	}
	isDigits8 := func(s string) bool {
		if len(s) != 8 {
			return false
		}
		for i := 0; i < 8; i++ {
			if s[i] < '0' || s[i] > '9' {
				return false
			}
		}
		return true
	}
	isPosInt := func(s string) bool {
		if s == "" {
			return false
		}
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return false
			}
		}
		n, err := strconv.Atoi(s)
		return err == nil && n > 0
	}

	for ln, ok := nextPhysicalLine(); ok; ln, ok = nextPhysicalLine() {
		trimmed := strings.TrimSpace(ln.text)
		if trimmed == "" {
			continue
		}
		totalLineItems++
		if totalLineItems > maxLines {
			return nil, fmt.Errorf("%w: line item count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
		}
		if !strings.HasSuffix(trimmed, "[]") || strings.Count(trimmed, "|") < expectedCols-1 {
			var acc strings.Builder
			acc.Grow(len(trimmed) + 128)
			acc.WriteString(trimmed)
			accPipes := strings.Count(trimmed, "|")
			accEndsBrackets := strings.HasSuffix(trimmed, "[]")
			joined := 1
			terminated := accEndsBrackets
			for joined < maxMultilineJoinLines && acc.Len() < maxMultilineRecordBytes {
				if accEndsBrackets && accPipes >= expectedCols-1 {
					terminated = true
					break
				}
				nxt, hasNext := nextPhysicalLine()
				if !hasNext {
					break
				}
				nxtTrimmed := strings.TrimSpace(nxt.text)
				if nxtTrimmed == "" {
					continue
				}
				nxtPipes := strings.Count(nxtTrimmed, "|")
				nxtEndsBrackets := strings.HasSuffix(nxtTrimmed, "[]")
				// Stop joining before swallowing a subsequent LEDES row:
				// if acc already ends with "[]", it is a terminated (possibly short) row — never join across [].
				// Otherwise stop if nxt starts a new row or is itself a complete []-terminated row.
				if accEndsBrackets ||
					(accPipes >= expectedCols-1 &&
						(looksLikeRowStart(nxtTrimmed) || (nxtEndsBrackets && nxtPipes >= expectedCols-1))) ||
					looksLikeRowStart(nxtTrimmed) {
					nxtCopy := nxt
					pushback = &nxtCopy
					break
				}
				acc.WriteByte(' ')
				acc.WriteString(nxtTrimmed)
				accPipes += nxtPipes
				accEndsBrackets = nxtEndsBrackets
				joined++
				terminated = accEndsBrackets
				if terminated && accPipes >= expectedCols-1 {
					break
				}
			}
			if !terminated {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_MISSING_ROW_TERMINATOR",
					Line:     ln.lineNum,
					Column:   len(trimmed) + 1,
					Message:  fmt.Sprintf("row at line %d missing trailing [] terminator", ln.lineNum),
				})
				continue
			}
			trimmed = acc.String()
		}

		body := strings.TrimSuffix(trimmed, "[]")
		if strings.Count(body, "|") > expectedCols+64 {
			return nil, fmt.Errorf("%w: excessive pipe delimiters", ErrPayloadTooLarge)
		}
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
			tailCols := expectedCols - (descIdx + 1)
			if headerMismatch || descIdx != descColIndex || tailCols < 5 || len(fields) <= descIdx+tailCols {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_ROW_TOO_MANY_COLUMNS",
					Line:     ln.lineNum,
					Message:  fmt.Sprintf("line %d has %d columns, expected %d", ln.lineNum, len(fields), expectedCols),
				})
				continue
			}
			if tailCols >= 5 && len(fields) > descIdx+tailCols {
				// Anchor columns before descIdx and trailing tailCols columns to isolate stray pipes inside LINE_ITEM_DESCRIPTION.
				midEnd := len(fields) - tailCols
				if midEnd+1 >= len(fields) {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_ROW_TOO_MANY_COLUMNS",
						Line:     ln.lineNum,
						Message:  fmt.Sprintf("line %d has %d columns, expected %d", ln.lineNum, len(fields), expectedCols),
					})
					continue
				}
				invDateAnchor := strings.TrimSpace(fields[0])
				lineNumAnchor := strings.TrimSpace(fields[8])
				typeAnchor := strings.ToUpper(strings.TrimSpace(fields[9]))
				lineTotalAnchor := strings.TrimSpace(fields[12])
				lineDateAnchor := strings.TrimSpace(fields[13])
				rateAnchor := strings.TrimSpace(fields[midEnd+1])

				anchorsValid := (invDateAnchor == "" || isDigits8(invDateAnchor)) &&
					(lineNumAnchor == "" || isPosInt(lineNumAnchor)) &&
					(typeAnchor == "" || typeAnchor == "F" || typeAnchor == "E" || typeAnchor == "IF" || typeAnchor == "IE") &&
					(lineDateAnchor == "" || isDigits8(lineDateAnchor)) &&
					rateAnchor != ""
				if anchorsValid && lineTotalAnchor != "" {
					if _, err := ParseDecimalScaled(lineTotalAnchor, 4); err != nil {
						anchorsValid = false
					}
				}
				if anchorsValid {
					if _, err := ParseScaledE4(rateAnchor); err != nil {
						anchorsValid = false
					}
				}

				if !anchorsValid {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_ROW_TOO_MANY_COLUMNS",
						Line:     ln.lineNum,
						Message:  fmt.Sprintf("line %d has %d columns, expected %d (unescaped '|' outside LINE_ITEM_DESCRIPTION shifted anchor columns)", ln.lineNum, len(fields), expectedCols),
					})
					continue
				}

				// Column offset of the first stray pipe inside LINE_ITEM_DESCRIPTION (after descIdx's first segment)
				colOffset := 1
				for f := 0; f <= descIdx; f++ {
					colOffset += len(fields[f]) + 1
				}
				descParts := fields[descIdx:midEnd]
				recovered := make([]string, 0, expectedCols)
				recovered = append(recovered, fields[:descIdx]...)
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
		requireNonEmpty(ln.lineNum, "INVOICE_NUMBER", invNum)
		rawCurrency := strings.ToUpper(get("INVOICE_CURRENCY"))
		if rawCurrency != "" && !IsValidISOCurrency(rawCurrency) {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_INVALID_CURRENCY",
				Line:     ln.lineNum,
				Field:    "INVOICE_CURRENCY",
				Message:  fmt.Sprintf("invalid ISO 4217 INVOICE_CURRENCY %q at line %d", previewDiagStr(rawCurrency), ln.lineNum),
			})
		}
		currency := rawCurrency
		if currency == "" {
			currency = "USD"
		}
		minorScale := CurrencyMinorScale(currency)

		invDateRaw := get("INVOICE_DATE")
		requireNonEmpty(ln.lineNum, "INVOICE_DATE", invDateRaw)
		invDateNorm := checkDateField(ln.lineNum, "INVOICE_DATE", invDateRaw)

		clientID := get("CLIENT_ID")
		requireNonEmpty(ln.lineNum, "CLIENT_ID", clientID)
		lawFirmID := get("LAW_FIRM_ID")
		requireNonEmpty(ln.lineNum, "LAW_FIRM_ID", lawFirmID)
		lfMatterID := get("LAW_FIRM_MATTER_ID")
		requireNonEmpty(ln.lineNum, "LAW_FIRM_MATTER_ID", lfMatterID)

		iKey := invoiceKey{lawFirmID: lawFirmID, clientID: clientID, invNum: invNum}
		invIdx, exists := invoiceMap[iKey]
		if !exists {
			if len(doc.Invoices) >= maxInv {
				return nil, fmt.Errorf("%w: invoice count exceeds maximum (%d)", ErrPayloadTooLarge, maxInv)
			}
			startNorm := checkDateField(ln.lineNum, "BILLING_START_DATE", get("BILLING_START_DATE"))
			endNorm := checkDateField(ln.lineNum, "BILLING_END_DATE", get("BILLING_END_DATE"))

			invTotalRaw := get("INVOICE_TOTAL")
			var invTotalMinor int64
			if invTotalRaw == "" {
				requireNonEmpty(ln.lineNum, "INVOICE_TOTAL", invTotalRaw)
			} else {
				var err error
				invTotalMinor, err = ParseMinor(invTotalRaw, minorScale)
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    "INVOICE_TOTAL",
						Message:  fmt.Sprintf("invalid INVOICE_TOTAL %q: %v", previewDiagStr(invTotalRaw), err),
					})
				}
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
						Message:  fmt.Sprintf("invalid INVOICE_NET_TOTAL %q: %v", previewDiagStr(netRaw), nErr),
					})
				}
			}

			taxRaw := get("INVOICE_TAX_TOTAL")
			var taxMinor int64
			if taxRaw != "" {
				var txErr error
				taxMinor, txErr = ParseMinor(taxRaw, minorScale)
				if txErr != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    "INVOICE_TAX_TOTAL",
						Message:  fmt.Sprintf("invalid INVOICE_TAX_TOTAL %q: %v", previewDiagStr(taxRaw), txErr),
					})
				}
			}

			invTaxCur := strings.ToUpper(get("INVOICE_TAX_CURRENCY"))
			taxCurScale := minorScale
			if invTaxCur != "" {
				if !IsValidISOCurrency(invTaxCur) {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_CURRENCY",
						Line:     ln.lineNum,
						Field:    "INVOICE_TAX_CURRENCY",
						Message:  fmt.Sprintf("invalid ISO 4217 INVOICE_TAX_CURRENCY %q at line %d", previewDiagStr(invTaxCur), ln.lineNum),
					})
				}
				taxCurScale = CurrencyMinorScale(invTaxCur)
			}
			repHeaderTaxRaw := get("INVOICE_REPORTED_TAX_TOTAL")
			var repHeaderTaxMinor int64
			if repHeaderTaxRaw != "" {
				var rtxErr error
				repHeaderTaxMinor, rtxErr = ParseMinor(repHeaderTaxRaw, taxCurScale)
				if rtxErr != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    "INVOICE_REPORTED_TAX_TOTAL",
						Message:  fmt.Sprintf("invalid INVOICE_REPORTED_TAX_TOTAL %q: %v", previewDiagStr(repHeaderTaxRaw), rtxErr),
					})
				} else if taxRaw == "" && (invTaxCur == "" || invTaxCur == currency) {
					taxMinor = repHeaderTaxMinor
					taxRaw = repHeaderTaxRaw
				}
			}

			inv := Invoice{
				InvoiceNumber:          invNum,
				InvoiceDate:            invDateNorm,
				BillingStartDate:       startNorm,
				BillingEndDate:         endNorm,
				Description:            get("INVOICE_DESCRIPTION"),
				Currency:               currency,
				MinorScale:             minorScale,
				ClientID:               clientID,
				ClientName:             get("CLIENT_NAME"),
				ClientTaxID:            get("CLIENT_TAX_ID"),
				ClientAddress1:         get("CLIENT_ADDRESS_1"),
				ClientAddress2:         get("CLIENT_ADDRESS_2"),
				ClientCity:             get("CLIENT_CITY"),
				ClientState:            get("CLIENT_STATEORREGION"),
				ClientPostcode:         get("CLIENT_POSTCODE"),
				ClientCountry:          get("CLIENT_COUNTRY"),
				LawFirmID:              lawFirmID,
				LawFirmName:            get("LAW_FIRM_NAME"),
				LawFirmRegNum:          get("LAW_FIRM_REG_NUM"),
				LawFirmAddress1:        get("LAW_FIRM_ADDRESS_1"),
				LawFirmAddress2:        get("LAW_FIRM_ADDRESS_2"),
				LawFirmCity:            get("LAW_FIRM_CITY"),
				LawFirmState:           get("LAW_FIRM_STATEORREGION"),
				LawFirmPostcode:        get("LAW_FIRM_POSTCODE"),
				LawFirmCountry:         get("LAW_FIRM_COUNTRY"),
				LawFirmMatterID:        lfMatterID,
				ClientMatterID:         get("CLIENT_MATTER_ID"),
				MatterName:             get("MATTER_NAME"),
				MatterTaxID:            get("MATTER_TAX_ID"),
				InvoiceTaxCurrency:     invTaxCur,
				PONumber:               get("PO_NUMBER"),
				AccountType:            get("ACCOUNT_TYPE"),
				ReportedTotalMinor:     invTotalMinor,
				ReportedTotalRaw:       invTotalRaw,
				ReportedNetTotalMinor:  netMinor,
				ReportedNetTotalRaw:    netRaw,
				ReportedTaxTotalMinor:  taxMinor,
				ReportedTaxTotalRaw:    taxRaw,
				ReportedHeaderTaxMinor: repHeaderTaxMinor,
				ReportedHeaderTaxRaw:   repHeaderTaxRaw,
			}
			doc.Invoices = append(doc.Invoices, inv)
			invIdx = len(doc.Invoices) - 1
			invoiceMap[iKey] = invIdx
			invSnapshots[invIdx] = &headerSnapshot{
				invDate:     invDateNorm,
				startDate:   startNorm,
				endDate:     endNorm,
				currency:    rawCurrency,
				netRaw:      netRaw,
				taxRaw:      taxRaw,
				headerTax:   repHeaderTaxRaw,
				taxCurrency: invTaxCur,
				conflictMap: make(map[string]bool),
			}
			seenLineNums[invIdx] = make(map[int]bool)
		} else {
			// Check repeated INVOICE_TOTAL and header field consistency across rows of the same invoice.
			invTotalRaw := get("INVOICE_TOTAL")
			if invTotalRaw == "" {
				requireNonEmpty(ln.lineNum, "INVOICE_TOTAL", invTotalRaw)
			} else {
				invTotalMinor, err := ParseMinor(invTotalRaw, doc.Invoices[invIdx].MinorScale)
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    "INVOICE_TOTAL",
						Message:  fmt.Sprintf("invalid INVOICE_TOTAL %q: %v", previewDiagStr(invTotalRaw), err),
					})
				} else if invTotalMinor != doc.Invoices[invIdx].ReportedTotalMinor {
					doc.Invoices[invIdx].ReportedTotalConflict = true
				}
			}
			snap := invSnapshots[invIdx]
			checkConsistent := func(field, firstVal, rowVal string) {
				if snap == nil || snap.conflictMap[field] || rowVal == "" || firstVal == "" || rowVal == firstVal {
					return
				}
				snap.conflictMap[field] = true
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_HEADER_SUM_MISMATCH",
					Line:     ln.lineNum,
					Field:    field,
					Message:  fmt.Sprintf("invoice %s has inconsistent %s across rows (%q vs %q)", invNum, field, firstVal, rowVal),
				})
			}
			checkConsistent("INVOICE_DATE", snap.invDate, invDateNorm)
			rowStartNorm := checkDateField(ln.lineNum, "BILLING_START_DATE", get("BILLING_START_DATE"))
			if rowStartNorm != "" {
				if snap.startDate == "" {
					snap.startDate = rowStartNorm
					doc.Invoices[invIdx].BillingStartDate = rowStartNorm
				} else {
					checkConsistent("BILLING_START_DATE", snap.startDate, rowStartNorm)
				}
			}
			rowEndNorm := checkDateField(ln.lineNum, "BILLING_END_DATE", get("BILLING_END_DATE"))
			if rowEndNorm != "" {
				if snap.endDate == "" {
					snap.endDate = rowEndNorm
					doc.Invoices[invIdx].BillingEndDate = rowEndNorm
				} else {
					checkConsistent("BILLING_END_DATE", snap.endDate, rowEndNorm)
				}
			}
			if rawCurrency != "" {
				if snap.currency == "" {
					newScale := CurrencyMinorScale(rawCurrency)
					if newScale != doc.Invoices[invIdx].MinorScale {
						snap.conflictMap["INVOICE_CURRENCY"] = true
						doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
							Severity: "error",
							Code:     "ERR_HEADER_SUM_MISMATCH",
							Line:     ln.lineNum,
							Field:    "INVOICE_CURRENCY",
							Message:  fmt.Sprintf("invoice %s switches INVOICE_CURRENCY from blank (default USD scale %d) to %q (scale %d) on row %d", invNum, doc.Invoices[invIdx].MinorScale, rawCurrency, newScale, ln.lineNum),
						})
					} else {
						snap.currency = rawCurrency
						doc.Invoices[invIdx].Currency = rawCurrency
					}
				} else {
					checkConsistent("INVOICE_CURRENCY", snap.currency, rawCurrency)
				}
			}

			rowNetRaw := get("INVOICE_NET_TOTAL")
			if rowNetRaw != "" {
				rowNetMinor, nErr := ParseMinor(rowNetRaw, doc.Invoices[invIdx].MinorScale)
				if nErr != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    "INVOICE_NET_TOTAL",
						Message:  fmt.Sprintf("invalid INVOICE_NET_TOTAL %q: %v", previewDiagStr(rowNetRaw), nErr),
					})
				} else if snap.netRaw == "" {
					snap.netRaw = rowNetRaw
					doc.Invoices[invIdx].ReportedNetTotalRaw = rowNetRaw
					doc.Invoices[invIdx].ReportedNetTotalMinor = rowNetMinor
				} else if rowNetMinor != doc.Invoices[invIdx].ReportedNetTotalMinor {
					checkConsistent("INVOICE_NET_TOTAL", snap.netRaw, rowNetRaw)
				}
			}

			rowTaxRaw := get("INVOICE_TAX_TOTAL")
			if rowTaxRaw != "" {
				rowTaxMinor, txErr := ParseMinor(rowTaxRaw, doc.Invoices[invIdx].MinorScale)
				if txErr != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    "INVOICE_TAX_TOTAL",
						Message:  fmt.Sprintf("invalid INVOICE_TAX_TOTAL %q: %v", previewDiagStr(rowTaxRaw), txErr),
					})
				} else if snap.taxRaw == "" {
					snap.taxRaw = rowTaxRaw
					doc.Invoices[invIdx].ReportedTaxTotalRaw = rowTaxRaw
					doc.Invoices[invIdx].ReportedTaxTotalMinor = rowTaxMinor
				} else if rowTaxMinor != doc.Invoices[invIdx].ReportedTaxTotalMinor {
					checkConsistent("INVOICE_TAX_TOTAL", snap.taxRaw, rowTaxRaw)
				}
			}

			rowTaxCur := strings.ToUpper(get("INVOICE_TAX_CURRENCY"))
			rowTaxCurScale := doc.Invoices[invIdx].MinorScale
			if rowTaxCur != "" {
				if !IsValidISOCurrency(rowTaxCur) {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_CURRENCY",
						Line:     ln.lineNum,
						Field:    "INVOICE_TAX_CURRENCY",
						Message:  fmt.Sprintf("invalid ISO 4217 INVOICE_TAX_CURRENCY %q at line %d", previewDiagStr(rowTaxCur), ln.lineNum),
					})
				}
				rowTaxCurScale = CurrencyMinorScale(rowTaxCur)
				if snap.taxCurrency == "" {
					if snap.headerTax != "" && rowTaxCurScale != doc.Invoices[invIdx].MinorScale {
						snap.conflictMap["INVOICE_TAX_CURRENCY"] = true
						doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
							Severity: "error",
							Code:     "ERR_HEADER_SUM_MISMATCH",
							Line:     ln.lineNum,
							Field:    "INVOICE_TAX_CURRENCY",
							Message:  fmt.Sprintf("invoice %s switches INVOICE_TAX_CURRENCY from blank (scale %d) to %q (scale %d) on row %d", invNum, doc.Invoices[invIdx].MinorScale, rowTaxCur, rowTaxCurScale, ln.lineNum),
						})
					} else {
						snap.taxCurrency = rowTaxCur
						doc.Invoices[invIdx].InvoiceTaxCurrency = rowTaxCur
					}
				} else {
					checkConsistent("INVOICE_TAX_CURRENCY", snap.taxCurrency, rowTaxCur)
				}
			} else if doc.Invoices[invIdx].InvoiceTaxCurrency != "" {
				rowTaxCurScale = CurrencyMinorScale(doc.Invoices[invIdx].InvoiceTaxCurrency)
			}

			rowHdrTaxRaw := get("INVOICE_REPORTED_TAX_TOTAL")
			if rowHdrTaxRaw != "" {
				rowHdrTaxMinor, rtxErr := ParseMinor(rowHdrTaxRaw, rowTaxCurScale)
				if rtxErr != nil {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_DECIMAL",
						Line:     ln.lineNum,
						Field:    "INVOICE_REPORTED_TAX_TOTAL",
						Message:  fmt.Sprintf("invalid INVOICE_REPORTED_TAX_TOTAL %q: %v", previewDiagStr(rowHdrTaxRaw), rtxErr),
					})
				} else if snap.headerTax == "" {
					snap.headerTax = rowHdrTaxRaw
					doc.Invoices[invIdx].ReportedHeaderTaxRaw = rowHdrTaxRaw
					doc.Invoices[invIdx].ReportedHeaderTaxMinor = rowHdrTaxMinor
				} else if rowHdrTaxMinor != doc.Invoices[invIdx].ReportedHeaderTaxMinor {
					checkConsistent("INVOICE_REPORTED_TAX_TOTAL", snap.headerTax, rowHdrTaxRaw)
				}
			}
		}

		curInv := &doc.Invoices[invIdx]
		ms := curInv.MinorScale

		lineNumRaw := get("LINE_ITEM_NUMBER")
		lineNum := 0
		if lineNumRaw == "" {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_INVALID_LINE_NUMBER",
				Line:     ln.lineNum,
				Field:    "LINE_ITEM_NUMBER",
				Message:  fmt.Sprintf("line %d missing LINE_ITEM_NUMBER", ln.lineNum),
			})
		} else {
			n, lErr := strconv.Atoi(lineNumRaw)
			if lErr != nil || n <= 0 {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_INVALID_LINE_NUMBER",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_NUMBER",
					Message:  fmt.Sprintf("line %d has invalid LINE_ITEM_NUMBER %q (expected positive integer)", ln.lineNum, previewDiagStr(lineNumRaw)),
				})
			} else {
				lineNum = n
				if seenLineNums[invIdx][lineNum] {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_DUPLICATE_LINE_NUMBER",
						Line:     ln.lineNum,
						Field:    "LINE_ITEM_NUMBER",
						Message:  fmt.Sprintf("invoice %s has duplicate LINE_ITEM_NUMBER %d", invNum, lineNum),
					})
				} else {
					seenLineNums[invIdx][lineNum] = true
				}
			}
		}

		adjType := strings.ToUpper(get("EXP/FEE/INV_ADJ_TYPE"))
		lineDateNorm := checkDateField(ln.lineNum, "LINE_ITEM_DATE", get("LINE_ITEM_DATE"))

		tkID := get("TIMEKEEPER_ID")
		tkClass := strings.ToUpper(get("TIMEKEEPER_CLASSIFICATION"))
		if adjType == "F" {
			requireNonEmpty(ln.lineNum, "TIMEKEEPER_ID", tkID)
			requireNonEmpty(ln.lineNum, "TIMEKEEPER_CLASSIFICATION", tkClass)
		}

		unitsRaw := get("LINE_ITEM_NUMBER_OF_UNITS")
		var unitsE4 int64
		if unitsRaw == "" {
			if adjType == "F" || adjType == "E" {
				requireNonEmpty(ln.lineNum, "LINE_ITEM_NUMBER_OF_UNITS", unitsRaw)
			}
		} else {
			var uErr error
			unitsE4, uErr = ParseScaledE4(unitsRaw)
			if uErr != nil {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_INVALID_DECIMAL",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_NUMBER_OF_UNITS",
					Message:  fmt.Sprintf("invalid LINE_ITEM_NUMBER_OF_UNITS %q: %v", previewDiagStr(unitsRaw), uErr),
				})
			}
		}

		rateRaw := get("LINE_ITEM_UNIT_COST")
		var rateE4 int64
		if rateRaw == "" {
			if adjType == "F" || adjType == "E" {
				requireNonEmpty(ln.lineNum, "LINE_ITEM_UNIT_COST", rateRaw)
			}
		} else {
			var rErr error
			rateE4, rErr = ParseScaledE4(rateRaw)
			if rErr != nil {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_INVALID_DECIMAL",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_UNIT_COST",
					Message:  fmt.Sprintf("invalid LINE_ITEM_UNIT_COST %q: %v", previewDiagStr(rateRaw), rErr),
				})
			}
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
					Message:  fmt.Sprintf("invalid LINE_ITEM_ADJUSTMENT_AMOUNT %q: %v", previewDiagStr(adjRaw), aErr),
				})
			}
		}

		totRaw := get("LINE_ITEM_TOTAL")
		var totMinor int64
		if totRaw == "" {
			requireNonEmpty(ln.lineNum, "LINE_ITEM_TOTAL", totRaw)
		} else {
			var tErr error
			totMinor, tErr = ParseMinor(totRaw, ms)
			if tErr != nil {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_INVALID_DECIMAL",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_TOTAL",
					Message:  fmt.Sprintf("invalid LINE_ITEM_TOTAL %q: %v", previewDiagStr(totRaw), tErr),
				})
			}
		}

		var taxRateE6, taxRateE10, taxTotMinor int64
		taxRateRaw := get("LINE_ITEM_TAX_RATE")
		if taxRateRaw != "" {
			var trErr error
			taxRateE10, trErr = ParseScaledE10(taxRateRaw)
			if trErr != nil {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_INVALID_DECIMAL",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_TAX_RATE",
					Message:  fmt.Sprintf("invalid LINE_ITEM_TAX_RATE %q: %v", previewDiagStr(taxRateRaw), trErr),
				})
			} else {
				taxRateE6 = RateE10ToE6(taxRateE10)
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
					Message:  fmt.Sprintf("invalid LINE_ITEM_TAX_TOTAL %q: %v", previewDiagStr(taxTotRaw), ttErr),
				})
			}
		}

		lineNet, netOK := CalcLineTotalMinorChecked(unitsE4, rateE4, adjMinor, ms, rounding)
		if !netOK {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_DECIMAL_OVERFLOW",
				Line:     ln.lineNum,
				Field:    "LINE_ITEM_TOTAL",
				Message:  fmt.Sprintf("line %d total calculation overflows int64", ln.lineNum),
			})
		}
		computedTot := lineNet
		if taxInclusive && netOK {
			var sumOK bool
			computedTot, sumOK = AddInt64Checked(lineNet, taxTotMinor)
			if !sumOK {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_DECIMAL_OVERFLOW",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_TOTAL",
					Message:  fmt.Sprintf("line %d tax-inclusive total overflows int64", ln.lineNum),
				})
			}
		}

		descColOffset := 1
		for f := 0; f < descIdx && f < len(fields); f++ {
			descColOffset += len(fields[f]) + 1
		}

		li := LineItem{
			RowIndex:           ln.lineNum,
			LineNumber:         lineNum,
			LineNumberRaw:      lineNumRaw,
			Type:               adjType,
			Date:               lineDateNorm,
			LawFirmMatterID:    lfMatterID,
			ClientMatterID:     get("CLIENT_MATTER_ID"),
			UnitsE4:            unitsE4,
			UnitsRaw:           unitsRaw,
			RateE4:             rateE4,
			RateRaw:            rateRaw,
			AdjustmentMinor:    adjMinor,
			AdjustmentRaw:      adjRaw,
			ReportedTotalMinor: totMinor,
			TotalRaw:           totRaw,
			ComputedTotalMinor: computedTot,
			TaxInclusive:       taxInclusive,
			TaskCode:           strings.ToUpper(get("LINE_ITEM_TASK_CODE")),
			ExpenseCode:        strings.ToUpper(get("LINE_ITEM_EXPENSE_CODE")),
			ActivityCode:       strings.ToUpper(get("LINE_ITEM_ACTIVITY_CODE")),
			TimekeeperID:       tkID,
			TimekeeperName:     get("TIMEKEEPER_NAME"),
			TimekeeperFirst:    get("TIMEKEEPER_FIRST_NAME"),
			TimekeeperLast:     get("TIMEKEEPER_LAST_NAME"),
			TimekeeperClass:    tkClass,
			Description:        get("LINE_ITEM_DESCRIPTION"),
			DescColOffset:      descColOffset,
			TaxRateE6:          taxRateE6,
			TaxRateE10:         taxRateE10,
			TaxRateRaw:         taxRateRaw,
			TaxTotalMinor:      taxTotMinor,
			TaxTotalRaw:        taxTotRaw,
			TaxType:            strings.ToUpper(get("LINE_ITEM_TAX_TYPE")),
		}
		curInv.LineItems = append(curInv.LineItems, li)

		lineReportedNet := totMinor
		if taxInclusive {
			var subOK bool
			lineReportedNet, subOK = SubInt64Checked(totMinor, taxTotMinor)
			if !subOK {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_DECIMAL_OVERFLOW",
					Line:     ln.lineNum,
					Field:    "LINE_ITEM_TOTAL",
					Message:  fmt.Sprintf("line %d net total overflows int64", ln.lineNum),
				})
			}
		}
		if newNet, ok := AddInt64Checked(curInv.ComputedNetMinor, lineReportedNet); ok {
			curInv.ComputedNetMinor = newNet
		} else {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_DECIMAL_OVERFLOW",
				Line:     ln.lineNum,
				Field:    "INVOICE_NET_TOTAL",
				Message:  fmt.Sprintf("invoice %s net total sum overflows int64", invNum),
			})
		}
		if newTax, ok := AddInt64Checked(curInv.ComputedTaxMinor, taxTotMinor); ok {
			curInv.ComputedTaxMinor = newTax
		} else {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_DECIMAL_OVERFLOW",
				Line:     ln.lineNum,
				Field:    "INVOICE_TAX_TOTAL",
				Message:  fmt.Sprintf("invoice %s tax total sum overflows int64", invNum),
			})
		}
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
	if len(doc.Invoices) == 0 {
		return nil, fmt.Errorf("%w: no invoices to format", ErrTruncatedRow)
	}

	needsSanitize := func(s string) bool {
		for i := 0; i < len(s); i++ {
			b := s[i]
			if b < 0x20 || b == 0x7f || b == '|' || b >= 0x80 || (b == '[' && i+1 < len(s) && s[i+1] == ']') {
				return true
			}
		}
		return false
	}

	writeSanitized := func(buf *bytes.Buffer, s string) {
		trimmed := strings.TrimSpace(s)
		if !needsSanitize(trimmed) {
			buf.WriteString(trimmed)
			return
		}
		cleaned, _, _, _ := ScanAndRepairEncoding([]byte(trimmed), true)
		stack := make([]byte, 0, len(cleaned))
		for i := 0; i < len(cleaned); i++ {
			b := cleaned[i]
			if b == 0 || (b < 0x20 && b != '\t' && b != '\r' && b != '\n') || b == 0x7f {
				continue
			}
			if b == '|' || b == '\t' || b == '\r' || b == '\n' {
				b = ' '
			}
			if b == ']' && len(stack) > 0 && stack[len(stack)-1] == '[' {
				stack = stack[:len(stack)-1]
				continue
			}
			stack = append(stack, b)
		}
		buf.Write(bytes.TrimSpace(stack))
	}

	totalLinesEstimate := 0
	for _, inv := range doc.Invoices {
		totalLinesEstimate += len(inv.LineItems)
	}
	if totalLinesEstimate == 0 {
		return nil, fmt.Errorf("%w: pipe-delimited LEDES requires at least one line item", ErrTruncatedRow)
	}
	var buf bytes.Buffer
	buf.Grow(len(ver) + len(hdrs)*18 + totalLinesEstimate*200)
	buf.WriteString(ver)
	buf.WriteByte('\n')
	for i, h := range hdrs {
		if i > 0 {
			buf.WriteByte('|')
		}
		buf.WriteString(h)
	}
	buf.WriteString("[]\n")

	targetTaxInclusive := IsTaxInclusiveDialect(target)
	for _, inv := range doc.Invoices {
		if len(inv.LineItems) == 0 && len(doc.Invoices) > 1 {
			return nil, fmt.Errorf("%w: invoice %q has 0 line items and cannot be formatted losslessly in multi-invoice pipe LEDES", ErrTruncatedRow, inv.InvoiceNumber)
		}
		ms := inv.MinorScale
		if inv.Currency != "" {
			ms = CurrencyMinorScale(inv.Currency)
		} else if ms == 0 {
			ms = 2
		}
		cur := inv.Currency
		if cur == "" {
			cur = "USD"
		}

		var computedNet, computedTax int64
		for _, li := range inv.LineItems {
			lineNet := li.ReportedTotalMinor
			if li.TaxInclusive {
				if li.TaxTotalMinor == math.MinInt64 {
					return nil, fmt.Errorf("%w: invoice %q line net overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
				}
				var ok bool
				lineNet, ok = AddInt64Checked(lineNet, -li.TaxTotalMinor)
				if !ok {
					return nil, fmt.Errorf("%w: invoice %q line net overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
				}
			}
			var ok bool
			computedNet, ok = AddInt64Checked(computedNet, lineNet)
			if !ok {
				return nil, fmt.Errorf("%w: invoice %q net total overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
			}
			computedTax, ok = AddInt64Checked(computedTax, li.TaxTotalMinor)
			if !ok {
				return nil, fmt.Errorf("%w: invoice %q tax total overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
			}
		}
		invNet := inv.ComputedNetMinor
		if invNet == 0 && len(inv.LineItems) > 0 {
			invNet = computedNet
		}
		invTax := inv.ComputedTaxMinor
		if invTax == 0 && computedTax != 0 {
			invTax = computedTax
		} else if invTax == 0 && inv.ReportedTaxTotalMinor != 0 {
			invTax = inv.ReportedTaxTotalMinor
		}
		invTot := inv.ReportedTotalMinor
		if invTot == 0 && inv.ReportedTotalRaw == "" && len(inv.LineItems) > 0 {
			if targetTaxInclusive {
				var ok bool
				invTot, ok = AddInt64Checked(invNet, invTax)
				if !ok {
					return nil, fmt.Errorf("%w: invoice %q total overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
				}
			} else {
				invTot = invNet
			}
		} else if !targetTaxInclusive && invTax != 0 {
			if sum, ok := AddInt64Checked(invNet, invTax); ok && invTot == sum {
				invTot = invNet
			}
		}
		invTotStr := FormatMinor(invTot, ms)
		invTaxStr := FormatMinor(invTax, ms)
		invNetStr := FormatMinor(invNet, ms)

		invRepTax := invTax
		taxCur := firstNonEmptyStr(inv.InvoiceTaxCurrency, cur)
		taxCurScale := ms
		if taxCur != "" {
			taxCurScale = CurrencyMinorScale(taxCur)
		}
		if inv.ReportedHeaderTaxRaw != "" || inv.ReportedHeaderTaxMinor != 0 {
			invRepTax = inv.ReportedHeaderTaxMinor
		} else if inv.ReportedTaxTotalRaw != "" || inv.ReportedTaxTotalMinor != 0 {
			invRepTax = inv.ReportedTaxTotalMinor
			taxCurScale = ms
		} else {
			taxCurScale = ms
		}
		invRepTaxStr := FormatMinor(invRepTax, taxCurScale)

		invDateCompact := CompactDate(inv.InvoiceDate)
		startCompact := CompactDate(inv.BillingStartDate)
		endCompact := CompactDate(inv.BillingEndDate)

		for idx, li := range inv.LineItems {
			lineNum := li.LineNumber
			if lineNum <= 0 {
				lineNum = idx + 1
			}
			unitsStr := li.UnitsRaw
			rateStr := li.RateRaw
			if strings.EqualFold(li.ChargeType, "F") && li.RateE4 == 0 && (li.BaseAmountRaw != "" || li.BaseAmountMinor != 0) {
				unitsStr = "1.0000"
				if rE4, ok := ScaleMinorToE4Checked(li.BaseAmountMinor, ms); ok {
					rateStr = FormatScaledE4(rE4)
				} else {
					rateStr = FormatMinor(li.BaseAmountMinor, ms)
				}
			}
			if unitsStr == "" {
				unitsStr = FormatScaledE4(li.UnitsE4)
			}
			if rateStr == "" {
				rateStr = FormatScaledE4(li.RateE4)
			}
			adjStr := li.AdjustmentRaw
			if adjStr == "" {
				adjStr = FormatMinor(li.AdjustmentMinor, ms)
			}

			var outLineMinor int64
			if targetTaxInclusive {
				if li.TaxInclusive {
					outLineMinor = li.ReportedTotalMinor
				} else {
					var ok bool
					outLineMinor, ok = AddInt64Checked(li.ReportedTotalMinor, li.TaxTotalMinor)
					if !ok {
						return nil, fmt.Errorf("%w: invoice %q line total overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
					}
				}
			} else {
				if li.TaxInclusive {
					if li.TaxTotalMinor == math.MinInt64 {
						return nil, fmt.Errorf("%w: invoice %q line net overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
					}
					var ok bool
					outLineMinor, ok = AddInt64Checked(li.ReportedTotalMinor, -li.TaxTotalMinor)
					if !ok {
						return nil, fmt.Errorf("%w: invoice %q line net overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
					}
				} else {
					outLineMinor = li.ReportedTotalMinor
				}
			}
			totStr := ""
			if li.TotalRaw != "" && ((targetTaxInclusive == li.TaxInclusive) || li.TaxTotalMinor == 0) {
				totStr = li.TotalRaw
			} else {
				totStr = FormatMinor(outLineMinor, ms)
			}

			writeCol := func(first bool, s string) {
				if !first {
					buf.WriteByte('|')
				}
				writeSanitized(&buf, s)
			}

			writeCol(true, invDateCompact)
			writeCol(false, inv.InvoiceNumber)
			writeCol(false, inv.ClientID)
			writeCol(false, firstNonEmptyStr(li.LawFirmMatterID, inv.LawFirmMatterID))
			writeCol(false, invTotStr)
			writeCol(false, startCompact)
			writeCol(false, endCompact)
			writeCol(false, inv.Description)
			writeCol(false, strconv.Itoa(lineNum))
			writeCol(false, li.Type)
			writeCol(false, unitsStr)
			writeCol(false, adjStr)
			writeCol(false, totStr)
			writeCol(false, CompactDate(li.Date))
			writeCol(false, li.TaskCode)
			writeCol(false, li.ExpenseCode)
			writeCol(false, li.ActivityCode)
			writeCol(false, li.TimekeeperID)
			writeCol(false, li.Description)
			writeCol(false, inv.LawFirmID)
			writeCol(false, rateStr)
			writeCol(false, li.TimekeeperName)
			writeCol(false, li.TimekeeperClass)
			writeCol(false, firstNonEmptyStr(li.ClientMatterID, inv.ClientMatterID))

			if len(hdrs) >= 51 {
				writeCol(false, inv.PONumber)
				writeCol(false, inv.ClientTaxID)
				writeCol(false, inv.MatterName)
				writeCol(false, invTaxStr)
				writeCol(false, invNetStr)
				writeCol(false, cur)
				writeCol(false, li.TimekeeperLast)
				writeCol(false, li.TimekeeperFirst)
				writeCol(false, inv.AccountType)
				writeCol(false, inv.LawFirmName)
				writeCol(false, inv.LawFirmAddress1)
				writeCol(false, inv.LawFirmAddress2)
				writeCol(false, inv.LawFirmCity)
				writeCol(false, inv.LawFirmState)
				writeCol(false, inv.LawFirmPostcode)
				writeCol(false, inv.LawFirmCountry)
				writeCol(false, inv.ClientName)
				writeCol(false, inv.ClientAddress1)
				writeCol(false, inv.ClientAddress2)
				writeCol(false, inv.ClientCity)
				writeCol(false, inv.ClientState)
				writeCol(false, inv.ClientPostcode)
				writeCol(false, inv.ClientCountry)
				taxRateStr := li.TaxRateRaw
				if taxRateStr == "" && (li.TaxRateE10 != 0 || li.TaxRateE6 != 0) {
					taxRateStr = FormatTaxRate(li.TaxRateE10, li.TaxRateE6)
				}
				writeCol(false, taxRateStr)
				taxTotStr := li.TaxTotalRaw
				if taxTotStr == "" && (li.TaxTotalMinor != 0 || li.TaxRateE10 != 0 || li.TaxRateE6 != 0) {
					taxTotStr = FormatMinor(li.TaxTotalMinor, ms)
				}
				writeCol(false, taxTotStr)
				writeCol(false, li.TaxType)
				writeCol(false, invRepTaxStr)
			}
			if len(hdrs) >= 52 {
				writeCol(false, taxCur)
			}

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
