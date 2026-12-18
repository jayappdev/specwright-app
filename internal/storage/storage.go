// Package storage decides where a folder's Flow Studio files live.
//
// They always appear at <folder>/.codegen, so every part of the app (and
// the tool commands and instructions that name .codegen/...) works the
// same either way:
//
//   - "project": .codegen is a real folder in the project, which can be
//     committed and shared with the team (as before).
//   - "local": .codegen is a link (a symlink; a directory junction on
//     Windows, which needs no admin rights) to a folder of Flow Studio's
//     own on this computer, and git is told to ignore it through the
//     repository's local exclude file (.git/info/exclude), so the project
//     is left as it was: no files of Flow Studio's, no .gitignore change.
//
// Moving between the two keeps every file.
package storage

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/procutil"
)

// Name is the folder Flow Studio keeps a project's files in.
const Name = apphome.ProjectDirName

// Where a folder's files live.
const (
	None    = "none"    // no .codegen yet
	Project = "project" // a real folder in the project
	Local   = "local"   // a link to this computer's Flow Studio folder
)

// Home is the folder that holds the "local" project folders: the projects
// folder of Flow Studio's home (~/.flowwright/projects, or
// $FLOWWRIGHT_HOME/projects), or where an earlier version kept them until
// an admin moves them (internal/apphome).
func Home() (string, error) { return apphome.ProjectsDir(), nil }

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// LocalDir is where root's files go when kept on this computer: named
// after the folder, plus a hash of its full path so two folders with the
// same name do not share one.
func LocalDir(root string) (string, error) {
	h, err := Home()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	sum := sha1.Sum([]byte(abs))
	base := unsafeName.ReplaceAllString(filepath.Base(abs), "-")
	if base == "" || base == "." || base == "-" {
		base = "folder"
	}
	return filepath.Join(h, base+"-"+hex.EncodeToString(sum[:])[:10]), nil
}

// isLink: p is a symlink or a Windows junction.
func isLink(p string) bool {
	fi, err := os.Lstat(p)
	if err != nil {
		return false
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return true
	}
	if fi.Mode()&os.ModeIrregular != 0 { // a junction, as newer Go reports one
		_, err := os.Readlink(p)
		return err == nil
	}
	return false
}

// Mode tells where root's files are.
func Mode(root string) string {
	p := filepath.Join(root, Name)
	if isLink(p) {
		return Local
	}
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return Project
	}
	return None
}

// Target is the folder root's .codegen link leads to ("" when it is not a link).
func Target(root string) string {
	p := filepath.Join(root, Name)
	if !isLink(p) {
		return ""
	}
	t, err := os.Readlink(p)
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(root, t)
	}
	return filepath.Clean(t)
}

// Trusted says whether a .codegen link's target is one of Flow Studio's own
// folders (the projects folder or the shared library). A link from a cloned
// repository could lead anywhere, "/" included, and every file tool, agent
// and watcher counts a kept folder as part of the workspace, so any other
// target is refused rather than followed.
func Trusted(t string) bool {
	if t == "" {
		return false
	}
	real := t
	if r, err := filepath.EvalSymlinks(t); err == nil {
		real = r
	}
	for _, home := range []string{apphome.ProjectsDir(), apphome.LegacyProjects(), filepath.Join(apphome.Home(), "library")} {
		if home == "" {
			continue
		}
		h := filepath.Clean(home)
		if inside(h, real) {
			return true
		}
		if r, err := filepath.EvalSymlinks(h); err == nil && inside(r, real) {
			return true
		}
	}
	return false
}

// inside: p is root or under it.
func inside(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r)
}

// ErrUntrustedLink: a folder's .codegen is a link that leads outside Flow
// Studio's own folders.
var ErrUntrustedLink = errors.New("its .codegen is a link to a folder outside Flow Studio's own folders; remove the link and open the folder again")

// KeptDirs is where root's Flow Studio files really are, when kept on this
// computer: the folder .codegen leads to, and the folders its own links
// lead to (flows/, knowledge/ and tools/: the shared library,
// internal/library). Each counts as root's. Nil when .codegen is no link.
func KeptDirs(root string) []string {
	t := Target(root)
	if !Trusted(t) {
		return nil
	}
	out := []string{t}
	ents, _ := os.ReadDir(t)
	for _, e := range ents {
		p := filepath.Join(t, e.Name())
		if !isLink(p) {
			continue
		}
		if l, err := os.Readlink(p); err == nil {
			if !filepath.IsAbs(l) {
				l = filepath.Join(t, l)
			}
			if l = filepath.Clean(l); Trusted(l) {
				out = append(out, l)
			}
		}
	}
	return out
}

// Repair recreates the folder a .codegen link leads to when it is gone
// (Flow Studio's folder was cleared), so the project opens with fresh files
// instead of failing.
func Repair(root string) error {
	t := Target(root)
	if t == "" {
		return nil
	}
	if !Trusted(t) {
		return ErrUntrustedLink
	}
	if _, err := os.Stat(t); errors.Is(err, fs.ErrNotExist) {
		return os.MkdirAll(t, 0o755)
	}
	return nil
}

// MakeLocal keeps root's files on this computer: its .codegen folder (if
// any) moves to LocalDir and a link takes its place.
func MakeLocal(root string) (string, error) {
	switch Mode(root) {
	case Local:
		return Target(root), nil
	}
	dst, err := LocalDir(root)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(dst); err == nil {
		// left from an earlier time this folder was kept here: keep it
		// under another name rather than mix the two
		if err := os.Rename(dst, dst+".old-"+fmt.Sprint(os.Getpid())); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	src := filepath.Join(root, Name)
	if Mode(root) == Project {
		if err := move(src, dst); err != nil {
			return "", fmt.Errorf("moving %s: %w", Name, err)
		}
	} else if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	if err := link(dst, src); err != nil {
		// put the files back where they were
		_ = move(dst, src)
		return "", err
	}
	_ = os.WriteFile(filepath.Join(dst, ".flowwright-folder"), []byte(root+"\n"), 0o644)
	ignore(root, true)
	return dst, nil
}

// MakeProject keeps root's files in the project again: the link goes and
// the folder it led to moves back as .codegen.
func MakeProject(root string) error {
	if Mode(root) != Local {
		return nil
	}
	t := Target(root)
	at := filepath.Join(root, Name)
	if err := unlink(at); err != nil {
		return err
	}
	if t != "" {
		if _, err := os.Stat(t); err == nil {
			if err := move(t, at); err != nil {
				_ = link(t, at) // as it was
				return fmt.Errorf("moving the files back: %w", err)
			}
			_ = os.Remove(filepath.Join(at, ".flowwright-folder"))
		}
	}
	ignore(root, false)
	return nil
}

// move renames src to dst, or copies and then removes it across disks.
func move(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := fsutil.CopyTree(src, dst, nil); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

// link makes at lead to target: a symlink, or on Windows (where a symlink
// needs admin rights or developer mode) a directory junction.
func link(target, at string) error { return apphome.Link(target, at) }

// unlink removes the link itself, never what it leads to.
func unlink(at string) error {
	if !isLink(at) {
		return fmt.Errorf("%s is not a link", at)
	}
	return os.Remove(at)
}

const excludeLine = "/" + Name

// ignore adds .codegen to (or removes it from) the repository's local
// exclude file, which is not committed; nothing when root is not in git.
func ignore(root string, on bool) {
	out, err := procutil.Command("git", "-C", root, "rev-parse", "--git-path", "info/exclude").Output()
	if err != nil {
		return
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	b, _ := os.ReadFile(p)
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	has := false
	var keep []string
	for _, l := range lines {
		if strings.TrimSpace(l) == excludeLine {
			has = true
			continue
		}
		if l != "" || len(keep) > 0 {
			keep = append(keep, l)
		}
	}
	if on == has {
		return
	}
	if on {
		keep = append(keep, "# Flow Studio keeps this project's files on this computer", excludeLine)
	} else if n := len(keep); n > 0 && (strings.HasPrefix(keep[n-1], "# Flow Studio keeps") || strings.HasPrefix(keep[n-1], "# Workflow Studio keeps") || strings.HasPrefix(keep[n-1], "# FlowWright keeps")) {
		keep = keep[:n-1]
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	text := strings.Join(keep, "\n")
	if text != "" {
		text += "\n"
	}
	_ = os.WriteFile(p, []byte(text), 0o644)
}

// Ignored reports whether git ignores root's .codegen (for the tests and
// the screen that explains it).
func Ignored(root string) bool {
	return procutil.Command("git", "-C", root, "check-ignore", "-q", Name).Run() == nil
}
