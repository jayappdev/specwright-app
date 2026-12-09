package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A file and a folder from outside the project are copied into it when the
// knowledge base is saved: removing the originals changes nothing.
func TestKnowledgeCopiesOutsideSources(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	out := t.TempDir() // the person's computer, outside the project
	file := filepath.Join(out, "Runbook.md")
	if err := os.WriteFile(file, []byte("# Runbook\n\nRestart the payments service with the blue button.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(out, "Specs")
	_ = os.MkdirAll(filepath.Join(folder, "node_modules"), 0o755)
	_ = os.WriteFile(filepath.Join(folder, "events.md"), []byte("# Events\n\nEvery event carries a correlation id.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "node_modules", "x.md"), []byte("noise"), 0o644)

	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Ops", Sources: []KBSource{{Kind: "file", Value: file}, {Kind: "folder", Value: folder}}})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{".codegen/knowledge/.sources/ops/Runbook.md", ".codegen/knowledge/.sources/ops/Specs"} {
		s := kb.Sources[i]
		if s.Value != want || s.Args["from"] == "" {
			t.Fatalf("source %d: %+v", i, s)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(s.Value))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".codegen/knowledge/.sources/ops/Specs/node_modules")); err == nil {
		t.Fatal("the folders indexing skips are not copied")
	}

	// the originals are removed
	if err := os.RemoveAll(out); err != nil {
		t.Fatal(err)
	}
	kb, err = h.IndexKnowledgeBase(kb.ID)
	if err != nil || kb.Stats.Documents != 2 || len(kb.Stats.Skipped) != 0 {
		t.Fatalf("%+v %v", kb.Stats, err)
	}
	// and it still saves (it answered "not found" before)
	kb.Name = "Operations"
	if kb, err = h.SaveKnowledgeBase(kb); err != nil {
		t.Fatal(err)
	}
	// the index survives re-indexing: the copies are not in the index folder
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil || kb.Stats.Documents != 2 {
		t.Fatalf("%+v %v", kb.Stats, err)
	}

	// a source removed in the editor: its copy goes to the trash
	kb.Sources = kb.Sources[:1]
	if _, err := h.SaveKnowledgeBase(kb); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".codegen/knowledge/.sources/ops/Specs")); err == nil {
		t.Fatal("the removed source's copy is still there")
	}
	// the knowledge base deleted: its copies go too
	if err := h.DeleteKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".codegen/knowledge/.sources/ops")); err == nil {
		t.Fatal("the deleted knowledge base's copies are still there")
	}
}

// A knowledge base saved before copies were made is copied in when indexed.
func TestKnowledgeAdoptsOutsideOnIndex(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	file := filepath.Join(t.TempDir(), "notes.txt")
	_ = os.WriteFile(file, []byte("Deploys happen on Tuesdays."), 0o644)
	// as saved by an earlier version: the full path
	if err := h.saveKBs(root, []KnowledgeBase{{ID: "old", Name: "Old", Sources: []KBSource{{Kind: "file", Value: file}}}}); err != nil {
		t.Fatal(err)
	}
	kb, err := h.IndexKnowledgeBase("old")
	if err != nil || kb.Stats.Documents != 1 {
		t.Fatalf("%+v %v", kb.Stats, err)
	}
	if s := h.loadKBs(root)[0].Sources[0]; !strings.HasPrefix(s.Value, ".codegen/knowledge/.sources/old/") || s.Args["from"] != file {
		t.Fatalf("%+v", s)
	}
}

// Same name twice: the second copy gets its own name.
func TestKnowledgeCopySameName(t *testing.T) {
	h, _ := newHub(t)
	a, b := filepath.Join(t.TempDir(), "spec.md"), filepath.Join(t.TempDir(), "spec.md")
	_ = os.WriteFile(a, []byte("A"), 0o644)
	_ = os.WriteFile(b, []byte("B"), 0o644)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Two", Sources: []KBSource{{Kind: "file", Value: a}, {Kind: "file", Value: b}}})
	if err != nil {
		t.Fatal(err)
	}
	if kb.Sources[0].Value == kb.Sources[1].Value || !strings.HasSuffix(kb.Sources[1].Value, "spec-2.md") {
		t.Fatalf("%+v", kb.Sources)
	}
}
