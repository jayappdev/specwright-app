// Package harness is the Spec workflow's rules layer (design: docs/design/
// 2026-12-08-spec-personas-approvals.md §0): who is responsible for each
// step and who approves it, the named approvals, document versions and the
// add-only record. It is enforced in code, never by asking the AI; the
// personas (who does a step's work) are a separate layer that cannot change
// any of it.
package harness

import (
	"slices"
	"strings"
)

// Persona ids (the roles people are asked for, and the step leads).
const (
	ProductOwner   = "product-owner"
	Architect      = "architect"
	Developer      = "developer"
	DevOps         = "devops"
	TechDocumentor = "tech-documentor"
	Reviewer       = "reviewer"
	QAEngineer     = "qa-engineer"
)

// Roles are the roles a person can have, in order, with their names.
var Roles = []struct{ ID, Name string }{
	{ProductOwner, "Product Owner"}, {Architect, "Architect"}, {Developer, "Developer"}, {DevOps, "DevOps"},
	{TechDocumentor, "Tech Documentor"}, {Reviewer, "Reviewer"}, {QAEngineer, "QA Engineer"},
}

// Renamed are persona ids that changed, old to new. A project's persona
// files, people's roles, kept versions and record entries that use an old
// id are read as the new one, so nothing saved before the rename is lost.
var Renamed = map[string]string{"tech-writer": TechDocumentor}

// CurrentID is a persona id after any rename.
func CurrentID(id string) string {
	if n, ok := Renamed[id]; ok {
		return n
	}
	return id
}

// oldIDs are the ids a persona had before (none for most).
func oldIDs(id string) []string {
	var out []string
	for o, n := range Renamed {
		if n == id {
			out = append(out, o)
		}
	}
	return out
}

// RoleName is a role's display name ("" when unknown).
func RoleName(id string) string {
	for _, r := range Roles {
		if r.ID == id {
			return r.Name
		}
	}
	return ""
}

// StepRule is what the harness enforces for one Spec workflow step.
type StepRule struct {
	Step string `json:"step"`
	// Lead and Support: the personas that do the step's work (the persona
	// layer runs them; the harness only names them, and records the lead)
	Lead    string   `json:"lead"`
	Support []string `json:"support,omitempty"`
	// Responsible: the roles asked for as the step's author(s)
	Responsible []string `json:"responsible"`
	// Doc: the document the step writes, whose version the approval
	// covers ("" = none: the approval covers the step's run)
	Doc string `json:"doc,omitempty"`
}

// Rules are the default step rules (section 1's table). The step → persona
// link lives here, never in the persona files.
var Rules = []StepRule{
	{Step: "constitution", Lead: Architect, Support: []string{Reviewer}, Responsible: []string{Architect}, Doc: ConstitutionDoc},
	{Step: "specify", Lead: ProductOwner, Responsible: []string{ProductOwner}, Doc: "spec.md"},
	// Clarify: the Architect and QA review it, so what the design and the
	// tests need settled is asked before the spec is approved
	{Step: "clarify", Lead: ProductOwner, Support: []string{Architect, QAEngineer}, Responsible: []string{ProductOwner}, Doc: "spec.md"},
	{Step: "plan", Lead: Architect, Support: []string{Developer}, Responsible: []string{Architect, Developer}, Doc: "plan.md"},
	{Step: "tasks", Lead: Developer, Support: []string{DevOps, TechDocumentor, QAEngineer}, Responsible: []string{Developer}, Doc: "tasks.md"},
	{Step: "analyze", Lead: Reviewer, Responsible: []string{Reviewer}},
	{Step: "implement", Lead: Developer, Support: []string{DevOps, TechDocumentor}, Responsible: []string{Developer}},
	{Step: "verify", Lead: QAEngineer, Responsible: []string{QAEngineer}},
	// Document is optional (the last step): the feature's docs set, home page first
	{Step: "document", Lead: TechDocumentor, Support: []string{ProductOwner}, Responsible: []string{TechDocumentor}, Doc: DocsHome},
}

// ConstitutionDoc is the constitution's name (it belongs to the project, not
// a feature).
const ConstitutionDoc = "constitution.md"

// DocsHome is the Document step's home page, in the feature's folder.
const DocsHome = "docs/README.md"

// Rule is a step's rule (ok false for a step the harness does not know,
// such as a custom one: it still gets a named approval and a record).
func Rule(step string) (StepRule, bool) {
	step = strings.TrimPrefix(strings.ToLower(step), "speckit.")
	i := slices.IndexFunc(Rules, func(r StepRule) bool { return r.Step == step })
	if i < 0 {
		return StepRule{Step: step}, false
	}
	return Rules[i], true
}

// StepOfDoc is the first step that writes a document ("" = none).
func StepOfDoc(doc string) string {
	for _, r := range Rules {
		if r.Doc == doc {
			return r.Step
		}
	}
	return ""
}
