package frame

import (
	"bytes"
	"strings"
)

// DetectDialect identifies the LEDES dialect from byte 0 (stripping optional UTF-8 BOM and leading whitespace)
// and enforces the XML DTD/ENTITY firewall.
func DetectDialect(raw []byte) (Dialect, error) {
	trimmed, _ := StripBOM(raw)
	trimmed = bytes.TrimLeft(trimmed, " \t\r\n")
	if len(trimmed) == 0 {
		return DialectUnknown, ErrUnknownDialect
	}

	if trimmed[0] == '<' {
		if err := ScanXMLFirewall(trimmed); err != nil {
			return DialectUnknown, err
		}
		head := trimmed
		if len(head) > 4096 {
			head = head[:4096]
		}
		lower := strings.ToLower(string(head))
		if strings.Contains(lower, "ledesxml2.1") ||
			strings.Contains(lower, "2.1") && strings.Contains(lower, "ledes") ||
			strings.Contains(lower, "<regulatory_statement") ||
			strings.Contains(lower, "<extend_header") {
			return DialectXML21, nil
		}
		if strings.Contains(lower, "ledesxm") || strings.Contains(lower, "ledes") {
			return DialectXML20, nil
		}
		return DialectUnknown, ErrUnknownDialect
	}

	lineEnd := bytes.IndexByte(trimmed, '\n')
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
