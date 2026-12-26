package frame

import (
	"bytes"
	"strings"
)

func containsFoldASCII(haystack []byte, lowerNeedle string) bool {
	if len(lowerNeedle) == 0 {
		return true
	}
	if len(haystack) < len(lowerNeedle) {
		return false
	}
	first := lowerNeedle[0]
	limit := len(haystack) - len(lowerNeedle)
	for i := 0; i <= limit; i++ {
		c := haystack[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != first {
			continue
		}
		if hasPrefixFoldASCII(haystack[i:], lowerNeedle) {
			return true
		}
	}
	return false
}

// DetectDialect identifies the LEDES dialect from byte 0 (stripping optional UTF-8 BOM and leading whitespace)
// and enforces the XML DTD/ENTITY firewall and UTF-16/NUL rejection.
func DetectDialect(raw []byte) (Dialect, error) {
	if hasUTF16BOM(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return DialectUnknown, ErrUnknownDialect
	}
	trimmed, _ := StripBOM(raw)
	trimmed = bytes.TrimLeft(trimmed, " \t\r\n")
	if len(trimmed) == 0 {
		return DialectUnknown, ErrUnknownDialect
	}

	if trimmed[0] == '<' {
		if err := ScanXMLFirewall(trimmed); err != nil {
			return DialectUnknown, err
		}
		rootTag, rootAttrs := extractXMLRootTag(trimmed)
		switch rootTag {
		case "ledesxmlebilling2.2", "ledesxml2.2":
			return DialectXML22, nil
		case "ledesxmlebilling2.1", "ledesxml2.1":
			return DialectXML21, nil
		case "ledesxmlebilling2.0", "ledesxml2.0":
			return DialectXML20, nil
		case "ledesxmlebilling", "ledesxml", "ledesxm":
			lowerAttrs := strings.ToLower(rootAttrs)
			if strings.Contains(lowerAttrs, "2.2") || strings.Contains(lowerAttrs, "ledes22") {
				return DialectXML22, nil
			}
			if strings.Contains(lowerAttrs, "2.1") || strings.Contains(lowerAttrs, "ledes21") {
				return DialectXML21, nil
			}
			if containsFoldASCII(trimmed, "<tax_tier_detail") || containsFoldASCII(trimmed, "<fee_item_disc_cred") || containsFoldASCII(trimmed, "<expense_item_disc_cred") {
				return DialectXML22, nil
			}
			if containsFoldASCII(trimmed, "<regulatory_statement") || containsFoldASCII(trimmed, "<extend_header") {
				return DialectXML21, nil
			}
			return DialectXML20, nil
		default:
			return DialectUnknown, ErrUnknownDialect
		}
	}

	lineEnd := bytes.IndexAny(trimmed, "\r\n")
	var firstLine string
	if lineEnd < 0 {
		firstLine = string(trimmed)
	} else {
		firstLine = string(trimmed[:lineEnd])
	}
	firstLine = strings.TrimRight(firstLine, "\r \t")
	switch strings.ToUpper(firstLine) {
	case "LEDES1998B[]":
		return Dialect1998B, nil
	case "LEDES98BI[]":
		return Dialect98BI, nil
	case "LEDES98BI V2[]":
		return Dialect98BIV2, nil
	default:
		return DialectUnknown, ErrUnknownDialect
	}
}

func hasUTF16BOM(raw []byte) bool {
	return len(raw) >= 2 && ((raw[0] == 0xFE && raw[1] == 0xFF) || (raw[0] == 0xFF && raw[1] == 0xFE))
}

// extractXMLRootTag skips XML processing instructions, declarations, comments, and whitespace
// to extract the lowercase root element local name and opening-tag attributes slice.
func extractXMLRootTag(b []byte) (string, string) {
	i := 0
	for i < len(b) {
		for i < len(b) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\r' || b[i] == '\n') {
			i++
		}
		if i >= len(b) || b[i] != '<' {
			return "", ""
		}
		if i+1 >= len(b) {
			return "", ""
		}
		switch b[i+1] {
		case '?':
			end := bytes.Index(b[i+2:], []byte("?>"))
			if end < 0 {
				return "", ""
			}
			i += 2 + end + 2
			continue
		case '!':
			if bytes.HasPrefix(b[i:], []byte("<!--")) {
				end := bytes.Index(b[i+4:], []byte("-->"))
				if end < 0 {
					return "", ""
				}
				i += 4 + end + 3
				continue
			}
			end := bytes.IndexByte(b[i+2:], '>')
			if end < 0 {
				return "", ""
			}
			i += 2 + end + 1
			continue
		case '/':
			return "", ""
		}

		// Opening tag: read name up to whitespace, '>', or '/'
		nameStart := i + 1
		nameEnd := nameStart
		for nameEnd < len(b) && b[nameEnd] != ' ' && b[nameEnd] != '\t' && b[nameEnd] != '\r' && b[nameEnd] != '\n' && b[nameEnd] != '>' && b[nameEnd] != '/' {
			nameEnd++
		}
		tagName := strings.ToLower(string(b[nameStart:nameEnd]))
		if colon := strings.LastIndexByte(tagName, ':'); colon >= 0 {
			tagName = tagName[colon+1:]
		}
		tagClose := bytes.IndexByte(b[nameEnd:], '>')
		var attrs string
		if tagClose < 0 {
			limit := len(b) - nameEnd
			if limit > 4096 {
				limit = 4096
			}
			attrs = string(b[nameEnd : nameEnd+limit])
		} else {
			if tagClose > 4096 {
				tagClose = 4096
			}
			attrs = string(b[nameEnd : nameEnd+tagClose])
		}
		return tagName, attrs
	}
	return "", ""
}
