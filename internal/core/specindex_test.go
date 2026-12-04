package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codegen/internal/speckit"
	"codegen/internal/workflow"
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
	h.specIdx.cur = SpecRead{Run: "run-1", Step: "plan", Calls: 3, Read: 1200, Total: 9000}
	h.specReadDone("plan", "run-other")
	h.specReadDone("plan", "run-1")
	if r, _ = h.SpecRequirements(""); len(r.Reads) != 1 || r.Reads[0].Read != 1200 || r.Reads[0].At.IsZero() {
		t.Fatalf("%+v", r.Reads)
	}
}
