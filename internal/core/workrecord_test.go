package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/workflow"
)

// A project after some Spec workflow work: a baseline with its code map, a
// change that touched pricing (its impact map, its record) and a closed bug.
func workFixture(t *testing.T) (*Hub, string) {
	t.Helper()
	h, ws := newHub(t)
	writeBaselineFixture(t, ws)
	w := func(p, s string) {
		abs := filepath.Join(ws, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w("changes/001-store-credit/change.md", "# Store credit\n\n- CH-001 ADD: pay part with store credit\n")
	w("changes/001-store-credit/plan.md", "# Plan\n\nUse a Credit type in pricing.\n")
	w("changes/001-store-credit/tasks.md", "# Tasks\n- [ ] T1\n")
	w("changes/001-store-credit/impact.json", `{"requirements":[{"id":"EX-001","kind":"CHANGE","text":"pricing takes credit"}],"files":[{"path":"src/orders/pricing.go","why":"credit lowers the price","risk":"high"}]}`)
	w("bugs/001-zero-total/report.md", "# Zero total\n")
	w("bugs/001-zero-total/verify.md", "# Verify\n\nFIXED\n")
	if _, err := h.SwitchTrack(workflow.TrackChange); err != nil {
		t.Fatal(err)
	}
	return h, ws
}

func TestWorksAndTrackRecord(t *testing.T) {
	h, ws := workFixture(t)
	works, err := h.Works()
	if err != nil {
		t.Fatal(err)
	}
	var refs []string
	for _, w := range works {
		refs = append(refs, w.Ref+":"+w.Kind)
	}
	if strings.Join(refs, " ") != "changes/001-store-credit:change bugs/001-zero-total:bug baseline:baseline" {
		t.Fatal(refs)
	}
	if !works[0].Current || works[1].Verdict != "FIXED" || !works[1].Closed {
		t.Fatalf("%+v", works)
	}
	// a track step's decisions go to its work's record; Discover's to the baseline's
	h.recordTrackDecision("plan", "run-1", "changes", "Keep the old card flow working", "Ada")
	h.recordTrackDecision("plan", "run-2", "approve", "", "Ada")
	h.recordTrackDecision("discover", "run-0", "approve", "", "Bo")
	h.recordTrackEntries("specify", harness.Entry{Step: "specify", Person: "Ada", Action: harness.Answered, Description: "Partial credit? → yes"})
	es, _ := harness.Read(filepath.Join(ws, "changes/001-store-credit", harness.FileName))
	if len(es) != 3 || es[0].Action != harness.ChangesRequested || es[0].Persona != harness.Developer || es[1].Action != harness.Approved {
		t.Fatalf("%+v", es)
	}
	if b, _ := harness.Read(filepath.Join(ws, "baseline", harness.FileName)); len(b) != 1 || b[0].Person != "Bo" {
		t.Fatalf("%+v", b)
	}
	out, err := h.WorkRecord("", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Store credit (001)", "Change existing code · changes/001-store-credit/", "- change.md", "- impact.json",
		"plan (Plan): led by Developer", "changes-requested by Ada", "Keep the old card flow working", "answered by Ada", "Partial credit? → yes"} {
		if !strings.Contains(out, want) {
			t.Fatalf("work_record lacks %q:\n%s", want, out)
		}
	}
	if out, _ := h.WorkRecord("changes/001-store-credit", "plan", "approved"); strings.Contains(out, "changes-requested") || !strings.Contains(out, "approved by Ada") {
		t.Fatal(out)
	}
	if _, err := h.WorkRecord("changes/999", "", ""); err == nil || !strings.Contains(err.Error(), "bugs/001-zero-total") {
		t.Fatal(err)
	}
}

func TestCodeMapTool(t *testing.T) {
	h, ws := workFixture(t)
	_ = harness.Append(filepath.Join(ws, "changes/001-store-credit", harness.FileName),
		harness.Entry{Step: "implement", Persona: harness.Developer, PersonaVersion: "developer@2 abc", Action: harness.Consulted, Run: "r"},
		harness.Entry{Step: "implement", Persona: harness.Developer, Action: harness.Consulted, Item: "payments", Description: "knowledge base Payments rules: 4 passages, indexed today", Run: "r"})
	box := h.newToolbox()
	box.SetRoot(ws)
	call := func(a map[string]any) string {
		out, err := box.Call(context.Background(), "code_map", a)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := call(map[string]any{}); !strings.Contains(out, "1 modules, 3 code units, 2 glossary terms, 6 broken links") || !strings.Contains(out, "billing not yet") {
		t.Fatal(out)
	}
	out := call(map[string]any{"unit": "OrderPricing"})
	for _, want := range []string{"# orders.OrderPricing", "src/orders/pricing.go:12", "## Its page", "Where: src/orders/pricing.go:12",
		"EX-001 When an order is placed", "Order: What a customer buys", "changes/001-store-credit (Change existing code): credit lowers the price (risk high)",
		"led: implement by developer@2", "drew on knowledge base Payments rules"} {
		if !strings.Contains(out, want) {
			t.Fatalf("unit lacks %q:\n%s", want, out)
		}
	}
	if out := call(map[string]any{"unit": "orders"}); !strings.Contains(out, "3 units match") {
		t.Fatal(out)
	}
	if out := call(map[string]any{"requirement": "ex-001"}); !strings.Contains(out, "orders.OrderPricing") || !strings.Contains(out, "CHANGE EX-001: pricing takes credit") {
		t.Fatal(out)
	}
	if out := call(map[string]any{"file": "orders/store.go"}); !strings.Contains(out, "orders.Store") || strings.Contains(out, "OrderPricing") {
		t.Fatal(out)
	}
	if out := call(map[string]any{"term": "purchase"}); !strings.Contains(out, "**Order**") {
		t.Fatal(out)
	}
	if out := call(map[string]any{"query": "saves"}); !strings.Contains(out, "orders.Store") {
		t.Fatal(out)
	}
}

func TestRevisions(t *testing.T) {
	h, ws := workFixture(t)
	plan := filepath.Join(ws, "changes/001-store-credit/plan.md")
	box := h.newToolbox()
	box.SetRoot(ws)
	propose := func(a map[string]any) (string, error) {
		return box.Call(context.Background(), "propose_revision", a)
	}
	// refused: outside the work, the record, code, an edit that is not there once
	for _, a := range []map[string]any{
		{"doc": "../../src/orders/pricing.go", "reason": "x", "text": "y"},
		{"doc": "record.jsonl", "reason": "x", "text": "y"},
		{"doc": "plan.md", "reason": "x", "edits": []any{map[string]any{"old": "nowhere", "new": "y"}}},
		{"doc": "plan.md", "reason": "", "text": "y"},
	} {
		if _, err := propose(a); err == nil {
			t.Fatalf("accepted %v", a)
		}
	}
	out, err := propose(map[string]any{"doc": "plan.md", "reason": "The team chose a Money type, not Credit",
		"edits": []any{map[string]any{"old": "Use a Credit type", "new": "Use the Money type"}}})
	if err != nil || !strings.Contains(out, "NOT applied") {
		t.Fatal(out, err)
	}
	if b, _ := os.ReadFile(plan); !strings.Contains(string(b), "Credit type") {
		t.Fatal("a proposal wrote the document")
	}
	rs, _ := h.Revisions("")
	if len(rs) != 1 || rs[0].State != "pending" || rs[0].Doc != "changes/001-store-credit/plan.md" {
		t.Fatalf("%+v", rs)
	}
	r, err := h.ApplyRevision(rs[0].ID, "Ada")
	if err != nil || r.State != "applied" || strings.Join(r.Later, " ") != "impact.json tasks.md" {
		t.Fatalf("%+v %v", r, err)
	}
	if b, _ := os.ReadFile(plan); !strings.Contains(string(b), "Use the Money type") {
		t.Fatal(string(b))
	}
	es, _ := harness.Read(filepath.Join(ws, "changes/001-store-credit", harness.FileName))
	if len(es) != 1 || es[0].Action != harness.Changed || es[0].Doc != "plan.md" || es[0].Person != "Ada" || !strings.Contains(es[0].Description, "Revised after the fact: The team chose") {
		t.Fatalf("%+v", es)
	}
	if _, err := h.ApplyRevision(rs[0].ID, "Ada"); err == nil {
		t.Fatal("applied twice")
	}
	// a document changed since the proposal is not overwritten
	_, _ = propose(map[string]any{"doc": "plan.md", "reason": "r", "text": "# Plan\n\nother\n"})
	_ = os.WriteFile(plan, []byte("# Plan\n\nedited by hand\n"), 0o644)
	rs, _ = h.Revisions("changes/001-store-credit")
	if rs[0].State != "pending" {
		t.Fatalf("%+v", rs)
	}
	if _, err := h.ApplyRevision(rs[0].ID, ""); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Fatal(err)
	}
	if r, err := h.DeclineRevision(rs[0].ID, "Bo"); err != nil || r.State != "declined" {
		t.Fatal(r, err)
	}
}

// The work tools are listed in full in a chat about a work.
func TestWorkToolsListed(t *testing.T) {
	for _, n := range []string{"work_record", "code_map", "propose_revision"} {
		found := false
		for _, tl := range builtin.Tools() {
			if tl.Name == n {
				found = true
			}
		}
		if !found {
			t.Fatal(n)
		}
	}
}
