package core

// The Hub's side of the libraries service (libraries.go, skillfiles.go,
// skillversions.go): the methods the app binds, which hand over to h.lib,
// and the view of the open project the service reads.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/workflow"
)

// --- the open project, as the libraries service sees it ---------------------

// openProject is the open project's root ("" when none) and profile.
func (h *Hub) openProject() (string, *workflow.Profile) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.root, h.profile
}

// renameLibraryID keeps a renamed project library selected in the profile.
func (h *Hub) renameLibraryID(oldID, newID string) {
	h.mu.Lock()
	np := *h.profile
	np.Project = append([]string(nil), np.Project...)
	for i, id := range np.Project {
		if id == oldID {
			np.Project[i] = newID
		}
	}
	h.mu.Unlock()
	_ = h.SaveProfile(np)
}

// --- the façade -------------------------------------------------------------

func (h *Hub) ManagedLibraries() []extension.ManagedLibrary { return h.lib.ManagedLibraries() }
func (h *Hub) SaveManagedLibrary(name, desc, content string) ([]workflow.Library, error) {
	return h.lib.SaveManagedLibrary(name, desc, content)
}
func (h *Hub) SaveManagedLibraryFile(name, file, content, oldFile string) ([]workflow.Library, error) {
	return h.lib.SaveManagedLibraryFile(name, file, content, oldFile)
}
func (h *Hub) DeleteManagedLibraryFile(name, file string) ([]workflow.Library, error) {
	return h.lib.DeleteManagedLibraryFile(name, file)
}
func (h *Hub) DeleteManagedLibrary(name string) ([]workflow.Library, error) {
	return h.lib.DeleteManagedLibrary(name)
}
func (h *Hub) Libraries() ([]workflow.Library, error) { return h.lib.Libraries() }
func (h *Hub) SaveProjectLibrary(r LibrarySave) ([]workflow.Library, error) {
	return h.lib.SaveProjectLibrary(r)
}
func (h *Hub) DeleteProjectLibrary(path string) ([]workflow.Library, error) {
	return h.lib.DeleteProjectLibrary(path)
}
func (h *Hub) SaveSkillFile(r SkillFileSave) ([]workflow.Library, error) {
	return h.lib.SaveSkillFile(r)
}
func (h *Hub) DeleteSkillFile(skill, file string) ([]workflow.Library, error) {
	return h.lib.DeleteSkillFile(skill, file)
}
func (h *Hub) SkillVersions(name string) (SkillVersionList, error) { return h.lib.SkillVersions(name) }
func (h *Hub) SaveSkillVersion(name, version, note string) (SkillVersionList, error) {
	return h.lib.SaveSkillVersion(name, version, note)
}
func (h *Hub) UseSkillVersion(name, version string) (SkillVersionList, error) {
	return h.lib.UseSkillVersion(name, version)
}
func (h *Hub) DeleteSkillVersion(name, version string) (SkillVersionList, error) {
	return h.lib.DeleteSkillVersion(name, version)
}

// for the Hub's own code (GitHub import, library zips, runs, feedback)
func (h *Hub) libsFor(root string, p *workflow.Profile) []workflow.Library {
	return h.lib.libsFor(root, p)
}
func (h *Hub) recordSkillVersion(root, name, version, source string) {
	h.lib.recordSkillVersion(root, name, version, source)
}
func (h *Hub) projectSkill(root, name string) (workflow.Library, error) {
	return h.lib.projectSkill(root, name)
}

// prepareLibraries syncs corporate libraries before a run starts and lets
// the watcher see the copies now, so they are never counted as the run's
// file changes.
func (h *Hub) prepareLibraries() {
	h.mu.RLock()
	root, p, w := h.root, h.profile, h.watcher
	h.mu.RUnlock()
	if root == "" {
		return
	}
	_ = h.lib.syncGlobalLibraries(root, p)
	if w != nil {
		if ch := w.Poll(); len(ch) > 0 {
			h.onFiles(ch)
		}
	}
}

// --- Workflow Studio's trash -------------------------------------------------------

// toTrash moves a file or folder into Workflow Studio's trash (recoverable).
func (h *Hub) toTrash(abs string) error {
	return moveToTrash(filepath.Join(h.Store.Dir(), "trash"), abs)
}

// moveToTrash moves abs into a time-stamped folder under trash.
func moveToTrash(trash, abs string) error {
	if _, err := os.Stat(abs); err != nil {
		return err
	}
	dir := filepath.Join(trash, time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	dst := filepath.Join(dir, filepath.Base(abs))
	for i := 2; ; i++ {
		if _, err := os.Stat(dst); errors.Is(err, os.ErrNotExist) {
			break
		}
		dst = filepath.Join(dir, fmt.Sprintf("%s-%d", filepath.Base(abs), i))
	}
	return os.Rename(abs, dst)
}
