package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codegen/internal/extension"
	"codegen/internal/library"
)

// Knowledge bases, connectors, tools and skills made with one folder open
// can be loaded into another folder's Spec workflow and run there.
func TestLibraryLoadsIntoAnotherFoldersSpecWorkflow(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", home)
	h, err := New(Options{StoreDir: filepath.Join(home, "data"), Agent: "mock", DataOutOfProjects: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	shop, billing := filepath.Join(t.TempDir(), "shop"), filepath.Join(t.TempDir(), "billing")
	_ = os.MkdirAll(shop, 0o755)
	_ = os.MkdirAll(billing, 0o755)

	// made in shop
	if _, err := h.OpenWorkspace(shop); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveExtension(extension.Extension{Name: "echo-query", Kind: "script", Scope: "project", Lang: "Bash",
		Command: "bash .codegen/tools/project/echo-query.sh {{db}} {{q}}", Script: "echo \"$1: $2\"\n", Desc: "Echoes a query",
		Params: []extension.Param{{Name: "db", Type: "string", Required: true}, {Name: "q", Type: "string", Required: true}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveConnector(Connector{Name: "Orders DB", Desc: "The orders database", Tool: "echo-query",
		Fixed: map[string]string{"db": "orders"}, Dynamic: []string{"q"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Team docs", Desc: "How the team builds services",
		Sources: []KBSource{{Kind: "url", Value: "https://example.com/team"}}}); err != nil {
		t.Fatal(err)
	}
	sk := filepath.Join(shop, ".codegen", "skills", "project", "money")
	_ = os.MkdirAll(sk, 0o755)
	_ = os.WriteFile(filepath.Join(sk, "SKILL.md"), []byte("Money is BigDecimal.\n"), 0o644)

	// used in billing
	if _, err := h.OpenWorkspace(billing); err != nil {
		t.Fatal(err)
	}
	libs, _ := h.Libraries()
	found := false
	for _, l := range libs {
		found = found || l.ID == "project:skill:money"
	}
	if !found {
		t.Fatalf("the skill is not there: %+v", libs)
	}
	wf, err := h.Workflow()
	if err != nil {
		t.Fatal(err)
	}
	w := *wf
	w.Context.Knowledge, w.Context.Connectors = []string{"team-docs"}, []string{"orders-db"}
	tools := []string{"echo-query"}
	w.Context.Tools = &tools
	for i := range w.Steps {
		w.Steps[i].Options.Tools = true
	}
	if err := h.SaveWorkflow(w); err != nil {
		t.Fatal(err)
	}
	prompt, err := h.Compose(w.Steps[0].ID, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- echo-query: Echoes a query", "## Knowledge bases to search", "- team-docs: How the team builds services",
		"## Connectors to use", "- orders-db: The orders database (give: q)"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("the prompt has no %q:\n%s", want, prompt)
		}
	}
	out, err := h.UseConnector(context.Background(), "orders-db", map[string]string{"q": "select 1"})
	if err != nil || !strings.Contains(out, "orders: select 1") {
		t.Fatalf("the connector from shop, run in billing: %q %v", out, err)
	}
}

// What joining the library renamed stays chosen in the folder's Spec
// workflows and profile.
func TestRenamedLibraryItemsStayChosen(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, ".codegen", "workflows"), 0o755)
	_ = os.WriteFile(filepath.Join(root, ".codegen", "profile.json"), []byte(`{"lang":"Java","build":"Maven","project":["project:skill:money"],"skillUse":{"project:skill:money":{"mode":"demand"}}}`), 0o644)
	_ = os.WriteFile(filepath.Join(root, ".codegen", "workflows", "speckit.json"), []byte(`{"id":"speckit","context":{"tools":["report","builtin:report"],"knowledge":["docs"],"connectors":["orders"]}}`), 0o644)
	keepChoices(root, library.Report{Names: map[string]map[string]string{
		"tool": {"report": "report-b"}, "knowledge": {"docs": "docs-b"}, "connector": {"orders": "orders-b"}, "skill:project": {"money": "money-b"}}})
	b, _ := os.ReadFile(filepath.Join(root, ".codegen", "workflows", "speckit.json"))
	for _, want := range []string{`"report-b"`, `"builtin:report"`, `"docs-b"`, `"orders-b"`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("no %s in %s", want, b)
		}
	}
	b, _ = os.ReadFile(filepath.Join(root, ".codegen", "profile.json"))
	if !strings.Contains(string(b), `"project:skill:money-b"`) || strings.Contains(string(b), `"project:skill:money"`) || !strings.Contains(string(b), `"demand"`) {
		t.Fatalf("%s", b)
	}
}
