package storage

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T, git bool) (root, conf string) {
	t.Helper()
	conf = t.TempDir()
	old := configDir
	configDir = func() (string, error) { return conf, nil }
	t.Cleanup(func() { configDir = old })
	root = filepath.Join(t.TempDir(), "shop")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if git {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not installed")
		}
		if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("git init: %v %s", err, out)
		}
	}
	return root, conf
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMoveBothWaysKeepsTheFiles(t *testing.T) {
	root, conf := setup(t, true)
	write(t, filepath.Join(root, Name, "flows", "a.json"), `{"id":"a"}`)
	write(t, filepath.Join(root, "main.go"), "package main\n")
	if Mode(root) != Project {
		t.Fatalf("mode = %s, want project", Mode(root))
	}

	dst, err := MakeLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	if Mode(root) != Local {
		t.Fatalf("mode = %s, want local", Mode(root))
	}
	if !strings.HasPrefix(dst, filepath.Join(conf, "FlowWright", "projects")) {
		t.Fatalf("kept at %s, not in FlowWright's folder", dst)
	}
	// the app keeps using .codegen/... and finds the same file
	if got := read(t, filepath.Join(root, Name, "flows", "a.json")); got != `{"id":"a"}` {
		t.Fatalf("through the link: %q", got)
	}
	if got := read(t, filepath.Join(dst, "flows", "a.json")); got != `{"id":"a"}` {
		t.Fatalf("in FlowWright's folder: %q", got)
	}
	// new files written through the link land in FlowWright's folder
	write(t, filepath.Join(root, Name, "rules", "r.md"), "rule")
	if got := read(t, filepath.Join(dst, "rules", "r.md")); got != "rule" {
		t.Fatalf("new file: %q", got)
	}
	// git does not see it, and the repository's .gitignore was not touched
	if !Ignored(root) {
		t.Fatal("git does not ignore .codegen")
	}
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); err == nil {
		t.Fatal("a .gitignore was written into the project")
	}
	if out, _ := exec.Command("git", "-C", root, "status", "--porcelain").Output(); strings.Contains(string(out), Name) {
		t.Fatalf("git status shows .codegen:\n%s", out)
	}

	if err := MakeProject(root); err != nil {
		t.Fatal(err)
	}
	if Mode(root) != Project {
		t.Fatalf("mode = %s, want project", Mode(root))
	}
	if got := read(t, filepath.Join(root, Name, "rules", "r.md")); got != "rule" {
		t.Fatalf("back in the project: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, Name, ".flowwright-folder")); err == nil {
		t.Fatal("the marker file came back into the project")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("FlowWright's folder is still there")
	}
	if Ignored(root) {
		t.Fatal("git still ignores .codegen")
	}
	if got := read(t, filepath.Join(root, ".git", "info", "exclude")); strings.Contains(got, "FlowWright") {
		t.Fatalf("exclude file still names it:\n%s", got)
	}
}

func TestLocalForANewFolderAndRepair(t *testing.T) {
	root, _ := setup(t, false) // not in git: nothing to exclude, no error
	if Mode(root) != None {
		t.Fatalf("mode = %s, want none", Mode(root))
	}
	dst, err := MakeLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	if Mode(root) != Local || Target(root) != dst {
		t.Fatalf("mode %s target %s, want local %s", Mode(root), Target(root), dst)
	}
	// FlowWright's folder cleared: opening again recreates it
	if err := os.RemoveAll(dst); err != nil {
		t.Fatal(err)
	}
	if err := Repair(root); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, Name, "profile.json"), "{}")
	if got := read(t, filepath.Join(dst, "profile.json")); got != "{}" {
		t.Fatalf("after repair: %q", got)
	}
}

func TestSameNameDifferentFolders(t *testing.T) {
	setup(t, false)
	a, _ := LocalDir("/work/a/shop")
	b, _ := LocalDir("/work/b/shop")
	if a == b {
		t.Fatalf("two folders named shop share %s", a)
	}
	if !strings.Contains(filepath.Base(a), "shop-") {
		t.Fatalf("not named after the folder: %s", a)
	}
}

func TestExcludeKeepsOtherLines(t *testing.T) {
	root, _ := setup(t, true)
	ex := filepath.Join(root, ".git", "info", "exclude")
	write(t, ex, "# mine\n*.log\n")
	if _, err := MakeLocal(root); err != nil {
		t.Fatal(err)
	}
	if err := MakeProject(root); err != nil {
		t.Fatal(err)
	}
	if got := read(t, ex); got != "# mine\n*.log\n" {
		t.Fatalf("exclude file changed:\n%q", got)
	}
}
