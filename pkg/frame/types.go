package frame

import "errors"

// Dialect identifies a supported LEDES wire format.
type Dialect string

const (
	DialectUnknown Dialect = ""
	Dialect1998B   Dialect = "ledes_1998b"
	Dialect98BI    Dialect = "ledes_98bi"
	Dialect98BIV2  Dialect = "ledes_98bi_v2"
	DialectXML20   Dialect = "ledes_xml_20"
	DialectXML21   Dialect = "ledes_xml_21"
	DialectXML22   Dialect = "ledes_xml_22"
)

// IsTaxInclusiveDialect reports whether the LEDES dialect uses tax-inclusive LINE_ITEM_TOTAL (98BI / 98BI V2).
func IsTaxInclusiveDialect(d Dialect) bool {
	return d == Dialect98BI || d == Dialect98BIV2
}

// RoundingMode selects deterministic integer rounding for line totals.
type RoundingMode string

const (
	RoundingHalfUp   RoundingMode = "half_up"
	RoundingHalfEven RoundingMode = "half_even"
)

var (
	ErrXMLDTDProhibited = errors.New("ERR_XML_DTD_PROHIBITED: <!DOCTYPE> and <!ENTITY> declarations are prohibited")
	ErrXMLDepthExceeded = errors.New("ERR_XML_DEPTH_EXCEEDED: XML element nesting exceeds depth limit (16)")
	ErrUnknownDialect   = errors.New("ERR_UNKNOWN_DIALECT: unrecognized LEDES header or XML root")
	ErrMalformedHeader  = errors.New("ERR_MALFORMED_HEADER: invalid or missing LEDES column header row")
	ErrTruncatedRow     = errors.New("ERR_TRUNCATED_ROW: LEDES row missing [] terminator or required columns")
	ErrPayloadTooLarge  = errors.New("ERR_PAYLOAD_TOO_LARGE: payload exceeds maximum size")
)

// Diagnostic describes a framing, encoding, or structural error/warning.
type Diagnostic struct {
	Severity string `json:"severity"` // "error" | "warning"
	Code     string `json:"code"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Field    string `json:"field,omitempty"`
	Message  string `json:"message"`
}

const (
	// MaxInvoices caps parsed invoices per document to prevent memory amplification DoS.
	MaxInvoices = 2000
	// MaxLineItems caps parsed line items per document by default to prevent OOM DoS.
	MaxLineItems = 100000
)

// ParseOptions configures framing recovery, rounding, and parser resource bounds.
type ParseOptions struct {
	RepairMojibake bool
	RepairPipes    bool
	Rounding       RoundingMode
	MaxInvoices    int // optional override (<= MaxInvoices; defaults to MaxInvoices when <= 0)
	MaxLineItems   int // optional override (<= MaxLineItems; defaults to MaxLineItems when <= 0)
}

// Document is the parsed framing AST shared across pipe-delimited and XML LEDES dialects.
type Document struct {
	Dialect     Dialect      `json:"dialect"`
	Headers     []string     `json:"headers,omitempty"`
	Invoices    []Invoice    `json:"invoices"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
	Repairs     []string     `json:"repairs,omitempty"`
	HadBOM      bool         `json:"had_bom,omitempty"`
	HadMojibake bool         `json:"had_mojibake,omitempty"`
	RawBytes    int          `json:"raw_bytes"`
}

// ExtendHeader captures LEDES XML <extend_header> metadata.
type ExtendHeader struct {
	Vendor   string `json:"vendor,omitempty"`
	App      string `json:"app,omitempty"`
	Sequence string `json:"sequence,omitempty"`
	Name     string `json:"name"`
	Value    string `json:"value"`
}

// Invoice represents one INVOICE_NUMBER group inside a LEDES document.
type Invoice struct {
	InvoiceNumber          string         `json:"invoice_number"`
	InvoiceDate            string         `json:"invoice_date"`
	BillingStartDate       string         `json:"billing_start_date"`
	BillingEndDate         string         `json:"billing_end_date"`
	Description            string         `json:"description,omitempty"`
	Currency               string         `json:"currency"`
	MinorScale             int            `json:"minor_scale"`
	ClientID               string         `json:"client_id"`
	ClientName             string         `json:"client_name,omitempty"`
	ClientTaxID            string         `json:"client_tax_id,omitempty"`
	ClientAddress1         string         `json:"client_address_1,omitempty"`
	ClientAddress2         string         `json:"client_address_2,omitempty"`
	ClientCity             string         `json:"client_city,omitempty"`
	ClientState            string         `json:"client_state,omitempty"`
	ClientPostcode         string         `json:"client_postcode,omitempty"`
	ClientCountry          string         `json:"client_country,omitempty"`
	LawFirmID              string         `json:"law_firm_id"`
	LawFirmName            string         `json:"law_firm_name,omitempty"`
	LawFirmRegNum          string         `json:"law_firm_reg_num,omitempty"`
	LawFirmAddress1        string         `json:"law_firm_address_1,omitempty"`
	LawFirmAddress2        string         `json:"law_firm_address_2,omitempty"`
	LawFirmCity            string         `json:"law_firm_city,omitempty"`
	LawFirmState           string         `json:"law_firm_state,omitempty"`
	LawFirmPostcode        string         `json:"law_firm_postcode,omitempty"`
	LawFirmCountry         string         `json:"law_firm_country,omitempty"`
	LawFirmMatterID        string         `json:"law_firm_matter_id"`
	ClientMatterID         string         `json:"client_matter_id,omitempty"`
	MatterName             string         `json:"matter_name,omitempty"`
	MatterTaxID            string         `json:"matter_tax_id,omitempty"`
	InvoiceTaxCurrency     string         `json:"invoice_tax_currency,omitempty"`
	PONumber               string         `json:"po_number,omitempty"`
	AccountType            string         `json:"account_type,omitempty"`
	ReportedTotalMinor     int64          `json:"reported_total_minor"`
	ReportedTotalRaw       string         `json:"reported_total_raw,omitempty"`
	ReportedTotalConflict  bool           `json:"reported_total_conflict,omitempty"`
	ReportedNetTotalMinor  int64          `json:"reported_net_total_minor,omitempty"`
	ReportedNetTotalRaw    string         `json:"reported_net_total_raw,omitempty"`
	ReportedTaxTotalMinor  int64          `json:"reported_tax_total_minor,omitempty"`
	ReportedTaxTotalRaw    string         `json:"reported_tax_total_raw,omitempty"`
	ReportedHeaderTaxMinor int64          `json:"reported_header_tax_minor,omitempty"`
	ReportedHeaderTaxRaw   string         `json:"reported_header_tax_raw,omitempty"`
	ComputedNetMinor       int64          `json:"computed_net_minor"`
	ComputedTaxMinor       int64          `json:"computed_tax_minor"`
	RegulatoryStatements   []string       `json:"regulatory_statements,omitempty"`
	ExtendHeaders          []ExtendHeader `json:"extend_headers,omitempty"`
	LineItems              []LineItem     `json:"line_items"`
}

// LineTax captures an individual tax entry on a line item (e.g. GST + QST in LEDES XML).
type LineTax struct {
	RateE6     int64  `json:"tax_rate_e6,omitempty"`
	RateE10    int64  `json:"tax_rate_e10,omitempty"`
	RateRaw    string `json:"tax_rate_raw,omitempty"`
	TotalMinor int64  `json:"tax_total_minor,omitempty"`
	TotalRaw   string `json:"tax_total_raw,omitempty"`
	Type       string `json:"tax_type,omitempty"`
	TaxOnTax   bool   `json:"tax_on_tax,omitempty"`
}

// LineItem represents one fee, expense, or invoice-level adjustment line.
type LineItem struct {
	RowIndex           int       `json:"row_index"`
	LineNumber         int       `json:"line_number"`
	LineNumberRaw      string    `json:"line_number_raw,omitempty"`
	Type               string    `json:"type"` // F, E, IF, IE
	Date               string    `json:"date"`
	LawFirmMatterID    string    `json:"law_firm_matter_id,omitempty"`
	ClientMatterID     string    `json:"client_matter_id,omitempty"`
	UnitsE4            int64     `json:"units_e4"`
	UnitsRaw           string    `json:"units_raw,omitempty"`
	RateE4             int64     `json:"rate_e4"`
	RateRaw            string    `json:"rate_raw,omitempty"`
	AdjustmentMinor    int64     `json:"adjustment_minor"`
	AdjustmentRaw      string    `json:"adjustment_raw,omitempty"`
	ReportedTotalMinor int64     `json:"reported_total_minor"`
	TotalRaw           string    `json:"total_raw,omitempty"`
	ComputedTotalMinor int64     `json:"computed_total_minor"`
	TaxInclusive       bool      `json:"tax_inclusive,omitempty"`
	TaskCode           string    `json:"task_code,omitempty"`
	ExpenseCode        string    `json:"expense_code,omitempty"`
	ActivityCode       string    `json:"activity_code,omitempty"`
	TimekeeperID       string    `json:"timekeeper_id,omitempty"`
	TimekeeperName     string    `json:"timekeeper_name,omitempty"`
	TimekeeperFirst    string    `json:"timekeeper_first_name,omitempty"`
	TimekeeperLast     string    `json:"timekeeper_last_name,omitempty"`
	TimekeeperClass    string    `json:"timekeeper_classification,omitempty"`
	Description        string    `json:"description"`
	DescColOffset      int       `json:"desc_col_offset,omitempty"`
	ChargeType         string    `json:"charge_type,omitempty"`
	BaseAmountMinor    int64     `json:"base_amount_minor,omitempty"`
	BaseAmountRaw      string    `json:"base_amount_raw,omitempty"`
	TaxRateE6          int64     `json:"tax_rate_e6,omitempty"`
	TaxRateE10         int64     `json:"tax_rate_e10,omitempty"`
	TaxRateRaw         string    `json:"tax_rate_raw,omitempty"`
	TaxTotalMinor      int64     `json:"tax_total_minor,omitempty"`
	TaxTotalRaw        string    `json:"tax_total_raw,omitempty"`
	TaxType            string    `json:"tax_type,omitempty"`
	Taxes              []LineTax `json:"taxes,omitempty"`
}
