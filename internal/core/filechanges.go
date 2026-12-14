package core

// The file preview's Changes tab: a file of the workspace against git's
// last commit (HEAD), side by side. What a step changed and has not been
// committed yet shows there; a file new since then shows all added.

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// FileChanges is a workspace file's uncommitted changes, before and after.
func (h *Hub) FileChanges(path string) (FileDiff, error) {
	root, err := h.need()
	if err != nil {
		return FileDiff{}, err
	}
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(root, filepath.FromSlash(path))
	}
	abs = filepath.Clean(abs)
	if r, err := filepath.Rel(root, abs); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return FileDiff{}, errors.New("not a file of the workspace: " + path)
	}
	d := FileDiff{Path: filepath.ToSlash(path)}
	top, err := git(filepath.Dir(abs), "rev-parse", "--show-toplevel")
	if err != nil {
		d.Note = "This file is not in a git repository, so there is nothing to compare it with."
		return d, nil
	}
	repo := strings.TrimSpace(string(top))
	if real, err := filepath.EvalSymlinks(abs); err == nil { // git names the real path (/private/tmp on macOS)
		abs = real
	}
	rel, err := filepath.Rel(repo, abs)
	if err != nil {
		return d, err
	}
	rel = filepath.ToSlash(rel)
	if _, err := git(repo, "cat-file", "-e", "HEAD:./"+rel); err != nil {
		// not in the last commit: all of it is new
		b, err := os.ReadFile(abs)
		if err != nil {
			return d, err
		}
		if isBinary(b) {
			d.Binary, d.Note = true, "A binary file: it cannot be shown line by line."
			return d, nil
		}
		var ops []DiffRow
		for _, s := range splitLines(string(b)) {
			ops = append(ops, DiffRow{Op: "add", Right: s})
		}
		d.Rows, d.Note = pairRows(ops)
		return d, nil
	}
	out, err := git(repo, "diff", "--histogram", "--no-color", "--no-ext-diff", "-U"+strconv.Itoa(maxLines), "HEAD", "--", "./"+rel)
	if err != nil {
		return d, err
	}
	d.Rows, d.Binary, d.Note = parseUnified(string(out))
	if len(d.Rows) == 0 && !d.Binary {
		d.Note = "No changes since the last commit."
	}
	return d, nil
}
