// Package fsutil holds the file helpers that several packages used to keep
// private copies of: copying a file or a folder and writing a file so that
// a crash leaves either the old or the new content, never half of it.
package fsutil

import (
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// CopyFile copies the file at from to a new file at to, with permissions
// perm plus owner read and write. It fails if to exists: every caller
// copies into a fresh place, and refusing to overwrite keeps a mistake in
// the destination from destroying something.
func CopyFile(from, to string, perm fs.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm.Perm()|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// CopyTree copies the folder src to dst, which should not exist yet.
// Folders keep their permissions plus owner access, symbolic links are
// copied as links (not followed), and sockets, pipes and devices are left
// out. skip, when not nil, is asked about each path relative to src;
// a skipped folder is left out with everything in it.
func CopyTree(src, dst string, skip func(rel string, d fs.DirEntry) bool) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if skip != nil && rel != "." && skip(rel, d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		out := filepath.Join(dst, rel)
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		switch mode := info.Mode(); {
		case mode&fs.ModeSymlink != 0:
			t, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(t, out)
		case mode.IsDir():
			return os.MkdirAll(out, mode.Perm()|0o700)
		case mode.IsRegular():
			return CopyFile(p, out, mode.Perm())
		}
		return nil
	})
}

// WriteFileAtomic writes data to path through a temporary file in the same
// folder and a rename, so a reader or a crash sees the old content or the
// new, never part of it. The folder must exist. The temporary file has a
// unique name, so two writers to one path do not trip over each other.
func WriteFileAtomic(path string, data []byte, perm fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	// Some file systems (network shares, FAT) refuse a mode change; the
	// content still matters more than the mode, so the write goes on.
	_ = tmp.Chmod(perm)
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := Replace(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// WriteJSON writes v to path as indented JSON with a final newline, through
// WriteFileAtomic.
func WriteJSON(path string, v any, perm fs.FileMode) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, append(b, '\n'), perm)
}

// Under is the absolute path p names when read from folder root: p itself
// when absolute, else p joined to root. On Windows a path such as \etc\x
// (or /etc/x) is not absolute, having no drive, but it still means the
// root of root's drive, not a folder inside root; joining it to root would
// make a path outside the folder look inside it.
func Under(root, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	if vol := filepath.VolumeName(root); vol != "" && Rooted(p) {
		return filepath.Clean(vol + filepath.FromSlash(p))
	}
	return filepath.Join(root, filepath.FromSlash(p))
}

// Rooted reports whether p is absolute or starts at a drive's root (/x or
// \x, which Windows does not count as absolute): never a path relative to
// a folder.
func Rooted(p string) bool {
	return filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`)
}

// IsNetworkPath says whether p names a network location: a UNC path
// (\\server\share, //server/share), a device or long path (\\?\, \\.\),
// or a file: URL with a host. On Windows, merely opening or stat-ing one
// makes the system sign in to that server with the person's Windows
// login, which sends a hash of it that can be cracked or relayed. So paths
// that come from files, AI answers or other people are refused when they
// are network paths, whatever OS this is.
func IsNetworkPath(p string) bool {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(strings.ToLower(p), "file:") {
		rest := p[len("file:"):]
		return strings.HasPrefix(rest, "////") || strings.HasPrefix(rest, `\\`) ||
			(strings.HasPrefix(rest, "//") && !strings.HasPrefix(rest, "///") && len(rest) > 2)
	}
	return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") || strings.HasPrefix(p, `\/`) || strings.HasPrefix(p, `/\`)
}
