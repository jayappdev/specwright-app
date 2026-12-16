package dashboard

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var measureRE = regexp.MustCompile(`^(count|sum|avg|min|max)\(\s*([^()]*?)\s*\)$`)

// parseMeasure reads a tile's Value: "" (the default), fn(col), count(),
// or a column name. fn is "" for a column's first value.
func parseMeasure(expr string) (fn, col string, err error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return "", "", nil
	}
	if m := measureRE.FindStringSubmatch(expr); m != nil {
		if m[1] != "count" && m[2] == "" {
			return "", "", fmt.Errorf("%s() needs a column, as in %s(cost)", m[1], m[1])
		}
		return m[1], m[2], nil
	}
	if strings.ContainsAny(expr, "()") {
		return "", "", fmt.Errorf("%q is not a measure: use count(), sum(column), avg(column), min(column), max(column) or a column", expr)
	}
	return "", expr, nil
}

// Num reads a cell as a number: numbers, and text that is one ("1,200",
// "$14.20", "45%").
func Num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case string:
		s := strings.TrimSpace(x)
		s = strings.TrimLeft(s, "$€£¥")
		s = strings.TrimRight(s, "%")
		s = strings.ReplaceAll(s, ",", "")
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	}
	return 0, false
}

// Measure is a tile's Value over a record: a number, or for a column with
// no function, its first row's value as it is. ok is false when there is
// nothing to show (no rows for a column, a column with no numbers).
func Measure(r *Record, expr string) (v any, ok bool) {
	if r == nil {
		return nil, false
	}
	fn, col, err := parseMeasure(expr)
	if err != nil {
		return nil, false
	}
	if r.Format == "value" && expr == "" {
		return r.Value, r.Value != nil
	}
	if r.Format == "text" {
		return nil, false
	}
	return measureRows(r.Rows, fn, col, expr == "")
}

func measureRows(rows []map[string]any, fn, col string, deflt bool) (any, bool) {
	if deflt || fn == "count" {
		if col == "" {
			return float64(len(rows)), true
		}
		n := 0
		for _, row := range rows {
			if v, ok := row[col]; ok && v != nil && v != "" {
				n++
			}
		}
		return float64(n), true
	}
	if fn == "" {
		if len(rows) == 0 {
			return nil, false
		}
		v, ok := rows[0][col]
		return v, ok
	}
	var sum, lo, hi float64
	n := 0
	for _, row := range rows {
		f, ok := Num(row[col])
		if !ok {
			continue
		}
		if n == 0 || f < lo {
			lo = f
		}
		if n == 0 || f > hi {
			hi = f
		}
		sum += f
		n++
	}
	if n == 0 {
		if fn == "sum" {
			return 0.0, true
		}
		return nil, false
	}
	switch fn {
	case "sum":
		return sum, true
	case "avg":
		return sum / float64(n), true
	case "min":
		return lo, true
	}
	return hi, true
}

// Point is one bar or point of a chart.
type Point struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

// MaxBars: a bar chart shows this many bars; the rest are summed as "Other".
const MaxBars = 24

// GroupBy is a chart's points: one per value of by (in the order they
// first appear), measured by expr; without by, one point per row named by
// its first column.
func GroupBy(r *Record, by, expr string) []Point {
	if r == nil || r.Format != "rows" {
		return nil
	}
	fn, col, err := parseMeasure(expr)
	if err != nil {
		return nil
	}
	if by == "" && len(r.Columns) > 0 {
		by = r.Columns[0]
	}
	var order []string
	groups := map[string][]map[string]any{}
	for _, row := range r.Rows {
		k := cellText(row[by])
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], row)
	}
	out := make([]Point, 0, len(order))
	for _, k := range order {
		v, ok := measureRows(groups[k], fn, col, expr == "")
		f, isNum := Num(v)
		if !ok || !isNum {
			continue
		}
		out = append(out, Point{Label: k, Value: f})
	}
	if len(out) > MaxBars {
		other := 0.0
		for _, p := range out[MaxBars-1:] {
			other += p.Value
		}
		out = append(out[:MaxBars-1], Point{Label: "Other", Value: other})
	}
	return out
}

// Trend is expr over past records, oldest first: a line over runs.
func Trend(hist []Record, expr string) []Point {
	out := []Point{}
	for i := len(hist) - 1; i >= 0; i-- {
		r := hist[i]
		v, ok := Measure(&r, expr)
		f, isNum := Num(v)
		if ok && isNum {
			out = append(out, Point{Label: r.At.Local().Format("Jan 2 15:04"), Value: f})
		}
	}
	return out
}

func cellText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// RowQuery asks for one page of a table.
type RowQuery struct {
	Page   int    `json:"page"` // from 1
	Size   int    `json:"size"`
	Sort   string `json:"sort,omitempty"` // a column
	Desc   bool   `json:"desc,omitempty"`
	Search string `json:"search,omitempty"`
}

// RowPage is one page of a table: its rows as text cells by column.
type RowPage struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Total   int        `json:"total"` // rows that match the search
	Page    int        `json:"page"`
	Size    int        `json:"size"`
}

// Rows is one page of a table tile's rows: searched (any cell contains
// the words), sorted (numbers as numbers), paged. The table's whole data
// never goes to the window, only the page shown.
func Rows(r *Record, cols []string, q RowQuery) RowPage {
	size := q.Size
	if size <= 0 || size > 500 {
		size = 25
	}
	out := RowPage{Columns: cols, Rows: [][]string{}, Size: size}
	if r == nil || r.Format != "rows" {
		return out
	}
	if len(out.Columns) == 0 {
		out.Columns = r.Columns
	}
	words := strings.Fields(strings.ToLower(q.Search))
	var hits []map[string]any
	for _, row := range r.Rows {
		if len(words) > 0 {
			var all strings.Builder
			for _, c := range out.Columns {
				all.WriteString(strings.ToLower(cellText(row[c])))
				all.WriteByte('\t')
			}
			found := true
			for _, w := range words {
				found = found && strings.Contains(all.String(), w)
			}
			if !found {
				continue
			}
		}
		hits = append(hits, row)
	}
	if q.Sort != "" {
		sort.SliceStable(hits, func(i, j int) bool {
			a, b := hits[i][q.Sort], hits[j][q.Sort]
			fa, oka := Num(a)
			fb, okb := Num(b)
			var less, more bool
			if oka && okb {
				less, more = fa < fb, fa > fb
			} else {
				sa, sb := strings.ToLower(cellText(a)), strings.ToLower(cellText(b))
				less, more = sa < sb, sa > sb
			}
			if q.Desc {
				return more
			}
			return less
		})
	}
	out.Total = len(hits)
	pages := max(1, (out.Total+size-1)/size)
	out.Page = min(max(q.Page, 1), pages)
	for _, row := range hits[min((out.Page-1)*size, len(hits)):min(out.Page*size, len(hits))] {
		cells := make([]string, len(out.Columns))
		for i, c := range out.Columns {
			cells[i] = cellText(row[c])
		}
		out.Rows = append(out.Rows, cells)
	}
	return out
}

// NumberColumns lists the columns that hold a number in every row that has
// a value there (and in at least one row): the ones a sum or an average
// suits. The editor offers those first.
func NumberColumns(r *Record) []string {
	out := []string{}
	for _, c := range r.Columns {
		seen, ok := 0, true
		for _, row := range r.Rows {
			v, has := row[c]
			if !has || v == nil || v == "" {
				continue
			}
			if _, isNum := Num(v); !isNum {
				ok = false
				break
			}
			seen++
		}
		if ok && seen > 0 {
			out = append(out, c)
		}
	}
	return out
}
