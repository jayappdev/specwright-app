// Package sqlitex names SQLite database files safely.
//
// The driver reads its name as a URI: a "#" in a folder's name starts a
// fragment and a "?" a query, so "file:/a/my#proj/x.db" opened "/a/my".
// Every database under such a folder opened that one misplaced file.
package sqlitex

import (
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// DSN is the driver's name for the file at path p, escaped, with the
// given pragmas ("_pragma=busy_timeout(5000)&…"; "" for none).
func DSN(p, pragmas string) string {
	s := filepath.ToSlash(p)
	if !strings.HasPrefix(s, "/") {
		s = "/" + s // C:/x
	}
	u := url.URL{Scheme: "file", Path: s, RawQuery: pragmas}
	return u.String()
}

// Misplaced is where an unescaped name for p opened the file: p cut at its
// first "#" or "?" ("" when p has neither).
func Misplaced(p string) string {
	i := strings.IndexAny(p, "#?")
	if i < 0 {
		return ""
	}
	return p[:i]
}

// Adopt copies the misplaced file into p when p does not exist yet, so a
// database of the person's data (history, memory) keeps what was saved
// before the fix. The misplaced file is left alone: other databases may
// share it. Rebuildable indexes need not adopt.
func Adopt(p string) error {
	old := Misplaced(p)
	if old == "" {
		return nil
	}
	if _, err := os.Stat(p); err == nil || !os.IsNotExist(err) {
		return nil
	}
	fi, err := os.Stat(old)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	for _, sfx := range []string{"", "-wal"} { // the WAL holds what is not checkpointed yet
		if err := copyFile(old+sfx, p+sfx); err != nil && !(sfx != "" && os.IsNotExist(err)) {
			_ = os.Remove(p)
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
