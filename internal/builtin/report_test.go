package builtin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reportOf(t *testing.T, a map[string]any) Report {
	t.Helper()
	r, err := parseReport(args(a))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Records with nested objects and lists: a table, fields in the JSON's
// order, nested objects as columns, lists of values as chips, lists of
// records as a count that opens a small table.
func TestReportNestedRecords(t *testing.T) {
	data := `{"items": [
	 {"id": "A-1", "date": "2026-11-20", "customer": {"name": "Ada Ltd", "city": "Leeds"}, "total": 1240.5, "paid": true, "tags": ["priority", "eu"], "lines": [{"sku": "KB-1", "qty": 2}, {"sku": "MS-7", "qty": 1}], "note": null},
	 {"id": "A-2", "date": "2026-11-21", "customer": {"name": "Brio GmbH", "city": "Berlin"}, "total": 89, "paid": false, "tags": [], "lines": [{"sku": "CB-3", "qty": 5}], "site": "https://example.com/a2"}]}`
	r := reportOf(t, map[string]any{"json": data, "title": "Orders"})
	var labels []string
	for _, c := range r.Cols {
		labels = append(labels, c.label)
	}
	if r.Layout != "table" || strings.Join(labels, ",") != "ID,Date,Customer name,Customer city,Total,Paid,Tags,Lines,Note,Site" {
		t.Fatalf("%s %v", r.Layout, labels)
	}
	page := r.HTML(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC), "")
	for _, want := range []string{ReportMarker, "<h1>Orders</h1>", "2 records · 10 fields", `<td class="num">1,240.50</td>`,
		`<span class="r-yes">Yes</span>`, `<span class="r-no">No</span>`, `<span class="r-chip">priority</span>`,
		`<details class="r-nested"><summary>2 items: KB-1, MS-7</summary>`, `<a href="https://example.com/a2">`, `<span class="r-none">—</span>`, "Ada Ltd"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	md := r.Markdown(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	for _, want := range []string{"# Orders", "_2 records · 10 fields_", "| ID | Date | Customer name |", "---:",
		"| A-1 | 2026-11-20 | Ada Ltd | Leeds | 1,240.50 | Yes | priority, eu | 2 items: KB-1, MS-7 | — | — |"} {
		if !strings.Contains(md, want) {
			t.Errorf("the Markdown has no %q:\n%s", want, md)
		}
	}
	// columns chosen and labelled
	r = reportOf(t, map[string]any{"json": data, "columns": "id, customer.name as Customer, total"})
	if len(r.Cols) != 3 || r.Cols[1].label != "Customer" || r.Cols[2].path != "total" {
		t.Fatalf("%+v", r.Cols)
	}
}

// Many fields: cards; plain values: a numbered list; an empty list says so.
func TestReportLayouts(t *testing.T) {
	wide := `[{"name": "x", "a": 1, "b": 2, "c": 3, "d": 4, "e": 5, "f": 6, "g": 7, "h": 8, "i": 9, "j": 10}]`
	r := reportOf(t, map[string]any{"json": wide})
	if r.Layout != "cards" || !strings.Contains(r.HTML(time.Now(), ""), `<section class="r-card"><h3>x</h3>`) ||
		!strings.Contains(r.Markdown(time.Now()), "## x\n\n- **Name:** x") {
		t.Fatalf("%s", r.Layout)
	}
	if r = reportOf(t, map[string]any{"json": wide, "layout": "table"}); r.Layout != "table" {
		t.Fatal("layout table")
	}
	r = reportOf(t, map[string]any{"json": `["checkout total", "search paging"]`})
	if r.Layout != "list" || !strings.Contains(r.HTML(time.Now(), ""), `<ol class="r-list"><li>checkout total</li>`) ||
		!strings.Contains(r.Markdown(time.Now()), "1. checkout total\n2. search paging") {
		t.Fatalf("%s", r.Layout)
	}
	if r = reportOf(t, map[string]any{"json": `[]`}); !strings.Contains(r.HTML(time.Now(), ""), "The list is empty.") {
		t.Fatal("empty")
	}
	// many records: the first ones, and it says so
	r = reportOf(t, map[string]any{"json": `[{"a":1},{"a":2},{"a":3}]`, "max_rows": 2})
	if len(r.Rows) != 2 || !strings.Contains(r.summary(), "showing the first 2") {
		t.Fatal(r.summary())
	}
	for _, bad := range []map[string]any{{"json": "nope"}, {"json": ""}, {}, {"json": "[]", "layout": "grid"}} {
		if _, err := parseReport(args(bad)); err == nil {
			t.Errorf("%v should be refused", bad)
		}
	}
}

// The tool saves both files and returns the page (or the Markdown).
func TestReportToolSavesBoth(t *testing.T) {
	b := New(Config{})
	root := t.TempDir()
	b.SetRoot(root)
	out, err := reportTool(context.Background(), b, args{"json": `[{"a": 1}]`, "title": "Mine", "path": "out/rep"})
	if err != nil || !strings.Contains(out, ReportMarker) || !strings.Contains(out, "saved as out/rep.html and .md") {
		t.Fatalf("%v %.200s", err, out)
	}
	for _, f := range []string{"out/rep.html", "out/rep.md"} {
		if _, err := os.Stat(filepath.Join(root, f)); err != nil {
			t.Fatalf("%s not saved", f)
		}
	}
	md, err := reportTool(context.Background(), b, args{"json": `[{"a": 1}]`, "format": "markdown", "path": "out/rep2"})
	if err != nil || !strings.HasPrefix(md, "# Report") {
		t.Fatalf("%v %q", err, md)
	}
}
