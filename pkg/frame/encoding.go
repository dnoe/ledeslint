package frame

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"
)

// StripBOM removes an optional leading UTF-8 BOM (0xEF 0xBB 0xBF).
func StripBOM(raw []byte) ([]byte, bool) {
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		return raw[3:], true
	}
	return raw, false
}

// cp1252ToRune maps Windows-1252 high bytes (0x80..0xFF) to Unicode runes for UTF-8 XML repair.
var cp1252ToRune = map[byte]rune{
	0x80: '\u20AC', 0x82: '\u201A', 0x83: '\u0192', 0x84: '\u201E', 0x85: '\u2026',
	0x86: '\u2020', 0x87: '\u2021', 0x88: '\u02C6', 0x89: '\u2030', 0x8A: '\u0160',
	0x8B: '\u2039', 0x8C: '\u0152', 0x8E: '\u017D', 0x91: '\u2018', 0x92: '\u2019',
	0x93: '\u201C', 0x94: '\u201D', 0x95: '\u2022', 0x96: '\u2013', 0x97: '\u2014',
	0x98: '\u02DC', 0x99: '\u2122', 0x9A: '\u0161', 0x9B: '\u203A', 0x9C: '\u0153',
	0x9E: '\u017E', 0x9F: '\u0178',
}

// cp1252ToASCII maps Windows-1252 high bytes (0x80..0xFF) to lossless ASCII equivalents.
var cp1252ToASCII = map[byte]string{
	0x80: "EUR",
	0x82: ",",
	0x84: "\"",
	0x85: "...",
	0x86: "+",
	0x87: "++",
	0x88: "^",
	0x89: "%o",
	0x8A: "S",
	0x8B: "<",
	0x8C: "OE",
	0x8E: "Z",
	0x91: "'",
	0x92: "'",
	0x93: "\"",
	0x94: "\"",
	0x95: "*",
	0x96: "-",
	0x97: "--",
	0x98: "~",
	0x99: "(TM)",
	0x9A: "s",
	0x9B: ">",
	0x9C: "oe",
	0x9E: "z",
	0x9F: "Y",
	0xA0: " ",
	0xA2: "c",
	0xA3: "GBP",
	0xA5: "JPY",
	0xA7: "Sec.",
	0xA9: "(C)",
	0xAB: "\"",
	0xAE: "(R)",
	0xB0: " deg",
	0xB4: "'",
	0xB6: "Para.",
	0xB7: "*",
	0xBB: "\"",
	0xC0: "A", 0xC1: "A", 0xC2: "A", 0xC3: "A", 0xC4: "A", 0xC5: "A", 0xC6: "AE",
	0xC7: "C", 0xC8: "E", 0xC9: "E", 0xCA: "E", 0xCB: "E",
	0xCC: "I", 0xCD: "I", 0xCE: "I", 0xCF: "I",
	0xD0: "D", 0xD1: "N", 0xD2: "O", 0xD3: "O", 0xD4: "O", 0xD5: "O", 0xD6: "O", 0xD8: "O",
	0xD9: "U", 0xDA: "U", 0xDB: "U", 0xDC: "U", 0xDD: "Y", 0xDE: "TH", 0xDF: "ss",
	0xE0: "a", 0xE1: "a", 0xE2: "a", 0xE3: "a", 0xE4: "a", 0xE5: "a", 0xE6: "ae",
	0xE7: "c", 0xE8: "e", 0xE9: "e", 0xEA: "e", 0xEB: "e",
	0xEC: "i", 0xED: "i", 0xEE: "i", 0xEF: "i",
	0xF0: "d", 0xF1: "n", 0xF2: "o", 0xF3: "o", 0xF4: "o", 0xF5: "o", 0xF6: "o", 0xF8: "o",
	0xF9: "u", 0xFA: "u", 0xFB: "u", 0xFC: "u", 0xFD: "y", 0xFE: "th", 0xFF: "y",
}

var utf8RuneToASCII = map[rune]string{
	'\u00A0': " ",
	'\u00A2': "c",
	'\u00A3': "GBP",
	'\u00A5': "JPY",
	'\u00A7': "Sec.",
	'\u00A9': "(C)",
	'\u00AB': "\"",
	'\u00AE': "(R)",
	'\u00B0': " deg",
	'\u00B4': "'",
	'\u00B6': "Para.",
	'\u00B7': "*",
	'\u00BB': "\"",
	'\u0152': "OE",
	'\u0153': "oe",
	'\u0160': "S",
	'\u0161': "s",
	'\u0178': "Y",
	'\u017D': "Z",
	'\u017E': "z",
	'\u0192': "f",
	'\u2013': "-",
	'\u2014': "--",
	'\u2015': "--",
	'\u2018': "'",
	'\u2019': "'",
	'\u201A': ",",
	'\u201C': "\"",
	'\u201D': "\"",
	'\u201E': "\"",
	'\u2022': "*",
	'\u2026': "...",
	'\u2032': "'",
	'\u2033': "\"",
	'\u20AC': "EUR",
	'\u2122': "(TM)",
}

func isCleanASCII(raw []byte) bool {
	for _, b := range raw {
		if b >= 0x80 {
			return false
		}
	}
	return true
}

// ScanAndRepairEncoding inspects raw bytes for Windows-1252 high bytes (0x91-0x97 etc.)
// and non-ASCII characters. When repair is false, it emits ERR_NON_ASCII_ENCODING diagnostics;
// when repair is true, it performs lossless ASCII transliteration.
func ScanAndRepairEncoding(raw []byte, repair bool) ([]byte, []Diagnostic, bool, []string) {
	if isCleanASCII(raw) {
		return raw, nil, false, nil
	}
	var diags []Diagnostic
	var repairs []string
	hadMojibake := false

	var out bytes.Buffer
	if repair {
		out.Grow(len(raw))
	}

	line := 1
	col := 1
	lineReported := false
	replacedCount := 0

	for i := 0; i < len(raw); {
		b := raw[i]
		if b == '\n' {
			if repair {
				out.WriteByte(b)
			}
			line++
			col = 1
			lineReported = false
			i++
			continue
		}
		if b < 0x80 {
			if repair {
				out.WriteByte(b)
			}
			col++
			i++
			continue
		}

		hadMojibake = true
		if !repair && !lineReported {
			detail := fmt.Sprintf("non-ASCII byte 0x%02X", b)
			if b >= 0x91 && b <= 0x97 {
				detail = fmt.Sprintf("Windows-1252 smart punctuation byte 0x%02X", b)
			}
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_NON_ASCII_ENCODING",
				Line:     line,
				Column:   col,
				Message:  fmt.Sprintf("%s detected at line %d, col %d; LEDES 1998B/98BI portals require clean ASCII (use ?repair=mojibake to transliterate)", detail, line, col),
			})
			lineReported = true
		}

		// Check if valid multi-byte UTF-8 rune vs raw Windows-1252 byte.
		if b >= 0xC2 && utf8.FullRune(raw[i:]) {
			r, size := utf8.DecodeRune(raw[i:])
			if r != utf8.RuneError && size > 1 {
				if repair {
					if rep, ok := utf8RuneToASCII[r]; ok {
						out.WriteString(rep)
					} else if r >= 0xC0 && r <= 0xFF {
						if rep, ok := cp1252ToASCII[byte(r)]; ok {
							out.WriteString(rep)
						} else {
							out.WriteByte('?')
						}
					} else {
						out.WriteByte('?')
					}
					replacedCount++
				}
				i += size
				col++
				continue
			}
		}

		// Raw Windows-1252 / Latin-1 single byte
		if repair {
			if rep, ok := cp1252ToASCII[b]; ok {
				out.WriteString(rep)
			} else {
				out.WriteByte('?')
			}
			replacedCount++
		}
		i++
		col++
	}

	if !repair {
		return raw, diags, hadMojibake, nil
	}
	if replacedCount > 0 {
		repairs = append(repairs, fmt.Sprintf("transliterated %d non-ASCII/Windows-1252 characters to clean ASCII", replacedCount))
	}
	return out.Bytes(), nil, hadMojibake, repairs
}

func xmlDeclIsSingleByteCharset(raw []byte) bool {
	head := raw
	if len(head) > 256 {
		head = head[:256]
	}
	s := strings.ToLower(string(head))
	idx := strings.Index(s, "<?xml")
	if idx < 0 {
		return false
	}
	end := strings.Index(s[idx:], "?>")
	if end < 0 {
		return false
	}
	decl := s[idx : idx+end]
	return strings.Contains(decl, "iso-8859-1") ||
		strings.Contains(decl, "iso8859-1") ||
		strings.Contains(decl, "iso_8859-1") ||
		strings.Contains(decl, "latin1") ||
		strings.Contains(decl, "latin-1") ||
		strings.Contains(decl, "windows-1252") ||
		strings.Contains(decl, "cp1252") ||
		strings.Contains(decl, "x-cp1252")
}

// ScanAndRepairXMLEncoding validates UTF-8 encoding for LEDES XML payloads (valid UTF-8 >= 0x80
// characters are spec-valid per XML 1.0 and pass untouched). Invalid non-UTF-8 Windows-1252/Latin-1
// bytes emit ERR_NON_ASCII_ENCODING when repair is false or transcode to UTF-8 runes when repair
// is true without injecting unescaped ASCII XML delimiters.
func ScanAndRepairXMLEncoding(raw []byte, repair bool) ([]byte, []Diagnostic, bool, []string) {
	if isCleanASCII(raw) || utf8.Valid(raw) {
		return raw, nil, false, nil
	}
	if !repair && xmlDeclIsSingleByteCharset(raw) {
		return raw, nil, false, nil
	}
	var diags []Diagnostic
	var out bytes.Buffer
	if repair {
		out.Grow(len(raw) + 32)
	}
	line := 1
	col := 1
	lineReported := false
	replacedCount := 0

	for i := 0; i < len(raw); {
		b := raw[i]
		if b == '\n' {
			if repair {
				out.WriteByte(b)
			}
			line++
			col = 1
			lineReported = false
			i++
			continue
		}
		if b < 0x80 {
			if repair {
				out.WriteByte(b)
			}
			col++
			i++
			continue
		}
		if b >= 0xC2 && utf8.FullRune(raw[i:]) {
			r, size := utf8.DecodeRune(raw[i:])
			if r != utf8.RuneError && size > 1 {
				if repair {
					out.Write(raw[i : i+size])
				}
				i += size
				col++
				continue
			}
		}

		if !repair && !lineReported {
			detail := fmt.Sprintf("invalid non-UTF-8 byte 0x%02X", b)
			if b >= 0x91 && b <= 0x97 {
				detail = fmt.Sprintf("Windows-1252 smart punctuation byte 0x%02X", b)
			}
			diags = append(diags, Diagnostic{
				Severity: "error",
				Code:     "ERR_NON_ASCII_ENCODING",
				Line:     line,
				Column:   col,
				Message:  fmt.Sprintf("%s detected in XML at line %d, col %d; LEDES XML requires valid UTF-8 (use ?repair=mojibake to transcode)", detail, line, col),
			})
			lineReported = true
		}
		if repair {
			if rep, ok := cp1252ToRune[b]; ok {
				out.WriteRune(rep)
			} else if b >= 0xA0 {
				out.WriteRune(rune(b))
			} else {
				out.WriteRune('\uFFFD')
			}
			replacedCount++
		}
		i++
		col++
	}

	if !repair {
		return raw, diags, len(diags) > 0, nil
	}
	var repairs []string
	if replacedCount > 0 {
		repairs = append(repairs, fmt.Sprintf("transcoded %d non-UTF-8 Windows-1252 bytes in XML to UTF-8", replacedCount))
	}
	return out.Bytes(), nil, replacedCount > 0, repairs
}
