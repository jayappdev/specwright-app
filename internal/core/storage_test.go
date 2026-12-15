package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/storage"
)

// Moving an open folder's Workflow Studio files to this computer and back: the
// workspace keeps working on the same files, and the answer says where
// they are.
func TestSetStorage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", home)
	h, ws := newHub(t)
	if err := os.MkdirAll(filepath.Join(ws, ".codegen", "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".codegen", "rules", "r.md"), []byte("rule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := h.SetStorage("local")
	if err != nil {
		t.Fatal(err)
	}
	if st.Storage != storage.Local || !strings.HasPrefix(st.DataDir, filepath.Join(home, "projects")) {
		t.Fatalf("storage %q in %q", st.Storage, st.DataDir)
	}
	if st.Workflow == nil || st.Profile == nil {
		t.Fatal("the workspace did not open again")
	}
	if b, err := os.ReadFile(filepath.Join(st.DataDir, "rules", "r.md")); err != nil || string(b) != "rule\n" {
		t.Fatalf("the rule did not move: %q %v", b, err)
	}
	// Workflow Studio reads and writes through .codegen as before
	wf, _ := h.Workflow()
	wf.Steps[0].Input = "kept here"
	if err := h.SaveWorkflow(*wf); err != nil {
		t.Fatal(err)
	}
	files, _ := h.ListFiles()
	if !strings.Contains(strings.Join(files, "\n"), ".codegen/rules/r.md") {
		t.Fatalf("Files does not list it:\n%s", strings.Join(files, "\n"))
	}
	if txt, err := h.ReadFile(".codegen/rules/r.md"); err != nil || txt != "rule\n" {
		t.Fatalf("ReadFile: %q %v", txt, err)
	}

	st, err = h.SetStorage("project")
	if err != nil {
		t.Fatal(err)
	}
	if st.Storage != storage.Project || st.DataDir != "" {
		t.Fatalf("storage %q in %q", st.Storage, st.DataDir)
	}
	wf, _ = h.Workflow()
	if wf.Steps[0].Input != "kept here" {
		t.Fatalf("the workflow lost its input: %q", wf.Steps[0].Input)
	}
	if _, err := h.SetStorage("cloud"); err == nil {
		t.Fatal("an unknown place is refused")
	}
}

// A folder with no Workflow Studio files yet opens as fresh, so the app asks.
func TestOpenFreshFolder(t *testing.T) {
	t.Setenv("FLOWWRIGHT_HOME", t.TempDir())
	h, ws := newHub(t)
	if err := os.MkdirAll(filepath.Join(ws, ".codegen"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(filepath.Dir(ws), "brand-new")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := h.OpenWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Fresh {
		t.Fatal("a folder with no .codegen is not fresh")
	}
	st, _ = h.OpenWorkspace(ws)
	if st.Fresh {
		t.Fatal("a folder with Workflow Studio files is fresh")
	}
}
