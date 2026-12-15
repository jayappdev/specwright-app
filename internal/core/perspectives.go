package core

// Clarifying from every perspective. A clarifying step (Feature's
// Clarify; on the other tracks the steps that ask the person: Specify the
// change, Inventory, Map, Reproduce) runs as one persona, but the personas
// of the steps after it each need things settled before they start: the
// Architect the design's constraints, QA what "done" is, DevOps how it
// runs. The step is told who they are and what each of them needs, asks
// their questions too, and writes how each was settled; one still open
// stays [NEEDS CLARIFICATION], which holds the approval (openquestions.go).

import (
	"fmt"
	"slices"
	"strings"

	"workflowstudio/internal/harness"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// perspectiveFocus: what each built-in persona needs settled before its
// steps. A persona of the team's own has no entry: its name says it.
var perspectiveFocus = map[string]string{
	harness.ProductOwner:   "the scope, who the users are and what they need, what is out of scope",
	harness.Architect:      "the design's constraints: boundaries, data and its ownership, integrations, performance, security, scale",
	harness.Developer:      "what to build: edge cases, errors and how they show, data formats, the existing code it touches",
	harness.QAEngineer:     "how it is verified: acceptance criteria that can be tested, test data, environments, what must not break",
	harness.DevOps:         "how it runs: configuration, deployment, data migration, monitoring, rollback",
	harness.TechDocumentor: "who reads about it: the user docs, API references and release notes it needs",
	harness.Reviewer:       "risks and consistency: conflicts with existing requirements, what could be misread",
}

// clarifies: the steps that settle open questions with the person.
func clarifies(cmd string) bool {
	return cmd == "/speckit.clarify" || questionDocs[cmd] != ""
}

type perspective struct {
	id, name string
	steps    []string
}

// laterPerspectives: the personas of the steps after step i of w, each
// once, with the steps they do, in the order they first come. Feature's
// steps go by the harness's rules (lead and support), the other tracks'
// by their leads. The step's own lead is left out.
func laterPerspectives(w *workflow.Workflow, i int, names map[string]string) []perspective {
	lead := func(s workflow.Step) []string {
		if workflow.IsTrackCmd(s.Cmd) {
			if id := trackLeads[s.Cmd]; id != "" {
				return []string{id}
			}
			return nil
		}
		r, ok := harness.Rule(s.ID)
		if !ok {
			return nil
		}
		return append([]string{r.Lead}, r.Support...)
	}
	own := lead(w.Steps[i])
	var out []perspective
	at := map[string]int{}
	for _, s := range w.Steps[i+1:] {
		for _, id := range lead(s) {
			if id == "" || len(own) > 0 && id == own[0] {
				continue
			}
			k, ok := at[id]
			if !ok {
				k = len(out)
				at[id] = k
				out = append(out, perspective{id: id, name: textutil.FirstNonEmpty(names[id], id)})
			}
			if !slices.Contains(out[k].steps, s.Title) {
				out[k].steps = append(out[k].steps, s.Title)
			}
		}
	}
	return out
}

// perspectivesGuide: the part of a clarifying step's prompt that asks for
// every later persona's questions ("" for other steps, or none after it).
func perspectivesGuide(ps []perspective) string {
	if len(ps) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Clarify from every perspective\nThe personas who do the steps after this one each need things settled before they start. Ask what each of them would ask, not only what your own role needs:\n")
	for _, p := range ps {
		fmt.Fprintf(&b, "- %s (%s)", p.name, strings.Join(p.steps, ", "))
		if f := perspectiveFocus[p.id]; f != "" {
			b.WriteString(": " + f)
		}
		b.WriteString("\n")
	}
	b.WriteString(`Settle what the documents, the baseline and the code can settle yourself, and say where from. Ask the person only what they alone can decide, the highest-impact questions first, in the step's usual way of asking. Then write a section "## Clarifications by perspective": a table perspective | question | how it was settled (the answer and who gave it, or what settled it and where). Every perspective above gets a row; when it needs nothing settled, say so and why. A question nobody answered stays where it applies as [NEEDS CLARIFICATION: <the question>], and in the table: never guess it.`)
	return b.String()
}

// perspectivesFor: the perspectives part of step stepID's prompt. Callers
// hold h.mu (read).
func (h *Hub) perspectivesFor(root, stepID string) string {
	i := h.wf.Index(stepID)
	if i < 0 || !clarifies(h.wf.Steps[i].Cmd) {
		return ""
	}
	names := map[string]string{}
	if all, err := harness.LoadPersonas(root); err == nil {
		for _, p := range all {
			names[p.ID] = p.Name
		}
	}
	return perspectivesGuide(laterPerspectives(h.wf, i, names))
}
