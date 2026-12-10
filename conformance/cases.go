package conformance

import (
	"net/http"

	"github.com/dnoe/ledeslint/pkg/frame"
)

type offlineExpectation string

const (
	expectValid          offlineExpectation = "valid"
	expectMathDrift      offlineExpectation = "math_drift"
	expectUTBMSMismatch  offlineExpectation = "utbms_mismatch"
	expectMojibakeRepair offlineExpectation = "mojibake_repair"
	expectPipeRepair     offlineExpectation = "pipe_repair"
	expectXMLDTDBlocked  offlineExpectation = "xml_dtd_blocked"
	expectParseError     offlineExpectation = "parse_error"
	expectDiagCodes      offlineExpectation = "diag_codes"
)

type offlineCase struct {
	Name            string
	Fixture         string
	ExpectedDialect frame.Dialect
	Expectation     offlineExpectation
	AllowWarnings   bool
	WantDiagCode    string
	WantErr         error
	WantDiagCodes   []string
}

type publicHTTPCase struct {
	Name       string
	Target     string // "base" or "web"
	Method     string
	Path       string
	WantStatus int
	WantSubstr string
	NoStore    bool
}

type demoCase struct {
	Name          string
	Fixture       string
	WantStatuses  []int
	WantSubstr    string
	WantDialect   frame.Dialect
	ExpectInvalid bool
}

type negativeCase struct {
	Name         string
	Method       string
	Path         string
	ContentType  string
	Fixture      string
	RawBody      string
	WantStatuses []int
	WantCode     string
}

type parseCase struct {
	Name        string
	Path        string
	Fixture     string
	WantDialect frame.Dialect
}

type generateCase struct {
	Name        string
	Path        string
	PayloadJSON string
	WantDialect frame.Dialect
	WantCur     string
}

type convertCase struct {
	Name         string
	Path         string
	Fixture      string
	WantDialect  frame.Dialect
	WantCurrency string
}

var offlineCases = []offlineCase{
	{
		Name:            "offline/valid_1998b",
		Fixture:         "testdata/valid_1998b.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_98bi_v2_eur_vat",
		Fixture:         "testdata/valid_98bi_v2_eur_vat.txt",
		ExpectedDialect: frame.Dialect98BIV2,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_98bi_v2_pln_tax_currency",
		Fixture:         "testdata/valid_98bi_v2_pln_tax_currency.txt",
		ExpectedDialect: frame.Dialect98BIV2,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_98bi_v1_50col",
		Fixture:         "testdata/valid_98bi_v1_50col.txt",
		ExpectedDialect: frame.Dialect98BI,
		Expectation:     expectValid,
		AllowWarnings:   true,
		WantDiagCode:    "WARN_HEADER_COL_COUNT",
	},
	{
		Name:            "offline/valid_98bi_v1_51col",
		Fixture:         "testdata/valid_98bi_v1_51col.txt",
		ExpectedDialect: frame.Dialect98BI,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_98bi_v2_51col_no_tax_cur",
		Fixture:         "testdata/valid_98bi_v2_51col_no_tax_cur.txt",
		ExpectedDialect: frame.Dialect98BIV2,
		Expectation:     expectValid,
		AllowWarnings:   true,
		WantDiagCode:    "WARN_HEADER_COL_COUNT",
	},
	{
		Name:            "offline/valid_98bi_v2_legacy_matter_tax_id",
		Fixture:         "testdata/valid_98bi_v2_legacy_matter_tax_id.txt",
		ExpectedDialect: frame.Dialect98BIV2,
		Expectation:     expectValid,
		AllowWarnings:   true,
		WantDiagCode:    "WARN_DEPRECATED_COLUMN",
	},
	{
		Name:            "offline/valid_98bi_v2_jpy_zero_scale",
		Fixture:         "testdata/valid_98bi_v2_jpy_zero_scale.txt",
		ExpectedDialect: frame.Dialect98BIV2,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_98bi_v2_kwd_three_scale",
		Fixture:         "testdata/valid_98bi_v2_kwd_three_scale.txt",
		ExpectedDialect: frame.Dialect98BIV2,
		Expectation:     expectValid,
	},
	{
		Name:          "offline/invalid_98bi_v2_bad_net_total",
		Fixture:       "testdata/invalid_98bi_v2_bad_net_total.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_HEADER_SUM_MISMATCH"},
	},
	{
		Name:          "offline/invalid_98bi_v2_bad_line_tax_math",
		Fixture:       "testdata/invalid_98bi_v2_bad_line_tax_math.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_LINE_TAX_MISMATCH"},
	},
	{
		Name:          "offline/invalid_98bi_v2_tax_exclusive_line_total",
		Fixture:       "testdata/invalid_98bi_v2_tax_exclusive_line_total.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_LINE_MATH_MISMATCH"},
	},
	{
		Name:          "offline/invalid_98bi_v2_header_total_mismatch",
		Fixture:       "testdata/invalid_98bi_v2_header_total_mismatch.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_HEADER_SUM_MISMATCH"},
	},
	{
		Name:            "offline/valid_xml21",
		Fixture:         "testdata/valid_xml21.xml",
		ExpectedDialect: frame.DialectXML21,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_xml20_official",
		Fixture:         "testdata/valid_xml20_official.xml",
		ExpectedDialect: frame.DialectXML20,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_xml21_tiered_gst_qst",
		Fixture:         "testdata/valid_xml21_tiered_gst_qst.xml",
		ExpectedDialect: frame.DialectXML21,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_xml21_jpy_currency_order",
		Fixture:         "testdata/valid_xml21_jpy_currency_order.xml",
		ExpectedDialect: frame.DialectXML21,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_xml21_inv_adj_and_addresses",
		Fixture:         "testdata/valid_xml21_inv_adj_and_addresses.xml",
		ExpectedDialect: frame.DialectXML21,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_xml21_sibling_firms_no_leak",
		Fixture:         "testdata/valid_xml21_sibling_firms_no_leak.xml",
		ExpectedDialect: frame.DialectXML21,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_xml20_legacy_ledesxml",
		Fixture:         "testdata/valid_xml20_legacy_ledesxml.xml",
		ExpectedDialect: frame.DialectXML20,
		Expectation:     expectValid,
	},
	{
		Name:        "offline/invalid_html_with_ledes_title",
		Fixture:     "testdata/invalid_html_with_ledes_title.html",
		Expectation: expectParseError,
		WantErr:     frame.ErrUnknownDialect,
	},
	{
		Name:        "offline/invalid_xml_unknown_root",
		Fixture:     "testdata/invalid_xml_unknown_root.xml",
		Expectation: expectParseError,
		WantErr:     frame.ErrUnknownDialect,
	},
	{
		Name:        "offline/attack_xml_dtd_bomb",
		Fixture:     "testdata/attack_xml_dtd_bomb.xml",
		Expectation: expectXMLDTDBlocked,
	},
	{
		Name:        "offline/attack_xml_entity_bomb",
		Fixture:     "testdata/attack_xml_entity_bomb.xml",
		Expectation: expectXMLDTDBlocked,
	},
	{
		Name:        "offline/attack_xml_depth_bomb",
		Fixture:     "testdata/attack_xml_depth_bomb.xml",
		Expectation: expectParseError,
		WantErr:     frame.ErrXMLDepthExceeded,
	},
	{
		Name:        "offline/attack_xml_attr_count_bomb",
		Fixture:     "testdata/attack_xml_attr_count_bomb.xml",
		Expectation: expectParseError,
		WantErr:     frame.ErrPayloadTooLarge,
	},
	{
		Name:        "offline/attack_xml_attr_bytes_bomb",
		Fixture:     "testdata/attack_xml_attr_bytes_bomb.xml",
		Expectation: expectParseError,
		WantErr:     frame.ErrPayloadTooLarge,
	},
	{
		Name:        "offline/attack_xml_utf16_le_bom",
		Fixture:     "testdata/attack_xml_utf16_le_bom.bin",
		Expectation: expectParseError,
		WantErr:     frame.ErrUnknownDialect,
	},
	{
		Name:        "offline/attack_xml_utf16_be_bom",
		Fixture:     "testdata/attack_xml_utf16_be_bom.bin",
		Expectation: expectParseError,
		WantErr:     frame.ErrUnknownDialect,
	},
	{
		Name:        "offline/attack_xml_nul_byte",
		Fixture:     "testdata/attack_xml_nul_byte.bin",
		Expectation: expectParseError,
		WantErr:     frame.ErrUnknownDialect,
	},
	{
		Name:            "offline/valid_1998b_multi_matter",
		Fixture:         "testdata/valid_1998b_multi_matter.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_1998b_if_ie_adjustments",
		Fixture:         "testdata/valid_1998b_if_ie_adjustments.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_1998b_negative_credit_note",
		Fixture:         "testdata/valid_1998b_negative_credit_note.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_1998b_utbms_patent_trademark_loc2014",
		Fixture:         "testdata/valid_1998b_utbms_patent_trademark_loc2014.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_1998b_if_ie_codes",
		Fixture:         "testdata/valid_1998b_if_ie_codes.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_1998b_redact_utf8_abbrev",
		Fixture:         "testdata/valid_1998b_redact_utf8_abbrev.txt",
		ExpectedDialect: frame.DialectXML21,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/valid_1998b_multi_invoice_batch",
		Fixture:         "testdata/valid_1998b_multi_invoice_batch.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectValid,
	},
	{
		Name:            "offline/invalid_math_float_drift",
		Fixture:         "testdata/invalid_math_float_drift.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectMathDrift,
	},
	{
		Name:            "offline/invalid_utbms_mismatch",
		Fixture:         "testdata/invalid_utbms_mismatch.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectUTBMSMismatch,
	},
	{
		Name:            "offline/dirty_mojibake_1998b",
		Fixture:         "testdata/dirty_mojibake_1998b.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectMojibakeRepair,
	},
	{
		Name:            "offline/dirty_stray_pipe_1998b",
		Fixture:         "testdata/dirty_stray_pipe_1998b.txt",
		ExpectedDialect: frame.Dialect1998B,
		Expectation:     expectPipeRepair,
	},
	{
		Name:          "offline/invalid_1998b_misspelled_header_task_code",
		Fixture:       "testdata/invalid_1998b_misspelled_header_task_code.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_MALFORMED_HEADER"},
	},
	{
		Name:          "offline/invalid_1998b_blank_required_fields",
		Fixture:       "testdata/invalid_1998b_blank_required_fields.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_MISSING_REQUIRED_FIELD"},
	},
	{
		Name:          "offline/invalid_1998b_blank_decimals",
		Fixture:       "testdata/invalid_1998b_blank_decimals.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_MISSING_REQUIRED_FIELD"},
	},
	{
		Name:          "offline/invalid_1998b_bad_dates",
		Fixture:       "testdata/invalid_1998b_bad_dates.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_INVALID_DATE"},
	},
	{
		Name:          "offline/invalid_1998b_inverted_billing_period",
		Fixture:       "testdata/invalid_1998b_inverted_billing_period.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_DATE_OUT_OF_PERIOD"},
	},
	{
		Name:          "offline/invalid_1998b_date_outside_period",
		Fixture:       "testdata/invalid_1998b_date_outside_period.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_DATE_OUT_OF_PERIOD"},
	},
	{
		Name:          "offline/invalid_1998b_bad_and_dup_line_numbers",
		Fixture:       "testdata/invalid_1998b_bad_and_dup_line_numbers.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_INVALID_LINE_NUMBER", "ERR_DUPLICATE_LINE_NUMBER"},
	},
	{
		Name:          "offline/invalid_1998b_bigint_overflow",
		Fixture:       "testdata/invalid_1998b_bigint_overflow.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_DECIMAL_OVERFLOW"},
	},
	{
		Name:          "offline/invalid_1998b_missing_terminator",
		Fixture:       "testdata/invalid_1998b_missing_terminator.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_MISSING_ROW_TERMINATOR"},
	},
	{
		Name:          "offline/invalid_1998b_too_few_columns",
		Fixture:       "testdata/invalid_1998b_too_few_columns.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_ROW_TOO_FEW_COLUMNS"},
	},
	{
		Name:        "offline/attack_pipe_split_amplification",
		Fixture:     "testdata/attack_pipe_split_amplification.txt",
		Expectation: expectParseError,
		WantErr:     frame.ErrPayloadTooLarge,
	},
	{
		Name:          "offline/invalid_1998b_if_ie_cross_contamination",
		Fixture:       "testdata/invalid_1998b_if_ie_cross_contamination.txt",
		Expectation:   expectDiagCodes,
		WantDiagCodes: []string{"ERR_UTBMS_TYPE_MISMATCH", "WARN_EXPENSE_TIMEKEEPER"},
	},
}

var publicHTTPCases = []publicHTTPCase{
	{Name: "public/healthz", Target: "base", Method: http.MethodGet, Path: "/healthz", WantStatus: 200, WantSubstr: `"ok"`},
	{Name: "public/web_index", Target: "web", Method: http.MethodGet, Path: "/", WantStatus: 200, WantSubstr: "ledeshook"},
	{Name: "public/llms_txt", Target: "web", Method: http.MethodGet, Path: "/llms.txt", WantStatus: 200, WantSubstr: "ledeshook"},
	{Name: "public/robots_txt", Target: "web", Method: http.MethodGet, Path: "/robots.txt", WantStatus: 200, WantSubstr: "Sitemap:"},
	{Name: "public/openapi_json", Target: "web", Method: http.MethodGet, Path: "/openapi.json", WantStatus: 200, WantSubstr: `"openapi"`},
	{Name: "public/sitemap_xml", Target: "web", Method: http.MethodGet, Path: "/sitemap.xml", WantStatus: 200, WantSubstr: "<urlset"},
	{Name: "public/failclosed_varz", Target: "base", Method: http.MethodGet, Path: "/varz", WantStatus: 403, NoStore: true},
	{Name: "public/failclosed_statusz", Target: "base", Method: http.MethodGet, Path: "/statusz", WantStatus: 403, NoStore: true},
	{Name: "public/unauth_parse", Target: "base", Method: http.MethodPost, Path: "/v1/parse", WantStatus: 401},
	{Name: "public/unauth_generate", Target: "base", Method: http.MethodPost, Path: "/v1/generate", WantStatus: 401},
	{Name: "public/unauth_convert", Target: "base", Method: http.MethodPost, Path: "/v1/convert", WantStatus: 401},
	{Name: "public/unauth_usage", Target: "base", Method: http.MethodGet, Path: "/v1/usage", WantStatus: 401},
}

var demoCases = []demoCase{
	{Name: "public/demo_valid_1998b", Fixture: "testdata/valid_1998b.txt", WantStatuses: []int{200}, WantDialect: frame.Dialect1998B},
	{Name: "public/demo_valid_98bi_v2_eur_vat", Fixture: "testdata/valid_98bi_v2_eur_vat.txt", WantStatuses: []int{200}, WantDialect: frame.Dialect98BIV2},
	{Name: "public/demo_valid_xml21", Fixture: "testdata/valid_xml21.xml", WantStatuses: []int{200}, WantDialect: frame.DialectXML21},
	{Name: "public/demo_attack_xml_dtd_bomb", Fixture: "testdata/attack_xml_dtd_bomb.xml", WantStatuses: []int{400, 422}, WantSubstr: "ERR_XML_DTD_PROHIBITED", ExpectInvalid: true},
}

var negativeCases = []negativeCase{
	{
		Name:         "negative/attack_xml_dtd_bomb",
		Method:       http.MethodPost,
		Path:         "/v1/parse",
		ContentType:  "application/xml; charset=utf-8",
		Fixture:      "testdata/attack_xml_dtd_bomb.xml",
		WantStatuses: []int{400, 422},
		WantCode:     "ERR_XML_DTD_PROHIBITED",
	},
	{
		Name:         "negative/invalid_math_float_drift",
		Method:       http.MethodPost,
		Path:         "/v1/parse?profile=legaltracker",
		ContentType:  "text/plain; charset=utf-8",
		Fixture:      "testdata/invalid_math_float_drift.txt",
		WantStatuses: []int{200, 422},
		WantCode:     "ERR_LINE_MATH_MISMATCH",
	},
	{
		Name:         "negative/invalid_utbms_mismatch",
		Method:       http.MethodPost,
		Path:         "/v1/parse?profile=legaltracker",
		ContentType:  "text/plain; charset=utf-8",
		Fixture:      "testdata/invalid_utbms_mismatch.txt",
		WantStatuses: []int{200, 422},
		WantCode:     "ERR_UTBMS_TYPE_MISMATCH",
	},
	{
		Name:         "negative/dirty_mojibake_strict",
		Method:       http.MethodPost,
		Path:         "/v1/parse?repair=none",
		ContentType:  "text/plain; charset=utf-8",
		Fixture:      "testdata/dirty_mojibake_1998b.txt",
		WantStatuses: []int{200, 422},
		WantCode:     "ERR_NON_ASCII_ENCODING",
	},
	{
		Name:         "negative/dirty_stray_pipe_strict",
		Method:       http.MethodPost,
		Path:         "/v1/parse?repair=none",
		ContentType:  "text/plain; charset=utf-8",
		Fixture:      "testdata/dirty_stray_pipe_1998b.txt",
		WantStatuses: []int{200, 422},
		WantCode:     "ERR_UNESCAPED_PIPE_IN_DESCRIPTION",
	},
	{
		Name:         "negative/empty_payload",
		Method:       http.MethodPost,
		Path:         "/v1/parse",
		ContentType:  "text/plain; charset=utf-8",
		RawBody:      "",
		WantStatuses: []int{400, 422},
	},
}

var parseCases = []parseCase{
	{
		Name:        "parse/valid_1998b",
		Path:        "/v1/parse?profile=standard",
		Fixture:     "testdata/valid_1998b.txt",
		WantDialect: frame.Dialect1998B,
	},
	{
		Name:        "parse/valid_98bi_v2_eur_vat",
		Path:        "/v1/parse?profile=standard",
		Fixture:     "testdata/valid_98bi_v2_eur_vat.txt",
		WantDialect: frame.Dialect98BIV2,
	},
	{
		Name:        "parse/valid_xml21",
		Path:        "/v1/parse?profile=standard",
		Fixture:     "testdata/valid_xml21.xml",
		WantDialect: frame.DialectXML21,
	},
	{
		Name:        "parse/repair_mojibake_1998b",
		Path:        "/v1/parse?repair=mojibake",
		Fixture:     "testdata/dirty_mojibake_1998b.txt",
		WantDialect: frame.Dialect1998B,
	},
	{
		Name:        "parse/repair_stray_pipe_1998b",
		Path:        "/v1/parse?repair=pipes",
		Fixture:     "testdata/dirty_stray_pipe_1998b.txt",
		WantDialect: frame.Dialect1998B,
	},
}

var generateCases = []generateCase{
	{
		Name:        "generate/1998b_legaltracker",
		Path:        "/v1/generate?target=1998b&profile=legaltracker",
		WantDialect: frame.Dialect1998B,
		WantCur:     "USD",
		PayloadJSON: `{
  "invoice_number": "INV-GEN-1001",
  "invoice_date": "2026-11-30",
  "billing_start_date": "2026-11-01",
  "billing_end_date": "2026-11-30",
  "currency": "USD",
  "client_id": "ACME-01",
  "law_firm_id": "94-3182910",
  "law_firm_matter_id": "M-2026-100",
  "client_matter_id": "CLM-100",
  "description": "November Litigation Fees",
  "line_items": [
    {
      "line_number": 1,
      "type": "F",
      "date": "2026-11-15",
      "units": "2.0000",
      "rate": "500.0000",
      "adjustment": "0.00",
      "total": "1000.00",
      "task_code": "L310",
      "activity_code": "A103",
      "timekeeper_id": "TK-104",
      "timekeeper_name": "J. Vance",
      "timekeeper_classification": "PT",
      "description": "Draft discovery responses and review production index (2.0)."
    }
  ]
}`,
	},
	{
		Name:        "generate/98bi_v2_eur",
		Path:        "/v1/generate?target=98bi_v2&profile=standard",
		WantDialect: frame.Dialect98BIV2,
		WantCur:     "EUR",
		PayloadJSON: `{
  "invoice_number": "INV-GEN-EU-2001",
  "invoice_date": "2026-11-30",
  "billing_start_date": "2026-11-01",
  "billing_end_date": "2026-11-30",
  "currency": "EUR",
  "client_id": "ACME-EU",
  "client_tax_id": "FR40303265045",
  "law_firm_id": "DE-LF-8821",
  "law_firm_matter_id": "M-EU-200",
  "matter_tax_id": "DE298765432",
  "description": "European IP Prosecution",
  "line_items": [
    {
      "line_number": 1,
      "type": "F",
      "date": "2026-11-12",
      "units": "2.0000",
      "rate": "450.0000",
      "adjustment": "0.00",
      "total": "900.00",
      "tax_rate": "0.200000",
      "tax_total": "180.00",
      "tax_type": "VAT",
      "task_code": "P260",
      "activity_code": "A104",
      "timekeeper_id": "TK-208",
      "timekeeper_name": "K. Weber",
      "timekeeper_classification": "PT",
      "description": "Review European patent claims and prior art citations (2.0)."
    }
  ]
}`,
	},
	{
		Name:        "generate/xml21_legaltracker",
		Path:        "/v1/generate?target=xml21&profile=legaltracker",
		WantDialect: frame.DialectXML21,
		WantCur:     "EUR",
		PayloadJSON: `{
  "invoice_number": "INV-GEN-XML-3001",
  "invoice_date": "2026-11-30",
  "billing_start_date": "2026-11-01",
  "billing_end_date": "2026-11-30",
  "currency": "EUR",
  "client_id": "ACME-EU",
  "law_firm_id": "94-3182910",
  "law_firm_matter_id": "M-XML-300",
  "regulatory_statements": ["Reverse Charge EU VAT Art. 196"],
  "line_items": [
    {
      "line_number": 1,
      "type": "F",
      "date": "2026-11-14",
      "units": "1.5000",
      "rate": "400.0000",
      "adjustment": "0.00",
      "total": "600.00",
      "tax_rate": "0.200000",
      "tax_total": "120.00",
      "tax_type": "VAT",
      "task_code": "L310",
      "activity_code": "A103",
      "timekeeper_id": "TK-104",
      "timekeeper_name": "J. Vance",
      "timekeeper_classification": "PT",
      "description": "Draft cross-border discovery memorandum (1.5)."
    }
  ]
}`,
	},
}

var convertCases = []convertCase{
	{
		Name:         "convert/1998b_to_xml21",
		Path:         "/v1/convert?target=xml21&profile=legaltracker",
		Fixture:      "testdata/valid_1998b.txt",
		WantDialect:  frame.DialectXML21,
		WantCurrency: "USD",
	},
	{
		Name:         "convert/xml21_to_98bi_v2",
		Path:         "/v1/convert?target=98bi_v2&profile=standard",
		Fixture:      "testdata/valid_xml21.xml",
		WantDialect:  frame.Dialect98BIV2,
		WantCurrency: "EUR",
	},
	{
		Name:         "convert/mojibake_1998b_to_98bi_v2",
		Path:         "/v1/convert?target=98bi_v2&repair=mojibake",
		Fixture:      "testdata/dirty_mojibake_1998b.txt",
		WantDialect:  frame.Dialect98BIV2,
		WantCurrency: "USD",
	},
}
