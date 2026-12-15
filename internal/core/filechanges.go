package core

// The file preview's Changes tab: a file of the workspace against git's
// last commit (HEAD), side by side, or, while a piece of work of an
// existing project is open, against the commit it started from (its
// start.json, codechanges.go): its steps commit as they go, and what they
// changed would not show against HEAD. A file new since then shows all
// added.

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
	base := h.fileChangesBase(repo)
	d.Since = map[bool]string{true: "the last commit", false: "this work started"}[base == "HEAD"]
	if _, err := git(repo, "cat-file", "-e", base+":./"+rel); err != nil {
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
	out, err := git(repo, "diff", "--histogram", "--no-color", "--no-ext-diff", "-U"+strconv.Itoa(maxLines), base, "--", "./"+rel)
	if err != nil {
		return d, err
	}
	d.Rows, d.Binary, d.Note = parseUnified(string(out))
	if len(d.Rows) == 0 && !d.Binary {
		d.Note = "No changes since " + d.Since + "."
	}
	return d, nil
}

// fileChangesBase: what a file of repo is compared with: the open piece
// of work's starting commit when it is in that repository, else HEAD.
func (h *Hub) fileChangesBase(repo string) string {
	dir, _, work, err := h.workDirs("")
	if err != nil {
		return "HEAD"
	}
	start, since := workStart(dir, work)
	if since != "start" || !hashRE.MatchString(start.Commit) {
		return "HEAD"
	}
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil || strings.TrimSpace(string(top)) != repo {
		return "HEAD"
	}
	if _, err := git(repo, "cat-file", "-e", start.Commit+"^{commit}"); err != nil {
		return "HEAD"
	}
	return start.Commit
}
