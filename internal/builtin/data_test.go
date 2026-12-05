package builtin

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQueryData(t *testing.T) {
	b, root := box(t)
	// an SQLite database
	db, err := sql.Open("sqlite", filepath.Join(root, "shop.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`CREATE TABLE orders (id INTEGER, region TEXT, total REAL)`,
		`INSERT INTO orders VALUES (1,'EU',10.5),(2,'US',20),(3,'EU',4.5)`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	before, _ := os.ReadFile(filepath.Join(root, "shop.db"))
	if out := call(t, b, "query_data", map[string]any{"source": "shop.db"}); !strings.Contains(out, "orders (table, 3 rows): id INTEGER, region TEXT, total REAL") {
		t.Fatal(out)
	}
	out := call(t, b, "query_data", map[string]any{"source": "shop.db", "sql": "SELECT region, sum(total) AS t FROM orders GROUP BY region ORDER BY t DESC"})
	if !strings.Contains(out, `"region": "EU"`) || !strings.Contains(out, `"t": 20`) || !strings.Contains(out, `"count": 2`) {
		t.Fatal(out)
	}
	// read-only: no writes, and the file is unchanged
	if _, err := b.Call(context.Background(), "query_data", map[string]any{"source": "shop.db", "sql": "DELETE FROM orders"}); err == nil {
		t.Fatal("a write must be refused")
	}
	if after, _ := os.ReadFile(filepath.Join(root, "shop.db")); string(after) != string(before) {
		t.Fatal("the database changed")
	}
	// a folder of CSV and JSON-lines files: one table each
	_ = os.MkdirAll(filepath.Join(root, "data"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "data", "sales.csv"), []byte("region,amount\nEU,5\nUS,7\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "data", "people.jsonl"), []byte(`{"name":"Ana","age":31}`+"\n"+`{"name":"Bo","age":40}`+"\n"), 0o644)
	if out := call(t, b, "query_data", map[string]any{"source": "data"}); !strings.Contains(out, "sales") || !strings.Contains(out, "people") {
		t.Fatal(out)
	}
	out = call(t, b, "query_data", map[string]any{"source": "data/sales.csv", "sql": "SELECT sum(amount) AS s FROM sales"})
	if !strings.Contains(out, `"s": 12`) {
		t.Fatal(out)
	}
	// outside the project, or not data
	if _, err := b.Call(context.Background(), "query_data", map[string]any{"source": "../x.db"}); err == nil {
		t.Fatal("outside the workspace")
	}
	if _, err := b.Call(context.Background(), "query_data", map[string]any{"source": "README.md"}); err == nil {
		t.Fatal("not data")
	}
}
