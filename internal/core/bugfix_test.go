package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codegen/internal/workflow"
)

// The Bugfix track: the project's second workflow, beside the Spec
// workflow, kept apart and reopened where it was left.
func TestBugfixTrack(t *testing.T) {
	h, ws := newHub(t)
	setInput(t, h, "constitution", "tests everywhere")
	wf, err := h.SwitchTrack(workflow.TrackBugfix)
	if err != nil {
		t.Fatal(err)
	}
	if wf.ID != "bugfix" || wf.Name != workflow.BugfixName || len(wf.Steps) != 4 || wf.Steps[0].ID != "reproduce" {
		t.Fatal(wf)
	}
	// it runs without Spec Kit set up: the steps are FlowWright's own
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	if _, err := h.RunStep("cause"); err == nil {
		t.Fatal("root cause waits for Reproduce")
	}
	setInput(t, h, "reproduce", "A 100% discount gives HTTP 500.")
	id, err := h.RunStep("reproduce")
	if err != nil {
		t.Fatal(err)
	}
	e := waitFor(t, ch, id, "prompt.compose")
	p := e.Str("prompt")
	for _, want := range []string{"/flowwright.reproduce", "bugs/001-<short-slug>/", "failing", "Change no production code", "A 100% discount gives HTTP 500."} {
		if !strings.Contains(p, want) {
			t.Fatalf("missing %q in the prompt:\n%s", want, p)
		}
	}
	waitFor(t, ch, id, "gate.wait")
	if err := h.CancelRun(id); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ch, id, "run.end")

	// the bug's folder: later steps work in it; a verified bug is done
	bug := filepath.Join(ws, "bugs", "001-discount-500")
	_ = os.MkdirAll(bug, 0o755)
	_ = os.WriteFile(filepath.Join(bug, "report.md"), []byte("# Bug\n"), 0o644)
	if g := bugfixGuide(ws, "", workflow.CauseCmd); !strings.Contains(g, "bugs/001-discount-500/") || !strings.Contains(g, "Read-only") {
		t.Fatal(g)
	}
	if g := bugfixGuide(ws, "", workflow.ReproduceCmd); !strings.Contains(g, "keep working in it") {
		t.Fatal("a bug started earlier is continued:", g)
	}
	_ = os.WriteFile(filepath.Join(bug, "verify.md"), []byte("FIXED\n"), 0o644)
	if g := bugfixGuide(ws, "", workflow.ReproduceCmd); !strings.Contains(g, "bugs/002-<short-slug>/") {
		t.Fatal("the next bug gets the next number:", g)
	}

	// the next bug: inputs back to their defaults
	if err := h.ResetWorkflow(); err != nil {
		t.Fatal(err)
	}
	wf, _ = h.Workflow()
	if wf.Steps[0].Input != "" || wf.Steps[1].Input == "" {
		t.Fatal(wf.Steps[0].Input, "|", wf.Steps[1].Input)
	}

	// back to the Spec workflow, as it was; and the track is remembered
	wf, err = h.SwitchTrack(workflow.TrackFeature)
	if err != nil || !workflow.IsSpecKit(wf.ID) || wf.Steps[0].Input != "tests everywhere" {
		t.Fatal(err, wf.ID)
	}
	if wf.Budget.MaxUSD != 10 {
		t.Fatal("the Spec workflow keeps its own budget", wf.Budget)
	}
	if _, err := h.SwitchTrack(workflow.TrackBugfix); err != nil {
		t.Fatal(err)
	}
	if _, err := h.OpenWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	if wf, _ := h.Workflow(); !workflow.IsBugfix(wf.ID) {
		t.Fatal("reopened on the Spec workflow", wf.ID)
	}
	if _, err := h.SwitchTrack("other"); err == nil {
		t.Fatal("no such track")
	}
}
