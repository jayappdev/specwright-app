package core

import (
	"os"
	"path/filepath"
	"slices"
)

// maxReadDirs caps the folders one prompt opens to the agent.
const maxReadDirs = 32

// readDirs keeps the folders of a conversation's sources the agent cannot
// already read: existing absolute folders outside the project, once each,
// never the filesystem root.
func (h *Hub) readDirs(dirs []string) []string {
	var out []string
	for _, d := range dirs {
		if d == "" || !filepath.IsAbs(d) {
			continue // relative: inside the project
		}
		d = filepath.Clean(d)
		if d == filepath.Dir(d) || h.insideProject(d) || slices.Contains(out, d) {
			continue
		}
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			continue
		}
		if out = append(out, d); len(out) == maxReadDirs {
			break
		}
	}
	return out
}
