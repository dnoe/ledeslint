package utbms

import "testing"

func FuzzUTBMS(f *testing.F) {
	f.Add("F", "L310", "A103", "", "TK-1", "PT", true)
	f.Add("E", "", "", "E112", "", "", false)
	f.Add("IF", "PA210", "", "", "TK2", "PARTNR", true)
	f.Add("IE", "L100", "A101", "E999", " ", "OC", false)
	f.Add("", "", "", "", "", "", true)

	f.Fuzz(func(t *testing.T, adj, task, act, exp, tkID, tkClass string, reqTA bool) {
		if len(adj) > 32 || len(task) > 64 || len(act) > 64 || len(exp) > 64 || len(tkID) > 64 || len(tkClass) > 64 {
			return
		}

		for _, code := range []string{task, act, exp, tkClass} {
			e, ok := Lookup(code)
			if IsTaskCode(code) != (ok && e.Category == CategoryTask) {
				t.Fatalf("IsTaskCode inconsistency for %q: ok=%v cat=%q", code, ok, e.Category)
			}
			if IsActivityCode(code) != (ok && e.Category == CategoryActivity) {
				t.Fatalf("IsActivityCode inconsistency for %q: ok=%v cat=%q", code, ok, e.Category)
			}
			if IsExpenseCode(code) != (ok && e.Category == CategoryExpense) {
				t.Fatalf("IsExpenseCode inconsistency for %q: ok=%v cat=%q", code, ok, e.Category)
			}
			if IsTimekeeperClass(code) != (ok && e.Category == CategoryTimekeeperClass) {
				t.Fatalf("IsTimekeeperClass inconsistency for %q: ok=%v cat=%q", code, ok, e.Category)
			}
			r1, ok1 := Explain(code)
			r2, ok2 := Explain(code)
			if ok1 != ok2 || (ok1 && len(r1.Matches) != len(r2.Matches)) {
				t.Fatalf("Explain non-deterministic for %q", code)
			}
		}

		i1 := ValidateLineCodes(adj, task, act, exp, tkClass, reqTA)
		i2 := ValidateLineCodes(adj, task, act, exp, tkClass, reqTA)
		if len(i1) != len(i2) {
			t.Fatalf("ValidateLineCodes non-deterministic len: %d vs %d", len(i1), len(i2))
		}
		w1 := ValidateLineCodesWithTimekeeper(adj, task, act, exp, tkID, tkClass, reqTA)
		w2 := ValidateLineCodesWithTimekeeper(adj, task, act, exp, tkID, tkClass, reqTA)
		if len(w1) != len(w2) {
			t.Fatalf("ValidateLineCodesWithTimekeeper non-deterministic len: %d vs %d", len(w1), len(w2))
		}
	})
}
