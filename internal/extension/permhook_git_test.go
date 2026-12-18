package extension

import (
	"path/filepath"
	"testing"
)

// Copilot's edits in a .git folder are asked, never allowed by the hook.
func TestEditInsideAsksForGit(t *testing.T) {
	d := t.TempDir()
	if !editInside("edit", map[string]any{"path": filepath.Join(d, "src", "a.go")}, []string{d}) {
		t.Skip("edit is not an edit tool name here")
	}
	if editInside("edit", map[string]any{"path": filepath.Join(d, ".git", "config")}, []string{d}) {
		t.Fatal("an edit of .git/config must be asked")
	}
}
