package store

import (
	"testing"
	"time"
)

func TestLedgerEntriesReadsOnlyNewRows(t *testing.T) {
	s, err := openForTest(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if s.db == nil {
		t.Skip("no database")
	}
	add := func(id string) {
		if err := s.Ledger(LedgerEntry{At: time.Now(), RunID: id}); err != nil {
			t.Fatal(err)
		}
	}
	ids := func() (out []string) {
		es, err := s.LedgerEntries()
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			out = append(out, e.RunID)
		}
		return out
	}
	add("a")
	add("b")
	if got := ids(); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("first read = %v", got)
	}
	// what a caller does with its copy does not reach the cache
	es, _ := s.LedgerEntries()
	es[0].RunID = "changed"
	add("c")
	if got := ids(); len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Fatalf("after one more = %v", got)
	}
	// the history replaced by fewer rows: read again from the start
	if _, err := s.db.Exec(`DELETE FROM usage WHERE run_id IN ('b','c')`); err != nil {
		t.Fatal(err)
	}
	if got := ids(); len(got) != 1 || got[0] != "a" {
		t.Fatalf("after the history shrank = %v", got)
	}
}
