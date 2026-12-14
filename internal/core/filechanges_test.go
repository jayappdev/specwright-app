package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestFileChanges(t *testing.T) {
	h, ws := newHub(t)
	run := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", ws, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(ws, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	write("a.go", "one\ntwo\n")
	run("add", "a.go")
	run("commit", "-q", "-m", "a")

	d, err := h.FileChanges("a.go")
	if err != nil || len(d.Rows) != 0 || d.Note != "No changes since the last commit." {
		t.Fatalf("%+v %v", d, err)
	}
	write("a.go", "one\nTWO\n")
	d, err = h.FileChanges(filepath.Join(ws, "a.go")) // an absolute path, as the preview gives it
	if err != nil {
		t.Fatal(err)
	}
	var del, add bool
	for _, r := range d.Rows {
		del = del || r.Left == "two" && r.Op != "same"
		add = add || r.Right == "TWO" && r.Op != "same"
	}
	if !del || !add {
		t.Fatalf("%+v", d.Rows)
	}
	write("new.go", "x\n")
	if d, _ := h.FileChanges("new.go"); len(d.Rows) != 1 || d.Rows[0].Right != "x" {
		t.Fatalf("new file: %+v", d)
	}
	if _, err := h.FileChanges("../outside.go"); err == nil {
		t.Fatal("a file outside the workspace")
	}
}
