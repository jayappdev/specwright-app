package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codegen/internal/bus"
	"codegen/internal/trace"
)

// waitType waits for an event of a type (any run).
func waitType(t *testing.T, ch <-chan bus.Event, typ string) bus.Event {
	t.Helper()
	to := time.After(10 * time.Second)
	for {
		select {
		case e := <-ch:
			if e.Type == typ {
				return e
			}
		case <-to:
			t.Fatalf("timed out waiting for %s", typ)
		}
	}
}

func TestImplementQueue(t *testing.T) {
	h, ws := newHub(t)
	specKitReady(t, h)
	write := func(rel, s string) {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".specify/feature.json", `{"feature_directory": "specs/001-alerts"}`)
	write("specs/001-alerts/spec.md", "# Alerts\n\n- **FR-001**: WHEN a price moves, THE SYSTEM SHALL alert the owner.\n- **FR-002**: THE SYSTEM SHALL keep alerts for 30 days.\n")
	write("specs/001-alerts/plan.md", "# Plan\n\n## Design Elements\n\n### DES-001: Watcher\n\n- **Satisfies**: FR-001\n- **Where**: src/watcher.go\n\n## Storage\n\nA table of alerts, partitioned by month.\n")
	write("specs/001-alerts/tasks.md", "# Tasks\n\n## Phase 1: Setup\n\n- [X] T001 Create the project\n\n## Phase 3: User Story 1\n\n- [ ] T010 [US1] [FR-001] Watcher test in tests/watcher_test.go\n- [ ] T011 [US1] [DES-001] Implement the watcher\n- [ ] T012 [US1] [FR-002] Keep alerts 30 days\n")

	// every step before Implement approved
	h.mu.Lock()
	impl := h.wf.Index("implement")
	for i := 0; i < impl; i++ {
		h.wf.Steps[i].Status = "done"
	}
	h.wf.Steps[impl].Input = "all tasks"
	h.mu.Unlock()

	v, err := h.StepQueue("implement")
	if err != nil || !v.Supported || v.On || v.Mode != "item" || len(v.Items) != 4 || v.Items[0].State != trace.Done || v.Items[1].State != trace.Queued {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := h.SetStepQueue("plan", true, ""); err == nil {
		t.Fatal("only Implement runs as a queue for now")
	}
	if v, err = h.SetStepQueue("implement", true, "batch"); err != nil || !v.On || v.Mode != "batch" {
		t.Fatal(v, err)
	}

	// batch: every open task runs, one run each, and waits for review
	ch, unsub := h.Bus.Subscribe(8192, nil)
	defer unsub()
	if _, err := h.RunStep("implement"); err != nil { // the Run button starts the queue
		t.Fatal(err)
	}
	var prompts []string
	to := time.After(20 * time.Second)
wait:
	for {
		select {
		case e := <-ch:
			if e.Type == "prompt.compose" {
				prompts = append(prompts, e.Data["prompt"].(string))
			}
			if e.Type == "queue.stopped" {
				break wait
			}
		case <-to:
			t.Fatal("the queue did not end")
		}
	}
	if len(prompts) != 3 {
		t.Fatalf("one run per open task, got %d", len(prompts))
	}
	p := prompts[1] // T011: the watcher, through DES-001
	for _, want := range []string{"You implement ONLY T011", "T011 — Implement the watcher", "- FR-001: WHEN a price moves, THE SYSTEM SHALL alert the owner.", "## Design: plan.md › Plan › Design Elements › DES-001: Watcher", "src/watcher.go", "T010 (not done)", "spec_index"} {
		if !strings.Contains(p, want) {
			t.Errorf("missing %q in the item prompt", want)
		}
	}
	if strings.Contains(p, "partitioned by month") || strings.Contains(p, "/speckit-implement all tasks") {
		t.Error("an item run is not given the rest of the documents, nor the whole-list command")
	}
	v, _ = h.StepQueue("implement")
	if v.Running || v.Complete || v.Open != 3 || v.Items[1].State != trace.Review || v.Items[1].Runs != 1 || v.Items[1].Run == "" {
		t.Fatalf("%+v", v)
	}
	if err := h.ApproveQueue("implement"); err == nil || !strings.Contains(err.Error(), "3 items still open") {
		t.Fatal(err)
	}
	if _, err := h.QueueItemAction("implement", "T012", "waive", ""); err == nil {
		t.Fatal("a waiver needs a reason")
	}
	if _, err := h.QueueItemAction("implement", "T012", "waive", "moved to the next release"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.QueueItemAction("implement", "T010", "accept", ""); err != nil {
		t.Fatal(err)
	}
	v, _ = h.QueueItemAction("implement", "T011", "redo", "use a ticker, not a loop")
	if v.Items[2].State != trace.Queued || v.Items[2].Note != "use a ticker, not a loop" {
		t.Fatalf("%+v", v.Items[2])
	}

	// item mode: T011 runs again with the feedback, and waits at its gate
	if _, err := h.SetStepQueue("implement", true, "item"); err != nil {
		t.Fatal(err)
	}
	if err := h.RunQueue("implement"); err != nil {
		t.Fatal(err)
	}
	var run string
	for run == "" {
		e := waitType(t, ch, "gate.wait")
		run = e.RunID
	}
	if v, _ = h.StepQueue("implement"); v.Items[2].State != trace.Review || !v.Running {
		t.Fatalf("%+v", v)
	}
	if err := h.Decide(run, "approve", ""); err != nil {
		t.Fatal(err)
	}
	waitType(t, ch, "queue.stopped")
	v, _ = h.StepQueue("implement")
	if !v.Complete || v.Items[2].State != trace.Done || v.Items[2].Runs != 2 || v.Items[3].State != trace.Waived {
		t.Fatalf("%+v", v)
	}
	if err := h.ApproveQueue("implement"); err != nil {
		t.Fatal(err)
	}
	wf, _ := h.Workflow()
	if wf.Steps[impl].Status != "done" {
		t.Fatal(wf.Steps[impl].Status)
	}
	// the states are kept in trace.json
	b, _ := os.ReadFile(filepath.Join(ws, "specs/001-alerts/trace.json"))
	if !strings.Contains(string(b), `"state": "waived"`) || !strings.Contains(string(b), `"note": "moved to the next release"`) {
		t.Fatal(string(b))
	}
	// a task whose text changes is queued again
	write("specs/001-alerts/tasks.md", "# Tasks\n\n## Phase 1: Setup\n\n- [X] T001 Create the project\n\n## Phase 3: User Story 1\n\n- [ ] T010 [US1] [FR-001] Watcher test in tests/watcher_test.go, with a price feed stub\n- [ ] T011 [US1] [DES-001] Implement the watcher\n- [ ] T012 [US1] [FR-002] Keep alerts 30 days\n")
	if v, _ = h.StepQueue("implement"); v.Items[1].State != trace.Queued || !strings.HasPrefix(v.Items[1].Note, "changed since") {
		t.Fatalf("%+v", v.Items[1])
	}
}
