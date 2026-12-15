package builtin

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSpreadsheetWriteAndRead(t *testing.T) {
	b, root := box(t)
	writeFiles(t, root, map[string]string{
		"data/orders.csv":   "id,customer,total,placed\n1,Ada,12.50,2026-12-15\n2,\"Grace, Hopper\",7,2026-12-16T09:30\n",
		"data/people.jsonl": "{\"name\":\"Ada\",\"born\":1815,\"tags\":[\"math\"]}\n{\"name\":\"Alan\",\"born\":1912,\"extra\":true}\n",
	})
	out := call(t, b, "spreadsheet", map[string]any{"action": "write", "out": "reports/summary", "sheets": []any{
		map[string]any{"data_path": "data/orders.csv"},
		map[string]any{"name": "People", "data_path": "data/people.jsonl"},
		map[string]any{"name": "Calc", "rows": []any{[]any{1, 2, "=A1+B1"}, []any{"=not a formula"}}, "columns": []any{"a", "b", "sum"}},
	}})
	if !strings.Contains(out, "Wrote reports/summary.xlsx") || !strings.Contains(out, "orders (2 rows, 4 columns)") || !strings.Contains(out, "People (2 rows, 4 columns)") {
		t.Fatal(out)
	}

	out = call(t, b, "spreadsheet", map[string]any{"action": "sheets", "path": "reports/summary.xlsx"})
	if !strings.Contains(out, "3 sheets") || !strings.Contains(out, "- orders: A1:D3, 3 rows × 4 columns; first row: id | customer | total | placed") || !strings.Contains(out, "People: A1:D3") {
		t.Fatal(out)
	}

	var r SheetRead
	if err := json.Unmarshal([]byte(call(t, b, "spreadsheet", map[string]any{"path": "reports/summary.xlsx", "format": "json"})), &r); err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.Columns, ",") != "id,customer,total,placed" || r.TotalRows != 2 {
		t.Fatalf("%+v", r)
	}
	row := r.Rows[1].(map[string]any)
	if row["customer"] != "Grace, Hopper" || row["total"] != 7.0 || row["placed"] != "2026-12-16T09:30:00" {
		t.Fatalf("row %v", row)
	}
	if r.Rows[0].(map[string]any)["placed"] != "2026-12-15" {
		t.Fatalf("a date without a time: %v", r.Rows[0])
	}

	// JSON Lines keep their key order; nested values become JSON text.
	var p SheetRead
	_ = json.Unmarshal([]byte(call(t, b, "spreadsheet", map[string]any{"path": "reports/summary.xlsx", "sheet": "people", "format": "json"})), &p)
	if strings.Join(p.Columns, ",") != "name,born,tags,extra" || p.Rows[0].(map[string]any)["tags"] != `["math"]` {
		t.Fatalf("%+v", p)
	}

	// Without formulas on write, text starting with = stays text: read
	// without formulas, a real formula (no cached value) would be empty.
	out = call(t, b, "spreadsheet", map[string]any{"path": "reports/summary.xlsx", "sheet": "Calc"})
	if !strings.Contains(out, "| 1 | 2 | =A1+B1 |") || !strings.Contains(out, "| =not a formula |") {
		t.Fatalf("= text must stay text:\n%s", out)
	}

	// A range without a header gives lists.
	out = call(t, b, "spreadsheet", map[string]any{"path": "reports/summary.xlsx", "range": "B2:C3", "header": false})
	if !strings.Contains(out, "B2:C3: 2 rows") || !strings.Contains(out, "Ada\t12.5") {
		t.Fatal(out)
	}
}

func TestSpreadsheetFormulasAndOrder(t *testing.T) {
	b, _ := box(t)
	call(t, b, "spreadsheet", map[string]any{"action": "write", "out": "f.xlsx", "formulas": true, "sheet": "S",
		"rows": `[{"z": 1, "a": 2, "sum": "=A2+B2"}]`})
	out := call(t, b, "spreadsheet", map[string]any{"path": "f.xlsx", "formulas": true})
	if !strings.Contains(out, "| z | a | sum |") || !strings.Contains(out, "| 1 | 2 | =A2+B2 |") {
		t.Fatal(out)
	}
	// Read without formulas, a formula with no saved result is empty.
	out = call(t, b, "spreadsheet", map[string]any{"path": "f.xlsx"})
	if !strings.Contains(out, "| 1 | 2 |  |") {
		t.Fatal(out)
	}
}

func TestSpreadsheetErrors(t *testing.T) {
	b, root := box(t)
	writeFiles(t, root, map[string]string{"x.xls": "old", "d.csv": "a\n1\n"})
	call(t, b, "spreadsheet", map[string]any{"action": "write", "out": "one.xlsx", "rows": []any{map[string]any{"a": 1}}})
	for _, c := range []struct {
		a    map[string]any
		want string
	}{
		{map[string]any{"path": "x.xls"}, "old binary Excel format"},
		{map[string]any{"path": "d.csv"}, "text file"},
		{map[string]any{"path": "README.md"}, "not an Excel workbook"},
		{map[string]any{"path": "one.xlsx", "sheet": "Nope"}, `no sheet "Nope"; its sheets: Sheet1`},
		{map[string]any{"path": "one.xlsx", "range": "Q0"}, "is not a range"},
		{map[string]any{"path": "../one.xlsx"}, ""},
		{map[string]any{"action": "write", "out": "one.xlsx", "rows": []any{}}, "exists"},
		{map[string]any{"action": "write", "rows": []any{}}, "out is required"},
		{map[string]any{"action": "write", "out": "two.xlsx"}, "give rows"},
		{map[string]any{"action": "write", "out": "two.xlsx", "rows": []any{map[string]any{"a": 1}, []any{1}}}, "use one kind"},
		{map[string]any{"action": "write", "out": "two.xlsx", "sheet": "a/b", "rows": []any{}}, "does not allow"},
		{map[string]any{"action": "delete"}, "action must be"},
	} {
		err := callErr(t, b, "spreadsheet", c.a)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: got %v, want %q", c.a, err, c.want)
		}
	}
}

func TestKeyOrder(t *testing.T) {
	for in, want := range map[string]string{
		`[{"b":1,"a":{"x":1,"y":[1,{"q":2}]},"c":2},{"d":3,"b":4}]`: "b,a,c,d",
		"{\"n\":1,\"m\":2}\n{\"o\":3}\n":                            "n,m,o",
		`[]`:                                                        "",
		`not json`:                                                  "",
	} {
		if got := strings.Join(keyOrder([]byte(in)), ","); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
