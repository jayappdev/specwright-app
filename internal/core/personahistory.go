package core

// A persona's history (Library › Personas): every version a step ran with
// or a person saved, what changed from the one before, who changed it, and
// the runs that used it; and the warnings on a project's own version.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/harness"
	"workflowstudio/internal/trace"
)

// PersonaVersion is one version of a persona in its history.
type PersonaVersion struct {
	Version int    `json:"version"`
	Source  string `json:"source"`
	Hash    string `json:"hash"`
	Current bool   `json:"current"`
	// Kept: its text is known (kept when it was used or saved)
	Kept bool   `json:"kept"`
	Text string `json:"text,omitempty"`
	// Diff: from the version before it (empty for the first)
	Diff []harness.DiffLine `json:"diff,omitempty"`
	// Changed: who saved it, when and what changed (the record's entry)
	Changed *harness.Entry `json:"changed,omitempty"`
	Runs    []PersonaUse   `json:"runs"`
}

// PersonaUse is one time a version was used.
type PersonaUse struct {
	Feature string    `json:"feature,omitempty"` // "" = the project (Constitution)
	Step    string    `json:"step"`
	Run     string    `json:"run,omitempty"`
	At      time.Time `json:"at"`
	How     string    `json:"how"` // led, reviewed in the prompt, reviewed
}

// PersonaHistory is a persona's versions, newest first.
func (h *Hub) PersonaHistory(id string) ([]PersonaVersion, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	project := h.specDir()
	cur, _ := h.personaByID(root, id)
	if cur == nil {
		return nil, fmt.Errorf("there is no persona %q", id)
	}
	_ = harness.KeepVersion(project, *cur)
	kept, err := harness.KeptVersions(project, id)
	if err != nil {
		return nil, err
	}
	if b, ok := harness.BuiltinPersona(id); ok && !slices.ContainsFunc(kept, func(p harness.Persona) bool { return p.Hash == b.Hash }) {
		kept = append(kept, b)
		harness.SortVersions(kept)
	}
	out := []PersonaVersion{}
	byHash := map[string]int{}
	for _, p := range kept {
		byHash[p.Hash] = len(out)
		out = append(out, PersonaVersion{Version: p.Version, Source: p.Source, Hash: p.Hash, Current: p.Hash == cur.Hash, Kept: true, Text: p.Text, Runs: []PersonaUse{}})
	}
	// the record: who changed each version, and the runs that used it
	type rec struct {
		feature string
		path    string
	}
	recs := []rec{{"", harness.Path(project, "")}}
	for _, f := range trace.Features(project) {
		recs = append(recs, rec{f.Name, harness.Path(project, f.Dir)})
	}
	for _, r := range recs {
		es, _ := harness.Read(r.path)
		for _, e := range es {
			if e.Persona != id || e.PersonaVersion == "" {
				continue
			}
			ref, hash, _ := strings.Cut(e.PersonaVersion, " ")
			i, ok := byHash[hash]
			if !ok { // a version whose text was not kept (used before history was)
				v := 0
				fmt.Sscanf(ref, id+"@%d", &v)
				i = len(out)
				byHash[hash] = i
				out = append(out, PersonaVersion{Version: v, Source: "?", Hash: hash, Runs: []PersonaUse{}})
			}
			switch e.Action {
			case harness.PersonaChanged:
				e := e
				out[i].Changed = &e
			case harness.Consulted, harness.Reviewed:
				how := "led"
				switch {
				case e.Action == harness.Reviewed:
					how = "reviewed"
				case strings.HasPrefix(e.Description, "Checked against"):
					how = "reviewed in the prompt"
				}
				out[i].Runs = append(out[i].Runs, PersonaUse{Feature: r.feature, Step: e.Step, Run: e.Run, At: e.At, How: how})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b PersonaVersion) int {
		if a.Version != b.Version {
			return b.Version - a.Version
		}
		return strings.Compare(b.Source, a.Source)
	})
	for i := range out {
		slices.SortFunc(out[i].Runs, func(a, b PersonaUse) int { return b.At.Compare(a.At) })
		if i+1 < len(out) && out[i].Kept && out[i+1].Kept {
			out[i].Diff = harness.Diff(out[i+1].Text, out[i].Text)
		}
	}
	return out, nil
}

// keepPersona keeps a persona version's text next to the record.
func (h *Hub) keepPersona(p *harness.Persona) {
	if p != nil {
		_ = harness.KeepVersion(h.specDir(), *p)
	}
}

// personaWarnings are what may be wrong with a persona: for a project's
// own version, what LintPersona finds against the built-in; for any, a
// knowledge base that is missing or finds nothing yet.
func (h *Hub) personaWarnings(root string, p harness.Persona) []string {
	var out []string
	if p.Source == harness.Project {
		var b *harness.Persona
		if bp, ok := harness.BuiltinPersona(p.ID); ok {
			b = &bp
		}
		out = append(out, harness.LintPersona(p, b)...)
	}
	for _, k := range h.kbUses(root, p) {
		switch {
		case k.Missing:
			out = append(out, fmt.Sprintf("Its %s list names %q, which is not a knowledge base: remove it or create it", k.Key, k.ID))
		case !k.Indexed:
			out = append(out, fmt.Sprintf("%s is not indexed yet: searching it finds nothing (index it in Library › Knowledge)", k.Name))
		}
	}
	return out
}
