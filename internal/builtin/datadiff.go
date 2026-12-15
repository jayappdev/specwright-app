package builtin

// data_diff: the rows added, removed and changed between two datasets,
// matched by a key ("what changed since yesterday"). file_compare is for
// files as text; this compares records field by field.

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// DiffChange is one changed field of a row.
type DiffChange struct {
	Field  string `json:"field"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

// DiffRow is a changed row: its key and what changed.
type DiffRow struct {
	Key     any          `json:"key"`
	Changes []DiffChange `json:"changes"`
}

// DataDiff is what data_diff found.
type DataDiff struct {
	Key       []string  `json:"key,omitempty"`
	Before    int       `json:"before"`
	After     int       `json:"after"`
	Added     []any     `json:"added"`
	Removed   []any     `json:"removed"`
	Changed   []DiffRow `json:"changed"`
	Unchanged int       `json:"unchanged"`
	// Counts when the lists were cut at max_rows.
	AddedCount   int      `json:"addedCount"`
	RemovedCount int      `json:"removedCount"`
	ChangedCount int      `json:"changedCount"`
	Notes        []string `json:"notes,omitempty"`
}

func dataDiff(_ context.Context, b *Box, a args) (string, error) {
	before, err := diffSide(b, a, "before")
	if err != nil {
		return "", err
	}
	after, err := diffSide(b, a, "after")
	if err != nil {
		return "", err
	}
	key := a.strs("key")
	if k := a.str("key"); len(key) == 0 && k != "" {
		for _, f := range strings.Split(k, ",") {
			if f = strings.TrimSpace(f); f != "" {
				key = append(key, f)
			}
		}
	}
	ignore := map[string]bool{}
	for _, f := range a.strs("ignore") {
		ignore[f] = true
	}
	only := a.strs("fields")
	opts := diffOpts{ignore: ignore, only: only, loose: !a.flag("exact")}
	max := a.num("max_rows", 100, 1, 10000)

	d := DataDiff{Key: key, Before: len(before), After: len(after), Added: []any{}, Removed: []any{}, Changed: []DiffRow{}}
	if len(key) == 0 {
		diffWhole(&d, before, after, opts)
	} else if err := diffByKey(&d, before, after, key, opts); err != nil {
		return "", err
	}
	d.AddedCount, d.RemovedCount, d.ChangedCount = len(d.Added), len(d.Removed), len(d.Changed)
	if len(d.Added) > max {
		d.Added = d.Added[:max]
	}
	if len(d.Removed) > max {
		d.Removed = d.Removed[:max]
	}
	if len(d.Changed) > max {
		d.Changed = d.Changed[:max]
	}
	if strings.EqualFold(a.str("format"), "json") {
		return toJSON(d), nil
	}
	return diffText(d), nil
}

// diffSide reads one dataset: inline (a list, or JSON as text) or a .json,
// .jsonl or .csv file; rows_path picks the list inside an object.
func diffSide(b *Box, a args, side string) ([]any, error) {
	var v any
	if p := a.str(side + "_path"); p != "" {
		if a[side] != nil {
			return nil, fmt.Errorf("give %s or %s_path, not both", side, side)
		}
		abs, rel, err := b.resolve(p)
		if err != nil {
			return nil, err
		}
		raw, err := readCapped(abs, rel, tplMaxData)
		if err != nil {
			return nil, err
		}
		if v, err = parseDataFile(rel, raw); err != nil {
			return nil, err
		}
		if ext := strings.ToLower(filepath.Ext(rel)); ext == ".csv" || ext == ".tsv" {
			v = numbersInRows(v)
		}
	} else {
		switch x := a[side].(type) {
		case nil:
			return nil, fmt.Errorf("give %s (a list of rows, or JSON as text) or %s_path (a .json, .jsonl or .csv file)", side, side)
		case string:
			if err := json.Unmarshal([]byte(x), &v); err != nil {
				return nil, fmt.Errorf("%s is not JSON: %v", side, err)
			}
		default:
			v = normJSON(x)
		}
	}
	// rows_path finds the list inside a side that is an object; a side
	// that is a list already (a CSV file, say) is used as it is.
	if _, isList := v.([]any); !isList && strings.TrimSpace(a.str("rows_path")) != "" {
		rp := strings.TrimSpace(a.str("rows_path"))
		got, ok := digPath(v, rp)
		if !ok {
			return nil, fmt.Errorf("%s has nothing at rows_path %q", side, rp)
		}
		v = got
	}
	rows, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s is %s, not a list of rows; give rows_path to the list inside it", side, rowsKind(v))
	}
	return rows, nil
}

func digPath(v any, path string) (any, bool) {
	for _, p := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			var ok bool
			if v, ok = x[p]; !ok {
				return nil, false
			}
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			v = x[i]
		default:
			return nil, false
		}
	}
	return v, true
}

func rowsKind(v any) string {
	switch v.(type) {
	case map[string]any:
		return "an object"
	case string:
		return "text"
	case nil:
		return "null"
	}
	return "a single value"
}

// numbersInRows turns CSV cells that are numbers into numbers, so "4.50"
// in one file and 4.5 in the other are the same.
func numbersInRows(v any) any {
	rows, _ := v.([]any)
	for _, r := range rows {
		m, _ := r.(map[string]any)
		for k, c := range m {
			if s, ok := c.(string); ok {
				if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && strings.TrimSpace(s) != "" {
					m[k] = f
				}
			}
		}
	}
	return v
}

type diffOpts struct {
	ignore map[string]bool
	only   []string
	loose  bool // numbers that are equal as numbers, and text that differs only in surrounding space, are the same
}

func diffByKey(d *DataDiff, before, after []any, key []string, o diffOpts) error {
	index := func(rows []any, side string) (map[string]int, []string, error) {
		at := map[string]int{}
		var order []string
		dups := 0
		for i, r := range rows {
			m, ok := r.(map[string]any)
			if !ok {
				return nil, nil, fmt.Errorf("%s row %d is not an object; a key needs rows with fields", side, i+1)
			}
			k, missing := keyOf(m, key)
			if missing != "" {
				return nil, nil, fmt.Errorf("%s row %d has no %q (the key)", side, i+1, missing)
			}
			if _, seen := at[k]; seen {
				dups++
				continue
			}
			at[k] = i
			order = append(order, k)
		}
		if dups > 0 {
			d.Notes = append(d.Notes, fmt.Sprintf("%s has %d rows whose key repeats an earlier row; only the first of each was compared", side, dups))
		}
		return at, order, nil
	}
	bAt, bOrder, err := index(before, "before")
	if err != nil {
		return err
	}
	aAt, aOrder, err := index(after, "after")
	if err != nil {
		return err
	}
	for _, k := range aOrder {
		if _, ok := bAt[k]; !ok {
			d.Added = append(d.Added, after[aAt[k]])
		}
	}
	for _, k := range bOrder {
		ai, ok := aAt[k]
		if !ok {
			d.Removed = append(d.Removed, before[bAt[k]])
			continue
		}
		bm := before[bAt[k]].(map[string]any)
		am := after[ai].(map[string]any)
		if ch := rowChanges(bm, am, key, o); len(ch) > 0 {
			d.Changed = append(d.Changed, DiffRow{Key: keyValue(bm, key), Changes: ch})
		} else {
			d.Unchanged++
		}
	}
	return nil
}

func keyOf(m map[string]any, key []string) (string, string) {
	parts := make([]string, len(key))
	for i, k := range key {
		v, ok := m[k]
		if !ok {
			return "", k
		}
		parts[i] = normKey(v)
	}
	return strings.Join(parts, "\x00"), ""
}

// normKey makes 7, 7.0 and "7" the same key: ids often change type
// between a CSV export and an API.
func normKey(v any) string {
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
		return s
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func keyValue(m map[string]any, key []string) any {
	if len(key) == 1 {
		return m[key[0]]
	}
	out := map[string]any{}
	for _, k := range key {
		out[k] = m[k]
	}
	return out
}

func rowChanges(bm, am map[string]any, key []string, o diffOpts) []DiffChange {
	fields := o.only
	if len(fields) == 0 {
		set := map[string]bool{}
		for k := range bm {
			set[k] = true
		}
		for k := range am {
			set[k] = true
		}
		for _, k := range key {
			delete(set, k)
		}
		for k := range set {
			fields = append(fields, k)
		}
		sort.Strings(fields)
	}
	var out []DiffChange
	for _, f := range fields {
		if o.ignore[f] {
			continue
		}
		bv, bok := bm[f]
		av, aok := am[f]
		if bok == aok && sameValue(bv, av, o.loose) {
			continue
		}
		out = append(out, DiffChange{Field: f, Before: bv, After: av})
	}
	return out
}

func sameValue(a, b any, loose bool) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	if !loose {
		return false
	}
	as, aStr := a.(string)
	bs, bStr := b.(string)
	if aStr && bStr {
		return strings.TrimSpace(as) == strings.TrimSpace(bs)
	}
	af, aNum := looseNum(a)
	bf, bNum := looseNum(b)
	return aNum && bNum && af == bf
}

func looseNum(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// diffWhole compares rows as wholes when there is no key: a row is added
// or removed, never changed; repeated rows are counted.
func diffWhole(d *DataDiff, before, after []any, o diffOpts) {
	canon := func(r any) string {
		if m, ok := r.(map[string]any); ok && (len(o.ignore) > 0 || len(o.only) > 0) {
			c := map[string]any{}
			for k, v := range m {
				if !o.ignore[k] && (len(o.only) == 0 || contains(o.only, k)) {
					c[k] = v
				}
			}
			r = c
		}
		b, _ := json.Marshal(r)
		return string(b)
	}
	count := map[string]int{}
	for _, r := range before {
		count[canon(r)]++
	}
	for _, r := range after {
		k := canon(r)
		if count[k] > 0 {
			count[k]--
			d.Unchanged++
		} else {
			d.Added = append(d.Added, r)
		}
	}
	for _, r := range before {
		k := canon(r)
		if count[k] > 0 {
			count[k]--
			d.Removed = append(d.Removed, r)
		}
	}
	d.Notes = append(d.Notes, "no key: rows were compared whole, so a changed row shows as removed and added; give key (e.g. id) to see what changed in it")
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func diffText(d DataDiff) string {
	var s strings.Builder
	keyNote := ""
	if len(d.Key) > 0 {
		keyNote = " by " + strings.Join(d.Key, " + ")
	}
	fmt.Fprintf(&s, "%d added, %d removed, %d changed, %d unchanged (%d rows before, %d after, compared%s).\n",
		d.AddedCount, d.RemovedCount, d.ChangedCount, d.Unchanged, d.Before, d.After, keyNote)
	section := func(title string, rows []any, total int) {
		if total == 0 {
			return
		}
		fmt.Fprintf(&s, "\n%s:\n", title)
		for _, r := range rows {
			s.WriteString("- " + diffValue(r) + "\n")
		}
		if total > len(rows) {
			fmt.Fprintf(&s, "- … and %d more\n", total-len(rows))
		}
	}
	section("Added", d.Added, d.AddedCount)
	section("Removed", d.Removed, d.RemovedCount)
	if d.ChangedCount > 0 {
		s.WriteString("\nChanged:\n")
		for _, r := range d.Changed {
			parts := make([]string, len(r.Changes))
			for i, c := range r.Changes {
				parts[i] = fmt.Sprintf("%s %s → %s", c.Field, diffValue(c.Before), diffValue(c.After))
			}
			fmt.Fprintf(&s, "- %s: %s\n", diffValue(r.Key), strings.Join(parts, "; "))
		}
		if d.ChangedCount > len(d.Changed) {
			fmt.Fprintf(&s, "- … and %d more\n", d.ChangedCount-len(d.Changed))
		}
	}
	for _, n := range d.Notes {
		s.WriteString("\nNote: " + n + ".\n")
	}
	return strings.TrimRight(s.String(), "\n")
}

func diffValue(v any) string {
	if v == nil {
		return "(none)"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	out := string(b)
	if len(out) > 300 {
		out = out[:297] + "…"
	}
	return out
}
