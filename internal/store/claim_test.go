package store

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestClaim(t *testing.T) {
	p := filepath.Join(t.TempDir(), "windows", "a.lock")
	if o, err := Claim(p); err != nil || o != 0 {
		t.Fatalf("first claim: owner %d, %v", o, err)
	}
	if o, err := Claim(p); err != nil || o != 0 {
		t.Fatalf("claiming again: owner %d, %v", o, err)
	}
	// a window that has gone: its claim is taken over
	if err := os.WriteFile(p, []byte("999999999"), 0o644); err != nil {
		t.Fatal(err)
	}
	if o, err := Claim(p); err != nil || o != 0 || Owner(p) != os.Getpid() {
		t.Fatalf("taking over: owner %d (file %d), %v", o, Owner(p), err)
	}
	Release(p)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("release left the file")
	}
	// another's claim is not released
	if err := os.WriteFile(p, []byte(strconv.Itoa(os.Getpid()+1)), 0o644); err != nil {
		t.Fatal(err)
	}
	Release(p)
	if _, err := os.Stat(p); err != nil {
		t.Fatal("released another window's claim")
	}
}
