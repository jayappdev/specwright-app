package textutil

import "testing"

func TestWords(t *testing.T) {
	for in, want := range map[string]string{
		"account-restriction-categories": "Account restriction categories",
		"total_value":                    "Total value",
		"orders":                         "Orders",
		"Open tickets":                   "Open tickets",
		"open tickets by region":         "Open tickets by region",
		"  report.v2 ":                   "Report v2",
		"":                               "",
	} {
		if got := Words(in); got != want {
			t.Errorf("Words(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLowerFirst(t *testing.T) {
	for in, want := range map[string]string{
		"Open tickets": "open tickets",
		"SLA breaches": "SLA breaches",
		"A":            "a",
		"":             "",
	} {
		if got := LowerFirst(in); got != want {
			t.Errorf("LowerFirst(%q) = %q, want %q", in, got, want)
		}
	}
}
