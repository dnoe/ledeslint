package utbms

import "testing"

func TestLookupAndValidateLineCodes(t *testing.T) {
	for _, code := range []string{
		"L310", "C100", "P210", "B110", "IP300", "PA210", "PA790", "TR110", "TR799", "TM500",
		"A103", "E112", "PT", "PARTNR", "ASSOC", "SRCOUN", "OFCOUN", "PARALG", "LEGASS", "LAWCLK", "STAFF", "OTHER", "LC", "SA", "SP", "IF",
	} {
		if _, ok := Lookup(code); !ok {
			t.Fatalf("expected UTBMS code %s in dictionary", code)
		}
	}

	if issues := ValidateLineCodes("F", "PA210", "A103", "", "PARTNR", true); len(issues) != 0 {
		t.Fatalf("expected 0 issues for valid PA210/PARTNR fee line, got %+v", issues)
	}

	// Cross-contamination: Fee carrying E101
	issues := ValidateLineCodes("F", "L310", "A103", "E101", "PT", true)
	if len(issues) == 0 || issues[0].Code != "ERR_UTBMS_TYPE_MISMATCH" {
		t.Fatalf("expected ERR_UTBMS_TYPE_MISMATCH for fee+expense code, got %+v", issues)
	}

	// Cross-contamination: Expense carrying L310
	issues2 := ValidateLineCodes("E", "L310", "", "E101", "", true)
	if len(issues2) == 0 || issues2[0].Code != "ERR_UTBMS_TYPE_MISMATCH" {
		t.Fatalf("expected ERR_UTBMS_TYPE_MISMATCH for expense+task code, got %+v", issues2)
	}

	// IF/IE code validation and E timekeeper warning
	if badIF := ValidateLineCodes("IF", "BADCODE", "", "", "", true); len(badIF) == 0 || badIF[0].Code != "ERR_UTBMS_TYPE_MISMATCH" {
		t.Fatalf("expected ERR_UTBMS_TYPE_MISMATCH for invalid IF task code, got %+v", badIF)
	}
	if badIE := ValidateLineCodes("IE", "", "", "E999", "", true); len(badIE) == 0 || badIE[0].Code != "ERR_UTBMS_TYPE_MISMATCH" {
		t.Fatalf("expected ERR_UTBMS_TYPE_MISMATCH for invalid IE expense code, got %+v", badIE)
	}
	warnE := ValidateLineCodesWithTimekeeper("E", "", "", "E112", "TK-1", "PT", true)
	if len(warnE) != 2 || warnE[0].Severity != "warning" || warnE[0].Code != "WARN_EXPENSE_TIMEKEEPER" {
		t.Fatalf("expected 2 WARN_EXPENSE_TIMEKEEPER warnings on E row with TK, got %+v", warnE)
	}

	// e-Discovery L600-L699 & catch-all task codes
	for _, code := range []string{"L600", "L610", "L620", "L630", "L640", "L650", "L660", "L670", "L680", "L690", "L699", "P290", "B290", "B390", "B490"} {
		if !IsTaskCode(code) {
			t.Fatalf("expected %s to be recognized as a valid UTBMS task code", code)
		}
	}
	if issues := ValidateLineCodes("F", "L650", "A104", "", "PT", true); len(issues) != 0 {
		t.Fatalf("expected e-Discovery L650 fee line to pass, got %+v", issues)
	}

	// E1xx in LINE_ITEM_TASK_CODE must emit a single ERR_UTBMS_TYPE_MISMATCH (no duplicate diagnostic).
	eInTask := ValidateLineCodes("F", "E101", "A103", "", "PT", true)
	if len(eInTask) != 1 || eInTask[0].Field != "LINE_ITEM_TASK_CODE" {
		t.Fatalf("expected single ERR_UTBMS_TYPE_MISMATCH for E101 in task code, got %+v", eInTask)
	}

	// IE with non-empty activity code and empty task code must report Field: LINE_ITEM_ACTIVITY_CODE.
	ieAct := ValidateLineCodes("IE", "", "A103", "E101", "", true)
	if len(ieAct) != 1 || ieAct[0].Field != "LINE_ITEM_ACTIVITY_CODE" {
		t.Fatalf("expected Field LINE_ITEM_ACTIVITY_CODE on IE activity error, got %+v", ieAct)
	}
}
