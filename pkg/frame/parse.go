package frame

import "fmt"

// Parse detects the LEDES dialect from byte 0, enforces the XML DTD/ENTITY firewall,
// validates/repairs encoding and stray pipes, and returns the unified Document AST.
func Parse(raw []byte, opts ParseOptions) (*Document, error) {
	dialect, err := DetectDialect(raw)
	if err != nil {
		return nil, err
	}
	switch dialect {
	case Dialect1998B, Dialect98BI, Dialect98BIV2:
		return ParsePipeDocument(raw, dialect, opts)
	case DialectXML20, DialectXML21:
		return ParseXMLDocument(raw, dialect, opts)
	default:
		return nil, ErrUnknownDialect
	}
}

// Format serializes a Document AST into the requested LEDES dialect (or doc.Dialect if empty).
func Format(doc *Document, target Dialect) ([]byte, error) {
	if doc == nil {
		return nil, ErrUnknownDialect
	}
	if target == "" {
		target = doc.Dialect
	}
	switch target {
	case Dialect1998B, Dialect98BI, Dialect98BIV2:
		return FormatPipeDocument(doc, target)
	case DialectXML20, DialectXML21:
		return FormatXMLDocument(doc, target)
	default:
		return nil, fmt.Errorf("unsupported target dialect %q", target)
	}
}
