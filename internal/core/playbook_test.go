package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowwright/internal/workflow"
)

func TestSuggestTrack(t *testing.T) {
	for text, want := range map[string]string{
		"Orders fail with HTTP 500 when the discount is 100%":       workflow.TrackBugfix,
		"Upgrade from Java 11 to Java 21 and Spring Boot 3":         workflow.TrackModernize,
		"Move the reports database from Oracle to PostgreSQL":       workflow.TrackMigrate,
		"Refactor the checkout module to remove duplicate code":     workflow.TrackRefactor,
		"Let customers pay with store credit":                       workflow.TrackChange,
		"Build an app from scratch for booking meeting rooms":       workflow.TrackFeature,
		"The login page crashes after the session times out":        workflow.TrackBugfix,
		"Replace deprecated APIs flagged by CVE scans in libraries": workflow.TrackModernize,
	} {
		s := SuggestTrack(text)
		if s.Track != want || s.Name == "" || s.Why == "" || s.Step == "" {
			t.Errorf("%q: %+v, want %s", text, s, want)
		}
	}
	if s := SuggestTrack("Let customers pay with store credit"); s.Step != "specify" {
		t.Fatal("the sentence goes into the step that asks for it:", s.Step)
	}
	if s := SuggestTrack("orders fail"); s.Step != "reproduce" {
		t.Fatal(s.Step)
	}
}

// The slice board, and a finished modernization saved as a playbook.
func TestSlicesAndPlaybook(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SavePlaybook("", ""); err == nil {
		t.Fatal("no work yet")
	}
	dir := filepath.Join(ws, "changes", "001-java-21")
	_ = os.MkdirAll(dir, 0o755)
	write := func(n, s string) { _ = os.WriteFile(filepath.Join(dir, n), []byte(s), 0o644) }
	write("inventory.md", "# Inventory\n\nJava 11 to 21; javax to jakarta in 40 files.\n")
	write("slices.md", "# Slices\n\n- [x] S1 Build: Gradle 8 and the toolchain\n- [x] **S2** Persistence - javax to jakarta\n- [ ] S3 Web layer: controllers\n- [ ] S3 again\n")
	write("verify-S1.md", "VERIFIED\n")
	write("verify-S2.md", "# Check\n\n**NOT VERIFIED**\n")
	w, err := h.TrackWorkOf("")
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Slices) != 3 {
		t.Fatal(w.Slices)
	}
	s1, s2, s3 := w.Slices[0], w.Slices[1], w.Slices[2]
	if s1.Name != "Build" || s1.Detail != "Gradle 8 and the toolchain" || !s1.Done || s1.Verdict != "VERIFIED" || !s1.Passed || s1.Check != "verify-S1.md" {
		t.Fatal(s1)
	}
	if s2.Name != "Persistence" || s2.Verdict != "NOT VERIFIED" || s2.Passed {
		t.Fatal(s2)
	}
	if s3.Done || s3.Verdict != "" || s3.Name != "Web layer" {
		t.Fatal(s3)
	}
	name, err := h.SavePlaybook("", "")
	if err != nil || name != "playbook-java-21-001" {
		t.Fatal(name, err)
	}
	l, err := h.projectSkill(ws, name)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(skillAbs(ws, l.Path))
	md := string(b)
	for _, want := range []string{"name: playbook-java-21-001", "description: Playbook from modernize", "## Slices, in the order that worked", "2. Persistence (NOT VERIFIED)", "## What the upgrade touched", "javax to jakarta in 40 files", "## How the work was sliced"} {
		if !strings.Contains(md, want) {
			t.Fatalf("playbook lacks %q:\n%s", want, md)
		}
	}
	if _, err := h.SavePlaybook("", name); err == nil {
		t.Fatal("never over another skill")
	}
}

// The reading steps' own model is kept with the workflow.
func TestReadModel(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackChange); err != nil {
		t.Fatal(err)
	}
	wf, _ := h.Workflow()
	wf.ReadModel = " cheap-model "
	if err := h.SaveWorkflow(*wf); err != nil {
		t.Fatal(err)
	}
	if w, _ := workflow.Load(ws, "change"); w.ReadModel != "cheap-model" {
		t.Fatal(w.ReadModel)
	}
}
