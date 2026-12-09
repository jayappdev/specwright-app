package core

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A file or folder from outside the project, added to a knowledge base, is
// copied into the project when the knowledge base is saved: indexing reads
// the copy, so removing or moving the original changes nothing, and the
// project carries it (to another computer, to the team through git). The
// source keeps where it came from (args "from").

// kbCopyDir: the copies of one knowledge base. Not its index folder, which
// each indexing rebuilds; the dot keeps it apart from every id.
func kbCopyDir(root, id string) string {
	return filepath.Join(root, filepath.FromSlash(kbDir), ".sources", id)
}

// limits of one copy
const (
	kbCopyMaxBytes = 200 << 20
	kbCopyMaxFiles = 20000
)

// kbCopyIn copies abs (a file or a folder) into the knowledge base's copies
// and returns its project path (with /).
func kbCopyIn(root, id, abs string) (string, error) {
	fi, err := os.Stat(abs)
	if err != nil {
		return "", errors.New("not found")
	}
	if fi.IsDir() { // within the limits before anything is written
		var size int64
		files := 0
		err := filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && p != abs && kbSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			if d.Type().IsRegular() {
				if info, err := d.Info(); err == nil {
					size += info.Size()
				}
				files++
			}
			if size > kbCopyMaxBytes || files > kbCopyMaxFiles {
				return errTooBig
			}
			return nil
		})
		if errors.Is(err, errTooBig) {
			return "", fmt.Errorf("too large to copy into the project (over %d files or %d MB): pick a smaller folder", kbCopyMaxFiles, kbCopyMaxBytes>>20)
		}
	} else if fi.Size() > kbCopyMaxBytes {
		return "", fmt.Errorf("too large to copy into the project (over %d MB)", kbCopyMaxBytes>>20)
	}
	dir := kbCopyDir(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := freeName(dir, fi.Name())
	if fi.IsDir() {
		err = copyTree(abs, dst)
	} else {
		err = copyFile(abs, dst, fi.Mode())
	}
	if err != nil {
		_ = os.RemoveAll(dst)
		return "", fmt.Errorf("could not copy it into the project: %v", err)
	}
	rel, _ := filepath.Rel(root, dst)
	return filepath.ToSlash(rel), nil
}

var errTooBig = errors.New("too big")

// freeName: dir/name, or dir/name-2.ext … when that is taken
func freeName(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Lstat(p); err != nil {
		return p
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 2; ; n++ {
		p = filepath.Join(dir, stem+"-"+strconv.Itoa(n)+ext)
		if _, err := os.Lstat(p); err != nil {
			return p
		}
	}
}

// copyTree copies the regular files of src (links are not followed; the
// folders indexing skips are left out).
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable: left out, as indexing would
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			if p != src && kbSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return os.MkdirAll(to, 0o755)
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return nil
			}
			return copyFile(p, to, info.Mode())
		}
		return nil
	})
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm()|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// kbAdoptOutside copies kb's files and folders from outside the project
// into it (a knowledge base saved before copies were made); it reports a
// change. One that is gone is left as it is: indexing reports it.
func kbAdoptOutside(root string, kb *KnowledgeBase) bool {
	changed := false
	for i, s := range kb.Sources {
		if s.Kind != "file" && s.Kind != "folder" {
			continue
		}
		abs, outside, err := kbSourcePath(root, s.Value)
		if err != nil || !outside {
			continue
		}
		if rel, err := kbCopyIn(root, kb.ID, abs); err == nil {
			kb.Sources[i].Value, kb.Sources[i].Args = rel, map[string]string{"from": abs}
			changed = true
		}
	}
	return changed
}

// kbDropUnusedCopies moves to the trash the copies a knowledge base no
// longer has as sources (removed in the editor).
func (h *Hub) kbDropUnusedCopies(root string, kb KnowledgeBase) {
	dir := kbCopyDir(root, kb.ID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	used := map[string]bool{}
	for _, s := range kb.Sources {
		if s.Kind == "file" || s.Kind == "folder" {
			used[filepath.Clean(filepath.Join(root, filepath.FromSlash(s.Value)))] = true
		}
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if !used[p] {
			_ = h.toTrash(p)
		}
	}
}
