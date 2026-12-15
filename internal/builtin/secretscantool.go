package builtin

// secret_scan: looks for keys and tokens in the change (the lines added
// since HEAD, or since a revision, and new files) or in files and folders,
// before a gate lets it through. internal/secretscan holds the rules, the
// same ones the run store redacts with. Findings are shown masked.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"workflowstudio/internal/secretscan"
)

const (
	scanMaxFile  = 2 << 20
	scanMaxFiles = 20000
	scanMaxLine  = 4096
)

// ScanFinding is a possible secret and where it is.
type ScanFinding struct {
	Path string `json:"path"`
	secretscan.Finding
}

// ScanResult is what secret_scan looked at and found.
type ScanResult struct {
	Scanned  string        `json:"scanned"` // change, files or folder
	Files    int           `json:"files"`
	Lines    int           `json:"lines"`
	Findings []ScanFinding `json:"findings"`
	Note     string        `json:"note,omitempty"`
}

func secretScanTool(ctx context.Context, b *Box, a args) (string, error) {
	since := strings.TrimSpace(a.str("since"))
	if err := checkRef("since", since); err != nil {
		return "", err
	}
	res := ScanResult{Findings: []ScanFinding{}}
	scanText := func(rel string, text string, first int) {
		for i, l := range strings.Split(text, "\n") {
			res.Lines++
			if len(l) > scanMaxLine {
				l = l[:scanMaxLine]
			}
			for _, f := range secretscan.Line(strings.TrimSuffix(l, "\r"), first+i) {
				res.Findings = append(res.Findings, ScanFinding{Path: rel, Finding: f})
			}
		}
	}
	scanFile := func(abs, rel string) {
		st, err := os.Stat(abs)
		if err != nil || st.IsDir() || st.Size() > scanMaxFile {
			return
		}
		raw, err := os.ReadFile(abs)
		if err != nil || bytes.IndexByte(raw[:min(len(raw), 8000)], 0) >= 0 {
			return
		}
		res.Files++
		scanText(rel, string(raw), 1)
	}

	paths := a.strs("paths")
	if p := a.str("path"); p != "" {
		paths = append([]string{p}, paths...)
	}
	switch {
	case len(paths) > 0:
		res.Scanned = "files"
		for _, p := range paths {
			abs, rel, err := b.resolve(p)
			if err != nil {
				return "", err
			}
			st, err := os.Stat(abs)
			if err != nil {
				return "", fmt.Errorf("%s: %v", rel, err)
			}
			if !st.IsDir() {
				scanFile(abs, rel)
				continue
			}
			res.Scanned = "folder"
			n := 0
			b.walk(abs, walkOpts{}, func(fa, r string, d os.DirEntry) bool {
				if !d.IsDir() {
					scanFile(fa, r)
					n++
				}
				return n < scanMaxFiles
			})
			if n >= scanMaxFiles {
				res.Note = fmt.Sprintf("stopped after %d files in %s", scanMaxFiles, rel)
			}
		}
	default:
		res.Scanned = "change"
		if _, err := exec.LookPath("git"); err != nil {
			return "", errors.New("git is not installed; give path, the files or folder to scan")
		}
		if out, err := b.git(ctx, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
			return "", errors.New("the workspace is not a git repository; give path, the files or folder to scan")
		}
		diff := []string{"diff", "-U0", "--no-color", "--no-ext-diff", "--relative", "HEAD"}
		if since != "" {
			diff = []string{"diff", "-U0", "--no-color", "--no-ext-diff", "--relative", "--merge-base", since}
		}
		out, err := b.git(ctx, diff...)
		if err != nil && since != "" {
			return "", err
		}
		files := map[string]bool{}
		for _, h := range addedLines(out) {
			if len(h.lines) > 0 {
				files[h.path] = true
				scanText(h.path, strings.Join(h.lines, "\n"), h.first)
			}
		}
		res.Files += len(files)
		untracked, err := b.git(ctx, "ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return "", err
		}
		for _, rel := range strings.Split(untracked, "\x00") {
			if rel != "" {
				scanFile(filepath.Join(b.Root(), filepath.FromSlash(rel)), rel)
			}
		}
	}

	if strings.EqualFold(a.str("format"), "json") {
		if a.flag("fail") && len(res.Findings) > 0 {
			return "", errors.New(toJSON(res))
		}
		return toJSON(res), nil
	}
	text := scanReport(res)
	if a.flag("fail") && len(res.Findings) > 0 {
		return "", errors.New(text)
	}
	return text, nil
}

func scanReport(r ScanResult) string {
	what := map[string]string{"change": "the change", "files": "the files", "folder": "the folder"}[r.Scanned]
	var s strings.Builder
	if len(r.Findings) == 0 {
		fmt.Fprintf(&s, "No secrets found in %s (%s, %s).", what, plural(r.Files, "file", "files"), plural(r.Lines, "line", "lines"))
	} else {
		fmt.Fprintf(&s, "Found %s in %s:\n", plural(len(r.Findings), "possible secret", "possible secrets"), what)
		for i, f := range r.Findings {
			if i == 100 {
				fmt.Fprintf(&s, "- … and %d more\n", len(r.Findings)-100)
				break
			}
			fmt.Fprintf(&s, "- %s:%d:%d %s: %s\n", f.Path, f.Line, f.Column, f.Name, f.Masked)
		}
		s.WriteString("Move a real secret out of the code (into the keychain or an environment variable) and change it, since it may have been seen. A test value or example that only looks like a secret can stay: add \"secret-scan: ignore\" to its line.")
	}
	if r.Note != "" {
		s.WriteString(" (" + r.Note + ")")
	}
	return s.String()
}

type hunk struct {
	path  string
	first int
	lines []string
}

// addedLines reads a git diff -U0 and gives the added lines, by hunk, with
// their line numbers in the new file. A hunk's header says how many lines
// it adds, so an added line that itself starts with "+++" is not taken
// for the next file's header.
func addedLines(diff string) []hunk {
	var out []hunk
	path := ""
	left := 0 // added lines still to read in the current hunk
	for _, l := range strings.Split(diff, "\n") {
		if left > 0 && strings.HasPrefix(l, "+") {
			out[len(out)-1].lines = append(out[len(out)-1].lines, l[1:])
			left--
			continue
		}
		switch {
		case strings.HasPrefix(l, "diff --git "):
			path, left = "", 0
		case strings.HasPrefix(l, "+++ "):
			path = ""
			if p := strings.TrimPrefix(l, "+++ "); p != "/dev/null" {
				path = strings.TrimPrefix(strings.Trim(p, `"`), "b/")
			}
		case strings.HasPrefix(l, "@@ ") && path != "":
			// @@ -a,b +c,d @@
			f := strings.Fields(l)
			if len(f) < 3 || !strings.HasPrefix(f[2], "+") {
				continue
			}
			start, count, hasCount := strings.Cut(f[2][1:], ",")
			n, err := strconv.Atoi(start)
			if err != nil {
				continue
			}
			left = 1
			if hasCount {
				left, _ = strconv.Atoi(count)
			}
			if left > 0 {
				out = append(out, hunk{path: path, first: n})
			}
		}
	}
	return out
}
