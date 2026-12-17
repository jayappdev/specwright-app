package core

// Several Flow Studio windows, one folder each. Each main window is its own
// process. A window claims the folder it opens (a small file in the store
// folder, windows/<hash>.lock, holding its process id), so:
//
//   - a folder is open in one window only: opening it again brings that
//     window forward instead (a <hash>.focus file it looks for);
//   - that folder's schedules and triggers run once, in its window;
//   - the store-wide housekeeping (auto-archive) runs in one window.
//
// Runner windows (runner.go) claim nothing: they leave all of this to the
// main window.

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/store"
)

type windowState struct {
	start     string // Options.StartFolder
	newWindow bool   // Options.NewWindow
	// OnFocus brings this window forward (set by the desktop app)
	OnFocus func()
}

// ErrOpenElsewhere: the folder is open in another Flow Studio window, which
// was asked to come forward.
type ErrOpenElsewhere struct{ Folder string }

func (e ErrOpenElsewhere) Error() string {
	return filepath.Base(e.Folder) + " is open in another Flow Studio window, which is now in front. A folder opens in one window at a time."
}

func (h *Hub) windowsDir() string { return filepath.Join(h.Store.Dir(), "windows") }

// folderClaim is the claim file for a folder.
func (h *Hub) folderClaim(abs string) string {
	sum := sha1.Sum([]byte(filepath.Clean(abs)))
	return filepath.Join(h.windowsDir(), hex.EncodeToString(sum[:8])+".lock")
}

func focusFile(claim string) string { return strings.TrimSuffix(claim, ".lock") + ".focus" }

// claimFolder claims abs for this window. It answers the claim held until
// now and the new one (the same when nothing changes, and both "" in a
// runner window).
func (h *Hub) claimFolder(abs string) (old, claimed string, err error) {
	if h.runnerFlow != "" || h.headless {
		return "", "", nil
	}
	h.mu.RLock()
	old = h.folderLock
	h.mu.RUnlock()
	claimed = h.folderClaim(abs)
	if claimed == old {
		return old, claimed, nil
	}
	owner, err := store.Claim(claimed)
	if err != nil {
		// cannot tell: open it, as before windows were counted
		return old, old, nil
	}
	if owner != 0 {
		h.askFocus(claimed)
		return old, old, ErrOpenElsewhere{Folder: abs}
	}
	return old, claimed, nil
}

// askFocus asks the window holding claim to come forward.
func (h *Hub) askFocus(claim string) {
	_ = os.WriteFile(focusFile(claim), []byte(time.Now().Format(time.RFC3339)), 0o644)
}

// focusLoop brings this window forward when another one asks.
func (h *Hub) focusLoop() {
	t := time.NewTicker(700 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-t.C:
			h.mu.RLock()
			lock, focus := h.folderLock, h.win.OnFocus
			h.mu.RUnlock()
			if lock == "" {
				continue
			}
			if err := os.Remove(focusFile(lock)); err == nil && focus != nil {
				focus()
			}
		}
	}
}

// SetOnFocus sets how this window comes forward.
func (h *Hub) SetOnFocus(f func()) {
	h.mu.Lock()
	h.win.OnFocus = f
	h.mu.Unlock()
}

// housekeeper: this window does the store-wide housekeeping (the first
// main window to ask, until it closes).
func (h *Hub) housekeeper() bool {
	if h.runnerFlow != "" {
		return false
	}
	owner, err := store.Claim(filepath.Join(h.windowsDir(), "housekeeping.lock"))
	return err == nil && owner == 0
}

func (h *Hub) releaseClaims() {
	h.mu.Lock()
	lock := h.folderLock
	h.folderLock = ""
	h.mu.Unlock()
	if lock != "" {
		store.Release(lock)
		_ = os.Remove(focusFile(lock))
	}
	store.Release(filepath.Join(h.windowsDir(), "housekeeping.lock"))
	store.Release(h.appClaim())
}

// NewWindowResult says what OpenNewWindow did.
type NewWindowResult struct {
	// Focused: the folder was open in another window, which came forward
	Focused bool   `json:"focused"`
	Name    string `json:"name,omitempty"`
}

// windowCommand is the command that opens a main window on folder ("" =
// a new window with no folder).
func (h *Hub) windowCommand(exe, folder string) *exec.Cmd {
	h.mu.RLock()
	token, agentName, model := h.token, h.agentName, h.model
	h.mu.RUnlock()
	args := []string{"window"}
	if folder != "" {
		args = append(args, "--folder", folder)
	}
	if token != "" { // a token typed for this session only goes along with its agent
		args = append(args, "--agent", agentName)
		if model != "" {
			args = append(args, "--model", model)
		}
	}
	cmd := procutil.Command(exe, args...)
	cmd.Env = os.Environ()
	if token != "" {
		cmd.Env = append(cmd.Env, RunnerTokenEnv+"="+token)
	}
	detach(cmd) // it lives on when this window closes
	return cmd
}

// OpenNewWindow opens folder in a new Flow Studio window ("" = a window
// with no folder yet). A folder already open in a window brings that
// window forward instead.
func (h *Hub) OpenNewWindow(folder string) (NewWindowResult, error) {
	if folder != "" {
		abs, err := filepath.Abs(apphome.ExpandHome(folder))
		if err != nil {
			return NewWindowResult{}, err
		}
		if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
			return NewWindowResult{}, fmt.Errorf("%s is not a folder", folder)
		}
		claim := h.folderClaim(abs)
		h.mu.RLock()
		mine := claim == h.folderLock
		h.mu.RUnlock()
		if mine {
			return NewWindowResult{}, errors.New(filepath.Base(abs) + " is open in this window")
		}
		if pid := store.Owner(claim); pid != 0 && pid != os.Getpid() && store.AppAlive(pid) {
			h.askFocus(claim)
			return NewWindowResult{Focused: true, Name: filepath.Base(abs)}, nil
		}
		folder = abs
	}
	exe, err := os.Executable()
	if err != nil {
		return NewWindowResult{}, err
	}
	cmd := h.windowCommand(exe, folder)
	if err := cmd.Start(); err != nil {
		return NewWindowResult{}, fmt.Errorf("could not open a new window: %v", err)
	}
	go func() { _ = cmd.Wait() }() // reap it when it closes
	return NewWindowResult{Name: filepath.Base(folder)}, nil
}
