package utbms

import "testing"

func TestLookupAndValidateLineCodes(t *testing.T) {
	for _, code := range []string{"L310", "C100", "P210", "B110", "IP300", "A103", "E112", "PT", "IF"} {
		if _, ok := Lookup(code); !ok {
			t.Fatalf("expected UTBMS code %s in dictionary", code)
		}
	}

	if issues := ValidateLineCodes("F", "L310", "A103", "", "PT", true); len(issues) != 0 {
		t.Fatalf("expected 0 issues for valid fee line, got %+v", issues)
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
}
