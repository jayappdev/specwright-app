package apphome

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestProjectPaths(t *testing.T) {
	root := filepath.FromSlash("/w/proj")
	if got, want := ProjectDir(root), filepath.Join(root, ".codegen"); got != want {
		t.Errorf("ProjectDir = %q, want %q", got, want)
	}
	if got, want := ProjectDir(root, "flows", "a.json"), filepath.Join(root, ".codegen", "flows", "a.json"); got != want {
		t.Errorf("ProjectDir with elems = %q, want %q", got, want)
	}
	if got := ProjectRel("skills", "project"); got != ".codegen/skills/project" {
		t.Errorf("ProjectRel = %q", got)
	}
	if got := ProjectRel(); got != ".codegen" {
		t.Errorf("ProjectRel() = %q", got)
	}
	for rel, want := range map[string]bool{
		".codegen": true, ".codegen/runs/x": true, filepath.Join(".codegen", "x"): true,
		".codegenx": false, "src/.codegen": false, "": false, ".codegen-installed": false,
	} {
		if got := InProjectDir(rel); got != want {
			t.Errorf("InProjectDir(%q) = %v", rel, got)
		}
	}
}

func TestExpandHome(t *testing.T) {
	home := filepath.FromSlash("/home/you")
	old := homeDir
	homeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { homeDir = old })
	cases := map[string]string{
		"~":      home,
		"~/a/b":  filepath.Join(home, "a", "b"),
		"/abs":   "/abs",
		"rel/~":  "rel/~",
		"~other": "~other",
		"":       "",
		"~/":     home,
	}
	for in, want := range cases {
		if got := ExpandHome(in); got != want {
			t.Errorf("ExpandHome(%q) = %q, want %q", in, got, want)
		}
	}
	if UserHome() != home {
		t.Errorf("UserHome = %q", UserHome())
	}
	homeDir = func() (string, error) { return "", errors.New("no home") }
	if got := ExpandHome("~/x"); got != "~/x" {
		t.Errorf("with no home folder: %q", got)
	}
	if UserHome() != "" {
		t.Errorf("UserHome with no home = %q", UserHome())
	}
}
