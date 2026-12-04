package builtin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONataTool(t *testing.T) {
	b, root := box(t)
	orders := `{"orders": [{"id": "A-1", "region": "EU", "status": "open", "total": 120.5},
	  {"id": "A-2", "region": "US", "status": "closed", "total": 80},
	  {"id": "A-3", "region": "EU", "status": "open", "total": 40}]}`
	if out := call(t, b, "jsonata", map[string]any{"expression": "$sum(orders[status = \"open\"].total)", "json": orders}); out != "160.5" {
		t.Fatal(out)
	}
	if out := call(t, b, "jsonata", map[string]any{"expression": "orders{region: $sum(total)}", "json": orders}); !strings.Contains(out, `"EU": 160.5`) {
		t.Fatal(out)
	}
	// a file of the project, and JSON lines
	_ = os.WriteFile(filepath.Join(root, "orders.json"), []byte(orders), 0o644)
	if out := call(t, b, "jsonata", map[string]any{"expression": "orders^(>total)[0].id", "path": "orders.json"}); out != "A-1" {
		t.Fatal(out)
	}
	_ = os.WriteFile(filepath.Join(root, "rows.jsonl"), []byte(`{"n":1}`+"\n"+`{"n":2}`+"\n"), 0o644)
	if out := call(t, b, "jsonata", map[string]any{"expression": "$sum($.n)", "path": "rows.jsonl"}); out != "3" {
		t.Fatal(out)
	}
	// nothing matched; a long result is cut, saying so
	if out := call(t, b, "jsonata", map[string]any{"expression": "orders[region = \"MOON\"]", "json": orders}); !strings.HasPrefix(out, "No match") {
		t.Fatal(out)
	}
	if out := call(t, b, "jsonata", map[string]any{"expression": "orders", "json": orders, "max_chars": 200}); !strings.Contains(out, "cut at 200") {
		t.Fatal(out)
	}
	// mistakes say what is wrong
	for _, a := range []map[string]any{
		{"json": orders},
		{"expression": "orders[", "json": orders},
		{"expression": "$", "json": "not json"},
		{"expression": "$"},
		{"expression": "$", "path": "../outside.json"},
	} {
		if _, err := b.Call(context.Background(), "jsonata", a); err == nil {
			t.Fatalf("%v: an error", a)
		}
	}
}
