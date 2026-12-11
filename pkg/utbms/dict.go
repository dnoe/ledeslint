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

	// IP Task Codes (IP100-IP500 / LOC Patent PA100-PA790 / LOC Trademark TR100-TR799 / TM100-TM500)
	{Code: "IP100", Category: CategoryTask, CodeSet: "IP", Label: "IP Portfolio Management and Strategy"},
	{Code: "IP200", Category: CategoryTask, CodeSet: "IP", Label: "Patent Clearance and Opinions"},
	{Code: "IP300", Category: CategoryTask, CodeSet: "IP", Label: "Patent Preparation and Prosecution"},
	{Code: "IP400", Category: CategoryTask, CodeSet: "IP", Label: "Trademark Clearance, Filing and Prosecution"},
	{Code: "IP500", Category: CategoryTask, CodeSet: "IP", Label: "IP Licensing, Transactions and Enforcement"},
	// LOC Patent (PA100-PA790)
	{Code: "PA100", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Preparation and Filing"},
	{Code: "PA110", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Invention Evaluation/Prior Art Search"},
	{Code: "PA120", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patentability Opinion"},
	{Code: "PA130", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Provisional Patent Application Preparation and Filing"},
	{Code: "PA140", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Non-Provisional Utility Patent Application Preparation and Filing"},
	{Code: "PA150", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Design Patent Application Preparation and Filing"},
	{Code: "PA160", Category: CategoryTask, CodeSet: "IP-Patent", Label: "PCT/International Patent Application Preparation and Filing"},
	{Code: "PA170", Category: CategoryTask, CodeSet: "IP-Patent", Label: "National/Regional Phase Entry"},
	{Code: "PA190", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Other Patent Preparation and Filing"},
	{Code: "PA200", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Prosecution"},
	{Code: "PA210", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Office Action Responses"},
	{Code: "PA220", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Examiner Interviews"},
	{Code: "PA230", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Continuation/Divisional/CIP Applications"},
	{Code: "PA240", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Allowance, Issue Fee, and Post-Allowance Amendments"},
	{Code: "PA250", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Information Disclosure Statements (IDS)"},
	{Code: "PA260", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Foreign Patent Prosecution Instruction and Management"},
	{Code: "PA290", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Other Patent Prosecution"},
	{Code: "PA300", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Post-Grant/Appeals"},
	{Code: "PA310", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Appeals to PTAB / Board of Appeals"},
	{Code: "PA320", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Reissue / Reexamination"},
	{Code: "PA330", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Inter Partes Review (IPR) / Post-Grant Review (PGR)"},
	{Code: "PA340", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Opposition Proceedings"},
	{Code: "PA350", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Maintenance Fees and Annuities"},
	{Code: "PA390", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Other Post-Grant / Appeals"},
	{Code: "PA400", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Opinions and Due Diligence"},
	{Code: "PA410", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Freedom-to-Operate / Clearance Opinions"},
	{Code: "PA420", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Validity / Invalidity Opinions"},
	{Code: "PA430", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Infringement / Non-Infringement Opinions"},
	{Code: "PA440", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Portfolio Due Diligence"},
	{Code: "PA490", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Other Patent Opinions and Due Diligence"},
	{Code: "PA500", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Portfolio Management and Strategy"},
	{Code: "PA510", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Portfolio Strategy and Counseling"},
	{Code: "PA520", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Assignment and Recordation"},
	{Code: "PA590", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Other Patent Portfolio Management"},
	{Code: "PA600", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Licensing and Transactions"},
	{Code: "PA610", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Licensing Strategy and Negotiation"},
	{Code: "PA620", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Technology Transfer Agreements"},
	{Code: "PA690", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Other Patent Licensing and Transactions"},
	{Code: "PA700", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Patent Enforcement and Pre-Litigation"},
	{Code: "PA710", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Cease and Desist / Notice Letters"},
	{Code: "PA720", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Pre-Suit Investigation"},
	{Code: "PA730", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Enforcement Strategy and Negotiations"},
	{Code: "PA790", Category: CategoryTask, CodeSet: "IP-Patent", Label: "Other Patent Enforcement"},
	// LOC Trademark (TR100-TR799 and TM100-TM500)
	{Code: "TR100", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Portfolio Management and Counseling"},
	{Code: "TR110", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Portfolio Strategy and Counseling"},
	{Code: "TR120", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Docketing and Record Keeping"},
	{Code: "TR130", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Ownership Transfers and Recordations"},
	{Code: "TR190", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Other Trademark Portfolio Management"},
	{Code: "TR200", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Clearance and Searching"},
	{Code: "TR210", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Preliminary Knock-Out Searches"},
	{Code: "TR220", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Full Trademark Availability Search and Opinion"},
	{Code: "TR230", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "International Trademark Searching"},
	{Code: "TR290", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Other Trademark Clearance"},
	{Code: "TR300", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Application Preparation and Filing"},
	{Code: "TR310", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Domestic Trademark Application Preparation and Filing"},
	{Code: "TR320", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Madrid Protocol / International Application Filing"},
	{Code: "TR330", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Foreign National Trademark Filing"},
	{Code: "TR390", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Other Trademark Application Filing"},
	{Code: "TR400", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Prosecution"},
	{Code: "TR410", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Office Action Responses"},
	{Code: "TR420", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Statements of Use and Extensions"},
	{Code: "TR430", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Declarations of Use / Incontestability / Renewals"},
	{Code: "TR440", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Foreign Trademark Prosecution"},
	{Code: "TR490", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Other Trademark Prosecution"},
	{Code: "TR500", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Watching and Enforcement"},
	{Code: "TR510", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Watch Notices and Review"},
	{Code: "TR520", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Demand / Cease and Desist Letters"},
	{Code: "TR530", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Domain Name / UDRP Proceedings"},
	{Code: "TR590", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Other Trademark Enforcement"},
	{Code: "TR600", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Opposition and Cancellation"},
	{Code: "TR610", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "TTAB / Administrative Oppositions"},
	{Code: "TR620", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "TTAB / Administrative Cancellations"},
	{Code: "TR630", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Foreign Opposition and Cancellation Proceedings"},
	{Code: "TR690", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Other Opposition and Cancellation"},
	{Code: "TR700", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Licensing and Transactions"},
	{Code: "TR710", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Licensing Agreements"},
	{Code: "TR720", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Coexistence and Consent Agreements"},
	{Code: "TR790", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Other Trademark Transactions"},
	{Code: "TR799", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Other Trademark Matters"},
	{Code: "TM100", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Searching and Clearance"},
	{Code: "TM200", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Application Filing"},
	{Code: "TM300", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Prosecution"},
	{Code: "TM400", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Opposition and Cancellation"},
	{Code: "TM500", Category: CategoryTask, CodeSet: "IP-Trademark", Label: "Trademark Licensing and Enforcement"},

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

	// Timekeeper Classifications (LEDES 1998B + LOC 2014)
	{Code: "PT", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Partner"},
	{Code: "AS", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Associate"},
	{Code: "OC", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Of Counsel"},
	{Code: "PL", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Paralegal"},
	{Code: "LA", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Legal Assistant"},
	{Code: "OT", Category: CategoryTimekeeperClass, CodeSet: "LEDES", Label: "Other"},
	{Code: "PARTNR", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Partner"},
	{Code: "ASSOC", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Associate"},
	{Code: "SRCOUN", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Senior Counsel"},
	{Code: "OFCOUN", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Of Counsel"},
	{Code: "PARALG", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Paralegal"},
	{Code: "LEGASS", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Legal Assistant"},
	{Code: "LAWCLK", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Law Clerk"},
	{Code: "STAFF", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Staff / Support"},
	{Code: "OTHER", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Other"},
	{Code: "LC", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Legal Consultant"},
	{Code: "SA", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Senior Associate"},
	{Code: "SP", Category: CategoryTimekeeperClass, CodeSet: "LEDES-LOC2014", Label: "Senior Paralegal"},
	{Code: "PARTNER", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Partner"},
	{Code: "ASSOCIATE", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Associate"},
	{Code: "SENIOR COUNSEL", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Senior Counsel"},
	{Code: "OF COUNSEL", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Of Counsel"},
	{Code: "PARALEGAL", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Paralegal"},
	{Code: "LEGAL ASSISTANT", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Legal Assistant"},
	{Code: "LAW CLERK", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Law Clerk"},
	{Code: "SENIOR ASSOCIATE", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Senior Associate"},
	{Code: "SENIOR PARALEGAL", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Senior Paralegal"},
	{Code: "LEGAL CONSULTANT", Category: CategoryTimekeeperClass, CodeSet: "LEDES-XML", Label: "Legal Consultant"},

	// Adjustment / Line Types
	{Code: "F", Category: CategoryAdjustmentType, CodeSet: "LEDES", Label: "Fee Line Item"},
	{Code: "E", Category: CategoryAdjustmentType, CodeSet: "LEDES", Label: "Expense Line Item"},
	{Code: "IF", Category: CategoryAdjustmentType, CodeSet: "LEDES", Label: "Invoice-Level Fee Adjustment"},
	{Code: "IE", Category: CategoryAdjustmentType, CodeSet: "LEDES", Label: "Invoice-Level Expense Adjustment"},

	// Diagnostic Rules
	{Code: "ERR_LINE_MATH_MISMATCH", Category: CategoryDiagnosticRule, Label: "Line Item Math Mismatch", Description: "round(units_e4 * rate_e4) + adjustment_minor (+ tax on 98BI) != line_total_minor. Hard reject on all portals."},
	{Code: "ERR_LINE_TAX_MISMATCH", Category: CategoryDiagnosticRule, Label: "Line Item Tax Mismatch", Description: "round(line_net_minor * tax_rate_e6) != line_item_tax_total_minor. Hard reject on tax-enabled portals."},
	{Code: "ERR_HEADER_SUM_MISMATCH", Category: CategoryDiagnosticRule, Label: "Invoice Header Total Mismatch", Description: "sum(line_net_minor) + invoice_tax_minor != invoice_total_minor, INVOICE_NET_TOTAL/INVOICE_TAX_TOTAL mismatch, or repeated INVOICE_TOTAL differs across rows."},
	{Code: "ERR_UTBMS_TYPE_MISMATCH", Category: CategoryDiagnosticRule, Label: "UTBMS Fee/Expense Cross-Contamination", Description: "Fee ('F') line carries an E1xx expense code or lacks valid Task+Activity codes; or Expense ('E') line carries Task/Activity codes. Hard reject on Legal Tracker, CounselLink, TyMetrix 360."},
	{Code: "ERR_DATE_OUT_OF_PERIOD", Category: CategoryDiagnosticRule, Label: "Line Date Outside Billing Period", Description: "LINE_ITEM_DATE < BILLING_START_DATE, LINE_ITEM_DATE > BILLING_END_DATE, BILLING_START_DATE > BILLING_END_DATE, or BILLING_END_DATE > INVOICE_DATE."},
	{Code: "ERR_INVALID_DATE", Category: CategoryDiagnosticRule, Label: "Invalid Calendar Date", Description: "Date is not a valid YYYYMMDD calendar date (or ISO YYYY-MM-DD in LEDES XML)."},
	{Code: "ERR_MISSING_REQUIRED_FIELD", Category: CategoryDiagnosticRule, Label: "Missing Mandatory LEDES Field", Description: "Required header or line column (INVOICE_DATE, CLIENT_ID, LAW_FIRM_ID, LAW_FIRM_MATTER_ID, INVOICE_TOTAL, LINE_ITEM_TOTAL, or F/E UNITS/UNIT_COST, F TIMEKEEPER_ID/CLASSIFICATION) is blank."},
	{Code: "ERR_INVALID_LINE_NUMBER", Category: CategoryDiagnosticRule, Label: "Invalid Line Item Number", Description: "LINE_ITEM_NUMBER is missing, non-numeric, or <= 0."},
	{Code: "ERR_DUPLICATE_LINE_NUMBER", Category: CategoryDiagnosticRule, Label: "Duplicate Line Item Number", Description: "LINE_ITEM_NUMBER is repeated within the same INVOICE_NUMBER."},
	{Code: "ERR_DECIMAL_OVERFLOW", Category: CategoryDiagnosticRule, Label: "Numeric Overflow", Description: "Computed line extension, tax, or invoice sum overflows int64 fixed-point range."},
	{Code: "ERR_MALFORMED_HEADER", Category: CategoryDiagnosticRule, Label: "Malformed LEDES Column Header", Description: "Header row version, delimiter, column count, or canonical column names/order are invalid."},
	{Code: "ERR_IF_IE_MISSING_ZERO_UNITS", Category: CategoryDiagnosticRule, Label: "Invoice Adjustment Unit Convention Mismatch", Description: "Invoice-level adjustments (IF/IE) require 0 units on CounselLink (or 1 unit on Legal Tracker)."},
	{Code: "ERR_NON_ASCII_ENCODING", Category: CategoryDiagnosticRule, Label: "Non-ASCII / Windows-1252 Mojibake", Description: "High-byte smart punctuation (0x91-0x97) or UTF-8 characters present in ASCII 1998B/98BI file."},
	{Code: "ERR_UNESCAPED_PIPE_IN_DESCRIPTION", Category: CategoryDiagnosticRule, Label: "Unescaped Pipe Inside Description", Description: "Stray '|' character inside LINE_ITEM_DESCRIPTION shifts trailing columns."},
	{Code: "ERR_XML_DTD_PROHIBITED", Category: CategoryDiagnosticRule, Label: "Prohibited XML DTD/Entity Declaration", Description: "<!DOCTYPE> and <!ENTITY> declarations are blocked at byte 0."},
	{Code: "WARN_DEPRECATED_COLUMN", Category: CategoryDiagnosticRule, Label: "Deprecated Column Name", Description: "Legacy MATTER_TAX_ID in LEDES 98BI V2 column 52 instead of official INVOICE_TAX_CURRENCY."},
	{Code: "WARN_HEADER_COL_COUNT", Category: CategoryDiagnosticRule, Label: "Non-Extended Header Column Count", Description: "Legacy 50-column LEDES98BI[] or 51-column LEDES98BI V2[] header."},
	{Code: "WARN_EXPENSE_TIMEKEEPER", Category: CategoryDiagnosticRule, Label: "Expense Line Carries Timekeeper Metadata", Description: "Expense ('E') line carries TIMEKEEPER_ID or TIMEKEEPER_CLASSIFICATION."},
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
