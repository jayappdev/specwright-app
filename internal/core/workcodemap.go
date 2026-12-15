package core

// code_map: the baseline's index of the code (codemap.go), answered by
// part for a chat: a unit (its index row, its page, who uses it, its
// requirements, its glossary terms, and the work that changed it, with the
// persona that led that step and the knowledge it drew on), a
// requirement, a file, a word, a glossary term.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"workflowstudio/internal/harness"
	"workflowstudio/internal/textutil"
)

// CodeMapQuery is one code_map call.
type CodeMapQuery struct {
	Unit, Requirement, File, Query, Term string
}

// CodeMapAnswer answers code_map.
func (h *Hub) CodeMapAnswer(q CodeMapQuery) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	dir, project := h.trackProjectDir(root)
	m := readCodeMap(root, project)
	if !m.Exists {
		return "", fmt.Errorf("there is no code map yet: Discover writes it (%s/index.md); read the code itself with text_search and read_file", m.Path)
	}
	base := filepath.Join(dir, baselineDir)
	var b strings.Builder
	switch {
	case q.Unit != "":
		us := unitsNamed(m, q.Unit)
		if len(us) == 0 {
			return "", fmt.Errorf("no code unit %q in the index; search with query", q.Unit)
		}
		if len(us) > 1 {
			b.WriteString(fmt.Sprintf("%d units match %q; ask for one by its id:\n", len(us), q.Unit))
			for _, u := range us {
				b.WriteString(unitLine(u) + "\n")
			}
			return b.String(), nil
		}
		h.unitDetail(&b, root, dir, base, m, us[0])
	case q.Requirement != "":
		id := strings.ToUpper(strings.TrimSpace(q.Requirement))
		fmt.Fprintf(&b, "# %s\n", id)
		for _, l := range linesWith(filepath.Join(base, "requirements.md"), id) {
			b.WriteString(l + "\n")
		}
		b.WriteString("\n## Code units that do it\n")
		n := 0
		for _, u := range m.Units {
			for _, r := range u.Requirements {
				if r == id {
					b.WriteString(unitLine(u) + "\n")
					n++
				}
			}
		}
		if n == 0 {
			b.WriteString("None in the index.\n")
		}
		if ws := worksTouching(dir, "", id); len(ws) > 0 {
			b.WriteString("\n## Work that added, changed or kept it\n" + strings.Join(ws, "\n") + "\n")
		}
	case q.File != "":
		f := strings.TrimPrefix(filepath.ToSlash(q.File), "./")
		fmt.Fprintf(&b, "# Code units in %s\n", f)
		n := 0
		for _, u := range m.Units {
			if u.File != "" && (strings.HasSuffix("/"+u.File, "/"+f) || strings.HasSuffix(u.File, f)) {
				b.WriteString(unitLine(u) + "\n")
				n++
			}
		}
		if n == 0 {
			b.WriteString("None in the index: read the file itself.\n")
		}
	case q.Term != "":
		n := 0
		for _, t := range m.Glossary {
			if strings.EqualFold(t.Term, q.Term) || strings.Contains(strings.ToLower(t.Term+" "+t.Aliases), strings.ToLower(q.Term)) {
				fmt.Fprintf(&b, "- **%s**: %s", t.Term, t.Meaning)
				if t.Aliases != "" {
					b.WriteString(" (also: " + t.Aliases + ")")
				}
				if len(t.Units) > 0 {
					b.WriteString(" · units " + strings.Join(t.Units, ", "))
				}
				if len(t.Requirements) > 0 {
					b.WriteString(" · " + strings.Join(t.Requirements, ", "))
				}
				b.WriteString("\n")
				n++
			}
		}
		if n == 0 {
			fmt.Fprintf(&b, "No glossary term %q.\n", q.Term)
		}
	case q.Query != "":
		words := strings.Fields(strings.ToLower(q.Query))
		match := func(s string) bool {
			s = strings.ToLower(s)
			for _, w := range words {
				if !strings.Contains(s, w) {
					return false
				}
			}
			return true
		}
		n := 0
		for _, u := range m.Units {
			if match(strings.Join(append([]string{u.ID, u.Kind, u.Module, u.File, u.Summary}, u.Requirements...), " ")) {
				b.WriteString(unitLine(u) + "\n")
				if n++; n == 25 {
					b.WriteString("… more: narrow the words\n")
					break
				}
			}
		}
		for _, t := range m.Glossary {
			if match(t.Term + " " + t.Aliases + " " + t.Meaning) {
				fmt.Fprintf(&b, "- glossary: **%s**: %s\n", t.Term, t.Meaning)
				n++
			}
		}
		if n == 0 {
			b.WriteString("Nothing in the code map matches: search the code with text_search, or the baseline with search_knowledge.\n")
		}
	default:
		fmt.Fprintf(&b, "# Code map (%s/index.md, commit %s", m.Path, textutil.FirstNonEmpty(m.Commit, "?"))
		if !m.Current {
			b.WriteString(", older than the code")
		}
		fmt.Fprintf(&b, ")\n%d modules, %d code units, %d glossary terms", len(m.Modules), len(m.Units), len(m.Glossary))
		if len(m.Problems) > 0 {
			fmt.Fprintf(&b, ", %d broken links", len(m.Problems))
		}
		b.WriteString("\n\n## Modules\n")
		for _, md := range m.Modules {
			fmt.Fprintf(&b, "- %s (%s): %s · %d units\n", md.Name, md.Path, md.Purpose, md.Units)
		}
		if m.Coverage != "" {
			b.WriteString("\n## Coverage\n" + m.Coverage + "\n")
		}
		b.WriteString("\nAsk for a unit, a requirement, a file, a term or some words for more.\n")
	}
	return b.String(), nil
}

func unitsNamed(m CodeMap, q string) []CodeUnit {
	n := normID(q)
	var exact, part []CodeUnit
	for _, u := range m.Units {
		id := normID(u.ID)
		switch {
		case id == n:
			exact = append(exact, u)
		case strings.HasSuffix(id, "."+n) || strings.HasSuffix(id, n) || strings.Contains(id, n):
			part = append(part, u)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return part
}

func unitLine(u CodeUnit) string {
	s := "- " + u.ID
	if u.Kind != "" {
		s += " (" + u.Kind + ")"
	}
	if u.File != "" {
		s += " " + u.File
		if u.Line > 0 {
			s += fmt.Sprintf(":%d", u.Line)
		}
	}
	if u.Summary != "" {
		s += ": " + u.Summary
	}
	if len(u.Requirements) > 0 {
		s += " · " + strings.Join(u.Requirements, ", ")
	}
	return s
}

// unitDetail: everything the baseline and the work records say about one
// unit.
func (h *Hub) unitDetail(b *strings.Builder, root, dir, base string, m CodeMap, u CodeUnit) {
	fmt.Fprintf(b, "# %s\n%s\n", u.ID, unitLine(u))
	if len(u.Tests) > 0 {
		b.WriteString("Tests: " + strings.Join(u.Tests, ", ") + "\n")
	} else {
		b.WriteString("Tests: none named\n")
	}
	if u.Doc != "" {
		if sec := pageSection(filepath.Join(root, filepath.FromSlash(u.Doc)), u.DocLine); sec != "" {
			fmt.Fprintf(b, "\n## Its page (%s)\n%s\n", u.Doc, sec)
		}
	}
	// who mentions it: other units' pages
	var users []string
	files, _ := filepath.Glob(filepath.Join(base, "code-units", "*.md"))
	short := u.ID[strings.LastIndex(u.ID, ".")+1:]
	pages := &pageCache{}
	for _, f := range files {
		hs := pages.headings(f)
		text, _ := os.ReadFile(f)
		lines := strings.Split(string(text), "\n")
		for i, hd := range hs {
			if hd.level != 3 || normID(hd.text) == normID(u.ID) {
				continue
			}
			end := len(lines)
			if i+1 < len(hs) {
				end = hs[i+1].line - 1
			}
			body := strings.Join(lines[hd.line:min(end, len(lines))], "\n")
			if strings.Contains(body, u.ID) || strings.Contains(body, "#"+slugHeading(u.ID)) || strings.Contains(body, "["+short+"]") {
				users = append(users, hd.text)
			}
		}
	}
	if len(users) > 0 {
		b.WriteString("\n## Mentioned by\n- " + strings.Join(users, "\n- ") + "\n")
	}
	if len(u.Requirements) > 0 {
		b.WriteString("\n## Its requirements\n")
		for _, id := range u.Requirements {
			for _, l := range linesWith(filepath.Join(base, "requirements.md"), id) {
				b.WriteString(l + "\n")
			}
		}
	}
	var terms []string
	for _, t := range m.Glossary {
		for _, x := range t.Units {
			if normID(x) == normID(u.ID) {
				terms = append(terms, t.Term+": "+t.Meaning)
			}
		}
	}
	if len(terms) > 0 {
		b.WriteString("\n## Glossary terms it holds\n- " + strings.Join(terms, "\n- ") + "\n")
	}
	if ws := worksTouching(dir, u.File, ""); len(ws) > 0 {
		b.WriteString("\n## Work that changed it (the impact maps), with who led it and what they drew on\n" + strings.Join(ws, "\n") + "\n")
	}
}

// pageSection: a unit's section of its page, from its heading to the next
// heading of the same or a higher level (at most 6000 characters).
func pageSection(abs string, line int) string {
	if line <= 0 {
		return ""
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(b), "\n")
	if line > len(lines) {
		return ""
	}
	lvl := len(lines[line-1]) - len(strings.TrimLeft(lines[line-1], "#"))
	end := len(lines)
	for i := line; i < len(lines); i++ {
		if m := headingRE.FindStringSubmatch(strings.TrimSpace(lines[i])); m != nil && len(m[1]) <= lvl {
			end = i
			break
		}
	}
	s := strings.TrimSpace(strings.Join(lines[line-1:end], "\n"))
	if len(s) > 6000 {
		s = s[:6000] + "…"
	}
	return s
}

// linesWith: the lines of a file that name id (as a word).
func linesWith(path, id string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, id) && !strings.Contains(l, id+"0") && len(out) < 8 {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out
}

// worksTouching: the track work whose impact map names file (or the
// requirement id), each with why, and the persona and knowledge of the
// steps that changed code there.
func worksTouching(dir, file, req string) []string {
	var out []string
	for _, kind := range []string{"changes", "bugs"} {
		for _, f := range workFolders(dir, kind) {
			abs := filepath.Join(dir, kind, f)
			raw, err := os.ReadFile(filepath.Join(abs, "impact.json"))
			if err != nil {
				continue
			}
			var im Impact
			if json.Unmarshal(raw, &im) != nil {
				continue
			}
			var why []string
			if file != "" {
				for _, x := range im.Files {
					if x.Path != "" && (strings.HasSuffix(file, x.Path) || strings.HasSuffix(x.Path, file)) {
						why = append(why, textutil.FirstNonEmpty(x.Why, "changed")+" (risk "+textutil.FirstNonEmpty(x.Risk, "?")+")")
					}
				}
			}
			if req != "" {
				for _, r := range im.Requirements {
					if r.ID == req || strings.Contains(r.Text, req) {
						why = append(why, r.Kind+" "+r.ID+": "+r.Text)
					}
				}
			}
			if len(why) == 0 {
				continue
			}
			l := fmt.Sprintf("- %s/%s (%s): %s", kind, f, trackNameOf(abs, kind), strings.Join(why, "; "))
			if v, _ := workVerdict(abs); v != "" {
				l += " · " + v
			}
			if who := whoChanged(abs); who != "" {
				l += "\n  " + who
			}
			out = append(out, l)
		}
	}
	return out
}

// whoChanged: from a work's record, the personas that ran its code-changing
// steps and the knowledge their prompts drew on.
func whoChanged(abs string) string {
	es, _ := harness.Read(filepath.Join(abs, harness.FileName))
	var personas, kbs []string
	seen := map[string]bool{}
	for _, e := range es {
		if e.Action != harness.Consulted || !codeSteps[e.Step] {
			continue
		}
		switch {
		case e.Item != "" && !seen["k"+e.Item]:
			seen["k"+e.Item] = true
			kbs = append(kbs, strings.SplitN(e.Description, ":", 2)[0])
		case e.Item == "" && e.PersonaVersion != "" && !seen["p"+e.PersonaVersion]:
			seen["p"+e.PersonaVersion] = true
			personas = append(personas, e.Step+" by "+strings.Fields(e.PersonaVersion)[0])
		}
	}
	if len(personas) == 0 && len(kbs) == 0 {
		return ""
	}
	s := ""
	if len(personas) > 0 {
		s = "led: " + strings.Join(personas, ", ")
	}
	if len(kbs) > 0 {
		if s != "" {
			s += " · "
		}
		s += "drew on " + strings.Join(kbs, ", ")
	}
	return s
}

// codeSteps: the track steps that change code.
var codeSteps = map[string]bool{"fix": true, "implement": true, "slice": true}
