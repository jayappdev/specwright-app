package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/workflow"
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
	// it runs without Spec Kit set up: the steps are Workflow Studio's own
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
	// each code unit's page, and the global index linking them
	for _, w := range []string{"code-units/<module>.md", "Purpose:", "Special:", "Uses / used by", "index.md: the global index", "Coverage", "names the code units"} {
		if !strings.Contains(g, w) {
			t.Fatalf("Discover's guide lacks %q", w)
		}
	}
	// the steps after it find code through the index
	if g := trackGuide(ws, "", workflow.TrackChange, workflow.ChangeSpecCmd); !strings.Contains(g, "baseline/index.md") {
		t.Fatal("Specify does not use the index:", g)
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

// A piece of work's record: its documents in order, the impact map and
// the kept requirements without a test, the verdict, and the change report.
func TestTrackWorkAndChangeReport(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.TrackWorkOf(""); err == nil {
		t.Fatal("the Spec workflow has no work folders")
	}
	if _, err := h.SwitchTrack(workflow.TrackChange); err != nil {
		t.Fatal(err)
	}
	if w, err := h.TrackWorkOf(""); err != nil || w.Folder != "" || w.Baseline.Exists {
		t.Fatal(err, w)
	}
	_ = os.MkdirAll(filepath.Join(ws, "baseline"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "baseline", "requirements.md"), []byte("- EX-001 a\n- EX-002 b\n- EX-001 again\n"), 0o644)
	dir := filepath.Join(ws, "changes", "001-store-credit")
	_ = os.MkdirAll(dir, 0o755)
	write := func(n, s string) { _ = os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644) }
	write("plan.md", "# Plan\n\n## Files\n\ncheckout/pay.go\n")
	write("change.md", "# Store credit\n\nADD CH-001\n")
	write("impact.json", `{"requirements":[{"id":"CH-001","kind":"add","text":"When credit, offer it.","files":["checkout/pay.go"],"tests":[]},
	 {"id":"EX-001","kind":"KEEP","text":"Never overcharge.","files":["checkout/pay.go"],"tests":["pay_test.go::TestNever"]},
	 {"id":"EX-002","kind":"KEEP","text":"Release on failure.","files":["wallet.go"],"tests":[]}],
	 "files":[{"path":"checkout/pay.go","why":"split","risk":"high"}]}`)
	w, err := h.TrackWorkOf("")
	if err != nil || w.Folder != "changes/001-store-credit" || w.Name != "Store credit (001)" || w.Closed {
		t.Fatal(err, w)
	}
	if len(w.Docs) != 2 || w.Docs[0].Name != "change.md" || w.Docs[1].Title != "Plan" {
		t.Fatal("documents in reading order", w.Docs)
	}
	if w.Impact == nil || w.Impact.Requirements[0].Kind != "ADD" || w.Untested != 1 {
		t.Fatal("impact map: only kept requirements without a test count", w.Impact, w.Untested)
	}
	if !w.Baseline.Exists || w.Baseline.Requirements != 2 || w.Verdict != "" {
		t.Fatal(w.Baseline, w.Verdict)
	}
	write("verify.md", "# Verify\n\n| a | b |\n\n**NOT VERIFIED**\n")
	if w, _ = h.TrackWorkOf(""); w.Verdict != "NOT VERIFIED" || w.Passed {
		t.Fatal(w.Verdict)
	}
	write("verify.md", "# Verify\n\nVERIFIED\n\nFixed: …\n")
	if w, _ = h.TrackWorkOf("001-store-credit"); w.Verdict != "VERIFIED" || !w.Passed {
		t.Fatal(w.Verdict)
	}
	md := ChangeReportMarkdown(w, "")
	for _, want := range []string{"# Change existing code: Store credit (001)", "**VERIFIED**", "## Impact", "1 kept requirement has no test", "| Requirement | Kind | Files | Tests |", "| CH-001: When credit, offer it. | ADD |", "## The change", "### Files"} {
		if !strings.Contains(md, want) {
			t.Fatalf("change report lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "# Store credit\n") {
		t.Fatal("a document's own title gives way to its section")
	}
	for _, to := range []string{"md", "docx", "pdf", "html"} {
		p, err := h.ExportChangeReport("", to)
		if err != nil || p != "changes/001-store-credit/change-report."+to {
			t.Fatal(to, p, err)
		}
		if fi, err := os.Stat(filepath.Join(ws, p)); err != nil || fi.Size() < 100 {
			t.Fatal(to, err)
		}
	}
	if _, err := h.TrackWorkOf("../etc"); err == nil {
		t.Fatal("only the kind's own folders")
	}
}

// Autopilot: kept with the workflow; only read-only steps lose their
// gate.
func TestAutopilot(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackChange); err != nil {
		t.Fatal(err)
	}
	if wf, err := h.SetAutopilot(true); err != nil || !wf.Autopilot {
		t.Fatal(err)
	}
	if w, _ := workflow.Load(ws, "change"); !w.Autopilot {
		t.Fatal("saved with the workflow")
	}
	for _, c := range []string{workflow.DiscoverCmd, workflow.CauseCmd, workflow.InventoryCmd, workflow.MapCmd} {
		if !workflow.ReadOnlyCmd(c) {
			t.Fatal(c)
		}
	}
	for _, c := range []string{workflow.ReproduceCmd, workflow.FixCmd, workflow.ChangeDoCmd, workflow.ChangeCheckCmd, workflow.CharacterizeCmd, workflow.SliceCmd} {
		if workflow.ReadOnlyCmd(c) {
			t.Fatal("changes code or is the last check:", c)
		}
	}
	// nothing to start after a step that is not done
	h.autopilotNext("discover")
	if h.activeRun() != nil {
		t.Fatal("no run")
	}
}

// The baseline becomes a knowledge base once it exists, and the steps
// after Discover get what it says about their input.
func TestBaselineKnowledgeBase(t *testing.T) {
	h, ws := newHub(t)
	h.indexBaseline()
	if h.baselineKB(ws, "") != "" {
		t.Fatal("no baseline, no knowledge base")
	}
	_ = os.MkdirAll(filepath.Join(ws, "baseline"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "baseline", "requirements.md"), []byte("# Checkout\n\n- EX-012 The system shall never charge more than the order total (checkout/pay.go).\n"), 0o644)
	h.indexBaseline()
	id := h.baselineKB(ws, "")
	if id == "" {
		t.Fatal("made")
	}
	h.indexBaseline() // once only
	n := 0
	for _, k := range h.loadKBs(ws) {
		if k.ID == id {
			n++
			if k.Indexed.IsZero() || k.Name != "Baseline" {
				t.Fatal(k)
			}
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
	st := workflow.Step{Cmd: workflow.ChangeSpecCmd, Input: "never charge more than the order total"}
	if b := h.baselineBrief(ws, "", st); !strings.Contains(b, "EX-012") {
		t.Fatal(b)
	}
	if b := h.baselineBrief(ws, "", workflow.Step{Cmd: workflow.DiscoverCmd, Input: "x"}); b != "" {
		t.Fatal("Discover writes the baseline: nothing to brief")
	}
}

// Autopilot end to end: Discover runs without stopping, then Specify
// starts on its own and waits at its gate.
func TestAutopilotRunsOn(t *testing.T) {
	h, _ := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackChange); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SetAutopilot(true); err != nil {
		t.Fatal(err)
	}
	setInput(t, h, "specify", "Pay with store credit")
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	id, err := h.RunStep("discover")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, ch, id, "run.end")
	to := time.After(10 * time.Second)
	for {
		select {
		case e := <-ch:
			if e.Step == "specify" && e.Type == "gate.wait" {
				wf, _ := h.Workflow()
				if wf.Steps[0].Status != "done" {
					t.Fatal("discover approved without a gate:", wf.Steps[0].Status)
				}
				_ = h.CancelRun(e.RunID)
				waitFor(t, ch, e.RunID, "run.end")
				return
			}
			if e.Step == "discover" && e.Type == "gate.wait" {
				t.Fatal("Autopilot: Discover does not stop")
			}
		case <-to:
			t.Fatal("Specify did not start on its own")
		}
	}
}

// Lessons of a real run: every step is told to run commands with
// run_command when its own shell is refused, and the checks to run the
// tests afresh.
func TestTrackGuidesRunCommands(t *testing.T) {
	dir := t.TempDir()
	for _, tr := range workflow.Tracks {
		for _, s := range tr.Steps {
			if g := trackGuide(dir, "", tr.ID, s.Cmd); !strings.Contains(g, "run_command") {
				t.Fatalf("%s %s: no run_command", tr.ID, s.ID)
			}
		}
	}
	for _, c := range []string{workflow.BugCheckCmd, workflow.ChangeCheckCmd, workflow.SliceCheckCmd} {
		track := workflow.TrackChange
		if c == workflow.BugCheckCmd {
			track = workflow.TrackBugfix
		} else if c == workflow.SliceCheckCmd {
			track = workflow.TrackModernize
		}
		if g := trackGuide(dir, "", track, c); !strings.Contains(g, "not from a cache") {
			t.Fatal(c)
		}
	}
}

// A document under a change report section: its title goes, its top headings
// become ###, and no level is skipped (a real run's ## became ####).
func TestDemoteHeadings(t *testing.T) {
	got := demote("# Change 001\n\n## 1. The change\n\ntext\n\n### Detail\n\n```\n# not a heading\n```\n\n#hashtag")
	if strings.Contains(got, "# Change 001") || !strings.Contains(got, "### 1. The change") || !strings.Contains(got, "#### Detail") || !strings.Contains(got, "\n# not a heading") || !strings.Contains(got, "#hashtag") {
		t.Fatalf("%q", got)
	}
	if got := demote("# T\n\n#### Deep\n"); got != "### Deep" {
		t.Fatalf("%q", got)
	}
	if got := demote("plain"); got != "plain" {
		t.Fatal(got)
	}
}

// Lessons of a real Modernize run: the slice plan made a slice of only
// committing the pinning tests, wrote no impact map, and the last check
// left the baseline's conventions as they were before the slices.
func TestSliceGuidesFromRealRun(t *testing.T) {
	dir := t.TempDir()
	for _, tr := range []string{workflow.TrackModernize, workflow.TrackMigrate} {
		g := trackGuide(dir, "", tr, workflow.SlicesCmd)
		for _, want := range []string{"no slice only adds, runs or commits them", "impact.json", `"kind": "ADD"`} {
			if !strings.Contains(g, want) {
				t.Fatalf("%s slices: no %q", tr, want)
			}
		}
	}
	for _, c := range []struct{ track, cmd string }{{workflow.TrackModernize, workflow.SliceCheckCmd}, {workflow.TrackMigrate, workflow.CompareCmd}} {
		g := trackGuide(dir, "", c.track, c.cmd)
		for _, want := range []string{"conventions.md and current-state.md", "commit.txt", "impact.json's tests"} {
			if !strings.Contains(g, want) {
				t.Fatalf("%s %s: no %q", c.track, c.cmd, want)
			}
		}
	}
	if g := trackGuide(dir, "", workflow.TrackChange, workflow.ChangePlanCmd); !strings.Contains(g, `"risk": "low"`) {
		t.Fatal("the change plan keeps the impact map")
	}
}

// Work in slices is committed by capability: slices.md groups the slices
// under "## C<n>" headings, and a check records its capability's commit.
func TestSlicesByCapability(t *testing.T) {
	dir := t.TempDir()
	write := func(n, s string) { _ = os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644) }
	write("slices.md", "# Slices\n\n## C1 Money type\n\n- [x] S1 Money: the type\n- [x] S2 Constants: typed\n\n### **C2:** Discount rules\n- [ ] S3 Rule table: the struct\n")
	write("verify-S1.md", "VERIFIED\n")
	write("verify-S2.md", "## Verdict\nVERIFIED\n\n**Commit:** `4f2a9c1d`\n")
	s := readSlices(dir)
	if len(s) != 3 || s[0].Capability != "C1 Money type" || s[1].Capability != "C1 Money type" || s[2].Capability != "C2 Discount rules" {
		t.Fatal("capabilities", s)
	}
	if s[0].Commit != "" || s[1].Commit != "4f2a9c1d" || !s[1].Passed || s[2].Done {
		t.Fatal("the capability's commit is on its last slice", s)
	}
	write("slices.md", "- [x] S1 Alone: no capability\n")
	if s = readSlices(dir); len(s) != 1 || s[0].Capability != "" || s[0].Name != "Alone" {
		t.Fatal("slices without capabilities still read", s)
	}
	g := trackGuide(dir, "", workflow.TrackModernize, workflow.SlicesCmd)
	for _, want := range []string{"## C1 <capability>", "one commit"} {
		if !strings.Contains(g, want) {
			t.Fatalf("slices: no %q", want)
		}
	}
	if g := trackGuide(dir, "", workflow.TrackModernize, workflow.SliceCmd); !strings.Contains(g, "Do not commit") {
		t.Fatal("a slice does not commit")
	}
	for _, c := range []struct{ track, cmd, file string }{{workflow.TrackModernize, workflow.SliceCheckCmd, "verify-S<n>.md"}, {workflow.TrackMigrate, workflow.CompareCmd, "compare-S<n>.md"}} {
		g := trackGuide(dir, "", c.track, c.cmd)
		for _, want := range []string{"last of its capability", "Never push", `"Commit: <hash>" to ` + c.file} {
			if !strings.Contains(g, want) {
				t.Fatalf("%s: no %q", c.cmd, want)
			}
		}
	}
}

// Modernize upgrades the build first (pom.xml, then the classes): its
// inventory, slice plan and slices say so; Migrate, sharing those steps,
// does not.
func TestModernizeBuildFirst(t *testing.T) {
	dir := t.TempDir()
	for cmd, want := range map[string]string{
		workflow.InventoryCmd: "list the build files (pom.xml",
		workflow.SlicesCmd:    "Order the slices build first, then code",
		workflow.SliceCmd:     "make that change first and build before touching the code",
	} {
		if g := trackGuide(dir, "", workflow.TrackModernize, cmd); !strings.Contains(g, want) {
			t.Fatalf("%s: %s", cmd, g)
		}
	}
	g := trackGuide(dir, "", workflow.TrackModernize, workflow.SlicesCmd)
	if !strings.Contains(g, "Never put a version bump in one slice and the fixes it forces in a later one") {
		t.Fatal(g)
	}
	for _, cmd := range []string{workflow.SlicesCmd, workflow.SliceCmd} {
		if g := trackGuide(dir, "", workflow.TrackMigrate, cmd); strings.Contains(g, "build first") || strings.Contains(g, "build before touching") {
			t.Fatalf("Migrate %s: %s", cmd, g)
		}
	}
}

// How far the slices of the change under way have got, and Next slice
// refused once every one is ticked.
func TestSliceProgress(t *testing.T) {
	h, ws := newHub(t)
	if p, err := h.SliceProgress(); err != nil || p.Folder != "" || len(p.Slices) != 0 {
		t.Fatal("the Spec workflow has no slices", p, err)
	}
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	if p, _ := h.SliceProgress(); p.Folder != "" {
		t.Fatal("no change yet", p)
	}
	dir := filepath.Join(ws, "changes", "001-java25-ejf")
	_ = os.MkdirAll(dir, 0o755)
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(dir, "slices.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("# Slices\n\n## C1 Java 25\n- [x] S1 Build on Java 25: pom, toolchain\n- [x] S2 Replace javax: jakarta imports\n\n## C2 Screens on EJF\n- [ ] S3 Shared components: header, table\n- [ ] S4 Redemption screen\n")
	_ = os.WriteFile(filepath.Join(dir, "verify-S1.md"), []byte("All green.\n\nVERIFIED\n"), 0o644)
	p, err := h.SliceProgress()
	if err != nil {
		t.Fatal(err)
	}
	if p.Folder != "changes/001-java25-ejf" || len(p.Slices) != 4 || p.Done != 2 || p.Passed != 1 || p.Left != 2 || p.Next == nil || p.Next.N != 3 || p.Next.Name != "Shared components" {
		t.Fatalf("%+v next %+v", p, p.Next)
	}
	h.mu.Lock()
	for i := range h.wf.Steps {
		h.wf.Steps[i].Status = "done"
	}
	h.mu.Unlock()
	if err := h.NextSlice(); err != nil {
		t.Fatal("slices are left", err)
	}
	write("## C1 Java 25\n- [x] S1 Build on Java 25\n- [x] S2 Replace javax\n")
	h.mu.Lock()
	for i := range h.wf.Steps {
		h.wf.Steps[i].Status = "done"
	}
	h.mu.Unlock()
	if err := h.NextSlice(); err == nil || !strings.Contains(err.Error(), "all 2 slices") {
		t.Fatal("every slice is done", err)
	}
}

// The slice loop keeps to the slice: the Feature personas' extra work is
// skipped, and the builds are kept short; other steps keep their persona
// as it is.
func TestSliceLoopKeptShort(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(ws, "changes", "001-x")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "slices.md"), []byte("## C1 Build\n- [ ] S1 a: b\n"), 0o644)
	for _, st := range []string{"slice", "check"} {
		p, err := h.Compose(st, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"keep to the slice", "review only what this slice changed", "no clean build unless the slice changed the build files", "mvn -B -q"} {
			if !strings.Contains(p, want) {
				t.Fatalf("%s: no %q", st, want)
			}
		}
	}
	if p, _ := h.Compose("slice", ""); !strings.Contains(p, "mvn -pl <modules> -am") || !strings.Contains(p, "not the whole suite") {
		t.Fatal("Next slice builds the modules it touched", p)
	}
	if p, _ := h.Compose("check", ""); strings.Contains(p, "mvn -pl") || !strings.Contains(p, "whole test suite once") {
		t.Fatal("Verify slice runs the whole suite", p)
	}
	if p, _ := h.Compose("inventory", ""); strings.Contains(p, "keep to the slice") {
		t.Fatal("Inventory is not a slice", p)
	}
}

// Next slice fixes a slice whose check failed, and a rerun finishes its
// own slice, instead of starting the next one.
func TestSliceToWork(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(ws, "changes", "001-x")
	_ = os.MkdirAll(dir, 0o755)
	write := func(name, s string) { _ = os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644) }
	write("slices.md", "## C1 Build\n- [x] S1 Plugins: a\n- [ ] S2 Java 25: b\n- [ ] S3 Spring 3: c\n")
	guide := func() string { return trackGuide(ws, "", workflow.TrackModernize, workflow.SliceCmd) }
	// S1 done, not checked: a rerun of Next slice finishes S1
	if g := guide(); !strings.Contains(g, "This run: S1 Plugins again") {
		t.Fatal(g)
	}
	// S1 checked and failed: Next slice fixes it, and NextSlice is allowed
	write("verify-S1.md", "Build red.\n\nNOT VERIFIED\n")
	if g := guide(); !strings.Contains(g, "This run: fix S1 Plugins") || !strings.Contains(g, "verify-S1.md") {
		t.Fatal(g)
	}
	if p, _ := h.SliceProgress(); p.Why != "fix" || p.Work == nil || p.Work.N != 1 {
		t.Fatalf("%+v", p)
	}
	// S1 passed: the next slice
	write("verify-S1.md", "Green.\n\nVERIFIED\n")
	if g := guide(); !strings.Contains(g, "This run: S2 Java 25, the first slice not ticked") {
		t.Fatal(g)
	}
	// all ticked, the last failed its check: not done, NextSlice fixes it
	write("slices.md", "## C1 Build\n- [x] S1 Plugins: a\n")
	write("verify-S1.md", "NOT VERIFIED\n")
	if p, _ := h.SliceProgress(); p.Left != 0 || p.Why != "fix" {
		t.Fatalf("%+v", p)
	}
}

// Every step works in parallel where it can (track steps and the Spec
// workflow's own), and the slice loop runs its tests in parallel.
func TestStepsWorkInParallel(t *testing.T) {
	h, ws := newHub(t)
	p, err := h.Compose("specify", "")
	if err != nil || !strings.Contains(p, "several tool calls at once") {
		t.Fatal("Spec workflow step:", err, p)
	}
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(ws, "changes", "001-x")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "slices.md"), []byte("## C1 Build\n- [ ] S1 a: b\n"), 0o644)
	for _, st := range []string{"inventory", "slice", "check"} {
		p, _ := h.Compose(st, "")
		if strings.Count(p, "several tool calls at once") != 1 || !strings.Contains(p, "background true") {
			t.Fatal(st, p)
		}
	}
	if p, _ := h.Compose("check", ""); !strings.Contains(p, "-DforkCount=1C") || !strings.Contains(p, "rerun alone") {
		t.Fatal("parallel tests in Verify slice", p)
	}
}
