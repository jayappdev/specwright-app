package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillVersions(t *testing.T) {
	h, ws := newHub(t)
	dir := filepath.Join(ws, ".codegen", "skills", "project", "api")
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(ws, filepath.FromSlash(rel)))
		return string(b)
	}

	// a new skill: saved as v1; an edit keeps it and saves v2
	if _, err := h.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: "api", Content: "# API\none\n"}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scripts", "lint.sh"), []byte("echo one\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := h.SkillVersions("api")
	if err != nil || len(l.Versions) != 1 || l.Versions[0].Version != "v1" || !l.Changed || l.Current != "" {
		t.Fatalf("after adding a script: %+v %v", l, err)
	}
	if _, err := h.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: "api", Content: "# API\ntwo\n", OldPath: ".codegen/skills/project/api/SKILL.md"}); err != nil {
		t.Fatal(err)
	}
	l, _ = h.SkillVersions("api")
	// the unsaved script change became v2 (before edit), the edit v3
	if len(l.Versions) != 3 || l.Current != "v3" || l.Changed || l.Versions[1].Source != "before edit" {
		t.Fatalf("after the edit: %+v", l)
	}
	if read(".codegen/skill-versions/api/v2/scripts/lint.sh") != "echo one\n" || read(".codegen/skill-versions/api/v1/SKILL.md") != "# API\none\n" {
		t.Fatal("version copies")
	}
	if fi, err := os.Stat(filepath.Join(ws, ".codegen", "skill-versions", "api", "v2", "scripts", "lint.sh")); err != nil || fi.Mode()&0o111 == 0 {
		t.Fatal("a script stays executable", err)
	}

	// an explicit save of saved content says so; a named one after a change
	if _, err := h.SaveSkillVersion("api", "", ""); err == nil || !strings.Contains(err.Error(), "already saved as version v3") {
		t.Fatal("same content:", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveSkillVersion("api", "bad name", ""); err == nil {
		t.Fatal("version names are checked")
	}
	if l, err = h.SaveSkillVersion("api", "1.0.0", "notes"); err != nil || l.Current != "1.0.0" || l.Versions[0].Note != "notes" {
		t.Fatalf("named: %+v %v", l, err)
	}
	if _, err := h.SaveSkillVersion("api", "1.0.0", ""); err == nil {
		t.Fatal("a version name is used once")
	}

	// use v1: the folder holds it (notes.md and the script go); libraries say so
	if l, err = h.UseSkillVersion("api", "v1"); err != nil || l.Current != "v1" {
		t.Fatalf("use: %+v %v", l, err)
	}
	if read(".codegen/skills/project/api/SKILL.md") != "# API\none\n" {
		t.Fatal("SKILL.md is v1's")
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.md")); !os.IsNotExist(err) {
		t.Fatal("files v1 did not have are gone", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scripts")); !os.IsNotExist(err) {
		t.Fatal("empty folders are gone", err)
	}
	libs, _ := h.Libraries()
	for _, x := range libs {
		if x.Name == "api" && (x.Version != "v1" || strings.Join(x.Versions, ",") != "1.0.0,v3,v2,v1") {
			t.Fatalf("library: %+v", x)
		}
	}

	// the version in use cannot be deleted; another can
	if _, err := h.DeleteSkillVersion("api", "v1"); err == nil {
		t.Fatal("in use")
	}
	if l, err = h.DeleteSkillVersion("api", "v2"); err != nil || len(l.Versions) != 3 {
		t.Fatalf("delete: %+v %v", l, err)
	}
	if _, err := os.Stat(filepath.Join(ws, ".codegen", "skill-versions", "api", "v2")); !os.IsNotExist(err) {
		t.Fatal("moved to the trash", err)
	}
	if _, err := h.UseSkillVersion("api", "../x"); err == nil {
		t.Fatal("unknown version")
	}

	// a rename takes the versions along
	if _, err := h.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: "rest", Content: "# REST\n", OldPath: ".codegen/skills/project/api/SKILL.md"}); err != nil {
		t.Fatal(err)
	}
	if l, err = h.SkillVersions("rest"); err != nil || len(l.Versions) != 4 || l.Current != "v4" {
		t.Fatalf("renamed: %+v %v", l, err)
	}
}
