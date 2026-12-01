package builtin

// json_report: any JSON array as a report, saved as both an HTML page and a
// Markdown file. It looks at the data's shape and lays it out:
//
//   - records (objects) with a few fields: a table; nested objects become
//     columns (customer.name), lists of values a comma list, lists of
//     records a count that opens a small table (HTML; in Markdown, small
//     tables under the main one); nested objects are flattened down to
//     flatten levels (default 3: customer.address.city), deeper ones shown
//     as their JSON;
//   - records with many fields: one card per record, its fields as a list;
//   - plain values (strings, numbers): a numbered list;
//   - a single object (a config, an API response): a document, its nested
//     objects as sections and its lists of records as tables
//     (report_doc.go);
//
// with a summary line (how many records, which fields) over it. Values are
// formatted by kind: numbers right-aligned with separators, dates, yes/no,
// links, an empty value as a dash.
//
// The page follows the app's look in the output window: its colours and
// fonts are CSS variables with light and dark defaults, and the app fills
// them in from its current theme when it shows the page (ReportMarker).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ReportMarker is on every page json_report makes; the app gives such pages
// its theme's colours.
const ReportMarker = `data-specwright-report="1"`

const (
	reportMaxCols    = 10 // more fields than this: cards
	reportMaxRows    = 500
	reportLongText   = 280
	reportNestedRows = 50
)

// reportCol is one column of a report: a path into each record.
type reportCol struct {
	path  string // a.b for a nested field
	label string
	kind  string // value | list | records | object
	fmt   TableColumn
}

// Report is what json_report lays out.
type Report struct {
	Title  string
	Intro  string
	Layout string // table | cards | list | document
	Total  int    // items in the data (Rows may hold fewer)
	Rows   []map[string]any
	Values []any // a list of plain values
	Cols   []reportCol
	// Docs: the objects of the document layout; single: one object, not a
	// list of records shown as documents
	Docs   []*ordObj
	single bool
	// Facts: the plain fields beside the list in the object that holds it
	// ({"total": 120, "page": 2, "items": [...]}): label, value
	Facts   [][2]string
	flatten int
	ordRows []any // Rows with their keys in the JSON's order (nested lists keep it)
}

// ordList: a record's list of records with its keys in order (for the
// small tables), or the plain one
func (r Report) ordList(i int, c reportCol, plain any) any {
	if i < len(r.ordRows) {
		if v := lookupOrd(r.ordRows[i], c.path); v != nil {
			return v
		}
	}
	return plain
}

// lookupOrd: a field of an ordered record by its dotted path
func lookupOrd(v any, path string) any {
	for _, part := range strings.Split(path, ".") {
		o, ok := v.(*ordObj)
		if !ok {
			return nil
		}
		v = o.vals[part]
	}
	return v
}

// reportOpts: how to lay a report out
type reportOpts struct {
	title, intro, layout string
	columns              []TableColumn
	max                  int
	flatten              int // levels of nested objects made columns (0: none; default 2: a.b.c)
}

const reportFlatten = 2 // a.b.c: the record's fields, and two levels below

// reportData: the data, read
type reportData struct {
	items []any   // plain maps and values
	list  []byte  // the list's JSON (for the fields' order)
	ord   []any   // the same items, keys in order
	doc   *ordObj // a single object (not a list)
	facts [][2]string
}

var listKeys = []string{"rows", "items", "data", "results", "records", "value", "values"}

// dataOf: the list in the data: the array itself, or the one an object holds
// (rows, items, data, results, records, value), with that object's plain
// fields as facts; or a single object, for the document layout.
func dataOf(raw []byte) (reportData, error) {
	ov, err := parseOrdered(bytes.TrimSpace(raw))
	if err != nil {
		return reportData{}, fmt.Errorf("json is not JSON: %v", err)
	}
	switch x := ov.(type) {
	case *ordObj:
		for _, k := range listKeys {
			l, ok := x.vals[k].([]any)
			if !ok {
				continue
			}
			d := reportData{ord: l, items: plainOf(l).([]any)}
			d.list, _ = json.Marshal(l)
			for _, f := range x.keys {
				switch v := x.vals[f].(type) {
				case *ordObj, []any:
				default:
					d.facts = append(d.facts, [2]string{labelOf(f), valueCol(v).plain(v)})
				}
			}
			return d, nil
		}
		d := reportData{doc: x, ord: []any{x}, items: []any{plainOf(x)}}
		d.list, _ = json.Marshal([]any{x})
		return d, nil
	case []any:
		d := reportData{ord: x, items: plainOf(x).([]any)}
		d.list, _ = json.Marshal(x)
		return d, nil
	}
	d := reportData{ord: []any{ov}, items: []any{ov}}
	d.list, _ = json.Marshal([]any{ov})
	return d, nil
}

// fieldOrder: the records' field paths in the order the JSON has them
// (nested objects' fields as a.b and a.b.c, down to flatten levels), from
// the first records.
func fieldOrder(list []byte, flatten int) []string {
	dec := json.NewDecoder(bytes.NewReader(list))
	dec.UseNumber()
	var order []string
	seen := map[string]bool{}
	// walk reads one value; inside a record (record) at nesting level, it
	// notes the keys of objects down to level flatten
	var walk func(prefix string, level int, record bool) error
	walk = func(prefix string, level int, record bool) error {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		d, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch d {
		case '{':
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return err
				}
				k, _ := kt.(string)
				p := k
				if prefix != "" {
					p = prefix + "." + k
				}
				if record && level <= flatten && !seen[p] {
					seen[p] = true
					order = append(order, p)
				}
				if err := walk(p, level+1, record && level < flatten); err != nil {
					return err
				}
			}
		case '[':
			for dec.More() {
				if err := walk("", 0, false); err != nil { // a list inside a record: not columns
					return err
				}
			}
		}
		_, err = dec.Token() // the closing } or ]
		return err
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('[') {
		return nil
	}
	for n := 0; dec.More() && n < 200; n++ {
		if walk("", 0, true) != nil {
			break
		}
	}
	return order
}

// buildReport reads the data and decides the layout.
func buildReport(raw []byte, o reportOpts) (Report, error) {
	d, err := dataOf(raw)
	if err != nil {
		return Report{}, err
	}
	max, layout, columns := o.max, o.layout, o.columns
	if max <= 0 {
		max = reportMaxRows
	}
	items := d.items
	r := Report{Title: o.title, Intro: o.intro, Total: len(items), Facts: d.facts, flatten: o.flatten}
	// a single object, or records asked for as documents: the document layout
	if (d.doc != nil && layout != "table" && layout != "cards") || layout == "document" {
		r.Layout, r.single = "document", d.doc != nil
		for _, it := range d.ord[:min(len(d.ord), max)] {
			od, ok := it.(*ordObj)
			if !ok {
				od = &ordObj{keys: []string{"value"}, vals: map[string]any{"value": it}}
			}
			r.Docs = append(r.Docs, od)
		}
		return r, nil
	}
	objects := 0
	for _, it := range items {
		if _, ok := it.(map[string]any); ok {
			objects++
		}
	}
	if len(items) > 0 && objects == 0 {
		r.Layout, r.Values = "list", items[:min(len(items), max)]
		return r, nil
	}
	for i, it := range items[:min(len(items), max)] {
		m, ok := it.(map[string]any)
		if !ok {
			m = map[string]any{"value": it} // a plain value among records
		}
		r.Rows = append(r.Rows, m)
		r.ordRows = append(r.ordRows, d.ord[i])
	}
	// the columns: as asked, or every field in the JSON's order
	var paths []string
	labels := map[string]string{}
	if len(columns) > 0 {
		for _, c := range columns {
			paths = append(paths, c.Field)
			labels[c.Field] = c.Label
		}
	} else {
		all := fieldOrder(d.list, o.flatten)
		for _, p := range all {
			// a nested object is shown through its own fields
			if hasChild(p, all) {
				continue
			}
			paths = append(paths, p)
		}
		if objects < len(items) && !contains(paths, "value") {
			paths = append(paths, "value")
		}
	}
	for _, p := range paths {
		c := reportCol{path: p, label: firstStr(labels[p], labelOf(p)), kind: kindOf(r.Rows, p)}
		c.fmt = TableColumn{Field: p, Label: c.label, Format: "text"}
		if c.kind == "value" {
			c.fmt.Format = guessFormat(r.Rows, p)
			if c.fmt.Format == "sparkline" {
				c.fmt.Format = "text"
			}
		}
		r.Cols = append(r.Cols, c)
	}
	switch {
	case layout == "table" || layout == "cards":
		r.Layout = layout
	case len(r.Cols) > reportMaxCols:
		r.Layout = "cards"
	default:
		r.Layout = "table"
	}
	return r, nil
}

func hasChild(p string, all []string) bool {
	for _, q := range all {
		if strings.HasPrefix(q, p+".") {
			return true
		}
	}
	return false
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// labelOf: a header from a field path: "order_date" -> "Order date",
// "customer.name" -> "Customer name"
func labelOf(p string) string {
	s := strings.NewReplacer("_", " ", "-", " ", ".", " ").Replace(p)
	// split camelCase
	var b strings.Builder
	for i, c := range s {
		if i > 0 && c >= 'A' && c <= 'Z' && s[i-1] >= 'a' && s[i-1] <= 'z' {
			b.WriteByte(' ')
		}
		b.WriteRune(c)
	}
	s = strings.ToLower(strings.Join(strings.Fields(b.String()), " "))
	if s == "" {
		return p
	}
	for _, w := range []string{"id", "url", "api", "uuid", "ip", "sku"} {
		if s == w {
			return strings.ToUpper(w)
		}
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// kindOf: what a field holds across the records
func kindOf(rows []map[string]any, p string) string {
	k := "value"
	for _, r := range rows[:min(len(rows), 100)] {
		switch v := lookupField(r, p).(type) {
		case []any:
			recs := 0
			for _, x := range v {
				if _, ok := x.(map[string]any); ok {
					recs++
				}
			}
			if recs > 0 {
				return "records"
			}
			k = "list"
		case map[string]any:
			return "object"
		}
	}
	return k
}

// --- values -----------------------------------------------------------------------

// plain: a value as text (Markdown, and the HTML's text)
func (c reportCol) plain(v any) string {
	switch x := v.(type) {
	case nil:
		return "—"
	case bool:
		if x {
			return "Yes"
		}
		return "No"
	case string:
		if strings.TrimSpace(x) == "" {
			return "—"
		}
	case []any:
		if len(x) == 0 {
			return "—"
		}
		if c.kind == "records" {
			return recordsSummary(x)
		}
		var parts []string
		for _, e := range x {
			parts = append(parts, cellText(e))
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		b, _ := json.Marshal(x)
		return string(b)
	}
	return fmtCell(c.fmt, v)
}

// recordName: what names a record: its name, title, label, id or key, else
// its first text field
func recordName(m map[string]any) string {
	for _, k := range []string{"name", "title", "label", "id", "key"} {
		if s := cellText(m[k]); s != "" {
			return s
		}
	}
	for _, k := range sortedFields(m) {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// recordsSummary: "3 items: Alpha, Beta, Gamma"
func recordsSummary(x []any) string {
	var names []string
	for _, e := range x {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		if s := recordName(m); s != "" {
			names = append(names, s)
		}
		if len(names) == 3 {
			break
		}
	}
	s := fmt.Sprintf("%d item%s", len(x), map[bool]string{true: "", false: "s"}[len(x) == 1])
	if len(names) > 0 {
		s += ": " + strings.Join(names, ", ")
		if len(x) > len(names) {
			s += ", …"
		}
	}
	return s
}

// cell: a value as HTML
func (c reportCol) cell(v any, depth int) string {
	switch x := v.(type) {
	case nil:
		return `<span class="r-none">—</span>`
	case bool:
		if x {
			return `<span class="r-yes">Yes</span>`
		}
		return `<span class="r-no">No</span>`
	case string:
		t := strings.TrimSpace(x)
		if t == "" {
			return `<span class="r-none">—</span>`
		}
		if (strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://")) && !strings.ContainsAny(t, " \n\"<>") {
			return `<a href="` + html.EscapeString(t) + `">` + html.EscapeString(t) + `</a>`
		}
		if c.fmt.Format == "text" && len([]rune(t)) > reportLongText {
			rs := []rune(t)
			return `<details class="r-long"><summary>` + html.EscapeString(string(rs[:120])) + `…</summary>` + html.EscapeString(t) + `</details>`
		}
	case []any:
		if len(x) == 0 {
			return `<span class="r-none">—</span>`
		}
		if c.kind == "records" && depth == 0 {
			return nestedTable(x, c.plain(x))
		}
		if c.kind == "records" {
			return html.EscapeString(c.plain(x))
		}
		var b strings.Builder
		for _, e := range x {
			b.WriteString(`<span class="r-chip">` + html.EscapeString(cellText(e)) + `</span>`)
		}
		return b.String()
	case map[string]any:
		b, _ := json.MarshalIndent(x, "", "  ")
		return `<details class="r-long"><summary>{…} ` + fmt.Sprint(len(x)) + ` fields</summary><pre>` + html.EscapeString(string(b)) + `</pre></details>`
	}
	return html.EscapeString(fmtCell(c.fmt, v))
}

// nestedTable: a list of records inside a cell, opened on click (x: the
// list, its keys in order when it is an ordered one)
func nestedTable(x any, summary string) string {
	raw, _ := json.Marshal(x)
	r, err := buildReport(raw, reportOpts{layout: "table", max: reportNestedRows, flatten: reportFlatten})
	if err != nil || len(r.Cols) == 0 {
		return html.EscapeString(summary)
	}
	return `<details class="r-nested"><summary>` + html.EscapeString(summary) + `</summary>` + r.tableHTML(1) + `</details>`
}

func (c reportCol) numeric() bool { return c.kind == "value" && isNumberFormat(c.fmt.Format) }

// --- HTML -------------------------------------------------------------------------------

func (r Report) tableHTML(depth int) string {
	var b strings.Builder
	b.WriteString(`<div class="r-wrap"><table class="r-table"><thead><tr>`)
	for _, c := range r.Cols {
		cls := ""
		if c.numeric() {
			cls = ` class="num"`
		}
		b.WriteString("<th" + cls + ">" + html.EscapeString(c.label) + "</th>")
	}
	b.WriteString("</tr></thead><tbody>")
	for i, row := range r.Rows {
		b.WriteString("<tr>")
		for _, c := range r.Cols {
			v := lookupField(row, c.path)
			if l, ok := v.([]any); ok && c.kind == "records" && depth == 0 && len(l) > 0 {
				b.WriteString("<td>" + nestedTable(r.ordList(i, c, l), c.plain(l)) + "</td>")
				continue
			}
			cls := ""
			switch {
			case c.numeric():
				cls = ` class="num"`
			case c.kind == "value" && len([]rune(c.plain(v))) <= 24:
				cls = ` class="nw"` // a short value (a date, an id) on one line
			}
			b.WriteString("<td" + cls + ">" + c.cell(v, depth) + "</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table></div>")
	return b.String()
}

func (r Report) cardsHTML() string {
	var b strings.Builder
	b.WriteString(`<div class="r-cards">`)
	for i, row := range r.Rows {
		head := ""
		for _, k := range []string{"name", "title", "label", "id", "key"} {
			if s := cellText(row[k]); s != "" {
				head = s
				break
			}
		}
		b.WriteString(`<section class="r-card"><h3>` + html.EscapeString(firstStr(head, fmt.Sprintf("Record %d", i+1))) + `</h3><dl>`)
		for _, c := range r.Cols {
			v := lookupField(row, c.path)
			cell := c.cell(v, 0)
			if l, ok := v.([]any); ok && c.kind == "records" && len(l) > 0 {
				cell = nestedTable(r.ordList(i, c, l), c.plain(l))
			}
			b.WriteString("<dt>" + html.EscapeString(c.label) + "</dt><dd>" + cell + "</dd>")
		}
		b.WriteString("</dl></section>")
	}
	b.WriteString("</div>")
	return b.String()
}

func (r Report) listHTML() string {
	c := reportCol{kind: "value", fmt: TableColumn{Format: guessFormat(wrapValues(r.Values), "value")}}
	var b strings.Builder
	b.WriteString(`<ol class="r-list">`)
	for _, v := range r.Values {
		b.WriteString("<li>" + c.cell(v, 0) + "</li>")
	}
	b.WriteString("</ol>")
	return b.String()
}

func wrapValues(vs []any) []map[string]any {
	out := make([]map[string]any, len(vs))
	for i, v := range vs {
		out[i] = map[string]any{"value": v}
	}
	return out
}

func (r Report) summary() string {
	if r.Layout == "document" {
		if r.single {
			n := len(r.Docs[0].keys)
			return fmt.Sprintf("1 document · %d field%s", n, map[bool]string{true: "", false: "s"}[n == 1])
		}
		s := fmt.Sprintf("%d %s", r.Total, map[bool]string{true: "record", false: "records"}[r.Total == 1])
		if len(r.Docs) < r.Total {
			s += fmt.Sprintf(" · showing the first %d", len(r.Docs))
		}
		return s
	}
	shown := len(r.Rows) + len(r.Values)
	s := fmt.Sprintf("%d %s", r.Total, map[bool]string{true: "item", false: "items"}[r.Total == 1])
	if r.Layout != "list" {
		s = fmt.Sprintf("%d %s · %d field%s", r.Total, map[bool]string{true: "record", false: "records"}[r.Total == 1], len(r.Cols), map[bool]string{true: "", false: "s"}[len(r.Cols) == 1])
	}
	if shown < r.Total {
		s += fmt.Sprintf(" · showing the first %d", shown)
	}
	return s
}

// reportCSS: the page's look. Colours and fonts are variables: light and
// dark defaults for a browser, the app's theme in the output window.
const reportCSS = `:root{--r-bg:#ffffff;--r-fg:#1f2328;--r-muted:#59636e;--r-surface:#f6f8fa;--r-border:#d1d9e0;--r-link:#0969da;--r-ok:#1a7f37;--r-bad:#cf222e;--r-chip:#eaeef2;
--r-font:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif;--r-mono:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;--r-radius:6px}
@media (prefers-color-scheme:dark){:root{--r-bg:#0d1117;--r-fg:#e6edf3;--r-muted:#9198a1;--r-surface:#151b23;--r-border:#3d444d;--r-link:#4493f8;--r-ok:#3fb950;--r-bad:#f85149;--r-chip:#262c36}}
*{box-sizing:border-box}
body{margin:0;padding:20px 22px;background:var(--r-bg);color:var(--r-fg);font:var(--r-size,14px)/1.5 var(--r-font)}
h1{font-size:20px;margin:0 0 4px}
.r-sum{color:var(--r-muted);font-size:12.5px;margin:0 0 14px}
.r-intro{margin:0 0 14px}
.r-wrap{overflow:auto;border:1px solid var(--r-border);border-radius:var(--r-radius)}
table.r-table{border-collapse:collapse;width:100%;font-size:13px}
.r-table th{position:sticky;top:0;background:var(--r-surface);text-align:left;font-weight:600;white-space:nowrap}
.r-table th,.r-table td{padding:7px 10px;border-bottom:1px solid var(--r-border);vertical-align:top}
.r-table tbody tr:last-child td{border-bottom:0}
.r-table tbody tr:nth-child(even) td{background:color-mix(in srgb,var(--r-surface) 55%,transparent)}
.r-table .num{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}
.r-table .nw{white-space:nowrap}
.r-none{color:var(--r-muted)}
.r-yes{color:var(--r-ok);font-weight:600}.r-no{color:var(--r-bad);font-weight:600}
.r-chip{display:inline-block;margin:1px 4px 1px 0;padding:0 7px;border-radius:99px;background:var(--r-chip);font-size:12px}
a{color:var(--r-link);text-decoration:none;word-break:break-all}
details>summary{cursor:pointer;color:var(--r-link)}
details.r-long pre{margin:6px 0 0;font:12px/1.4 var(--r-mono);white-space:pre-wrap}
details.r-nested[open]>summary{margin-bottom:6px}
details.r-nested .r-wrap{max-width:640px}
.r-cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(300px,1fr));gap:12px}
.r-card{border:1px solid var(--r-border);border-radius:var(--r-radius);padding:12px 14px;background:var(--r-bg)}
.r-card h3{margin:0 0 8px;font-size:14px}
.r-card dl{display:grid;grid-template-columns:minmax(90px,max-content) 1fr;gap:4px 12px;margin:0;font-size:13px}
.r-card dt{color:var(--r-muted)}.r-card dd{margin:0;min-width:0;overflow-wrap:anywhere}
ol.r-list{margin:0;padding-left:26px}ol.r-list li{padding:2px 0}
.r-foot{margin-top:14px;color:var(--r-muted);font-size:12px}
.r-facts{display:flex;flex-wrap:wrap;gap:6px 16px;margin:0 0 14px;font-size:13px}.r-facts b{color:var(--r-muted);font-weight:500;margin-right:5px}
.r-kv{display:grid;grid-template-columns:minmax(120px,max-content) 1fr;gap:5px 16px;margin:4px 0 12px;font-size:13px}
.r-kv dt{color:var(--r-muted)}.r-kv dd{margin:0;min-width:0;overflow-wrap:anywhere}
.r-sec{margin:16px 0 0}
.r-sec>h2{font-size:16px;margin:0 0 8px;padding-bottom:5px;border-bottom:1px solid var(--r-border)}
.r-sec>h3{font-size:14px;margin:0 0 6px}.r-sec>h4,.r-sec>h5,.r-sec>h6{font-size:13px;margin:0 0 4px}
.r-sec .r-sec{margin-left:2px;padding-left:12px;border-left:2px solid var(--r-border)}
.r-count{font-weight:400;color:var(--r-muted);font-size:12px}`

// HTML: the report as a page.
func (r Report) HTML(made time.Time, files string) string {
	var body string
	switch r.Layout {
	case "list":
		body = r.listHTML()
	case "document":
		body = r.documentHTML()
	case "cards":
		body = r.cardsHTML()
	default:
		body = r.tableHTML(0)
	}
	if r.Total == 0 {
		body = `<p class="r-none">The list is empty.</p>`
	}
	title := firstStr(r.Title, "Report")
	var b strings.Builder
	fmt.Fprintf(&b, "<!doctype html>\n<html><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width\"><title>%s</title><style>%s</style></head>\n<body %s>\n", html.EscapeString(title), reportCSS, ReportMarker)
	fmt.Fprintf(&b, "<h1>%s</h1><p class=\"r-sum\">%s</p>\n", html.EscapeString(title), html.EscapeString(r.summary()))
	if r.Intro != "" {
		b.WriteString(`<p class="r-intro">` + html.EscapeString(r.Intro) + "</p>\n")
	}
	if len(r.Facts) > 0 {
		b.WriteString(`<p class="r-facts">`)
		for _, f := range r.Facts {
			b.WriteString("<span><b>" + html.EscapeString(f[0]) + "</b>" + html.EscapeString(f[1]) + "</span>")
		}
		b.WriteString("</p>\n")
	}
	b.WriteString(body)
	foot := "Made " + made.Format("2 Jan 2006, 15:04")
	if files != "" {
		foot += " · saved as " + files
	}
	b.WriteString("\n<p class=\"r-foot\">" + html.EscapeString(foot) + "</p>\n</body></html>\n")
	return b.String()
}

// Markdown: the report as Markdown.
func (r Report) Markdown(made time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n_%s_\n\n", firstStr(r.Title, "Report"), r.summary())
	if r.Intro != "" {
		b.WriteString(r.Intro + "\n\n")
	}
	if len(r.Facts) > 0 {
		var fs []string
		for _, f := range r.Facts {
			fs = append(fs, "**"+f[0]+":** "+f[1])
		}
		b.WriteString(strings.Join(fs, " · ") + "\n\n")
	}
	switch {
	case r.Total == 0:
		b.WriteString("The list is empty.\n")
	case r.Layout == "document":
		r.documentMD(&b)
	case r.Layout == "list":
		c := reportCol{kind: "value", fmt: TableColumn{Format: guessFormat(wrapValues(r.Values), "value")}}
		for i, v := range r.Values {
			fmt.Fprintf(&b, "%d. %s\n", i+1, c.plain(v))
		}
	case r.Layout == "cards":
		for i, row := range r.Rows {
			fmt.Fprintf(&b, "## %s\n\n", firstStr(recordName(row), fmt.Sprintf("Record %d", i+1)))
			for _, c := range r.Cols {
				fmt.Fprintf(&b, "- **%s:** %s\n", c.label, mdEsc(c.plain(lookupField(row, c.path))))
			}
			b.WriteString("\n")
			r.mdNested(&b, row, i, 0)
		}
	default:
		r.mdTable(&b, 0)
	}
	fmt.Fprintf(&b, "\n_Made %s._\n", made.Format("2 Jan 2006, 15:04"))
	return b.String()
}

func mdEsc(t string) string { return strings.ReplaceAll(strings.ReplaceAll(t, "|", `\|`), "\n", " ") }

// mdTable writes the records as a Markdown table, then each record's lists
// of records as small tables under it (down to two levels)
func (r Report) mdTable(b *strings.Builder, depth int) {
	var head, rule []string
	for _, c := range r.Cols {
		head = append(head, mdEsc(c.label))
		rule = append(rule, map[bool]string{true: "---:", false: "---"}[c.numeric()])
	}
	b.WriteString("| " + strings.Join(head, " | ") + " |\n| " + strings.Join(rule, " | ") + " |\n")
	for _, row := range r.Rows {
		var cells []string
		for _, c := range r.Cols {
			cells = append(cells, mdEsc(c.plain(lookupField(row, c.path))))
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	for i, row := range r.Rows {
		r.mdNested(b, row, i, depth)
	}
}

// mdNested: one record's lists of records, each as a small table
func (r Report) mdNested(b *strings.Builder, row map[string]any, i, depth int) {
	if depth >= 2 {
		return
	}
	for _, c := range r.Cols {
		if c.kind != "records" {
			continue
		}
		l, ok := lookupField(row, c.path).([]any)
		if !ok || len(l) == 0 {
			continue
		}
		fmt.Fprintf(b, "\n**%s · %s**\n\n", c.label, firstStr(recordName(row), fmt.Sprintf("Record %d", i+1)))
		raw, _ := json.Marshal(r.ordList(i, c, l))
		if sub, err := buildReport(raw, reportOpts{layout: "table", max: reportNestedRows, flatten: r.flatten}); err == nil {
			sub.mdTable(b, depth+1)
		}
	}
}

// --- the tool ---------------------------------------------------------------------------

func parseReport(a args) (Report, error) {
	data := a["json"]
	var raw []byte
	switch v := data.(type) {
	case nil:
		return Report{}, errors.New("give json: a JSON array, e.g. {{query.buffer_output}}")
	case string:
		raw = []byte(v)
	default:
		raw, _ = json.Marshal(v)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return Report{}, errors.New("json is empty")
	}
	cols, err := reportColumns(a["columns"])
	if err != nil {
		return Report{}, err
	}
	layout := strings.ToLower(a.str("layout"))
	if layout != "" && layout != "auto" && layout != "table" && layout != "cards" && layout != "document" {
		return Report{}, errors.New("layout is auto, table, cards or document")
	}
	o := reportOpts{title: a.str("title"), intro: a.str("intro"), layout: layout, columns: cols, flatten: reportFlatten}
	if n := number(a["max_rows"]); n != nil {
		o.max = int(*n)
	}
	// flatten: how many levels of nested objects become columns (0 to 4;
	// 2: customer.address.city)
	if n := number(a["flatten"]); n != nil {
		o.flatten = max(0, min(4, int(*n)))
	}
	return buildReport(raw, o)
}

// reportColumns: "name, customer.email as Email" (or what the table tool
// takes: a list of names or objects)
func reportColumns(v any) ([]TableColumn, error) {
	t, ok := v.(string)
	if !ok || strings.HasPrefix(strings.TrimSpace(t), "[") {
		return columnsArg(v)
	}
	var out []TableColumn
	for _, part := range strings.Split(t, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		field, label := part, ""
		if i := strings.Index(strings.ToLower(part), " as "); i > 0 {
			field, label = strings.TrimSpace(part[:i]), strings.TrimSpace(part[i+4:])
		}
		out = append(out, TableColumn{Field: field, Label: label})
	}
	return out, nil
}

func reportTool(_ context.Context, b *Box, a args) (string, error) {
	r, err := parseReport(a)
	if err != nil {
		return "", err
	}
	made := time.Now()
	base := strings.TrimSpace(a.str("path"))
	if base == "" {
		base = "out/reports/" + slugOf(r.Title, "report") + "-" + made.Format("20060102-150405")
	}
	base = strings.TrimSuffix(strings.TrimSuffix(base, ".html"), ".md")
	page := r.HTML(made, base+".html and .md")
	md := r.Markdown(made)
	for _, f := range []struct{ ext, body string }{{".html", page}, {".md", md}} {
		abs, _, err := b.resolve(base + f.ext)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(abs, []byte(f.body), 0o644); err != nil {
			return "", err
		}
	}
	if strings.EqualFold(a.str("format"), "markdown") {
		return md, nil
	}
	return page, nil
}

// PreviewReport makes the report page without saving it.
func PreviewReport(raw map[string]any) (string, error) {
	r, err := parseReport(args(raw))
	if err != nil {
		return "", err
	}
	return r.HTML(time.Now(), ""), nil
}
