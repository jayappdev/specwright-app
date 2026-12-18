package core

import (
	"path/filepath"
	"testing"
)

func TestInGitDir(t *testing.T) {
	root := t.TempDir()
	for p, want := range map[string]bool{
		".git/config": true, ".git/hooks/pre-commit": true, ".GIT/config": true, ".git": true,
		"./.git/x": true, "src/../.git/x": true, filepath.Join(root, ".git", "x"): true,
		".gitignore": false, "src/.git-notes": false, "docs/a.md": false, "": false,
	} {
		if got := inGitDir(root, p); got != want {
			t.Errorf("%q: %v, want %v", p, got, want)
		}
	}
}
