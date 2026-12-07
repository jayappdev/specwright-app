package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadDirs(t *testing.T) {
	h, ws := newHub(t)
	out := t.TempDir()
	inside := filepath.Join(ws, "docs")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(out, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := h.readDirs([]string{"", "docs", inside, ws, out, out + string(filepath.Separator), file,
		filepath.Join(out, "missing"), string(filepath.Separator)})
	if want := []string{out}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
