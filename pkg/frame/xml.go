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
	MaxXMLDepth     = 16
	MaxXMLTokenSize = 256 * 1024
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

// ScanXMLFirewall inspects XML bytes at byte 0 to block <!DOCTYPE and <!ENTITY declarations
// using a zero-allocation streaming scan.
func ScanXMLFirewall(raw []byte) error {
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
	trimmed, hadBOM := StripBOM(raw)
	if err := ScanXMLFirewall(trimmed); err != nil {
		return nil, err
	}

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

	var stack []string
	var curText strings.Builder
	var firm struct {
		id, name, regNum, addr1, addr2, city, state, post, country string
	}
	var client struct {
		id, name, taxID, addr1, addr2, city, state, post, country string
	}
	var matter struct {
		lfMatterID, clMatterID, name, taxID, poNumber string
	}
	var curInv *Invoice
	var curLine *LineItem
	var curTax struct {
		rate, total, taxType string
	}
	var curExt *ExtendHeader
	inTax := false
	inTK := false
	var tkFirst, tkLast, tkID, tkClass string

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
			Message:  fmt.Sprintf("invalid %s %q: %v", field, rawVal, err),
		})
	}

	flushInv := func() {
		if curInv != nil {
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
			stack = append(stack, name)
			if len(stack) > MaxXMLDepth {
				return nil, ErrXMLDepthExceeded
			}
			curText.Reset()

			if name == "ledesxm" {
				for _, attr := range t.Attr {
					if strings.Contains(strings.ToLower(attr.Value), "2.1") {
						doc.Dialect = DialectXML21
					}
				}
			}

			switch name {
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
					ClientTaxID:     client.taxID,
					ClientAddress1:  client.addr1,
					ClientAddress2:  client.addr2,
					ClientCity:      client.city,
					ClientState:     client.state,
					ClientPostcode:  client.post,
					ClientCountry:   client.country,
					LawFirmID:       firm.id,
					LawFirmName:     firm.name,
					LawFirmRegNum:   firm.regNum,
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
				nextLineNum = 0
			case "fee", "expense", "line_item":
				if curInv == nil {
					if len(doc.Invoices) >= maxInv {
						return nil, fmt.Errorf("%w: invoice count exceeds maximum (%d)", ErrPayloadTooLarge, maxInv)
					}
					curInv = &Invoice{Currency: "USD", MinorScale: 2}
				}
				totalLineItems++
				if totalLineItems > maxLines {
					return nil, fmt.Errorf("%w: line item count exceeds maximum (%d)", ErrPayloadTooLarge, maxLines)
				}
				nextLineNum++
				typ := "F"
				if name == "expense" {
					typ = "E"
				}
				curLine = &LineItem{
					RowIndex:   nextLineNum,
					LineNumber: nextLineNum,
					Type:       typ,
				}
				for _, attr := range t.Attr {
					if strings.EqualFold(attr.Name.Local, "type") {
						curLine.Type = strings.ToUpper(strings.TrimSpace(attr.Value))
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
					if curTax.rate != "" {
						curLine.TaxRateRaw = curTax.rate
						v, err := ParseScaledE6(curTax.rate)
						if err != nil {
							addDecimalErr("tx_rate", curTax.rate, err)
						} else {
							curLine.TaxRateE6 = v
						}
					}
					if curTax.total != "" && curInv != nil {
						curLine.TaxTotalRaw = curTax.total
						v, err := ParseMinor(curTax.total, curInv.MinorScale)
						if err != nil {
							addDecimalErr("tx_amt", curTax.total, err)
						} else {
							curLine.TaxTotalMinor = v
							curInv.ComputedTaxMinor += v
						}
					}
					if curTax.taxType != "" {
						curLine.TaxType = strings.ToUpper(curTax.taxType)
					}
				} else if curInv != nil && curTax.total != "" {
					tx, err := ParseMinor(curTax.total, curInv.MinorScale)
					if err != nil {
						addDecimalErr("tx_amt", curTax.total, err)
					} else {
						curInv.ReportedTaxTotalMinor += tx
						curInv.ComputedTaxMinor += tx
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

			case curLine != nil && (name == "fee" || name == "expense" || name == "line_item"):
				if curInv != nil {
					ms := curInv.MinorScale
					curLine.ComputedTotalMinor = CalcLineTotalMinor(curLine.UnitsE4, curLine.RateE4, curLine.AdjustmentMinor, ms, rounding)
					curInv.ComputedNetMinor += curLine.ReportedTotalMinor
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
					if n, err := strconv.Atoi(val); err == nil {
						curLine.LineNumber = n
					}
				case "exp_fee_inv_adj_type", "charge_type", "type":
					curLine.Type = strings.ToUpper(val)
				case "charge_date", "line_item_date", "date":
					curLine.Date = NormalizeDate(val)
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
				case "tk_level", "timekeeper_classification":
					curLine.TimekeeperClass = strings.ToUpper(val)
				case "charge_desc", "description", "line_item_description":
					curLine.Description = val
				}

			case curInv != nil && (parent == "invoice" || parent == "invoice_info"):
				switch name {
				case "inv_id", "invoice_number":
					curInv.InvoiceNumber = val
				case "inv_date", "invoice_date":
					curInv.InvoiceDate = NormalizeDate(val)
				case "inv_start_date", "billing_start_date":
					curInv.BillingStartDate = NormalizeDate(val)
				case "inv_end_date", "billing_end_date":
					curInv.BillingEndDate = NormalizeDate(val)
				case "inv_desc", "invoice_description":
					curInv.Description = val
				case "inv_currency", "currency":
					if val != "" {
						curInv.Currency = strings.ToUpper(val)
						curInv.MinorScale = CurrencyMinorScale(curInv.Currency)
					}
				case "inv_total_net_due", "inv_total", "invoice_total":
					curInv.ReportedTotalRaw = val
					if val != "" {
						v, err := ParseMinor(val, curInv.MinorScale)
						if err != nil {
							addDecimalErr(name, val, err)
						} else {
							curInv.ReportedTotalMinor = v
						}
					}
				case "inv_net_total", "invoice_net_total":
					if val != "" {
						v, err := ParseMinor(val, curInv.MinorScale)
						if err != nil {
							addDecimalErr(name, val, err)
						} else {
							curInv.ReportedNetTotalMinor = v
						}
					}
				case "inv_tax_total", "invoice_tax_total":
					if val != "" {
						v, err := ParseMinor(val, curInv.MinorScale)
						if err != nil {
							addDecimalErr(name, val, err)
						} else {
							curInv.ReportedTaxTotalMinor = v
						}
					}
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
					firm.regNum = val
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
					client.taxID = val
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
	ns := "http://www.ledes.org/ledesxml2.1"
	ver := "2.1"
	if target == DialectXML20 {
		ns = "http://www.ledes.org/ledesxml2.0"
		ver = "2.0"
	}

	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<ledesxm xmlns="` + ns + `" version="` + ver + `">` + "\n")

	for _, inv := range doc.Invoices {
		ms := inv.MinorScale
		if inv.Currency != "" {
			ms = CurrencyMinorScale(inv.Currency)
		} else if ms == 0 {
			ms = 2
		}
		cur := firstNonEmptyStr(inv.Currency, "USD")
		invTot := inv.ReportedTotalMinor
		if invTot == 0 {
			for _, li := range inv.LineItems {
				invTot += li.ReportedTotalMinor + li.TaxTotalMinor
			}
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
		buf.WriteString("    <client>\n")
		writeTag("      ", "cl_id", inv.ClientID)
		writeTag("      ", "cl_name", inv.ClientName)
		writeTag("      ", "cl_tax_id", inv.ClientTaxID)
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
		writeTag("            ", "inv_desc", inv.Description)
		writeTag("            ", "inv_net_total", FormatMinor(inv.ComputedNetMinor, ms))
		writeTag("            ", "inv_tax_total", FormatMinor(inv.ComputedTaxMinor, ms))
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

		for i, li := range inv.LineItems {
			tag := "fee"
			if li.Type == "E" || li.Type == "IE" {
				tag = "expense"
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
			writeTag("            ", "total_amount", FormatMinor(li.ReportedTotalMinor, ms))
			if li.TaxRateE6 != 0 || li.TaxTotalMinor != 0 || li.TaxType != "" {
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

	buf.WriteString("</ledesxm>\n")
	return buf.Bytes(), nil
}
