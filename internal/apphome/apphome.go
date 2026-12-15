// Package apphome decides where Workflow Studio keeps its own files, and moves
// them there from where earlier versions kept them.
//
// The home is fixed: $HOME/.flowwright (or $FLOWWRIGHT_HOME: another disk,
// a test). It holds:
//
//   - data/: the app's data (history, settings, keys, the Spec Kit
//     download, managed tools, …): store.DefaultDir
//   - projects/: the projects whose files are kept on this computer only
//     (internal/storage)
//
// Earlier versions kept them in <user config>/codegen and
// <user config>/FlowWright/projects. An install that has those keeps using
// them until an admin moves them (RequestMove, then Move at the next start,
// before anything is opened), so nothing moves under anyone by surprise. A
// new install starts in the home.
//
// This is Workflow Studio's own data only; users' projects never move.
package apphome

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// test hooks
var (
	homeDir   = os.UserHomeDir
	configDir = os.UserConfigDir
	now       = time.Now
)

// Home is Workflow Studio's home folder: $FLOWWRIGHT_HOME, else ~/.flowwright.
func Home() string {
	if v := os.Getenv("FLOWWRIGHT_HOME"); v != "" {
		return v
	}
	h, err := homeDir()
	if err != nil || h == "" {
		return filepath.Join(os.TempDir(), ".flowwright")
	}
	return filepath.Join(h, ".flowwright")
}

// LegacyData and LegacyProjects are where earlier versions kept the data
// and the on-this-computer projects ("" when there is no config folder, or
// FLOWWRIGHT_HOME is set: then there is nothing earlier to use).
func LegacyData() string     { return legacy("codegen") }
func LegacyProjects() string { return legacy(filepath.Join("FlowWright", "projects")) }

func legacy(rel string) string {
	if os.Getenv("FLOWWRIGHT_HOME") != "" {
		return ""
	}
	c, err := configDir()
	if err != nil || c == "" {
		return ""
	}
	return filepath.Join(c, rel)
}

// DataDir is the app's data folder in use: the home's, or the earlier one
// while it has not been moved.
func DataDir() string { return pick(filepath.Join(Home(), "data"), LegacyData()) }

// ProjectsDir is the folder of the on-this-computer projects in use.
func ProjectsDir() string { return pick(filepath.Join(Home(), "projects"), LegacyProjects()) }

// pick: the home's folder when it exists, else an earlier one that does
// (and is a folder of its own, not the link a move left), else the home's.
func pick(home, old string) string {
	if exists(home) {
		return home
	}
	if old != "" && exists(old) && !IsLink(old) {
		return old
	}
	return home
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Status says where Workflow Studio's files are and whether a move is due.
type Status struct {
	Home     string `json:"home"`
	Data     string `json:"data"`     // the data folder in use
	Projects string `json:"projects"` // the on-this-computer projects folder in use
	// Legacy: data or projects are still where an earlier version kept
	// them (an admin can move them to Home)
	Legacy bool `json:"legacy"`
	// Requested: a move waits for the next start (by whom, when)
	Requested *Request `json:"requested,omitempty"`
	// Moved: the last move (its backups); LastError: why the last try failed
	Moved     *Moved `json:"moved,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

// Request is an admin's request to move the files at the next start.
type Request struct {
	By  string    `json:"by"`
	At  time.Time `json:"at"`
	Key string    `json:"key,omitempty"` // the admin key's id
}

// Moved records a finished move.
type Moved struct {
	At      time.Time         `json:"at"`
	Backups map[string]string `json:"backups"` // the earlier folder -> where it was kept
}

func requestFile() string { return filepath.Join(Home(), "move-request.json") }
func movedFile() string   { return filepath.Join(Home(), "moved.json") }
func errorFile() string   { return filepath.Join(Home(), "move-error.txt") }

// Current reports where the files are now.
func Current() Status {
	st := Status{Home: Home(), Data: DataDir(), Projects: ProjectsDir()}
	st.Legacy = st.Data != filepath.Join(st.Home, "data") || st.Projects != filepath.Join(st.Home, "projects")
	var r Request
	if readJSON(requestFile(), &r) == nil {
		st.Requested = &r
	}
	var m Moved
	if readJSON(movedFile(), &m) == nil {
		st.Moved = &m
	}
	if b, err := os.ReadFile(errorFile()); err == nil {
		st.LastError = strings.TrimSpace(string(b))
	}
	return st
}

// RequestMove asks for the move at the next start. The caller checks that
// an admin asked.
func RequestMove(r Request) error {
	if !Current().Legacy {
		return errors.New("Workflow Studio's files are already in " + Home())
	}
	if err := os.MkdirAll(Home(), 0o700); err != nil {
		return err
	}
	_ = os.Remove(errorFile())
	return writeJSON(requestFile(), r)
}

// CancelMove withdraws a request.
func CancelMove() error {
	if err := os.Remove(requestFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// ErrInUse: another Workflow Studio is running with the earlier folders.
var ErrInUse = errors.New("another Workflow Studio window is open: close every Workflow Studio window, then start it again to move its files")

// Move carries out a requested move; it does nothing without a request.
// Call it at start, before the data folder is opened. inUse reports
// whether another Workflow Studio uses the data folder (its windows' claims).
// A failure leaves the earlier folders in use and the request in place,
// and is kept for Current to show.
func Move(inUse func(dataDir string) bool, log func(string)) error {
	if log == nil {
		log = func(string) {}
	}
	if readJSON(requestFile(), &Request{}) != nil {
		return nil
	}
	st := Current()
	if !st.Legacy {
		_ = os.Remove(requestFile())
		return nil
	}
	fail := func(err error) error {
		_ = os.WriteFile(errorFile(), []byte(now().Format(time.RFC3339)+": "+err.Error()+"\n"), 0o600)
		return err
	}
	if inUse != nil && inUse(st.Data) {
		return fail(ErrInUse)
	}
	backups := map[string]string{}
	for _, m := range []struct{ from, to string }{{st.Data, filepath.Join(st.Home, "data")}, {st.Projects, filepath.Join(st.Home, "projects")}} {
		if m.from == m.to || !exists(m.from) {
			continue
		}
		log("Moving " + m.from + " to " + m.to)
		b, err := moveTree(m.from, m.to)
		if err != nil {
			return fail(err)
		}
		backups[m.from] = b
	}
	_ = os.Remove(errorFile())
	_ = os.Remove(requestFile())
	return writeJSON(movedFile(), Moved{At: now(), Backups: backups})
}

// moveTree copies from to to, checks the copy, keeps from as a backup
// (from.moved-<time>) and leaves a link at from to the new folder, so
// earlier versions and links to the old path still find the files. It
// returns the backup's path.
func moveTree(from, to string) (string, error) {
	if exists(to) {
		return "", fmt.Errorf("%s already exists; move or remove it first", to)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return "", err
	}
	tmp := to + ".moving"
	_ = os.RemoveAll(tmp)
	if err := copyTree(from, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return "", fmt.Errorf("copying %s: %w", from, err)
	}
	if err := sameTree(from, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return "", fmt.Errorf("checking the copy of %s: %w", from, err)
	}
	if err := os.Rename(tmp, to); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	backup := from + ".moved-" + now().Format("20060102-150405")
	if err := os.Rename(from, backup); err != nil {
		// the copy is in place and complete; the earlier folder stays as it was
		return "", fmt.Errorf("keeping %s as a backup: %w", from, err)
	}
	if err := Link(to, from); err != nil {
		return backup, fmt.Errorf("the files are in %s, but the link at %s could not be made: %w", to, from, err)
	}
	return backup, nil
}

// skipped: what a move does not carry over (the windows' claims, which
// belong to the processes that made them)
func skipped(rel string) bool {
	return rel == "windows" || strings.HasPrefix(rel, "windows"+string(filepath.Separator))
}

func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if skipped(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		dst := filepath.Join(to, rel)
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			t, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(t, dst)
		case d.IsDir():
			return os.MkdirAll(dst, info.Mode().Perm()|0o700)
		case info.Mode().IsRegular():
			return copyFile(p, dst, info.Mode().Perm())
		}
		return nil // sockets and the like: not files to keep
	})
}

func copyFile(from, to string, perm fs.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// sameTree checks that every file of from is in to, with the same size.
func sameTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if skipped(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		a, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if !a.Mode().IsRegular() {
			return nil
		}
		b, err := os.Lstat(filepath.Join(to, rel))
		if err != nil {
			return fmt.Errorf("%s is missing from the copy", rel)
		}
		if a.Size() != b.Size() {
			return fmt.Errorf("%s has %d bytes in the copy, not %d", rel, b.Size(), a.Size())
		}
		return nil
	})
}

// Link makes a link at at to the folder target: a symlink, or a directory
// junction on Windows (which needs no admin rights).
func Link(target, at string) error {
	err := os.Symlink(target, at)
	if err == nil || runtime.GOOS != "windows" {
		return err
	}
	out, jerr := exec.Command("cmd", "/c", "mklink", "/J", at, target).CombinedOutput()
	if jerr != nil {
		return fmt.Errorf("could not link %s: %v (%s)", at, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// IsLink reports whether p is a symlink or a junction.
func IsLink(p string) bool {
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

func readJSON(p string, v any) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSON(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}
