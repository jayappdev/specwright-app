package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The project's .codegen is a link into the app's home (~/.flowwright), and
// its knowledge folder may be a link into the shared library: notes and
// copies saved there are the app's own, not "outside the project".
func TestKnowledgeInLinkedAppFolder(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	home := filepath.Join(t.TempDir(), "flowwright", "projects", "app")
	lib := filepath.Join(filepath.Dir(filepath.Dir(home)), "library", "knowledge")
	if err := os.MkdirAll(filepath.Dir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(root, ".codegen")
	if err := os.MkdirAll(own, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(own, home); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, own); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(home, "knowledge"))
	if err := os.Symlink(lib, filepath.Join(home, "knowledge")); err != nil {
		t.Fatal(err)
	}

	kb, file, err := h.SaveKnowledgeNotes(KnowledgeNotes{Name: "Agate", Title: "Agate", Markdown: "# Agate\n\nAgate is banded chalcedony."})
	if err != nil || len(kb.Stats.Skipped) > 0 || kb.Stats.Documents != 1 {
		t.Fatal(err, kb.Stats)
	}
	if _, err := os.Stat(filepath.Join(lib, "notes", "agate.md")); err != nil {
		t.Fatal("the notes are in the library", file, err)
	}
	ctx := context.Background()
	if out, _ := h.tools.Call(ctx, "search_knowledge", map[string]any{"query": "banded chalcedony"}); !strings.Contains(out, "chalcedony") {
		t.Fatal(out)
	}
	// refined: the same notes saved again are found at once, the old text gone
	if _, err := h.tools.Call(ctx, "save_knowledge", map[string]any{"kb": "agate", "title": "Agate", "content": testEntry("Agate", "Agate forms in volcanic rock cavities.")}); err != nil {
		t.Fatal(err)
	}
	if out, _ := h.tools.Call(ctx, "search_knowledge", map[string]any{"query": "volcanic cavities"}); !strings.Contains(out, "volcanic") {
		t.Fatal(out)
	}
	// a file from outside the project is copied into the (linked) knowledge folder
	ext := filepath.Join(t.TempDir(), "minerals.md")
	os.WriteFile(ext, []byte("# Minerals\n\nQuartz is hard."), 0o644)
	kb = h.loadKBs(root)[0]
	kb.Sources = append(kb.Sources, KBSource{Kind: "file", Value: ext})
	if kb, err = h.SaveKnowledgeBase(kb); err != nil {
		t.Fatal(err)
	}
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil || len(kb.Stats.Skipped) > 0 {
		t.Fatal(err, kb.Stats)
	}
	// still nothing truly outside: a link in the project to elsewhere is refused
	other := t.TempDir()
	os.Symlink(other, filepath.Join(root, "away"))
	if _, err := kbRel(root, "away"); err == nil {
		t.Fatal("a link out of the project")
	}
	if _, err := kbRel(root, ".codegen/../away"); err == nil {
		t.Fatal("a link out of the project")
	}
}
