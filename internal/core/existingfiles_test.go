package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A prompt names files a step will write: only those that exist are
// links. As PreviewFile resolves them: from the workspace, by a name a
// workspace file ends with, or absolute.
func TestExistingFiles(t *testing.T) {
	h, ws := newHub(t)
	_ = os.MkdirAll(filepath.Join(ws, "baseline"), 0o755)
	if err := os.WriteFile(filepath.Join(ws, "baseline", "conventions.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(ws, "baseline", "conventions.md")
	got := h.ExistingFiles([]string{"baseline/conventions.md", "conventions.md", "current-state.md", "spec.md", "`baseline/conventions.md`", abs, "/nowhere/x.md", ""})
	want := []string{"baseline/conventions.md", "conventions.md", "`baseline/conventions.md`", abs}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	for _, p := range got {
		if _, err := h.PreviewFile(p); err != nil {
			t.Fatalf("%s is listed but does not open: %v", p, err)
		}
	}
}
