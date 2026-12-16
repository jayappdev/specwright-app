package dashboard

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Filter is one control in a dashboard's filter bar. It narrows the rows
// of tiles whose dataset has its Column, passes its value to flow inputs
// (Run again uses it, and tiles read the dataset kept for that value), or
// both.
type Filter struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Column: the column it narrows by ("" narrows nothing)
	Column string `json:"column,omitempty"`
	// Kind: one | many | text | date | number | bool | rating (FilterKinds)
	Kind string `json:"kind"`
	// Control: how it is shown (FilterControls); "" lets the app pick one
	// from the kind and the number of choices
	Control string `json:"control,omitempty"`
	// Choices: a typed list; empty: the column's values (or the flow
	// input's own choices)
	Choices []string `json:"choices,omitempty"`
	// DependsOn: another filter whose value narrows this one's choices
	// (Region → Country)
	DependsOn string `json:"dependsOn,omitempty"`
	// Min, Max, Step: a number's ends (empty: the column's)
	Min  *float64 `json:"min,omitempty"`
	Max  *float64 `json:"max,omitempty"`
	Step float64  `json:"step,omitempty"`
	// Op: a slider's or stepper's sense: atleast (the default) | atmost
	Op string `json:"op,omitempty"`
	// Default: its value when you have not picked one
	Default *FilterValue `json:"default,omitempty"`
	// Inputs: the flow inputs it fills
	Inputs []FilterInput `json:"inputs,omitempty"`
}

// FilterInput is a flow input a filter fills.
type FilterInput struct {
	Flow  string `json:"flow"`
	Input string `json:"input"`
}

// FilterValue is what a filter is set to. Which fields count depends on
// the filter's kind; an empty value narrows nothing.
type FilterValue struct {
	One  string   `json:"one,omitempty"`  // one, text
	Many []string `json:"many,omitempty"` // many
	Lo   *float64 `json:"lo,omitempty"`   // number, rating (at least)
	Hi   *float64 `json:"hi,omitempty"`   // number (at most)
	// a date range: the last Days days, or From–To (YYYY-MM-DD, both ends
	// counted)
	Days int    `json:"days,omitempty"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	On   *bool  `json:"on,omitempty"` // bool
}

// Empty says whether the value narrows nothing.
func (v FilterValue) Empty() bool {
	return strings.TrimSpace(v.One) == "" && len(v.Many) == 0 && v.Lo == nil && v.Hi == nil &&
		v.Days == 0 && v.From == "" && v.To == "" && v.On == nil
}

// Scope is what a dashboard is narrowed to: the filters' values, the
// page's selection (for tiles that follow it) and the values a drill-down
// opened the page with (for every tile on it).
type Scope struct {
	Values map[string]FilterValue `json:"values,omitempty"` // by filter id
	Select map[string]string      `json:"select,omitempty"` // column → value
	Match  map[string]string      `json:"match,omitempty"`  // column → value
}

// Filter kinds and controls, and the most filters a dashboard has.
var (
	FilterKinds    = []string{"one", "many", "text", "date", "number", "bool", "rating"}
	FilterControls = []string{"dropdown", "radio", "segmented", "chips", "checks", "slider", "range", "dates", "stepper", "search", "switch", "rating"}
	controlKinds   = map[string][]string{
		"dropdown": {"one"}, "radio": {"one"}, "segmented": {"one"},
		"chips": {"many"}, "checks": {"many"},
		"slider": {"number"}, "range": {"number"}, "stepper": {"number"},
		"dates":  {"date"},
		"search": {"text", "one"},
		"switch": {"bool"},
		"rating": {"rating"},
	}
	filterIDRE = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	maxFilters = 12
)

// checkFilters says what is wrong with a dashboard's filters.
func checkFilters(d *Dashboard) []string {
	var out []string
	if len(d.Filters) > maxFilters {
		out = append(out, fmt.Sprintf("A dashboard has at most %d filters.", maxFilters))
	}
	ids := map[string]bool{}
	for _, f := range d.Filters {
		name := textOr(f.Label, f.ID)
		switch {
		case !filterIDRE.MatchString(f.ID):
			out = append(out, fmt.Sprintf("The filter %q needs an id of small letters and digits.", name))
		case ids[f.ID]:
			out = append(out, fmt.Sprintf("Two filters have the id %q.", f.ID))
		}
		ids[f.ID] = true
		if !slices.Contains(FilterKinds, f.Kind) {
			out = append(out, fmt.Sprintf("The filter %q: %q is not a kind of filter.", name, f.Kind))
		}
		if f.Control != "" && !slices.Contains(controlKinds[f.Control], f.Kind) {
			out = append(out, fmt.Sprintf("The filter %q: a %s cannot be shown as %q.", name, f.Kind, f.Control))
		}
		if f.Op != "" && f.Op != "atleast" && f.Op != "atmost" {
			out = append(out, fmt.Sprintf("The filter %q: %q is not at least or at most.", name, f.Op))
		}
		if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
			out = append(out, fmt.Sprintf("The filter %q: its lowest is above its highest.", name))
		}
		if f.Column == "" && len(f.Inputs) == 0 {
			out = append(out, fmt.Sprintf("The filter %q narrows no column and fills no flow input.", name))
		}
		for _, in := range f.Inputs {
			if in.Flow == "" || in.Input == "" {
				out = append(out, fmt.Sprintf("The filter %q: each flow input needs a flow and an input.", name))
			}
		}
	}
	for _, f := range d.Filters {
		if f.DependsOn != "" && (!ids[f.DependsOn] || f.DependsOn == f.ID) {
			out = append(out, fmt.Sprintf("The filter %q depends on a filter that is not there.", textOr(f.Label, f.ID)))
		}
	}
	return out
}

// SuggestControl is the control the app picks for a filter: by its kind,
// and for one choice by how many choices it has.
func SuggestControl(kind string, choices int) string {
	switch kind {
	case "one":
		switch {
		case choices > 0 && choices <= 5:
			return "segmented"
		case choices > 30:
			return "search"
		}
		return "dropdown"
	case "many":
		if choices > 0 && choices <= 8 {
			return "chips"
		}
		return "checks"
	case "text":
		return "search"
	case "date":
		return "dates"
	case "number":
		return "range"
	case "bool":
		return "switch"
	case "rating":
		return "rating"
	}
	return "dropdown"
}

// value is the filter's value in the scope, or its default.
func (s Scope) value(f Filter) FilterValue {
	if v, ok := s.Values[f.ID]; ok {
		return v
	}
	if f.Default != nil {
		return *f.Default
	}
	return FilterValue{}
}

// Narrow keeps the rows of r that the scope lets through: each filter on
// a column the dataset has, the page's values, and (for a tile that
// follows it) the selection. It returns r itself when nothing narrows.
func (s Scope) Narrow(filters []Filter, follow bool, r *Record, now time.Time) *Record {
	if r == nil || r.Format != "rows" {
		return r
	}
	type test func(row map[string]any) bool
	var tests []test
	has := func(c string) bool { return c != "" && slices.Contains(r.Columns, c) }
	for _, f := range filters {
		v := s.value(f)
		if v.Empty() || !has(f.Column) {
			continue
		}
		if t := rowTest(f, v, now); t != nil {
			tests = append(tests, t)
		}
	}
	exact := func(m map[string]string) {
		for c, want := range m {
			if has(c) {
				c, want := c, want
				tests = append(tests, func(row map[string]any) bool { return strings.EqualFold(Format(row[c]), want) })
			}
		}
	}
	exact(s.Match)
	if follow {
		exact(s.Select)
	}
	if len(tests) == 0 {
		return r
	}
	out := *r
	out.Rows = make([]map[string]any, 0, len(r.Rows))
	for _, row := range r.Rows {
		ok := true
		for _, t := range tests {
			if !t(row) {
				ok = false
				break
			}
		}
		if ok {
			out.Rows = append(out.Rows, row)
		}
	}
	return &out
}

// rowTest is a filter's test of one row.
func rowTest(f Filter, v FilterValue, now time.Time) func(map[string]any) bool {
	c := f.Column
	switch f.Kind {
	case "one":
		return func(row map[string]any) bool { return strings.EqualFold(Format(row[c]), strings.TrimSpace(v.One)) }
	case "text":
		w := strings.ToLower(strings.TrimSpace(v.One))
		return func(row map[string]any) bool { return strings.Contains(strings.ToLower(Format(row[c])), w) }
	case "many":
		return func(row map[string]any) bool {
			s := Format(row[c])
			return slices.ContainsFunc(v.Many, func(x string) bool { return strings.EqualFold(x, s) })
		}
	case "number", "rating":
		lo, hi := v.Lo, v.Hi
		return func(row map[string]any) bool {
			n, ok := Num(row[c])
			if !ok {
				return false
			}
			return (lo == nil || n >= *lo) && (hi == nil || n <= *hi)
		}
	case "bool":
		on := *v.On
		return func(row map[string]any) bool { return truth(row[c]) == on }
	case "date":
		var from, to time.Time
		if v.Days > 0 {
			y, m, d := now.Date()
			from = time.Date(y, m, d, 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(v.Days - 1))
		}
		if t, ok := ParseDate(v.From); ok {
			from = t
		}
		if t, ok := ParseDate(v.To); ok {
			to = t.AddDate(0, 0, 1) // the whole last day
		}
		return func(row map[string]any) bool {
			t, ok := ParseDate(Format(row[c]))
			if !ok {
				return false
			}
			return (from.IsZero() || !t.Before(from)) && (to.IsZero() || t.Before(to))
		}
	}
	return nil
}

// ParseDate reads a date or a time as a dataset gives it.
func ParseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Wants is the flow inputs the scope fills for one flow: {input: value},
// from filters with one value (a list has no single value to pass).
func (s Scope) Wants(filters []Filter, flowID string) map[string]string {
	out := map[string]string{}
	for _, f := range filters {
		v := s.value(f)
		if v.Empty() {
			continue
		}
		val, ok := v.Input(f.Kind)
		if !ok {
			continue
		}
		for _, in := range f.Inputs {
			if in.Flow == flowID {
				out[in.Input] = val
			}
		}
	}
	return out
}

// Input is the value as a flow input's text, when it has one.
func (v FilterValue) Input(kind string) (string, bool) {
	switch kind {
	case "one", "text":
		return strings.TrimSpace(v.One), strings.TrimSpace(v.One) != ""
	case "many":
		return strings.Join(v.Many, ","), len(v.Many) > 0
	case "number", "rating":
		if v.Lo != nil {
			return Format(*v.Lo), true
		}
		if v.Hi != nil {
			return Format(*v.Hi), true
		}
	case "bool":
		if v.On != nil {
			return fmt.Sprint(*v.On), true
		}
	case "date":
		switch {
		case v.Days > 0:
			return fmt.Sprintf("%d", v.Days), true
		case v.From != "":
			return v.From, true
		}
	}
	return "", false
}

// Variant keeps the results whose run had the wanted inputs (all of them).
func Variant(hist []Record, want map[string]string) []Record {
	if len(want) == 0 {
		return hist
	}
	var out []Record
	for _, r := range hist {
		ok := true
		for k, v := range want {
			if !strings.EqualFold(strings.TrimSpace(r.Inputs[k]), v) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, r)
		}
	}
	return out
}

// WantsText says the wanted inputs in words: "Team = Search".
func WantsText(filters []Filter, flowID string, want map[string]string) string {
	var parts []string
	for _, f := range filters {
		for _, in := range f.Inputs {
			if in.Flow == flowID {
				if v, ok := want[in.Input]; ok {
					parts = append(parts, textOr(f.Label, in.Input)+" = "+v)
				}
			}
		}
	}
	sort.Strings(parts)
	return strings.Join(slices.Compact(parts), ", ")
}

// FilterView is a filter's choices and ends as the data has them now.
type FilterView struct {
	ID      string   `json:"id"`
	Control string   `json:"control"`
	Choices []string `json:"choices,omitempty"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
}

// maxChoices is the most choices a filter lists.
const maxChoices = 500

// Choices works out each filter's choices from the dashboard's newest
// rows (narrowed by the filter it depends on), its typed list, or the
// choices of a flow input it fills (inputChoices).
func Choices(filters []Filter, s Scope, recs []*Record, inputChoices func(flowID, input string) []string, now time.Time) []FilterView {
	out := make([]FilterView, 0, len(filters))
	byID := map[string]Filter{}
	for _, f := range filters {
		byID[f.ID] = f
	}
	for _, f := range filters {
		fv := FilterView{ID: f.ID, Min: f.Min, Max: f.Max}
		seen := map[string]bool{}
		lo, hi := math.Inf(1), math.Inf(-1)
		var parent []Filter
		if p, ok := byID[f.DependsOn]; ok {
			parent = []Filter{p}
		}
		for _, r := range recs {
			if r == nil || r.Format != "rows" || f.Column == "" || !slices.Contains(r.Columns, f.Column) {
				continue
			}
			r = Scope{Values: s.Values}.Narrow(parent, false, r, now)
			for _, row := range r.Rows {
				if n, ok := Num(row[f.Column]); ok {
					lo, hi = math.Min(lo, n), math.Max(hi, n)
				}
				if x := Format(row[f.Column]); x != "" && !seen[x] && len(seen) < maxChoices {
					seen[x] = true
					fv.Choices = append(fv.Choices, x)
				}
			}
		}
		if len(f.Choices) > 0 {
			fv.Choices = f.Choices
		} else if len(fv.Choices) == 0 && inputChoices != nil {
			for _, in := range f.Inputs {
				if c := inputChoices(in.Flow, in.Input); len(c) > 0 {
					fv.Choices = c
					break
				}
			}
		} else {
			sortChoices(fv.Choices)
		}
		if f.Kind == "number" && !math.IsInf(lo, 1) {
			if fv.Min == nil {
				fv.Min = &lo
			}
			if fv.Max == nil {
				fv.Max = &hi
			}
		}
		fv.Control = f.Control
		if fv.Control == "" {
			fv.Control = SuggestControl(f.Kind, len(fv.Choices))
		}
		out = append(out, fv)
	}
	return out
}

// sortChoices puts numbers in number order and words in word order.
func sortChoices(xs []string) {
	sort.SliceStable(xs, func(i, j int) bool {
		a, aok := Num(xs[i])
		b, bok := Num(xs[j])
		if aok && bok {
			return a < b
		}
		return strings.ToLower(xs[i]) < strings.ToLower(xs[j])
	})
}
