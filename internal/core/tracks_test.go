package core

import (
	"os"
	"os/exec"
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
	if g := trackGuide(ws, "", workflow.TrackBugfix, workflow.CauseCmd); !strings.Contains(g, "bugs/001-discount-500/") || !strings.Contains(g, "Read-only") {
		t.Fatal(g)
	}
	if g := trackGuide(ws, "", workflow.TrackBugfix, workflow.ReproduceCmd); !strings.Contains(g, "keep working in it") {
		t.Fatal("a bug started earlier is continued:", g)
	}
	_ = os.WriteFile(filepath.Join(bug, "verify.md"), []byte("FIXED\n"), 0o644)
	if g := trackGuide(ws, "", workflow.TrackBugfix, workflow.ReproduceCmd); !strings.Contains(g, "bugs/002-<short-slug>/") {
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

// Every track's every step has a guide, and the tracks besides Feature run
// without Spec Kit.
func TestEveryTrackStepHasAGuide(t *testing.T) {
	dir := t.TempDir()
	for _, tr := range workflow.Tracks {
		w := workflow.NewTrack(tr.ID)
		if w == nil || len(w.Steps) == 0 || w.Steps[0].Status != "pending" {
			t.Fatal(tr.ID)
		}
		for _, s := range tr.Steps {
			if g := trackGuide(dir, "", tr.ID, s.Cmd); len(g) < 200 {
				t.Fatalf("%s %s: no guide: %q", tr.ID, s.ID, g)
			}
		}
	}
}

// Change existing code: the baseline first (written once, then only
// brought up to date), the change against it, and the next change in a
// folder of its own.
func TestChangeTrackBaselineAndFolders(t *testing.T) {
	h, ws := newHub(t)
	wf, err := h.SwitchTrack(workflow.TrackChange)
	if err != nil || wf.ID != "change" || wf.Steps[0].ID != "discover" || wf.Steps[0].Input == "" || wf.Steps[1].Input != "" {
		t.Fatal(err, wf)
	}
	g := trackGuide(ws, "", workflow.TrackChange, workflow.DiscoverCmd)
	if !strings.Contains(g, "no baseline yet") || !strings.Contains(g, "requirements.md") || !strings.Contains(g, "Change no code") {
		t.Fatal(g)
	}
	// a baseline at the current commit: Discover only confirms it
	git := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", ws}, args...)...)
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	git("init", "-q")
	_ = os.WriteFile(filepath.Join(ws, "a.txt"), []byte("a"), 0o644)
	git("add", "a.txt")
	git("commit", "-qm", "one")
	head := headCommit(ws)
	_ = os.MkdirAll(filepath.Join(ws, "baseline"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "baseline", "requirements.md"), []byte("# EX\n"), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "baseline", "commit.txt"), []byte(head+"\n"), 0o644)
	if g := trackGuide(ws, "", workflow.TrackChange, workflow.DiscoverCmd); !strings.Contains(g, "up to date") {
		t.Fatal(g)
	}
	_ = os.WriteFile(filepath.Join(ws, "b.txt"), []byte("b"), 0o644)
	git("add", "b.txt")
	git("commit", "-qm", "two")
	if g := trackGuide(ws, "", workflow.TrackChange, workflow.DiscoverCmd); !strings.Contains(g, "Update only what the commits since changed") || !strings.Contains(g, short(head)) {
		t.Fatal(g)
	}
	// Specify starts the change's folder; the steps after it work in it
	if g := trackGuide(ws, "", workflow.TrackChange, workflow.ChangeSpecCmd); !strings.Contains(g, "changes/001-<short-slug>/") || !strings.Contains(g, "KEEP") {
		t.Fatal(g)
	}
	if g := trackGuide(ws, "", workflow.TrackChange, workflow.ChangePlanCmd); !strings.Contains(g, "has not run") {
		t.Fatal("no folder yet:", g)
	}
	_ = os.MkdirAll(filepath.Join(ws, "changes", "001-store-credit"), 0o755)
	if g := trackGuide(ws, "", workflow.TrackChange, workflow.ChangePlanCmd); !strings.Contains(g, "changes/001-store-credit/") || !strings.Contains(g, "The stack is fixed") {
		t.Fatal(g)
	}
	// the next change: the folder is closed, the next one is 002
	setInput(t, h, "specify", "Pay with store credit")
	if err := h.ResetWorkflow(); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(ws, "changes", "001-store-credit", doneMark)) {
		t.Fatal("the change's folder is closed")
	}
	if wf, _ := h.Workflow(); wf.Steps[1].Input != "" || wf.Steps[0].Input == "" {
		t.Fatal("inputs back to their defaults", wf.Steps[1].Input)
	}
	if g := trackGuide(ws, "", workflow.TrackChange, workflow.ChangeSpecCmd); !strings.Contains(g, "changes/002-<short-slug>/") {
		t.Fatal(g)
	}
	// each track keeps its own workflow
	if wf, _ := h.SwitchTrack(workflow.TrackBugfix); wf.ID != "bugfix" {
		t.Fatal(wf.ID)
	}
	if wf, _ := h.SwitchTrack(workflow.TrackChange); wf.ID != "change" {
		t.Fatal(wf.ID)
	}
}

// Modernize and Migrate go a slice at a time: Next slice sets only the
// slice and its check back.
func TestSlicedTracks(t *testing.T) {
	h, _ := newHub(t)
	if err := h.NextSlice(); err == nil {
		t.Fatal("the Spec workflow has no slices")
	}
	wf, err := h.SwitchTrack(workflow.TrackMigrate)
	if err != nil || wf.Steps[len(wf.Steps)-1].Cmd != workflow.CompareCmd {
		t.Fatal(err, wf)
	}
	if err := h.NextSlice(); err == nil || !strings.Contains(err.Error(), "not approved") {
		t.Fatal("the steps before the slices come first", err)
	}
	h.mu.Lock()
	for i := range h.wf.Steps {
		h.wf.Steps[i].Status = "done"
	}
	h.mu.Unlock()
	setInput(t, h, "map", "Oracle to PostgreSQL")
	if err := h.NextSlice(); err != nil {
		t.Fatal(err)
	}
	wf, _ = h.Workflow()
	for _, s := range wf.Steps {
		loop := s.ID == "slice" || s.ID == "compare"
		if loop != (s.Status == "pending") {
			t.Fatal(s.ID, s.Status)
		}
	}
	if wf.Steps[wf.Index("map")].Input != "Oracle to PostgreSQL" {
		t.Fatal("inputs stay")
	}
	g := trackGuide(t.TempDir(), "", workflow.TrackMigrate, workflow.SlicesCmd)
	if !strings.Contains(g, "cutover.md") {
		t.Fatal(g)
	}
}
