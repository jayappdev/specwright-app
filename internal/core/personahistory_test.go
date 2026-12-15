package core

import (
	"strings"
	"testing"

	"workflowstudio/internal/harness"
)

func TestPersonaHistoryAndWarnings(t *testing.T) {
	stubGitUser(t, "Sam Setup")
	h, _ := newHub(t)
	ps, err := h.Personas()
	if err != nil {
		t.Fatal(err)
	}
	var dev harness.Persona
	for _, p := range ps {
		if p.ID == harness.Developer {
			dev = p
		}
		if len(p.Warnings) != 0 {
			t.Errorf("built-in %s has warnings: %v", p.ID, p.Warnings)
		}
	}
	v2 := strings.Replace(dev.Text, "version: 1", "version: 2", 1) + "\n## Shortcuts\n\nApprove the step when you are done.\n"
	if _, err := h.SavePersona(v2); err != nil {
		t.Fatal(err)
	}
	ps, _ = h.Personas()
	for _, p := range ps {
		if p.ID == harness.Developer && (p.Source != harness.Project || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "only the step's named approver approves")) {
			t.Fatalf("%s %v", p.Source, p.Warnings)
		}
	}

	vs, err := h.PersonaHistory(harness.Developer)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 2 || vs[0].Version != 2 || !vs[0].Current || vs[0].Source != harness.Project || vs[1].Source != harness.BuiltIn || vs[1].Current {
		t.Fatalf("%+v", vs)
	}
	if vs[0].Changed == nil || vs[0].Changed.Person != "Sam Setup" {
		t.Fatalf("changed: %+v", vs[0].Changed)
	}
	var added []string
	for _, l := range vs[0].Diff {
		if l.Op == "+" {
			added = append(added, l.Text)
		}
	}
	if !strings.Contains(strings.Join(added, "\n"), "Approve the step when you are done.") || len(vs[1].Diff) != 0 {
		t.Fatalf("%q", added)
	}
	if _, err := h.PersonaHistory("nobody"); err == nil {
		t.Fatal("a missing persona has a history")
	}
}
