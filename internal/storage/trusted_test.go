package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A cloned repository may commit .codegen as a link to "/" or to the home
// folder; that must not count as the project's own files.
func TestLinkOutsideFlowStudioIsNotTrusted(t *testing.T) {
	root, _ := setup(t, false)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, Name)); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if got := KeptDirs(root); got != nil {
		t.Fatalf("KeptDirs followed a link outside Flow Studio: %v", got)
	}
	if err := Repair(root); !errors.Is(err, ErrUntrustedLink) {
		t.Fatalf("Repair: %v", err)
	}
}

func TestLinkIntoTheProjectsFolderIsTrusted(t *testing.T) {
	root, _ := setup(t, false)
	if _, err := MakeLocal(root); err != nil {
		t.Fatal(err)
	}
	if got := KeptDirs(root); len(got) == 0 {
		t.Fatal("a folder Flow Studio made itself should be trusted")
	}
	// a link inside it that leads elsewhere is dropped
	if err := os.Symlink(t.TempDir(), filepath.Join(Target(root), "skills")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if got := KeptDirs(root); len(got) != 1 {
		t.Fatalf("a link inside the kept folder to elsewhere should be dropped: %v", got)
	}
}
