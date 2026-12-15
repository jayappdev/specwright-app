package core

// Personas for the existing-project tracks (Bugfix, Change, Refactor,
// Modernize, Migrate). Feature's steps get theirs from the harness's
// rules, by step id (personas.go); these tracks reuse ids such as plan and
// implement for different work, so their leads go by the step's command.
// The persona's instructions are written for Feature: the step's own come
// first, and what the persona says of Feature's documents and ids carries
// over to this work's documents. No standards-compliance table (Feature's
// Plan only), and the run is not written to a feature's record.

import (
	"fmt"
	"slices"
	"strings"

	"workflowstudio/internal/harness"
	"workflowstudio/internal/workflow"
)

// trackLeads: the lead persona of each track step, by its command.
var trackLeads = map[string]string{
	workflow.DiscoverCmd:     harness.Developer,
	workflow.ChangePlanCmd:   harness.Developer,
	workflow.InventoryCmd:    harness.Developer,
	workflow.MapCmd:          harness.Developer,
	workflow.SlicesCmd:       harness.Developer,
	workflow.ChangeSpecCmd:   harness.ProductOwner,
	workflow.ReproduceCmd:    harness.QAEngineer,
	workflow.CharacterizeCmd: harness.QAEngineer,
	workflow.BugCheckCmd:     harness.QAEngineer,
	workflow.ChangeCheckCmd:  harness.QAEngineer,
	workflow.SliceCheckCmd:   harness.QAEngineer,
	workflow.CompareCmd:      harness.QAEngineer,
	workflow.CauseCmd:        harness.Reviewer,
	workflow.FixCmd:          harness.Developer,
	workflow.ChangeDoCmd:     harness.Developer,
	workflow.SliceCmd:        harness.Developer,
}

// trackStepsLedBy lists the track steps persona id leads, once per
// command, in the order the tracks list them (Library › Personas).
func trackStepsLedBy(id string) []harness.TrackStepLead {
	var out []harness.TrackStepLead
	at := map[string]int{}
	for _, t := range workflow.Tracks {
		for _, s := range t.Steps {
			if trackLeads[s.Cmd] != id {
				continue
			}
			i, ok := at[s.Cmd]
			if !ok {
				i = len(out)
				at[s.Cmd] = i
				out = append(out, harness.TrackStepLead{Cmd: s.Cmd, Title: s.Title})
			} else if !slices.Contains(strings.Split(out[i].Title, " / "), s.Title) {
				out[i].Title += " / " + s.Title
			}
			out[i].Tracks = append(out[i].Tracks, t.Name)
		}
	}
	return out
}

// trackPersonaNote: how a Feature persona applies to a track step.
const trackPersonaNote = "This step's own instructions (above) come first: what to read, what to write, what not to change and whether to commit. The persona is written for new features; where it names the Spec workflow's documents, ids or steps (spec.md, plan.md, tasks.md, FR/SC/DES/T ids, Tasks, the feature branch), apply the same care to this work's documents and the baseline, and skip what has no counterpart here."

// sliceScope: in the slice loop (Next slice, Verify slice) the Feature
// personas made each small slice a feature's worth of work: tasks, design
// patterns, new integration tests, coverage, every test run several times,
// the branch's whole diff (longer every slice). The slice keeps to itself.
const sliceScope = "This is one slice of a larger change, not a new feature: keep to the slice, and keep its changes applied even when they do not build yet (never roll them back). From the persona, skip what a slice does not need: writing tasks, design patterns or dependency injection the slice does not call for, new integration tests, spec_report, coverage reports, running a test more than once to show it is stable, and reviewing the branch's whole diff (review only what this slice changed)."

// sliceLoop: the steps repeated once per slice.
var sliceLoop = []string{workflow.SliceCmd, workflow.SliceCheckCmd, workflow.CompareCmd}

// trackLead is the lead persona of the open workflow's step stepID, when
// it is a track step.
func (h *Hub) trackLead(root, stepID string) (harness.Persona, bool) {
	id := trackLeads[h.stepCmd(stepID)]
	if id == "" {
		return harness.Persona{}, false
	}
	ps, _ := harness.LoadPersonas(root)
	for _, p := range ps {
		if p.ID == id {
			return p, true
		}
	}
	return harness.Persona{}, false
}

// stepCmd is the command of the open track workflow's step stepID ("" for
// Feature).
func (h *Hub) stepCmd(stepID string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.wf != nil && !workflow.IsSpecKit(h.wf.ID) {
		if i := h.wf.Index(stepID); i >= 0 {
			return h.wf.Steps[i].Cmd
		}
	}
	return ""
}

// trackPersonaPrompt: personaPrompt for a track step: its lead's
// instructions, and what the lead's knowledge bases (and its enterprise
// standards, when it has any) say about the step's input.
func (h *Hub) trackPersonaPrompt(root, stepID string) (string, *harness.Persona, []consulted) {
	p, ok := h.trackLead(root, stepID)
	if !ok {
		return "", nil, nil
	}
	var b strings.Builder
	note, body := trackPersonaNote, p.Body
	if slices.Contains(sliceLoop, h.stepCmd(stepID)) {
		note += " " + sliceScope
		body = personaCore(body)
	}
	fmt.Fprintf(&b, "## Persona: %s\nYou do this step as the %s. %s\n\n%s\n", p.Name, p.Name, note, body)
	var queries []string
	h.mu.RLock()
	if i := h.wf.Index(stepID); i >= 0 {
		if in := strings.TrimSpace(h.wf.Steps[i].Input); in != "" {
			queries = append(queries, in)
		}
	}
	h.mu.RUnlock()
	var used []consulted
	if len(queries) > 0 && len(p.Standards) > 0 {
		if text, us := h.searchKBs(p.Standards, queries, true); text != "" {
			used = append(used, us...)
			b.WriteString("\n## Enterprise standards (follow these)\nPassages from the organization's standards that apply to this work. Search for more with `search_knowledge` where the work touches other topics.\n\n" + text)
		}
	}
	if len(queries) > 0 && len(p.Knowledge) > 0 {
		if text, us := h.searchKBs(p.Knowledge, queries, false); text != "" {
			used = append(used, us...)
			b.WriteString("\n## Context from the persona's knowledge bases\n" + text)
		}
	}
	return b.String(), &p, used
}

// StepLead names the lead persona of each step of the open workflow
// (step id → persona name), for the step's header.
type StepLead struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version int    `json:"version"`
	// Knowledge: the persona's knowledge bases (and standards), which the
	// step searches with its input
	Knowledge []KBUse `json:"knowledge"`
}

// TrackLeads lists the open track workflow's steps' leads (empty for
// Feature, whose steps show their people from the harness).
func (h *Hub) TrackLeads() (map[string]StepLead, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	out := map[string]StepLead{}
	h.mu.RLock()
	var ids []string
	if h.wf != nil && !workflow.IsSpecKit(h.wf.ID) {
		for _, s := range h.wf.Steps {
			ids = append(ids, s.ID)
		}
	}
	h.mu.RUnlock()
	for _, id := range ids {
		if p, ok := h.trackLead(root, id); ok {
			out[id] = StepLead{ID: p.ID, Name: p.Name, Version: p.Version, Knowledge: h.kbUses(root, p)}
		}
	}
	return out, nil
}

// personaCore: a persona for a slice, which is small and repeated many
// times: who it is (the text before its first section) and what it never
// does. Its duties are written for a whole feature (tasks, design
// patterns, reviewing the branch's diff), which a slice skips anyway.
func personaCore(body string) string {
	parts := strings.Split(body, "\n## ")
	out := []string{strings.TrimSpace(parts[0])}
	for _, sec := range parts[1:] {
		if strings.HasPrefix(strings.ToLower(sec), "you never") {
			out = append(out, "## "+strings.TrimSpace(sec))
		}
	}
	return strings.Join(out, "\n\n")
}
