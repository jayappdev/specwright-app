package store

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/bus"
)

func TestAppendKeepsFileOpenAndIndexesInBatches(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !s.HasDB() {
		t.Skip("no database")
	}
	if err := s.SaveRun(Run{ID: "r1", Workspace: "/w", Started: time.Now(), State: "running"}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if err := s.Append(bus.Event{Seq: i, RunID: "r1", Type: "model.text", Summary: "zebra crossing"}); err != nil {
			t.Fatal(err)
		}
	}
	s.mu.Lock()
	open := s.files["r1"] != nil
	s.mu.Unlock()
	if !open {
		t.Fatal("a running run's file should stay open")
	}
	// a search right after the appends sees them (it writes the batch first)
	hits, err := s.Search("", "zebra", 10)
	if err != nil || len(hits) == 0 {
		t.Fatalf("search: %v, %d hits", err, len(hits))
	}
	if err := s.Append(bus.Event{Seq: 4, RunID: "r1", Type: "run.end", Summary: "done"}); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	open = s.files["r1"] != nil
	s.mu.Unlock()
	if open {
		t.Fatal("the file should close when the run ends")
	}
	evs, err := s.Events("r1")
	if err != nil || len(evs) != 4 {
		t.Fatalf("events: %v, %d", err, len(evs))
	}
}

func TestAppendRedactsOnlyWhatTheBusDidNot(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Redactor().Add("hunter2-secret")
	_ = s.Append(bus.Event{Seq: 1, RunID: "r2", Type: "x", Summary: "pw hunter2-secret"})
	evs, _ := s.Events("r2")
	if len(evs) != 1 || strings.Contains(evs[0].Summary, "hunter2-secret") {
		t.Fatalf("not redacted: %+v", evs)
	}
}
