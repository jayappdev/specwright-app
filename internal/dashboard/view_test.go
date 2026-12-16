package dashboard

import "testing"

// Titles made from a dataset's id read as words; a person's own title
// is left as written.
func TestShownTitle(t *testing.T) {
	for in, want := range map[string]string{
		"account-restriction-total":             "Account restriction total",
		"account-restriction-categories (rows)": "Number of account restriction categories",
		"Open tickets":                          "Open tickets",
		"Open tickets (rows)":                   "Open tickets (rows)",
		"orders":                                "orders",
		"SLA_breaches":                          "SLA_breaches",
		"":                                      "",
	} {
		if got := ShownTitle(in); got != want {
			t.Errorf("ShownTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

// A step named only by its id is named in words in a tile's note.
func TestNoteNamesTheStepInWords(t *testing.T) {
	v := Resolve(Tile{ID: "t1", Type: "stat", Title: "Total", Data: &Binding{Flow: "f", Dataset: "d"}},
		Inputs{Flow: FlowInfo{ID: "f", Name: "Risk check", Exists: true}, Attempt: &Attempt{Run: "r1", Status: "skipped", StepTitle: "category_rows"}})
	if want := "No data yet: the last run of Risk check did not reach Category rows."; v.Note != want {
		t.Fatalf("note %q, want %q", v.Note, want)
	}
}
