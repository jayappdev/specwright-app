package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/speckit"
	"workflowstudio/internal/workflow"
)

func TestSpecIndex(t *testing.T) {
	h, ws := newHub(t)
	write := func(rel, s string) {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.SpecRequirements(""); err == nil {
		t.Fatal("no feature yet")
	}
	write(".specify/templates/spec-template.md", "# Feature Specification\n\n## Requirements\n\n### Functional Requirements\n\n- **FR-001**: System MUST [x]\n\n### Key Entities\n\n- Entity\n")
	write(".specify/memory/constitution.md", "# Constitution\n\n## Testing\n\nTests first, always.\n")
	write(".specify/feature.json", `{"feature_directory": "specs/001-alerts"}`)
	write("specs/001-alerts/spec.md", "# Alerts\n\n## Requirements\n\n### Functional Requirements\n\n- **System name**: THE ALERT SERVICE\n\n"+
		"- **FR-001**: WHEN a price moves more than 5 %, THE ALERT SERVICE SHALL notify the owner within 1 minute.\n"+
		"- **FR-002**: the system shall keep alerts for 30 days.\n- **FR-003**: Alerts MUST be fast.\n\n### Measurable Outcomes\n\n- **SC-001**: 95 % of alerts arrive within 1 minute.\n")
	write("specs/001-alerts/plan.md", "# Plan\n\n## Technical Context\n\nGo 1.23.\n\n### Storage\n\nAn alerts table in PostgreSQL, partitioned by month, for FR-002.\n\n## Project Structure\n\nsrc/alerts\n")
	write("specs/001-alerts/research.md", "# Research\n\n## Push channels\n\nWeb push beats e-mail for latency.\n")

	// the requirements, their EARS check, kept in trace.json
	r, err := h.SpecRequirements("")
	if err != nil {
		t.Fatal(err)
	}
	if r.Feature.Name != "001-alerts" || r.System != "ALERT SERVICE" || len(r.Items) != 4 || len(r.Docs) != 4 || r.Total == 0 || r.Template {
		t.Fatalf("%+v", r)
	}
	if r.Items[0].Pattern != "event" || r.Items[0].EARS.Errors() != 0 || r.Items[1].EARS.Findings[0].Code != "case" || r.Items[2].EARS.Findings[0].Code != "no-shall" {
		t.Fatalf("%+v %+v %+v", r.Items[0].EARS, r.Items[1].EARS, r.Items[2].EARS)
	}
	if _, err := os.Stat(filepath.Join(ws, "specs/001-alerts/trace.json")); err != nil {
		t.Fatal("trace.json is written", err)
	}
	if r, err = h.FixRequirementCase("", []string{"FR-002"}); err != nil || r.Items[1].Text != "THE SYSTEM SHALL keep alerts for 30 days." || r.Items[1].Changed.IsZero() {
		t.Fatalf("%+v %v", r.Items[1], err)
	}

	// what the AI reads: the outline, a section, an item, a search
	ask := func(args map[string]any) string {
		out, err := h.tools.Call(context.Background(), "spec_index", args)
		if err != nil {
			t.Fatal(args, err)
		}
		return out
	}
	if out := ask(map[string]any{}); !strings.Contains(out, "## plan.md") || !strings.Contains(out, "  - Storage (") || !strings.Contains(out, "## constitution.md") {
		t.Fatal(out)
	}
	if out := ask(map[string]any{"doc": "plan.md", "heading": "Technical Context"}); !strings.Contains(out, "partitioned by month") || strings.Contains(out, "src/alerts") {
		t.Fatal(out)
	}
	if out := ask(map[string]any{"item": "FR-002"}); !strings.Contains(out, "EARS pattern: ubiquitous") || !strings.Contains(out, "plan.md › Plan › Technical Context › Storage") {
		t.Fatal(out)
	}
	if out := ask(map[string]any{"query": "web push latency"}); !strings.Contains(out, "research.md › Research › Push channels") {
		t.Fatal(out)
	}
	if _, err := h.tools.Call(context.Background(), "spec_index", map[string]any{"feature": "999"}); err == nil {
		t.Fatal("an unknown feature")
	}

	// the EARS template: built from Spec Kit's, installed once, a project's own override kept
	if wrote, err := speckit.EnsureEARS(ws); !wrote || err != nil {
		t.Fatal(wrote, err)
	}
	b, _ := os.ReadFile(filepath.Join(ws, filepath.FromSlash(speckit.EARSOverride)))
	if !strings.Contains(string(b), "IF <condition>, THEN THE SYSTEM SHALL <response>") || !strings.Contains(string(b), "### Key Entities") || strings.Contains(string(b), "System MUST [x]") {
		t.Fatal(string(b))
	}
	if wrote, _ := speckit.EnsureEARS(ws); wrote {
		t.Fatal("already up to date")
	}
	write(speckit.EARSOverride, "# our own template\n")
	if wrote, _ := speckit.EnsureEARS(ws); wrote {
		t.Fatal("a project's own override is kept")
	}

	// the steps are told to read by section; Clarify gets the EARS findings
	s := workflow.Step{ID: "clarify", Cmd: "/speckit.clarify"}
	specKitStep(ws, "claude", "", &s)
	if !strings.Contains(s.Guide, "spec_index") || !strings.Contains(s.Guide, "FR-003: No SHALL") || strings.Contains(s.Guide, "FR-001:") {
		t.Fatal(s.Guide)
	}
	s = workflow.Step{ID: "constitution", Cmd: "/speckit.constitution"}
	if specKitStep(ws, "claude", "", &s); strings.Contains(s.Guide, "spec_index") {
		t.Fatal("the constitution has no feature documents")
	}

	// a step run's reading, kept when it ends (only for the run it counted)
	h.specIdx.cur = map[string]*SpecRead{"run-1": {Run: "run-1", Step: "plan", Calls: 3, Read: 1200, Total: 9000}}
	h.specReadDone("plan", "run-other")
	h.specReadDone("plan", "run-1")
	if r, _ = h.SpecRequirements(""); len(r.Reads) != 1 || r.Reads[0].Read != 1200 || r.Reads[0].At.IsZero() {
		t.Fatalf("%+v", r.Reads)
	}
}

func TestSpecTrace(t *testing.T) {
	h, ws := newHub(t)
	write := func(rel, s string) {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".specify/feature.json", `{"feature_directory": "specs/001-alerts"}`)
	write("specs/001-alerts/spec.md", "# Alerts\n\n- **FR-001**: WHEN a price moves, THE SYSTEM SHALL alert the owner.\n- **FR-002**: THE SYSTEM SHALL keep alerts for 30 days.\n")
	write("specs/001-alerts/plan.md", "# Plan\n\n## Design Elements\n\n### DES-001: Watcher\n\n- **Satisfies**: FR-001\n")
	write("specs/001-alerts/tasks.md", "# Tasks\n\n## Phase 3: User Story 1\n\n- [x] T010 [US1] [FR-001] Watcher test in tests/watcher_test.go\n- [ ] T011 [US1] [DES-001] Implement the watcher\n")

	r, err := h.SpecRequirements("")
	if err != nil {
		t.Fatal(err)
	}
	m := r.Matrix
	if m.Requirements != 2 || m.Designs != 1 || m.Tasks != 2 || m.Rows[0].Status != "building" || strings.Join(m.Rows[0].Tasks, ",") != "T010,T011" || m.Rows[1].Status != "specified" {
		t.Fatalf("%+v", m)
	}
	var codes []string
	for _, g := range m.Gaps {
		codes = append(codes, g.Code+":"+g.ID)
	}
	if strings.Join(codes, " ") != "no-design:FR-002 no-tasks:FR-002 no-test:FR-002" {
		t.Fatal(codes)
	}
	// the trace keeps every kind of item
	b, _ := os.ReadFile(filepath.Join(ws, "specs/001-alerts/trace.json"))
	for _, want := range []string{`"id": "DES-001"`, `"id": "T011"`, `"kind": "task"`, `"links": [`} {
		if !strings.Contains(string(b), want) {
			t.Fatal(want, string(b))
		}
	}
	// spec_index item: links both ways
	out, err := h.tools.Call(context.Background(), "spec_index", map[string]any{"item": "DES-001"})
	if err != nil || !strings.Contains(out, "Points to: FR-001") || !strings.Contains(out, "Linked from: T011") {
		t.Fatal(out, err)
	}
	// export, not indexed as a document of its own
	p, err := h.ExportTrace("", "csv")
	if err != nil || p != "specs/001-alerts/traceability.csv" {
		t.Fatal(p, err)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, p)); !strings.Contains(string(b), "FR-001,") {
		t.Fatal(string(b))
	}
	if p, _ := h.ExportTrace("", "md"); p != "specs/001-alerts/traceability.md" {
		t.Fatal(p)
	}
	if p, _ := h.ExportTrace("", "reqif"); p != "specs/001-alerts/traceability.reqif" {
		t.Fatal(p)
	} else if b, _ := os.ReadFile(filepath.Join(ws, p)); !strings.Contains(string(b), `<SPEC-OBJECT IDENTIFIER="SO-DES-001"`) {
		t.Fatal(string(b))
	}
	if r, _ = h.SpecRequirements(""); len(r.Docs) != 3 {
		t.Fatalf("exports are not documents: %+v", r.Docs)
	}
	// Analyze is given the gaps
	s := workflow.Step{ID: "analyze", Cmd: "/speckit.analyze"}
	if specKitStep(ws, "claude", "", &s); !strings.Contains(s.Guide, "FR-002 has no task that builds it.") {
		t.Fatal(s.Guide)
	}
	// the templates: plan with design elements, tasks with requirement tags
	write(".specify/templates/spec-template.md", "# Spec\n\n### Functional Requirements\n\n- x\n\n### Key Entities\n")
	write(".specify/templates/plan-template.md", "# Plan\n\n## Technical Context\n\n## Complexity Tracking\n\n| a |\n")
	write(".specify/templates/tasks-template.md", "# Tasks\n\n**Tests**: The examples below include test tasks. Tests are OPTIONAL - only include them if explicitly requested in the feature specification.\n\n## Format: `[ID] [P?] [Story] Description`\n\n- old\n\n## Phase 3\n\n- [ ] T010 [P] [US1] Contract test\n")
	wrote, err := speckit.EnsureTemplates(ws)
	if err != nil || len(wrote) != 3 {
		t.Fatal(wrote, err)
	}
	pb, _ := os.ReadFile(filepath.Join(ws, filepath.FromSlash(speckit.PlanOverride)))
	tb, _ := os.ReadFile(filepath.Join(ws, filepath.FromSlash(speckit.TasksOverride)))
	if !strings.Contains(string(pb), "### DES-001:") || strings.Index(string(pb), "## Design Elements") > strings.Index(string(pb), "## Complexity Tracking") {
		t.Fatal(string(pb))
	}
	if !strings.Contains(string(tb), "[US1] [FR-001] Contract test") || !strings.Contains(string(tb), "every functional requirement has at least one test task") || strings.Contains(string(tb), "OPTIONAL") || strings.Contains(string(tb), "- old") {
		t.Fatal(string(tb))
	}
	if wrote, _ := speckit.EnsureTemplates(ws); len(wrote) != 0 {
		t.Fatal("up to date", wrote)
	}
}

func TestPrepareTrackingAndCompat(t *testing.T) {
	h, ws := newHub(t)
	write := func(rel, s string) {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// a feature planned before traceability: a plan without design elements, untagged tasks
	write(".specify/feature.json", `{"feature_directory": "specs/001-old"}`)
	write(".specify/init-options.json", `{"speckit_version": "2.0.1"}`)
	write("specs/001-old/spec.md", "# Old\n\n- **FR-001**: THE SYSTEM SHALL value holdings.\n")
	write("specs/001-old/plan.md", "# Plan\n\n## Technical Context\n\nJava.\n")
	write("specs/001-old/tasks.md", "# Tasks\n\n## Phase 3: User Story 1\n\n- [ ] T010 [US1] Value holdings\n")
	r, err := h.SpecRequirements("")
	if err != nil {
		t.Fatal(err)
	}
	if !r.NeedsPrep {
		t.Fatalf("%+v", r.Matrix.Gaps)
	}
	if !strings.Contains(r.Compat, "no template override stack") || !strings.Contains(r.Compat, "Spec Kit 2.0.1 is newer") {
		t.Fatal(r.Compat)
	}
	write(".specify/scripts/bash/common.sh", "local override=\"$base/templates/overrides/${template_name}.md\"\n")
	write(".specify/init-options.json", `{"speckit_version": "1.4.0"}`)
	if r, _ = h.SpecRequirements(""); r.Compat != "" {
		t.Fatal(r.Compat)
	}

	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	id, err := h.PrepareTracking("")
	if err != nil {
		t.Fatal(err)
	}
	e := waitFor(t, ch, id, "prompt.compose")
	p := e.Data["prompt"].(string)
	for _, want := range []string{"Prepare the Spec Kit feature `specs/001-old`", "## Design Elements", "**Satisfies**", "[FR-002] [DES-003]", "Keep every task's id, order, tick", "spec_index"} {
		if !strings.Contains(p, want) {
			t.Errorf("missing %q", want)
		}
	}
	waitFor(t, ch, id, "run.end")
}

func TestExportPreset(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.ExportPreset(); err == nil {
		t.Fatal("no Spec Kit templates to build from")
	}
	for name, body := range map[string]string{
		"spec-template.md":  "# Spec\n\n### Functional Requirements\n\n- x\n\n### Key Entities\n",
		"plan-template.md":  "# Plan\n\n## Technical Context\n\n## Complexity Tracking\n",
		"tasks-template.md": "# Tasks\n\n## Format: `[ID] [P?] [Story] Description`\n\n- old\n\n## Phase 3\n\n- [ ] T010 [P] [US1] Contract test\n",
	} {
		p := filepath.Join(ws, ".specify", "templates", name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(body), 0o644)
	}
	rel, err := h.ExportPreset()
	if err != nil || rel != ".codegen/exports/flowwright-trace" {
		t.Fatal(rel, err)
	}
	for name, want := range map[string]string{"templates/spec-template.md": "THE SYSTEM SHALL <response>", "templates/plan-template.md": "### DES-001:", "templates/tasks-template.md": "[US1] [FR-001]", "README.md": `{"presets": {"flowwright-trace"`} {
		b, _ := os.ReadFile(filepath.Join(ws, rel, name))
		if !strings.Contains(string(b), want) {
			t.Errorf("%s: missing %q", name, want)
		}
	}
}
