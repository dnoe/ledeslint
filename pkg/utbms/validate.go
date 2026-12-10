package utbms

import (
	"fmt"
	"strings"
)

// CodeIssue describes a UTBMS structural or cross-contamination error.
type CodeIssue struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

// IsTaskCode returns true if code is a known UTBMS task code (L/C/P/B/IP/PA/TM).
func IsTaskCode(code string) bool {
	e, ok := Lookup(code)
	return ok && e.Category == CategoryTask
}

// IsActivityCode returns true if code is a known UTBMS activity code (A101-A111).
func IsActivityCode(code string) bool {
	e, ok := Lookup(code)
	return ok && e.Category == CategoryActivity
}

// IsExpenseCode returns true if code is a known UTBMS expense code (E101-E124).
func IsExpenseCode(code string) bool {
	e, ok := Lookup(code)
	return ok && e.Category == CategoryExpense
}

// IsTimekeeperClass returns true if code is one of PT, AS, OC, PL, LA, OT.
func IsTimekeeperClass(code string) bool {
	e, ok := Lookup(code)
	return ok && e.Category == CategoryTimekeeperClass
}

// ValidateLineCodes checks UTBMS task/activity/expense alignment for a line item.
func ValidateLineCodes(adjType, taskCode, activityCode, expenseCode, tkClass string, requireTaskActivity bool) []CodeIssue {
	adj := strings.ToUpper(strings.TrimSpace(adjType))
	task := strings.ToUpper(strings.TrimSpace(taskCode))
	act := strings.ToUpper(strings.TrimSpace(activityCode))
	exp := strings.ToUpper(strings.TrimSpace(expenseCode))
	tk := strings.ToUpper(strings.TrimSpace(tkClass))

	var issues []CodeIssue

	switch adj {
	case "F":
		if exp != "" {
			issues = append(issues, CodeIssue{
				Code:    "ERR_UTBMS_TYPE_MISMATCH",
				Field:   "LINE_ITEM_EXPENSE_CODE",
				Message: fmt.Sprintf("fee line ('F') must not carry expense code %q", exp),
			})
		}
		if task != "" && strings.HasPrefix(task, "E") {
			issues = append(issues, CodeIssue{
				Code:    "ERR_UTBMS_TYPE_MISMATCH",
				Field:   "LINE_ITEM_TASK_CODE",
				Message: fmt.Sprintf("fee line ('F') has expense code %q in LINE_ITEM_TASK_CODE", task),
			})
		}
		if requireTaskActivity {
			if task == "" {
				issues = append(issues, CodeIssue{
					Code:    "ERR_UTBMS_TYPE_MISMATCH",
					Field:   "LINE_ITEM_TASK_CODE",
					Message: "fee line ('F') missing required UTBMS task code (L/C/P/B/IP)",
				})
			} else if !IsTaskCode(task) {
				issues = append(issues, CodeIssue{
					Code:    "ERR_UTBMS_TYPE_MISMATCH",
					Field:   "LINE_ITEM_TASK_CODE",
					Message: fmt.Sprintf("unknown UTBMS task code %q on fee line", task),
				})
			}
			if act == "" {
				issues = append(issues, CodeIssue{
					Code:    "ERR_UTBMS_TYPE_MISMATCH",
					Field:   "LINE_ITEM_ACTIVITY_CODE",
					Message: "fee line ('F') missing required UTBMS activity code (A101-A111)",
				})
			} else if !IsActivityCode(act) {
				issues = append(issues, CodeIssue{
					Code:    "ERR_UTBMS_TYPE_MISMATCH",
					Field:   "LINE_ITEM_ACTIVITY_CODE",
					Message: fmt.Sprintf("unknown UTBMS activity code %q on fee line", act),
				})
			}
		} else {
			if task != "" && !IsTaskCode(task) {
				issues = append(issues, CodeIssue{
					Code:    "ERR_UTBMS_TYPE_MISMATCH",
					Field:   "LINE_ITEM_TASK_CODE",
					Message: fmt.Sprintf("invalid UTBMS task code %q on fee line", task),
				})
			}
			if act != "" && !IsActivityCode(act) {
				issues = append(issues, CodeIssue{
					Code:    "ERR_UTBMS_TYPE_MISMATCH",
					Field:   "LINE_ITEM_ACTIVITY_CODE",
					Message: fmt.Sprintf("invalid UTBMS activity code %q on fee line", act),
				})
			}
		}
		if tk != "" && !IsTimekeeperClass(tk) {
			issues = append(issues, CodeIssue{
				Code:    "ERR_UTBMS_TYPE_MISMATCH",
				Field:   "TIMEKEEPER_CLASSIFICATION",
				Message: fmt.Sprintf("invalid TIMEKEEPER_CLASSIFICATION %q (expected PT, AS, OC, PL, LA, or OT)", tk),
			})
		}

	case "E":
		if task != "" {
			issues = append(issues, CodeIssue{
				Code:    "ERR_UTBMS_TYPE_MISMATCH",
				Field:   "LINE_ITEM_TASK_CODE",
				Message: fmt.Sprintf("expense line ('E') must not carry task code %q", task),
			})
		}
		if act != "" {
			issues = append(issues, CodeIssue{
				Code:    "ERR_UTBMS_TYPE_MISMATCH",
				Field:   "LINE_ITEM_ACTIVITY_CODE",
				Message: fmt.Sprintf("expense line ('E') must not carry activity code %q", act),
			})
		}
		if exp == "" {
			if requireTaskActivity {
				issues = append(issues, CodeIssue{
					Code:    "ERR_UTBMS_TYPE_MISMATCH",
					Field:   "LINE_ITEM_EXPENSE_CODE",
					Message: "expense line ('E') missing required UTBMS expense code (E101-E124)",
				})
			}
		} else if !IsExpenseCode(exp) {
			issues = append(issues, CodeIssue{
				Code:    "ERR_UTBMS_TYPE_MISMATCH",
				Field:   "LINE_ITEM_EXPENSE_CODE",
				Message: fmt.Sprintf("unknown UTBMS expense code %q on expense line", exp),
			})
		}

	case "IF", "IE":
		// Invoice-level adjustments; task/expense optional, but cross-contamination still prohibited
		if adj == "IF" && exp != "" {
			issues = append(issues, CodeIssue{
				Code:    "ERR_UTBMS_TYPE_MISMATCH",
				Field:   "LINE_ITEM_EXPENSE_CODE",
				Message: fmt.Sprintf("invoice fee adjustment ('IF') must not carry expense code %q", exp),
			})
		}
		if adj == "IE" && (task != "" || act != "") {
			issues = append(issues, CodeIssue{
				Code:    "ERR_UTBMS_TYPE_MISMATCH",
				Field:   "LINE_ITEM_TASK_CODE",
				Message: "invoice expense adjustment ('IE') must not carry task or activity codes",
			})
		}

	default:
		issues = append(issues, CodeIssue{
			Code:    "ERR_UTBMS_TYPE_MISMATCH",
			Field:   "EXP/FEE/INV_ADJ_TYPE",
			Message: fmt.Sprintf("invalid EXP/FEE/INV_ADJ_TYPE %q (expected F, E, IF, or IE)", adj),
		})
	}

	return issues
}

// ExplainResult holds dictionary lookup details for CLI/MCP explain.
type ExplainResult struct {
	Query   string  `json:"query"`
	Matches []Entry `json:"matches"`
}

// Explain looks up exact codes or searches labels/descriptions.
func Explain(query string) (ExplainResult, bool) {
	q := strings.TrimSpace(query)
	if q == "" {
		return ExplainResult{}, false
	}
	if e, ok := Lookup(q); ok {
		return ExplainResult{Query: q, Matches: []Entry{e}}, true
	}
	upper := strings.ToUpper(q)
	var matches []Entry
	for _, e := range entries {
		if strings.Contains(strings.ToUpper(e.Code), upper) ||
			strings.Contains(strings.ToUpper(e.Label), upper) ||
			strings.Contains(strings.ToUpper(e.Description), upper) {
			matches = append(matches, e)
			if len(matches) >= 15 {
				break
			}
		}
	}
	if len(matches) == 0 {
		return ExplainResult{}, false
	}
	return ExplainResult{Query: q, Matches: matches}, true
}
