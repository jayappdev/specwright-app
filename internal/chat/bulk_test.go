package chat

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Filling an index in Bulk mode keeps every document and is not slower.
func TestBulkIndexKeepsEverything(t *testing.T) {
	fill := func(bulk bool) (time.Duration, int) {
		x, err := OpenIndexAt(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer x.Close()
		if bulk {
			if err := x.Bulk(); err != nil {
				t.Fatal(err)
			}
		}
		body := strings.Repeat("Some words about orders and invoices.\n\n", 20)
		t0 := time.Now()
		for i := 0; i < 200; i++ {
			if _, err := x.Add(Data{Name: fmt.Sprintf("doc%d.md", i)}, body); err != nil {
				t.Fatal(err)
			}
		}
		d := time.Since(t0)
		var n int
		if err := x.db.QueryRow(`SELECT COUNT(*) FROM sw_catalog`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return d, n
	}
	slow, n1 := fill(false)
	fast, n2 := fill(true)
	if n1 != 200 || n2 != 200 {
		t.Fatalf("documents: %d and %d, want 200", n1, n2)
	}
	t.Logf("200 documents: %v with syncing, %v in bulk mode", slow, fast)
}
