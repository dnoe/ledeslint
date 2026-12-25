package main

import "testing"

func TestResolveNewPortalProfiles(t *testing.T) {
	cases := []struct {
		raw          string
		wantID       string
		wantZeroUnit bool
		wantOneUnit  bool
		wantStrictDt bool
	}{
		{"simplelegal", "simplelegal", true, false, true},
		{"sl", "simplelegal", true, false, true},
		{"onit", "onit", false, true, true},
		{"collaborati", "collaborati", false, true, true},
		{"mitratech", "collaborati", false, true, true},
		{"legalx", "legalx", true, false, false},
		{"bottomline", "legalx", true, false, false},
	}
	for _, tc := range cases {
		p, err := resolveCheckProfile(tc.raw)
		if err != nil {
			t.Fatalf("resolveCheckProfile(%q): %v", tc.raw, err)
		}
		if p.ID != tc.wantID || p.RequireIFIEZeroUnits != tc.wantZeroUnit || p.RequireIFIEOneUnit != tc.wantOneUnit || p.StrictDatePeriod != tc.wantStrictDt {
			t.Fatalf("resolveCheckProfile(%q) = %+v", tc.raw, p)
		}
	}
}
