package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/storage"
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

// A folder opened for the first time keeps Workflow Studio's files on this
// computer, and a project folder is never one of Workflow Studio's own.
func TestProjectFoldersStayOutOfFlowWrightsHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", home)
	h, err := New(Options{StoreDir: filepath.Join(t.TempDir(), "data"), Agent: "mock", DataOutOfProjects: true})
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
	// never moved into the project
	if _, err := h.SetStorage(storage.Project); err == nil || storage.Mode(ws) != storage.Local {
		t.Fatalf("Workflow Studio's files moved into the project: %v", err)
	}
	// a project that has them inside (an earlier version, a committed
	// .codegen) has them moved out when opened, every file kept
	team := filepath.Join(t.TempDir(), "team-repo")
	_ = os.MkdirAll(filepath.Join(team, ".codegen", "runs", "2026-12-01"), 0o755)
	_ = os.WriteFile(filepath.Join(team, ".codegen", "runs", "2026-12-01", "out.txt"), []byte("kept"), 0o644)
	st, err = h.OpenWorkspace(team)
	if err != nil {
		t.Fatal(err)
	}
	if st.Storage != storage.Local || st.MovedOut == "" || !strings.HasPrefix(st.MovedOut, filepath.Join(home, "projects")) {
		t.Fatalf("storage=%s movedOut=%q", st.Storage, st.MovedOut)
	}
	if b, err := os.ReadFile(filepath.Join(st.MovedOut, "runs", "2026-12-01", "out.txt")); err != nil || string(b) != "kept" {
		t.Fatalf("a file was lost in the move: %q %v", b, err)
	}
	if st, _ = h.OpenWorkspace(team); st.MovedOut != "" {
		t.Fatal("the note about the move comes once")
	}
	if _, err := h.OpenWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	for _, own := range []string{home, filepath.Join(home, "projects", "x"), h.Store.Dir()} {
		_ = os.MkdirAll(own, 0o755)
		if _, err := h.OpenWorkspace(own); err == nil || !strings.Contains(err.Error(), "Workflow Studio's own folder") {
			t.Fatalf("%s opened as a project: %v", own, err)
		}
	}
	if h.Root() != ws {
		t.Fatalf("a refused folder replaced the open one: %s", h.Root())
	}
}
