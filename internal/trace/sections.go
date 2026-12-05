// Package trace indexes a Spec Kit feature's documents so the AI reads the
// section it needs instead of whole files, and keeps the feature's items
// (requirements now; design, tasks and tests later) with their EARS check
// in specs/<feature>/trace.json. See
// docs/design/2026-12-03-spec-traceability.md (§3.2, §3.5, §3.5a).
//
// This package has no app state: it reads and writes files under a Spec
// Kit project folder. Search (SQLite FTS5) is the app's (core), over the
// same documents.
package trace

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"
)

// Section is one part of a document: a heading and the text under it, up
// to the next heading of any level (its subsections are sections of their
// own). A document's text before its first heading is a section with no
// heading.
type Section struct {
	Doc     string   `json:"doc"`               // the document, relative to the feature folder ("plan.md", "contracts/api.yaml")
	Path    []string `json:"path"`              // its heading and the headings above it
	Level   int      `json:"level"`             // 1-6; 0 for text before the first heading
	Line    int      `json:"line"`              // its first line (1-based)
	Text    string   `json:"-"`                 // the heading line and its own text
	Tokens  int      `json:"tokens"`            // its own text, about 4 characters a token
	Items   []string `json:"items,omitempty"`   // the item ids it mentions (FR-012, T021…)
	Subtree int      `json:"subtree,omitempty"` // tokens with its subsections
}

// Heading is the section's own heading ("" before the first heading).
func (s Section) Heading() string {
	if len(s.Path) == 0 {
		return ""
	}
	return s.Path[len(s.Path)-1]
}

// Title is the section's place: "plan.md › Technical Context › Storage".
func (s Section) Title() string {
	return strings.Join(append([]string{s.Doc}, s.Path...), " › ")
}

// Tokens estimates the tokens of a text (about 4 characters each).
func Tokens(s string) int { return (len(s) + 3) / 4 }

var (
	headingRE = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	fenceRE   = regexp.MustCompile("^\\s*(```|~~~)")
	// item ids: FR-012, SC-003, DES-007, CLR-004, TST-015, US1 and tasks T021
	itemRE = regexp.MustCompile(`\b(?:(?:FR|SC|DES|CLR|TST)-\d{2,}|T\d{3,})\b`)
)

// ItemIDs are the item ids a text mentions, in order, once each.
func ItemIDs(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range itemRE.FindAllString(text, -1) {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

// Split cuts a Markdown document into sections at its headings (not at
// "#" lines inside code blocks). A document that is not Markdown (a YAML
// contract) is one section.
func Split(doc, text string) []Section {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var out []Section
	var path []string
	var levels []int
	cur := Section{Doc: doc, Line: 1}
	var body []string
	flush := func() {
		t := strings.TrimRight(strings.Join(body, "\n"), "\n ")
		if strings.TrimSpace(t) != "" || cur.Level > 0 {
			cur.Text = t
			cur.Tokens = Tokens(t)
			cur.Items = ItemIDs(t)
			out = append(out, cur)
		}
		body = nil
	}
	markdown := strings.HasSuffix(strings.ToLower(doc), ".md")
	inFence := false
	for i, ln := range lines {
		if markdown && fenceRE.MatchString(ln) {
			inFence = !inFence
		}
		m := headingRE.FindStringSubmatch(ln)
		if !markdown || inFence || m == nil {
			body = append(body, ln)
			continue
		}
		flush()
		lv := len(m[1])
		for len(levels) > 0 && levels[len(levels)-1] >= lv {
			levels, path = levels[:len(levels)-1], path[:len(path)-1]
		}
		levels, path = append(levels, lv), append(path, strings.TrimSpace(m[2]))
		cur = Section{Doc: doc, Path: append([]string(nil), path...), Level: lv, Line: i + 1}
		body = []string{ln}
	}
	flush()
	// each section's size with its subsections
	for i := range out {
		t := out[i].Tokens
		for j := i + 1; j < len(out) && out[j].Level > out[i].Level && out[i].Level > 0; j++ {
			t += out[j].Tokens
		}
		out[i].Subtree = t
	}
	return out
}

// Find gives the section of doc whose heading (or place, "Technical
// Context › Storage") matches heading, case and spacing aside: the exact
// heading first, then one that starts with it, then one that contains it.
func Find(sections []Section, heading string) (int, bool) {
	norm := func(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }
	h := norm(strings.TrimLeft(heading, "# "))
	if h == "" {
		return 0, false
	}
	for _, try := range []func(s Section) bool{
		func(s Section) bool { return norm(s.Heading()) == h || norm(strings.Join(s.Path, " › ")) == h },
		func(s Section) bool { return strings.HasPrefix(norm(s.Heading()), h) },
		func(s Section) bool { return strings.Contains(norm(s.Heading()), h) },
	} {
		for i, s := range sections {
			if s.Level > 0 && try(s) {
				return i, true
			}
		}
	}
	return 0, false
}

// WithSubsections is section i's text followed by its subsections'.
func WithSubsections(sections []Section, i int) string {
	parts := []string{sections[i].Text}
	for j := i + 1; j < len(sections) && sections[i].Level > 0 && sections[j].Level > sections[i].Level; j++ {
		parts = append(parts, sections[j].Text)
	}
	return strings.Join(parts, "\n\n")
}

func hashOf(s string) string {
	h := sha256.Sum256([]byte(strings.Join(strings.Fields(s), " ")))
	return hex.EncodeToString(h[:8])
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
