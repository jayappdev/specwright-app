package sqlitex

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	_ "modernc.org/sqlite"
)

func TestDSNKeepsTheWholePath(t *testing.T) {
	dir := t.TempDir()
	name := "a#1 ?x"
	if runtime.GOOS == "windows" {
		name = "a#1 x" // Windows forbids ? in file names
	}
	a := filepath.Join(dir, name, "one.db")
	b := filepath.Join(dir, name, "two.db")
	if err := os.MkdirAll(filepath.Dir(a), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{a, b} {
		db, err := sql.Open("sqlite", DSN(p, "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE t (x)`); err != nil {
			t.Fatal(p, err) // the same misplaced file would already have t
		}
		db.Close()
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "a")); !os.IsNotExist(err) {
		t.Fatal("a misplaced file", err)
	}
}

func TestAdopt(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "my#proj", "history.db")
	if Misplaced(p) != filepath.Join(dir, "my") || Misplaced(filepath.Join(dir, "x.db")) != "" {
		t.Fatal(Misplaced(p))
	}
	_ = os.WriteFile(filepath.Join(dir, "my"), []byte("old data"), 0o644)
	if err := Adopt(p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "old data" {
		t.Fatal(string(b))
	}
	_ = os.WriteFile(filepath.Join(dir, "my"), []byte("newer"), 0o644)
	if err := Adopt(p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "old data" {
		t.Fatal("an existing file is kept", string(b))
	}
}
