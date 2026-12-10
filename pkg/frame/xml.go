package frame

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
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
// and <!DOCTYPE / <!ENTITY declarations using a zero-allocation streaming scan.
func ScanXMLFirewall(raw []byte) error {
	if hasUTF16BOM(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return ErrUnknownDialect
	}
	trimmed, _ := StripBOM(raw)
	for i := 0; i < len(trimmed); {
		idx := bytes.IndexByte(trimmed[i:], '<')
		if idx < 0 {
			return nil
		}
		pos := i + idx
		rest := trimmed[pos:]
		if len(rest) >= 2 && rest[1] == '!' {
			if hasPrefixFoldASCII(rest, "<!doctype") || hasPrefixFoldASCII(rest, "<!entity") {
				return ErrXMLDTDProhibited
			}
		}
		i = pos + 1
	}
	return nil
}

// ParseXMLDocument streams LEDES XML 2.0 / 2.1 into the unified Document AST with depth <= 16.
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

	// Check non-ASCII mojibake if requested/detected
	cleaned, encDiags, hadMojibake, encRepairs := ScanAndRepairEncoding(trimmed, opts.RepairMojibake)
	doc.HadMojibake = hadMojibake
	doc.Diagnostics = append(doc.Diagnostics, encDiags...)
	doc.Repairs = append(doc.Repairs, encRepairs...)

	dec := xml.NewDecoder(bytes.NewReader(cleaned))
	dec.Entity = map[string]string{} // disable custom XML entity expansion
	dec.Strict = true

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

	var stack []string
	var curText strings.Builder
	var firm entityInfo
	var client entityInfo
	var matter matterInfo
	var curInv *Invoice
	var curLine *LineItem
	var curTax struct {
		rate, total, taxType string
	}
	var curExt *ExtendHeader
	inTax := false
	inTK := false
	var tkFirst, tkLast, tkID, tkClass string

	var rawInvTotal, rawInvTotalField string
	var rawInvNet, rawInvNetField string
	var rawInvTax, rawInvTaxField string
	var seenLineNums map[int]bool

	nextLineNum := 0
	maxInv, maxLines := EffectiveLimits(opts)
	totalLineItems := 0

	addDecimalErr := func(field, rawVal string, err error) {
		line, _ := dec.InputPos()
		doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
			Severity: "error",
			Code:     "ERR_INVALID_DECIMAL",
			Line:     line,
			Field:    field,
			Message:  fmt.Sprintf("invalid %s %q: %v", field, previewDiagStr(rawVal), err),
		})
	}
	addOverflowErr := func(field, msg string) {
		line, _ := dec.InputPos()
		doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
			Severity: "error",
			Code:     "ERR_DECIMAL_OVERFLOW",
			Line:     line,
			Field:    field,
			Message:  msg,
		})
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
	resolveInvoiceTotals := func() {
		if curInv == nil {
			return
		}
		ms := curInv.MinorScale
		if rawInvTotal != "" {
			v, err := ParseMinor(rawInvTotal, ms)
			if err != nil {
				addDecimalErr(rawInvTotalField, rawInvTotal, err)
			} else {
				curInv.ReportedTotalMinor = v
			}
			rawInvTotal = ""
		}
		if rawInvNet != "" {
			v, err := ParseMinor(rawInvNet, ms)
			if err != nil {
				addDecimalErr(rawInvNetField, rawInvNet, err)
			} else {
				curInv.ReportedNetTotalMinor = v
			}
			rawInvNet = ""
		}
		if rawInvTax != "" {
			v, err := ParseMinor(rawInvTax, ms)
			if err != nil {
				addDecimalErr(rawInvTaxField, rawInvTax, err)
			} else {
				curInv.ReportedTaxTotalMinor = v
			}
			rawInvTax = ""
		}
	}

	flushInv := func() {
		if curInv != nil {
			resolveInvoiceTotals()
			if isISODateStr(curInv.BillingStartDate) && isISODateStr(curInv.BillingEndDate) && curInv.BillingStartDate > curInv.BillingEndDate {
				line, _ := dec.InputPos()
				doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
					Severity: "error",
					Code:     "ERR_DATE_OUT_OF_PERIOD",
					Line:     line,
					Field:    "BILLING_START_DATE",
					Message:  fmt.Sprintf("invoice %s BILLING_START_DATE (%s) exceeds BILLING_END_DATE (%s)", curInv.InvoiceNumber, curInv.BillingStartDate, curInv.BillingEndDate),
				})
			}
			doc.Invoices = append(doc.Invoices, *curInv)
			curInv = nil
		}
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
				case "ledesxmlebilling2.1", "ledesxml2.1":
					doc.Dialect = DialectXML21
				case "ledesxmlebilling2.0", "ledesxml2.0":
					doc.Dialect = DialectXML20
				case "ledesxmlebilling", "ledesxml", "ledesxm":
					for _, attr := range t.Attr {
						lowerVal := strings.ToLower(attr.Value)
						if strings.Contains(lowerVal, "2.1") || strings.Contains(lowerVal, "ledes21") {
							doc.Dialect = DialectXML21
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
			case "client":
				client = entityInfo{}
				matter = matterInfo{}
			case "matter":
				matter = matterInfo{}
			case "invoice":
				flushInv()
				if len(doc.Invoices) >= maxInv {
					return nil, fmt.Errorf("%w: invoice count exceeds maximum (%d)", ErrPayloadTooLarge, maxInv)
				}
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
				rawInvTotal, rawInvTotalField = "", ""
				rawInvNet, rawInvNetField = "", ""
				rawInvTax, rawInvTaxField = "", ""
				seenLineNums = make(map[int]bool)
				nextLineNum = 0
			case "fee", "expense", "inv_adj", "line_item":
				if curInv == nil {
					if len(doc.Invoices) >= maxInv {
						return nil, fmt.Errorf("%w: invoice count exceeds maximum (%d)", ErrPayloadTooLarge, maxInv)
					}
					curInv = &Invoice{Currency: "USD", MinorScale: 2}
					seenLineNums = make(map[int]bool)
				}
				totalLineItems++
				if totalLineItems > maxLines {
					return nil, fmt.Errorf("%w: line item count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
				}
				nextLineNum++
				typ := "F"
				if name == "expense" {
					typ = "E"
				} else if name == "inv_adj" {
					typ = "IF"
				}
				curLine = &LineItem{
					RowIndex:   nextLineNum,
					LineNumber: nextLineNum,
					Type:       typ,
				}
				for _, attr := range t.Attr {
					if strings.EqualFold(attr.Name.Local, "type") {
						v := strings.ToUpper(strings.TrimSpace(attr.Value))
						switch v {
						case "EXPENSE":
							curLine.Type = "E"
						case "FEE":
							curLine.Type = "F"
						default:
							if v != "" {
								curLine.Type = v
							}
						}
					}
				}
			case "tax":
				inTax = true
				curTax.rate, curTax.total, curTax.taxType = "", "", ""
			case "tk", "timekeeper":
				inTK = true
				tkFirst, tkLast, tkID, tkClass = "", "", "", ""
			case "extend_header":
				doc.Dialect = DialectXML21
				curExt = &ExtendHeader{}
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
				if curExt.Value == "" && val != "" {
					curExt.Value = val
				}
				if curInv != nil {
					if len(curInv.ExtendHeaders) >= maxLines {
						return nil, fmt.Errorf("%w: extend_header count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
					}
					curInv.ExtendHeaders = append(curInv.ExtendHeaders, *curExt)
				}
				curExt = nil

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
				doc.Dialect = DialectXML21
				if curInv != nil && val != "" {
					if len(curInv.RegulatoryStatements) >= maxLines {
						return nil, fmt.Errorf("%w: regulatory_statement count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
					}
					curInv.RegulatoryStatements = append(curInv.RegulatoryStatements, val)
				}

			case inTax && name == "tax":
				inTax = false
				if curLine != nil {
					var lt LineTax
					if curTax.rate != "" {
						lt.RateRaw = curTax.rate
						v, err := ParseScaledE6(curTax.rate)
						if err != nil {
							addDecimalErr("tx_rate", curTax.rate, err)
						} else {
							lt.RateE6 = v
						}
					}
					if curTax.total != "" && curInv != nil {
						lt.TotalRaw = curTax.total
						v, err := ParseMinor(curTax.total, curInv.MinorScale)
						if err != nil {
							addDecimalErr("tx_amt", curTax.total, err)
						} else {
							lt.TotalMinor = v
							if newTax, ok := AddInt64Checked(curInv.ComputedTaxMinor, v); ok {
								curInv.ComputedTaxMinor = newTax
							} else {
								addOverflowErr("tx_amt", "invoice tax total overflows int64")
							}
						}
					}
					if curTax.taxType != "" {
						lt.Type = strings.ToUpper(curTax.taxType)
					}
					curLine.Taxes = append(curLine.Taxes, lt)
					if len(curLine.Taxes) == 1 {
						curLine.TaxRateE6 = lt.RateE6
						curLine.TaxRateRaw = lt.RateRaw
						curLine.TaxTotalMinor = lt.TotalMinor
						curLine.TaxTotalRaw = lt.TotalRaw
						curLine.TaxType = lt.Type
					} else {
						if newRate, ok := AddInt64Checked(curLine.TaxRateE6, lt.RateE6); ok {
							curLine.TaxRateE6 = newRate
						} else {
							addOverflowErr("tx_rate", "line tax rate sum overflows int64")
						}
						if newTot, ok := AddInt64Checked(curLine.TaxTotalMinor, lt.TotalMinor); ok {
							curLine.TaxTotalMinor = newTot
						} else {
							addOverflowErr("tx_amt", "line tax total sum overflows int64")
						}
						curLine.TaxRateRaw = ""
						curLine.TaxTotalRaw = ""
						if lt.Type != "" && !strings.Contains(curLine.TaxType, lt.Type) {
							if curLine.TaxType == "" {
								curLine.TaxType = lt.Type
							} else {
								curLine.TaxType += "+" + lt.Type
							}
						}
					}
				} else if curInv != nil && curTax.total != "" {
					tx, err := ParseMinor(curTax.total, curInv.MinorScale)
					if err != nil {
						addDecimalErr("tx_amt", curTax.total, err)
					} else {
						if curInv.ReportedTaxTotalRaw == "" {
							if newRep, ok := AddInt64Checked(curInv.ReportedTaxTotalMinor, tx); ok {
								curInv.ReportedTaxTotalMinor = newRep
							} else {
								addOverflowErr("tx_amt", "invoice reported tax total overflows int64")
							}
						}
						if newComp, ok := AddInt64Checked(curInv.ComputedTaxMinor, tx); ok {
							curInv.ComputedTaxMinor = newComp
						} else {
							addOverflowErr("tx_amt", "invoice computed tax total overflows int64")
						}
					}
				}

			case inTax:
				switch name {
				case "tx_rate", "tax_rate", "rate":
					curTax.rate = val
				case "tx_amt", "tax_total", "tax_amount", "total":
					curTax.total = val
				case "tx_type", "tax_type", "type":
					curTax.taxType = val
				}

			case inTK && (name == "tk" || name == "timekeeper"):
				inTK = false
				if curLine != nil {
					if tkID != "" {
						curLine.TimekeeperID = tkID
					}
					if tkClass != "" {
						curLine.TimekeeperClass = strings.ToUpper(tkClass)
					}
					curLine.TimekeeperFirst = tkFirst
					curLine.TimekeeperLast = tkLast
					if curLine.TimekeeperName == "" {
						curLine.TimekeeperName = strings.TrimSpace(tkFirst + " " + tkLast)
					}
				}

			case inTK:
				switch name {
				case "tk_id", "id", "timekeeper_id":
					tkID = val
				case "tk_fname", "first_name", "fname":
					tkFirst = val
				case "tk_lname", "last_name", "lname":
					tkLast = val
				case "tk_level", "classification", "level":
					tkClass = val
				}

			case curLine != nil && (name == "fee" || name == "expense" || name == "inv_adj" || name == "line_item"):
				if curInv != nil {
					ms := curInv.MinorScale
					if curLine.LineNumberRaw != "" {
						if n, lErr := strconv.Atoi(curLine.LineNumberRaw); lErr != nil || n <= 0 {
							line, _ := dec.InputPos()
							doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
								Severity: "error",
								Code:     "ERR_INVALID_LINE_NUMBER",
								Line:     line,
								Field:    "LINE_ITEM_NUMBER",
								Message:  fmt.Sprintf("invalid line_item_number %q (expected positive integer)", previewDiagStr(curLine.LineNumberRaw)),
							})
						} else {
							curLine.LineNumber = n
						}
					}
					if seenLineNums != nil && curLine.LineNumber > 0 {
						if seenLineNums[curLine.LineNumber] {
							line, _ := dec.InputPos()
							doc.Diagnostics = append(doc.Diagnostics, Diagnostic{
								Severity: "error",
								Code:     "ERR_DUPLICATE_LINE_NUMBER",
								Line:     line,
								Field:    "LINE_ITEM_NUMBER",
								Message:  fmt.Sprintf("invoice %s has duplicate line_item_number %d", curInv.InvoiceNumber, curLine.LineNumber),
							})
						} else {
							seenLineNums[curLine.LineNumber] = true
						}
					}
					compTot, ok := CalcLineTotalMinorChecked(curLine.UnitsE4, curLine.RateE4, curLine.AdjustmentMinor, ms, rounding)
					if !ok {
						addOverflowErr("total_amount", fmt.Sprintf("line %d total overflows int64", curLine.LineNumber))
					} else {
						curLine.ComputedTotalMinor = compTot
					}
					if newNet, ok := AddInt64Checked(curInv.ComputedNetMinor, curLine.ReportedTotalMinor); ok {
						curInv.ComputedNetMinor = newNet
					} else {
						addOverflowErr("total_amount", fmt.Sprintf("invoice %s net total sum overflows int64", curInv.InvoiceNumber))
					}
					curLine.LawFirmMatterID = curInv.LawFirmMatterID
					curLine.ClientMatterID = curInv.ClientMatterID
					curInv.LineItems = append(curInv.LineItems, *curLine)
				}
				curLine = nil

			case curLine != nil:
				ms := 2
				if curInv != nil {
					ms = curInv.MinorScale
				}
				switch name {
				case "line_item_number", "charge_date_num", "line_no":
					curLine.LineNumberRaw = val
					if n, err := strconv.Atoi(val); err == nil && n > 0 {
						curLine.LineNumber = n
					}
				case "exp_fee_inv_adj_type", "charge_type", "type":
					upper := strings.ToUpper(val)
					switch upper {
					case "EXPENSE":
						curLine.Type = "E"
					case "FEE":
						curLine.Type = "F"
					default:
						if upper != "" {
							curLine.Type = upper
						}
					}
				case "charge_date", "line_item_date", "date":
					curLine.Date = checkXMLDate("LINE_ITEM_DATE", val)
				case "units", "line_item_number_of_units":
					curLine.UnitsRaw = val
					if val != "" {
						v, err := ParseScaledE4(val)
						if err != nil {
							addDecimalErr(name, val, err)
						} else {
							curLine.UnitsE4 = v
						}
					}
				case "rate", "line_item_unit_cost":
					curLine.RateRaw = val
					if val != "" {
						v, err := ParseScaledE4(val)
						if err != nil {
							addDecimalErr(name, val, err)
						} else {
							curLine.RateE4 = v
						}
					}
				case "base_amount", "adjustment_amount", "line_item_adjustment_amount":
					if name != "base_amount" {
						curLine.AdjustmentRaw = val
						if val != "" {
							v, err := ParseMinor(val, ms)
							if err != nil {
								addDecimalErr(name, val, err)
							} else {
								curLine.AdjustmentMinor = v
							}
						}
					}
				case "total_amount", "line_item_total":
					curLine.TotalRaw = val
					if val != "" {
						v, err := ParseMinor(val, ms)
						if err != nil {
							addDecimalErr(name, val, err)
						} else {
							curLine.ReportedTotalMinor = v
						}
					}
				case "task_code", "line_item_task_code":
					curLine.TaskCode = strings.ToUpper(val)
				case "expense_code", "line_item_expense_code":
					curLine.ExpenseCode = strings.ToUpper(val)
				case "activity_code", "line_item_activity_code":
					curLine.ActivityCode = strings.ToUpper(val)
				case "tk_id", "timekeeper_id":
					curLine.TimekeeperID = val
				case "tk_name", "timekeeper_name":
					curLine.TimekeeperName = val
				case "tk_fname", "first_name", "fname":
					curLine.TimekeeperFirst = val
				case "tk_lname", "last_name", "lname":
					curLine.TimekeeperLast = val
				case "tk_level", "timekeeper_classification":
					curLine.TimekeeperClass = strings.ToUpper(val)
				case "charge_desc", "description", "line_item_description":
					curLine.Description = val
				}

			case curInv != nil && name == "invoice_info":
				resolveInvoiceTotals()

			case curInv != nil && (parent == "invoice" || parent == "invoice_info"):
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
						curInv.MinorScale = CurrencyMinorScale(curInv.Currency)
					}
				case "inv_total_net_due", "inv_total", "invoice_total":
					curInv.ReportedTotalRaw = val
					rawInvTotal = val
					rawInvTotalField = name
				case "inv_net_total", "invoice_net_total":
					curInv.ReportedNetTotalRaw = val
					rawInvNet = val
					rawInvNetField = name
				case "inv_tax_total", "invoice_tax_total":
					curInv.ReportedTaxTotalRaw = val
					rawInvTax = val
					rawInvTaxField = name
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

			case parent == "firm":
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
				case "state":
					firm.state = val
				case "zip", "postcode":
					firm.post = val
				case "country":
					firm.country = val
				}

			case parent == "client":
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
				case "state":
					client.state = val
				case "zip", "postcode":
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

			case name == "invoice":
				flushInv()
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

// FormatXMLDocument serializes a Document into deterministic LEDES XML 2.0 or 2.1.
func FormatXMLDocument(doc *Document, target Dialect) ([]byte, error) {
	if doc == nil {
		return nil, ErrUnknownDialect
	}
	rootTag := "ledesxmlebilling2.1"
	ns := "http://www.ledes.org/ledes21.xsd"
	ver := "2.1"
	if target == DialectXML20 {
		rootTag = "ledesxmlebilling2.0"
		ns = "http://www.ledes.org/ledes20.xsd"
		ver = "2.0"
	}

	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<` + rootTag + ` xmlns="` + ns + `" version="` + ver + `">` + "\n")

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
				lineNet -= li.TaxTotalMinor
			}
			computedNet += lineNet
			computedTax += li.TaxTotalMinor
			if len(li.Taxes) > 0 || li.TaxRateE6 != 0 || li.TaxTotalMinor != 0 || li.TaxType != "" {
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
		if invTot == 0 && len(inv.LineItems) > 0 {
			invTot = invNet + invTax
		}

		writeTag := func(indent, tag, val string) {
			if val == "" {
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
		buf.WriteString("      <matter>\n")
		writeTag("        ", "lf_matter_id", inv.LawFirmMatterID)
		writeTag("        ", "cl_matter_id", inv.ClientMatterID)
		writeTag("        ", "matter_name", inv.MatterName)
		writeTag("        ", "matter_tax_id", inv.MatterTaxID)
		writeTag("        ", "po_number", inv.PONumber)
		buf.WriteString("        <invoice>\n")
		buf.WriteString("          <invoice_info>\n")
		writeTag("            ", "inv_id", inv.InvoiceNumber)
		writeTag("            ", "inv_date", inv.InvoiceDate)
		writeTag("            ", "inv_start_date", inv.BillingStartDate)
		writeTag("            ", "inv_end_date", inv.BillingEndDate)
		writeTag("            ", "inv_currency", cur)
		writeTag("            ", "account_type", inv.AccountType)
		writeTag("            ", "inv_desc", inv.Description)
		writeTag("            ", "inv_net_total", FormatMinor(invNet, ms))
		writeTag("            ", "inv_tax_total", FormatMinor(invTax, ms))
		writeTag("            ", "inv_total_net_due", FormatMinor(invTot, ms))
		if ver == "2.1" {
			for _, rs := range inv.RegulatoryStatements {
				writeTag("            ", "regulatory_statement", rs)
			}
			for _, eh := range inv.ExtendHeaders {
				buf.WriteString("            <extend_header")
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
			}
		}
		buf.WriteString("          </invoice_info>\n")

		if !hasLineTax && invTax != 0 {
			buf.WriteString("          <tax>\n")
			writeTag("            ", "tx_amt", FormatMinor(invTax, ms))
			buf.WriteString("          </tax>\n")
		}

		for i, li := range inv.LineItems {
			tag := "fee"
			switch li.Type {
			case "E":
				tag = "expense"
			case "IF", "IE":
				tag = "inv_adj"
			}
			lineNo := li.LineNumber
			if lineNo <= 0 {
				lineNo = i + 1
			}
			buf.WriteString("          <" + tag)
			if li.Type != "" {
				buf.WriteString(` type="`)
				_ = xml.EscapeText(&buf, []byte(li.Type))
				buf.WriteByte('"')
			}
			buf.WriteString(">\n")
			writeTag("            ", "line_item_number", strconv.Itoa(lineNo))
			writeTag("            ", "charge_date", li.Date)
			writeTag("            ", "tk_id", li.TimekeeperID)
			writeTag("            ", "tk_name", li.TimekeeperName)
			writeTag("            ", "tk_fname", li.TimekeeperFirst)
			writeTag("            ", "tk_lname", li.TimekeeperLast)
			writeTag("            ", "tk_level", li.TimekeeperClass)
			writeTag("            ", "task_code", li.TaskCode)
			writeTag("            ", "activity_code", li.ActivityCode)
			writeTag("            ", "expense_code", li.ExpenseCode)
			writeTag("            ", "charge_desc", li.Description)
			writeTag("            ", "units", FormatScaledE4(li.UnitsE4))
			writeTag("            ", "rate", FormatScaledE4(li.RateE4))
			if li.AdjustmentMinor != 0 {
				writeTag("            ", "adjustment_amount", FormatMinor(li.AdjustmentMinor, ms))
			}
			lineNetMinor := li.ReportedTotalMinor
			if li.TaxInclusive {
				lineNetMinor -= li.TaxTotalMinor
			}
			writeTag("            ", "total_amount", FormatMinor(lineNetMinor, ms))
			if len(li.Taxes) > 0 {
				for _, lt := range li.Taxes {
					buf.WriteString("            <tax>\n")
					if lt.RateE6 != 0 {
						writeTag("              ", "tx_rate", FormatScaledE6(lt.RateE6))
					}
					writeTag("              ", "tx_amt", FormatMinor(lt.TotalMinor, ms))
					writeTag("              ", "tx_type", lt.Type)
					buf.WriteString("            </tax>\n")
				}
			} else if li.TaxRateE6 != 0 || li.TaxTotalMinor != 0 || li.TaxType != "" {
				buf.WriteString("            <tax>\n")
				if li.TaxRateE6 != 0 {
					writeTag("              ", "tx_rate", FormatScaledE6(li.TaxRateE6))
				}
				writeTag("              ", "tx_amt", FormatMinor(li.TaxTotalMinor, ms))
				writeTag("              ", "tx_type", li.TaxType)
				buf.WriteString("            </tax>\n")
			}
			buf.WriteString("          </" + tag + ">\n")
		}

		buf.WriteString("        </invoice>\n")
		buf.WriteString("      </matter>\n")
		buf.WriteString("    </client>\n")
		buf.WriteString("  </firm>\n")
	}

	buf.WriteString("</" + rootTag + ">\n")
	return buf.Bytes(), nil
}
