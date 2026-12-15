package core

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/harness"
	"workflowstudio/internal/trace"
)

func stubGitUser(t *testing.T, name string) {
	t.Helper()
	old := gitUserName
	gitUserName = func(context.Context, []string) string { return name }
	t.Cleanup(func() { gitUserName = old })
}

// A named approver: only they approve; the approval is recorded first,
// versions the document 1.0, and writes its Document control table; a
// later change makes it stale until it is approved again (1.1).
func TestHarnessNamedApproval(t *testing.T) {
	stubGitUser(t, "Sam Setup")
	h, ws := newHub(t)
	specKitReady(t, h)
	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	if _, err := h.AssignStep("constitution", []string{"Ada Arch"}, "", ""); err == nil {
		t.Fatal("an assignment needs an approver")
	}
	if _, err := h.AssignStep("constitution", []string{"Ada Arch"}, "Rita Rev", ""); err != nil {
		t.Fatal(err)
	}
	ps, _ := h.People()
	if len(ps) != 2 || ps[0].Name != "Ada Arch" || strings.Join(ps[0].Roles, ",") != harness.Architect {
		t.Fatalf("%+v", ps)
	}
	setInput(t, h, "constitution", "tests everywhere")
	id, err := h.RunStep("constitution")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, ch, id, "gate.wait")
	// the Reviewer reviews the constitution in a run of its own: approval waits for it
	if err := h.DecideAs(id, "approve", "", "rita rev"); err == nil || !strings.Contains(err.Error(), "Reviewer review is still running") {
		t.Fatalf("approved while its review ran: %v", err)
	}
	rv := waitReviews(t, h, "constitution")
	if len(rv) != 1 || rv[0].Persona != harness.Reviewer || rv[0].State != harness.ReviewDone || len(rv[0].Findings) != 1 ||
		rv[0].Findings[0].ID != "REV-001" || rv[0].Findings[0].Severity != harness.Medium || rv[0].Run != id {
		t.Fatalf("%+v", rv)
	}
	if err := h.DecideAs(id, "approve", "", "Mallory"); err == nil || !strings.Contains(err.Error(), "Rita Rev approves") {
		t.Fatalf("someone else approved: %v", err)
	}
	if err := h.Decide(id, "approve", ""); err == nil {
		t.Fatal("git's user (not the approver) approved")
	}
	if err := h.DecideAs(id, "approve", "Looks right", "rita rev"); err != nil {
		t.Fatal(err)
	}
	if e := waitFor(t, ch, id, "run.end"); e.Str("state") != "done" {
		t.Fatal(e.Data)
	}
	rec := harness.Path(ws, "")
	es, err := harness.Read(rec)
	if err != nil {
		t.Fatal(err)
	}
	var acts []string
	for _, e := range es {
		acts = append(acts, e.Action+":"+e.Version+":"+e.Person)
	}
	if got := strings.Join(acts, " "); got != "assigned::Sam Setup created:0.1: consulted:: consulted:: reviewed::AI changed:0.2:AI approved:1.0:Rita Rev" {
		t.Fatal(got)
	}
	if c := es[2]; c.Persona != harness.Architect || !strings.HasPrefix(c.PersonaVersion, "architect@1 ") || c.Run != id {
		t.Fatalf("%+v", c)
	}
	if r := es[3]; !strings.Contains(r.Description, "Reviewer persona's review, v1") {
		t.Fatalf("%+v", r)
	}
	if a := es[6]; !strings.HasPrefix(a.PersonaVersion, "architect@1 ") || a.Persona != harness.Architect || strings.Join(a.Responsible, ",") != "Ada Arch" || a.Run != id || a.Description != "Looks right" {
		t.Fatalf("%+v", a)
	}
	doc := filepath.Join(ws, ".specify", "memory", "constitution.md")
	b, _ := os.ReadFile(doc)
	if !strings.Contains(string(b), "## Document control") || !strings.Contains(string(b), "| 1.0 | ") || !strings.Contains(string(b), "| Architect | Ada Arch | Rita Rev | Looks right |") {
		t.Fatalf("no control table:\n%s", b)
	}

	// changed after its approval: stale until approved again
	if err := os.WriteFile(doc, []byte(strings.Replace(string(b), "\n", "\nAdded principle: accessibility. [mock:critical]\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	v, err := h.SpecHarness("")
	if err != nil && !strings.Contains(err.Error(), "no feature") {
		t.Fatal(err)
	}
	d := v.Steps[0].Doc
	if d == nil || !d.Stale || d.Version != "1.1" || d.ApprovedVersion != "1.0" {
		t.Fatalf("%+v", d)
	}
	if _, err := h.ApproveDoc("constitution", "Mallory", ""); err == nil {
		t.Fatal("someone else approved the change")
	}
	// reviewed again: a CRITICAL finding stops the approval until the approver dismisses it
	if _, err := h.ReviewStep("constitution"); err != nil {
		t.Fatal(err)
	}
	rv = waitReviews(t, h, "constitution")
	if len(rv[0].Findings) != 2 || rv[0].Findings[0].Severity != harness.Critical {
		t.Fatalf("%+v", rv)
	}
	if _, err := h.ApproveDoc("constitution", "Rita Rev", ""); err == nil || !strings.Contains(err.Error(), "REV-001 (Reviewer) is CRITICAL") {
		t.Fatalf("approved with a CRITICAL finding open: %v", err)
	}
	if _, err := h.DismissFinding("constitution", rv[0].ID, "REV-001", "Mallory", "fine"); err == nil {
		t.Fatal("someone other than the approver dismissed it")
	}
	if _, err := h.DismissFinding("constitution", rv[0].ID, "REV-001", "Rita Rev", ""); err == nil {
		t.Fatal("dismissed without a reason")
	}
	v, err = h.DismissFinding("constitution", rv[0].ID, "REV-001", "rita rev", "Accessibility is a team goal, not a breach")
	if err != nil || len(v.Steps[0].Blocking) != 0 || v.Steps[0].Reviews[0].Findings[0].Dismissed.By != "Rita Rev" {
		t.Fatalf("%v %+v", err, v.Steps[0])
	}
	if last := v.Record[len(v.Record)-1]; last.Action != harness.FindingDismissed || last.Person != "Rita Rev" || last.Item != "REV-001" {
		t.Fatalf("%+v", last)
	}
	v, _ = h.ApproveDoc("constitution", "Rita Rev", "")
	if d := v.Steps[0].Doc; d.Stale || d.ApprovedVersion != "1.1" {
		t.Fatalf("%+v", d)
	}
}

// Superseded and obsolete: a proposal waits for a person; confirmed, the
// item is struck through in spec.md, kept in the trace, out of the
// coverage counts, and a task still linked to it is flagged. Rewording a
// requirement keeps its earlier wording as an obsolete version.
func TestHarnessObsolete(t *testing.T) {
	stubGitUser(t, "Pat Owner")
	h, ws := newHub(t)
	write := func(rel, s string) {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".specify/feature.json", `{"feature_directory": "specs/001-orders"}`)
	write("specs/001-orders/spec.md", "# Orders\n\n- **FR-004**: THE SYSTEM SHALL ship each order in one parcel.\n- **FR-012**: THE SYSTEM SHALL allow partial shipments.\n- **FR-013**: THE SYSTEM SHALL email a receipt.\n")
	write("specs/001-orders/tasks.md", "# Tasks\n\n## Phase 3: User Story 1\n\n- [ ] T014 [US1] [FR-004] Pack the order\n")
	if _, err := h.SpecRequirements(""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ProposeObsolete("", "FR-004", "FR-099", "CLR-003", "clarify", "AI (Clarify)"); err == nil {
		t.Fatal("superseded by a missing item")
	}
	p, err := h.ProposeObsolete("", "fr-004", "FR-012", "CLR-003: partial shipments allowed", "clarify", "AI (Clarify)")
	if err != nil || p.ID != "P-1" || p.State != trace.Proposed {
		t.Fatal(p, err)
	}
	if _, err := h.ProposeObsolete("", "FR-004", "", "again", "clarify", "AI"); err == nil {
		t.Fatal("proposed twice")
	}
	// nothing changes until a person decides
	r, _ := h.SpecRequirements("")
	if r.Matrix.Requirements != 3 {
		t.Fatalf("%+v", r.Matrix)
	}
	if _, err := h.DecideProposal("", "P-1", true, "", ""); err == nil {
		t.Fatal("decided without a name")
	}
	if _, err := h.DecideProposal("", "P-1", true, "Pat Owner", ""); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(ws, "specs/001-orders/spec.md"))
	if !strings.Contains(string(b), "- ~~**FR-004**: THE SYSTEM SHALL ship each order in one parcel.~~ **[OBSOLETE: superseded by FR-012 on ") ||
		!strings.Contains(string(b), " — CLR-003: partial shipments allowed]**") {
		t.Fatalf("not struck through:\n%s", b)
	}
	r, _ = h.SpecRequirements("")
	var it trace.Item
	for _, x := range r.Items {
		if x.ID == "FR-004" {
			it = x
		}
	}
	if it.Status != trace.Superseded || it.SupersededBy != "FR-012" || it.StatusBy != "Pat Owner" || !it.Removed.IsZero() {
		t.Fatalf("%+v", it)
	}
	if r.Matrix.Requirements != 2 || r.Matrix.Rows[0].Status != trace.Superseded {
		t.Fatalf("%+v", r.Matrix.Rows)
	}
	flagged := false
	for _, g := range r.Matrix.Gaps {
		if g.Code == "obsolete-linked" && g.ID == "T014" && strings.Contains(g.Message, "superseded by FR-012") {
			flagged = true
		}
	}
	if !flagged {
		t.Fatalf("%+v", r.Matrix.Gaps)
	}
	// marked by a person at once
	if _, err := h.MarkObsolete("", "FR-013", "", "Receipts are out of scope", "Pat Owner"); err != nil {
		t.Fatal(err)
	}
	// reworded: the earlier wording kept
	b, _ = os.ReadFile(filepath.Join(ws, "specs/001-orders/spec.md"))
	write("specs/001-orders/spec.md", strings.Replace(string(b), "allow partial shipments", "allow partial shipments of in-stock items", 1))
	v, err := h.SpecHarness("")
	if err != nil {
		t.Fatal(err)
	}
	tf, _ := trace.Load(ws, v.Feature)
	for _, x := range tf.Items {
		switch x.ID {
		case "FR-012":
			if x.Version != 2 || len(x.Prior) != 1 || x.Prior[0].Text != "THE SYSTEM SHALL allow partial shipments." {
				t.Fatalf("%+v", x)
			}
		case "FR-013":
			if x.Status != trace.Obsolete || x.Reason != "Receipts are out of scope" {
				t.Fatalf("%+v", x)
			}
		}
	}
	var acts []string
	for _, e := range v.Record {
		if e.Item != "" {
			acts = append(acts, e.Item+":"+e.Action)
		}
	}
	want := "FR-004:created FR-012:created FR-013:created T014:created FR-004:proposed FR-004:superseded FR-013:proposed FR-013:obsolete FR-012:changed"
	if got := strings.Join(acts, " "); got != want {
		t.Fatalf("record:\n%s\nwant\n%s", got, want)
	}
	if len(v.Proposals) != 2 || v.Proposals[1].State != trace.Confirmed {
		t.Fatalf("%+v", v.Proposals)
	}
}

// Enterprise standards: the Architect's standards knowledge base is
// searched for Plan and given in its prompt; Plan is approved only with a
// Standards compliance table, and each departure with a waiver approved by
// the named waiver approver, for the reason as written.
func TestHarnessStandards(t *testing.T) {
	stubGitUser(t, "Sam Setup")
	h, ws := newHub(t)
	write := func(rel, s string) {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("standards/api.md", "# EA-API-01 REST APIs are versioned\n\nEvery public REST API carries its major version in the path, e.g. /v1/orders.\n")
	write("standards/db.md", "# EA-DB-03 Approved databases\n\nOnly PostgreSQL and Oracle are approved for order data.\n")
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Enterprise architecture", Sources: []KBSource{{Kind: "folder", Value: "standards"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	ps, _ := h.Personas()
	var arch harness.Persona
	for _, p := range ps {
		if p.ID == harness.Architect {
			arch = p
		}
	}
	if arch.Source != harness.BuiltIn || strings.Join(arch.Leads, ",") != "constitution,plan" {
		t.Fatalf("%+v", arch)
	}
	edited := strings.Replace(arch.Text, "standards: []", "standards: ["+kb.ID+"]", 1)
	if _, err := h.SavePersona(edited); err == nil || !strings.Contains(err.Error(), "raise the version") {
		t.Fatal("changed without a new version:", err)
	}
	edited = strings.Replace(edited, "version: 1", "version: 2", 1)
	if _, err := h.SavePersona(strings.Replace(edited, kb.ID, "nope", 1)); err == nil {
		t.Fatal("a missing knowledge base was saved")
	}
	if _, err := h.SavePersona(strings.Replace(edited, "version: 2", "version: 2\ntools: all", 1)); err == nil {
		t.Fatal("an unknown setting was saved")
	}
	if _, err := h.SavePersona(edited); err != nil {
		t.Fatal(err)
	}

	write(".specify/feature.json", `{"feature_directory": "specs/001-orders"}`)
	write("specs/001-orders/spec.md", "# Orders\n\n- **FR-001**: THE SYSTEM SHALL expose the orders through a public REST API.\n- **FR-002**: THE SYSTEM SHALL keep order data for 7 years.\n")
	extra, p, used := h.personaPrompt("plan")
	if p == nil || p.Version != 2 || !strings.Contains(extra, "## Persona: Architect") || !strings.Contains(extra, "## Enterprise standards") ||
		!strings.Contains(extra, "major version in the path") || !strings.Contains(extra, "## Standards compliance") {
		t.Fatalf("%v\n%s", p, extra)
	}
	if len(used) != 2 || !used[0].Standard || used[0].Passages == 0 || used[0].Indexed == "" || used[1].Reviewer == nil {
		t.Fatalf("%+v", used)
	}
	if extra, _, _ := h.personaPrompt("specify"); !strings.Contains(extra, "## Persona: Product Owner") || strings.Contains(extra, "Enterprise standards") {
		t.Fatal(extra)
	}

	// Verify runs as the QA Engineer, who may add tests but change no product code
	if ve, q, _ := h.personaPrompt("verify"); q == nil || q.ID != harness.QAEngineer || !strings.Contains(ve, "## Persona: QA Engineer") ||
		!strings.Contains(ve, "coverage") || !strings.Contains(verifyReportGuide, "you may add new test files") {
		t.Fatalf("%v %q", q, ve)
	}
	// Analyze runs as the Reviewer, who also reviews the Constitution
	if an, r, _ := h.personaPrompt("analyze"); r == nil || r.ID != harness.Reviewer || !strings.Contains(an, "## Persona: Reviewer") {
		t.Fatalf("%v %q", r, an)
	}
	if co, _, used := h.personaPrompt("constitution"); !strings.Contains(co, "## Reviewed by: Reviewer") ||
		!strings.Contains(co, "When you review the Constitution") ||
		!slices.ContainsFunc(used, func(c consulted) bool { return c.Reviewer != nil && c.Reviewer.ID == harness.Reviewer }) {
		t.Fatalf("%q", co)
	}

	if _, err := h.AssignStep("plan", []string{"Ada Arch", "Dev One"}, "Rita Rev", "Eve Board"); err != nil {
		t.Fatal(err)
	}
	plan := "# Plan\n\n### DES-001: Orders API\n\n- **Satisfies**: FR-001\n"
	write("specs/001-orders/plan.md", plan)
	if _, err := h.ApproveDoc("plan", "Rita Rev", ""); err == nil || !strings.Contains(err.Error(), "no \"## Standards compliance\" table") {
		t.Fatal(err)
	}
	table := "\n## Standards compliance\n\n| Standard | Status | Reason | Design elements |\n| --- | --- | --- | --- |\n" +
		"| EA-API-01 REST APIs are versioned | complies | /v1 in every path | DES-001 |\n" +
		"| EA-DB-03 Approved databases | departs | A time-series store for 7-year history | DES-002 |\n"
	write("specs/001-orders/plan.md", plan+table)
	if _, err := h.ApproveDoc("plan", "Rita Rev", ""); err == nil || !strings.Contains(err.Error(), "EA-DB-03 Approved databases: departs, and has no approved waiver") {
		t.Fatal(err)
	}
	if extra, _, _ := h.personaPrompt("analyze"); !strings.Contains(extra, "EA-DB-03 Approved databases: A time-series store") {
		t.Fatal(extra)
	}
	if _, err := h.DecideWaiver("EA-DB-03 Approved databases", true, "Rita Rev", ""); err == nil || !strings.Contains(err.Error(), "Eve Board approves waivers") {
		t.Fatal(err)
	}
	if _, err := h.DecideWaiver("EA-DB-03 Approved databases", true, "eve board", "Time-series is fine here"); err != nil {
		t.Fatal(err)
	}
	v, err := h.ApproveDoc("plan", "Rita Rev", "")
	if err != nil {
		t.Fatal(err)
	}
	var st HarnessStep
	for _, s := range v.Steps {
		if s.Rule.Step == "plan" {
			st = s
		}
	}
	if !st.Enforced || len(st.Compliance) != 2 || st.Compliance[1].Waiver == nil || st.Compliance[1].Waiver.Person != "Eve Board" || st.Doc.ApprovedVersion != "1.0" {
		t.Fatalf("%+v", st)
	}
	// a new reason needs a new waiver (and the plan a new approval)
	write("specs/001-orders/plan.md", plan+strings.Replace(table, "A time-series store", "A document store", 1))
	v, _ = h.SpecHarness("")
	for _, s := range v.Steps {
		if s.Rule.Step == "plan" && (s.Compliance[1].Waiver != nil || !s.Doc.Stale) {
			t.Fatalf("%+v", s)
		}
	}
	if _, err := h.ResetPersona(harness.Architect); err != nil {
		t.Fatal(err)
	}
	if h.standardsEnforced() {
		t.Fatal("the built-in Architect has no standards")
	}
	// the architect adds a knowledge base from the app: version 2, its line set
	ps, err = h.SetPersonaKnowledge(harness.Architect, harness.StandardsKey, []string{kb.ID})
	if err != nil {
		t.Fatal(err)
	}
	if ps[1].ID != harness.Architect || ps[1].Version != 2 || strings.Join(ps[1].Standards, ",") != kb.ID ||
		!strings.Contains(ps[1].Text, "# the enterprise architecture") {
		t.Fatalf("%+v", ps[1])
	}
	if _, err := h.SetPersonaKnowledge(harness.Architect, harness.KnowledgeKey, []string{"nope"}); err == nil {
		t.Fatal("a knowledge base that does not exist")
	}
	if _, err := h.SetPersonaKnowledge(harness.Architect, "tools", nil); err == nil {
		t.Fatal("only knowledge and standards")
	}
	if !h.standardsEnforced() {
		t.Fatal("standards set from the app are enforced")
	}
	// an Implement item run is shaped by the Developer, as the step's own run is
	extra, dev, _ := h.personaPrompt("implement")
	if dev == nil || dev.ID != harness.Developer || !strings.Contains(extra, "## Persona: Developer") {
		t.Fatalf("%v %q", dev, extra)
	}
	// its reviewer's instructions come with it: DevOps for Implement
	if !strings.Contains(extra, "## Reviewed by: DevOps") || !strings.Contains(extra, "Force-push") ||
		!strings.Contains(extra, "## Reviewed by: Tech Documentor") || !strings.Contains(extra, "PRICE_NOT_FOUND") ||
		strings.Contains(extra, "## Reviewed by: Developer") {
		t.Fatalf("%q", extra)
	}
	if pl, _, used := h.personaPrompt("plan"); !strings.Contains(pl, "## Reviewed by: Developer") ||
		!strings.Contains(pl, "When you review the Plan") || used[len(used)-1].Reviewer.ID != harness.Developer {
		t.Fatalf("%q", pl)
	}
	// QA reviews Tasks; the optional Document step runs as the Tech Documentor, with the docs set to write
	if ta, _, _ := h.personaPrompt("tasks"); !strings.Contains(ta, "## Reviewed by: QA Engineer") || !strings.Contains(ta, "When you review Tasks, check\n- [ ] Every active FR/SC has a test task") {
		t.Fatalf("%q", ta)
	}
	if do, tw, _ := h.personaPrompt("document"); tw == nil || tw.ID != harness.TechDocumentor || !strings.Contains(do, "Home page") && !strings.Contains(do, "home page") {
		t.Fatalf("%v %q", tw, do)
	}
	if g := h.documentGuide(h.specDir(), ""); !strings.Contains(g, "`specs/001-orders/docs/README.md`") || !strings.Contains(g, "`specs/001-orders/docs/release.md`") ||
		!strings.Contains(g, "## Verify's results") || !strings.Contains(g, "FR-001: queued") {
		t.Fatal(g)
	}
	// a reviewer's knowledge bases are searched for the lead too
	if _, err := h.SetPersonaKnowledge(harness.DevOps, harness.KnowledgeKey, []string{kb.ID}); err != nil {
		t.Fatal(err)
	}
	if ex, _, used := h.personaPrompt("implement"); !strings.Contains(ex, "### Context from the DevOps persona's knowledge bases") ||
		!slices.ContainsFunc(used, func(c consulted) bool { return c.KB == kb.ID }) {
		t.Fatalf("%q %+v", ex, used)
	}
	group, err := h.composeGroup("implement", []trace.Item{{ID: "T001", Text: "Create the valuation endpoint"}}, "- T001", "", extra)
	if err != nil || !strings.Contains(group, "## Persona: Developer") || !strings.Contains(group, "T001: Create the valuation endpoint") {
		t.Fatalf("%v %q", err, group)
	}
	// every persona change is in the project's record: who, versions, what
	pr, _ := harness.Read(harness.Path(h.specDir(), ""))
	var changes []string
	for _, e := range pr {
		if e.Action == harness.PersonaChanged {
			changes = append(changes, e.Person+": "+e.Description)
		}
	}
	if len(changes) != 4 || !strings.Contains(changes[0], "Sam Setup: Architect v1 (built-in) → v2 (project): standards +"+kb.ID) ||
		!strings.Contains(changes[1], "back to the built-in") ||
		!strings.Contains(changes[2], "v1 (built-in) → v2 (project): standards +"+kb.ID) {
		t.Fatalf("%q", changes)
	}
	v, _ = h.SpecHarness("")
	for _, s := range v.Steps {
		if s.Rule.Step == "plan" && (len(s.Knowledge) != 1 || s.Knowledge[0].Key != harness.StandardsKey ||
			!s.Knowledge[0].Indexed || s.Knowledge[0].Documents != 2 || s.Knowledge[0].Name != "Enterprise architecture") {
			t.Fatalf("%+v", s.Knowledge)
		}
	}
}

// waitReviews waits for a step's reviews to end, and gives them.
func waitReviews(t *testing.T, h *Hub, step string) []harness.Review {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		rs := h.stepReviews(step)
		if len(rs) > 0 && !slices.ContainsFunc(rs, func(r harness.Review) bool { return r.State == harness.ReviewRunning }) {
			return rs
		}
	}
	t.Fatalf("the %s reviews did not end", step)
	return nil
}
