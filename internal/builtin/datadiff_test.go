package builtin

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDataDiff(t *testing.T) {
	b, root := box(t)
	writeFiles(t, root, map[string]string{
		"yesterday.csv": "id,name,price,updated\n1,Tea,4.50,mon\n2,Cake,6,mon\n3,Scone,3,mon\n",
		"today.json":    `{"data": {"items": [{"id": 1, "name": "Tea ", "price": 4.5, "updated": "tue"}, {"id": "2", "name": "Cake", "price": 6.5, "updated": "tue"}, {"id": 4, "name": "Pie", "price": 5, "updated": "tue"}]}}`,
	})
	// CSV against JSON: ids and prices match as numbers, "Tea " as "Tea"
	out := call(t, b, "data_diff", map[string]any{"before_path": "yesterday.csv", "after_path": "today.json", "rows_path": "data.items", "key": []any{"id"}, "ignore": []any{"updated"}})
	if !strings.HasPrefix(out, "1 added, 1 removed, 1 changed, 1 unchanged (3 rows before, 3 after, compared by id).") ||
		!strings.Contains(out, "Added:\n- {\"id\":4,") || !strings.Contains(out, "Removed:\n- {\"id\":3,") ||
		!strings.Contains(out, "Changed:\n- 2: price 6 → 6.5") {
		t.Fatalf("got:\n%s", out)
	}

	var d DataDiff
	before := []any{map[string]any{"sku": "A", "shop": 1, "qty": 2}, map[string]any{"sku": "A", "shop": 2, "qty": 5}}
	after := `[{"sku": "A", "shop": 1, "qty": 3}, {"sku": "A", "shop": 2, "qty": 5}]`
	if err := json.Unmarshal([]byte(call(t, b, "data_diff", map[string]any{"before": before, "after": after, "key": "sku, shop", "format": "json"})), &d); err != nil {
		t.Fatal(err)
	}
	if d.ChangedCount != 1 || d.Unchanged != 1 || d.Changed[0].Changes[0].Field != "qty" {
		t.Fatalf("%+v", d)
	}
	if k, _ := d.Changed[0].Key.(map[string]any); k["sku"] != "A" || k["shop"] != 1.0 {
		t.Fatalf("key %+v", d.Changed[0].Key)
	}

	// exact: "Tea " differs from "Tea"
	out = call(t, b, "data_diff", map[string]any{"before": `[{"id":1,"n":"Tea"}]`, "after": `[{"id":1,"n":"Tea "}]`, "key": "id", "exact": true})
	if !strings.Contains(out, `- 1: n "Tea" → "Tea "`) {
		t.Fatalf("exact:\n%s", out)
	}
	// no key: whole rows, with repeats counted
	out = call(t, b, "data_diff", map[string]any{"before": `[1, 2, 2]`, "after": `[2, 3]`})
	if !strings.HasPrefix(out, "1 added, 2 removed, 0 changed, 1 unchanged") || !strings.Contains(out, "Note: no key") {
		t.Fatalf("no key:\n%s", out)
	}
	// repeated keys are noted; max_rows cuts the lists
	out = call(t, b, "data_diff", map[string]any{"before": `[]`, "after": `[{"id":1},{"id":1},{"id":2},{"id":3}]`, "key": "id", "max_rows": 1})
	if !strings.Contains(out, "- … and 2 more") || !strings.Contains(out, "after has 1 rows whose key repeats") {
		t.Fatalf("dups:\n%s", out)
	}
	for _, c := range []struct {
		a    map[string]any
		want string
	}{
		{map[string]any{"after": "[]"}, "give before"},
		{map[string]any{"before": "[]", "after": `{"a":1}`}, "after is an object, not a list of rows"},
		{map[string]any{"before": "[1]", "after": "[]", "key": "id"}, "before row 1 is not an object"},
		{map[string]any{"before": `[{"x":1}]`, "after": "[]", "key": "id"}, `before row 1 has no "id"`},
		{map[string]any{"before": "[]", "after": "{", "key": "id"}, "after is not JSON"},
		{map[string]any{"before": "[]", "after": `{"a":{}}`, "rows_path": "a.b"}, "nothing at rows_path"},
	} {
		if err := callErr(t, b, "data_diff", c.a); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.a, err, c.want)
		}
	}
}
