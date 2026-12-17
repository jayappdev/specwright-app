package fsutil

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A reader holding the file open for a moment must not make the write
// fail: on Windows that is what Replace waits out.
func TestReplaceWhileTheFileIsOpen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(60 * time.Millisecond)
		r.Close()
	}()
	if err := Replace(tmp, path); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatalf("content %q", b)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("the temporary file is still there: %v", err)
	}
}

// A folder put in place (an imported tool, a new knowledge index) while
// something reads a file in it, as OneDrive or antivirus does with a file
// just written: on Windows the move waits for it instead of failing.
func TestReplaceFolderWhileAFileInItIsOpen(t *testing.T) {
	dir := t.TempDir()
	tmp, dst := filepath.Join(dir, ".tool-new"), filepath.Join(dir, "tool")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "extension.mjs"), []byte("//"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := os.Open(filepath.Join(tmp, "extension.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(60 * time.Millisecond)
		r.Close()
	}()
	if err := Replace(tmp, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "extension.mjs")); err != nil {
		t.Fatal(err)
	}
}
