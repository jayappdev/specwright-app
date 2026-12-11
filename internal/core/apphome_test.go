package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codegen/internal/storage"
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

// A folder opened for the first time keeps FlowWright's files on this
// computer, and a project folder is never one of FlowWright's own.
func TestProjectFoldersStayOutOfFlowWrightsHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", home)
	h, err := New(Options{StoreDir: filepath.Join(t.TempDir(), "data"), Agent: "mock", NewFoldersLocal: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	ws := filepath.Join(t.TempDir(), "legacy-billing")
	_ = os.MkdirAll(ws, 0o755)
	st, err := h.OpenWorkspace(ws)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Fresh || st.Storage != storage.Local || !strings.HasPrefix(st.DataDir, filepath.Join(home, "projects")) {
		t.Fatalf("fresh=%v storage=%s in %s", st.Fresh, st.Storage, st.DataDir)
	}
	// moved into the project, it stays there when opened again
	if _, err := h.SetStorage(storage.Project); err != nil {
		t.Fatal(err)
	}
	if st, _ = h.OpenWorkspace(ws); st.Storage != storage.Project || st.Fresh {
		t.Fatalf("%+v", st.Storage)
	}
	for _, own := range []string{home, filepath.Join(home, "projects", "x"), h.Store.Dir()} {
		_ = os.MkdirAll(own, 0o755)
		if _, err := h.OpenWorkspace(own); err == nil || !strings.Contains(err.Error(), "FlowWright's own folder") {
			t.Fatalf("%s opened as a project: %v", own, err)
		}
	}
	if h.Root() != ws {
		t.Fatalf("a refused folder replaced the open one: %s", h.Root())
	}
}
