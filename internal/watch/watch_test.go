package watch

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// Flow Studio's files kept on this computer: .codegen is a link to a folder
// outside the project, and its files are listed and watched as before.
func TestCodegenLink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", home) // only Flow Studio's own folders count (storage.Trusted)
	root, data := t.TempDir(), filepath.Join(home, "projects", "shop-1")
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

func TestRunScansLessOftenWhileIdle(t *testing.T) {
	dir := t.TempDir()
	w := New(dir, 20*time.Millisecond)
	busy := false
	var mu sync.Mutex
	w.SetIdle(400*time.Millisecond, func() bool { mu.Lock(); defer mu.Unlock(); return busy })
	got := make(chan time.Time, 10)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx, func([]Change) { got <- time.Now() })
	<-w.Ready()
	start := time.Now()
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x\n"), 0o644)
	select {
	case at := <-got:
		if at.Sub(start) < 250*time.Millisecond {
			t.Fatalf("idle: change seen after %v, want the slower pace", at.Sub(start))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("idle: change never seen")
	}
	mu.Lock()
	busy = true
	mu.Unlock()
	start = time.Now()
	_ = os.WriteFile(filepath.Join(dir, "b.txt"), []byte("y\n"), 0o644)
	select {
	case at := <-got:
		if at.Sub(start) > 200*time.Millisecond {
			t.Fatalf("busy: change seen after %v", at.Sub(start))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("busy: change never seen")
	}
}
