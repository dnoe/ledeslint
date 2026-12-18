package frame

import "fmt"

// EffectiveLimits returns the resolved invoice and line-item limits for ParseOptions.
func EffectiveLimits(opts ParseOptions) (maxInvoices, maxLineItems int) {
	maxInvoices = MaxInvoices
	if opts.MaxInvoices > 0 && opts.MaxInvoices < maxInvoices {
		maxInvoices = opts.MaxInvoices
	}
	maxLineItems = MaxLineItems
	if opts.MaxLineItems > 0 && opts.MaxLineItems < maxLineItems {
		maxLineItems = opts.MaxLineItems
	}
	return maxInvoices, maxLineItems
}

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
	case DialectXML20, DialectXML21, DialectXML22:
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
	case DialectXML20, DialectXML21, DialectXML22:
		return FormatXMLDocument(doc, target)
	default:
		return nil, fmt.Errorf("unsupported target dialect %q", target)
	}
}
