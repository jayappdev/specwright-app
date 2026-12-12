package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Next slice is told to keep its changes even when they do not build,
// and the check to check them as they are.
func TestSliceKeepsItsChanges(t *testing.T) {
	h, _ := startSliced(t, "## C1 Build\n- [ ] S1 a: b\n")
	p, err := h.Compose("slice", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"never roll it back (no git checkout, restore, reset, stash or clean", "keep its changes applied even when they do not build yet"} {
		if !strings.Contains(p, want) {
			t.Fatalf("Next slice: no %q", want)
		}
	}
	if p, _ := h.Compose("check", ""); !strings.Contains(p, "Check the slice's changes as they are in the working tree; never roll them back") {
		t.Fatal("Verify slice keeps them too", p)
	}
}

// A run of Next slice that ends with its slice not done and the code as
// it was is noticed: its changes were likely rolled back. One that
// changed the code is not.
func TestSliceRolledBackIsNoticed(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	h, dir := startSliced(t, "## C1 Build\n- [ ] S1 a: b [mock:nocompile]\n- [ ] S2 c: d\n")
	ws := filepath.Dir(filepath.Dir(dir))
	_ = os.WriteFile(filepath.Join(ws, "App.java"), []byte("class App {}\n"), 0o644)
	gitT(t, ws, "init", "-q")
	gitT(t, ws, "add", "-A")
	gitT(t, ws, "commit", "-q", "-m", "start")

	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	id, err := h.RunStep("slice")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, ch, id, "gate.wait")
	if err := h.Decide(id, "approve", ""); err != nil {
		t.Fatal(err)
	}
	to := time.After(30 * time.Second)
	for got := false; !got; {
		select {
		case e := <-ch:
			if e.Type == "slice.unchanged" {
				if !strings.Contains(e.Summary, "S1 a not done") {
					t.Fatal(e.Summary)
				}
				got = true
			}
		case <-to:
			t.Fatal("not noticed", gitT(t, ws, "status", "--porcelain", "--untracked-files=all"))
		}
	}

	// the code changed: nothing to say
	h.afterRun.Wait()
	kept := h.watchSliceChanges(ws, "slice")
	if kept == nil {
		t.Fatal("watched in git")
	}
	_ = os.WriteFile(filepath.Join(ws, "App.java"), []byte("class App { int x; }\n"), 0o644)
	kept()
	for drained := false; !drained; {
		select {
		case e := <-ch:
			if e.Type == "slice.unchanged" {
				t.Fatal("the code changed:", e.Summary)
			}
		default:
			drained = true
		}
	}

	// outside git: not watched
	if codeState(t.TempDir(), "changes") != "" {
		t.Fatal("outside git")
	}
}
