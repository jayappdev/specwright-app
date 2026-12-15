package core

import (
	"strings"
	"testing"

	"workflowstudio/internal/workflow"
)

// Clarify asks for the later personas' questions; other steps do not.
func TestClarifyPerspectives(t *testing.T) {
	h, _ := newHub(t)
	p, err := h.Compose("clarify", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Clarify from every perspective", "- Architect (Plan", "- QA Engineer (", "- DevOps (", "## Clarifications by perspective", "Reviewed by: Architect"} {
		if !strings.Contains(p, want) {
			t.Errorf("Clarify's prompt has %q", want)
		}
	}
	if strings.Contains(p, "- Product Owner (") {
		t.Fatal("not Clarify's own lead")
	}
	if p, _ := h.Compose("plan", ""); strings.Contains(p, "Clarify from every perspective") {
		t.Fatal("only the clarifying steps")
	}
}

// On a track, the steps that ask the person get the later leads.
func TestTrackPerspectives(t *testing.T) {
	h, _ := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackMigrate); err != nil {
		t.Fatal(err)
	}
	h.mu.RLock()
	i := -1
	for k, s := range h.wf.Steps {
		if s.Cmd == workflow.MapCmd {
			i = k
		}
	}
	ps := laterPerspectives(h.wf, i, map[string]string{"qa-engineer": "QA Engineer"})
	h.mu.RUnlock()
	g := perspectivesGuide(ps)
	if !strings.Contains(g, "QA Engineer (Pin behaviour") || strings.Contains(g, "- developer (Map") {
		t.Fatalf("%s", g)
	}
	if perspectivesGuide(nil) != "" {
		t.Fatal("no later personas: nothing")
	}
}
