package frame

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	MaxXMLDepth           = 16
	MaxXMLTokenSize       = 256 * 1024
	MaxXMLAttrsPerElement = 32
	MaxXMLAttrBytes       = 16384
)

func hasPrefixFoldASCII(b []byte, lowerTarget string) bool {
	if len(b) < len(lowerTarget) {
		return false
	}
	for i := 0; i < len(lowerTarget); i++ {
		c := b[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lowerTarget[i] {
			return false
		}
	}
	return true
}

// ScanXMLFirewall inspects XML bytes at byte 0 to block UTF-16 BOMs, NUL bytes,
// <!DOCTYPE / <!ENTITY declarations, and oversized attributes/text nodes using a
// zero-allocation streaming scan before encoding/xml.Decoder.Token() runs.
// Comments (<!-- ... -->) and CDATA sections (<![CDATA[ ... ]]>) are skipped so
// literal documentation text inside narratives does not trigger false positives.
func ScanXMLFirewall(raw []byte) error {
	if hasUTF16BOM(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return ErrUnknownDialect
	}
	trimmed, _ := StripBOM(raw)
	isWS := func(c byte) bool {
		return c == ' ' || c == '\t' || c == '\r' || c == '\n'
	}
	charRun := 0
	for i := 0; i < len(trimmed); {
		idx := bytes.IndexByte(trimmed[i:], '<')
		if idx < 0 {
			charRun += len(trimmed) - i
			if charRun > MaxXMLTokenSize {
				return fmt.Errorf("ERR_XML_TOKEN_TOO_LARGE: character data exceeds %d bytes", MaxXMLTokenSize)
			}
			return nil
		}
		if idx > 0 {
			charRun += idx
			if charRun > MaxXMLTokenSize {
				return fmt.Errorf("ERR_XML_TOKEN_TOO_LARGE: character data exceeds %d bytes", MaxXMLTokenSize)
			}
		}
		pos := i + idx
		rest := trimmed[pos:]
		if len(rest) >= 2 && rest[1] == '!' {
			if bytes.HasPrefix(rest, []byte("<!--")) {
				end := bytes.Index(rest[4:], []byte("-->"))
				if end < 0 {
					return nil
				}
				i = pos + 4 + end + 3
				continue
			}
			if bytes.HasPrefix(rest, []byte("<![CDATA[")) {
				end := bytes.Index(rest[9:], []byte("]]>"))
				if end < 0 {
					return nil
				}
				charRun += end
				if charRun > MaxXMLTokenSize {
					return fmt.Errorf("ERR_XML_TOKEN_TOO_LARGE: character data exceeds %d bytes", MaxXMLTokenSize)
				}
				i = pos + 9 + end + 3
				continue
			}
			if hasPrefixFoldASCII(rest, "<!doctype") || hasPrefixFoldASCII(rest, "<!entity") {
				return ErrXMLDTDProhibited
			}
			// Skip other declarations (e.g., <!...)
			charRun = 0
			j := pos + 2
			for j < len(trimmed) && trimmed[j] != '>' {
				if trimmed[j] == '"' || trimmed[j] == '\'' {
					q := trimmed[j]
					j++
					for j < len(trimmed) && trimmed[j] != q {
						j++
					}
				}
				j++
			}
			if j >= len(trimmed) {
				return nil
			}
			i = j + 1
			continue
		}
		if len(rest) >= 2 && rest[1] == '?' {
			charRun = 0
			end := bytes.Index(rest[2:], []byte("?>"))
			if end < 0 {
				return nil
			}
			i = pos + 2 + end + 2
			continue
		}
		if len(rest) >= 2 && rest[1] == '/' {
			charRun = 0
			end := bytes.IndexByte(rest[2:], '>')
			if end < 0 {
				return nil
			}
			i = pos + 2 + end + 1
			continue
		}
		// Start element tag: enforce attribute count & byte caps before Decoder.Token() allocates.
		charRun = 0
		j := pos + 1
		// Scan element name.
		for j < len(trimmed) && !isWS(trimmed[j]) && trimmed[j] != '>' && trimmed[j] != '/' {
			j++
		}
		attrCount := 0
		attrBytes := 0
		for j < len(trimmed) {
			for j < len(trimmed) && isWS(trimmed[j]) {
				j++
			}
			if j >= len(trimmed) {
				return nil
			}
			if trimmed[j] == '>' {
				j++
				break
			}
			if trimmed[j] == '/' {
				if j+1 < len(trimmed) && trimmed[j+1] == '>' {
					j += 2
					break
				}
				j++
				continue
			}
			// Parse attribute name.
			nameStart := j
			colonPos := -1
			for j < len(trimmed) && !isWS(trimmed[j]) && trimmed[j] != '=' && trimmed[j] != '>' && trimmed[j] != '/' {
				if trimmed[j] == ':' {
					colonPos = j
				}
				j++
			}
			if j == nameStart {
				// Malformed character inside start tag; advance so loop always terminates.
				j++
				continue
			}
			localLen := j - nameStart
			if colonPos >= nameStart {
				localLen = j - (colonPos + 1)
			}
			for j < len(trimmed) && isWS(trimmed[j]) {
				j++
			}
			valLen := 0
			if j < len(trimmed) && trimmed[j] == '=' {
				j++
				for j < len(trimmed) && isWS(trimmed[j]) {
					j++
				}
				if j < len(trimmed) && (trimmed[j] == '"' || trimmed[j] == '\'') {
					q := trimmed[j]
					j++
					valStart := j
					endQ := bytes.IndexByte(trimmed[j:], q)
					if endQ < 0 {
						// Check partial value length before letting Decoder report syntax error.
						if attrBytes+localLen+(len(trimmed)-valStart) > MaxXMLAttrBytes {
							return fmt.Errorf("%w: element attribute bytes exceed %d", ErrPayloadTooLarge, MaxXMLAttrBytes)
						}
						return nil
					}
					valLen = endQ
					j = valStart + endQ + 1
				}
			}
			attrCount++
			if attrCount > MaxXMLAttrsPerElement {
				return fmt.Errorf("%w: element has more than %d attributes", ErrPayloadTooLarge, MaxXMLAttrsPerElement)
			}
			attrBytes += localLen + valLen
			if attrBytes > MaxXMLAttrBytes {
				return fmt.Errorf("%w: element attribute bytes exceed %d", ErrPayloadTooLarge, MaxXMLAttrBytes)
			}
		}
		i = j
	}
	return nil
}

// ParseXMLDocument streams LEDES XML 2.0 / 2.1 / 2.2 into the unified Document AST with depth <= 16.
func ParseXMLDocument(raw []byte, dialect Dialect, opts ParseOptions) (*Document, error) {
	if err := ScanXMLFirewall(raw); err != nil {
		return nil, err
	}
	trimmed, hadBOM := StripBOM(raw)

	doc := &Document{
		Dialect:  dialect,
		HadBOM:   hadBOM,
		RawBytes: len(raw),
	}

	// Check non-ASCII mojibake if requested/detected (UTF-8 XML is valid per XML 1.0)
	cleaned, encDiags, hadMojibake, encRepairs := ScanAndRepairXMLEncoding(trimmed, opts.RepairMojibake)
	doc.HadMojibake = hadMojibake
	doc.Diagnostics = append(doc.Diagnostics, encDiags...)
	doc.Repairs = append(doc.Repairs, encRepairs...)

	alreadyUTF8 := utf8.Valid(cleaned)
	dec := xml.NewDecoder(bytes.NewReader(cleaned))
	dec.Entity = map[string]string{} // disable custom XML entity expansion
	dec.Strict = true
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		norm := strings.ToLower(strings.TrimSpace(charset))
		switch norm {
		case "utf-8", "utf8", "us-ascii", "ascii":
			return input, nil
		case "iso-8859-1", "iso8859-1", "latin1", "latin-1", "iso_8859-1":
			if alreadyUTF8 {
				return input, nil
			}
			return newSingleByteUTF8Reader(input, false), nil
		case "windows-1252", "cp1252", "x-cp1252":
			if alreadyUTF8 {
				return input, nil
			}
			return newSingleByteUTF8Reader(input, true), nil
		default:
			return nil, fmt.Errorf("unsupported XML charset %q", charset)
		}
	}

	rounding := opts.Rounding
	if rounding == "" {
		rounding = RoundingHalfUp
	}

	type entityInfo struct {
		id, name, regOrTax, addr1, addr2, city, state, post, country string
	}
	type matterInfo struct {
		lfMatterID, clMatterID, name, taxID, poNumber string
	}
	type tkSummaryEntry struct {
		id, first, last, name, level string
	}
	type pendingAmt struct {
		raw   string
		field string
		line  int
	}
	type pendingLineTax struct {
		rateRaw  string
		rateLine int
		amtRaw   string
		amtLine  int
		taxType  string
		taxOnTax bool
		hasTiers bool
	}
	type pendingLine struct {
		item       LineItem
		openLine   int
		totalLine  int
		baseLine   int
		adjRaws    []pendingAmt
		taxRaws    []pendingLineTax
		isDiscCred bool
	}

	var stack []string
	var curText strings.Builder
	var firm entityInfo
	var client entityInfo
	var matter matterInfo
	var curInv *Invoice
	var curLineMeta *pendingLine
	var lineStack []*pendingLine
	var pendingLines []*pendingLine
	var pendingHeaderTaxes []pendingAmt
	var firmExts []ExtendHeader
	var clientExts []ExtendHeader
	var matterExts []ExtendHeader
	firmTKSums := make(map[string]tkSummaryEntry)
	clientTKSums := make(map[string]tkSummaryEntry)
	matterTKSums := make(map[string]tkSummaryEntry)
	invTKSums := make(map[string]tkSummaryEntry)
	inClientScope := false
	inMatterScope := false
	seenInvoices := make(map[string]bool)
	explicitVersion := false

	clearMap := func(m map[string]tkSummaryEntry) {
		for k := range m {
			delete(m, k)
		}
	}
	lookupTKSum := func(id string) (tkSummaryEntry, bool) {
		if e, ok := invTKSums[id]; ok {
			return e, true
		}
		if e, ok := matterTKSums[id]; ok {
			return e, true
		}
		if e, ok := clientTKSums[id]; ok {
			return e, true
		}
		if e, ok := firmTKSums[id]; ok {
			return e, true
		}
		return tkSummaryEntry{}, false
	}
	maxInv, maxLines := EffectiveLimits(opts)
	appendScopeExt := func(ext ExtendHeader) bool {
		switch {
		case inMatterScope:
			if len(matterExts) >= maxLines {
				return false
			}
			matterExts = append(matterExts, ext)
		case inClientScope:
			if len(clientExts) >= maxLines {
				return false
			}
			clientExts = append(clientExts, ext)
		default:
			if len(firmExts) >= maxLines {
				return false
			}
			firmExts = append(firmExts, ext)
		}
		return true
	}

	var curTax pendingLineTax
	var taxStack []pendingLineTax
	var curExt *ExtendHeader
	var curExtItems []ExtendHeader
	var curExtDataName, curExtDataValue string
	inExtendData := false
	inTax := false
	inTK := false
	inTKSum := false
	var tkFirst, tkLast, tkID, tkClass, tkName string
	var curTKSum tkSummaryEntry
	totalTKSums := 0

	var rawInvTotal, rawInvTotalField string
	var rawInvTotalLine int
	var rawInvNet, rawInvNetField string
	var rawInvNetLine int
	var rawInvTax, rawInvTaxField string
	var rawInvTaxLine int
	var invOpenLine int
	var matterStartIdx int

	maxSubElems := maxLines * 4
	if maxSubElems < 16 {
		maxSubElems = 16
	}
	if maxSubElems > 400000 {
		maxSubElems = 400000
	}
	totalTaxElems := 0
	totalAdjElems := 0
	totalExtElems := 0
	totalRegElems := 0
	totalLineItems := 0

	addDecimalErrAt := func(line int, field, rawVal string, err error) {
		doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
			Severity: "error",
			Code:     "ERR_INVALID_DECIMAL",
			Line:     line,
			Field:    field,
			Message:  fmt.Sprintf("invalid %s %q: %v", field, previewDiagStr(rawVal), err),
		})
	}
	addOverflowErrAt := func(line int, field, msg string) {
		doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
			Severity: "error",
			Code:     "ERR_DECIMAL_OVERFLOW",
			Line:     line,
			Field:    field,
			Message:  msg,
		})
	}
	requireNonEmptyAt := func(line int, field, val string) {
		if strings.TrimSpace(val) == "" {
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_MISSING_REQUIRED_FIELD",
				Line:     line,
				Field:    field,
				Message:  fmt.Sprintf("missing required field %s at line %d", field, line),
			})
		}
	}
	checkXMLDate := func(field, rawVal string) string {
		trimmedVal := strings.TrimSpace(rawVal)
		if trimmedVal == "" {
			return ""
		}
		if !isValidFlexibleDate(trimmedVal) {
			line, _ := dec.InputPos()
			doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
				Severity: "error",
				Code:     "ERR_INVALID_DATE",
				Line:     line,
				Field:    field,
				Message:  fmt.Sprintf("invalid %s %q (expected YYYY-MM-DD or YYYYMMDD calendar date)", field, previewDiagStr(trimmedVal)),
			})
			return trimmedVal
		}
		return NormalizeDate(trimmedVal)
	}

	flushInv := func() {
		if curInv == nil {
			return
		}
		ms := curInv.MinorScale
		if rawInvTotal != "" {
			v, err := ParseMinor(rawInvTotal, ms)
			if err != nil {
				addDecimalErrAt(rawInvTotalLine, rawInvTotalField, rawInvTotal, err)
			} else {
				curInv.ReportedTotalMinor = v
			}
		}
		if rawInvNet != "" {
			v, err := ParseMinor(rawInvNet, ms)
			if err != nil {
				addDecimalErrAt(rawInvNetLine, rawInvNetField, rawInvNet, err)
			} else {
				curInv.ReportedNetTotalMinor = v
			}
		}
		if rawInvTax != "" {
			v, err := ParseMinor(rawInvTax, ms)
			if err != nil {
				addDecimalErrAt(rawInvTaxLine, rawInvTaxField, rawInvTax, err)
			} else {
				curInv.ReportedTaxTotalMinor = v
			}
		}

		// Verify mandatory invoice header fields.
		hasMatterID := strings.TrimSpace(curInv.LawFirmMatterID) != ""
		if !hasMatterID {
			for _, pl := range pendingLines {
				if strings.TrimSpace(pl.item.LawFirmMatterID) != "" {
					hasMatterID = true
					break
				}
			}
		}
		requireNonEmptyAt(invOpenLine, "INVOICE_NUMBER", curInv.InvoiceNumber)
		requireNonEmptyAt(invOpenLine, "INVOICE_DATE", curInv.InvoiceDate)
		requireNonEmptyAt(invOpenLine, "CLIENT_ID", curInv.ClientID)
		requireNonEmptyAt(invOpenLine, "LAW_FIRM_ID", curInv.LawFirmID)
		if !hasMatterID {
			requireNonEmptyAt(invOpenLine, "LAW_FIRM_MATTER_ID", "")
		}
		requireNonEmptyAt(invOpenLine, "INVOICE_TOTAL", curInv.ReportedTotalRaw)

		// Pass 1: parse explicit line numbers and check duplicates.
		seenLineNums := make(map[int]bool, len(pendingLines))
		maxExplicit := 0
		for _, pl := range pendingLines {
			if pl.item.LineNumberRaw != "" {
				n, lErr := strconv.Atoi(pl.item.LineNumberRaw)
				if lErr != nil || n <= 0 {
					doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
						Severity: "error",
						Code:     "ERR_INVALID_LINE_NUMBER",
						Line:     pl.openLine,
						Field:    "LINE_ITEM_NUMBER",
						Message:  fmt.Sprintf("invalid line_item_number %q (expected positive integer)", previewDiagStr(pl.item.LineNumberRaw)),
					})
				} else {
					pl.item.LineNumber = n
					if n > maxExplicit {
						maxExplicit = n
					}
					if seenLineNums[n] {
						doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
							Severity: "error",
							Code:     "ERR_DUPLICATE_LINE_NUMBER",
							Line:     pl.openLine,
							Field:    "LINE_ITEM_NUMBER",
							Message:  fmt.Sprintf("invoice %s has duplicate line_item_number %d", curInv.InvoiceNumber, n),
						})
					} else {
						seenLineNums[n] = true
					}
				}
			}
		}

		autoLineNum := maxExplicit
		for _, pl := range pendingLines {
			li := &pl.item
			if li.LineNumber <= 0 && li.LineNumberRaw == "" {
				autoLineNum++
				for seenLineNums[autoLineNum] {
					autoLineNum++
				}
				li.LineNumber = autoLineNum
				seenLineNums[autoLineNum] = true
			}
			if li.RowIndex <= 0 {
				li.RowIndex = li.LineNumber
			}

			// Backfill missing timekeeper attributes from <tksum>.
			if li.TimekeeperID != "" {
				if sumTK, ok := lookupTKSum(li.TimekeeperID); ok {
					if li.TimekeeperFirst == "" {
						li.TimekeeperFirst = sumTK.first
					}
					if li.TimekeeperLast == "" {
						li.TimekeeperLast = sumTK.last
					}
					if li.TimekeeperName == "" {
						if sumTK.name != "" {
							li.TimekeeperName = sumTK.name
						} else {
							li.TimekeeperName = strings.TrimSpace(sumTK.first + " " + sumTK.last)
						}
					}
					if li.TimekeeperClass == "" && sumTK.level != "" {
						li.TimekeeperClass = strings.ToUpper(sumTK.level)
					}
				}
			}

			// Parse line adjustments (<adjustment_amount> + <item_disc_cred_amount> / <disc_cred_amount>).
			var adjSum int64
			for idxAdj, a := range pl.adjRaws {
				v, err := ParseMinor(a.raw, ms)
				if err != nil {
					addDecimalErrAt(a.line, a.field, a.raw, err)
					continue
				}
				var addOK bool
				adjSum, addOK = AddInt64Checked(adjSum, v)
				if !addOK {
					addOverflowErrAt(a.line, a.field, fmt.Sprintf("line %d adjustment overflows int64", li.LineNumber))
				}
				if idxAdj == 0 && len(pl.adjRaws) == 1 {
					li.AdjustmentRaw = a.raw
				}
			}
			li.AdjustmentMinor = adjSum

			if li.BaseAmountRaw != "" {
				v, err := ParseMinor(li.BaseAmountRaw, ms)
				if err != nil {
					addDecimalErrAt(pl.baseLine, "base_amount", li.BaseAmountRaw, err)
				} else {
					li.BaseAmountMinor = v
				}
			}

			if pl.isDiscCred && li.TotalRaw == "" && len(pl.adjRaws) > 0 {
				li.ReportedTotalMinor = li.AdjustmentMinor
				li.TotalRaw = FormatMinor(li.AdjustmentMinor, ms)
			} else if li.TotalRaw != "" {
				v, err := ParseMinor(li.TotalRaw, ms)
				if err != nil {
					addDecimalErrAt(pl.totalLine, "total_amount", li.TotalRaw, err)
				} else {
					li.ReportedTotalMinor = v
				}
			}

			hasLineTaxes := false
			for _, pt := range pl.taxRaws {
				hasLineTaxes = true
				var lt LineTax
				lt.TaxOnTax = pt.taxOnTax
				if pt.rateRaw != "" {
					lt.RateRaw = pt.rateRaw
					v10, err := ParseScaledE10(pt.rateRaw)
					if err != nil {
						addDecimalErrAt(pt.rateLine, "tx_rate", pt.rateRaw, err)
					} else {
						lt.RateE10 = v10
						lt.RateE6 = RateE10ToE6(v10)
					}
				}
				if pt.amtRaw != "" {
					lt.TotalRaw = pt.amtRaw
					v, err := ParseMinor(pt.amtRaw, ms)
					if err != nil {
						addDecimalErrAt(pt.amtLine, "tx_amt", pt.amtRaw, err)
					} else {
						lt.TotalMinor = v
						if newTax, ok := AddInt64Checked(curInv.ComputedTaxMinor, v); ok {
							curInv.ComputedTaxMinor = newTax
						} else {
							addOverflowErrAt(pt.amtLine, "tx_amt", "invoice tax total overflows int64")
						}
					}
				}
				if pt.taxType != "" {
					lt.Type = strings.ToUpper(pt.taxType)
				}
				li.Taxes = append(li.Taxes, lt)
				if len(li.Taxes) == 1 {
					li.TaxRateE6 = lt.RateE6
					li.TaxRateE10 = lt.RateE10
					li.TaxRateRaw = lt.RateRaw
					li.TaxTotalMinor = lt.TotalMinor
					li.TaxTotalRaw = lt.TotalRaw
					li.TaxType = lt.Type
				} else {
					if newRateE10, ok := AddInt64Checked(li.TaxRateE10, lt.RateE10); ok {
						li.TaxRateE10 = newRateE10
						li.TaxRateE6 = RateE10ToE6(newRateE10)
					} else {
						addOverflowErrAt(pt.rateLine, "tx_rate", "line tax rate sum overflows int64")
					}
					if newTot, ok := AddInt64Checked(li.TaxTotalMinor, lt.TotalMinor); ok {
						li.TaxTotalMinor = newTot
					} else {
						addOverflowErrAt(pt.amtLine, "tx_amt", "line tax total sum overflows int64")
					}
					li.TaxRateRaw = ""
					li.TaxTotalRaw = ""
					if lt.Type != "" && !strings.Contains(li.TaxType, lt.Type) {
						if li.TaxType == "" {
							li.TaxType = lt.Type
						} else {
							li.TaxType += "+" + lt.Type
						}
					}
				}
			}
			_ = hasLineTaxes

			// Enforce mandatory line item fields matching pipe dialects.
			requireNonEmptyAt(pl.openLine, "LINE_ITEM_TOTAL", li.TotalRaw)
			if li.Type == "F" || li.Type == "E" {
				if !(strings.EqualFold(li.ChargeType, "F") && li.BaseAmountRaw != "") {
					requireNonEmptyAt(pl.openLine, "LINE_ITEM_NUMBER_OF_UNITS", li.UnitsRaw)
					requireNonEmptyAt(pl.openLine, "LINE_ITEM_UNIT_COST", li.RateRaw)
				}
			}
			if li.Type == "F" {
				requireNonEmptyAt(pl.openLine, "TIMEKEEPER_ID", li.TimekeeperID)
				requireNonEmptyAt(pl.openLine, "TIMEKEEPER_CLASSIFICATION", li.TimekeeperClass)
			}

			var compTot int64
			var ok bool
			if strings.EqualFold(li.ChargeType, "F") && li.RateE4 == 0 && li.BaseAmountRaw != "" {
				compTot, ok = AddInt64Checked(li.BaseAmountMinor, li.AdjustmentMinor)
			} else {
				compTot, ok = CalcLineTotalMinorChecked(li.UnitsE4, li.RateE4, li.AdjustmentMinor, ms, rounding)
			}
			if !ok {
				addOverflowErrAt(pl.openLine, "total_amount", fmt.Sprintf("line %d total overflows int64", li.LineNumber))
			} else {
				li.ComputedTotalMinor = compTot
			}
			if newNet, ok := AddInt64Checked(curInv.ComputedNetMinor, li.ReportedTotalMinor); ok {
				curInv.ComputedNetMinor = newNet
			} else {
				addOverflowErrAt(pl.openLine, "total_amount", fmt.Sprintf("invoice %s net total sum overflows int64", curInv.InvoiceNumber))
			}
			curInv.LineItems = append(curInv.LineItems, *li)
		}

		// Only apply invoice-level <tax> summary elements when no line-level taxes exist, avoiding double counting.
		anyLineTaxes := false
		for _, li := range curInv.LineItems {
			if len(li.Taxes) > 0 || li.TaxTotalMinor != 0 || li.TaxRateE10 != 0 || li.TaxRateE6 != 0 {
				anyLineTaxes = true
				break
			}
		}
		if !anyLineTaxes {
			for _, ht := range pendingHeaderTaxes {
				tx, err := ParseMinor(ht.raw, ms)
				if err != nil {
					addDecimalErrAt(ht.line, ht.field, ht.raw, err)
					continue
				}
				if curInv.ReportedTaxTotalRaw == "" {
					if newRep, ok := AddInt64Checked(curInv.ReportedTaxTotalMinor, tx); ok {
						curInv.ReportedTaxTotalMinor = newRep
					} else {
						addOverflowErrAt(ht.line, "tx_amt", "invoice reported tax total overflows int64")
					}
				}
				if newComp, ok := AddInt64Checked(curInv.ComputedTaxMinor, tx); ok {
					curInv.ComputedTaxMinor = newComp
				} else {
					addOverflowErrAt(ht.line, "tx_amt", "invoice computed tax total overflows int64")
				}
			}
		}

		if curInv.InvoiceNumber != "" {
			invKey := curInv.LawFirmID + "\x00" + curInv.ClientID + "\x00" + curInv.InvoiceNumber
			if seenInvoices[invKey] {
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_DUPLICATE_INVOICE_NUMBER",
					Line:     invOpenLine,
					Field:    "INVOICE_NUMBER",
					Message:  fmt.Sprintf("duplicate invoice number %q for firm %q / client %q", previewDiagStr(curInv.InvoiceNumber), previewDiagStr(curInv.LawFirmID), previewDiagStr(curInv.ClientID)),
				})
			} else {
				seenInvoices[invKey] = true
			}
		}
		if len(firmExts)+len(clientExts)+len(matterExts) > 0 {
			merged := make([]ExtendHeader, 0, len(firmExts)+len(clientExts)+len(matterExts)+len(curInv.ExtendHeaders))
			merged = append(merged, firmExts...)
			merged = append(merged, clientExts...)
			merged = append(merged, matterExts...)
			merged = append(merged, curInv.ExtendHeaders...)
			curInv.ExtendHeaders = merged
		}
		doc.Invoices = append(doc.Invoices, *curInv)
		curInv = nil
		pendingLines = nil
		pendingHeaderTaxes = nil
		rawInvTotal, rawInvTotalField, rawInvTotalLine = "", "", 0
		rawInvNet, rawInvNetField, rawInvNetLine = "", "", 0
		rawInvTax, rawInvTaxField, rawInvTaxLine = "", "", 0
		invOpenLine = 0
		matterStartIdx = 0
		clearMap(invTKSums)
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ERR_XML_SYNTAX: %w", err)
		}

		switch t := tok.(type) {
		case xml.Directive:
			upper := strings.ToUpper(string(t))
			if strings.Contains(upper, "DOCTYPE") || strings.Contains(upper, "ENTITY") {
				return nil, ErrXMLDTDProhibited
			}

		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if len(t.Attr) > MaxXMLAttrsPerElement {
				return nil, fmt.Errorf("%w: element <%s> has %d attributes (max %d)", ErrPayloadTooLarge, name, len(t.Attr), MaxXMLAttrsPerElement)
			}
			attrBytes := 0
			for _, attr := range t.Attr {
				attrBytes += len(attr.Name.Local) + len(attr.Value)
				if attrBytes > MaxXMLAttrBytes {
					return nil, fmt.Errorf("%w: element <%s> attribute bytes exceed %d", ErrPayloadTooLarge, name, MaxXMLAttrBytes)
				}
			}

			stack = append(stack, name)
			if len(stack) > MaxXMLDepth {
				return nil, ErrXMLDepthExceeded
			}
			curText.Reset()

			if len(stack) == 1 {
				switch name {
				case "ledesxmlebilling2.2", "ledesxml2.2":
					doc.Dialect = DialectXML22
					explicitVersion = true
				case "ledesxmlebilling2.1", "ledesxml2.1":
					doc.Dialect = DialectXML21
					explicitVersion = true
				case "ledesxmlebilling2.0", "ledesxml2.0":
					doc.Dialect = DialectXML20
					explicitVersion = true
				case "ledesxmlebilling", "ledesxml", "ledesxm":
					for _, attr := range t.Attr {
						lowerVal := strings.ToLower(attr.Value)
						if strings.Contains(lowerVal, "2.2") || strings.Contains(lowerVal, "ledes22") {
							doc.Dialect = DialectXML22
							explicitVersion = true
							break
						}
						if strings.Contains(lowerVal, "2.1") || strings.Contains(lowerVal, "ledes21") {
							doc.Dialect = DialectXML21
							explicitVersion = true
						}
					}
				default:
					return nil, ErrUnknownDialect
				}
			}

			switch name {
			case "firm":
				firm = entityInfo{}
				client = entityInfo{}
				matter = matterInfo{}
				inClientScope = false
				inMatterScope = false
				firmExts = nil
				clientExts = nil
				matterExts = nil
				clearMap(firmTKSums)
				clearMap(clientTKSums)
				clearMap(matterTKSums)
				clearMap(invTKSums)
			case "client":
				client = entityInfo{}
				matter = matterInfo{}
				inClientScope = true
				inMatterScope = false
				clientExts = nil
				matterExts = nil
				clearMap(clientTKSums)
				clearMap(matterTKSums)
				clearMap(invTKSums)
			case "matter":
				matter = matterInfo{}
				if curInv != nil {
					matterStartIdx = len(pendingLines)
				} else {
					inMatterScope = true
					matterExts = nil
					clearMap(matterTKSums)
					clearMap(invTKSums)
				}
			case "tksum":
				totalTKSums++
				if totalTKSums > maxLines {
					return nil, fmt.Errorf("%w: tksum count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
				}
				inTKSum = true
				curTKSum = tkSummaryEntry{}
			case "invoice":
				flushInv()
				if len(doc.Invoices) >= maxInv {
					return nil, fmt.Errorf("%w: invoice count exceeds maximum (%d)", ErrPayloadTooLarge, maxInv)
				}
				invOpenLine, _ = dec.InputPos()
				curInv = &Invoice{
					Currency:        "USD",
					MinorScale:      2,
					ClientID:        client.id,
					ClientName:      client.name,
					ClientTaxID:     client.regOrTax,
					ClientAddress1:  client.addr1,
					ClientAddress2:  client.addr2,
					ClientCity:      client.city,
					ClientState:     client.state,
					ClientPostcode:  client.post,
					ClientCountry:   client.country,
					LawFirmID:       firm.id,
					LawFirmName:     firm.name,
					LawFirmRegNum:   firm.regOrTax,
					LawFirmAddress1: firm.addr1,
					LawFirmAddress2: firm.addr2,
					LawFirmCity:     firm.city,
					LawFirmState:    firm.state,
					LawFirmPostcode: firm.post,
					LawFirmCountry:  firm.country,
					LawFirmMatterID: matter.lfMatterID,
					ClientMatterID:  matter.clMatterID,
					MatterName:      matter.name,
					MatterTaxID:     matter.taxID,
					PONumber:        matter.poNumber,
				}
				rawInvTotal, rawInvTotalField, rawInvTotalLine = "", "", 0
				rawInvNet, rawInvNetField, rawInvNetLine = "", "", 0
				rawInvTax, rawInvTaxField, rawInvTaxLine = "", "", 0
				pendingLines = nil
				pendingHeaderTaxes = nil
				matterStartIdx = 0
			case "fee", "expense", "inv_adj", "line_item", "inv_disc_cred", "matter_disc_cred", "matter_adj", "fee_item_disc_cred", "expense_item_disc_cred":
				if curInv == nil {
					if len(doc.Invoices) >= maxInv {
						return nil, fmt.Errorf("%w: invoice count exceeds maximum (%d)", ErrPayloadTooLarge, maxInv)
					}
					invOpenLine, _ = dec.InputPos()
					curInv = &Invoice{Currency: "USD", MinorScale: 2}
				}
				totalLineItems++
				if totalLineItems > maxLines {
					return nil, fmt.Errorf("%w: line item count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
				}
				openLine, _ := dec.InputPos()
				typ := "F"
				isDiscCred := false
				switch name {
				case "expense":
					typ = "E"
				case "inv_adj":
					typ = "IF"
				case "inv_disc_cred", "matter_disc_cred", "matter_adj", "fee_item_disc_cred":
					typ = "IF"
					isDiscCred = true
				case "expense_item_disc_cred":
					typ = "IE"
					isDiscCred = true
				}
				newLine := &pendingLine{
					openLine:   openLine,
					isDiscCred: isDiscCred,
					item: LineItem{
						RowIndex:        len(pendingLines) + 1,
						Type:            typ,
						LawFirmMatterID: matter.lfMatterID,
						ClientMatterID:  matter.clMatterID,
					},
				}
				if curLineMeta != nil {
					lineStack = append(lineStack, curLineMeta)
				}
				curLineMeta = newLine
				for _, attr := range t.Attr {
					if strings.EqualFold(attr.Name.Local, "type") {
						v := strings.ToUpper(strings.TrimSpace(attr.Value))
						switch v {
						case "EXPENSE":
							curLineMeta.item.Type = "E"
						case "FEE":
							curLineMeta.item.Type = "F"
						default:
							if v != "" {
								curLineMeta.item.Type = v
							}
						}
					}
				}
			case "tax", "tax_tier_detail":
				totalTaxElems++
				if totalTaxElems > maxSubElems {
					return nil, fmt.Errorf("%w: tax element count exceeds maximum (%d)", ErrPayloadTooLarge, maxSubElems)
				}
				if inTax {
					taxStack = append(taxStack, curTax)
				}
				inTax = true
				curTax = pendingLineTax{}
			case "tk", "timekeeper":
				inTK = true
				tkFirst, tkLast, tkID, tkClass, tkName = "", "", "", "", ""
			case "extend_header":
				if doc.Dialect == DialectXML20 && !explicitVersion {
					doc.Dialect = DialectXML21
				}
				curExt = &ExtendHeader{}
				curExtItems = nil
				inExtendData = false
				for _, attr := range t.Attr {
					switch strings.ToLower(attr.Name.Local) {
					case "vendor":
						curExt.Vendor = attr.Value
					case "app":
						curExt.App = attr.Value
					case "sequence":
						curExt.Sequence = attr.Value
					case "name":
						curExt.Name = attr.Value
					case "value":
						curExt.Value = attr.Value
					}
				}
			case "extend_data":
				if curExt != nil {
					inExtendData = true
					curExtDataName = ""
					curExtDataValue = ""
				}
			}

		case xml.CharData:
			if curText.Len()+len(t) > MaxXMLTokenSize {
				return nil, fmt.Errorf("ERR_XML_TOKEN_TOO_LARGE: character data exceeds %d bytes", MaxXMLTokenSize)
			}
			curText.Write(t)

		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			val := strings.TrimSpace(curText.String())
			curText.Reset()

			parent := ""
			if len(stack) >= 2 {
				parent = stack[len(stack)-2]
			}

			switch {
			case curExt != nil && name == "extend_header":
				if len(curExtItems) > 0 {
					for _, item := range curExtItems {
						if item.Vendor == "" {
							item.Vendor = curExt.Vendor
						}
						if item.App == "" {
							item.App = curExt.App
						}
						if item.Sequence == "" {
							item.Sequence = curExt.Sequence
						}
						if curInv != nil {
							if len(curInv.ExtendHeaders) >= maxLines {
								return nil, fmt.Errorf("%w: extend_header count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
							}
							curInv.ExtendHeaders = append(curInv.ExtendHeaders, item)
						} else {
							if !appendScopeExt(item) {
								return nil, fmt.Errorf("%w: extend_header count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
							}
						}
					}
				} else {
					if curExt.Value == "" && val != "" {
						curExt.Value = val
					}
					if curInv != nil {
						if len(curInv.ExtendHeaders) >= maxLines {
							return nil, fmt.Errorf("%w: extend_header count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
						}
						curInv.ExtendHeaders = append(curInv.ExtendHeaders, *curExt)
					} else {
						if !appendScopeExt(*curExt) {
							return nil, fmt.Errorf("%w: extend_header count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
						}
					}
				}
				curExt = nil
				curExtItems = nil
				inExtendData = false

			case curExt != nil && inExtendData && name == "extend_data":
				inExtendData = false
				if curExtDataName != "" || curExtDataValue != "" {
					totalExtElems++
					if totalExtElems > maxSubElems {
						return nil, fmt.Errorf("%w: extend_data count exceeds maximum (%d)", ErrPayloadTooLarge, maxSubElems)
					}
					curExtItems = append(curExtItems, ExtendHeader{
						Vendor:   curExt.Vendor,
						App:      curExt.App,
						Sequence: curExt.Sequence,
						Name:     curExtDataName,
						Value:    curExtDataValue,
					})
				}

			case curExt != nil && inExtendData:
				switch name {
				case "ext_name", "name":
					curExtDataName = val
				case "ext_value", "value":
					curExtDataValue = val
				}

			case curExt != nil && parent == "extend_header":
				switch name {
				case "vendor":
					curExt.Vendor = val
				case "app":
					curExt.App = val
				case "sequence":
					curExt.Sequence = val
				case "name":
					curExt.Name = val
				case "value":
					curExt.Value = val
				}

			case name == "regulatory_statement":
				if doc.Dialect == DialectXML20 && !explicitVersion {
					doc.Dialect = DialectXML21
				}
				if curInv != nil && val != "" {
					totalRegElems++
					if totalRegElems > maxSubElems {
						return nil, fmt.Errorf("%w: regulatory_statement count exceeds maximum (%d)", ErrPayloadTooLarge, maxSubElems)
					}
					curInv.RegulatoryStatements = append(curInv.RegulatoryStatements, val)
				}

			case inTax && (name == "tax" || name == "tax_tier_detail"):
				finishedTax := curTax
				if len(taxStack) > 0 {
					parentTax := taxStack[len(taxStack)-1]
					taxStack = taxStack[:len(taxStack)-1]
					// Nested <tax_tier_detail> inside <tax> records a distinct tax tier if it has amount/rate.
					if finishedTax.amtRaw != "" || finishedTax.rateRaw != "" {
						parentTax.hasTiers = true
						if curLineMeta != nil {
							curLineMeta.taxRaws = append(curLineMeta.taxRaws, finishedTax)
						} else if curInv != nil && finishedTax.amtRaw != "" {
							pendingHeaderTaxes = append(pendingHeaderTaxes, pendingAmt{
								raw:   finishedTax.amtRaw,
								field: "tx_amt",
								line:  finishedTax.amtLine,
							})
						}
					}
					curTax = parentTax
				} else {
					inTax = false
					if !finishedTax.hasTiers {
						if curLineMeta != nil {
							if finishedTax.amtRaw != "" || finishedTax.rateRaw != "" || finishedTax.taxType != "" {
								curLineMeta.taxRaws = append(curLineMeta.taxRaws, finishedTax)
							}
						} else if curInv != nil && finishedTax.amtRaw != "" {
							pendingHeaderTaxes = append(pendingHeaderTaxes, pendingAmt{
								raw:   finishedTax.amtRaw,
								field: "tx_amt",
								line:  finishedTax.amtLine,
							})
						}
					}
				}

			case inTax:
				lineNo, _ := dec.InputPos()
				switch name {
				case "tx_rate", "tax_rate", "rate":
					curTax.rateRaw = val
					curTax.rateLine = lineNo
				case "tx_amt", "tax_total", "tax_amount", "total":
					curTax.amtRaw = val
					curTax.amtLine = lineNo
				case "tx_type", "tax_type", "type":
					curTax.taxType = val
				case "tax_on_tax":
					up := strings.ToUpper(val)
					curTax.taxOnTax = up == "Y" || up == "YES" || up == "TRUE" || up == "1"
				}

			case inTKSum && name == "tksum":
				inTKSum = false
				if curTKSum.id != "" {
					switch {
					case curInv != nil:
						invTKSums[curTKSum.id] = curTKSum
					case inMatterScope:
						matterTKSums[curTKSum.id] = curTKSum
					case inClientScope:
						clientTKSums[curTKSum.id] = curTKSum
					default:
						firmTKSums[curTKSum.id] = curTKSum
					}
				}

			case inTKSum:
				switch name {
				case "tk_id", "id", "timekeeper_id":
					curTKSum.id = val
				case "tk_fname", "first_name", "fname":
					curTKSum.first = val
				case "tk_lname", "last_name", "lname":
					curTKSum.last = val
				case "tk_name", "timekeeper_name":
					curTKSum.name = val
				case "tk_level", "classification", "level":
					curTKSum.level = strings.ToUpper(val)
				}

			case inTK && (name == "tk" || name == "timekeeper"):
				inTK = false
				if curLineMeta != nil {
					if tkID != "" {
						curLineMeta.item.TimekeeperID = tkID
					}
					if tkClass != "" {
						curLineMeta.item.TimekeeperClass = strings.ToUpper(tkClass)
					}
					curLineMeta.item.TimekeeperFirst = tkFirst
					curLineMeta.item.TimekeeperLast = tkLast
					if curLineMeta.item.TimekeeperName == "" {
						if tkName != "" {
							curLineMeta.item.TimekeeperName = tkName
						} else {
							curLineMeta.item.TimekeeperName = strings.TrimSpace(tkFirst + " " + tkLast)
						}
					}
				}

			case inTK:
				switch name {
				case "tk_id", "id", "timekeeper_id":
					tkID = val
				case "tk_name", "timekeeper_name":
					tkName = val
				case "tk_fname", "first_name", "fname":
					tkFirst = val
				case "tk_lname", "last_name", "lname":
					tkLast = val
				case "tk_level", "classification", "level":
					tkClass = val
				}

			case curLineMeta != nil && (name == "fee" || name == "expense" || name == "inv_adj" || name == "line_item" || name == "inv_disc_cred" || name == "matter_disc_cred" || name == "matter_adj" || name == "fee_item_disc_cred" || name == "expense_item_disc_cred"):
				finished := curLineMeta
				if len(lineStack) > 0 {
					curLineMeta = lineStack[len(lineStack)-1]
					lineStack = lineStack[:len(lineStack)-1]
					// Only fold nested <*_disc_cred> adjustments into parent line; flag invalid nesting.
					if finished.isDiscCred {
						for _, adj := range finished.adjRaws {
							curLineMeta.adjRaws = append(curLineMeta.adjRaws, adj)
						}
					} else {
						lineNo, _ := dec.InputPos()
						doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
							Severity: "error",
							Code:     "ERR_XML_NESTING",
							Line:     lineNo,
							Field:    name,
							Message:  fmt.Sprintf("unexpected nested <%s> element inside line item", name),
						})
					}
				} else {
					if curInv != nil {
						if finished.item.LawFirmMatterID == "" && matter.lfMatterID != "" {
							finished.item.LawFirmMatterID = matter.lfMatterID
						}
						if finished.item.ClientMatterID == "" && matter.clMatterID != "" {
							finished.item.ClientMatterID = matter.clMatterID
						}
						pendingLines = append(pendingLines, finished)
					}
					curLineMeta = nil
				}

			case curLineMeta != nil:
				lineNo, _ := dec.InputPos()
				switch name {
				case "line_item_number", "charge_date_num", "line_no":
					curLineMeta.item.LineNumberRaw = val
				case "charge_type":
					curLineMeta.item.ChargeType = strings.ToUpper(val)
				case "exp_fee_inv_adj_type", "type", "disc_cred_category", "adj_type":
					upper := strings.ToUpper(val)
					switch upper {
					case "EXPENSE", "E":
						if curLineMeta.isDiscCred {
							curLineMeta.item.Type = "IE"
						} else {
							curLineMeta.item.Type = "E"
						}
					case "FEE", "F":
						if curLineMeta.isDiscCred {
							curLineMeta.item.Type = "IF"
						} else {
							curLineMeta.item.Type = "F"
						}
					default:
						if upper != "" {
							curLineMeta.item.Type = upper
						}
					}
				case "charge_date", "line_item_date", "date":
					curLineMeta.item.Date = checkXMLDate("LINE_ITEM_DATE", val)
				case "units", "line_item_number_of_units":
					curLineMeta.item.UnitsRaw = val
					if val != "" {
						v, err := ParseScaledE4(val)
						if err != nil {
							addDecimalErrAt(lineNo, name, val, err)
						} else {
							curLineMeta.item.UnitsE4 = v
						}
					}
				case "rate", "line_item_unit_cost":
					curLineMeta.item.RateRaw = val
					if val != "" {
						v, err := ParseScaledE4(val)
						if err != nil {
							addDecimalErrAt(lineNo, name, val, err)
						} else {
							curLineMeta.item.RateE4 = v
						}
					}
				case "base_amount":
					curLineMeta.item.BaseAmountRaw = val
					curLineMeta.baseLine = lineNo
				case "adjustment_amount", "line_item_adjustment_amount", "item_disc_cred_amount", "disc_cred_amount", "inv_disc_cred_amount", "matter_disc_cred_amount", "adj_amount", "discount":
					if val != "" {
						totalAdjElems++
						if totalAdjElems > maxSubElems {
							return nil, fmt.Errorf("%w: adjustment element count exceeds maximum (%d)", ErrPayloadTooLarge, maxSubElems)
						}
						curLineMeta.adjRaws = append(curLineMeta.adjRaws, pendingAmt{raw: val, field: name, line: lineNo})
					}
				case "total_amount", "line_item_total":
					curLineMeta.item.TotalRaw = val
					curLineMeta.totalLine = lineNo
				case "task_code", "line_item_task_code":
					curLineMeta.item.TaskCode = strings.ToUpper(val)
				case "expense_code", "line_item_expense_code":
					curLineMeta.item.ExpenseCode = strings.ToUpper(val)
				case "activity_code", "line_item_activity_code":
					curLineMeta.item.ActivityCode = strings.ToUpper(val)
				case "tk_id", "timekeeper_id":
					curLineMeta.item.TimekeeperID = val
				case "tk_name", "timekeeper_name":
					curLineMeta.item.TimekeeperName = val
				case "tk_fname", "first_name", "fname":
					curLineMeta.item.TimekeeperFirst = val
				case "tk_lname", "last_name", "lname":
					curLineMeta.item.TimekeeperLast = val
				case "tk_level", "timekeeper_classification":
					curLineMeta.item.TimekeeperClass = strings.ToUpper(val)
				case "charge_desc", "description", "line_item_description", "disc_cred_desc", "inv_disc_cred_desc", "matter_disc_cred_desc", "adj_desc":
					curLineMeta.item.Description = val
				}

			case curInv != nil && name == "invoice_info":
				// Totals are resolved in flushInv once final <inv_currency> is known.

			case curInv != nil && (parent == "invoice" || parent == "invoice_info"):
				lineNo, _ := dec.InputPos()
				switch name {
				case "inv_id", "invoice_number":
					curInv.InvoiceNumber = val
				case "inv_date", "invoice_date":
					curInv.InvoiceDate = checkXMLDate("INVOICE_DATE", val)
				case "inv_start_date", "billing_start_date":
					curInv.BillingStartDate = checkXMLDate("BILLING_START_DATE", val)
				case "inv_end_date", "billing_end_date":
					curInv.BillingEndDate = checkXMLDate("BILLING_END_DATE", val)
				case "inv_desc", "invoice_description":
					curInv.Description = val
				case "inv_currency", "currency":
					if val != "" {
						curInv.Currency = strings.ToUpper(val)
						if !IsValidISOCurrency(curInv.Currency) {
							doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
								Severity: "error",
								Code:     "ERR_INVALID_CURRENCY",
								Line:     lineNo,
								Field:    "INVOICE_CURRENCY",
								Message:  fmt.Sprintf("invalid ISO 4217 inv_currency %q at line %d", previewDiagStr(curInv.Currency), lineNo),
							})
						}
						curInv.MinorScale = CurrencyMinorScale(curInv.Currency)
					}
				case "inv_other_iso":
					if val != "" {
						otherCur := strings.ToUpper(val)
						if !IsValidISOCurrency(otherCur) {
							doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
								Severity: "error",
								Code:     "ERR_INVALID_CURRENCY",
								Line:     lineNo,
								Field:    "INVOICE_TAX_CURRENCY",
								Message:  fmt.Sprintf("invalid ISO 4217 inv_other_iso %q at line %d", previewDiagStr(otherCur), lineNo),
							})
						} else if curInv.InvoiceTaxCurrency == "" {
							curInv.InvoiceTaxCurrency = otherCur
						}
					}
				case "inv_total_net_due", "inv_total", "invoice_total":
					curInv.ReportedTotalRaw = val
					rawInvTotal = val
					rawInvTotalField = name
					rawInvTotalLine = lineNo
				case "inv_net_total", "invoice_net_total":
					curInv.ReportedNetTotalRaw = val
					rawInvNet = val
					rawInvNetField = name
					rawInvNetLine = lineNo
				case "inv_tax_total", "invoice_tax_total":
					curInv.ReportedTaxTotalRaw = val
					rawInvTax = val
					rawInvTaxField = name
					rawInvTaxLine = lineNo
				case "account_type":
					curInv.AccountType = val
				case "cl_matter_id", "client_matter_id":
					curInv.ClientMatterID = val
				case "lf_matter_id", "law_firm_matter_id":
					curInv.LawFirmMatterID = val
				case "matter_name":
					curInv.MatterName = val
				case "matter_tax_id":
					curInv.MatterTaxID = val
				case "po_number":
					curInv.PONumber = val
				}

			case name == "invoice":
				flushInv()

			case name == "matter":
				if curInv != nil {
					for i := matterStartIdx; i < len(pendingLines); i++ {
						if pendingLines[i].item.LawFirmMatterID == "" {
							pendingLines[i].item.LawFirmMatterID = matter.lfMatterID
						}
						if pendingLines[i].item.ClientMatterID == "" {
							pendingLines[i].item.ClientMatterID = matter.clMatterID
						}
					}
				} else {
					inMatterScope = false
					matterExts = nil
					clearMap(matterTKSums)
				}
				matter = matterInfo{}

			case name == "client":
				inClientScope = false
				inMatterScope = false
				clientExts = nil
				matterExts = nil
				clearMap(clientTKSums)
				clearMap(matterTKSums)
				client = entityInfo{}
				matter = matterInfo{}

			case name == "firm":
				inClientScope = false
				inMatterScope = false
				firmExts = nil
				clientExts = nil
				matterExts = nil
				clearMap(firmTKSums)
				clearMap(clientTKSums)
				clearMap(matterTKSums)
				firm = entityInfo{}
				client = entityInfo{}
				matter = matterInfo{}

			case parent == "firm" || parent == "lf_address":
				switch name {
				case "lf_id", "law_firm_id":
					firm.id = val
				case "lf_name", "law_firm_name":
					firm.name = val
				case "lf_tax_id", "law_firm_reg_num":
					firm.regOrTax = val
				case "address_1":
					firm.addr1 = val
				case "address_2":
					firm.addr2 = val
				case "city":
					firm.city = val
				case "state", "state_province":
					firm.state = val
				case "zip", "postcode", "zip_postal_code":
					firm.post = val
				case "country":
					firm.country = val
				}

			case parent == "client" || parent == "cl_address":
				switch name {
				case "cl_id", "client_id":
					client.id = val
				case "cl_name", "client_name":
					client.name = val
				case "cl_tax_id", "client_tax_id":
					client.regOrTax = val
				case "address_1":
					client.addr1 = val
				case "address_2":
					client.addr2 = val
				case "city":
					client.city = val
				case "state", "state_province":
					client.state = val
				case "zip", "postcode", "zip_postal_code":
					client.post = val
				case "country":
					client.country = val
				}

			case parent == "matter":
				switch name {
				case "lf_matter_id", "law_firm_matter_id":
					matter.lfMatterID = val
				case "cl_matter_id", "client_matter_id":
					matter.clMatterID = val
				case "matter_name":
					matter.name = val
				case "matter_tax_id":
					matter.taxID = val
				case "po_number":
					matter.poNumber = val
				}
				if curInv != nil {
					curInv.LawFirmMatterID = firstNonEmptyStr(curInv.LawFirmMatterID, matter.lfMatterID)
					curInv.ClientMatterID = firstNonEmptyStr(curInv.ClientMatterID, matter.clMatterID)
					curInv.MatterName = firstNonEmptyStr(curInv.MatterName, matter.name)
					curInv.MatterTaxID = firstNonEmptyStr(curInv.MatterTaxID, matter.taxID)
					curInv.PONumber = firstNonEmptyStr(curInv.PONumber, matter.poNumber)
				}
			}

			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}

	flushInv()
	if len(doc.Invoices) == 0 {
		return nil, fmt.Errorf("%w: no <invoice> elements found in LEDES XML", ErrTruncatedRow)
	}
	return doc, nil
}

func isValidXML10Rune(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		(r >= 0x20 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0xFFFD) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}

func xmlDecodedUTF8Len(s string) int {
	n := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && size == 1) || !isValidXML10Rune(r) {
			n += 3 // xml.EscapeText substitutes U+FFFD
		} else {
			n += size
		}
		i += size
	}
	return n
}

type singleByteUTF8Reader struct {
	r       io.Reader
	win1252 bool
	buf     [4096]byte
	pending bytes.Buffer
}

func newSingleByteUTF8Reader(r io.Reader, win1252 bool) io.Reader {
	return &singleByteUTF8Reader{r: r, win1252: win1252}
}

func (s *singleByteUTF8Reader) Read(p []byte) (int, error) {
	if s.pending.Len() > 0 {
		return s.pending.Read(p)
	}
	n, err := s.r.Read(s.buf[:])
	if n > 0 {
		for i := 0; i < n; i++ {
			b := s.buf[i]
			if b < 0x80 {
				s.pending.WriteByte(b)
			} else if s.win1252 {
				if r, ok := cp1252ToRune[b]; ok {
					s.pending.WriteRune(r)
				} else if b == 0x81 || b == 0x8D || b == 0x8F || b == 0x90 || b == 0x9D {
					s.pending.WriteRune('\uFFFD')
				} else {
					s.pending.WriteRune(rune(b))
				}
			} else {
				s.pending.WriteRune(rune(b))
			}
		}
		outN, _ := s.pending.Read(p)
		if s.pending.Len() > 0 {
			return outN, nil
		}
		return outN, err
	}
	return 0, err
}

// FormatXMLDocument serializes a Document into deterministic LEDES XML 2.0, 2.1, or 2.2.
func FormatXMLDocument(doc *Document, target Dialect) ([]byte, error) {
	if doc == nil {
		return nil, ErrUnknownDialect
	}
	if len(doc.Invoices) == 0 {
		return nil, fmt.Errorf("%w: no invoices to format", ErrTruncatedRow)
	}
	rootTag := "ledesxmlebilling2.1"
	ns := "http://www.ledes.org/ledes21.xsd"
	ver := "2.1"
	switch target {
	case DialectXML20:
		rootTag = "ledesxmlebilling2.0"
		ns = "http://www.ledes.org/ledes20.xsd"
		ver = "2.0"
	case DialectXML22:
		rootTag = "ledesxmlebilling2.2"
		ns = "http://www.ledes.org/ledes22.xsd"
		ver = "2.2"
	}

	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<` + rootTag + ` xmlns="` + ns + `" version="` + ver + `">` + "\n")

	var writeErr error
	writeTag := func(indent, tag, val string) {
		if writeErr != nil || val == "" {
			return
		}
		if len(val)*3 > MaxXMLTokenSize && xmlDecodedUTF8Len(val) > MaxXMLTokenSize {
			writeErr = fmt.Errorf("%w: element <%s> text exceeds %d bytes", ErrPayloadTooLarge, tag, MaxXMLTokenSize)
			return
		}
		buf.WriteString(indent)
		buf.WriteByte('<')
		buf.WriteString(tag)
		buf.WriteByte('>')
		_ = xml.EscapeText(&buf, []byte(val))
		buf.WriteString("</")
		buf.WriteString(tag)
		buf.WriteString(">\n")
	}

	for _, inv := range doc.Invoices {
		ms := inv.MinorScale
		if inv.Currency != "" {
			ms = CurrencyMinorScale(inv.Currency)
		} else if ms == 0 {
			ms = 2
		}
		cur := firstNonEmptyStr(inv.Currency, "USD")

		var computedNet, computedTax int64
		hasLineTax := false
		for _, li := range inv.LineItems {
			lineNet := li.ReportedTotalMinor
			if li.TaxInclusive {
				var ok bool
				lineNet, ok = AddInt64Checked(lineNet, -li.TaxTotalMinor)
				if li.TaxTotalMinor == math.MinInt64 || !ok {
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
			if len(li.Taxes) > 0 || li.TaxRateE10 != 0 || li.TaxRateE6 != 0 || li.TaxTotalMinor != 0 || li.TaxType != "" {
				hasLineTax = true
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
			var ok bool
			invTot, ok = AddInt64Checked(invNet, invTax)
			if !ok {
				return nil, fmt.Errorf("%w: invoice %q total overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
			}
		}

		buf.WriteString("  <firm>\n")
		writeTag("    ", "lf_id", inv.LawFirmID)
		writeTag("    ", "lf_name", inv.LawFirmName)
		writeTag("    ", "lf_tax_id", inv.LawFirmRegNum)
		writeTag("    ", "address_1", inv.LawFirmAddress1)
		writeTag("    ", "address_2", inv.LawFirmAddress2)
		writeTag("    ", "city", inv.LawFirmCity)
		writeTag("    ", "state", inv.LawFirmState)
		writeTag("    ", "zip", inv.LawFirmPostcode)
		writeTag("    ", "country", inv.LawFirmCountry)
		buf.WriteString("    <client>\n")
		writeTag("      ", "cl_id", inv.ClientID)
		writeTag("      ", "cl_name", inv.ClientName)
		writeTag("      ", "cl_tax_id", inv.ClientTaxID)
		writeTag("      ", "address_1", inv.ClientAddress1)
		writeTag("      ", "address_2", inv.ClientAddress2)
		writeTag("      ", "city", inv.ClientCity)
		writeTag("      ", "state", inv.ClientState)
		writeTag("      ", "zip", inv.ClientPostcode)
		writeTag("      ", "country", inv.ClientCountry)
		buf.WriteString("      <invoice>\n")
		buf.WriteString("        <invoice_info>\n")
		startDate := inv.BillingStartDate
		endDate := inv.BillingEndDate
		if startDate == "" || endDate == "" {
			var minLineDate, maxLineDate string
			for _, li := range inv.LineItems {
				if li.Date != "" {
					if minLineDate == "" || li.Date < minLineDate {
						minLineDate = li.Date
					}
					if maxLineDate == "" || li.Date > maxLineDate {
						maxLineDate = li.Date
					}
				}
			}
			if startDate == "" {
				startDate = firstNonEmptyStr(minLineDate, inv.InvoiceDate)
			}
			if endDate == "" {
				endDate = firstNonEmptyStr(maxLineDate, inv.InvoiceDate)
			}
		}
		writeTag("          ", "inv_id", inv.InvoiceNumber)
		writeTag("          ", "inv_date", inv.InvoiceDate)
		writeTag("          ", "inv_start_date", startDate)
		writeTag("          ", "inv_end_date", endDate)
		writeTag("          ", "inv_currency", cur)
		writeTag("          ", "inv_other_iso", inv.InvoiceTaxCurrency)
		writeTag("          ", "account_type", inv.AccountType)
		writeTag("          ", "inv_desc", inv.Description)
		writeTag("          ", "inv_net_total", FormatMinor(invNet, ms))
		writeTag("          ", "inv_tax_total", FormatMinor(invTax, ms))
		writeTag("          ", "inv_total_net_due", FormatMinor(invTot, ms))
		if ver == "2.1" || ver == "2.2" {
			for _, rs := range inv.RegulatoryStatements {
				writeTag("          ", "regulatory_statement", rs)
			}
			for _, eh := range inv.ExtendHeaders {
				if writeErr != nil {
					break
				}
				attrWorstCase := 0
				for _, ap := range []struct {
					key string
					val string
				}{
					{"vendor", eh.Vendor},
					{"app", eh.App},
					{"sequence", eh.Sequence},
					{"name", eh.Name},
				} {
					if ap.val != "" {
						attrWorstCase += len(ap.key) + len(ap.val)*3
					}
				}
				attrsFit := attrWorstCase <= MaxXMLAttrBytes
				if !attrsFit {
					attrExact := 0
					for _, ap := range []struct {
						key string
						val string
					}{
						{"vendor", eh.Vendor},
						{"app", eh.App},
						{"sequence", eh.Sequence},
						{"name", eh.Name},
					} {
						if ap.val != "" {
							attrExact += len(ap.key) + xmlDecodedUTF8Len(ap.val)
						}
					}
					attrsFit = attrExact <= MaxXMLAttrBytes
				}
				if attrsFit {
					if len(eh.Value)*3 > MaxXMLTokenSize && xmlDecodedUTF8Len(eh.Value) > MaxXMLTokenSize {
						writeErr = fmt.Errorf("%w: element <extend_header> text exceeds %d bytes", ErrPayloadTooLarge, MaxXMLTokenSize)
						break
					}
					buf.WriteString("          <extend_header")
					if eh.Vendor != "" {
						buf.WriteString(` vendor="`)
						_ = xml.EscapeText(&buf, []byte(eh.Vendor))
						buf.WriteByte('"')
					}
					if eh.App != "" {
						buf.WriteString(` app="`)
						_ = xml.EscapeText(&buf, []byte(eh.App))
						buf.WriteByte('"')
					}
					if eh.Sequence != "" {
						buf.WriteString(` sequence="`)
						_ = xml.EscapeText(&buf, []byte(eh.Sequence))
						buf.WriteByte('"')
					}
					if eh.Name != "" {
						buf.WriteString(` name="`)
						_ = xml.EscapeText(&buf, []byte(eh.Name))
						buf.WriteByte('"')
					}
					buf.WriteByte('>')
					_ = xml.EscapeText(&buf, []byte(eh.Value))
					buf.WriteString("</extend_header>\n")
				} else {
					buf.WriteString("          <extend_header>\n")
					writeTag("            ", "vendor", eh.Vendor)
					writeTag("            ", "app", eh.App)
					writeTag("            ", "sequence", eh.Sequence)
					buf.WriteString("            <extend_data>\n")
					writeTag("              ", "ext_name", firstNonEmptyStr(eh.Name, "ext"))
					if eh.Value == "" {
						buf.WriteString("              <ext_value></ext_value>\n")
					} else {
						writeTag("              ", "ext_value", eh.Value)
					}
					buf.WriteString("            </extend_data>\n")
					buf.WriteString("          </extend_header>\n")
				}
			}
		}
		buf.WriteString("        </invoice_info>\n")

		if !hasLineTax && invTax != 0 {
			buf.WriteString("        <tax>\n")
			writeTag("          ", "tx_amt", FormatMinor(invTax, ms))
			buf.WriteString("        </tax>\n")
		}

		type xmlMatterKey struct {
			lfMatterID string
			clMatterID string
		}
		type xmlMatterGroup struct {
			key   xmlMatterKey
			items []LineItem
		}
		var matterGroups []xmlMatterGroup
		groupIdxByKey := make(map[xmlMatterKey]int)
		for _, li := range inv.LineItems {
			mk := xmlMatterKey{
				lfMatterID: firstNonEmptyStr(li.LawFirmMatterID, inv.LawFirmMatterID),
				clMatterID: firstNonEmptyStr(li.ClientMatterID, inv.ClientMatterID),
			}
			idx, ok := groupIdxByKey[mk]
			if !ok {
				idx = len(matterGroups)
				groupIdxByKey[mk] = idx
				matterGroups = append(matterGroups, xmlMatterGroup{key: mk})
			}
			matterGroups[idx].items = append(matterGroups[idx].items, li)
		}
		if len(matterGroups) == 0 {
			matterGroups = append(matterGroups, xmlMatterGroup{
				key: xmlMatterKey{
					lfMatterID: inv.LawFirmMatterID,
					clMatterID: inv.ClientMatterID,
				},
			})
		}

		globalLineIdx := 0
		for mgIdx, mg := range matterGroups {
			buf.WriteString("        <matter>\n")
			writeTag("          ", "lf_matter_id", mg.key.lfMatterID)
			writeTag("          ", "cl_matter_id", mg.key.clMatterID)
			if mgIdx == 0 {
				writeTag("          ", "matter_name", inv.MatterName)
				writeTag("          ", "matter_tax_id", inv.MatterTaxID)
				writeTag("          ", "po_number", inv.PONumber)
			}
			for _, li := range mg.items {
				globalLineIdx++
				tag := "fee"
				switch li.Type {
				case "E":
					tag = "expense"
				case "IF", "IE":
					tag = "inv_adj"
				}
				lineNo := li.LineNumber
				if lineNo <= 0 {
					lineNo = globalLineIdx
				}
				buf.WriteString("          <" + tag)
				if li.Type != "" {
					if len("type")+len(li.Type)*3 > MaxXMLAttrBytes && len("type")+xmlDecodedUTF8Len(li.Type) > MaxXMLAttrBytes {
						return nil, fmt.Errorf("%w: element <%s> attribute bytes exceed %d", ErrPayloadTooLarge, tag, MaxXMLAttrBytes)
					}
					buf.WriteString(` type="`)
					_ = xml.EscapeText(&buf, []byte(li.Type))
					buf.WriteByte('"')
				}
				buf.WriteString(">\n")
				writeTag("            ", "line_item_number", strconv.Itoa(lineNo))
				writeTag("            ", "charge_date", li.Date)
				writeTag("            ", "charge_type", li.ChargeType)
				writeTag("            ", "tk_id", li.TimekeeperID)
				writeTag("            ", "tk_name", li.TimekeeperName)
				writeTag("            ", "tk_fname", li.TimekeeperFirst)
				writeTag("            ", "tk_lname", li.TimekeeperLast)
				writeTag("            ", "tk_level", li.TimekeeperClass)
				writeTag("            ", "task_code", li.TaskCode)
				if tag != "expense" {
					writeTag("            ", "activity_code", li.ActivityCode)
				}
				if tag != "fee" {
					writeTag("            ", "expense_code", li.ExpenseCode)
				}
				writeTag("            ", "charge_desc", firstNonEmptyStr(li.Description, "N/A"))
				outUnitsE4 := li.UnitsE4
				outRateE4 := li.RateE4
				if outRateE4 < 0 && outRateE4 != math.MinInt64 && outUnitsE4 != math.MinInt64 {
					outUnitsE4 = -outUnitsE4
					outRateE4 = -outRateE4
				}
				writeTag("            ", "units", FormatScaledE4(outUnitsE4))
				writeTag("            ", "rate", FormatScaledE4(outRateE4))
				if li.BaseAmountRaw != "" || li.BaseAmountMinor != 0 {
					writeTag("            ", "base_amount", FormatMinor(li.BaseAmountMinor, ms))
				}
				if li.AdjustmentMinor != 0 {
					writeTag("            ", "adjustment_amount", FormatMinor(li.AdjustmentMinor, ms))
				}
				lineNetMinor := li.ReportedTotalMinor
				if li.TaxInclusive {
					if li.TaxTotalMinor == math.MinInt64 {
						return nil, fmt.Errorf("%w: invoice %q line net overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
					}
					var ok bool
					lineNetMinor, ok = AddInt64Checked(lineNetMinor, -li.TaxTotalMinor)
					if !ok {
						return nil, fmt.Errorf("%w: invoice %q line net overflows int64", ErrPayloadTooLarge, inv.InvoiceNumber)
					}
				}
				writeTag("            ", "total_amount", FormatMinor(lineNetMinor, ms))
				if len(li.Taxes) > 0 {
					for _, lt := range li.Taxes {
						buf.WriteString("            <tax>\n")
						if lt.RateE10 != 0 || lt.RateE6 != 0 {
							writeTag("              ", "tx_rate", FormatTaxRate(lt.RateE10, lt.RateE6))
						}
						writeTag("              ", "tx_amt", FormatMinor(lt.TotalMinor, ms))
						writeTag("              ", "tx_type", lt.Type)
						if lt.TaxOnTax && ver == "2.2" {
							writeTag("              ", "tax_on_tax", "Y")
						}
						buf.WriteString("            </tax>\n")
					}
				} else if li.TaxRateE10 != 0 || li.TaxRateE6 != 0 || li.TaxTotalMinor != 0 || li.TaxType != "" {
					buf.WriteString("            <tax>\n")
					if li.TaxRateE10 != 0 || li.TaxRateE6 != 0 {
						writeTag("              ", "tx_rate", FormatTaxRate(li.TaxRateE10, li.TaxRateE6))
					}
					writeTag("              ", "tx_amt", FormatMinor(li.TaxTotalMinor, ms))
					writeTag("              ", "tx_type", li.TaxType)
					buf.WriteString("            </tax>\n")
				}
				buf.WriteString("          </" + tag + ">\n")
			}
			buf.WriteString("        </matter>\n")
		}

		buf.WriteString("      </invoice>\n")
		buf.WriteString("    </client>\n")
		buf.WriteString("  </firm>\n")
		if writeErr != nil {
			return nil, writeErr
		}
	}

	if writeErr != nil {
		return nil, writeErr
	}
	buf.WriteString("</" + rootTag + ">\n")
	return buf.Bytes(), nil
}
