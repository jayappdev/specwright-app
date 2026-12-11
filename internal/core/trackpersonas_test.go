package core

import (
	"strings"
	"testing"

	"codegen/internal/harness"
	"codegen/internal/workflow"
)

// Every step of every existing-project track has a lead persona.
func TestEveryTrackStepHasALead(t *testing.T) {
	for _, tr := range workflow.Tracks {
		for _, s := range tr.Steps {
			if trackLeads[s.Cmd] == "" {
				t.Fatalf("%s › %s (%s) has no lead", tr.Name, s.Title, s.Cmd)
			}
		}
	}
}

// A track step's prompt carries its lead, by command: Plan is the
// Developer's in Change (the Architect's in Feature), without Feature's
// compliance table.
func TestTrackStepPrompts(t *testing.T) {
	h, _ := newHub(t)
	want := map[string]map[string]string{
		workflow.TrackBugfix:    {"reproduce": "QA Engineer", "cause": "Reviewer", "fix": "Developer", "check": "QA Engineer"},
		workflow.TrackChange:    {"discover": "Developer", "specify": "Product Owner", "plan": "Developer", "implement": "Developer"},
		workflow.TrackModernize: {"inventory": "Developer", "slices": "Developer", "slice": "Developer"},
		workflow.TrackMigrate:   {"map": "Developer", "compare": "QA Engineer"},
	}
	for track, steps := range want {
		if _, err := h.SwitchTrack(track); err != nil {
			t.Fatal(err)
		}
		leads, err := h.TrackLeads()
		if err != nil {
			t.Fatal(err)
		}
		for step, name := range steps {
			extra, p, _ := h.personaPrompt(step)
			if p == nil || p.Name != name || leads[step].Name != name {
				t.Fatalf("%s › %s: %v, leads %v", track, step, p, leads[step])
			}
			if !strings.Contains(extra, "## Persona: "+name) || !strings.Contains(extra, "This step's own instructions (above) come first") {
				t.Fatalf("%s › %s:\n%s", track, step, extra)
			}
			if strings.Contains(extra, "Standards compliance") {
				t.Fatalf("%s › %s: no compliance table outside Feature", track, step)
			}
			// what the step sends: its own instructions, then the persona
			prompt, err := h.composeWith(step, "", extra)
			if err != nil {
				t.Fatal(err)
			}
			if i, j := strings.Index(prompt, "## How to run this step"), strings.Index(prompt, "## Persona: "); i < 0 || j < i {
				t.Fatalf("%s › %s: the step's instructions come first\n%s", track, step, prompt)
			}
		}
	}
	// a track run writes nothing to a feature's record
	_, p, used := h.personaPrompt("slice")
	h.recordConsulted("slice", "run-1", p, used)
	_, _, rec := h.recordFor("slice")
	if es, _ := harness.Read(rec); len(es) != 0 {
		t.Fatal("recorded", es)
	}
	// Feature keeps its own: Plan by the Architect, from the harness
	if _, err := h.SwitchTrack(workflow.TrackFeature); err != nil {
		t.Fatal(err)
	}
	if leads, _ := h.TrackLeads(); len(leads) != 0 {
		t.Fatal("Feature's people come from the harness", leads)
	}
	if r, _ := harness.Rule("plan"); r.Lead != harness.Architect {
		t.Fatal(r)
	}
}
