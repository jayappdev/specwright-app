package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/workflow"
)

// The work's last check asks for the lessons of the whole work, in the
// project's lessons; the other steps do not.
func TestWorkLessonsInLastCheck(t *testing.T) {
	h, _ := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackBugfix); err != nil {
		t.Fatal(err)
	}
	p, err := h.Compose("check", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Lessons for the next bug fix", "lessons/lessons.md", `"## Bug fix: <the topic`, "- The plan missed:", "## Known pitfalls"} {
		if !strings.Contains(p, want) {
			t.Errorf("Verify asks for %q", want)
		}
	}
	if p, _ := h.Compose("fix", ""); strings.Contains(p, "## Lessons for the next") {
		t.Fatal("only the last check")
	}
}

// A knowledge base the work drew on gets an add-on page, never a change
// to its own files.
func TestWorkLessonsAddons(t *testing.T) {
	g := workLessons("billing/lessons/lessons.md", "migration", []KnowledgeBase{{ID: "oracle-guide", Name: "Oracle to Postgres guide"}})
	for _, want := range []string{"billing/lessons/addons/oracle-guide.md", `"Oracle to Postgres guide"`, "# Add-on to", "Never change the knowledge base's own files"} {
		if !strings.Contains(g, want) {
			t.Errorf("missing %q:\n%s", want, g)
		}
	}
	if g := workLessons("lessons/lessons.md", "feature", nil); strings.Contains(g, "add-on") {
		t.Fatal("no knowledge base: no add-on")
	}
}

// The planning steps read the lessons too; the checks write them.
func TestLessonsSteps(t *testing.T) {
	for _, c := range []string{workflow.SlicesCmd, workflow.MapCmd, workflow.InventoryCmd, workflow.ChangePlanCmd, workflow.CauseCmd, "/speckit.plan", workflow.SliceCmd} {
		if !readsLessons(c) {
			t.Errorf("%s reads the lessons", c)
		}
	}
	for _, c := range []string{workflow.BugCheckCmd, workflow.ChangeCheckCmd, workflow.SliceCheckCmd, workflow.CompareCmd, workflow.VerifyCmd} {
		if !writesLessons(c) || !writesBaseline(c) {
			t.Errorf("%s writes the lessons and the baseline", c)
		}
	}
	if readsLessons(workflow.DiscoverCmd) || writesLessons(workflow.DiscoverCmd) {
		t.Fatal("Discover documents the code as it is")
	}
}

// An add-on page is listed for its knowledge base, and adding it makes it
// one more source, the others kept.
func TestKBAddons(t *testing.T) {
	h, ws := newHub(t)
	_ = os.WriteFile(filepath.Join(ws, "guide.md"), []byte("# Guide\n\nStep 1."), 0o644)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Migration guide", Sources: []KBSource{{Kind: "file", Value: "guide.md"}}})
	if err != nil {
		t.Fatal(err)
	}
	if as, _ := h.KBAddons(); len(as) != 0 {
		t.Fatal(as)
	}
	dir := filepath.Join(ws, "lessons", addonsDir)
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, kb.ID+".md"), []byte("# Add-on to Migration guide\n\n## Sequences\n\nReset them after the copy."), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "gone.md"), []byte("# Add-on to a deleted one"), 0o644)
	as, err := h.KBAddons()
	if err != nil || len(as) != 1 || as[0].KB != kb.ID || as[0].Added || as[0].Path != "lessons/addons/"+kb.ID+".md" {
		t.Fatalf("%+v %v", as, err)
	}
	if err := h.AddKBAddon(kb.ID); err != nil {
		t.Fatal(err)
	}
	if as, _ := h.KBAddons(); !as[0].Added {
		t.Fatal("added")
	}
	for _, k := range h.loadKBs(ws) {
		if k.ID == kb.ID && (len(k.Sources) != 2 || k.Sources[0].Value != "guide.md") {
			t.Fatalf("its own source kept: %+v", k.Sources)
		}
	}
	if err := h.AddKBAddon(kb.ID); err != nil {
		t.Fatal("twice is once:", err)
	}
	if err := h.AddKBAddon("nope"); err == nil {
		t.Fatal("no such add-on")
	}
}

// A feature verified in a project with a baseline is added to it.
func TestFeatureVerifyBaseline(t *testing.T) {
	dir := t.TempDir()
	if strings.Contains(verifyGuide(dir, ""), "bring it up to date with the feature") {
		t.Fatal("no baseline: nothing to update")
	}
	_ = os.MkdirAll(filepath.Join(dir, baselineDir), 0o755)
	_ = os.WriteFile(filepath.Join(dir, baselineDir, "requirements.md"), []byte("# Requirements"), 0o644)
	if !strings.Contains(verifyGuide(dir, ""), "bring it up to date with the feature") {
		t.Fatal("the baseline is brought up to date")
	}
}
