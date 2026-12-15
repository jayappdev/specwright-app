package core

import (
	"os"
	"path/filepath"
	"testing"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/library"
)

// Flows, knowledge bases and tools made with one folder open are there
// with any other: they are Workflow Studio's one library, not a folder's.
func TestLibraryIsSharedByEveryFolder(t *testing.T) {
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
	if _, err := h.OpenWorkspace(shop); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveExtension(extension.Extension{Name: "hello", Kind: "script", Scope: "project", Lang: "Bash",
		Command: "bash .codegen/tools/project/hello.sh", Script: "echo hello\n", Desc: "Says hello"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveFlow(flow.Flow{ID: "weekly", Name: "Weekly"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Team notes", Sources: []KBSource{{Kind: "url", Value: "https://example.com/notes"}}}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"tools/extensions.json", "tools/project/hello.sh", "flows/weekly.json", "knowledge/knowledge.json"} {
		if _, err := os.Stat(filepath.Join(library.Dir(), filepath.FromSlash(p))); err != nil {
			t.Fatalf("not in the library: %s", p)
		}
	}

	if _, err := h.OpenWorkspace(billing); err != nil {
		t.Fatal(err)
	}
	exts, _ := h.Extensions()
	found := false
	for _, e := range exts {
		found = found || e.Name == "hello"
	}
	if !found {
		t.Fatalf("the tool is not there with another folder open: %+v", exts)
	}
	if fl, _ := h.Flows(); len(fl) != 1 || fl[0].ID != "weekly" {
		t.Fatalf("flows: %+v", fl)
	}
	if kbs, _ := h.KnowledgeBases(); len(kbs) != 1 || kbs[0].Name != "Team notes" {
		t.Fatalf("knowledge bases: %+v", kbs)
	}
}
