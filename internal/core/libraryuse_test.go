package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/library"
	"workflowstudio/internal/storage"
	"workflowstudio/internal/store"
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
	keepChoices(filepath.Join(root, ".codegen"), library.Report{Names: map[string]map[string]string{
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

// A project moved out of its folder earlier (its .codegen in
// ~/.flowwright/projects) and never opened since: opening another folder
// brings its flows, knowledge bases, tools and skills into the library.
func TestOpeningAFolderBringsInProjectsMovedOutEarlier(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", home)
	old := filepath.Join(home, "projects", "orders-1a2b3c4d5e")
	w := func(rel, body string) {
		p := filepath.Join(old, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w(".flowwright-folder", "/Users/someone/src/orders\n")
	w("flows/nightly.json", `{"version":1,"id":"nightly","name":"Nightly report","nodes":[],"edges":[]}`)
	w("knowledge/knowledge.json", `[{"id":"orders-docs","name":"Orders docs","sources":[{"kind":"folder","value":"docs"}]}]`)
	w("skills/project/money/SKILL.md", "Money is BigDecimal.\n")
	w("tools/project/hello.sh", "echo hello\n")
	e := extension.Extension{Name: "hello", Kind: "script", Scope: "project", Lang: "Bash", Command: "bash .codegen/tools/project/hello.sh", ScriptPath: ".codegen/tools/project/hello.sh", Approved: true}
	e.Hash = e.Fingerprint()
	b, _ := json.Marshal(map[string]any{"version": 1, "extensions": []extension.Extension{e}})
	w("extensions.json", string(b))

	h, err := New(Options{StoreDir: filepath.Join(home, "data"), Agent: "mock", DataOutOfProjects: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	repo := filepath.Join(t.TempDir(), "legacy-repo")
	_ = os.MkdirAll(repo, 0o755)
	st, err := h.OpenWorkspace(repo)
	if err != nil {
		t.Fatal(err)
	}
	if st.Library == nil || st.Library.Added < 4 {
		t.Fatalf("the note: %+v", st.Library)
	}
	if fl, _ := h.Flows(); len(fl) != 1 || fl[0].ID != "nightly" {
		t.Fatalf("flows: %+v", fl)
	}
	kbs, _ := h.KnowledgeBases()
	if len(kbs) != 1 || kbs[0].Sources[0].Value != filepath.Join("/Users/someone/src/orders", "docs") {
		t.Fatalf("knowledge bases: %+v", kbs)
	}
	exts, _ := h.Extensions()
	found := false
	for _, x := range exts {
		found = found || x.Name == "hello" && x.Runnable() == nil
	}
	if !found {
		t.Fatalf("tools: %+v", exts)
	}
	libs, _ := h.Libraries()
	found = false
	for _, l := range libs {
		found = found || l.ID == "project:skill:money"
	}
	if !found {
		t.Fatalf("skills: %+v", libs)
	}
	if !library.Linked(old) {
		t.Fatal("the old project does not use the library")
	}
}

// A project whose .codegen is still inside it, never opened by a build that
// moves it out: opening another folder brings it in when Workflow Studio worked
// there (a run's folder) or when it holds the folder opened (a parent).
func TestOpeningAFolderBringsInOldFoldersStillHoldingCodegen(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", filepath.Join(home, ".flowwright"))
	t.Setenv("HOME", home)
	mk := func(root, rel, body string) {
		p := filepath.Join(root, ".codegen", filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// a parent folder that was the workspace before
	m3 := filepath.Join(home, "Documents", "project", "m3")
	mk(m3, "knowledge/knowledge.json", `[{"id":"fuse","name":"FUSE spec","sources":[{"kind":"url","value":"https://example.com/fuse"}]}]`)
	mk(m3, "skills/project/standards/SKILL.md", "Follow the standards.\n")
	// a folder Workflow Studio ran in, elsewhere
	other := filepath.Join(home, "src", "orders")
	mk(other, "flows/nightly.json", `{"version":1,"id":"nightly","name":"Nightly","nodes":[],"edges":[]}`)
	// a folder with no Workflow Studio files is left alone
	plain := filepath.Join(home, "src", "plain")
	_ = os.MkdirAll(plain, 0o755)

	h, err := New(Options{StoreDir: filepath.Join(home, ".flowwright", "data"), Agent: "mock", DataOutOfProjects: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	for i, ws := range []string{other, plain} {
		if err := h.Store.SaveRun(store.Run{ID: "r" + string(rune('a'+i)), Workspace: ws, State: "completed"}); err != nil {
			t.Fatal(err)
		}
	}
	repo := filepath.Join(m3, "code", "redemption")
	_ = os.MkdirAll(repo, 0o755)
	st, err := h.OpenWorkspace(repo)
	if err != nil {
		t.Fatal(err)
	}
	if st.Library == nil || st.Library.Added < 3 || len(st.Library.From) != 2 {
		t.Fatalf("the note: %+v", st.Library)
	}
	kbs, _ := h.KnowledgeBases()
	if len(kbs) != 1 || kbs[0].ID != "fuse" {
		t.Fatalf("knowledge bases: %+v", kbs)
	}
	if fl, _ := h.Flows(); len(fl) != 1 || fl[0].ID != "nightly" {
		t.Fatalf("flows: %+v", fl)
	}
	libs, _ := h.Libraries()
	found := false
	for _, l := range libs {
		found = found || l.ID == "project:skill:standards"
	}
	if !found {
		t.Fatalf("skills: %+v", libs)
	}
	for _, d := range []string{m3, other} {
		if storage.Mode(d) != storage.Local {
			t.Fatalf("%s's .codegen was not moved out", d)
		}
	}
	if _, err := os.Lstat(filepath.Join(plain, ".codegen")); err == nil {
		t.Fatal("a folder with no Workflow Studio files got a .codegen")
	}
}

// Settings › This folder › Bring in: a folder Workflow Studio never worked in
func TestBringInFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", filepath.Join(home, ".flowwright"))
	t.Setenv("HOME", home)
	h, err := New(Options{StoreDir: filepath.Join(home, ".flowwright", "data"), Agent: "mock", DataOutOfProjects: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	repo := filepath.Join(t.TempDir(), "repo")
	_ = os.MkdirAll(repo, 0o755)
	if _, err := h.OpenWorkspace(repo); err != nil {
		t.Fatal(err)
	}
	if _, err := h.BringInFolder(filepath.Join(home, "nothing-here")); err == nil {
		t.Fatal("a missing folder was accepted")
	}
	away := filepath.Join(home, "away")
	_ = os.MkdirAll(away, 0o755)
	if _, err := h.BringInFolder("~/away"); err == nil || !strings.Contains(err.Error(), "no Workflow Studio files") {
		t.Fatalf("a folder with no .codegen: %v", err)
	}
	p := filepath.Join(away, ".codegen", "knowledge", "knowledge.json")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte(`[{"id":"away-docs","name":"Away docs","sources":[{"kind":"url","value":"https://example.com"}]}]`), 0o644)
	rep, err := h.BringInFolder("~/away")
	if err != nil || rep.Added != 1 {
		t.Fatalf("bring in: %+v %v", rep, err)
	}
	if kbs, _ := h.KnowledgeBases(); len(kbs) != 1 || kbs[0].ID != "away-docs" {
		t.Fatalf("knowledge bases: %+v", kbs)
	}
}
