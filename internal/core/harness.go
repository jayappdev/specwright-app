package core

// The Spec workflow's harness (internal/harness): people, who is
// responsible for each step and who approves it, named approvals, document
// versions, the add-only record, and superseded or obsolete items. Design:
// docs/design/2026-12-08-spec-personas-approvals.md §0, 2, 6 and 7.
//
// Only a person approves, through the app: no tool or flow can call any of
// this, and the AI's own proposals wait for a person to confirm them.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/session"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/trace"
	"workflowstudio/internal/workflow"
)

// HarnessStep is one step as the harness sees it.
type HarnessStep struct {
	Rule       harness.StepRule   `json:"rule"`
	Title      string             `json:"title"`
	Assignment harness.Assignment `json:"assignment"`
	Doc        *harness.Doc       `json:"doc,omitempty"` // the document the step writes, when it exists
	// Persona: the step's lead persona (nil: the step runs without one)
	Persona *harness.Persona `json:"persona,omitempty"`
	// Knowledge: the knowledge bases the persona brings to the step
	Knowledge []KBUse `json:"knowledge,omitempty"`
	// Compliance: Plan's Standards compliance table with its waivers, when
	// its persona has standards (Enforced)
	Compliance      []harness.Compliance `json:"compliance,omitempty"`
	ComplianceFound bool                 `json:"complianceFound,omitempty"`
	Enforced        bool                 `json:"enforced,omitempty"`
	// Reviews: the latest review by each supporting persona; Blocking: why
	// they stop the approval (a review running, an open CRITICAL finding)
	Reviews  []harness.Review `json:"reviews"`
	Blocking []string         `json:"blocking,omitempty"`
}

// HarnessView is the Spec workflow's harness for a feature.
type HarnessView struct {
	Feature   trace.Feature    `json:"feature"`
	Roles     []HarnessRole    `json:"roles"`
	People    []harness.Person `json:"people"`
	Steps     []HarnessStep    `json:"steps"`
	Record    []harness.Entry  `json:"record"` // oldest first: the feature's and the project's (constitution)
	Proposals []trace.Proposal `json:"proposals"`
	Me        string           `json:"me"` // the name approvals default to (git's user.name)
}

// HarnessRole is a role a person can have.
type HarnessRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// me is the name a person's actions are recorded under when they give
// none: git's global user.name, else "you".
func (h *Hub) me() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if n := gitUserName(ctx, os.Environ()); n != "" {
		return n
	}
	return "you"
}

// harnessOn: the open workflow is the Spec workflow.
func (h *Hub) harnessOn() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.harnessOnLocked()
}

// harnessOnLocked is harnessOn for callers that hold h.mu. Taking the read
// lock a second time is not safe: once a writer is waiting, the second
// RLock waits for it and the writer waits for the first, for ever.
func (h *Hub) harnessOnLocked() bool {
	return h.wf != nil && workflow.IsSpecKit(h.wf.ID)
}

// recordFor is where a step's events are recorded: the current feature's
// record, or the project's for the constitution (and before any feature).
func (h *Hub) recordFor(step string) (dir string, f trace.Feature, path string) {
	dir = h.specDir()
	if step != "constitution" {
		if ft, err := trace.Pick(dir, ""); err == nil {
			return dir, ft, harness.Path(dir, ft.Dir)
		}
	}
	return dir, trace.Feature{}, harness.Path(dir, "")
}

// stepAssignment is a step's people: the feature's own assignment, else
// the one named in the project's record before the feature existed (people
// are often named for every step before Specify makes the feature).
func (h *Hub) stepAssignment(step string) harness.Assignment {
	project, f, rec := h.recordFor(step)
	es, _ := harness.Read(rec)
	if f.Dir != "" {
		pr, _ := harness.Read(harness.Path(project, ""))
		es = append(pr, es...)
	}
	return harness.AssignmentOf(es, step)
}

// docPath is a step document's path ("" when the step writes none).
func docPath(project string, f trace.Feature, doc string) string {
	switch {
	case doc == "":
		return ""
	case doc == harness.ConstitutionDoc:
		return filepath.Join(project, ".specify", "memory", "constitution.md")
	case f.Dir == "":
		return ""
	}
	return filepath.Join(project, filepath.FromSlash(f.Dir), filepath.FromSlash(doc))
}

// snapshotDoc records a step document's new version when its text changed
// since the record last saw it. It gives the document's state (nil when
// the step writes none, or it does not exist yet).
func (h *Hub) snapshotDoc(step, run, person string) (*harness.Doc, error) {
	rule, _ := harness.Rule(step)
	project, f, rec := h.recordFor(step)
	p := docPath(project, f, rule.Doc)
	if p == "" {
		return nil, nil
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	es, err := harness.Read(rec)
	if err != nil {
		return nil, err
	}
	d := harness.DocOf(es, rule.Doc)
	hash := harness.DocHash(string(b))
	if hash == d.Hash {
		return &d, nil
	}
	action := harness.Changed
	if d.Version == "" {
		action = harness.Created
	}
	e := harness.Entry{Version: harness.NextVersion(d), Step: step, Persona: rule.Lead, Person: person, Action: action,
		Doc: rule.Doc, Hash: hash, Run: run, Description: rule.Doc + " " + map[string]string{harness.Created: "written", harness.Changed: "changed"}[action]}
	if err := harness.Append(rec, e); err != nil {
		return nil, err
	}
	d = harness.DocOf(append(es, e), rule.Doc)
	return &d, nil
}

// checkApprover: a step with a named approver is approved (or rejected)
// only by them.
func checkApprover(a harness.Assignment, by, title string) error {
	if a.Approver != "" && !strings.EqualFold(strings.TrimSpace(a.Approver), strings.TrimSpace(by)) {
		return fmt.Errorf("%s approves %s (named for this step): approve as %s, or change the approver", a.Approver, title, a.Approver)
	}
	return nil
}

// recordDecision records a person's decision on a step (before it takes
// effect: nothing moves on without a recorded approval). For an approval,
// it also writes the document's Document control table.
func (h *Hub) recordDecision(step, run, kind, comment, by string) error {
	rule, _ := harness.Rule(step)
	project, f, rec := h.recordFor(step)
	es, err := harness.Read(rec)
	if err != nil {
		return err
	}
	a := h.stepAssignment(step)
	title := h.stepTitle(step)
	if kind != "changes" {
		if err := checkApprover(a, by, title); err != nil {
			return err
		}
	}
	if kind == "approve" && step == "plan" {
		if err := h.checkCompliance(); err != nil {
			return err
		}
	}
	if kind == "approve" {
		if err := h.reviewBlocks(step); err != nil {
			return err
		}
	}
	if a.Approver != "" && strings.EqualFold(a.Approver, by) {
		by = a.Approver // as the project lists them
	}
	// the version being decided on: a run's own changes are the AI's
	d, err := h.snapshotDoc(step, run, map[bool]string{true: "AI"}[run != ""])
	if err != nil {
		return err
	}
	e := harness.Entry{Step: step, Persona: rule.Lead, Person: by, Run: run, Description: strings.TrimSpace(comment),
		Responsible: a.Responsible, Approver: a.Approver, Doc: rule.Doc}
	if p, ok, _ := harness.PersonaOf(h.Root(), step); ok {
		e.PersonaVersion = p.Ref() + " " + p.Hash
	}
	switch kind {
	case "approve":
		e.Action = harness.Approved
		if e.Description == "" {
			e.Description = title + " approved"
		}
	case "reject":
		e.Action = harness.Rejected
	default:
		e.Action = harness.ChangesRequested
	}
	if d != nil {
		e.Hash = d.Hash
		e.Version = d.Version
		if kind == "approve" {
			e.Version = harness.ApprovalVersion(*d)
		}
	} else {
		e.Doc = ""
	}
	if err := harness.Append(rec, e); err != nil {
		return err
	}
	if kind == "approve" && d != nil {
		if err := writeControl(docPath(project, f, rule.Doc), append(es, e), rule.Doc); err != nil {
			return err
		}
	}
	h.Bus.Publish(bus.Event{Type: "harness.changed", Step: step, Summary: fmt.Sprintf("%s %s by %s", title, e.Action, by)})
	return nil
}

// writeControl replaces a document's Document control table.
func writeControl(p string, es []harness.Entry, doc string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	out := harness.WithControl(string(b), harness.ControlTable(es, doc))
	if out == string(b) {
		return nil
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(out), 0o644); err != nil {
		return err
	}
	return fsutil.Replace(tmp, p)
}

func (h *Hub) stepTitle(step string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.wf != nil {
		if i := h.wf.Index(step); i >= 0 {
			return h.wf.Steps[i].Title
		}
	}
	return step
}

// DecideAs answers a paused run's gate as a named person: approve,
// changes or reject. In the Spec workflow the decision is recorded first,
// and a step with a named approver is approved or rejected only by them.
func (h *Hub) DecideAs(runID, kind, feedback, by string) error {
	switch kind {
	case "approve", "changes", "reject":
	default:
		return fmt.Errorf("unknown decision %q", kind)
	}
	h.mu.RLock()
	run := h.runs[runID]
	h.mu.RUnlock()
	if run == nil {
		return fmt.Errorf("run %s is not live (it may have been interrupted)", runID)
	}
	step := run.Session.Step
	// the phase rule: a tracked step is approved only when every item is
	// done or waived (queue.go)
	if kind == "approve" {
		if n := h.phaseOpen(step); n > 0 {
			return openError(step, n)
		}
	}
	if h.harnessOn() {
		if run.Session.State() != session.Paused {
			return fmt.Errorf("the %s run is not waiting for a decision", h.stepTitle(step))
		}
		by = strings.TrimSpace(by)
		if by == "" {
			by = h.me()
		}
		if err := h.recordDecision(step, runID, kind, feedback, by); err != nil {
			return err
		}
	}
	if err := run.Session.Decide(session.Decision{Kind: kind, Feedback: feedback}); err != nil {
		return err
	}
	if !h.harnessOn() {
		h.recordTrackDecision(step, runID, kind, feedback, by) // the work's own record (workrecord.go)
	}
	return nil
}

// ApproveDoc approves a step's document again after it changed since its
// approval (no run needed: the document is what is approved).
func (h *Hub) ApproveDoc(step, by, comment string) (HarnessView, error) {
	if !h.harnessOn() {
		return HarnessView{}, errors.New("approvals are recorded in the Spec workflow only")
	}
	if strings.TrimSpace(by) == "" {
		return HarnessView{}, errors.New("say who approves")
	}
	rule, _ := harness.Rule(step)
	if rule.Doc == "" {
		return HarnessView{}, fmt.Errorf("%s writes no document: it is approved at the end of its run", h.stepTitle(step))
	}
	if err := h.recordDecision(step, "", "approve", comment, strings.TrimSpace(by)); err != nil {
		return HarnessView{}, err
	}
	return h.SpecHarness("")
}

// AssignStep names who is responsible for a step and who approves it. New
// names are added to the project's people with the step's role.
func (h *Hub) AssignStep(step string, responsible []string, approver, waiver string) (HarnessView, error) {
	if h.Root() == "" {
		return HarnessView{}, errors.New("no workspace is open")
	}
	rule, _ := harness.Rule(step)
	approver = strings.Join(strings.Fields(approver), " ")
	var names []string
	for _, n := range responsible {
		if n = strings.Join(strings.Fields(n), " "); n != "" && !slices.ContainsFunc(names, func(s string) bool { return strings.EqualFold(s, n) }) {
			names = append(names, n)
		}
	}
	if len(names) == 0 || approver == "" {
		return HarnessView{}, errors.New("name who is responsible and who approves")
	}
	ps, err := harness.LoadPeople(h.Root())
	if err != nil {
		return HarnessView{}, err
	}
	role := ""
	if len(rule.Responsible) > 0 {
		role = rule.Responsible[0]
	}
	for i, n := range names {
		if i < len(rule.Responsible) {
			role = rule.Responsible[i]
		}
		ps, names[i] = harness.AddPerson(ps, n, role)
	}
	ps, approver = harness.AddPerson(ps, approver, "")
	if waiver = strings.Join(strings.Fields(waiver), " "); waiver != "" {
		ps, waiver = harness.AddPerson(ps, waiver, "")
	}
	if strings.EqualFold(waiver, approver) {
		waiver = ""
	}
	if err := harness.SavePeople(h.Root(), ps); err != nil {
		return HarnessView{}, err
	}
	_, _, rec := h.recordFor(step)
	if _, err := harness.Read(rec); err != nil {
		return HarnessView{}, err
	}
	if old := h.stepAssignment(step); strings.Join(old.Responsible, "\n") != strings.Join(names, "\n") || old.Approver != approver || old.Waiver != waiver {
		desc := fmt.Sprintf("%s: %s responsible, %s approves", h.stepTitle(step), strings.Join(names, ", "), approver)
		if waiver != "" {
			desc += ", " + waiver + " approves waivers"
		}
		e := harness.Entry{Step: step, Persona: rule.Lead, Person: h.me(), Action: harness.Assigned, Responsible: names, Approver: approver, Waiver: waiver,
			Description: desc}
		if err := harness.Append(rec, e); err != nil {
			return HarnessView{}, err
		}
	}
	return h.SpecHarness("")
}

// People are the project's people.
func (h *Hub) People() ([]harness.Person, error) {
	if h.Root() == "" {
		return []harness.Person{}, nil
	}
	return harness.LoadPeople(h.Root())
}

// SavePeople saves the project's people.
func (h *Hub) SavePeople(ps []harness.Person) ([]harness.Person, error) {
	if h.Root() == "" {
		return nil, errors.New("no workspace is open")
	}
	if err := harness.SavePeople(h.Root(), ps); err != nil {
		return nil, err
	}
	return harness.LoadPeople(h.Root())
}

// SpecHarness is the harness for a feature ("" = the current one): each
// step's rule, people and document version, the record and the open
// proposals. Documents changed since the record last saw them are
// recorded first.
func (h *Hub) SpecHarness(feature string) (HarnessView, error) {
	v := HarnessView{People: []harness.Person{}, Steps: []HarnessStep{}, Record: []harness.Entry{}, Proposals: []trace.Proposal{}, Me: h.me()}
	for _, r := range harness.Roles {
		v.Roles = append(v.Roles, HarnessRole{ID: r.ID, Name: r.Name})
	}
	if h.Root() == "" {
		return v, errors.New("no workspace is open")
	}
	ps, err := harness.LoadPeople(h.Root())
	if err != nil {
		return v, err
	}
	v.People = ps
	project := h.specDir()
	f, ferr := trace.Pick(project, feature)
	if ferr == nil {
		v.Feature = f
		// bring the trace (and its item record) up to date
		if _, err := h.withTrace(f.Name, nil); err != nil {
			return v, err
		}
		if t, err := trace.Load(project, f); err == nil {
			v.Proposals = append(v.Proposals, t.Proposals...)
		}
	}
	h.mu.RLock()
	var steps []workflow.Step
	if h.wf != nil {
		steps = append(steps, h.wf.Steps...)
	}
	h.mu.RUnlock()
	for _, s := range steps {
		rule, _ := harness.Rule(s.ID)
		var d *harness.Doc
		if ferr == nil || s.ID == "constitution" {
			if d, err = h.snapshotDoc(s.ID, "", ""); err != nil {
				return v, err
			}
		}
		_, _, rec := h.recordFor(s.ID)
		if _, err := harness.Read(rec); err != nil {
			return v, err
		}
		hs := HarnessStep{Rule: rule, Title: s.Title, Assignment: h.stepAssignment(s.ID), Doc: d, Reviews: h.stepReviews(s.ID)}
		hs.Blocking = harness.Blocking(hs.Reviews)
		if p, ok, _ := harness.PersonaOf(h.Root(), s.ID); ok {
			hs.Persona = &p
			hs.Knowledge = h.kbUses(h.Root(), p)
		}
		if s.ID == "plan" && h.standardsEnforced() {
			hs.Enforced = true
			if rows, found, err := h.planCompliance(); err == nil {
				hs.Compliance, hs.ComplianceFound = rows, found
			}
		}
		v.Steps = append(v.Steps, hs)
	}
	pr, err := harness.Read(harness.Path(project, ""))
	if err != nil {
		return v, err
	}
	v.Record = append(v.Record, pr...)
	if ferr == nil {
		fr, err := harness.Read(harness.Path(project, f.Dir))
		if err != nil {
			return v, err
		}
		v.Record = append(v.Record, fr...)
	}
	slices.SortStableFunc(v.Record, func(a, b harness.Entry) int { return a.At.Compare(b.At) })
	return v, nil
}

// mergeTrace brings a trace up to date with its documents' items, and
// records what changed in the feature's record.
func (h *Hub) mergeTrace(project string, f trace.Feature, t *trace.File, now []trace.Item, at time.Time) bool {
	before := append([]trace.Item(nil), t.Items...)
	changed := trace.Merge(t, now, at)
	if !changed || !h.harnessOn() {
		return changed
	}
	rec := harness.Path(project, f.Dir)
	people := map[string][]string{}
	entry := func(it trace.Item) harness.Entry {
		step := harness.StepOfDoc(textutil.FirstNonEmpty(it.Doc, "spec.md"))
		rule, _ := harness.Rule(step)
		if _, ok := people[step]; !ok {
			people[step] = h.stepAssignment(step).Responsible
		}
		// who changed the text is not known here (a run or a hand edit):
		// the entry names the step's responsible people
		return harness.Entry{At: at, Step: step, Persona: rule.Lead, Responsible: people[step], Doc: textutil.FirstNonEmpty(it.Doc, "spec.md")}
	}
	_ = harness.Append(rec, harness.ItemChanges(before, t.Items, entry)...)
	return changed
}

// ---- superseded and obsolete items ----

// ProposeObsolete records a proposal that an item is superseded by another
// (supersededBy) or obsolete. A person confirms or declines it.
func (h *Hub) ProposeObsolete(feature, item, supersededBy, reason, source, by string) (trace.Proposal, error) {
	var p trace.Proposal
	f, err := h.withTrace(feature, func(t *trace.File, _ *trace.Index) (bool, error) {
		var err error
		p, err = t.Propose(trace.Proposal{Item: item, SupersededBy: supersededBy, Reason: strings.TrimSpace(reason), Source: source, By: by})
		return err == nil, err
	})
	if err != nil {
		return p, err
	}
	desc := "Proposed " + map[bool]string{true: "superseded by " + p.SupersededBy, false: "obsolete"}[p.SupersededBy != ""] + ": " + p.Reason
	e := harness.Entry{Person: by, Item: p.Item, Action: harness.Proposed, Description: desc + " (" + p.ID + ")"}
	if rule, ok := harness.Rule(source); ok {
		e.Step, e.Persona = rule.Step, rule.Lead
	}
	if err := harness.Append(harness.Path(h.specDir(), f.Dir), e); err != nil {
		return p, err
	}
	h.Bus.Publish(bus.Event{Type: "harness.changed", Summary: p.ID + " proposed: " + p.Item})
	return p, nil
}

// SpecPropose records a Spec workflow run's proposal (spec_propose_obsolete).
func (h *Hub) SpecPropose(ctx context.Context, r builtin.SpecProposeArgs) (string, error) {
	a := h.runOf(ctx)
	if a == nil {
		return "", errors.New("there is no Spec workflow run to propose in")
	}
	step := a.Session.Step
	p, err := h.ProposeObsolete("", r.Item, r.SupersededBy, r.Reason, step, "AI ("+h.stepTitle(step)+")")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Proposed as %s (%s). A person confirms or declines it in the app; until then leave %s as it is.", map[bool]string{true: "superseded by " + p.SupersededBy, false: "obsolete"}[p.SupersededBy != ""], p.ID, p.Item), nil
}

// DecideProposal confirms or declines a proposal, as a named person. A
// confirmed item is struck through in spec.md and recorded.
func (h *Hub) DecideProposal(feature, id string, confirm bool, by, note string) (HarnessView, error) {
	by = strings.TrimSpace(by)
	at := time.Now().UTC().Truncate(time.Second)
	var p trace.Proposal
	var it trace.Item
	project := h.specDir()
	f, err := h.withTrace(feature, func(t *trace.File, _ *trace.Index) (bool, error) {
		var err error
		if p, it, err = t.DecideProposal(id, confirm, by, strings.TrimSpace(note), at); err != nil {
			return false, err
		}
		if confirm {
			// struck through in the spec under the same lock, so no merge
			// in between reads the item as active again
			ft, err := trace.Pick(project, t.Feature)
			if err != nil {
				return false, err
			}
			if err := trace.Strike(project, ft, it); err != nil {
				return false, err
			}
		}
		return true, nil
	})
	if err != nil {
		return HarnessView{}, err
	}
	e := harness.Entry{At: at, Step: "clarify", Persona: harness.ProductOwner, Person: by, Item: p.Item, Action: harness.Declined,
		Description: textutil.FirstNonEmpty(strings.TrimSpace(note), "Declined") + " (" + p.ID + ")"}
	if confirm {
		e.Action = harness.ObsoleteAct
		if it.Status == trace.Superseded {
			e.Action = harness.SupersededAct
		}
		e.Description = it.Status + byID(it.SupersededBy) + ": " + it.Reason + " (" + p.ID + ")"
		e.Hash = it.Hash
	}
	if err := harness.Append(harness.Path(project, f.Dir), e); err != nil {
		return HarnessView{}, err
	}
	h.Bus.Publish(bus.Event{Type: "harness.changed", Summary: p.ID + " " + p.State + " by " + by})
	return h.SpecHarness(f.Name)
}

// MarkObsolete marks an item superseded or obsolete at once, as a named
// person (a proposal confirmed by the same person).
func (h *Hub) MarkObsolete(feature, item, supersededBy, reason, by string) (HarnessView, error) {
	if strings.TrimSpace(by) == "" {
		return HarnessView{}, errors.New("say who marks it")
	}
	p, err := h.ProposeObsolete(feature, item, supersededBy, reason, "you", strings.TrimSpace(by))
	if err != nil {
		return HarnessView{}, err
	}
	return h.DecideProposal(feature, p.ID, true, by, "")
}

func byID(id string) string {
	if id == "" {
		return ""
	}
	return " by " + id
}
