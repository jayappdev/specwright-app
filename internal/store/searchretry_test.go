package store

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"workflowstudio/internal/bus"
)

// A batch the database refuses (busy, on a loaded machine) is tried again
// instead of lost; after searchTries failures it is given up and reported.
func TestSearchBatchRetries(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var mu sync.Mutex
	var reported []string
	s.SetOnWriteError(func(op string, err error) { mu.Lock(); reported = append(reported, op+": "+err.Error()); mu.Unlock() })

	fail := 2 // read and written under the queue's lock, as flushSearch calls it
	s.setSearchWriter(func(s *Store, rows []searchRow) error {
		if fail > 0 {
			fail--
			return errors.New("database is locked (5) (SQLITE_BUSY)")
		}
		return writeSearchRows(s, rows)
	})
	_ = s.SaveRun(Run{ID: "r1", Workspace: "/w", State: "done", Title: "t", Started: time.Now()})
	_ = s.Append(bus.Event{RunID: "r1", Type: "model.text", Data: map[string]any{"text": "zanzibar pricing"}})
	deadline := time.Now().Add(5 * time.Second)
	for {
		hits, _ := s.Search("/w", "zanzibar", 10)
		if len(hits) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the event was never indexed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	if len(reported) != 0 {
		t.Fatalf("a retried failure was reported: %v", reported)
	}
	mu.Unlock()

	// a database that keeps refusing: given up and reported once
	s.setSearchWriter(func(*Store, []searchRow) error { return errors.New("disk I/O error") })
	_ = s.Append(bus.Event{RunID: "r1", Type: "model.text", Data: map[string]any{"text": "lost words"}})
	for i := 0; i < searchTries; i++ {
		s.flushSearch()
	}
	mu.Lock()
	defer mu.Unlock()
	if len(reported) != 1 || !strings.Contains(reported[0], "index 1 event for search: disk I/O error") {
		t.Fatalf("reported %v", reported)
	}
}
