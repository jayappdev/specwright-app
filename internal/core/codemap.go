package core

// The code map: Discover's index of the code (baseline/index.md), its
// pages per module (code-units/) and its glossary (glossary.md), read
// back for the Code map tab, and checked: every unit's code exists at its
// line, every page link reaches a heading, every unit page is in the
// index, every requirement it names exists. Agents get links wrong, and a
// wrong link sends the next step to the wrong code; the problems can go
// back to Discover to fix (FixCodeMap).

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"workflowstudio/internal/harness"
)

// CodeMap is the baseline's index of the code.
type CodeMap struct {
	Path     string         `json:"path"`   // the baseline folder, workspace-relative
	Exists   bool           `json:"exists"` // index.md is there
	Commit   string         `json:"commit,omitempty"`
	Current  bool           `json:"current"`
	Modules  []CodeModule   `json:"modules"`
	Units    []CodeUnit     `json:"units"`
	Coverage string         `json:"coverage,omitempty"` // index.md's Coverage section (Markdown)
	Glossary []GlossaryTerm `json:"glossary"`
	Problems []MapProblem   `json:"problems"`
}

// CodeModule is a row of the index's modules table.
type CodeModule struct {
	Name    string `json:"name"`
	Path    string `json:"path,omitempty"`
	Purpose string `json:"purpose,omitempty"`
	Doc     string `json:"doc,omitempty"` // its page, workspace-relative
	Units   int    `json:"units"`
}

// CodeUnit is a row of the index's units table.
type CodeUnit struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind,omitempty"`
	Module       string   `json:"module,omitempty"`
	File         string   `json:"file,omitempty"` // workspace-relative when it exists
	Line         int      `json:"line,omitempty"`
	Summary      string   `json:"summary,omitempty"`
	Doc          string   `json:"doc,omitempty"`     // its page, workspace-relative
	DocLine      int      `json:"docLine,omitempty"` // its heading in the page
	Requirements []string `json:"requirements,omitempty"`
	Tests        []string `json:"tests,omitempty"`
}

// GlossaryTerm is a row of glossary.md.
type GlossaryTerm struct {
	Term         string   `json:"term"`
	Meaning      string   `json:"meaning,omitempty"`
	Aliases      string   `json:"aliases,omitempty"`
	Units        []string `json:"units,omitempty"`
	Requirements []string `json:"requirements,omitempty"`
}

// MapProblem is a link in the baseline that leads nowhere.
type MapProblem struct {
	Doc  string `json:"doc"` // where the link is, workspace-relative
	Line int    `json:"line,omitempty"`
	Unit string `json:"unit,omitempty"`
	Link string `json:"link,omitempty"`
	Why  string `json:"why"`
}

// CodeMapOf reads and checks the open project's code map.
func (h *Hub) CodeMapOf() (CodeMap, error) {
	root, err := h.need()
	if err != nil {
		return CodeMap{}, err
	}
	h.mu.RLock()
	project := h.profile.SpecProject
	h.mu.RUnlock()
	return readCodeMap(root, project), nil
}

var (
	mdLinkRE   = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)
	codeLocRE  = regexp.MustCompile(`([A-Za-z0-9_.@/\\-]+\.[A-Za-z0-9]+)(?:(?::|#L)(\d+))?`)
	headingRE  = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	tableSepRE = regexp.MustCompile(`^\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$`)
)

// readCodeMap reads <project>/baseline: index.md, glossary.md and the pages
// in code-units/.
func readCodeMap(root, project string) CodeMap {
	dir := filepath.Join(root, filepath.FromSlash(project))
	base := filepath.Join(dir, baselineDir)
	rel := func(abs string) string {
		r, err := filepath.Rel(root, abs)
		if err != nil {
			return filepath.ToSlash(abs)
		}
		return filepath.ToSlash(r)
	}
	m := CodeMap{Path: rel(base), Modules: []CodeModule{}, Units: []CodeUnit{}, Glossary: []GlossaryTerm{}, Problems: []MapProblem{}}
	if c, err := os.ReadFile(filepath.Join(base, "commit.txt")); err == nil {
		m.Commit = short(strings.TrimSpace(string(c)))
		head := headCommit(dir)
		m.Current = head != "" && m.Commit != "" && strings.HasPrefix(head, m.Commit)
	}
	idx := filepath.Join(base, "index.md")
	b, err := os.ReadFile(idx)
	if err != nil {
		return m
	}
	m.Exists = true
	reqs := baselineReqIDs(base)
	pages := &pageCache{}
	problem := func(doc string, line int, unit, link, why string) {
		m.Problems = append(m.Problems, MapProblem{Doc: rel(doc), Line: line, Unit: unit, Link: link, Why: why})
	}
	// resolve a link written in from (a file in the baseline) to a file:
	// relative to from, to the project, or to the workspace
	resolve := func(from, target string) string {
		target = strings.Trim(strings.TrimSpace(target), "`<>")
		if target == "" || strings.Contains(target, "://") {
			return ""
		}
		target = filepath.FromSlash(strings.TrimPrefix(target, "./"))
		for _, c := range []string{filepath.Join(filepath.Dir(from), target), filepath.Join(dir, target), filepath.Join(root, target)} {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
		}
		return ""
	}
	// checkPage: a link to a page (and a heading in it), from file at line
	checkPage := func(from string, line int, unit, link string) (string, int) {
		target, anchor, _ := strings.Cut(link, "#")
		abs := from
		if target != "" {
			abs = resolve(from, target)
			if abs == "" {
				problem(from, line, unit, link, "the page does not exist")
				return "", 0
			}
		}
		if anchor == "" {
			return rel(abs), 0
		}
		hl := pages.heading(abs, anchor)
		if hl == 0 {
			problem(from, line, unit, link, "no heading #"+anchor+" in "+filepath.Base(abs))
		}
		return rel(abs), hl
	}
	checkReqs := func(from string, line int, unit string, ids []string) {
		for _, id := range ids {
			if reqs != nil && !reqs[id] {
				problem(from, line, unit, id, id+" is not in requirements.md")
			}
		}
	}

	var coverage []string
	inCoverage := false
	forEachTable(string(b), func(lineNo int, heading string, cols []string, row []string) {
		kind := tableKind(cols)
		cell := func(names ...string) string {
			for i, c := range cols {
				for _, n := range names {
					if strings.Contains(c, n) && i < len(row) {
						return row[i]
					}
				}
			}
			return ""
		}
		if kind == "units" || kind == "modules" {
			for i, c := range row {
				if v := cellText(c); isPlaceholder(v) && i < len(cols) {
					problem(idx, lineNo, cellText(row[0]), "", fmt.Sprintf("its %q says %s: write it from the code", cols[i], v))
				}
			}
		}
		switch kind {
		case "units":
			idCell := cell("unit", "id", "name")
			u := CodeUnit{ID: cellText(idCell), Kind: cellText(cell("kind", "type")), Summary: cellText(cell("what", "summary", "does", "purpose")),
				Module: cellText(cell("module")), Requirements: reqIDsIn(cell("requirement")), Tests: listCell(cell("test"))}
			if u.ID == "" {
				return
			}
			if u.Module == "" {
				u.Module = heading
			}
			// where the code is
			where := cell("where", "location", "file", "path", "code")
			if loc, ln := codeLoc(where); loc != "" {
				if abs := resolve(idx, loc); abs == "" {
					problem(idx, lineNo, u.ID, loc, "the file does not exist")
					u.File, u.Line = loc, ln
				} else {
					u.File, u.Line = rel(abs), ln
					if ln > 0 && ln > pages.lines(abs) {
						problem(idx, lineNo, u.ID, fmt.Sprintf("%s:%d", loc, ln), fmt.Sprintf("the file has %d lines", pages.lines(abs)))
					}
				}
			} else {
				problem(idx, lineNo, u.ID, "", "no location (path:line)")
			}
			// its page
			link := firstLink(idCell)
			if link == "" {
				link = firstLink(cell("page", "doc"))
			}
			if link != "" {
				u.Doc, u.DocLine = checkPage(idx, lineNo, u.ID, link)
			} else {
				problem(idx, lineNo, u.ID, "", "no link to its page in code-units/")
			}
			checkReqs(idx, lineNo, u.ID, u.Requirements)
			m.Units = append(m.Units, u)
		case "modules":
			nameCell := cell("module", "name")
			md := CodeModule{Name: cellText(nameCell), Path: cellText(cell("path", "where", "folder")), Purpose: cellText(cell("what", "purpose", "for", "summary"))}
			if md.Name == "" {
				return
			}
			link := firstLink(cell("page", "doc"))
			if link == "" {
				link = firstLink(nameCell)
			}
			if link != "" {
				md.Doc, _ = checkPage(idx, lineNo, md.Name, link)
			}
			m.Modules = append(m.Modules, md)
		}
	}, func(lineNo int, line string) {
		if hm := headingRE.FindStringSubmatch(line); hm != nil {
			inCoverage = len(hm[1]) <= 3 && strings.EqualFold(cellText(hm[2]), "coverage")
			return
		}
		if inCoverage {
			coverage = append(coverage, line)
		}
	})
	m.Coverage = strings.TrimSpace(strings.Join(coverage, "\n"))

	// unit pages: every unit heading is in the index
	inIndex := map[string]bool{}
	for _, u := range m.Units {
		inIndex[normID(u.ID)] = true
	}
	files, _ := filepath.Glob(filepath.Join(base, "code-units", "*.md"))
	sort.Strings(files)
	for _, f := range files {
		for _, hd := range pages.headings(f) {
			if hd.level == 3 && !inIndex[normID(hd.text)] {
				problem(f, hd.line, hd.text, "", "this unit is not in index.md")
			}
		}
		// a field left empty by a script that wrote the page
		if pb, err := os.ReadFile(f); err == nil {
			unit := ""
			for i, l := range strings.Split(string(pb), "\n") {
				if hm := headingRE.FindStringSubmatch(l); hm != nil {
					unit = cellText(hm[2])
					if isPlaceholder(unit) {
						problem(f, i+1, unit, "", "a unit is named "+unit+": write its id from the code")
					}
					continue
				}
				if fm := placeholderFieldRE.FindStringSubmatch(l); fm != nil {
					problem(f, i+1, unit, "", fmt.Sprintf("its %q says %s: write it from the code", strings.Trim(fm[1], "*_ "), fm[2]))
				}
			}
		}
	}
	// modules: how many units each has
	for i := range m.Modules {
		for _, u := range m.Units {
			if strings.EqualFold(u.Module, m.Modules[i].Name) || (m.Modules[i].Doc != "" && u.Doc == m.Modules[i].Doc) {
				m.Modules[i].Units++
			}
		}
	}

	// the glossary
	gl := filepath.Join(base, "glossary.md")
	if gb, err := os.ReadFile(gl); err == nil {
		byID := map[string]bool{}
		for _, u := range m.Units {
			byID[normID(u.ID)] = true
		}
		forEachTable(string(gb), func(lineNo int, _ string, cols []string, row []string) {
			cell := func(names ...string) string {
				for i, c := range cols {
					for _, n := range names {
						if strings.Contains(c, n) && i < len(row) {
							return row[i]
						}
					}
				}
				return ""
			}
			t := GlossaryTerm{Term: cellText(cell("term", "word", "name")), Meaning: cellText(cell("mean", "definition", "what")),
				Aliases: cellText(cell("alias", "synonym", "other", "in the code", "also")), Requirements: reqIDsIn(cell("requirement"))}
			if t.Term == "" {
				return
			}
			uc := cell("unit", "code")
			for _, l := range mdLinkRE.FindAllStringSubmatch(uc, -1) {
				t.Units = append(t.Units, cellText(l[1]))
				checkPage(gl, lineNo, t.Term, l[2])
			}
			if len(t.Units) == 0 {
				for _, x := range listCell(uc) {
					t.Units = append(t.Units, x)
					if len(m.Units) > 0 && !byID[normID(x)] {
						problem(gl, lineNo, t.Term, x, "no code unit "+x+" in index.md")
					}
				}
			}
			checkReqs(gl, lineNo, t.Term, t.Requirements)
			m.Glossary = append(m.Glossary, t)
		}, nil)
	}
	return m
}

// forEachTable calls row for each body row of each Markdown table in md,
// with its header cells (lower case) and the heading it is under; other
// lines go to other.
func forEachTable(md string, row func(line int, heading string, cols, cells []string), other func(line int, text string)) {
	lines := strings.Split(md, "\n")
	heading := ""
	var cols []string
	for i := 0; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if hm := headingRE.FindStringSubmatch(l); hm != nil {
			heading = cellText(hm[2])
		}
		isRow := strings.HasPrefix(l, "|")
		switch {
		case isRow && cols == nil && i+1 < len(lines) && tableSepRE.MatchString(strings.TrimSpace(lines[i+1])):
			cols = splitRow(l)
			for j := range cols {
				cols[j] = strings.ToLower(cellText(cols[j]))
			}
			i++
		case isRow && cols != nil:
			row(i+1, heading, cols, splitRow(l))
		default:
			cols = nil
			if other != nil {
				other(i+1, lines[i])
			}
		}
	}
}

// splitRow splits a table row into its cells (a \| stays in its cell,
// and so does a | inside a link or code span).
func splitRow(l string) []string {
	l = strings.TrimSpace(l)
	l = strings.TrimPrefix(l, "|")
	l = strings.TrimSuffix(l, "|")
	var out []string
	var cur strings.Builder
	code, br := false, 0
	for i := 0; i < len(l); i++ {
		c := l[i]
		switch {
		case c == '\\' && i+1 < len(l) && l[i+1] == '|':
			cur.WriteByte('|')
			i++
			continue
		case c == '`':
			code = !code
		case c == '[' || c == '(':
			br++
		case (c == ']' || c == ')') && br > 0:
			br--
		case c == '|' && !code && br == 0:
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	return append(out, strings.TrimSpace(cur.String()))
}

// tableKind: a units table has a unit or kind column; a modules table a
// module column and no unit.
func tableKind(cols []string) string {
	has := func(n string) bool {
		for _, c := range cols {
			if strings.Contains(c, n) {
				return true
			}
		}
		return false
	}
	switch {
	case has("unit") || has("kind"):
		return "units"
	case has("module"):
		return "modules"
	}
	return ""
}

// cellText is a cell as plain text: links as their text, no code marks
// or emphasis.
func cellText(s string) string {
	s = mdLinkRE.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("`", "", "**", "", "__", "").Replace(s)
	return strings.TrimSpace(s)
}

func firstLink(s string) string {
	if l := mdLinkRE.FindStringSubmatch(s); l != nil {
		return l[2]
	}
	return ""
}

// codeLoc is the path and line a where cell names: path:line, or a link to
// path#L12.
func codeLoc(s string) (string, int) {
	for _, cand := range []string{cellText(s), firstLink(s)} {
		if m := codeLocRE.FindStringSubmatch(cand); m != nil {
			n, _ := strconv.Atoi(m[2])
			return m[1], n
		}
	}
	return "", 0
}

// notATest: what a tests cell says when it names no test.
// cellSplitRE splits a table cell's list (commas, semicolons, <br>).
var cellSplitRE = regexp.MustCompile(`[,;]|<br\s*/?>`)

var notATest = regexp.MustCompile(`(?i)^(no tests?|none|n/?a|-|—|indirect(ly)?|untested)$`)

// listCell: a cell's items (comma, semicolon or <br> between them),
// without the words that name no test ("indirect", "none").
func listCell(s string) []string {
	var out []string
	for _, x := range cellSplitRE.Split(cellText(s), -1) {
		if x = strings.TrimSpace(x); x != "" && !notATest.MatchString(x) {
			out = append(out, x)
		}
	}
	return out
}

// exRangeRE: a range of requirements, as agents write them: EX-001–EX-005,
// EX-001-005, EX-001 to EX-005.
var exRangeRE = regexp.MustCompile(`\bEX-(\d+)\s*(?:–|—|-|\.\.|to)\s*(?:EX-)?(\d+)\b`)

// reqIDsIn: the EX ids a cell names, ranges spelt out (up to 200 ids).
func reqIDsIn(s string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	rest := exRangeRE.ReplaceAllStringFunc(s, func(r string) string {
		m := exRangeRE.FindStringSubmatch(r)
		lo, _ := strconv.Atoi(m[1])
		hi, _ := strconv.Atoi(m[2])
		if hi < lo || hi-lo > 200 {
			return r
		}
		for n := lo; n <= hi; n++ {
			add(fmt.Sprintf("EX-%0*d", len(m[1]), n))
		}
		return " "
	})
	for _, id := range exReqRE.FindAllString(rest, -1) {
		add(id)
	}
	return out
}

// baselineReqIDs are the EX ids requirements.md defines (nil when there
// is no requirements.md, so nothing is checked against it).
func baselineReqIDs(base string) map[string]bool {
	b, err := os.ReadFile(filepath.Join(base, "requirements.md"))
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, id := range exReqRE.FindAllString(string(b), -1) {
		out[id] = true
	}
	return out
}

// normID: a unit id as headings and tables write it, compared loosely.
func normID(s string) string {
	return strings.ToLower(strings.Trim(cellText(s), " .:"))
}

type pageHeading struct {
	level, line int
	text, slug  string
}

// pageCache reads each linked file once.
type pageCache struct {
	hs map[string][]pageHeading
	ns map[string]int
}

func (c *pageCache) headings(abs string) []pageHeading {
	if hs, ok := c.hs[abs]; ok {
		return hs
	}
	if c.hs == nil {
		c.hs = map[string][]pageHeading{}
	}
	var hs []pageHeading
	if f, err := os.Open(abs); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		n, fence := 0, false
		for sc.Scan() {
			n++
			l := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(l, "```") {
				fence = !fence
			}
			if fence {
				continue
			}
			if m := headingRE.FindStringSubmatch(l); m != nil {
				t := cellText(m[2])
				hs = append(hs, pageHeading{level: len(m[1]), line: n, text: t, slug: slugHeading(t)})
			}
		}
		f.Close()
	}
	c.hs[abs] = hs
	return hs
}

// heading is the line of the heading anchor names in abs (0 when none):
// GitHub's slug of the heading, or the heading itself.
func (c *pageCache) heading(abs, anchor string) int {
	a := strings.ToLower(anchor)
	for _, h := range c.headings(abs) {
		if h.slug == a || strings.ToLower(h.text) == a || slugHeading(h.text) == slugHeading(anchor) {
			return h.line
		}
	}
	return 0
}

func (c *pageCache) lines(abs string) int {
	if n, ok := c.ns[abs]; ok {
		return n
	}
	if c.ns == nil {
		c.ns = map[string]int{}
	}
	b, _ := os.ReadFile(abs)
	n := strings.Count(string(b), "\n")
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	c.ns[abs] = n
	return n
}

// slugHeading is GitHub's anchor for a heading: lower case, spaces to
// hyphens, punctuation dropped (a dot too: orders.OrderPricing is
// ordersorderpricing).
func slugHeading(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FixCodeMap sends the code map's problems back to Discover: a paused
// Discover gets them as requested changes, otherwise it runs again with
// them.
// isPlaceholder: a value a script printed for a field it did not have
// (JavaScript's undefined, a null, an object printed as text).
func isPlaceholder(v string) bool {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(v), "`*_")) {
	case "undefined", "null", "nan", "none", "[object object]", "<nil>", "nil":
		return true
	}
	return false
}

// placeholderFieldRE: a "Field: undefined" line of a unit page.
var placeholderFieldRE = regexp.MustCompile(`^\s*(?:[-*]\s+)?([*_]{0,2}[A-Za-z][A-Za-z /()'-]{0,40}[*_]{0,2})\s*:\s*[*_]{0,2}\s*` + "`?" + `(undefined|null|NaN|\[object Object\]|<nil>)` + "`?" + `\s*[*_]{0,2}\s*\.?\s*$`)

func (h *Hub) FixCodeMap() (string, error) {
	m, err := h.CodeMapOf()
	if err != nil {
		return "", err
	}
	if len(m.Problems) == 0 {
		return "", errors.New("the code map has no problems to fix")
	}
	h.mu.RLock()
	stepID, status, last := "", "", ""
	if h.wf != nil {
		for _, s := range h.wf.Steps {
			if s.ID == "discover" {
				stepID, status, last = s.ID, s.Status, s.LastRun
			}
		}
	}
	h.mu.RUnlock()
	if stepID == "" {
		return "", errors.New("this workflow has no Discover step: open Change, Refactor, Modernize or Migrate")
	}
	fb := codeMapFeedback(m)
	if status != "paused" || last == "" {
		// a new run: say why in the record (a decision on a paused run is
		// recorded with its feedback)
		h.recordTrackEntries(stepID, harness.Entry{Step: stepID, Person: h.me(), Action: harness.ChangesRequested, Doc: "index.md",
			Description: fmt.Sprintf("Fix the code map: %d problem%s", len(m.Problems), plural(len(m.Problems)))})
	}
	if status == "paused" && last != "" {
		return last, h.Decide(last, "changes", fb)
	}
	return h.runStep(stepID, fb)
}

// codeMapFeedback: the problems, as what to fix (at most 60; the rest are
// counted).
func codeMapFeedback(m CodeMap) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The app checked the code map in %s/ and found %d problem%s: links that lead nowhere, or fields that say undefined or null (a script that wrote the pages without the value). Fix each in the baseline (change no code): point a link at the right file, line or heading, add the missing unit or requirement, or remove what no longer exists; write a missing value from the code itself, by hand, not with a script. Then check again that every link in index.md, code-units/ and glossary.md resolves and no field says undefined.\n", m.Path, len(m.Problems), plural(len(m.Problems)))
	for i, p := range m.Problems {
		if i == 60 {
			fmt.Fprintf(&b, "- … and %d more of the same kinds\n", len(m.Problems)-60)
			break
		}
		at := path.Base(p.Doc)
		if p.Line > 0 {
			at += ":" + strconv.Itoa(p.Line)
		}
		what := p.Unit
		if p.Link != "" {
			what = strings.TrimSpace(what + " " + p.Link)
		}
		fmt.Fprintf(&b, "- %s: %s: %s\n", at, what, p.Why)
	}
	return b.String()
}
