package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPersonas(t *testing.T) {
	root := t.TempDir()
	ps, err := LoadPersonas(root)
	if err != nil || len(ps) < 2 || ps[0].ID != ProductOwner || ps[1].ID != Architect || ps[1].Source != BuiltIn ||
		strings.Join(ps[0].Leads, ",") != "specify,clarify" || strings.Join(ps[1].Supports, ",") != "clarify" {
		t.Fatalf("%+v %v", ps, err)
	}
	if !strings.Contains(ps[0].Body, "[NEEDS CLARIFICATION") || ps[0].Version != 2 {
		t.Fatal(ps[0].Body)
	}
	if ps[2].ID != Developer || ps[2].Source != BuiltIn || strings.Join(ps[2].Leads, ",") != "tasks,implement" ||
		strings.Join(ps[2].Supports, ",") != "plan" || !strings.Contains(ps[2].Body, "build tool") {
		t.Fatalf("%+v", ps[2])
	}
	if ps[3].ID != DevOps || len(ps[3].Leads) != 0 || strings.Join(ps[3].Supports, ",") != "tasks,implement" ||
		!strings.Contains(ps[3].Body, "Force-push") {
		t.Fatalf("%+v", ps[3])
	}
	if ps[4].ID != TechDocumentor || strings.Join(ps[4].Leads, ",") != "document" || strings.Join(ps[4].Supports, ",") != "tasks,implement" ||
		!strings.Contains(ps[4].Body, "When you review Tasks") {
		t.Fatalf("%+v", ps[4])
	}
	if !strings.Contains(ps[2].Body, "dependency injection") || !strings.Contains(ps[4].Body, "[Home](README.md)") {
		t.Fatal("the Developer's design rules and the Tech Documentor's home page")
	}
	if ps[5].ID != Reviewer || ps[5].Source != BuiltIn || strings.Join(ps[5].Leads, ",") != "analyze" ||
		strings.Join(ps[5].Supports, ",") != "constitution" || !strings.Contains(ps[5].Body, "A-001") {
		t.Fatalf("%+v", ps[5])
	}
	if ps[6].ID != QAEngineer || ps[6].Source != BuiltIn || strings.Join(ps[6].Leads, ",") != "verify" ||
		strings.Join(ps[6].Supports, ",") != "clarify,tasks" || !strings.Contains(ps[6].Body, "flaky") || !strings.Contains(ps[6].Body, "When you review Tasks") {
		t.Fatalf("%+v", ps[6])
	}
	for _, bad := range []string{
		"no settings",
		"---\nid: x\n---\nbody",
		"---\nid: Bad Id\nname: X\nversion: 1\n---\nbody",
		"---\nid: qa\nname: QA\nversion: one\n---\nbody",
		"---\nid: qa\nname: QA\nversion: 1\nmodel: gpt\n---\nbody",
		"---\nid: qa\nname: QA\nversion: 1\n---\n",
	} {
		if _, err := ParsePersona(bad); err == nil {
			t.Fatalf("parsed: %q", bad)
		}
	}
	p, err := SavePersona(root, "---\nid: qa-engineer\nname: QA Engineer\nversion: 2\nknowledge: [test-std, \"qa\"]  # bases\n---\n\nTest everything.\n")
	if err != nil || strings.Join(p.Knowledge, ",") != "test-std,qa" {
		t.Fatal(p, err)
	}
	if _, err := SavePersona(root, "---\nid: qa-engineer\nname: QA Engineer\nversion: 2\n---\n\nTest more.\n"); err == nil {
		t.Fatal("changed without a new version")
	}
	if p, _, _ := PersonaOf(root, "verify"); p.Body != "Test everything." || p.Source != Project {
		t.Fatalf("%+v", p)
	}
	_ = os.WriteFile(filepath.Join(PersonaDir(root), "wrong.md"), []byte("---\nid: devops\nname: D\nversion: 1\n---\nx\n"), 0o644)
	if _, err := LoadPersonas(root); err == nil || !strings.Contains(err.Error(), "wrong.md") {
		t.Fatal(err)
	}
	if _, err := SavePersona(root, "---\nid: qa-engineer\nname: QA Engineer\nversion: 1\n---\n\nTest less.\n"); err == nil {
		t.Fatal("an override at the built-in's version")
	}
	if err := ResetPersona(root, "qa-engineer"); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := PersonaOf(root, "verify"); p.Source != BuiltIn || !strings.Contains(p.Body, "flaky") {
		t.Fatalf("%+v", p)
	}
	if err := ResetPersona(root, "nope"); err == nil {
		t.Fatal("reset a persona with no built-in")
	}
}

func TestCompliance(t *testing.T) {
	plan := "# Plan\n\n## Standards compliance\n\n| Standard | Status | Reason | Design elements |\n|---|---|---|---|\n" +
		"| EA-1 Versioned APIs | **Complies** | /v1 \\| /v2 | DES-001 |\n| EA-2 Databases | Deviates | needs a TSDB | DES-002 |\n| EA-3 Mainframe | N/A | none | |\n| EA-4 | maybe | ? | |\n\n## Document control\n\n| Version | x |\n"
	rows, found := ParseCompliance(plan)
	if !found || len(rows) != 4 || rows[0].Status != Complies || rows[0].Reason != "/v1 | /v2" || rows[1].Status != Departs || rows[2].Status != NotApplicable {
		t.Fatalf("%+v", rows)
	}
	ps := ComplianceProblems(WithWaivers(rows, nil), true)
	if len(ps) != 2 || !strings.Contains(ps[0], "EA-2 Databases: departs") || !strings.Contains(ps[1], `EA-4: status "maybe"`) {
		t.Fatal(ps)
	}
	es := []Entry{{Step: "plan", Item: "EA-2 Databases", Action: WaiverApproved, Hash: rows[1].Hash}}
	if r := WithWaivers(rows, es); r[1].Waiver == nil {
		t.Fatal("waiver not found")
	}
	es = append(es, Entry{Step: "plan", Item: "EA-2 Databases", Action: WaiverApproved, Hash: "old"})
	if r := WithWaivers(rows, es); r[1].Waiver != nil {
		t.Fatal("a waiver for another reason counted")
	}
	if _, found := ParseCompliance("# Plan\n"); found {
		t.Fatal("found")
	}
	if ps := ComplianceProblems(nil, false); len(ps) != 1 {
		t.Fatal(ps)
	}
}
