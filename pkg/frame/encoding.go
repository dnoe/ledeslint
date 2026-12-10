package frame

import (
	"bytes"
	"fmt"
	"unicode/utf8"
)

// StripBOM removes an optional leading UTF-8 BOM (0xEF 0xBB 0xBF).
func StripBOM(raw []byte) ([]byte, bool) {
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		return raw[3:], true
	}
	return raw, false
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
	0xA7: "Sec.",
	0xA9: "(C)",
	0xAE: "(R)",
	0xB0: " deg",
	0xB4: "'",
	0xB7: "*",
	0xC0: "A", 0xC1: "A", 0xC2: "A", 0xC3: "A", 0xC4: "A", 0xC5: "A", 0xC6: "AE",
	0xC7: "C", 0xC8: "E", 0xC9: "E", 0xCA: "E", 0xCB: "E",
	0xCC: "I", 0xCD: "I", 0xCE: "I", 0xCF: "I",
	0xD1: "N", 0xD2: "O", 0xD3: "O", 0xD4: "O", 0xD5: "O", 0xD6: "O", 0xD8: "O",
	0xD9: "U", 0xDA: "U", 0xDB: "U", 0xDC: "U", 0xDD: "Y", 0xDF: "ss",
	0xE0: "a", 0xE1: "a", 0xE2: "a", 0xE3: "a", 0xE4: "a", 0xE5: "a", 0xE6: "ae",
	0xE7: "c", 0xE8: "e", 0xE9: "e", 0xEA: "e", 0xEB: "e",
	0xEC: "i", 0xED: "i", 0xEE: "i", 0xEF: "i",
	0xF1: "n", 0xF2: "o", 0xF3: "o", 0xF4: "o", 0xF5: "o", 0xF6: "o", 0xF8: "o",
	0xF9: "u", 0xFA: "u", 0xFB: "u", 0xFC: "u", 0xFD: "y", 0xFF: "y",
}

var utf8RuneToASCII = map[rune]string{
	'\u00A0': " ",
	'\u00A7': "Sec.",
	'\u00A9': "(C)",
	'\u00AE': "(R)",
	'\u00B0': " deg",
	'\u00B4': "'",
	'\u00B7': "*",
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

// ScanAndRepairEncoding inspects raw bytes for Windows-1252 high bytes (0x91-0x97 etc.)
// and non-ASCII characters. When repair is false, it emits ERR_NON_ASCII_ENCODING diagnostics;
// when repair is true, it performs lossless ASCII transliteration.
func ScanAndRepairEncoding(raw []byte, repair bool) ([]byte, []Diagnostic, bool, []string) {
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
