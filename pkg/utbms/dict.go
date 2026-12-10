package utbms

import "strings"

// Category classifies an entry in the UTBMS / LEDES dictionary.
type Category string

const (
	CategoryTask            Category = "task"
	CategoryActivity        Category = "activity"
	CategoryExpense         Category = "expense"
	CategoryTimekeeperClass Category = "timekeeper_classification"
	CategoryAdjustmentType  Category = "adjustment_type"
	CategoryDiagnosticRule  Category = "diagnostic_rule"
)

// Entry represents a canonical UTBMS code, classification, or diagnostic rule.
type Entry struct {
	Code        string   `json:"code"`
	Category    Category `json:"category"`
	CodeSet     string   `json:"code_set,omitempty"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
}

var entries = []Entry{
	// Litigation Task Codes (L100-L500)
	{Code: "L100", Category: CategoryTask, CodeSet: "Litigation", Label: "Case Assessment, Development and Administration"},
	{Code: "L110", Category: CategoryTask, CodeSet: "Litigation", Label: "Fact Investigation/Development"},
	{Code: "L120", Category: CategoryTask, CodeSet: "Litigation", Label: "Analysis/Strategy"},
	{Code: "L130", Category: CategoryTask, CodeSet: "Litigation", Label: "Experts/Consultants"},
	{Code: "L140", Category: CategoryTask, CodeSet: "Litigation", Label: "Document/File Management"},
	{Code: "L150", Category: CategoryTask, CodeSet: "Litigation", Label: "Budgeting"},
	{Code: "L160", Category: CategoryTask, CodeSet: "Litigation", Label: "Settlement/Non-Binding ADR"},
	{Code: "L190", Category: CategoryTask, CodeSet: "Litigation", Label: "Other Case Assessment, Development and Administration"},
	{Code: "L200", Category: CategoryTask, CodeSet: "Litigation", Label: "Pre-Trial Pleadings and Motions"},
	{Code: "L210", Category: CategoryTask, CodeSet: "Litigation", Label: "Pleadings"},
	{Code: "L220", Category: CategoryTask, CodeSet: "Litigation", Label: "Preliminary Injunctions/Provisional Remedies"},
	{Code: "L230", Category: CategoryTask, CodeSet: "Litigation", Label: "Court Mandated Conferences"},
	{Code: "L240", Category: CategoryTask, CodeSet: "Litigation", Label: "Dispositive Motions"},
	{Code: "L250", Category: CategoryTask, CodeSet: "Litigation", Label: "Other Written Motions/Submissions"},
	{Code: "L260", Category: CategoryTask, CodeSet: "Litigation", Label: "Class Action Certification and Notice"},
	{Code: "L290", Category: CategoryTask, CodeSet: "Litigation", Label: "Other Pre-Trial Pleadings and Motions"},
	{Code: "L300", Category: CategoryTask, CodeSet: "Litigation", Label: "Discovery"},
	{Code: "L310", Category: CategoryTask, CodeSet: "Litigation", Label: "Written Discovery"},
	{Code: "L320", Category: CategoryTask, CodeSet: "Litigation", Label: "Document Production"},
	{Code: "L330", Category: CategoryTask, CodeSet: "Litigation", Label: "Depositions"},
	{Code: "L340", Category: CategoryTask, CodeSet: "Litigation", Label: "Expert Discovery"},
	{Code: "L350", Category: CategoryTask, CodeSet: "Litigation", Label: "Discovery Motions"},
	{Code: "L390", Category: CategoryTask, CodeSet: "Litigation", Label: "Other Discovery"},
	{Code: "L400", Category: CategoryTask, CodeSet: "Litigation", Label: "Trial Preparation and Trial"},
	{Code: "L410", Category: CategoryTask, CodeSet: "Litigation", Label: "Fact Witnesses"},
	{Code: "L420", Category: CategoryTask, CodeSet: "Litigation", Label: "Expert Witnesses"},
	{Code: "L430", Category: CategoryTask, CodeSet: "Litigation", Label: "Written Motions and Submissions"},
	{Code: "L440", Category: CategoryTask, CodeSet: "Litigation", Label: "Other Trial Preparation and Support"},
	{Code: "L450", Category: CategoryTask, CodeSet: "Litigation", Label: "Trial and Hearing Attendance"},
	{Code: "L460", Category: CategoryTask, CodeSet: "Litigation", Label: "Post-Trial Motions and Submissions"},
	{Code: "L470", Category: CategoryTask, CodeSet: "Litigation", Label: "Enforcement"},
	{Code: "L490", Category: CategoryTask, CodeSet: "Litigation", Label: "Other Trial Preparation and Trial"},
	{Code: "L500", Category: CategoryTask, CodeSet: "Litigation", Label: "Appeal"},
	{Code: "L510", Category: CategoryTask, CodeSet: "Litigation", Label: "Appellate Motions and Submissions"},
	{Code: "L520", Category: CategoryTask, CodeSet: "Litigation", Label: "Appellate Briefs"},
	{Code: "L530", Category: CategoryTask, CodeSet: "Litigation", Label: "Oral Argument"},
	{Code: "L590", Category: CategoryTask, CodeSet: "Litigation", Label: "Other Appeal"},

	// Counseling Task Codes (C100-C400)
	{Code: "C100", Category: CategoryTask, CodeSet: "Counseling", Label: "Fact Gathering"},
	{Code: "C200", Category: CategoryTask, CodeSet: "Counseling", Label: "Researching Law"},
	{Code: "C300", Category: CategoryTask, CodeSet: "Counseling", Label: "Analysis and Advice"},
	{Code: "C400", Category: CategoryTask, CodeSet: "Counseling", Label: "Third Party Communication"},

	// Project / Transactional Task Codes (P100-P800)
	{Code: "P100", Category: CategoryTask, CodeSet: "Project", Label: "Project Administration"},
	{Code: "P200", Category: CategoryTask, CodeSet: "Project", Label: "Fact Gathering/Due Diligence"},
	{Code: "P210", Category: CategoryTask, CodeSet: "Project", Label: "Corporate Review"},
	{Code: "P220", Category: CategoryTask, CodeSet: "Project", Label: "Tax Review"},
	{Code: "P230", Category: CategoryTask, CodeSet: "Project", Label: "Environmental Review"},
	{Code: "P240", Category: CategoryTask, CodeSet: "Project", Label: "Real and Personal Property Review"},
	{Code: "P250", Category: CategoryTask, CodeSet: "Project", Label: "Employee Benefits/Labor Review"},
	{Code: "P260", Category: CategoryTask, CodeSet: "Project", Label: "Intellectual Property Review"},
	{Code: "P270", Category: CategoryTask, CodeSet: "Project", Label: "Regulatory Reviews"},
	{Code: "P280", Category: CategoryTask, CodeSet: "Project", Label: "Other Due Diligence"},
	{Code: "P300", Category: CategoryTask, CodeSet: "Project", Label: "Structure/Strategy/Analysis"},
	{Code: "P400", Category: CategoryTask, CodeSet: "Project", Label: "Initial Document Preparation/Filing"},
	{Code: "P500", Category: CategoryTask, CodeSet: "Project", Label: "Negotiation/Revision/Responses"},
	{Code: "P600", Category: CategoryTask, CodeSet: "Project", Label: "Closing/Post-Closing"},
	{Code: "P700", Category: CategoryTask, CodeSet: "Project", Label: "Post-Closing/Implementation"},
	{Code: "P800", Category: CategoryTask, CodeSet: "Project", Label: "Project Management"},

	// Bankruptcy Task Codes (B100-B400)
	{Code: "B100", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Administration"},
	{Code: "B110", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Case Administration"},
	{Code: "B120", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Asset Analysis and Recovery"},
	{Code: "B130", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Asset Disposition"},
	{Code: "B140", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Relief from Stay/Adequate Protection Proceedings"},
	{Code: "B150", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Meetings of and Communications with Creditors"},
	{Code: "B160", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Fee/Employment Applications"},
	{Code: "B170", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Fee/Employment Objections"},
	{Code: "B180", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Avoidance Action Analysis"},
	{Code: "B185", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Assumption/Rejection of Leases and Contracts"},
	{Code: "B190", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Other Contested Matters"},
	{Code: "B195", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Non-Working Travel"},
	{Code: "B200", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Operations"},
	{Code: "B210", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Business Operations"},
	{Code: "B220", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Employee Benefits/Pensions"},
	{Code: "B230", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Financing/Cash Collections"},
	{Code: "B240", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Tax Issues"},
	{Code: "B250", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Real Estate"},
	{Code: "B260", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Board of Directors Matters"},
	{Code: "B300", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Claims and Plan"},
	{Code: "B310", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Claims Administration and Objections"},
	{Code: "B320", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Plan and Disclosure Statement"},
	{Code: "B400", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Bankruptcy-Related Advice"},
	{Code: "B410", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "General Bankruptcy Advice/Opinions"},
	{Code: "B420", Category: CategoryTask, CodeSet: "Bankruptcy", Label: "Restructurings"},

	// IP Task Codes (IP100-IP500 / PA / TM)
	{Code: "IP100", Category: CategoryTask, CodeSet: "IP", Label: "IP Portfolio Management and Strategy"},
	{Code: "IP200", Category: CategoryTask, CodeSet: "IP", Label: "Patent Clearance and Opinions"},
	{Code: "IP300", Category: CategoryTask, CodeSet: "IP", Label: "Patent Preparation and Prosecution"},
	{Code: "IP400", Category: CategoryTask, CodeSet: "IP", Label: "Trademark Clearance, Filing and Prosecution"},
	{Code: "IP500", Category: CategoryTask, CodeSet: "IP", Label: "IP Licensing, Transactions and Enforcement"},
	{Code: "PA100", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Preparation and Filing"},
	{Code: "PA200", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Prosecution"},
	{Code: "PA300", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Post-Grant/Appeals"},
	{Code: "PA400", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Opinions and Due Diligence"},
	{Code: "TM100", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Searching and Clearance"},
	{Code: "TM200", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Application Filing"},
	{Code: "TM300", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Prosecution"},
	{Code: "TM400", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Opposition and Cancellation"},

	// Activity Codes (A101-A111)
	{Code: "A101", Category: CategoryActivity, CodeSet: "Activity", Label: "Plan and prepare for"},
	{Code: "A102", Category: CategoryActivity, CodeSet: "Activity", Label: "Research"},
	{Code: "A103", Category: CategoryActivity, CodeSet: "Activity", Label: "Draft/revise"},
	{Code: "A104", Category: CategoryActivity, CodeSet: "Activity", Label: "Review/analyze"},
	{Code: "A105", Category: CategoryActivity, CodeSet: "Activity", Label: "Communicate (in firm)"},
	{Code: "A106", Category: CategoryActivity, CodeSet: "Activity", Label: "Communicate (with client)"},
	{Code: "A107", Category: CategoryActivity, CodeSet: "Activity", Label: "Communicate (other outside counsel)"},
	{Code: "A108", Category: CategoryActivity, CodeSet: "Activity", Label: "Communicate (other external)"},
	{Code: "A109", Category: CategoryActivity, CodeSet: "Activity", Label: "Appear for/attend"},
	{Code: "A110", Category: CategoryActivity, CodeSet: "Activity", Label: "Manage data/files"},
	{Code: "A111", Category: CategoryActivity, CodeSet: "Activity", Label: "Other"},

	// Expense Codes (E101-E124)
	{Code: "E101", Category: CategoryExpense, CodeSet: "Expense", Label: "Copying"},
	{Code: "E102", Category: CategoryExpense, CodeSet: "Expense", Label: "Outside printing"},
	{Code: "E103", Category: CategoryExpense, CodeSet: "Expense", Label: "Word processing"},
	{Code: "E104", Category: CategoryExpense, CodeSet: "Expense", Label: "Facsimile"},
	{Code: "E105", Category: CategoryExpense, CodeSet: "Expense", Label: "Telephone"},
	{Code: "E106", Category: CategoryExpense, CodeSet: "Expense", Label: "Online research"},
	{Code: "E107", Category: CategoryExpense, CodeSet: "Expense", Label: "Delivery services/messengers"},
	{Code: "E108", Category: CategoryExpense, CodeSet: "Expense", Label: "Postage"},
	{Code: "E109", Category: CategoryExpense, CodeSet: "Expense", Label: "Local travel"},
	{Code: "E110", Category: CategoryExpense, CodeSet: "Expense", Label: "Out-of-town travel"},
	{Code: "E111", Category: CategoryExpense, CodeSet: "Expense", Label: "Meals"},
	{Code: "E112", Category: CategoryExpense, CodeSet: "Expense", Label: "Court fees"},
	{Code: "E113", Category: CategoryExpense, CodeSet: "Expense", Label: "Subpoena fees"},
	{Code: "E114", Category: CategoryExpense, CodeSet: "Expense", Label: "Witness fees"},
	{Code: "E115", Category: CategoryExpense, CodeSet: "Expense", Label: "Deposition transcripts"},
	{Code: "E116", Category: CategoryExpense, CodeSet: "Expense", Label: "Trial transcripts"},
	{Code: "E117", Category: CategoryExpense, CodeSet: "Expense", Label: "Trial exhibits"},
	{Code: "E118", Category: CategoryExpense, CodeSet: "Expense", Label: "Litigation support vendors"},
	{Code: "E119", Category: CategoryExpense, CodeSet: "Expense", Label: "Experts"},
	{Code: "E120", Category: CategoryExpense, CodeSet: "Expense", Label: "Private investigators"},
	{Code: "E121", Category: CategoryExpense, CodeSet: "Expense", Label: "Arbitrators/mediators"},
	{Code: "E122", Category: CategoryExpense, CodeSet: "Expense", Label: "Local counsel"},
	{Code: "E123", Category: CategoryExpense, CodeSet: "Expense", Label: "Other professionals"},
	{Code: "E124", Category: CategoryExpense, CodeSet: "Expense", Label: "Other"},

	// Timekeeper Classifications
	{Code: "PT", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Partner"},
	{Code: "AS", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Associate"},
	{Code: "OC", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Of Counsel"},
	{Code: "PL", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Paralegal"},
	{Code: "LA", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Legal Assistant"},
	{Code: "OT", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Other"},

	// Adjustment / Line Types
	{Code: "F", Category: CategoryAdjustmentType, CodeSet: "LEDES", Label: "Fee Line Item"},
	{Code: "E", Category: CategoryAdjustmentType, CodeSet: "LEDES", Label: "Expense Line Item"},
	{Code: "IF", Category: CategoryAdjustmentType, CodeSet: "LEDES", Label: "Invoice-Level Fee Adjustment"},
	{Code: "IE", Category: CategoryAdjustmentType, CodeSet: "LEDES", Label: "Invoice-Level Expense Adjustment"},

	// Diagnostic Rules
	{Code: "ERR_LINE_MATH_MISMATCH", Category: CategoryDiagnosticRule, Label: "Line Item Math Mismatch", Description: "round(units_e4 * rate_e4) + adjustment_minor != line_total_minor. Hard reject on all portals."},
	{Code: "ERR_HEADER_SUM_MISMATCH", Category: CategoryDiagnosticRule, Label: "Invoice Header Total Mismatch", Description: "sum(line_total_minor) + invoice_tax_minor != invoice_total_minor or repeated INVOICE_TOTAL differs across rows. Hard reject on all portals."},
	{Code: "ERR_UTBMS_TYPE_MISMATCH", Category: CategoryDiagnosticRule, Label: "UTBMS Fee/Expense Cross-Contamination", Description: "Fee ('F') line carries an E1xx expense code or lacks valid Task+Activity codes; or Expense ('E') line carries Task/Activity codes. Hard reject on Legal Tracker, CounselLink, TyMetrix 360."},
	{Code: "ERR_DATE_OUT_OF_PERIOD", Category: CategoryDiagnosticRule, Label: "Line Date Outside Billing Period", Description: "LINE_ITEM_DATE < BILLING_START_DATE, LINE_ITEM_DATE > BILLING_END_DATE, or BILLING_END_DATE > INVOICE_DATE. Hard reject on Legal Tracker and CounselLink."},
	{Code: "ERR_IF_IE_MISSING_ZERO_UNITS", Category: CategoryDiagnosticRule, Label: "Invoice Adjustment Unit Convention Mismatch", Description: "Invoice-level adjustments (IF/IE) require 0 units on CounselLink (or 1 unit on Legal Tracker)."},
	{Code: "ERR_NON_ASCII_ENCODING", Category: CategoryDiagnosticRule, Label: "Non-ASCII / Windows-1252 Mojibake", Description: "High-byte smart punctuation (0x91-0x97) or UTF-8 characters present in ASCII 1998B/98BI file."},
	{Code: "ERR_UNESCAPED_PIPE_IN_DESCRIPTION", Category: CategoryDiagnosticRule, Label: "Unescaped Pipe Inside Description", Description: "Stray '|' character inside LINE_ITEM_DESCRIPTION shifts trailing columns."},
	{Code: "ERR_XML_DTD_PROHIBITED", Category: CategoryDiagnosticRule, Label: "Prohibited XML DTD/Entity Declaration", Description: "<!DOCTYPE> and <!ENTITY> declarations are blocked at byte 0."},
	{Code: "WARN_NON_TENTH_INCREMENT", Category: CategoryDiagnosticRule, Label: "Non-Tenth-Hour Billing Increment", Description: "Fee entry uses units_e4 % 1000 != 0 (e.g. 0.25 quarter-hour increment). Flagged by Brightflag and TyMetrix 360."},
	{Code: "WARN_BLOCK_BILLING", Category: CategoryDiagnosticRule, Label: "Block Billing Without Sub-Allocations", Description: "Fee entry >= 1.0000 hr containing >= 2 semicolon-separated clauses without (0.x) sub-allocations. Flagged by Brightflag and Legal Tracker."},
	{Code: "WARN_VAGUE_NARRATIVE", Category: CategoryDiagnosticRule, Label: "Vague Narrative / OCG Stop-Phrase", Description: "Fee description has < 4 words or matches vague stop-phrases ('Review file', 'Attention to matter', 'Trial prep')."},
	{Code: "WARN_DUPLICATE_TIME_ENTRY", Category: CategoryDiagnosticRule, Label: "Duplicate Time Entry", Description: "Identical (timekeeper_id, date, units_e4, task_code, normalized_description) on the same invoice. Held by CounselLink and Brightflag."},
}

var entryIndex = func() map[string]Entry {
	m := make(map[string]Entry, len(entries))
	for _, e := range entries {
		m[strings.ToUpper(e.Code)] = e
	}
	return m
}()

// AllEntries returns a copy of all dictionary entries.
func AllEntries() []Entry {
	out := make([]Entry, len(entries))
	copy(out, entries)
	return out
}

// Lookup looks up an exact UTBMS code, classification, adjustment type, or diagnostic code.
func Lookup(code string) (Entry, bool) {
	e, ok := entryIndex[strings.ToUpper(strings.TrimSpace(code))]
	return e, ok
}
