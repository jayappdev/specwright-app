package builtin

// spreadsheet: Excel workbooks as data. read gives a sheet or a range as
// rows with their types (numbers, dates, booleans; formulas on request),
// keyed by the header row; sheets lists the sheets and their sizes; write
// makes a new .xlsx from rows (inline, or a .json, .jsonl or .csv file),
// one or more sheets, with a bold, frozen header, a filter and fitted
// columns. read_document gives a workbook as plain text without approval;
// this is for when the values and their types matter.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/fsutil"
	xl "workflowstudio/internal/xlsx"
)

const sheetMaxFile = 100 << 20

// SheetRead is what spreadsheet read gives.
type SheetRead struct {
	File      string   `json:"file"`
	Sheet     string   `json:"sheet"`
	Range     string   `json:"range"`
	Columns   []string `json:"columns,omitempty"`
	Rows      []any    `json:"rows"`
	TotalRows int      `json:"totalRows"`
	Truncated bool     `json:"truncated,omitempty"`
}

func spreadsheetTool(_ context.Context, b *Box, a args) (string, error) {
	switch action := strings.ToLower(firstStr(strings.TrimSpace(a.str("action")), "read")); action {
	case "read", "sheets":
		return sheetRead(b, a, action == "sheets")
	case "write":
		return sheetWrite(b, a)
	default:
		return "", fmt.Errorf("action must be read, sheets or write, not %q", action)
	}
}

func openWorkbook(b *Box, path string, only map[string]bool) (*xl.Workbook, string, error) {
	if strings.TrimSpace(path) == "" {
		return nil, "", errors.New("path is required: the .xlsx file")
	}
	abs, rel, err := b.resolve(path)
	if err != nil {
		return nil, "", err
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".xlsx", ".xlsm":
	case ".xls":
		return nil, "", fmt.Errorf("%s is the old binary Excel format: save it as .xlsx", rel)
	case ".csv", ".tsv":
		return nil, "", fmt.Errorf("%s is a text file: read it with read_file, or query it with query_data", rel)
	default:
		return nil, "", fmt.Errorf("%s is not an Excel workbook (.xlsx)", rel)
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %v", rel, errors.Unwrap(err))
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, "", err
	}
	if fi.Size() > sheetMaxFile {
		return nil, "", fmt.Errorf("%s is %s, more than the %s this reads", rel, human(fi.Size()), human(sheetMaxFile))
	}
	wb, err := xl.Read(f, fi.Size(), only)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %v", rel, err)
	}
	return wb, rel, nil
}

func sheetRead(b *Box, a args, list bool) (string, error) {
	name := strings.TrimSpace(a.str("sheet"))
	var only map[string]bool
	if name != "" && !list {
		only = map[string]bool{strings.ToLower(name): true}
	}
	wb, rel, err := openWorkbook(b, a.str("path"), only)
	if err != nil {
		return "", err
	}
	if len(wb.Sheets) == 0 {
		return "", fmt.Errorf("%s has no sheets", rel)
	}
	if list {
		return sheetList(wb, rel, a), nil
	}
	sh := wb.Sheets[0]
	if name != "" {
		if sh = wb.Sheet(name); sh == nil {
			var names []string
			for _, s := range wb.Sheets {
				names = append(names, s.Name)
			}
			return "", fmt.Errorf("%s has no sheet %q; its sheets: %s", rel, name, strings.Join(names, ", "))
		}
	}
	rg, err := xl.ParseRange(a.str("range"))
	if err != nil {
		return "", err
	}
	rg = rg.Clip(sh)
	header := true
	if v, ok := a["header"].(bool); ok {
		header = v
	}
	formulas := a.flag("formulas")
	maxRows := a.num("max_rows", 200, 1, 5000)
	res := SheetRead{File: rel, Sheet: sh.Name, Range: rg.String(), Rows: []any{}}
	if rg.ToRow < rg.FromRow || rg.ToCol < rg.FromCol {
		return sheetReadOut(res, a), nil
	}
	cell := func(r, c int) any {
		x := sh.Get(r, c)
		if formulas && x.Formula != "" {
			return "=" + x.Formula
		}
		return jsonCell(x.Value)
	}
	first := rg.FromRow
	if header {
		seen := map[string]int{}
		for c := rg.FromCol; c <= rg.ToCol; c++ {
			h := strings.TrimSpace(fmt.Sprint(firstNonNil(jsonCell(sh.Get(first, c).Value), "")))
			if h == "" {
				h = xl.ColName(c)
			}
			if seen[h]++; seen[h] > 1 {
				h = fmt.Sprintf("%s_%d", h, seen[h])
			}
			res.Columns = append(res.Columns, h)
		}
		first++
	}
	// Trailing empty rows inside a range are not rows.
	last := rg.ToRow
	for last >= first && rowEmpty(sh, last, rg) {
		last--
	}
	for r := first; r <= last; r++ {
		res.TotalRows++
		if len(res.Rows) >= maxRows {
			res.Truncated = true
			continue
		}
		if header {
			row := map[string]any{}
			for c := rg.FromCol; c <= rg.ToCol; c++ {
				row[res.Columns[c-rg.FromCol]] = cell(r, c)
			}
			res.Rows = append(res.Rows, row)
		} else {
			row := make([]any, 0, rg.ToCol-rg.FromCol+1)
			for c := rg.FromCol; c <= rg.ToCol; c++ {
				row = append(row, cell(r, c))
			}
			res.Rows = append(res.Rows, row)
		}
	}
	return sheetReadOut(res, a), nil
}

func firstNonNil(v, def any) any {
	if v == nil {
		return def
	}
	return v
}

func rowEmpty(sh *xl.Sheet, r int, rg xl.Range) bool {
	for c := rg.FromCol; c <= rg.ToCol; c++ {
		if x := sh.Get(r, c); x.Value != nil || x.Formula != "" {
			return false
		}
	}
	return true
}

// jsonCell is a cell's value for JSON: dates as ISO text (a date alone
// without the time).
func jsonCell(v any) any {
	if t, ok := v.(time.Time); ok {
		if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
			return t.Format("2006-01-02")
		}
		return t.Format("2006-01-02T15:04:05")
	}
	return v
}

func sheetReadOut(r SheetRead, a args) string {
	if strings.EqualFold(a.str("format"), "json") {
		return toJSON(r)
	}
	var s strings.Builder
	fmt.Fprintf(&s, "%s, sheet %q, %s: %s", r.File, r.Sheet, r.Range, plural(r.TotalRows, "row", "rows"))
	if r.Truncated {
		fmt.Fprintf(&s, " (the first %d shown; raise max_rows or give a range)", len(r.Rows))
	}
	s.WriteString("\n\n")
	if len(r.Rows) == 0 {
		s.WriteString("No rows.")
		return s.String()
	}
	cellText := func(v any) string {
		switch x := v.(type) {
		case nil:
			return ""
		case string:
			return x
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	md := func(v string) string {
		return strings.NewReplacer("|", `\|`, "\n", " ", "\r", "").Replace(v)
	}
	if len(r.Columns) > 0 {
		s.WriteString("| " + strings.Join(mapStr(r.Columns, md), " | ") + " |\n|")
		s.WriteString(strings.Repeat(" --- |", len(r.Columns)) + "\n")
		for _, row := range r.Rows {
			m := row.(map[string]any)
			cells := make([]string, len(r.Columns))
			for i, c := range r.Columns {
				cells[i] = md(cellText(m[c]))
			}
			s.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		}
	} else {
		for _, row := range r.Rows {
			var cells []string
			for _, v := range row.([]any) {
				cells = append(cells, strings.ReplaceAll(cellText(v), "\t", " "))
			}
			s.WriteString(strings.Join(cells, "\t") + "\n")
		}
	}
	return strings.TrimRight(s.String(), "\n")
}

func mapStr(xs []string, f func(string) string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = f(x)
	}
	return out
}

func sheetList(wb *xl.Workbook, rel string, a args) string {
	type info struct {
		Name    string   `json:"name"`
		Range   string   `json:"range,omitempty"`
		Rows    int      `json:"rows"`
		Columns int      `json:"columns"`
		First   []string `json:"firstRow,omitempty"`
	}
	var out []info
	for _, s := range wb.Sheets {
		in := info{Name: s.Name, Rows: s.Rows, Columns: s.Cols}
		if s.Rows > 0 {
			in.Range = xl.Range{FromRow: 0, FromCol: 0, ToRow: s.Rows - 1, ToCol: s.Cols - 1}.String()
			for c := 0; c < s.Cols && c < 12; c++ {
				in.First = append(in.First, clipStr(fmt.Sprint(firstNonNil(jsonCell(s.Get(0, c).Value), "")), 30))
			}
		}
		out = append(out, in)
	}
	if strings.EqualFold(a.str("format"), "json") {
		return toJSON(map[string]any{"file": rel, "sheets": out})
	}
	var s strings.Builder
	fmt.Fprintf(&s, "%s: %s\n", rel, plural(len(out), "sheet", "sheets"))
	for _, in := range out {
		if in.Rows == 0 {
			fmt.Fprintf(&s, "- %s: empty\n", in.Name)
			continue
		}
		fmt.Fprintf(&s, "- %s: %s, %d rows × %d columns; first row: %s\n", in.Name, in.Range, in.Rows, in.Columns, strings.Join(in.First, " | "))
	}
	return strings.TrimRight(s.String(), "\n")
}

// --- writing ------------------------------------------------------------------------

var isoDateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:?\d{2})?)?$`)

func sheetWrite(b *Box, a args) (string, error) {
	out := strings.TrimSpace(a.str("out"))
	if out == "" {
		return "", errors.New("out is required: where to write the .xlsx, relative to the workspace")
	}
	abs, rel, err := b.outFile(out, "xlsx", a.flag("overwrite"))
	if err != nil {
		return "", err
	}
	opts := cellOpts{formulas: a.flag("formulas"), dates: true}
	if v, ok := a["dates"].(bool); ok {
		opts.dates = v
	}
	var specs []map[string]any
	if raw, ok := a["sheets"]; ok && raw != nil {
		list, ok := normJSON(raw).([]any)
		if !ok {
			return "", errors.New("sheets is a list of {name, rows, columns} or {name, data_path}")
		}
		for i, s := range list {
			m, ok := s.(map[string]any)
			if !ok {
				return "", fmt.Errorf("sheets[%d] is not an object {name, rows}", i)
			}
			specs = append(specs, m)
		}
	} else {
		specs = []map[string]any{{"name": a.str("sheet"), "rows": a["rows"], "data_path": a.str("data_path"), "columns": a["columns"]}}
	}
	var sheets []xl.NewSheet
	total := 0
	for i, sp := range specs {
		ns, err := buildSheet(b, args(sp), opts)
		if err != nil {
			if len(specs) > 1 {
				return "", fmt.Errorf("sheet %d: %v", i+1, err)
			}
			return "", err
		}
		total += len(ns.Rows)
		sheets = append(sheets, ns)
	}
	var buf bytes.Buffer
	if err := xl.Write(&buf, sheets); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := fsutil.WriteFileAtomic(abs, buf.Bytes(), 0o644); err != nil {
		return "", err
	}
	var parts []string
	for _, s := range sheets {
		parts = append(parts, fmt.Sprintf("%s (%s, %d columns)", s.Name, plural(len(s.Rows), "row", "rows"), max(len(s.Header), widest(s.Rows))))
	}
	return fmt.Sprintf("Wrote %s (%s): %s.", rel, human(int64(buf.Len())), strings.Join(parts, "; ")), nil
}

func widest(rows [][]any) int {
	n := 0
	for _, r := range rows {
		n = max(n, len(r))
	}
	return n
}

type cellOpts struct{ formulas, dates bool }

// buildSheet turns one sheet's rows into cells. Rows are objects (the
// columns are their keys: columns' order if given, else the order in the
// file or the text, else sorted) or lists (columns, if given, is the
// header).
func buildSheet(b *Box, a args, o cellOpts) (xl.NewSheet, error) {
	ns := xl.NewSheet{Name: a.str("name")}
	var rows []any
	var order []string
	if p := strings.TrimSpace(a.str("data_path")); p != "" {
		if a["rows"] != nil {
			return ns, errors.New("give rows or data_path, not both")
		}
		pabs, prel, err := b.resolve(p)
		if err != nil {
			return ns, err
		}
		raw, err := readCapped(pabs, prel, tplMaxData)
		if err != nil {
			return ns, err
		}
		v, err := parseDataFile(prel, raw)
		if err != nil {
			return ns, err
		}
		if ext := strings.ToLower(filepath.Ext(prel)); ext == ".csv" || ext == ".tsv" {
			v = numbersInRows(v)
			order = csvHeader(raw, ext == ".tsv")
		} else {
			order = keyOrder(raw)
		}
		list, ok := v.([]any)
		if !ok {
			return ns, fmt.Errorf("%s holds %s, not a list of rows", prel, rowsKind(v))
		}
		rows = list
		if ns.Name == "" {
			ns.Name = strings.TrimSuffix(filepath.Base(prel), filepath.Ext(prel))
		}
	} else {
		switch x := a["rows"].(type) {
		case nil:
			return ns, errors.New("give rows (a list of objects or of lists) or data_path (a .json, .jsonl or .csv file)")
		case string:
			var v any
			if err := json.Unmarshal([]byte(x), &v); err != nil {
				return ns, fmt.Errorf("rows is not JSON: %v", err)
			}
			list, ok := v.([]any)
			if !ok {
				return ns, fmt.Errorf("rows is %s, not a list", rowsKind(v))
			}
			rows, order = list, keyOrder([]byte(x))
		default:
			list, ok := normJSON(x).([]any)
			if !ok {
				return ns, errors.New("rows is not a list")
			}
			rows = list
		}
	}
	cols := a.strs("columns")
	objects := len(rows) > 0
	for _, r := range rows {
		if _, ok := r.(map[string]any); !ok {
			objects = false
			break
		}
	}
	if objects {
		if len(cols) == 0 {
			cols = objectColumns(rows, order)
		}
		ns.Header = cols
		for _, r := range rows {
			m := r.(map[string]any)
			row := make([]any, len(cols))
			for i, c := range cols {
				row[i] = toCell(m[c], o)
			}
			ns.Rows = append(ns.Rows, row)
		}
		return ns, nil
	}
	ns.Header = cols
	for i, r := range rows {
		list, ok := r.([]any)
		if !ok {
			if _, isObj := r.(map[string]any); isObj {
				return ns, fmt.Errorf("row %d is an object while others are lists; use one kind", i+1)
			}
			list = []any{r}
		}
		row := make([]any, len(list))
		for j, v := range list {
			row[j] = toCell(v, o)
		}
		ns.Rows = append(ns.Rows, row)
	}
	return ns, nil
}

// objectColumns: every key of the rows, in the order seen in the source
// when known, else sorted.
func objectColumns(rows []any, order []string) []string {
	seen := map[string]bool{}
	var cols []string
	for _, k := range order {
		if !seen[k] {
			seen[k] = true
			cols = append(cols, k)
		}
	}
	var rest []string
	for _, r := range rows {
		for k := range r.(map[string]any) {
			if !seen[k] {
				seen[k] = true
				rest = append(rest, k)
			}
		}
	}
	sort.Strings(rest)
	return append(cols, rest...)
}

func toCell(v any, o cellOpts) any {
	switch x := v.(type) {
	case nil, bool, float64:
		return x
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	case string:
		if o.formulas && strings.HasPrefix(x, "=") && len(x) > 1 {
			return xl.Formula(x[1:])
		}
		if o.dates && isoDateRE.MatchString(x) {
			if t, ok := parseISODate(x); ok {
				return t
			}
		}
		return x
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func parseISODate(s string) (time.Time, bool) {
	for _, f := range []string{"2006-01-02", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02 15:04:05", time.RFC3339, time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(f, s); err == nil {
			// A spreadsheet shows the time as written: the zone is
			// dropped, not converted.
			return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC), true
		}
	}
	return time.Time{}, false
}

func csvHeader(raw []byte, tsv bool) []string {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\ufeff"))))
	if tsv {
		r.Comma = '\t'
	}
	r.FieldsPerRecord = -1
	rec, err := r.Read()
	if err != nil {
		return nil
	}
	for i := range rec {
		rec[i] = strings.TrimSpace(rec[i])
	}
	return rec
}

// keyOrder is the order the keys of a list of objects first appear in,
// in JSON or JSON Lines text (Go's maps forget it).
func keyOrder(raw []byte) []string {
	type frame struct{ object, wantKey bool }
	var stack []frame
	var keys []string
	seen := map[string]bool{}
	rowDepth := 1 // JSON Lines: each row is a top-level object
	first := true
	dec := json.NewDecoder(bytes.NewReader(raw))
	valueDone := func() {
		if n := len(stack); n > 0 && stack[n-1].object {
			stack[n-1].wantKey = true
		}
	}
	for len(keys) < 2000 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if n := len(stack); n > 0 && stack[n-1].object && stack[n-1].wantKey {
			if k, ok := tok.(string); ok {
				if n == rowDepth && !seen[k] {
					seen[k] = true
					keys = append(keys, k)
				}
				stack[n-1].wantKey = false
				continue
			}
		}
		switch t := tok.(type) {
		case json.Delim:
			switch t {
			case '{':
				stack = append(stack, frame{object: true, wantKey: true})
			case '[':
				if first {
					rowDepth = 2 // a list of rows
				}
				stack = append(stack, frame{})
			default:
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
				valueDone()
			}
		default:
			valueDone()
		}
		first = false
	}
	return keys
}
