package dashboard

import (
	"os"
	"testing"
	"time"
)

func TestRunsKeptNewestFirst(t *testing.T) {
	root := t.TempDir()
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	for i := 0; i < maxRuns+3; i++ {
		r := Run{ID: NewRunID(at.Add(time.Duration(i) * time.Second)), Dashboard: "ops", At: at, Why: "Run again",
			Flows: []RunFlow{{Flow: "tickets", Name: "Tickets", Run: "r1"}}}
		if err := SaveRun(root, r); err != nil {
			t.Fatal(err)
		}
	}
	runs := Runs(root, "ops")
	if len(runs) != maxRuns || runs[0].ID < runs[1].ID {
		t.Fatalf("%d runs, newest first: %s %s", len(runs), runs[0].ID, runs[1].ID)
	}
	if _, err := LoadRun(root, "ops", runs[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRun(root, "ops", "../x"); err == nil {
		t.Fatal("a bad id is refused")
	}
	if SaveRun(root, Run{ID: "x", Dashboard: "ops"}) == nil {
		t.Fatal("a bad id is not saved")
	}
	RemoveExtras(root, "ops")
	if _, err := os.Stat(runsDir(root, "ops")); !os.IsNotExist(err) {
		t.Fatal("deleting a dashboard removes its runs")
	}
}

func TestRunOf(t *testing.T) {
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	hist := []Record{{Run: "later", At: at.Add(2 * time.Hour)}, {Run: "mine", At: at.Add(time.Minute)}, {Run: "before", At: at.Add(-time.Hour)}}
	r := &Run{At: at, Flows: []RunFlow{{Run: "mine"}}}
	if got := r.RunOf(hist); got == nil || got.Run != "mine" {
		t.Fatalf("its own run's result: %+v", got)
	}
	r.Flows = []RunFlow{{Run: "failed"}}
	if got := r.RunOf(hist); got == nil || got.Run != "before" {
		t.Fatalf("else what it showed then: %+v", got)
	}
	if got := r.RunOf(hist[:2]); got != nil {
		t.Fatal("nothing from before it")
	}
}
