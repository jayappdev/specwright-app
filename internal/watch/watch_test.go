package watch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPoll(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(f, []byte("one\ntwo\n"), 0o644)
	w := New(dir, time.Second)
	if ch := w.Poll(); ch != nil {
		t.Fatalf("baseline should be silent: %v", ch)
	}
	_ = os.WriteFile(f, []byte("one\nthree\nfour\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "b.txt"), []byte("x\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "node_modules"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "node_modules", "skip.js"), []byte("x"), 0o644)
	got := map[string]Change{}
	for _, c := range w.Poll() {
		got[c.Path] = c
	}
	if c := got["a.txt"]; c.Op != "modified" || c.Added != 2 || c.Removed != 1 {
		t.Fatalf("a.txt %+v", c)
	}
	if c := got["b.txt"]; c.Op != "created" || c.Added != 1 {
		t.Fatalf("b.txt %+v", c)
	}
	if _, ok := got["node_modules/skip.js"]; ok || len(got) != 2 {
		t.Fatalf("unexpected %v", got)
	}
	_ = os.Remove(f)
	if ch := w.Poll(); len(ch) != 1 || ch[0].Op != "deleted" {
		t.Fatalf("delete %v", ch)
	}
}

// FlowWright's files kept on this computer: .codegen is a link to a folder
// outside the project, and its files are listed and watched as before.
func TestCodegenLink(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(data, "flows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "flows", "a.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(data, filepath.Join(root, ".codegen")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	got := strings.Join(ListFiles(root, 0), ",")
	if !strings.Contains(got, ".codegen/flows/a.json") || !strings.Contains(got, "main.go") {
		t.Fatalf("ListFiles = %s", got)
	}
	for _, f := range ListFiles(root, 0) {
		if f == ".codegen" {
			t.Fatal("the link itself is listed as a file")
		}
	}
	w := New(root, time.Second)
	w.Poll()
	if err := os.WriteFile(filepath.Join(data, "flows", "b.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ch := w.Poll()
	if len(ch) != 1 || ch[0].Path != ".codegen/flows/b.json" || ch[0].Op != "created" {
		t.Fatalf("changes = %+v", ch)
	}
}

func TestLenCountsTheLastScan(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := New(dir, time.Second)
	if n := w.Len(); n != -1 {
		t.Fatalf("before a scan Len = %d", n)
	}
	w.Poll()
	if n := w.Len(); n != 2 {
		t.Fatalf("Len = %d, want 2", n)
	}
}
