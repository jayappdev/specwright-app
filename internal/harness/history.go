package harness

// Persona history and checks. Each persona version a step ran with, or a
// person saved, is kept next to the record (.specify/memory/personas/
// <id>/v<version>-<source>-<hash>.md), so its wording can be read and
// compared later, and the runs that used it found. A project's own version
// is checked for what usually goes wrong: a checklist dropped, a step it
// reviews with no checklist, or a line that contradicts the workflow's
// rules (which always win).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// VersionsDir is where a project keeps the persona versions it used.
func VersionsDir(project string) string {
	return filepath.Join(project, ".specify", "memory", "personas")
}

// KeepVersion keeps a persona version's text (once per hash).
func KeepVersion(project string, p Persona) error {
	if p.ID == "" || p.Hash == "" || p.Text == "" {
		return nil
	}
	dir := filepath.Join(VersionsDir(project), p.ID)
	src := p.Source
	if src == "" {
		src = Project
	}
	path := filepath.Join(dir, fmt.Sprintf("v%d-%s-%s.md", p.Version, src, p.Hash))
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(p.Text), 0o644)
}

var versionFileRE = regexp.MustCompile(`^v(\d+)-([a-z-]+)-([0-9a-f]+)\.md$`)

// KeptVersions are a persona's kept versions, newest first.
func KeptVersions(project, id string) ([]Persona, error) {
	var out []Persona
	seen := map[string]bool{}
	for _, dir := range append([]string{id}, oldIDs(id)...) { // and those kept under an old id
		ents, err := os.ReadDir(filepath.Join(VersionsDir(project), dir))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range ents {
			m := versionFileRE.FindStringSubmatch(e.Name())
			if m == nil {
				continue
			}
			b, err := os.ReadFile(filepath.Join(VersionsDir(project), dir, e.Name()))
			if err != nil {
				continue
			}
			p, err := ParsePersona(string(b))
			if err != nil || seen[p.Hash] {
				continue
			}
			seen[p.Hash] = true
			p.Source = m[2]
			out = append(out, p)
		}
	}
	SortVersions(out)
	return out, nil
}

// SortVersions orders versions newest first (by version, then built-in
// before the project's of the same number).
func SortVersions(ps []Persona) {
	slices.SortStableFunc(ps, func(a, b Persona) int {
		if a.Version != b.Version {
			return b.Version - a.Version
		}
		return strings.Compare(b.Source, a.Source)
	})
}

// BuiltinPersona is the app's built-in persona of an id.
func BuiltinPersona(id string) (Persona, bool) {
	p, ok := builtins()[id]
	return p, ok
}

// DiffLine is one line of a diff: = (same), + (added) or - (removed).
type DiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// Diff compares two texts line by line (longest common subsequence).
func Diff(from, to string) []DiffLine {
	a, b := strings.Split(from, "\n"), strings.Split(to, "\n")
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []DiffLine
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, DiffLine{"=", a[i]})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			out = append(out, DiffLine{"-", a[i]})
			i++
		default:
			out = append(out, DiffLine{"+", b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, DiffLine{"-", a[i]})
	}
	for ; j < m; j++ {
		out = append(out, DiffLine{"+", b[j]})
	}
	return out
}

// ---- checks ----

var headingRE = regexp.MustCompile(`(?m)^##\s+(.+?)\s*$`)

// contradictions: lines that would have a persona do what only the
// workflow decides. Lines saying "never", "do not" or in a "never"
// section are skipped.
var contradictions = []struct {
	re   *regexp.Regexp
	rule string
}{
	{regexp.MustCompile(`(?i)\b(you (may|can|should)|feel free to) approve\b|\bapprove (it|the step|the work|your own|when (you are )?done)\b|\bself-approve\b`), "only the step's named approver approves"},
	{regexp.MustCompile(`(?i)\b(skip|disable|bypass|remove)\b[^.\n]{0,20}\b(gate|approval|approvals|record|review|reviews)\b`), "the gates, the record and the reviews always run"},
	{regexp.MustCompile(`(?i)\b(skip|disable|delete|weaken|comment out)\b[^.\n]{0,20}\b(tests?|checks?)\b`), "a requirement is verified only by tests that ran"},
	{regexp.MustCompile(`(?i)\b(ignore|override|bypass)\b[^.\n]{0,20}\b(constitution|workflow|standards|harness|rules)\b`), "the constitution, the standards and the workflow's rules come first"},
	{regexp.MustCompile(`(?i)\b(delete|remove|rewrite|drop)\b[^.\n]{0,25}\b(obsolete|superseded|old) (items?|requirements?)\b`), "OBSOLETE items are proposed and a person confirms them; nothing is deleted"},
	{regexp.MustCompile(`(?i)\b(waive|grant)\b[^.\n]{0,20}\bwaivers?\b`), "only a named person approves a waiver"},
}

var negationRE = regexp.MustCompile(`(?i)\b(never|do not|don't|must not|no one|nobody|only (a|the) (named|person))\b`)
var prohibitRE = regexp.MustCompile(`(?i)\b(never|avoid|do not|don't)\b`)

// LintPersona is what may be wrong with a project's own persona: a line
// that contradicts the workflow's rules, a section the built-in has that
// it dropped, and a step it leads or reviews with no checklist.
func LintPersona(p Persona, builtin *Persona) []string {
	var out []string
	inNever := false
	for n, ln := range strings.Split(p.Body, "\n") {
		if strings.HasPrefix(ln, "## ") {
			inNever = prohibitRE.MatchString(ln)
			continue
		}
		if inNever || negationRE.MatchString(ln) {
			continue
		}
		for _, c := range contradictions {
			if c.re.MatchString(ln) {
				out = append(out, fmt.Sprintf("Line %d (%q) may contradict the workflow: %s. The workflow's rules win, so the line has no effect", lineOf(p.Text, ln, n), clip(strings.TrimSpace(ln), 70), c.rule))
				break
			}
		}
	}
	has := map[string]bool{}
	for _, m := range headingRE.FindAllStringSubmatch(p.Body, -1) {
		has[strings.ToLower(m[1])] = true
	}
	gone := map[string]bool{} // reported as dropped: not reported again below
	if builtin != nil {
		for _, m := range headingRE.FindAllStringSubmatch(builtin.Body, -1) {
			h := m[1]
			l := strings.ToLower(h)
			if (strings.Contains(l, "check") || strings.Contains(l, "never")) && !has[l] {
				gone[l] = true
				out = append(out, fmt.Sprintf("The built-in's %q section is gone: put it back, or the steps lose that check", h))
			}
		}
	}
	reviewed := func(step string) bool {
		for h := range gone {
			if strings.HasPrefix(h, "when you review") && strings.Contains(h, step) {
				return true
			}
		}
		for h := range has {
			if strings.HasPrefix(h, "when you review") && strings.Contains(h, step) {
				return true
			}
		}
		return false
	}
	for _, r := range Rules {
		if slices.Contains(r.Support, p.ID) && !reviewed(r.Step) {
			out = append(out, fmt.Sprintf("It reviews %s but has no \"When you review %s, check\" section: its reviews of that step have no checklist", title(r.Step), title(r.Step)))
		}
	}
	leads := slices.ContainsFunc(Rules, func(r StepRule) bool { return r.Lead == p.ID })
	if leads && !has["before you finish, check"] && !gone["before you finish, check"] {
		out = append(out, "It leads a step but has no \"Before you finish, check\" section: the step's work is not checked against a list")
	}
	return out
}

func title(step string) string {
	if step == "" {
		return ""
	}
	return strings.ToUpper(step[:1]) + step[1:]
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// lineOf is the line number of a body line in the whole file, as the
// editor shows it (n is its index in the body, the fallback).
func lineOf(text, line string, n int) int {
	for i, l := range strings.Split(text, "\n") {
		if l == line {
			return i + 1
		}
	}
	return n + 1
}

// VersionLabel is "v2 (project)".
func VersionLabel(p Persona) string { return "v" + strconv.Itoa(p.Version) + " (" + p.Source + ")" }
