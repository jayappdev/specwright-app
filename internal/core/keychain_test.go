package core

import (
	"testing"

	"workflowstudio/internal/flow"
)

// stubKeychain replaces the system keychain with a map keyed by
// "service/account" (Workflow Studio's own entries: "SpecWright/<name>").
func stubKeychain(t *testing.T) map[string]string {
	t.Helper()
	store := map[string]string{}
	oldR, oldW, oldU := keychainRead, keychainWrite, keychainUsable
	keychainUsable = func() bool { return true } // CI's Linux has no secret-tool
	keychainRead = func(r flow.KeychainRef) (string, bool) {
		v, ok := store[r.Service+"/"+r.Account]
		return v, ok && v != ""
	}
	keychainWrite = func(r flow.KeychainRef, v string) error { store[r.Service+"/"+r.Account] = v; return nil }
	kc.Lock()
	kc.m = map[string]kcEntry{}
	kc.Unlock()
	t.Cleanup(func() {
		keychainRead, keychainWrite, keychainUsable = oldR, oldW, oldU
		kc.Lock()
		kc.m = map[string]kcEntry{}
		kc.Unlock()
	})
	return store
}

func TestSecurityLineQuotes(t *testing.T) {
	got := securityLine("add-generic-password", "-w", `pa ss"wo\rd`)
	want := `"add-generic-password" "-w" "pa ss\"wo\\rd"`
	if got != want {
		t.Fatalf("%s", got)
	}
}

// Windows Credential Manager blobs: Workflow Studio writes UTF-16LE (as Windows
// tools do) and reads that or UTF-8 (as some cross-platform tools write).
