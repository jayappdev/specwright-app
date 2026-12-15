package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/trace"
)

// TestSpecWorkflowEndToEnd runs a feature through every step of the Spec
// workflow, as people and the (mock) agent would: named people, a project
// persona override, each step's persona and reviewers, the reviews at each
// gate (a CRITICAL one dismissed), Verify's enforced tests and coverage,
// the optional Document step, and the record that ties them together.
func TestSpecWorkflowEndToEnd(t *testing.T) {
	h, ws := newHub(t)
	specKitReady(t, h)
	ch, unsub := h.Bus.Subscribe(1<<14, nil)
	defer unsub()
	write := func(rel, s string) {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const dir = "specs/001-feature" // where the mock agent writes
	write(".specify/feature.json", `{"feature_directory": "`+dir+`"}`)

	// the people: one responsible person and a named approver per step
	approver := map[string]string{}
	wf, _ := h.Workflow()
	for _, s := range wf.Steps {
		rule, _ := harness.Rule(s.ID)
		var names []string
		for _, role := range rule.Responsible {
			names = append(names, harness.RoleName(role)+" Person")
		}
		approver[s.ID] = "Ann Approver"
		if s.ID == "plan" {
			approver[s.ID] = "Bea Board"
		}
		if _, err := h.AssignStep(s.ID, names, approver[s.ID], ""); err != nil {
			t.Fatal(s.ID, err)
		}
	}

	// the project's own Architect (v2): one more rule
	ps, _ := h.Personas()
	arch := ps[slices.IndexFunc(ps, func(p harness.Persona) bool { return p.ID == harness.Architect })]
	own := strings.Replace(arch.Text, "version: 1", "version: 2", 1) + "\n## House rule\n- Every design element names the team that owns it\n"
	if _, err := h.SavePersona(own); err != nil {
		t.Fatal(err)
	}

	// what each step "writes" at its gate (the mock's drafts, made real)
	docs := map[string]func(){
		"constitution": func() {
			write(".specify/memory/constitution.md", "# Constitution\n\n## Principles\n1. Every public method has a unit test.\n2. No secrets in source.\n\n## Testing\nMinimum test coverage: 80%\n")
		},
		"specify": func() {
			write(dir+"/spec.md", "# Alerts\n\n- **FR-001**: WHEN a price moves by 5%, THE SYSTEM SHALL alert the owner within 1 minute.\n- **FR-002**: THE SYSTEM SHALL keep alerts for 30 days.\n")
		},
		"clarify": func() {
			write(dir+"/spec.md", "# Alerts\n\n- **FR-001**: WHEN a price moves by 5%, THE SYSTEM SHALL alert the owner within 1 minute.\n- **FR-002**: THE SYSTEM SHALL keep alerts for 30 days.\n\n## Clarifications\n- Alerts go by email only.\n")
		},
		"plan": func() {
			// [mock:critical]: the Developer's review finds a CRITICAL problem
			write(dir+"/plan.md", "# Plan\n\n## Design Elements\n\n### DES-001: Watcher\n\n- **Satisfies**: FR-001\n- **Where**: src/watcher.go\n- **Owner**: Pricing team [mock:critical]\n\n"+
				"### DES-002: Alert store\n\n- **Satisfies**: FR-002\n- **Where**: src/store.go\n- **Owner**: Pricing team\n")
		},
		"tasks": func() {
			write(dir+"/tasks.md", "# Tasks\n\n## Phase 3: User Story 1\n\n- [ ] T001 [US1] [FR-001] Watcher test in tests/watcher_test.go\n- [ ] T002 [US1] [DES-001] Implement the watcher in src/watcher.go\n"+
				"- [ ] T003 [US1] [FR-002] Retention test in tests/store_test.go\n- [ ] T004 [US1] [DES-002] Implement the alert store in src/store.go\n")
		},
	}
	ctx := context.Background()
	prompts := map[string]int{}
	for _, s := range wf.Steps {
		setInput(t, h, s.ID, "the "+s.ID+" input")
		id, err := h.RunStep(s.ID)
		if err != nil {
			t.Fatal(s.ID, err)
		}
		e := waitFor(t, ch, id, "prompt.compose")
		p := e.Data["prompt"].(string)
		prompts[s.ID] = len(p)
		rule, _ := harness.Rule(s.ID)
		if !strings.Contains(p, "## Persona: "+harness.RoleName(rule.Lead)) {
			t.Fatalf("%s runs without its persona %s", s.ID, rule.Lead)
		}
		for _, r := range rule.Support {
			if !strings.Contains(p, "## Reviewed by: "+harness.RoleName(r)) {
				t.Fatalf("%s's prompt lacks its reviewer %s", s.ID, r)
			}
		}
		if s.ID == "plan" && !strings.Contains(p, "Every design element names the team that owns it") {
			t.Fatal("Plan runs without the project's Architect")
		}
		waitFor(t, ch, id, "gate.wait")
		if f := docs[s.ID]; f != nil {
			f()
			// the reviews started at the gate, maybe before the document
			// was written: review it again, as the gate's button does
			if len(rule.Support) > 0 {
				waitReviews(t, h, s.ID)
				if _, err := h.ReviewStep(s.ID); err != nil {
					t.Fatal(s.ID, err)
				}
			}
		}
		switch s.ID {
		case "implement":
			for _, task := range []string{"T001", "T002", "T003", "T004"} {
				if _, err := h.SpecReport(ctx, builtin.SpecReportArgs{Item: task, Outcome: "done", Verified: true, Evidence: "go test ./...: ok", Files: []string{"src/" + strings.ToLower(task) + ".go"}}); err != nil {
					t.Fatal(task, err)
				}
				if _, err := h.QueueItemAction("implement", task, "accept", ""); err != nil {
					t.Fatal(task, err)
				}
			}
		case "verify":
			if msg, _ := h.SpecReport(ctx, builtin.SpecReportArgs{Item: "FR-002", Outcome: "done", Verified: true, Evidence: "go test: ok", Tests: []string{"tests/store_test.go"}, Coverage: 61}); !strings.Contains(msg, "under the constitution's minimum of 80%") {
				t.Fatal("Verify accepted coverage under the minimum:", msg)
			}
			for _, fr := range []string{"FR-001", "FR-002"} {
				if _, err := h.SpecReport(ctx, builtin.SpecReportArgs{Item: fr, Outcome: "done", Verified: true, Evidence: "go test: ok", Tests: []string{"tests/" + fr + "_test.go"}, Coverage: 86.5}); err != nil {
					t.Fatal(fr, err)
				}
			}
		}
		if len(rule.Support) > 0 {
			rv := waitReviews(t, h, s.ID)
			if len(rv) != len(rule.Support) {
				t.Fatalf("%s: %d reviews for %d reviewers", s.ID, len(rv), len(rule.Support))
			}
			for _, r := range rv {
				if r.State != harness.ReviewDone {
					t.Fatalf("%s: %+v", s.ID, r)
				}
			}
		}
		if s.ID == "plan" {
			// named before the feature existed, the approver still holds (stepAssignment)
			if err := h.DecideAs(id, "approve", "", "Mallory"); err == nil || !strings.Contains(err.Error(), "Bea Board approves") {
				t.Fatalf("someone else approved Plan: %v", err)
			}
			// the CRITICAL finding stops the approval until the approver dismisses it
			if err := h.DecideAs(id, "approve", "", approver[s.ID]); err == nil || !strings.Contains(err.Error(), "DEV-001 (Developer) is CRITICAL") {
				t.Fatalf("Plan approved with a CRITICAL finding: %v", err)
			}
			rv := h.stepReviews("plan")
			if _, err := h.DismissFinding("plan", rv[0].ID, "DEV-001", approver[s.ID], "Owners are named in the team charter"); err != nil {
				t.Fatal(err)
			}
		}
		if err := h.DecideAs(id, "approve", "", approver[s.ID]); err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		if e := waitFor(t, ch, id, "run.end"); e.Str("state") != "done" {
			t.Fatalf("%s: %v", s.ID, e.Data)
		}
	}

	// every step done; the docs set's home page written and approved
	wf, _ = h.Workflow()
	for _, s := range wf.Steps {
		if s.Status != "done" {
			t.Fatalf("%s is %s", s.ID, s.Status)
		}
	}
	if _, err := os.Stat(filepath.Join(ws, dir, "docs", "README.md")); err != nil {
		t.Fatal("Document wrote no home page:", err)
	}
	t2, err := trace.Load(ws, trace.Feature{Name: "001-feature", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range t2.Items {
		if it.Kind == "requirement" {
			if p := it.PhaseOf("verify"); p.State != trace.Done || p.Coverage == nil || *p.Coverage != 86.5 {
				t.Fatalf("%s: %+v", it.ID, p)
			}
		}
	}

	// the record: who ran each step as whom, who reviewed it, who approved it
	v, err := h.SpecHarness("")
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, e := range v.Record {
		count[e.Action+":"+e.Step]++
	}
	for _, s := range wf.Steps {
		rule, _ := harness.Rule(s.ID)
		if count["approved:"+s.ID] != 1 || count["consulted:"+s.ID] < 1+len(rule.Support) || count["reviewed:"+s.ID] < len(rule.Support) {
			t.Errorf("%s: approved %d, consulted %d, reviewed %d", s.ID, count["approved:"+s.ID], count["consulted:"+s.ID], count["reviewed:"+s.ID])
		}
	}
	var planRan, dismissed, docsApproved bool
	for _, e := range v.Record {
		planRan = planRan || e.Step == "plan" && e.Action == harness.Consulted && strings.HasPrefix(e.Description, "Ran as Architect v2 (project)")
		dismissed = dismissed || e.Action == harness.FindingDismissed && e.Person == "Bea Board" && e.Item == "DEV-001"
		docsApproved = docsApproved || e.Step == "document" && e.Action == harness.Approved && e.Doc == harness.DocsHome && e.Version == "1.0" && e.Person == "Ann Approver"
	}
	if !planRan || !dismissed || !docsApproved {
		t.Fatalf("plan ran as the project's Architect %v, DEV-001 dismissed %v, docs approved %v", planRan, dismissed, docsApproved)
	}
	var sizes []string
	for _, s := range wf.Steps {
		sizes = append(sizes, fmt.Sprintf("%s %d", s.ID, prompts[s.ID]))
	}
	t.Log("prompt sizes (chars): " + strings.Join(sizes, ", "))
}
