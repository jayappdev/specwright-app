package core

import (
	"os"
	"strings"
	"testing"
)

// The move to ~/.flowwright is an admin's to ask for; each window claims
// the data folder while it runs, so no move copies it while it is in use.
func TestFlowWrightHomeIsAdminOnly(t *testing.T) {
	usePolicy(t, "")
	t.Setenv("FLOWWRIGHT_HOME", t.TempDir()) // a home of its own: nothing earlier to move
	h, _ := newHub(t)
	if _, err := os.Stat(h.appClaim()); err != nil {
		t.Fatalf("this window has no claim on the data folder: %v", err)
	}
	if dataInUse(h.Store.Dir()) {
		t.Fatal("its own claim counts as another window")
	}
	st := h.FlowWrightHome()
	if st.CanMove || st.Legacy || st.InUse != h.Store.Dir() {
		t.Fatalf("%+v", st)
	}
	if _, err := h.RequestHomeMove(); err == nil || !strings.Contains(err.Error(), "unlock admin mode") {
		t.Fatalf("a move without admin mode: %v", err)
	}
	if _, err := h.CancelHomeMove(); err == nil {
		t.Fatal("cancelled without admin mode")
	}
	if _, err := h.CreateAdminKey("Ada Admin", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if !h.FlowWrightHome().CanMove {
		t.Fatal("admin mode is unlocked, but the move is not offered")
	}
	if _, err := h.RequestHomeMove(); err == nil || !strings.Contains(err.Error(), "already in") {
		t.Fatalf("nothing to move: %v", err)
	}
	claim := h.appClaim()
	h.Close()
	if _, err := os.Stat(claim); err == nil {
		t.Fatal("the claim outlived the window")
	}
}
