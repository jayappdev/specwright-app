package agent

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A project whose Flow Studio files are kept on this computer has .codegen
// as a link into ~/.flowwright/projects; the agent may use what is there.
func TestAgentMayUseFilesKeptOnThisComputer(t *testing.T) {
	ws := t.TempDir()
	home := filepath.Join(t.TempDir(), ".flowwright")
	t.Setenv("FLOWWRIGHT_HOME", home) // only Flow Studio's own folders count (storage.Trusted)
	kept := filepath.Join(home, "projects", "billing-1234")
	_ = os.MkdirAll(kept, 0o755)
	if err := os.Symlink(kept, filepath.Join(ws, ".codegen")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	code := filepath.Join(ws, "legacy-billing")
	_ = os.MkdirAll(code, 0o755)
	for _, req := range []Request{
		{Dir: ws},                                // the project folder itself
		{Dir: code, AddDirs: []string{ws}},       // a Spec Kit folder in it
		{Dir: code, AddDirs: []string{ws, kept}}, // already there: once
	} {
		got := WithKeptFolders(req)
		n := 0
		for _, d := range got.AddDirs {
			if d == kept {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("%+v → %v", req, got.AddDirs)
		}
		if args := (&Claude{}).Args(got); !slices.Contains(args, kept) {
			t.Fatalf("claude is not given %s: %v", kept, args)
		}
	}
	// a folder whose files are in it: nothing to add
	plain := t.TempDir()
	if got := WithKeptFolders(Request{Dir: plain}); len(got.AddDirs) != 0 {
		t.Fatal(got.AddDirs)
	}
}
