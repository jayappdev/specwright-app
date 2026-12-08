package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codegen/internal/harness"
	"codegen/internal/trace"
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
	if _, err := h.AssignStep("constitution", []string{"Ada Arch"}, ""); err == nil {
		t.Fatal("an assignment needs an approver")
	}
	if _, err := h.AssignStep("constitution", []string{"Ada Arch"}, "Rita Rev"); err != nil {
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
	if got := strings.Join(acts, " "); got != "assigned::Sam Setup created:0.1: changed:0.2:AI approved:1.0:Rita Rev" {
		t.Fatal(got)
	}
	if a := es[3]; a.Persona != harness.Architect || strings.Join(a.Responsible, ",") != "Ada Arch" || a.Run != id || a.Description != "Looks right" {
		t.Fatalf("%+v", a)
	}
	doc := filepath.Join(ws, ".specify", "memory", "constitution.md")
	b, _ := os.ReadFile(doc)
	if !strings.Contains(string(b), "## Document control") || !strings.Contains(string(b), "| 1.0 | ") || !strings.Contains(string(b), "| Architect | Ada Arch | Rita Rev | Looks right |") {
		t.Fatalf("no control table:\n%s", b)
	}

	// changed after its approval: stale until approved again
	if err := os.WriteFile(doc, []byte(strings.Replace(string(b), "\n", "\nAdded principle: accessibility.\n", 1)), 0o644); err != nil {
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
