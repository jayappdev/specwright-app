package core

// Workflow Studio's home (~/.flowwright): where the app keeps its own files, and
// the admin-only move from where earlier versions kept them
// (internal/apphome). The move runs at start, before the data folder is
// opened, and only when no other Workflow Studio window uses it: each window
// claims windows/app-<pid>.lock in the data folder while it runs.

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/store"
)

// HomeStatus is Workflow Studio's home as the Admin screen shows it.
type HomeStatus struct {
	apphome.Status
	// InUse: the data folder this app has open (another one when it was
	// started with its own, e.g. the dev server)
	InUse string `json:"inUse"`
	// CanMove: admin mode is unlocked, so the move can be asked for
	CanMove bool `json:"canMove"`
}

// moveHome carries out a move an admin asked for; failures are logged and
// shown on the Admin screen, and the app starts with the folders as they are.
func moveHome() {
	err := apphome.Move(dataInUse, func(l string) { log.Print("Workflow Studio home: " + l) })
	if err != nil {
		log.Printf("Workflow Studio home: the move did not happen: %v", err)
	}
}

// dataInUse: another running Workflow Studio has claimed the data folder.
func dataInUse(dir string) bool {
	locks, _ := filepath.Glob(filepath.Join(dir, "windows", "*.lock"))
	me := os.Getpid()
	for _, l := range locks {
		if pid := store.Owner(l); pid > 0 && pid != me && store.AppAlive(pid) {
			return true
		}
	}
	return false
}

// appClaim is this window's claim on the data folder.
func (h *Hub) appClaim() string {
	return filepath.Join(h.windowsDir(), fmt.Sprintf("app-%d.lock", os.Getpid()))
}

// FlowWrightHome says where Workflow Studio keeps its files and whether a move
// to ~/.flowwright is due.
func (h *Hub) FlowWrightHome() HomeStatus {
	return HomeStatus{Status: apphome.Current(), InUse: h.Store.Dir(), CanMove: h.admin.unlocked()}
}

// RequestHomeMove asks for Workflow Studio's files to move to its home at the
// next start (admin only).
func (h *Hub) RequestHomeMove() (HomeStatus, error) {
	_, name, err := h.admin.adminKey()
	if err != nil {
		return h.FlowWrightHome(), errors.New("unlock admin mode to move Workflow Studio's files")
	}
	if strings.TrimSpace(name) == "" {
		name = "an admin"
	}
	if err := apphome.RequestMove(apphome.Request{By: name, At: time.Now()}); err != nil {
		return h.FlowWrightHome(), err
	}
	return h.FlowWrightHome(), nil
}

// CancelHomeMove withdraws the request (admin only).
func (h *Hub) CancelHomeMove() (HomeStatus, error) {
	if _, _, err := h.admin.adminKey(); err != nil {
		return h.FlowWrightHome(), errors.New("unlock admin mode to change the move")
	}
	return h.FlowWrightHome(), apphome.CancelMove()
}

// notFlowWrightsOwn refuses a project folder inside Workflow Studio's own
// folders (its home, its data folder, where earlier versions kept them):
// the Spec workflow, its tools and the code always work in a folder of the
// person's, never in Workflow Studio's.
func notFlowWrightsOwn(dir, dataDir string) error {
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	d := real(dir)
	for _, own := range []string{apphome.Home(), apphome.DataDir(), apphome.ProjectsDir(), apphome.LegacyData(), apphome.LegacyProjects(), dataDir} {
		if own == "" {
			continue
		}
		if r, err := filepath.Rel(real(own), d); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%s is inside Workflow Studio's own folder (%s), which keeps its history and settings. "+
				"Open your project's folder instead, or make one elsewhere (for example ~/projects/my-app); "+
				"Spec Kit, the specs and the code go there", dir, own)
		}
	}
	return nil
}
