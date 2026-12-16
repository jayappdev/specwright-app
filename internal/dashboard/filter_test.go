package dashboard

import (
	"strings"
	"testing"
	"time"
)

func TestNarrow(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	r := &Record{Format: "rows", Columns: []string{"team", "age", "opened", "mine", "stars"}, Rows: []map[string]any{
		{"team": "Payments", "age": 3.0, "opened": "2026-12-15", "mine": true, "stars": 4.0},
		{"team": "Search", "age": 30.0, "opened": "2026-11-01", "mine": false, "stars": 2.0},
		{"team": "Mobile", "age": 12.0, "opened": "2026-12-10T09:00:00Z", "mine": "yes", "stars": 5.0},
	}}
	f64 := func(x float64) *float64 { return &x }
	yes := true
	cases := []struct {
		f    Filter
		v    FilterValue
		want string
	}{
		{Filter{ID: "a", Column: "team", Kind: "one"}, FilterValue{One: "search"}, "Search"},
		{Filter{ID: "a", Column: "team", Kind: "many"}, FilterValue{Many: []string{"Payments", "Mobile"}}, "Payments,Mobile"},
		{Filter{ID: "a", Column: "team", Kind: "text"}, FilterValue{One: "ob"}, "Mobile"},
		{Filter{ID: "a", Column: "age", Kind: "number"}, FilterValue{Lo: f64(10), Hi: f64(20)}, "Mobile"},
		{Filter{ID: "a", Column: "stars", Kind: "rating"}, FilterValue{Lo: f64(4)}, "Payments,Mobile"},
		{Filter{ID: "a", Column: "mine", Kind: "bool"}, FilterValue{On: &yes}, "Payments,Mobile"},
		{Filter{ID: "a", Column: "opened", Kind: "date"}, FilterValue{Days: 7}, "Payments,Mobile"},
		{Filter{ID: "a", Column: "opened", Kind: "date"}, FilterValue{From: "2026-11-01", To: "2026-11-30"}, "Search"},
		{Filter{ID: "a", Column: "nope", Kind: "one"}, FilterValue{One: "x"}, "Payments,Search,Mobile"},
		{Filter{ID: "a", Column: "team", Kind: "one"}, FilterValue{}, "Payments,Search,Mobile"},
	}
	for _, c := range cases {
		got := Scope{Values: map[string]FilterValue{"a": c.v}}.Narrow([]Filter{c.f}, false, r, now)
		var teams []string
		for _, row := range got.Rows {
			teams = append(teams, Format(row["team"]))
		}
		if strings.Join(teams, ",") != c.want {
			t.Errorf("%s %+v: got %v, want %s", c.f.Kind, c.v, teams, c.want)
		}
	}
	// the selection narrows only tiles that follow it; a page's values all
	s := Scope{Select: map[string]string{"team": "Search"}, Match: map[string]string{"mine": "Yes"}}
	if n := len(s.Narrow(nil, false, r, now).Rows); n != 2 {
		t.Errorf("match only: %d rows", n)
	}
	if n := len(s.Narrow(nil, true, r, now).Rows); n != 0 {
		t.Errorf("match and selection: %d rows", n)
	}
	if got := (Scope{}).Narrow(nil, true, r, now); got != r {
		t.Error("nothing to narrow keeps the record")
	}
}

func TestFilterChoicesAndChecks(t *testing.T) {
	recs := []*Record{{Format: "rows", Columns: []string{"region", "country", "n"}, Rows: []map[string]any{
		{"region": "EU", "country": "France", "n": 2.0},
		{"region": "EU", "country": "Austria", "n": 10.0},
		{"region": "US", "country": "Canada", "n": 1.0},
	}}}
	fs := []Filter{
		{ID: "region", Column: "region", Kind: "one"},
		{ID: "country", Column: "country", Kind: "one", DependsOn: "region"},
		{ID: "n", Column: "n", Kind: "number"},
		{ID: "team", Kind: "one", Inputs: []FilterInput{{Flow: "f", Input: "team"}}},
	}
	s := Scope{Values: map[string]FilterValue{"region": {One: "EU"}}}
	got := Choices(fs, s, recs, func(f, in string) []string { return []string{"A", "B"} }, time.Now())
	if strings.Join(got[1].Choices, ",") != "Austria,France" || got[0].Control != "segmented" {
		t.Errorf("depends on: %+v", got[1])
	}
	if *got[2].Min != 1 || *got[2].Max != 10 || got[2].Control != "range" {
		t.Errorf("number ends: %+v", got[2])
	}
	if strings.Join(got[3].Choices, ",") != "A,B" {
		t.Errorf("an input's own choices: %+v", got[3])
	}
	if w := s.Wants(fs, "f"); len(w) != 0 {
		t.Errorf("no value for team: %v", w)
	}
	s.Values["team"] = FilterValue{One: "Mobile"}
	if w := s.Wants(fs, "f"); w["team"] != "Mobile" || WantsText(fs, "f", w) != "team = Mobile" {
		t.Errorf("wants: %v", w)
	}

	d := &Dashboard{ID: "x", Name: "X", Pages: []Page{{ID: "p1", Title: "P", Hidden: true}},
		Filters: []Filter{{ID: "Bad", Kind: "one", Column: "c"}, {ID: "ok", Kind: "many", Control: "slider", Column: "c"}, {ID: "free", Kind: "one"}},
	}
	d.Pages[0].Tiles = []Tile{{ID: "t1", Type: "table", Click: &Click{Do: "link", URL: "file:///etc/passwd"}}, {ID: "t2", Type: "table", Click: &Click{Do: "page", Page: "p9"}}}
	all := strings.Join(Check(d), "\n")
	for _, want := range []string{"needs an id", "cannot be shown as \"slider\"", "narrows no column", "At least one page", "\"file\" links", "one of the dashboard's pages"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
}
