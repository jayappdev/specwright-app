package core

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/trace"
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

func TestPhaseTracking(t *testing.T) {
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
	write("specs/001-alerts/spec.md", "# Alerts\n\n- **FR-001**: WHEN a price moves, THE SYSTEM SHALL alert the owner.\n- **FR-002**: the system shall keep alerts for 30 days.\n")
	write("specs/001-alerts/plan.md", "# Plan\n\n## Design Elements\n\n### DES-001: Watcher\n\n- **Satisfies**: FR-001\n- **Where**: src/watcher.go\n\n## Storage\n\nA table of alerts, partitioned by month.\n")
	write("specs/001-alerts/tasks.md", "# Tasks\n\n## Phase 1: Setup\n\n- [X] T001 Create the project\n\n## Phase 3: User Story 1\n\n- [ ] T010 [US1] [FR-001] Watcher test in tests/watcher_test.go\n- [ ] T011 [US1] [DES-001] Implement the watcher\n- [ ] T012 [US1] [FR-002] Keep alerts 30 days\n")
	h.mu.Lock()
	impl := h.wf.Index("implement")
	for i := 0; i < impl; i++ {
		h.wf.Steps[i].Status = "done"
	}
	h.wf.Steps[impl].Input = "all tasks"
	h.mu.Unlock()

	// Clarify, Plan, Tasks: the requirements, decided by their checks
	state := func(step, id string) StepQueueItem {
		v, err := h.StepQueue(step)
		if err != nil || v.Error != "" {
			t.Fatal(err, v.Error)
		}
		for _, x := range v.Items {
			if x.ID == id {
				return x
			}
		}
		t.Fatalf("no %s in %s", id, step)
		return StepQueueItem{}
	}
	if x := state("clarify", "FR-001"); x.State != trace.Done || x.By != "the check" {
		t.Fatalf("%+v", x)
	}
	if x := state("clarify", "FR-002"); x.State != trace.Queued || !strings.Contains(x.Note, "capitals") {
		t.Fatalf("%+v", x)
	}
	if x := state("plan", "FR-002"); x.State != trace.Queued || x.Note != "no design element satisfies it" {
		t.Fatalf("%+v", x)
	}
	if x := state("tasks", "FR-002"); x.State != trace.Queued || x.Note != "no test task" {
		t.Fatalf("%+v", x)
	}
	if x := state("tasks", "FR-001"); x.State != trace.Done {
		t.Fatalf("%+v", x)
	}
	// the phase rule
	if err := h.ApproveQueue("plan"); err == nil || !strings.Contains(err.Error(), "1 requirement still open in plan") {
		t.Fatal(err)
	}
	if _, err := h.QueueItemAction("plan", "FR-002", "accept", ""); err == nil {
		t.Fatal("a check decides a requirement")
	}
	if _, err := h.QueueItemAction("plan", "FR-002", "waive", "kept in the existing store"); err != nil {
		t.Fatal(err)
	}
	if err := h.ApproveQueue("plan"); err != nil {
		t.Fatal(err)
	}
	// fixing the spec closes the item by itself
	if _, err := h.FixRequirementCase("", nil); err != nil {
		t.Fatal(err)
	}
	if x := state("clarify", "FR-002"); x.State != trace.Done {
		t.Fatalf("%+v", x)
	}

	// Implement: the phase's own run tracks every open task; the gate waits for them
	ch, unsub := h.Bus.Subscribe(8192, nil)
	defer unsub()
	h.mu.Lock()
	for i := 0; i < impl; i++ {
		h.wf.Steps[i].Status = "done"
	}
	h.mu.Unlock()
	if _, err := h.SetStepQueue("implement", "requirement", false); err != nil {
		t.Fatal(err)
	}
	listed := captureListTools(h)
	defer func() {
		got := listed()
		for _, l := range got {
			if !slices.Equal(l, extension.SpecTools) {
				t.Errorf("an Implement run does not list the spec tools: %v", got)
			}
		}
		if len(got) == 0 {
			t.Error("no Implement run started")
		}
	}()
	id, err := h.RunStep("implement")
	if err != nil {
		t.Fatal(err)
	}
	e := waitFor(t, ch, id, "prompt.compose")
	if p := e.Data["prompt"].(string); !strings.Contains(p, "spec_report") || !strings.Contains(p, "skip the ones already ticked") {
		t.Fatal("Implement is told to report each task")
	}
	waitFor(t, ch, id, "gate.wait")
	if x := state("implement", "T010"); x.State != trace.Queued || x.Note != "the run did not finish it" || x.Run != id {
		t.Fatalf("%+v", x)
	}
	if x := state("implement", "T001"); x.State != trace.Done {
		t.Fatalf("ticked before: %+v", x)
	}
	// the run reports one task verified (it is still the active run, at its gate)
	if _, err := h.SpecReport(context.Background(), builtin.SpecReportArgs{Item: "T010", Outcome: "done", Verified: true, Evidence: "go test: 3 passed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SpecReport(context.Background(), builtin.SpecReportArgs{Item: "T999", Outcome: "done"}); err == nil {
		t.Fatal("only the run's own tasks")
	}
	if x := state("implement", "T010"); x.State != trace.Review || !x.Verified || x.Evidence != "go test: 3 passed" {
		t.Fatalf("%+v", x)
	}
	if err := h.Decide(id, "approve", ""); err == nil || !strings.Contains(err.Error(), "3 tasks still open in implement") {
		t.Fatal(err)
	}
	if _, err := h.QueueItemAction("implement", "T010", "accept", ""); err != nil {
		t.Fatal(err)
	}
	_ = h.Decide(id, "reject", "")
	waitFor(t, ch, id, "run.end")

	// open items, one run per requirement: T011 (FR-001, through DES-001), then T012 (FR-002)
	if _, err := h.QueueItemAction("implement", "T011", "redo", "use a ticker, not a loop"); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.wf.Steps[impl].Status = "paused"
	h.mu.Unlock()
	if err := h.RunQueue("implement"); err != nil {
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
			t.Fatal("the open items did not end")
		}
	}
	if len(prompts) != 2 {
		t.Fatalf("one run per requirement, got %d", len(prompts))
	}
	for _, want := range []string{"Implement only these tasks", "- T011: Implement the watcher", "use a ticker, not a loop", "- FR-001: WHEN a price moves", "DES-001: Watcher", "spec_report"} {
		if !strings.Contains(prompts[0], want) {
			t.Errorf("missing %q in the first scoped prompt", want)
		}
	}
	if strings.Contains(prompts[0], "T012:") || strings.Contains(prompts[0], "partitioned by month") {
		t.Error("a scoped run gets only its items and their links")
	}
	if x := state("implement", "T011"); x.State != trace.Queued || x.Runs != 2 {
		t.Fatalf("not reported, so still open after its second run: %+v", x)
	}
	for _, id := range []string{"T011", "T012"} {
		if _, err := h.QueueItemAction("implement", id, "waive", "next release"); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.ApproveQueue("implement"); err != nil {
		t.Fatal(err)
	}
	if wf, _ := h.Workflow(); wf.Steps[impl].Status != "done" {
		t.Fatal(wf.Steps[impl].Status)
	}
	b, _ := os.ReadFile(filepath.Join(ws, "specs/001-alerts/trace.json"))
	if !strings.Contains(string(b), `"evidence": "go test: 3 passed"`) || !strings.Contains(string(b), `"clarify"`) {
		t.Fatal(string(b))
	}

	// Verify (after Implement): each requirement's tests, reported; a verified one is done by itself
	id, err = h.RunStep("verify")
	if err != nil {
		t.Fatal(err)
	}
	e = waitFor(t, ch, id, "prompt.compose")
	if p := e.Data["prompt"].(string); !strings.Contains(p, "/flowwright.verify") || !strings.Contains(p, "- FR-001: WHEN a price moves") || !strings.Contains(p, "tests: T010") {
		t.Fatal("Verify lists each requirement with its tests")
	}
	waitFor(t, ch, id, "gate.wait")
	// verified only by named tests, at the constitution's minimum coverage (enforced, not asked)
	ctx := context.Background()
	if msg, err := h.SpecReport(ctx, builtin.SpecReportArgs{Item: "FR-001", Outcome: "done", Verified: true, Evidence: "go test ./...: 5 passed", Coverage: -1}); err != nil ||
		!strings.Contains(msg, "not verified: no tests were named") {
		t.Fatal(msg, err)
	}
	if x := state("verify", "FR-001"); x.State != trace.Failed {
		t.Fatalf("%+v", x)
	}
	if err := os.WriteFile(filepath.Join(h.specDir(), ".specify", "memory", "constitution.md"), []byte("# Constitution\n\n## Testing\nMinimum test coverage: 80%\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if min, ok := minCoverage(h.specDir()); !ok || min != 80 {
		t.Fatal(min, ok)
	}
	tests := []string{"alerts/price_test.go", "alerts/integration_test.go"}
	for cov, want := range map[float64]string{-1: "no coverage was reported: the constitution sets a minimum of 80%", 72.5: "coverage 72.5% is under the constitution's minimum of 80%"} {
		if _, err := h.SpecReport(ctx, builtin.SpecReportArgs{Item: "FR-001", Outcome: "done", Verified: true, Evidence: "go test ./...: 5 passed", Tests: tests, Coverage: cov}); err != nil {
			t.Fatal(err)
		}
		if x := state("verify", "FR-001"); x.State != trace.Failed || x.Note != want {
			t.Fatalf("%v: %+v", cov, x)
		}
	}
	if _, err := h.SpecReport(ctx, builtin.SpecReportArgs{Item: "FR-001", Outcome: "done", Verified: true, Evidence: "go test ./...: 5 passed", Tests: tests, Coverage: 84}); err != nil {
		t.Fatal(err)
	}
	if x := state("verify", "FR-001"); x.State != trace.Done || !x.Verified {
		t.Fatalf("%+v", x)
	}
	if g := verifyGuide(h.specDir(), ""); !strings.Contains(g, "minimum test coverage of 80%") {
		t.Fatal(g)
	}
	if x := state("verify", "FR-002"); x.State != trace.Queued || x.Note != "the run did not report it" {
		t.Fatalf("%+v", x)
	}
	if err := h.Decide(id, "approve", ""); err == nil || !strings.Contains(err.Error(), "1 requirement still open in verify") {
		t.Fatal(err)
	}
	if _, err := h.QueueItemAction("verify", "FR-002", "waive", "no test yet"); err != nil {
		t.Fatal(err)
	}
	if err := h.Decide(id, "approve", ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ch, id, "run.end")
	r, _ := h.SpecRequirements("")
	if r.Matrix.Rows[0].Status != "verified" {
		t.Fatalf("Verify passed FR-001: %+v", r.Matrix.Rows[0])
	}
}

func TestReportFilesAreCodeLinks(t *testing.T) {
	f := trace.File{Items: []trace.Item{{ID: "T010", Kind: "task", Links: []string{"FR-001"}, Test: true}, {ID: "FR-001", Kind: "requirement"}}}
	if !f.AddCode("T010", []string{"./src/a.go", "src/a.go", "tests/a_test.go"}) || f.AddCode("T010", []string{"src/a.go"}) {
		t.Fatal("added once each")
	}
	m := trace.Trace(f.Items, true, true)
	if strings.Join(m.Rows[0].Code, ",") != "src/a.go,tests/a_test.go" {
		t.Fatal(m.Rows[0].Code)
	}
}

func TestParallelTasks(t *testing.T) {
	h, ws := newHub(t)
	specKitReady(t, h)
	slow := agent.NewMock()
	slow.Delay = 60 * time.Millisecond // runs long enough to overlap
	h.Agents.Add(slow)
	write := func(rel, s string) {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".specify/feature.json", `{"feature_directory": "specs/001-alerts"}`)
	write("specs/001-alerts/spec.md", "# Alerts\n\n- **FR-001**: WHEN a price moves, THE SYSTEM SHALL alert the owner.\n- **FR-002**: THE SYSTEM SHALL keep alerts for 30 days.\n")
	write("specs/001-alerts/tasks.md", "# Tasks\n\n## Phase 3: User Story 1\n\n- [ ] T010 [P] [US1] [FR-001] Watcher test in tests/watcher_test.go\n- [ ] T011 [P] [US1] [FR-001] Store test in tests/store_test.go\n- [ ] T012 [US1] [FR-002] Keep alerts 30 days\n")
	h.mu.Lock()
	impl := h.wf.Index("implement")
	for i := 0; i < impl; i++ {
		h.wf.Steps[i].Status = "done"
	}
	h.mu.Unlock()
	if _, err := h.SetStepQueue("implement", "item", false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SetQueueParallel("implement", 9); err == nil {
		t.Fatal("at most 4 at once")
	}
	v, err := h.SetQueueParallel("implement", 2)
	if err != nil || v.Parallel != 2 || !v.Items[0].P || v.Items[2].P {
		t.Fatalf("%+v %v", v, err)
	}

	ch, unsub := h.Bus.Subscribe(1<<15, nil)
	defer unsub()
	if err := h.RunQueue("implement"); err != nil {
		t.Fatal(err)
	}
	itemOf := map[string]string{} // run → its task
	var order []string            // "start T010", "end T011"…
	reported := false
	to := time.After(30 * time.Second)
wait:
	for {
		select {
		case e := <-ch:
			switch e.Type {
			case "prompt.compose":
				p, _ := e.Data["prompt"].(string)
				for _, id := range []string{"T010", "T011", "T012"} {
					if strings.Contains(p, "- "+id+": ") {
						itemOf[e.RunID] = id
						order = append(order, "start "+id)
					}
				}
				// both [P] runs going: each reports its own task through its own bridge scope
				if !reported && len(itemOf) == 2 {
					reported = true
					h.mu.RLock()
					keys := map[string]string{}
					for k, g := range h.queue.inflight {
						keys[g.ids[0]] = k
					}
					h.mu.RUnlock()
					if len(keys) != 2 {
						t.Fatalf("two groups in flight, got %v", keys)
					}
					if _, err := h.SpecReport(extension.WithScope(context.Background(), keys["T011"]), builtin.SpecReportArgs{Item: "T011", Outcome: "done", Verified: true, Evidence: "go test: 2 passed"}); err != nil {
						t.Fatal("T011's run reports T011:", err)
					}
					if _, err := h.SpecReport(extension.WithScope(context.Background(), keys["T010"]), builtin.SpecReportArgs{Item: "T011", Outcome: "done"}); err == nil {
						t.Fatal("T010's run cannot report T011")
					}
				}
			case "run.end":
				if id := itemOf[e.RunID]; id != "" {
					order = append(order, "end "+id)
				}
			case "queue.stopped":
				break wait
			}
		case <-to:
			t.Fatalf("the open items did not end: %v", order)
		}
	}
	pos := func(s string) int {
		for i, x := range order {
			if x == s {
				return i
			}
		}
		t.Fatalf("no %q in %v", s, order)
		return -1
	}
	firstEnd := min(pos("end T010"), pos("end T011"))
	if pos("start T010") > firstEnd || pos("start T011") > firstEnd {
		t.Fatalf("the two [P] tasks run side by side: %v", order)
	}
	if pos("start T012") < max(pos("end T010"), pos("end T011")) {
		t.Fatalf("a task not marked [P] runs alone: %v", order)
	}
	v, _ = h.StepQueue("implement")
	for _, x := range v.Items {
		if x.ID == "T011" && (x.State != trace.Review || !x.Verified) {
			t.Fatalf("%+v", x)
		}
	}
}

func TestMinCoverage(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, ".specify", "memory"), 0o755)
	for text, want := range map[string]float64{
		"Minimum test coverage: 80%":                    80,
		"- Line coverage of at least 85.5 % per module": 85.5,
		"Keep code coverage >= 90% on services":         90,
		"Tests matter; coverage is a guide, not a goal": 0,
		"Minimum coverage: 250%":                        0,
	} {
		_ = os.WriteFile(filepath.Join(dir, ".specify", "memory", "constitution.md"), []byte("# C\n\n"+text+"\n"), 0o644)
		if got, ok := minCoverage(dir); got != want || ok != (want > 0) {
			t.Errorf("%q: %v %v", text, got, ok)
		}
	}
}
