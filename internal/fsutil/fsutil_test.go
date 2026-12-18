package fsutil

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCopyFileRefusesToOverwrite(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "a"), filepath.Join(d, "b")
	write(t, a, "new")
	if err := CopyFile(a, b, 0o640); err != nil {
		t.Fatal(err)
	}
	if got := read(t, b); got != "new" {
		t.Fatalf("copy = %q", got)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(b); fi.Mode().Perm()&0o600 != 0o600 {
			t.Errorf("mode %v lacks owner read and write", fi.Mode())
		}
	}
	write(t, a, "newer")
	if err := CopyFile(a, b, 0o644); err == nil {
		t.Fatal("copying over an existing file should fail")
	}
	if got := read(t, b); got != "new" {
		t.Fatalf("the existing file changed: %q", got)
	}
}

func TestCopyTree(t *testing.T) {
	d := t.TempDir()
	src, dst := filepath.Join(d, "src"), filepath.Join(d, "dst")
	write(t, filepath.Join(src, "a.txt"), "a")
	write(t, filepath.Join(src, "sub", "b.txt"), "b")
	write(t, filepath.Join(src, "skip", "c.txt"), "c")
	write(t, filepath.Join(src, "sub", "skip.txt"), "s")
	links := runtime.GOOS != "windows"
	if links {
		if err := os.Symlink("a.txt", filepath.Join(src, "link")); err != nil {
			t.Fatal(err)
		}
	}
	var seen []string
	skip := func(rel string, d fs.DirEntry) bool {
		seen = append(seen, filepath.ToSlash(rel))
		return d.Name() == "skip" || d.Name() == "skip.txt"
	}
	if err := CopyTree(src, dst, skip); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dst, "a.txt")) != "a" || read(t, filepath.Join(dst, "sub", "b.txt")) != "b" {
		t.Fatal("files were not copied")
	}
	for _, p := range []string{"skip", "sub/skip.txt"} {
		if _, err := os.Lstat(filepath.Join(dst, p)); !os.IsNotExist(err) {
			t.Errorf("%s should have been skipped (err %v)", p, err)
		}
	}
	for _, p := range seen {
		if strings.HasPrefix(p, "skip/") || p == "." {
			t.Errorf("skip was asked about %q", p)
		}
	}
	if links {
		target, err := os.Readlink(filepath.Join(dst, "link"))
		if err != nil || target != "a.txt" {
			t.Errorf("link copied as %q, %v; want a link to a.txt", target, err)
		}
	}
}

func TestCopyTreeNilSkip(t *testing.T) {
	d := t.TempDir()
	src, dst := filepath.Join(d, "src"), filepath.Join(d, "dst")
	write(t, filepath.Join(src, "x", "y"), "y")
	if err := CopyTree(src, dst, nil); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dst, "x", "y")) != "y" {
		t.Fatal("not copied")
	}
}

func TestWriteFileAtomic(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "f.json")
	write(t, p, "old")
	if err := WriteFileAtomic(p, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p); got != "new" {
		t.Fatalf("content %q", got)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Errorf("mode %v, want 0600", fi.Mode().Perm())
		}
	}
	ents, _ := os.ReadDir(d)
	if len(ents) != 1 {
		t.Errorf("a temporary file was left behind: %v", ents)
	}
	if err := WriteFileAtomic(filepath.Join(d, "missing", "f"), nil, 0o644); err == nil {
		t.Error("writing into a missing folder should fail")
	}
}

func TestWriteJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "v.json")
	if err := WriteJSON(p, map[string]int{"a": 1}, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p); got != "{\n  \"a\": 1\n}\n" {
		t.Fatalf("got %q", got)
	}
	if err := WriteJSON(p, func() {}, 0o644); err == nil {
		t.Error("a value JSON cannot hold should fail")
	}
}

func TestUnder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	if got := Under(root, "src/a.go"); got != filepath.Join(root, "src", "a.go") {
		t.Fatal(got)
	}
	abs := filepath.Join(t.TempDir(), "x")
	if got := Under(root, abs); got != abs {
		t.Fatal(got)
	}
	// a rooted path is never inside the folder (on Windows: on its drive)
	if got := Under(root, "/etc/hosts"); strings.HasPrefix(got, root) {
		t.Fatal(got)
	}
}

func TestRooted(t *testing.T) {
	for p, want := range map[string]bool{"/etc/passwd": true, `\etc\passwd`: true, "src/a.go": false, "a/../b": false} {
		if Rooted(p) != want {
			t.Errorf("Rooted(%q) = %v", p, !want)
		}
	}
}

func TestIsNetworkPath(t *testing.T) {
	for p, want := range map[string]bool{
		`\\attacker\share\a.pdf`: true, `//attacker/share`: true, `\\?\C:\x`: true, `\\.\pipe\x`: true,
		`file://attacker/share`: true, `file:////attacker/share`: true,
		`C:\Users\me\a.md`: false, `/Users/me/a.md`: false, `docs/a.md`: false, `file:///Users/me/a.md`: false, ``: false,
	} {
		if got := IsNetworkPath(p); got != want {
			t.Errorf("%q: %v, want %v", p, got, want)
		}
	}
}
