package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The other tests write their policy files as the test's own user.
func init() { trustMachineFile = func(string) error { return nil } }

func TestAdminOwnedRefusesOthersFiles(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a user that is not root")
	}
	p := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := adminOwned(p); err == nil {
		t.Fatal("a file of the user's own was trusted as the machine policy")
	}
}

func TestAdminOwnedRefusesWritableByOthers(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() != 0 {
		t.Skip("needs root to own the file")
	}
	p := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := adminOwned(p); err != nil {
		t.Fatalf("root's own file: %v", err)
	}
	if err := os.Chmod(p, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := adminOwned(p); err == nil {
		t.Fatal("a file anyone may change was trusted")
	}
}
