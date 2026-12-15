package core

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestHelperWindow stands in for another Workflow Studio window: a live process
// of this same program (so it counts as Workflow Studio).
func TestHelperWindow(t *testing.T) {
	if os.Getenv("FW_HELPER_WINDOW") != "1" {
		t.Skip("helper")
	}
	time.Sleep(30 * time.Second)
}

func otherWindow(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperWindow$")
	cmd.Env = append(os.Environ(), "FW_HELPER_WINDOW=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	return cmd.Process.Pid
}

func TestOneWindowPerFolder(t *testing.T) {
	h, ws := newHub(t)
	mine := h.folderClaim(ws)
	if h.folderLock != mine {
		t.Fatalf("the open folder is not claimed: %q", h.folderLock)
	}
	other := filepath.Join(filepath.Dir(ws), "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	claim := h.folderClaim(other)
	if err := os.WriteFile(claim, []byte(strconv.Itoa(otherWindow(t))), 0o644); err != nil {
		t.Fatal(err)
	}

	// opening it here: refused, and that window is asked to come forward
	_, err := h.OpenWorkspace(other)
	var e ErrOpenElsewhere
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want ErrOpenElsewhere", err)
	}
	if _, err := os.Stat(focusFile(claim)); err != nil {
		t.Fatal("the other window was not asked to come forward")
	}
	if st, _ := h.Workspace(); st.Root != ws || h.folderLock != mine {
		t.Fatalf("this window left its folder: %s (%s)", st.Root, h.folderLock)
	}
	_ = os.Remove(focusFile(claim))

	// a new window on it: the open one comes forward, no new process
	r, err := h.OpenNewWindow(other)
	if err != nil || !r.Focused {
		t.Fatalf("OpenNewWindow = %+v, %v", r, err)
	}
	if _, err := os.Stat(focusFile(claim)); err != nil {
		t.Fatal("not asked to come forward")
	}
	if _, err := h.OpenNewWindow(ws); err == nil {
		t.Fatal("this window's own folder in a new window")
	}

	// the other window closed (its claim names a process that is gone): it opens here
	if err := os.WriteFile(claim, []byte("999999999"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := h.OpenWorkspace(other); err != nil {
		t.Fatal(err)
	}
	if h.folderLock != claim {
		t.Fatal("the new folder is not claimed")
	}
	if _, err := os.Stat(mine); !os.IsNotExist(err) {
		t.Fatal("the folder this window left is still claimed")
	}
	h.Close()
	if _, err := os.Stat(claim); !os.IsNotExist(err) {
		t.Fatal("closing kept the claim")
	}
}

// A window asked to come forward does.
func TestFocusRequest(t *testing.T) {
	h, _ := newHub(t)
	got := make(chan struct{}, 1)
	h.SetOnFocus(func() { got <- struct{}{} })
	h.askFocus(h.folderLock)
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("the window did not come forward")
	}
}

// Housekeeping runs in one window.
func TestHousekeeperIsOne(t *testing.T) {
	h, _ := newHub(t)
	if !h.housekeeper() {
		t.Fatal("the first window does not keep house")
	}
	lock := filepath.Join(h.windowsDir(), "housekeeping.lock")
	if err := os.WriteFile(lock, []byte(strconv.Itoa(otherWindow(t))), 0o644); err != nil {
		t.Fatal(err)
	}
	if h.housekeeper() {
		t.Fatal("two windows keep house")
	}
}
