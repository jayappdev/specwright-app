package workflow

import (
	"strings"
	"testing"
)

func TestComposeRunContext(t *testing.T) {
	w := &Workflow{Steps: []Step{{ID: "specify", Cmd: "/speckit.specify", Input: "orders", Options: Options{Rules: true, Tools: true}}}}
	p := &Profile{Lang: "Java", Build: "Maven", Rules: []Rule{{ID: "R1", Text: "money is BigDecimal"}, {ID: "R2", Text: "no field injection"}}}
	tools := []ToolRef{{Name: "postgres-query", Desc: "Run SQL"}, {Name: "gen-dto", Desc: "DTOs"}, {Name: "builtin:read_file", Desc: "Read file: read files"}}

	// default: every rule, every project tool, no built-ins listed
	out := Compose(w, 0, p, nil, tools, "")
	if !strings.Contains(out, "R1: money") || !strings.Contains(out, "R2: no field") || !strings.Contains(out, "- postgres-query") || !strings.Contains(out, "- gen-dto") || strings.Contains(out, "read_file") {
		t.Fatalf("default:\n%s", out)
	}

	// chosen: one rule, one project tool, one built-in
	rules, ts := []string{"R2"}, []string{"gen-dto", "builtin:read_file"}
	w.Context = RunContext{Rules: &rules, Tools: &ts}
	out = Compose(w, 0, p, nil, tools, "")
	if strings.Contains(out, "R1") || !strings.Contains(out, "R2: no field") || strings.Contains(out, "postgres-query") || !strings.Contains(out, "- gen-dto") ||
		!strings.Contains(out, "## Built-in tools to use") || !strings.Contains(out, "- read_file: Read file") {
		t.Fatalf("chosen:\n%s", out)
	}

	// none
	none := []string{}
	w.Context = RunContext{Rules: &none, Tools: &none}
	out = Compose(w, 0, p, nil, tools, "")
	if strings.Contains(out, "## Rules") || strings.Contains(out, "## Tools") || strings.Contains(out, "Built-in") {
		t.Fatalf("none:\n%s", out)
	}
}

func TestItemBudget(t *testing.T) {
	step := Budget{MaxTokens: 2_000_000, MaxUSD: 10, MaxPremiumRequests: 30}
	if b := ItemBudget(step, Queue{}, 3); b != step {
		t.Fatal("no cap: the step's budget", b)
	}
	if b := ItemBudget(step, Queue{ItemUSD: 0.5, ItemTokens: 200_000}, 3); b.MaxUSD != 1.5 || b.MaxTokens != 600_000 || b.MaxPremiumRequests != 30 {
		t.Fatal("the cap times the items", b)
	}
	if b := ItemBudget(step, Queue{ItemUSD: 5}, 3); b.MaxUSD != 10 {
		t.Fatal("never above the step's budget", b)
	}
	if b := ItemBudget(Budget{}, Queue{ItemUSD: 1}, 2); b.MaxUSD != 2 || b.MaxTokens != 0 {
		t.Fatal("a cap where the step has none", b)
	}
}

// skills: always (read first), on demand (only listed), and a pinned version
func TestComposeSkillUse(t *testing.T) {
	w := &Workflow{Steps: []Step{{ID: "plan", Cmd: "/speckit.plan", Options: Options{Global: true, Project: true}}}}
	libs := []Library{
		{ID: "project:skill:api", Name: "api", Kind: "skill", Scope: "project", Note: "REST conventions", Path: ".codegen/skills/project/api/SKILL.md", Dir: ".codegen/skills/project/api", Versions: []string{"v2", "v1"}, Version: "v2"},
		{ID: "project:skill:style", Name: "style", Kind: "skill", Scope: "project", Note: "How we write", Path: ".codegen/skills/project/style/SKILL.md"},
		{ID: "global:skill:sec", Name: "sec", Kind: "skill", Scope: "global", Note: "Security checks", Path: ".codegen/skills/global/sec/SKILL.md"},
	}
	p := &Profile{Project: []string{"project:skill:api", "project:skill:style"}, Global: []string{"global:skill:sec"},
		SkillUse: map[string]SkillUse{"project:skill:style": {Mode: "demand"}, "global:skill:sec": {Mode: "demand"}, "project:skill:api": {Version: "v1"}}}
	out := Compose(w, 0, p, libs, nil, "")
	if !strings.Contains(out, "## Project skills and scripts\n- api (version v1) (skill): `.codegen/skill-versions/api/v1/SKILL.md`") ||
		!strings.Contains(out, "`.codegen/skill-versions/api/v1/`") {
		t.Fatalf("pinned:\n%s", out)
	}
	if strings.Contains(out, "## Corporate skills") ||
		!strings.Contains(out, "## Skills on demand (read one only when this step needs it)\n- sec: Security checks — `.codegen/skills/global/sec/SKILL.md`\n- style: How we write — `.codegen/skills/project/style/SKILL.md`") {
		t.Fatalf("on demand:\n%s", out)
	}
	// a version that is not saved (any more): the current one
	p.SkillUse["project:skill:api"] = SkillUse{Version: "v9"}
	if out = Compose(w, 0, p, libs, nil, ""); !strings.Contains(out, "- api (skill): `.codegen/skills/project/api/SKILL.md`") {
		t.Fatalf("unknown version:\n%s", out)
	}
}

// Knowledge bases and connectors chosen on Choose input are named in the
// step's prompt and the agent's instruction file; others are not.
func TestComposeKnowledgeAndConnectors(t *testing.T) {
	w := &Workflow{Steps: []Step{{ID: "plan", Cmd: "/speckit.plan", Options: Options{Tools: true}}}}
	p := &Profile{Lang: "Java", Build: "Maven"}
	refs := []ToolRef{
		{Kind: "knowledge", Name: "team-docs", Desc: "How the team builds services"},
		{Kind: "knowledge", Name: "old-wiki", Desc: "Not chosen"},
		{Kind: "connector", Name: "orders-db", Desc: "The orders database", Sets: []string{"query"}},
	}
	if out := Compose(w, 0, p, nil, refs, ""); strings.Contains(out, "team-docs") || strings.Contains(out, "orders-db") {
		t.Fatalf("none chosen:\n%s", out)
	}
	w.Context = RunContext{Knowledge: []string{"team-docs"}, Connectors: []string{"orders-db"}}
	out := Compose(w, 0, p, nil, refs, "")
	if !strings.Contains(out, "## Knowledge bases to search") || !strings.Contains(out, "- team-docs: How the team builds services") || strings.Contains(out, "old-wiki") ||
		!strings.Contains(out, "## Connectors to use") || !strings.Contains(out, "- orders-db: The orders database (give: query)") || strings.Contains(out, "## Tools available") {
		t.Fatalf("chosen:\n%s", out)
	}
	if doc := ContextDoc(w, p, nil, refs); !strings.Contains(doc, "### Knowledge bases to search") || !strings.Contains(doc, "### Connectors to use") {
		t.Fatalf("instruction file:\n%s", doc)
	}
}
