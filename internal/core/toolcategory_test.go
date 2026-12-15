package core

import (
	"strings"
	"testing"

	"workflowstudio/internal/extension"
)

func TestGuessCategory(t *testing.T) {
	for _, c := range []struct {
		e    extension.Extension
		want string
	}{
		{extension.Extension{Name: "orders-db", Desc: "Runs a read-only SQL query against the orders Postgres database."}, CatConnector},
		{extension.Extension{Name: "snowflake-export", Desc: "Exports a table."}, CatConnector},
		{extension.Extension{Name: "jira-search", Desc: "Finds Jira issues with JQL."}, CatConnector},
		{extension.Extension{Name: "mermaid-to-text", Desc: "Translates a Mermaid diagram into a plain description."}, CatTransformer},
		{extension.Extension{Name: "md2html", Desc: "Converts Markdown to HTML."}, CatTransformer},
		{extension.Extension{Name: "policy-lookup", Desc: "Looks up the company policy handbook."}, CatKnowledge},
		{extension.Extension{Name: "gen-dto", Desc: "Generates DTO classes."}, CatAction},
		{extension.Extension{Name: "x", Desc: ""}, CatAction},
	} {
		if got := guessCategory(c.e); got != c.want {
			t.Errorf("%s: %s, want %s", c.e.Name, got, c.want)
		}
	}
}

func TestToolCategories(t *testing.T) {
	h, _ := designHub(t) // gate-scan: "Runs the quality gate and prints its issues as JSON."
	cats := h.ToolCategories()
	if cats["builtin:fetch_webpage"].Category != CatConnector || cats["builtin:chart"].Category != CatTransformer ||
		cats["builtin:app_guide"].Category != CatKnowledge || cats["builtin:edit_file"].Category != CatAction {
		t.Fatalf("built-ins: %+v", cats)
	}
	if cats["builtin:presentation"].Category != CatTransformer {
		t.Fatalf("presentation: %+v", cats["builtin:presentation"])
	}
	// its styles, for the picker: the built-in ones first
	if ps := h.PresentationStyles(); len(ps.Styles) < 3 || ps.Styles[0].Name != "studio" || ps.Styles[0].Colors["accent"] == "" || !strings.HasSuffix(ps.Dir, "presentation-styles") {
		t.Fatalf("%+v", ps)
	}
	if c := cats["gate-scan"]; c.Set || c.Category == "" {
		t.Fatalf("worked out: %+v", c)
	}
	cats, err := h.SetToolCategory("gate-scan", CatKnowledge)
	if err != nil || cats["gate-scan"] != (ToolCategory{Category: CatKnowledge, Set: true}) {
		t.Fatal(err, cats["gate-scan"])
	}
	// the choice does not touch the tool's approval
	exts, _ := h.Extensions()
	for _, e := range exts {
		if e.Name == "gate-scan" && !e.Approved {
			t.Fatal("still approved")
		}
	}
	if cats, _ = h.SetToolCategory("gate-scan", ""); cats["gate-scan"].Set {
		t.Fatal("reset to worked out")
	}
	if _, err := h.SetToolCategory("builtin:chart", CatAction); err == nil {
		t.Fatal("built-ins are fixed")
	}
	if _, err := h.SetToolCategory("gate-scan", "nonsense"); err == nil {
		t.Fatal("unknown category")
	}
}
