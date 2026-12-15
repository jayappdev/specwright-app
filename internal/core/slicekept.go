package core

// Next slice keeps its changes (keepChanges, tracks.go). An agent that
// could not make a slice compile rolled its changes back, so every slice
// ended unchanged and nothing was committed. The prompt says to keep
// them; this notices when a run ends with its slice not done and the
// project's code as it was before the run, and says so.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/workflow"
)

// codeState fingerprints the project's changes not committed yet, the
// work's documents and the app's own folders left out ("" outside git).
func codeState(dir, docs string) string {
	if _, err := git(dir, "rev-parse", "--is-inside-work-tree"); err != nil {
		return ""
	}
	// the app's own folders: its state, and the persona records a run keeps
	paths := []string{"--", ".", ":(exclude)" + apphome.ProjectDirName, ":(exclude).fetch", ":(exclude).specify"}
	if docs != "" {
		paths = append(paths, ":(exclude)"+docs)
	}
	st, err := git(dir, append([]string{"status", "--porcelain", "--untracked-files=all"}, paths...)...)
	if err != nil {
		return ""
	}
	diff, _ := git(dir, append([]string{"diff", "HEAD"}, paths...)...)
	sum := sha256.Sum256(append(st, diff...))
	return hex.EncodeToString(sum[:])
}

// watchSliceChanges notes the code before a run of Next slice; the
// function it returns, called once the run is over, says when the slice
// is not done and the code is as it was.
func (h *Hub) watchSliceChanges(dir, stepID string) func() {
	h.mu.RLock()
	t := workflow.TrackByID(workflow.TrackOf(h.wf.ID))
	h.mu.RUnlock()
	if t == nil || t.Folder == "" {
		return nil
	}
	before := codeState(dir, t.Folder)
	if before == "" {
		return nil
	}
	return func() {
		if codeState(dir, t.Folder) != before {
			return
		}
		p, err := h.SliceProgress()
		if err != nil || p.Folder == "" {
			return
		}
		n := lastLoggedSlice(filepath.Join(dir, filepath.FromSlash(p.Folder)))
		for _, s := range p.Slices {
			if s.N == n && !s.Done {
				h.Bus.Publish(bus.Event{Type: "slice.unchanged", Step: stepID,
					Summary: fmt.Sprintf("Next slice ended with S%d %s not done and the code as it was before: it may have rolled its changes back. Its changes should stay, even when they do not build: see slices-log.md, then run Next slice again.", s.N, s.Name)})
				return
			}
		}
	}
}
