package core

import (
	"strings"
	"testing"

	"workflowstudio/internal/harness"
	"workflowstudio/internal/workflow"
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
	// the lead's knowledge bases show on the step: added to the persona
	if _, err := h.SwitchTrack(workflow.TrackBugfix); err != nil {
		t.Fatal(err)
	}
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Payments handbook", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.SetPersonaKnowledge(harness.Developer, harness.KnowledgeKey, []string{kb.ID}); err != nil {
		t.Fatal(err)
	}
	leads, _ := h.TrackLeads()
	if k := leads["fix"].Knowledge; len(k) != 1 || k[0].Name != "Payments handbook" || k[0].Key != harness.KnowledgeKey {
		t.Fatalf("%+v", k)
	}
	if k := leads["cause"].Knowledge; len(k) != 0 {
		t.Fatal("the Reviewer's are its own", k)
	}
	// a track run writes nothing to a feature's record
	_, p, used := h.personaPrompt("slice")
	h.recordConsulted("slice", "run-1", p, used)
	_, _, rec := h.recordFor("slice")
	es, _ := harness.Read(rec)
	for _, e := range es {
		if e.Run == "run-1" {
			t.Fatal("recorded", e)
		}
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

// Library › Personas lists the track steps each persona leads, once per
// command: Discover once, in the four tracks that have it.
func TestTrackStepsLedBy(t *testing.T) {
	dev := trackStepsLedBy(harness.Developer)
	var disc *harness.TrackStepLead
	for i := range dev {
		if dev[i].Cmd == workflow.DiscoverCmd {
			if disc != nil {
				t.Fatal("Discover listed twice")
			}
			disc = &dev[i]
		}
	}
	if disc == nil || disc.Title != "Discover" || len(disc.Tracks) != 4 {
		t.Fatalf("Discover = %+v", disc)
	}
	n := 0
	for _, id := range []string{harness.Developer, harness.ProductOwner, harness.QAEngineer, harness.Reviewer} {
		for _, s := range trackStepsLedBy(id) {
			n++
			if trackLeads[s.Cmd] != id {
				t.Fatalf("%s listed for %s", s.Cmd, id)
			}
		}
	}
	if n != len(trackLeads) {
		t.Fatalf("%d steps listed, %d have leads", n, len(trackLeads))
	}
	if len(trackStepsLedBy(harness.Architect)) != 0 {
		t.Fatal("the Architect leads no track step")
	}
}
