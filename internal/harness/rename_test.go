package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A project saved before a persona's id changed keeps its file, its
// people's roles and its record.
func TestRenamedPersona(t *testing.T) {
	root := t.TempDir()
	old := "---\nid: tech-writer\nname: Tech Writer\nversion: 3\n---\n\nWrite the docs.\n"
	_ = os.MkdirAll(PersonaDir(root), 0o755)
	if err := os.WriteFile(filepath.Join(PersonaDir(root), "tech-writer.md"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	ps, err := LoadPersonas(root)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, p := range ps {
		if p.ID == "tech-writer" {
			t.Fatal("the old id is still listed")
		}
		if p.ID == TechDocumentor {
			n++
			if p.Source != Project || p.Version != 3 || strings.Join(p.Leads, ",") != "document" {
				t.Fatalf("%+v", p)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d tech-documentor personas", n)
	}

	_ = os.WriteFile(PeopleFile(root), []byte(`[{"name":"Tia","roles":["tech-writer"]}]`), 0o644)
	people, err := LoadPeople(root)
	if err != nil || len(people) != 1 || people[0].Roles[0] != TechDocumentor {
		t.Fatalf("%+v %v", people, err)
	}

	rec := filepath.Join(root, "record.jsonl")
	_ = os.WriteFile(rec, []byte(`{"action":"consulted","persona":"tech-writer","personaVersion":"tech-writer@3 abcd1234"}`+"\n"), 0o644)
	es, err := Read(rec)
	if err != nil || es[0].Persona != TechDocumentor || es[0].PersonaVersion != "tech-documentor@3 abcd1234" {
		t.Fatalf("%+v %v", es, err)
	}

	// saving it again writes it under the new id and removes the old file
	if _, err := SavePersona(root, strings.Replace(old, "version: 3", "version: 4", 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(PersonaDir(root), "tech-writer.md")); !os.IsNotExist(err) {
		t.Fatal("the old file is still there")
	}
	if _, err := os.Stat(filepath.Join(PersonaDir(root), "tech-documentor.md")); err != nil {
		t.Fatal(err)
	}
}
