package redact

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dnoe/ledeslint/pkg/frame"
)

// Options configures deterministic privilege-safe redaction.
type Options struct {
	Salt  string
	Force bool
}

// NewRandomSalt returns a 128-bit hex salt for single-run redaction when no explicit salt is provided.
func NewRandomSalt() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return "ephemeral-salt"
}

var (
	// Strict sub-time markers: realistic hour/minute durations (<= 24.0 hrs or <= 1440 mins) so
	// dollar/settlement figures like (2500000.00) or coordinates (37.7749) are never preserved.
	subTimePrefixPattern = regexp.MustCompile(`(?i)^[\(\[]\s*(\d+(?:\.\d{1,2})?|\.\d{1,2})\s*(hrs?|hours?|h|mins?|minutes?|m)?\s*[\)\]]`)
	subTimeExactPattern  = regexp.MustCompile(`(?i)^[\(\[]\s*(\d+(?:\.\d{1,2})?|\.\d{1,2})\s*(hrs?|hours?|h|mins?|minutes?|m)?\s*[\)\]]$`)
	subTimeInlinePattern = regexp.MustCompile(`(?i)^(\d+(?:\.\d{1,2})?|\.\d{1,2})\s+(hrs?|hours?|mins?|minutes?)$`)
	actionVerbs          = []string{"Draft", "Analyze", "Prepare", "Evaluate", "Revise", "Examine", "Compile", "Assess"}
	neutralWords         = []string{"matter", "record", "filing", "clause", "issue", "section", "document", "motion", "brief", "schedule", "notice", "memorandum", "submission", "counsel", "evidence", "protocol"}
)

func isPlausibleSubTime(numStr, unit string) bool {
	u := strings.ToLower(strings.TrimSpace(unit))
	if u == "" && !strings.Contains(numStr, ".") {
		return false
	}
	parts := strings.SplitN(numStr, ".", 2)
	whole := 0
	if parts[0] != "" {
		w, err := strconv.Atoi(parts[0])
		if err != nil {
			return false
		}
		whole = w
	}
	frac := 0
	if len(parts) == 2 {
		fStr := parts[1]
		if len(fStr) == 1 {
			fStr += "0"
		}
		if len(fStr) > 2 {
			return false
		}
		f, err := strconv.Atoi(fStr)
		if err != nil {
			return false
		}
		frac = f
	}
	if strings.HasPrefix(u, "m") {
		return whole < 1440 || (whole == 1440 && frac == 0)
	}
	return whole < 24 || (whole == 24 && frac == 0)
}

func isValidSubTimeBracket(s string, prefix bool) (int, bool) {
	if len(s) < 3 {
		return 0, false
	}
	open := s[0]
	var closeCh byte
	switch open {
	case '(':
		closeCh = ')'
	case '[':
		closeCh = ']'
	default:
		return 0, false
	}
	re := subTimeExactPattern
	if prefix {
		re = subTimePrefixPattern
	}
	m := re.FindStringSubmatchIndex(s)
	if m == nil || m[0] != 0 {
		return 0, false
	}
	if s[m[1]-1] != closeCh {
		return 0, false
	}
	numStr := s[m[2]:m[3]]
	unit := ""
	if m[4] >= 0 {
		unit = s[m[4]:m[5]]
	}
	if !isPlausibleSubTime(numStr, unit) {
		return 0, false
	}
	return m[1], true
}

var vagueStopPhrases = map[string]bool{
	"review file":         true,
	"attention to matter": true,
	"trial prep":          true,
	"work on file":        true,
	"telephone call":      true,
}

func hashToken(salt, kind, val string) []byte {
	h := sha256.New()
	h.Write([]byte(salt))
	h.Write([]byte("|"))
	h.Write([]byte(kind))
	h.Write([]byte("|"))
	h.Write([]byte(strings.TrimSpace(val)))
	return h.Sum(nil)
}

func maskID(salt, kind, prefix, val string) string {
	if strings.TrimSpace(val) == "" {
		return ""
	}
	sum := hashToken(salt, kind, val)
	return prefix + "-" + strings.ToUpper(hex.EncodeToString(sum[:6]))
}

func maskText(salt, kind, prefix, val string) string {
	if strings.TrimSpace(val) == "" {
		return ""
	}
	sum := hashToken(salt, kind, val)
	return prefix + " " + strings.ToUpper(hex.EncodeToString(sum[:2]))
}

// RedactNarrative masks privileged work-product words inside a narrative while preserving
// exact ';', '.', ',' clause boundaries, '(0.x)' sub-time markers, token counts, and action-verb slots.
func RedactNarrative(salt, desc string) string {
	trimmed := strings.TrimSpace(desc)
	if trimmed == "" {
		return ""
	}
	lowerNorm := strings.ToLower(strings.TrimRight(trimmed, ".!;"))
	if vagueStopPhrases[lowerNorm] {
		return desc
	}

	// Tokenize preserving whitespace and ';' / '.' / ',' clause delimiters.
	var out strings.Builder
	out.Grow(len(desc))

	clauseStart := true
	i := 0
	for i < len(desc) {
		ch := desc[i]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			out.WriteByte(ch)
			i++
			continue
		}
		if ch == ';' || ch == '.' || ch == ',' {
			out.WriteByte(ch)
			if ch == ';' || ch == '.' {
				clauseStart = true
			}
			i++
			continue
		}

		if ch == '(' || ch == '[' {
			if span, ok := isValidSubTimeBracket(desc[i:], true); ok {
				end := i + span
				if end == len(desc) || desc[end] == ' ' || desc[end] == '\t' || desc[end] == '\n' || desc[end] == '\r' || desc[end] == ';' || desc[end] == '.' || desc[end] == ',' {
					out.WriteString(desc[i:end])
					i = end
					continue
				}
			}
		}

		// Read contiguous non-whitespace token up to whitespace or internal ';' delimiter
		j := i
		for j < len(desc) && desc[j] != ' ' && desc[j] != '\t' && desc[j] != '\n' && desc[j] != '\r' && desc[j] != ';' {
			j++
		}
		tok := desc[i:j]
		i = j

		// Strip trailing ; , . (unless tok is a sub-time marker like (0.8) or ends with ).)
		cut := len(tok)
		for cut > 0 {
			last := tok[cut-1]
			if last == ';' || last == ',' || last == '.' {
				cut--
			} else {
				break
			}
		}
		core := tok[:cut]
		trail := tok[cut:]

		if core == "" {
			out.WriteString(trail)
			if strings.ContainsAny(trail, ";.") {
				clauseStart = true
			}
			continue
		}

		// Preserve (0.x) / [1.5 hrs] / (30 mins) sub-time markers verbatim
		if _, ok := isValidSubTimeBracket(core, false); ok {
			out.WriteString(core)
			out.WriteString(trail)
			if strings.ContainsAny(trail, ";.") {
				clauseStart = true
			}
			continue
		}
		// Preserve inline "1.5 hrs" / "30 mins" sub-time markers when followed by space+unit
		if trail == "" && i < len(desc) && desc[i] == ' ' {
			uStart := i + 1
			uEnd := uStart
			for uEnd < len(desc) && desc[uEnd] != ' ' && desc[uEnd] != '\t' && desc[uEnd] != '\n' && desc[uEnd] != '\r' && desc[uEnd] != ';' && desc[uEnd] != ',' && desc[uEnd] != '.' {
				uEnd++
			}
			if uEnd > uStart {
				unitTok := desc[uStart:uEnd]
				if m := subTimeInlinePattern.FindStringSubmatch(core + " " + unitTok); m != nil && isPlausibleSubTime(m[1], m[2]) {
					out.WriteString(core)
					out.WriteByte(' ')
					out.WriteString(unitTok)
					i = uEnd
					continue
				}
			}
		}

		// Preserve pure short function words/prepositions that carry no privilege PII
		lowCore := strings.ToLower(core)
		if isNeutralConnector(lowCore) {
			out.WriteString(core)
			out.WriteString(trail)
			if strings.ContainsAny(trail, ";.") {
				clauseStart = true
			}
			continue
		}

		sum := hashToken(salt, "word", lowCore)
		idx := int(sum[0])
		var rep string
		if clauseStart {
			rep = actionVerbs[idx%len(actionVerbs)]
			clauseStart = false
		} else {
			rep = neutralWords[idx%len(neutralWords)]
			if firstRune, _ := utf8.DecodeRuneInString(core); firstRune != utf8.RuneError && unicode.IsUpper(firstRune) && !strings.HasPrefix(rep, "(") {
				rep = strings.ToUpper(rep[:1]) + rep[1:]
			}
		}
		out.WriteString(rep)
		out.WriteString(trail)
		if strings.Contains(trail, ";") {
			clauseStart = true
		} else if strings.Contains(trail, ".") && !isAbbreviation(tok, core) {
			clauseStart = true
		}
	}

	return out.String()
}

func isAbbreviation(tok, core string) bool {
	norm := strings.TrimRight(strings.ToLower(tok), ",;")
	switch norm {
	case "u.s.", "u.s.c.", "u.k.", "e.u.", "inc.", "corp.", "llc.", "l.l.c.",
		"llp.", "l.l.p.", "ltd.", "co.", "v.", "vs.", "sec.", "no.", "nos.",
		"mr.", "mrs.", "ms.", "dr.", "prof.", "hon.", "rev.", "st.", "jr.",
		"sr.", "al.", "e.g.", "i.e.", "etc.", "approx.", "est.", "fig.",
		"art.", "par.", "para.", "sub.", "ch.", "pt.", "vol.":
		return true
	}
	if r, size := utf8.DecodeRuneInString(core); r != utf8.RuneError && size == len(core) && unicode.IsLetter(r) {
		return true
	}
	return false
}

func isAllowedChargeType(s string) bool {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "F", "U", "T", "E", "C", "D":
		return true
	default:
		return false
	}
}

func isAllowedSingleTaxType(s string) bool {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "VAT", "GST", "HST", "PST", "QST", "SALES", "USE", "STATE", "CITY",
		"COUNTY", "LOCAL", "FEDERAL", "PROVINCIAL", "WHT", "IVA", "TVA", "MWST",
		"UST", "IGST", "CGST", "SGST", "CT", "JCT", "NONE", "EXEMPT", "OTHER",
		"Z", "S", "E", "O", "TX", "TAX":
		return true
	default:
		return false
	}
}

func isAllowedTaxType(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return true
	}
	for _, part := range strings.Split(trimmed, "+") {
		if !isAllowedSingleTaxType(part) {
			return false
		}
	}
	return true
}

func (opts Options) scrubLine(salt string, li frame.LineItem) frame.LineItem {
	rLi := li
	if !isAllowedChargeType(rLi.ChargeType) {
		rLi.ChargeType = maskID(salt, "charge_type", "CHG", rLi.ChargeType)
	}
	if !isAllowedTaxType(rLi.TaxType) {
		rLi.TaxType = maskID(salt, "tax_type", "TAXTYPE", rLi.TaxType)
	}
	if len(li.Taxes) > 0 {
		rLi.Taxes = make([]frame.LineTax, len(li.Taxes))
		for k, lt := range li.Taxes {
			rLt := lt
			if !isAllowedTaxType(rLt.Type) {
				rLt.Type = maskID(salt, "tax_type", "TAXTYPE", rLt.Type)
			}
			if opts.Force {
				rLt.RateRaw = ""
				rLt.TotalRaw = ""
			}
			rLi.Taxes[k] = rLt
		}
	}
	return rLi
}

func isNeutralConnector(w string) bool {
	switch w {
	case "to", "for", "of", "in", "on", "with", "and", "or", "re", "re:", "per", "by", "from", "the", "a", "an", "as", "at":
		return true
	default:
		return false
	}
}

// RedactDocument returns a redacted copy of a parsed Document AST, preserving all math,
// UTBMS codes, dates, currency, clause boundaries, and (0.x) sub-time markers.
func RedactDocument(doc *frame.Document, opts Options) *frame.Document {
	if doc == nil {
		return nil
	}
	if opts.Salt == "" {
		opts.Salt = NewRandomSalt()
	}
	cp := *doc
	cp.Diagnostics = nil
	cp.Invoices = make([]frame.Invoice, len(doc.Invoices))
	for i, inv := range doc.Invoices {
		rInv := inv
		if rInv.AccountType != "" {
			upAcct := strings.ToUpper(strings.TrimSpace(rInv.AccountType))
			if upAcct != "O" && upAcct != "T" {
				rInv.AccountType = maskID(opts.Salt, "account_type", "ACCT", rInv.AccountType)
			}
		}
		rInv.InvoiceNumber = maskID(opts.Salt, "invoice_number", "INV", inv.InvoiceNumber)
		rInv.ClientID = maskID(opts.Salt, "client_id", "CL", inv.ClientID)
		rInv.ClientName = maskText(opts.Salt, "client_name", "Client Entity", inv.ClientName)
		rInv.ClientTaxID = maskID(opts.Salt, "tax_id", "TAX", inv.ClientTaxID)
		if rInv.ClientAddress1 != "" {
			rInv.ClientAddress1 = "100 Redacted Plaza"
		}
		if rInv.ClientAddress2 != "" {
			rInv.ClientAddress2 = "Suite 100"
		}
		if rInv.ClientCity != "" {
			rInv.ClientCity = "Metropolis"
		}
		if rInv.ClientPostcode != "" {
			rInv.ClientPostcode = maskID(opts.Salt, "cl_postcode", "ZIP", inv.ClientPostcode)
		}
		rInv.LawFirmID = maskID(opts.Salt, "firm_id", "LF", inv.LawFirmID)
		rInv.LawFirmName = maskText(opts.Salt, "firm_name", "Law Firm", inv.LawFirmName)
		rInv.LawFirmRegNum = maskID(opts.Salt, "firm_reg", "REG", inv.LawFirmRegNum)
		if rInv.LawFirmAddress1 != "" {
			rInv.LawFirmAddress1 = "200 Counsel Way"
		}
		if rInv.LawFirmAddress2 != "" {
			rInv.LawFirmAddress2 = "Floor 10"
		}
		if rInv.LawFirmCity != "" {
			rInv.LawFirmCity = "Metropolis"
		}
		if rInv.LawFirmPostcode != "" {
			rInv.LawFirmPostcode = maskID(opts.Salt, "lf_postcode", "ZIP", inv.LawFirmPostcode)
		}
		rInv.LawFirmMatterID = maskID(opts.Salt, "lf_matter_id", "LFM", inv.LawFirmMatterID)
		rInv.ClientMatterID = maskID(opts.Salt, "cl_matter_id", "CLM", inv.ClientMatterID)
		rInv.MatterName = maskText(opts.Salt, "matter_name", "Matter", inv.MatterName)
		rInv.MatterTaxID = maskID(opts.Salt, "matter_tax", "MTAX", inv.MatterTaxID)
		rInv.PONumber = maskID(opts.Salt, "po_number", "PO", inv.PONumber)
		rInv.Description = RedactNarrative(opts.Salt, inv.Description)
		if opts.Force {
			rInv.ReportedTotalRaw = ""
			rInv.ReportedNetTotalRaw = ""
			rInv.ReportedTaxTotalRaw = ""
			rInv.ReportedHeaderTaxRaw = ""
		}
		if len(inv.RegulatoryStatements) > 0 {
			rInv.RegulatoryStatements = make([]string, len(inv.RegulatoryStatements))
			for idx, rs := range inv.RegulatoryStatements {
				rInv.RegulatoryStatements[idx] = RedactNarrative(opts.Salt, rs)
			}
		}
		if len(inv.ExtendHeaders) > 0 {
			rInv.ExtendHeaders = make([]frame.ExtendHeader, len(inv.ExtendHeaders))
			for idx, eh := range inv.ExtendHeaders {
				rEh := eh
				rEh.Vendor = maskID(opts.Salt, "ext_vendor", "VND", eh.Vendor)
				rEh.App = maskID(opts.Salt, "ext_app", "APP", eh.App)
				rEh.Sequence = maskID(opts.Salt, "ext_seq", "SEQ", eh.Sequence)
				rEh.Name = maskID(opts.Salt, "ext_name", "KEY", eh.Name)
				rEh.Value = maskID(opts.Salt, "ext_val", "VAL", eh.Value)
				rInv.ExtendHeaders[idx] = rEh
			}
		}

		rInv.LineItems = make([]frame.LineItem, len(inv.LineItems))
		for j, li := range inv.LineItems {
			rLi := opts.scrubLine(opts.Salt, li)
			rLi.LawFirmMatterID = maskID(opts.Salt, "lf_matter_id", "LFM", li.LawFirmMatterID)
			rLi.ClientMatterID = maskID(opts.Salt, "cl_matter_id", "CLM", li.ClientMatterID)
			rLi.TimekeeperID = maskID(opts.Salt, "tk_id", "TK", li.TimekeeperID)
			if li.TimekeeperName != "" {
				rLi.TimekeeperName = maskText(opts.Salt, "tk_name", "Timekeeper", li.TimekeeperName)
			}
			if li.TimekeeperFirst != "" {
				rLi.TimekeeperFirst = "Counsel"
			}
			if li.TimekeeperLast != "" {
				sum := hashToken(opts.Salt, "tk_last", li.TimekeeperLast)
				rLi.TimekeeperLast = strings.ToUpper(hex.EncodeToString(sum[:2]))
			}
			rLi.Description = RedactNarrative(opts.Salt, li.Description)
			if opts.Force {
				rLi.LineNumberRaw = ""
				rLi.UnitsRaw = ""
				rLi.RateRaw = ""
				rLi.AdjustmentRaw = ""
				rLi.BaseAmountRaw = ""
				rLi.TotalRaw = ""
				rLi.TaxRateRaw = ""
				rLi.TaxTotalRaw = ""
			}
			rInv.LineItems[j] = rLi
		}
		cp.Invoices[i] = rInv
	}
	return &cp
}

// Redact parses raw LEDES bytes, redacts privileged fields, and serializes back to the original dialect.
func Redact(raw []byte, opts Options) ([]byte, error) {
	if opts.Salt == "" {
		opts.Salt = NewRandomSalt()
	}
	doc, err := frame.Parse(raw, frame.ParseOptions{
		RepairMojibake: false,
		RepairPipes:    false,
	})
	if err != nil {
		return nil, err
	}
	if !opts.Force {
		errCount := 0
		for _, d := range doc.Diagnostics {
			if d.Severity == "error" {
				errCount++
			}
		}
		if errCount > 0 {
			return nil, fmt.Errorf("cannot redact document with %d validation error(s); fix errors or pass Force: true", errCount)
		}
	}
	redacted := RedactDocument(doc, opts)
	return frame.Format(redacted, doc.Dialect)
}
