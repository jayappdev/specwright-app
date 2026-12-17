package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/workflow"
)

// Code changes (the Change report): the code as it was when a piece of
// work started next to the code now, file by file. The app notes git's
// HEAD just before the first step of a new piece of work, and writes it
// into the work's folder (start.json) once that step has made it. A work
// with no start.json is compared with the baseline's commit.

const startFile = "start.json"

// hashRE: a commit given to compare (passed to git: nothing else)
var hashRE = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// WorkStart is where a piece of work started.
type WorkStart struct {
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
	// Dirty are the files already changed (not committed) when it started:
	// their changes show too, as the person's own
	Dirty []string `json:"dirty,omitempty"`
}

// ChangedFile is one file the work changed.
type ChangedFile struct {
	Path    string `json:"path"`
	From    string `json:"from,omitempty"` // renamed from
	Status  string `json:"status"`         // added, modified, deleted, renamed
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Binary  bool   `json:"binary,omitempty"`
	Before  bool   `json:"before,omitempty"` // already changed when the work started
}

// CodeChanges is what the work changed in the code.
type CodeChanges struct {
	Git    bool          `json:"git"`
	From   string        `json:"from"`             // the commit compared with
	Since  string        `json:"since"`            // start, baseline or commit (one capability's)
	Commit string        `json:"commit,omitempty"` // the capability's commit, when one
	Files  []ChangedFile `json:"files"`
	Note   string        `json:"note,omitempty"`
}

// DiffRow is one row of a side-by-side comparison: same, add, del or chg
// (a line changed), with the line numbers on each side (0: none).
type DiffRow struct {
	Op    string `json:"op"`
	Left  string `json:"left,omitempty"`
	Right string `json:"right,omitempty"`
	L     int    `json:"l,omitempty"`
	R     int    `json:"r,omitempty"`
}

// FileDiff is one file before and after.
type FileDiff struct {
	Path   string    `json:"path"`
	Rows   []DiffRow `json:"rows,omitempty"`
	Binary bool      `json:"binary,omitempty"`
	Note   string    `json:"note,omitempty"` // why there are no rows
	// Since: what the file is compared with, in words (the file preview:
	// "the last commit", "this work started")
	Since string `json:"since,omitempty"`
}

func git(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var stderr bytes.Buffer
	cmd := procutil.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "core.quotepath=off"}, args...)...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && stderr.Len() > 0 {
		err = errors.New(strings.TrimSpace(stderr.String()))
	}
	return out, err
}

// gitStart is where work starting now starts (nil outside git).
func gitStart(dir, kind string) *WorkStart {
	head := headCommit(dir)
	if head == "" {
		return nil
	}
	s := &WorkStart{Commit: head, At: time.Now().UTC()}
	if out, err := git(dir, "status", "--porcelain", "-z", "--untracked-files=all", "."); err == nil {
		for _, e := range strings.Split(string(out), "\x00") {
			if len(e) > 3 && !isWorkDoc(e[3:], kind) {
				s.Dirty = append(s.Dirty, e[3:])
			}
		}
	}
	return s
}

// recordStart writes start into the work that the step just started (in
// dir's kind folder), unless it has one.
func recordStart(dir, kind string, start *WorkStart) {
	w := currentWork(dir, kind)
	if start == nil || w == "" {
		return
	}
	p := filepath.Join(dir, kind, w, startFile)
	if fileExists(p) {
		return
	}
	b, _ := json.MarshalIndent(start, "", "  ")
	_ = os.WriteFile(p, b, 0o644)
}

// isWorkDoc: the work's own documents, not code (paths from the project).
func isWorkDoc(p, kind string) bool {
	p = filepath.ToSlash(p)
	for _, pre := range []string{baselineDir + "/", kind + "/", apphome.ProjectDirName + "/", ".specify/"} {
		if strings.HasPrefix(p, pre) {
			return true
		}
	}
	return false
}

// workDirs is the project folder, the track's kind and the work folder
// (absolute) of folder ("" the work under way, else the newest).
func (h *Hub) workDirs(folder string) (dir, kind, work string, err error) {
	w, err := h.TrackWorkOf(folder)
	if err != nil {
		return "", "", "", err
	}
	if w.Folder == "" {
		return "", "", "", errors.New("there is no piece of work yet")
	}
	t := workflow.TrackByID(w.Track)
	if t == nil {
		return "", "", "", errors.New("not a kind of work for an existing project")
	}
	root, err := h.need()
	if err != nil {
		return "", "", "", err
	}
	h.mu.RLock()
	project := h.profile.SpecProject
	h.mu.RUnlock()
	dir = filepath.Join(root, filepath.FromSlash(project))
	return dir, t.Folder, filepath.Join(root, filepath.FromSlash(w.Folder)), nil
}

// workStart reads the work's start, else the baseline's commit.
func workStart(dir, work string) (WorkStart, string) {
	var s WorkStart
	if b, err := os.ReadFile(filepath.Join(work, startFile)); err == nil && json.Unmarshal(b, &s) == nil && s.Commit != "" {
		return s, "start"
	}
	if b, err := os.ReadFile(filepath.Join(dir, baselineDir, "commit.txt")); err == nil {
		if c := strings.TrimSpace(string(b)); c != "" && c != "none" {
			return WorkStart{Commit: c}, "baseline"
		}
	}
	return s, ""
}

// CodeChanges is what the work in folder changed in the code: since it
// started (committed or not, new files included), or in one commit (a
// capability's) when commit is given.
func (h *Hub) CodeChanges(folder, commit string) (CodeChanges, error) {
	dir, kind, work, err := h.workDirs(folder)
	if err != nil {
		return CodeChanges{}, err
	}
	if headCommit(dir) == "" {
		return CodeChanges{Files: []ChangedFile{}, Note: "This project is not in git, so there is nothing to compare with yet."}, nil
	}
	c := CodeChanges{Git: true, Files: []ChangedFile{}}
	var start WorkStart
	var rng []string
	if commit != "" {
		if !hashRE.MatchString(commit) {
			return c, errors.New("not a commit: " + commit)
		}
		c.Since, c.Commit, c.From = "commit", commit, commit+"^"
		rng = []string{commit + "^", commit}
	} else {
		start, c.Since = workStart(dir, work)
		if c.Since == "" {
			c.Note = "The work's starting point is not known: it started before the app noted it, and there is no baseline commit."
			return c, nil
		}
		c.From = start.Commit
		rng = []string{start.Commit}
	}
	status, err := git(dir, append([]string{"diff", "--name-status", "-M", "--relative", "-z"}, rng...)...)
	if err != nil {
		return c, err
	}
	nums, err := git(dir, append([]string{"diff", "--numstat", "-M", "--relative", "-z"}, rng...)...)
	if err != nil {
		return c, err
	}
	byPath := map[string]int{} // index in c.Files (pointers would go stale as it grows)
	f := strings.Split(string(status), "\x00")
	for i := 0; i+1 < len(f); i++ {
		code := f[i]
		if code == "" {
			continue
		}
		cf := ChangedFile{Path: f[i+1]}
		i++
		switch code[0] {
		case 'A':
			cf.Status = "added"
		case 'D':
			cf.Status = "deleted"
		case 'R', 'C':
			if i+1 < len(f) {
				cf.From, cf.Path = cf.Path, f[i+1]
				i++
			}
			cf.Status = "renamed"
		default:
			cf.Status = "modified"
		}
		if isWorkDoc(cf.Path, kind) {
			continue
		}
		c.Files = append(c.Files, cf)
		byPath[cf.Path] = len(c.Files) - 1
	}
	n := strings.Split(string(nums), "\x00")
	for i := 0; i < len(n); i++ {
		parts := strings.SplitN(n[i], "\t", 3)
		if len(parts) < 3 {
			continue
		}
		p := parts[2]
		if p == "" && i+2 < len(n) { // a rename: old and new follow
			p = n[i+2]
			i += 2
		}
		if k, ok := byPath[p]; ok {
			cf := &c.Files[k]
			cf.Binary = parts[0] == "-"
			cf.Added, _ = strconv.Atoi(parts[0])
			cf.Removed, _ = strconv.Atoi(parts[1])
		}
	}
	if commit == "" { // new files git does not know yet
		if out, err := git(dir, "ls-files", "--others", "--exclude-standard", "-z"); err == nil {
			for _, p := range strings.Split(string(out), "\x00") {
				if _, known := byPath[p]; p == "" || known || isWorkDoc(p, kind) {
					continue
				}
				cf := ChangedFile{Path: p, Status: "added"}
				if b, err := os.ReadFile(filepath.Join(dir, p)); err == nil {
					cf.Binary = isBinary(b)
					if !cf.Binary {
						cf.Added = strings.Count(strings.TrimSuffix(string(b), "\n"), "\n") + 1
					}
				}
				c.Files = append(c.Files, cf)
			}
		}
		before := map[string]bool{}
		for _, p := range start.Dirty {
			before[p] = true
		}
		for i := range c.Files {
			c.Files[i].Before = before[c.Files[i].Path]
		}
	}
	return c, nil
}

func isBinary(b []byte) bool {
	return bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0
}

// FileCompare is one file before and after: since the work started, or
// in one commit when commit is given. Git lines them up (its histogram
// diff, as reviewers see it in a pull request).
func (h *Hub) FileCompare(folder, path, commit string) (FileDiff, error) {
	dir, _, work, err := h.workDirs(folder)
	if err != nil {
		return FileDiff{}, err
	}
	clean := filepath.ToSlash(filepath.Clean(path))
	if path == "" || filepath.IsAbs(path) || clean == ".." || strings.HasPrefix(clean, "../") {
		return FileDiff{}, errors.New("not a file of the project: " + path)
	}
	d := FileDiff{Path: clean}
	args := []string{"diff", "--histogram", "--no-color", "--no-ext-diff", "-U" + strconv.Itoa(maxLines)}
	if commit != "" {
		if !hashRE.MatchString(commit) {
			return d, errors.New("not a commit: " + commit)
		}
		args = append(args, commit+"^", commit)
	} else {
		s, _ := workStart(dir, work)
		if s.Commit == "" {
			return d, errors.New("the work's starting point is not known")
		}
		args = append(args, s.Commit)
		if _, err := git(dir, "cat-file", "-e", s.Commit+":./"+clean); err != nil {
			// new since the start, and maybe not in git yet: all of it is added
			b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(clean)))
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
	}
	out, err := git(dir, append(args, "--", "./"+clean)...)
	if err != nil {
		return d, err
	}
	d.Rows, d.Binary, d.Note = parseUnified(string(out))
	return d, nil
}

// maxLines: a file is shown side by side up to this many lines.
const maxLines = 20000

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
}

// parseUnified reads git's diff of one file (with the whole file as
// context) into side-by-side rows.
func parseUnified(out string) (rows []DiffRow, binary bool, note string) {
	if out == "" {
		return nil, false, "No change in this file."
	}
	var ops []DiffRow
	inHunk := false
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		switch {
		case !inHunk && strings.HasPrefix(line, "Binary files"):
			return nil, true, "A binary file: it cannot be shown line by line."
		case strings.HasPrefix(line, "@@"):
			inHunk = true
		case !inHunk || line == "" || line[0] == '\\': // headers; "\ No newline at end of file"
		case line[0] == ' ':
			ops = append(ops, DiffRow{Op: "same", Left: line[1:], Right: line[1:]})
		case line[0] == '-':
			ops = append(ops, DiffRow{Op: "del", Left: line[1:]})
		case line[0] == '+':
			ops = append(ops, DiffRow{Op: "add", Right: line[1:]})
		}
	}
	rows, note = pairRows(ops)
	return rows, false, note
}

// pairRows numbers the lines and shows a removal followed by additions as
// changed lines side by side.
func pairRows(ops []DiffRow) ([]DiffRow, string) {
	if len(ops) > 2*maxLines {
		return nil, "Too large to show side by side here: " + strconv.Itoa(len(ops)) + " lines."
	}
	var rows []DiffRow
	l, r := 0, 0
	var dels, adds []string
	flush := func() {
		k := 0
		for ; k < len(dels) && k < len(adds); k++ {
			l++
			r++
			rows = append(rows, DiffRow{Op: "chg", Left: dels[k], Right: adds[k], L: l, R: r})
		}
		for _, s := range dels[k:] {
			l++
			rows = append(rows, DiffRow{Op: "del", Left: s, L: l})
		}
		for _, s := range adds[k:] {
			r++
			rows = append(rows, DiffRow{Op: "add", Right: s, R: r})
		}
		dels, adds = nil, nil
	}
	for _, o := range ops {
		switch o.Op {
		case "del":
			if len(adds) > 0 {
				flush()
			}
			dels = append(dels, o.Left)
		case "add":
			adds = append(adds, o.Right)
		default:
			flush()
			l++
			r++
			rows = append(rows, DiffRow{Op: "same", Left: o.Left, Right: o.Right, L: l, R: r})
		}
	}
	flush()
	return rows, ""
}
