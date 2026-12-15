package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/workflow"
)

// startSliced opens Modernize with every step before Next slice approved
// and slices.md written.
func startSliced(t *testing.T, slicesMD string) (*Hub, string) {
	t.Helper()
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(ws, "changes", "001-java25")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "slices.md"), []byte(slicesMD), 0o644)
	h.mu.Lock()
	for i := range h.wf.Steps {
		if h.wf.Steps[i].ID == "slice" {
			break
		}
		h.wf.Steps[i].Status = "done"
	}
	h.mu.Unlock()
	return h, dir
}

// Run all slices runs Next slice and Verify slice slice after slice; a
// slice whose check fails is set aside and the loop goes on. Revisited,
// it is fixed first.
func TestRunAllSlices(t *testing.T) {
	h, dir := startSliced(t, "## C1 Build\n- [ ] S1 Plugins: a\n- [ ] S2 Java 25: b [mock:failcheck]\n\n## C2 Spring\n- [ ] S3 Boot 3: c\n")
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	run := func() string {
		t.Helper()
		if wf, err := h.RunAllSlices(); err != nil || !wf.SliceLoop {
			t.Fatal(err)
		}
		to := time.After(60 * time.Second)
		for {
			select {
			case e := <-ch:
				switch e.Type {
				case "gate.wait":
					t.Fatal("stopped for approval at", e.Step)
				case "sliceloop.stopped":
					t.Fatal(e.Summary)
				case "sliceloop.done":
					return e.Summary
				}
			case <-to:
				t.Fatal("the loop did not finish")
			}
		}
	}
	logged := func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "slices-log.md"))
		return strings.Join(strings.Fields(string(b)), " ")
	}
	// S2 fails, is set aside, S3 goes on; at the end S2 is solved, and
	// what fixed it is kept as a lesson
	msg := run()
	if !strings.Contains(msg, "All 3 slices") || logged() != "S1 S2 S3 S2" {
		t.Fatal("S2 solved at the end:", msg, logged())
	}
	p, _ := h.SliceProgress()
	if p.Passed != 3 || p.Left != 0 || p.Work != nil || len(p.Aside) != 0 {
		t.Fatalf("%+v", p)
	}
	if wf, _ := h.Workflow(); wf.SliceLoop {
		t.Fatal("off once done")
	}
	ws := filepath.Dir(filepath.Dir(dir))
	lesson, err := os.ReadFile(filepath.Join(ws, "lessons", "lessons.md"))
	if err != nil || !strings.Contains(string(lesson), "- Fix: replace javax") {
		t.Fatal("the fix kept as a lesson:", err, string(lesson))
	}
	if h.lessonsKB(ws, "") == "" {
		t.Fatal("the lessons became a knowledge base")
	}
	st := workflow.Step{Cmd: workflow.FixCmd, Title: "Fix", Input: "package javax.servlet does not exist"}
	if b := h.lessonsBrief(ws, "", st); !strings.Contains(b, "jakarta") {
		t.Fatal("a later step gets the lesson:", b)
	}
	if b := h.lessonsBrief(ws, "", workflow.Step{Cmd: workflow.InventoryCmd, Input: "javax"}); !strings.Contains(b, "jakarta") {
		t.Fatal("the planning steps get it too:", b)
	}
	if b := h.lessonsBrief(ws, "", workflow.Step{Cmd: workflow.DiscoverCmd, Input: "javax"}); b != "" {
		t.Fatal("not Discover, which documents the code as it is:", b)
	}
}

// Run all slices when only slices set aside are left: it solves them.
func TestRunAllSlicesSolvesWhatWasSetAside(t *testing.T) {
	h, dir := startSliced(t, "## C1 Build\n- [x] S1 a: a [mock:failcheck]\n")
	_ = os.WriteFile(filepath.Join(dir, "verify-S1.md"), []byte("NOT VERIFIED\n\nRevisit: later\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "slices-log.md"), []byte("S1\n"), 0o644)
	h.mu.Lock()
	for i := range h.wf.Steps {
		h.wf.Steps[i].Status = "done"
	}
	h.mu.Unlock()
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	if _, err := h.RunAllSlices(); err != nil {
		t.Fatal(err)
	}
	to := time.After(60 * time.Second)
	for {
		select {
		case e := <-ch:
			if e.Type == "sliceloop.stopped" {
				t.Fatal(e.Summary)
			}
			if e.Type == "sliceloop.done" {
				if !strings.Contains(e.Summary, "All 1 slices") {
					t.Fatal(e.Summary)
				}
				return
			}
		case <-to:
			t.Fatal("the loop did not finish")
		}
	}
}

// Slices failing in a row stop the loop: the build is likely broken.
func TestRunAllSlicesStopsWhenSlicesKeepFailing(t *testing.T) {
	h, _ := startSliced(t, "## C1 Build\n- [ ] S1 a: a [mock:failcheck]\n- [ ] S2 b: b [mock:failcheck]\n- [ ] S3 c: c [mock:failcheck]\n- [ ] S4 d: d\n")
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	if _, err := h.RunAllSlices(); err != nil {
		t.Fatal(err)
	}
	to := time.After(60 * time.Second)
	for {
		select {
		case e := <-ch:
			if e.Type == "sliceloop.stopped" {
				if !strings.Contains(e.Summary, "3 slices in a row failed") {
					t.Fatal(e.Summary)
				}
				if p, _ := h.SliceProgress(); len(p.Aside) != 3 || p.Work == nil || p.Work.N != 4 {
					t.Fatalf("%+v", p)
				}
				return
			}
			if e.Type == "sliceloop.done" {
				t.Fatal("stopped before S4:", e.Summary)
			}
		case <-to:
			t.Fatal("the loop did not stop")
		}
	}
}

// Setting a slice aside by hand: Next slice goes on past it.
func TestSetSliceAside(t *testing.T) {
	h, dir := startSliced(t, "## C1 Build\n- [x] S1 a: a\n- [ ] S2 b: b\n")
	_ = os.WriteFile(filepath.Join(dir, "verify-S1.md"), []byte("Red.\n\nNOT VERIFIED\n"), 0o644)
	if p, _ := h.SliceProgress(); p.Why != "fix" {
		t.Fatalf("%+v", p)
	}
	p, err := h.SetSliceAside(1, true)
	if err != nil || p.Why != "next" || p.Work.N != 2 || len(p.Aside) != 1 {
		t.Fatalf("%v %+v", err, p)
	}
	if g := trackGuide(filepath.Dir(filepath.Dir(dir)), "", workflow.TrackModernize, workflow.SliceCmd); !strings.Contains(g, "This run: S2 b, the first slice not ticked") {
		t.Fatal(g)
	}
	if p, err = h.SetSliceAside(1, false); err != nil || p.Why != "fix" {
		t.Fatalf("%v %+v", err, p)
	}
	_ = os.WriteFile(filepath.Join(dir, "verify-S1.md"), []byte("VERIFIED\n"), 0o644)
	if _, err := h.SetSliceAside(1, true); err == nil {
		t.Fatal("a passed slice is not set aside")
	}
}

// Run all slices starts only after Plan slices is approved.
func TestRunAllSlicesNeedsThePlan(t *testing.T) {
	h, _ := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	if _, err := h.RunAllSlices(); err == nil || !strings.Contains(err.Error(), "not approved yet") {
		t.Fatal(err)
	}
}

// A slice Next slice cannot finish (it does not compile) is not ticked:
// its failed check, or the same slice coming back with no verdict, sets
// it aside, and the loop goes on instead of starting it again and again.
func TestRunAllSlicesUnfinishedSlice(t *testing.T) {
	for _, marker := range []string{"[mock:nocompile]", "[mock:wrongcheck]"} {
		t.Run(marker, func(t *testing.T) {
			h, dir := startSliced(t, "## C1 Build\n- [ ] S1 a: a\n- [ ] S2 b: b "+marker+"\n- [ ] S3 c: c\n")
			ch, unsub := h.Bus.Subscribe(4096, nil)
			defer unsub()
			if _, err := h.RunAllSlices(); err != nil {
				t.Fatal(err)
			}
			to := time.After(60 * time.Second)
			for done := false; !done; {
				select {
				case e := <-ch:
					switch e.Type {
					case "sliceloop.stopped":
						t.Fatal(e.Summary)
					case "sliceloop.done":
						if !strings.Contains(e.Summary, "still fail after one more try at the end, set aside to revisit: S2 b") {
							t.Fatal(e.Summary)
						}
						done = true
					}
				case <-to:
					t.Fatal("the loop did not finish")
				}
			}
			b, _ := os.ReadFile(filepath.Join(dir, "slices-log.md"))
			if got := strings.Join(strings.Fields(string(b)), " "); got != "S1 S2 S3 S2" {
				t.Fatal("S2, S3, then S2 once more at the end:", got)
			}
			p, _ := h.SliceProgress()
			if len(p.Aside) != 1 || p.Aside[0].N != 2 || p.Aside[0].Done || p.Left != 0 || p.Done != 2 {
				t.Fatalf("%+v", p)
			}
			// revisited, it is the slice Next slice fixes
			if p, _ := h.SetSliceAside(2, false); p.Why != "fix" || p.Work.N != 2 {
				t.Fatalf("%+v", p)
			}
		})
	}
}

// A slice's prompt gives only the rules for the files it changes; a step
// whose files are not known gives every rule, each with its files.
func TestSlicePromptScopedRules(t *testing.T) {
	h, dir := startSliced(t, "## C1 Web\n- [ ] S1 Orders API: change src/main/java/shop/web/OrderController.java\n")
	src := filepath.Join(filepath.Dir(filepath.Dir(dir)), "src/main/java/shop/web/OrderController.java") // the slice's file, in the project
	_ = os.MkdirAll(filepath.Dir(src), 0o755)
	_ = os.WriteFile(src, []byte("class OrderController {}"), 0o644)
	h.mu.RLock()
	p := *h.profile
	h.mu.RUnlock()
	p.Rules = []workflow.Rule{
		{ID: "R1", Text: "money is BigDecimal"},
		{ID: "R2", Text: "migrations are append-only", Files: []string{"db/**"}},
		{ID: "R3", Text: "controllers return DTOs", Files: []string{"**/web/*.java"}},
	}
	if err := h.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	out, err := h.Compose("slice", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "money is BigDecimal") || !strings.Contains(out, "controllers return DTOs") || strings.Contains(out, "append-only") {
		t.Fatal("the slice changes a controller: R1 and R3, not R2:\n", out)
	}
	h.mu.RLock()
	other := ""
	for _, s := range h.wf.Steps {
		if s.ID != "slice" && s.Options.Rules {
			other = s.ID
			break
		}
	}
	h.mu.RUnlock()
	if other == "" {
		t.Skip("no other step with rules")
	}
	if out, _ = h.Compose(other, ""); !strings.Contains(out, "append-only") || !strings.Contains(out, "Rules for some files") {
		t.Fatalf("%s (files not known): every rule:\n%s", other, out)
	}
}
