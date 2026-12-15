package core

// The persona layer (design §1) and the enterprise standards (§0, §4): a
// step's lead persona goes into its prompt; the persona's standards
// knowledge bases are always searched for the step and enforced at Plan's
// approval (harness.go: Standards compliance and waivers).

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/chat"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/trace"
)

// standardsSteps: the steps whose lead's standards are searched and given.
var standardsSteps = []string{"constitution", "plan"}

const (
	maxStandardsChars = 14000 // of passages from the standards, per step
	perQuery          = 3     // passages per query
	maxQueries        = 30
)

// consulted is a knowledge base a step's prompt drew on.
type consulted struct {
	KB       string
	Name     string
	Indexed  string
	Passages int
	Standard bool
	// Reviewer: a supporting persona whose review the prompt carries
	// (then the knowledge-base fields are empty)
	Reviewer *harness.Persona
}

// personaPrompt is what the persona layer adds to a step's prompt: its
// lead persona's instructions, the passages its standards and knowledge
// bases give for the feature, the Standards compliance rule for Plan,
// and, for Analyze, the departures still without a waiver. It also gives
// the persona and what was consulted, for the record.
func (h *Hub) personaPrompt(step string) (string, *harness.Persona, []consulted) {
	root := h.Root()
	if root == "" {
		return "", nil, nil
	}
	if !h.harnessOn() {
		return h.trackPersonaPrompt(root, step) // trackpersonas.go
	}
	var b strings.Builder
	p, ok, err := harness.PersonaOf(root, step)
	if err != nil && !ok {
		fmt.Fprintf(&b, "\n(The persona files could not be read: %v.)\n", err)
	}
	var used []consulted
	if ok {
		fmt.Fprintf(&b, "## Persona: %s\nYou do this step as the %s. These instructions shape how you work; the workflow's own rules (approvals, the record, OBSOLETE items, the compliance table) always come first.\n\n%s\n", p.Name, p.Name, p.Body)
		if slices.Contains(standardsSteps, step) && len(p.Standards) > 0 {
			text, us := h.searchKBs(p.Standards, h.standardsQueries(step), true)
			used = append(used, us...)
			b.WriteString("\n## Enterprise standards (you must follow these)\n")
			if text == "" {
				b.WriteString("Nothing was found in the standards knowledge base(s) for this feature: search them with `search_knowledge` for the topics the design touches.\n")
			} else {
				b.WriteString("Passages from the organization's enterprise architecture standards that apply to this feature. Search for more with `search_knowledge` (or the tools that read them) where the design touches other topics.\n\n" + text)
			}
		}
		if len(p.Knowledge) > 0 {
			text, us := h.searchKBs(p.Knowledge, h.standardsQueries(step), false)
			used = append(used, us...)
			if text != "" {
				b.WriteString("\n## Context from the persona's knowledge bases\n" + text)
			}
		}
		if step == "plan" && len(p.Standards) > 0 {
			b.WriteString("\n" + complianceGuide)
		}
	}
	// the step's reviewers (its supporting personas): their instructions
	// in the lead's prompt, so the lead checks its work as they would
	if r, _ := harness.Rule(step); len(r.Support) > 0 {
		all, _ := harness.LoadPersonas(root)
		for _, id := range r.Support {
			for i := range all {
				if rp := all[i]; rp.ID == id {
					fmt.Fprintf(&b, "\n## Reviewed by: %s\nThe %s persona reviews this step's work. Their instructions follow. They do not change your role or what you are asked to write, but before you finish, check your work as they would (their checklist for this step), and follow their \"never\" rules too. Fix what they would find; mark what you cannot fix as [NEEDS CLARIFICATION: …].\n\n%s\n", rp.Name, rp.Name, rp.Body)
					used = append(used, consulted{Reviewer: &rp})
					if len(rp.Knowledge) > 0 {
						text, us := h.searchKBs(rp.Knowledge, h.standardsQueries(step), false)
						used = append(used, us...)
						if text != "" {
							b.WriteString("\n### Context from the " + rp.Name + " persona's knowledge bases\n" + text)
						}
					}
				}
			}
		}
	}
	if step == "analyze" {
		if rows := h.openDepartures(); len(rows) > 0 {
			b.WriteString("\n## Departures from the enterprise standards without an approved waiver\nReport each one, first among your findings: Plan cannot be approved until a waiver is approved or the design complies.\n")
			for _, r := range rows {
				fmt.Fprintf(&b, "- %s: %s (%s)\n", r.Standard, r.Reason, textutil.FirstNonEmpty(r.Design, "no design element named"))
			}
		}
	}
	if !ok {
		return b.String(), nil, used
	}
	return b.String(), &p, used
}

// complianceGuide: the table the harness checks before Plan is approved.
const complianceGuide = "## Standards compliance (checked before approval)\n" +
	"End plan.md with a `## Standards compliance` section, before any `## Document control` section, holding one table:\n\n" +
	"| Standard | Status | Reason | Design elements |\n| --- | --- | --- | --- |\n| <the standard's id and title, as the standards name it> | complies / departs / not applicable | how the design complies, or why it departs | DES-### |\n\n" +
	"List every standard that applies to this feature. Status is exactly one of complies, departs or not applicable. " +
	"A departure is allowed only with a reason; a named person must approve a waiver for it before Plan can be approved, so prefer a design that complies. " +
	"Never mark a standard as complies without saying how."

// standardsQueries are the searches for a step: the feature's active
// requirements and criteria (Plan), or the step's input (Constitution).
func (h *Hub) standardsQueries(step string) []string {
	var qs []string
	h.mu.RLock()
	if h.wf != nil {
		if i := h.wf.Index(step); i >= 0 {
			if in := strings.TrimSpace(h.wf.Steps[i].Input); in != "" {
				qs = append(qs, in)
			}
		}
	}
	h.mu.RUnlock()
	if step != "constitution" {
		dir := h.specDir()
		if f, err := trace.Pick(dir, ""); err == nil {
			_, _ = h.withTrace(f.Name, nil) // the requirements as the spec has them now
			if t, err := trace.Load(dir, f); err == nil {
				for _, it := range t.Items {
					if it.Active() && (it.Kind == "requirement" || it.Kind == "criterion") {
						qs = append(qs, it.Text)
					}
				}
			}
		}
	}
	if len(qs) > maxQueries {
		qs = qs[:maxQueries]
	}
	return qs
}

// searchKBs searches knowledge bases with each query and gives the
// passages found (each once), up to maxStandardsChars, and what each base
// gave.
func (h *Hub) searchKBs(ids, queries []string, standard bool) (string, []consulted) {
	root := h.Root()
	kbs := h.loadKBs(root)
	var b strings.Builder
	used := make([]consulted, 0, len(ids))
	// every knowledge base's passages for every query, then the best of
	// them all first, so the budget goes to the best matches (not to the
	// first knowledge base listed)
	type hit struct {
		at int // in used
		p  chat.Passage
	}
	var hits []hit
	seen := map[string]bool{}
	for _, id := range ids {
		c := consulted{KB: id, Name: id, Standard: standard}
		if i := slicesIndex(kbs, id); i >= 0 {
			c.Name = kbs[i].Name
			if !kbs[i].Indexed.IsZero() {
				c.Indexed = kbs[i].Indexed.UTC().Format("2006-01-02 15:04 UTC")
			}
		} else {
			fmt.Fprintf(&b, "(The knowledge base %q does not exist: fix the persona's settings.)\n", id)
			used = append(used, c)
			continue
		}
		kb := kbs[slicesIndex(kbs, id)]
		if kb.Indexed.IsZero() {
			fmt.Fprintf(&b, "(%s: it is not indexed yet: index it first)\n", c.Name)
			used = append(used, c)
			continue
		}
		used = append(used, c)
		for _, dir := range h.kbSearchDirs(root, kb) { // the originals, condensed, or both
			x, err := chat.OpenIndexAt(dir)
			if err != nil {
				fmt.Fprintf(&b, "(%s: %v)\n", c.Name, err)
				continue
			}
			for _, q := range queries {
				ps, _ := x.Search(q, perQuery)
				for _, p := range ps {
					k := dir + "\x00" + p.Name + "\x00" + p.Heading
					if !seen[k] {
						seen[k] = true
						hits = append(hits, hit{len(used) - 1, p})
					}
				}
			}
			x.Close()
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].p.Score < hits[j].p.Score })
	for _, h := range hits {
		if b.Len() > maxStandardsChars {
			break
		}
		used[h.at].Passages++
		writePassage(&b, used[h.at].Name, h.p)
	}
	return b.String(), used
}

func writePassage(b *strings.Builder, kb string, p chat.Passage) {
	src := textutil.FirstNonEmpty(p.Title, p.Name)
	if p.Heading != "" {
		src += " › " + p.Heading
	}
	text := strings.TrimSpace(p.Text)
	if len(text) > 1500 {
		text = text[:1500] + "…"
	}
	fmt.Fprintf(b, "### %s (%s)\n%s\n\n", src, kb, text)
}

// recordConsulted records what a run's prompt drew on: its persona with
// its version, and each knowledge base with when it was last indexed.
func (h *Hub) recordConsulted(step, run string, p *harness.Persona, used []consulted) {
	if p == nil && len(used) == 0 {
		return
	}
	var rec string
	if h.harnessOn() {
		_, _, rec = h.recordFor(step)
	} else if rec = h.trackRecordPath(step); rec == "" { // a track step: its work's record (workrecord.go)
		return
	}
	var es []harness.Entry
	h.keepPersona(p)
	if p != nil {
		es = append(es, harness.Entry{Step: step, Persona: p.ID, PersonaVersion: p.Ref() + " " + p.Hash, Run: run, Action: harness.Consulted,
			Description: fmt.Sprintf("Ran as %s v%d (%s)", p.Name, p.Version, p.Source)})
	}
	for _, c := range used {
		if r := c.Reviewer; r != nil {
			h.keepPersona(r)
			es = append(es, harness.Entry{Step: step, Persona: r.ID, PersonaVersion: r.Ref() + " " + r.Hash, Run: run, Action: harness.Consulted,
				Description: fmt.Sprintf("Checked against the %s persona's review, v%d (%s)", r.Name, r.Version, r.Source)})
			continue
		}
		kind := "knowledge base"
		if c.Standard {
			kind = "enterprise standards"
		}
		es = append(es, harness.Entry{Step: step, Persona: personaID(p), Run: run, Action: harness.Consulted, Item: c.KB,
			Description: fmt.Sprintf("%s %s: %d passages, indexed %s", kind, c.Name, c.Passages, textutil.FirstNonEmpty(c.Indexed, "never"))})
	}
	_ = harness.Append(rec, es...)
}

func personaID(p *harness.Persona) string {
	if p == nil {
		return ""
	}
	return p.ID
}

// ---- Standards compliance and waivers ----

// planCompliance is plan.md's Standards compliance table with its waivers
// (found false when plan.md or the section is missing).
func (h *Hub) planCompliance() ([]harness.Compliance, bool, error) {
	project, f, rec := h.recordFor("plan")
	p := docPath(project, f, "plan.md")
	if p == "" {
		return nil, false, nil
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rows, found := harness.ParseCompliance(string(b))
	es, err := harness.Read(rec)
	if err != nil {
		return nil, found, err
	}
	return harness.WithWaivers(rows, es), found, nil
}

// openDepartures are the departures without an approved waiver.
func (h *Hub) openDepartures() []harness.Compliance {
	rows, _, _ := h.planCompliance()
	var out []harness.Compliance
	for _, r := range rows {
		if r.Status == harness.Departs && (r.Waiver == nil || r.Waiver.Action != harness.WaiverApproved) {
			out = append(out, r)
		}
	}
	return out
}

// standardsEnforced: Plan's lead persona has standards (the compliance
// table is then required).
func (h *Hub) standardsEnforced() bool {
	p, ok, _ := harness.PersonaOf(h.Root(), "plan")
	return ok && len(p.Standards) > 0
}

// checkCompliance is Plan's approval rule.
func (h *Hub) checkCompliance() error {
	if !h.standardsEnforced() {
		return nil
	}
	rows, found, err := h.planCompliance()
	if err != nil {
		return err
	}
	if ps := harness.ComplianceProblems(rows, found); len(ps) > 0 {
		return errors.New("Plan cannot be approved yet: " + strings.Join(ps, "; "))
	}
	return nil
}

// DecideWaiver approves or rejects the waiver for a departure from a
// standard, as the named waiver approver (Plan's waiver approver, else its
// approver).
func (h *Hub) DecideWaiver(standard string, approve bool, by, comment string) (HarnessView, error) {
	by, comment = strings.TrimSpace(by), strings.TrimSpace(comment)
	if by == "" {
		return HarnessView{}, errors.New("say who decides the waiver")
	}
	if !approve && comment == "" {
		return HarnessView{}, errors.New("say why the waiver is rejected")
	}
	rows, _, err := h.planCompliance()
	if err != nil {
		return HarnessView{}, err
	}
	i := slices.IndexFunc(rows, func(r harness.Compliance) bool { return r.Standard == standard })
	if i < 0 || rows[i].Status != harness.Departs {
		return HarnessView{}, fmt.Errorf("plan.md lists no departure from %q", standard)
	}
	_, _, rec := h.recordFor("plan")
	if _, err := harness.Read(rec); err != nil {
		return HarnessView{}, err
	}
	a := h.stepAssignment("plan")
	who := textutil.FirstNonEmpty(a.Waiver, a.Approver)
	if who == "" {
		return HarnessView{}, errors.New("name Plan's approver (and its waiver approver, if another person) first")
	}
	if !strings.EqualFold(who, by) {
		return HarnessView{}, fmt.Errorf("%s approves waivers for Plan (named for this step): decide as %s, or change the waiver approver", who, who)
	}
	e := harness.Entry{Step: "plan", Persona: harness.Architect, Person: who, Item: standard, Doc: "plan.md", Hash: rows[i].Hash,
		Action: harness.WaiverApproved, Description: textutil.FirstNonEmpty(comment, "Waiver approved: "+rows[i].Reason)}
	if !approve {
		e.Action = harness.WaiverRejected
	}
	if err := harness.Append(rec, e); err != nil {
		return HarnessView{}, err
	}
	h.Bus.Publish(bus.Event{Type: "harness.changed", Step: "plan", Summary: fmt.Sprintf("waiver for %s %s by %s", standard, e.Action, who)})
	return h.SpecHarness("")
}

// ---- personas in the Library ----

// Personas lists the personas: built-in, and the project's own, with
// what may be wrong with each (personaWarnings).
func (h *Hub) Personas() ([]harness.Persona, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	return h.listPersonas(root)
}

func (h *Hub) listPersonas(root string) ([]harness.Persona, error) {
	ps, err := harness.LoadPersonas(root)
	for i := range ps {
		ps[i].Warnings = h.personaWarnings(root, ps[i])
		ps[i].TrackLeads = trackStepsLedBy(ps[i].ID)
	}
	return ps, err
}

// SavePersona saves a persona file in the project. Its knowledge bases
// and standards must exist.
func (h *Hub) SavePersona(text string) ([]harness.Persona, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	p, err := harness.ParsePersona(text)
	if err != nil {
		return nil, err
	}
	kbs := h.loadKBs(root)
	for _, id := range append(slices.Clone(p.Knowledge), p.Standards...) {
		if slicesIndex(kbs, id) < 0 {
			return nil, fmt.Errorf("there is no knowledge base %q: use the id shown in Library › Knowledge", id)
		}
	}
	old, _ := h.personaByID(root, p.ID)
	saved, err := harness.SavePersona(root, text)
	if err != nil {
		return nil, err
	}
	saved.Source = harness.Project
	if old == nil || old.Hash != saved.Hash {
		h.recordPersona(old, saved, "")
	}
	h.Bus.Publish(bus.Event{Type: "harness.changed", Summary: "persona " + p.ID + " saved"})
	return h.listPersonas(root)
}

// SetPersonaKnowledge sets the knowledge bases a persona searches (key
// knowledge) or must follow (key standards), raising its version: how an
// architect adds the knowledge base they just made to their steps.
func (h *Hub) SetPersonaKnowledge(id, key string, ids []string) ([]harness.Persona, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	ps, err := harness.LoadPersonas(root)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		if p.ID == id {
			text, err := harness.WithKnowledge(p, key, ids)
			if err != nil {
				return nil, err
			}
			return h.SavePersona(text)
		}
	}
	return nil, fmt.Errorf("there is no persona %q", id)
}

// personaByID is a persona as the project has it now (nil: none).
func (h *Hub) personaByID(root, id string) (*harness.Persona, error) {
	ps, err := harness.LoadPersonas(root)
	for _, p := range ps {
		if p.ID == id {
			return &p, err
		}
	}
	return nil, err
}

// recordPersona adds a persona change to the project's record (next to
// the constitution's): who changed it (git's user.name), the versions,
// and which knowledge bases it gained or lost, so a run's persona version
// can be traced to the person and the knowledge behind it.
func (h *Hub) recordPersona(old *harness.Persona, now harness.Persona, what string) {
	h.keepPersona(old)
	h.keepPersona(&now)
	from := "new"
	if old != nil {
		from = fmt.Sprintf("v%d (%s)", old.Version, old.Source)
	}
	parts := []string{}
	if what != "" {
		parts = append(parts, what)
	}
	for _, l := range []struct {
		name     string
		was, now []string
	}{{"standards", personaList(old, true), now.Standards}, {"knowledge", personaList(old, false), now.Knowledge}} {
		var add, drop []string
		for _, x := range l.now {
			if !slices.Contains(l.was, x) {
				add = append(add, "+"+x)
			}
		}
		for _, x := range l.was {
			if !slices.Contains(l.now, x) {
				drop = append(drop, "-"+x)
			}
		}
		if d := append(add, drop...); len(d) > 0 {
			parts = append(parts, l.name+" "+strings.Join(d, " "))
		}
	}
	if old != nil && old.Body != now.Body {
		parts = append(parts, "instructions changed")
	}
	if len(parts) == 0 {
		parts = append(parts, "settings changed")
	}
	_ = harness.Append(harness.Path(h.specDir(), ""), harness.Entry{
		Persona: now.ID, PersonaVersion: now.Ref() + " " + now.Hash, Person: h.me(), Action: harness.PersonaChanged,
		Description: fmt.Sprintf("%s %s → v%d (%s): %s", now.Name, from, now.Version, now.Source, strings.Join(parts, "; ")),
	})
}

func personaList(p *harness.Persona, standards bool) []string {
	switch {
	case p == nil:
		return nil
	case standards:
		return p.Standards
	}
	return p.Knowledge
}

// KBUse is a knowledge base a step's persona uses, and whether a search
// would find anything in it.
type KBUse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Key       string `json:"key"` // knowledge or standards
	Documents int    `json:"documents"`
	Indexed   bool   `json:"indexed"`
	Missing   bool   `json:"missing,omitempty"`
}

// kbUses lists a persona's knowledge bases (standards first).
func (h *Hub) kbUses(root string, p harness.Persona) []KBUse {
	kbs := h.loadKBs(root)
	out := []KBUse{}
	add := func(key string, ids []string) {
		for _, id := range ids {
			u := KBUse{ID: id, Name: id, Key: key}
			if i := slicesIndex(kbs, id); i >= 0 {
				u.Name, u.Documents, u.Indexed = kbs[i].Name, kbs[i].Stats.Documents, !kbs[i].Indexed.IsZero()
			} else {
				u.Missing = true
			}
			out = append(out, u)
		}
	}
	add(harness.StandardsKey, p.Standards)
	add(harness.KnowledgeKey, p.Knowledge)
	return out
}

// ResetPersona goes back to a built-in persona (the project's own file
// is removed).
func (h *Hub) ResetPersona(id string) ([]harness.Persona, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	old, _ := h.personaByID(root, id)
	if err := harness.ResetPersona(root, id); err != nil {
		return nil, err
	}
	if now, _ := h.personaByID(root, id); old != nil && now != nil && old.Source == harness.Project {
		h.recordPersona(old, *now, "back to the built-in")
	}
	h.Bus.Publish(bus.Event{Type: "harness.changed", Summary: "persona " + id + " reset"})
	return h.listPersonas(root)
}
