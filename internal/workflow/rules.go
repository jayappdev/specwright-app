package workflow

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// Rules that name files (Rule.Files) are loaded only where they apply,
// like a steering file that loads for matching files: a slice's prompt
// carries the ones matching the slice's files, a step whose files are not
// known carries them all, each marked with its files, and the agent's
// instruction file (ContextDoc, read in every session) only lists them.

// chosenRules: the profile's rules chosen for the workflow, with text.
func chosenRules(w *Workflow, p *Profile) []Rule {
	var out []Rule
	for _, r := range p.Rules {
		if chosen(w.Context.Rules, r.ID) && strings.TrimSpace(r.Text) != "" {
			out = append(out, r)
		}
	}
	return out
}

// rulesBlock is a step prompt's rules. files are the run's files (nil:
// not known): a rule naming files is given when one of them matches, and
// when they are not known it is given with its files named.
func rulesBlock(w *Workflow, p *Profile, files []string) string {
	var all, scoped []Rule
	for _, r := range chosenRules(w, p) {
		switch {
		case len(r.Files) == 0:
			all = append(all, r)
		case files == nil || r.Matches(files):
			scoped = append(scoped, r)
		}
	}
	var b strings.Builder
	if len(all) > 0 {
		b.WriteString("\n## Rules\n")
		for _, r := range all {
			b.WriteString(ruleItem(r))
		}
	}
	if len(scoped) > 0 {
		if files == nil {
			b.WriteString("\n## Rules for some files (apply each one only to the files it names)\n")
		} else {
			b.WriteString("\n## Rules for this run's files\n")
		}
		for _, r := range scoped {
			b.WriteString(ruleItem(r))
		}
	}
	return b.String()
}

// contextRules is the instruction file's rules: those for every file in
// full, those naming files by their id and files only (a step's prompt
// gives their text when the step changes such files).
func contextRules(w *Workflow, p *Profile) string {
	var all, scoped []Rule
	for _, r := range chosenRules(w, p) {
		if len(r.Files) == 0 {
			all = append(all, r)
		} else {
			scoped = append(scoped, r)
		}
	}
	var b strings.Builder
	if len(all) > 0 {
		b.WriteString("\n### Rules\n")
		for _, r := range all {
			fmt.Fprintf(&b, "- %s: %s\n", r.ID, strings.ReplaceAll(strings.TrimSpace(r.Text), "\n", "\n  "))
		}
	}
	if len(scoped) > 0 {
		b.WriteString("\n### Rules for some files\nEach step's prompt gives one of these in full when the step changes files it names.\n")
		for _, r := range scoped {
			fmt.Fprintf(&b, "- %s: %s\n", r.ID, codeList(r.Files))
		}
	}
	return b.String()
}

// ruleItem is one rule as a bullet; a rule may be multi-line Markdown,
// indented under its bullet.
func ruleItem(r Rule) string {
	id := r.ID
	if len(r.Files) > 0 {
		id += " (" + codeList(r.Files) + ")"
	}
	return fmt.Sprintf("- %s: %s\n", id, strings.ReplaceAll(strings.TrimSpace(r.Text), "\n", "\n  "))
}

func codeList(ps []string) string {
	q := make([]string, len(ps))
	for i, p := range ps {
		q[i] = "`" + p + "`"
	}
	return strings.Join(q, ", ")
}

// filesLine is the "Files:" line that starts a rule's body in rules.md
// (the bulk editor reads it back: frontend/src/lib/richtext.js).
func filesLine(ps []string) string {
	if len(ps) == 0 {
		return ""
	}
	return "Files: " + codeList(ps) + "\n\n"
}

// Matches tells whether any of files (project-relative, "/"-separated)
// matches one of the rule's patterns. A pattern without "/" matches a
// file's name in any folder ("*.sql"); with one it matches from the
// project folder, "**" standing for any number of folders ("src/**/*.java",
// "db/**"). A rule naming no files matches everything.
func (r Rule) Matches(files []string) bool {
	if len(r.Files) == 0 {
		return true
	}
	for _, p := range r.Files {
		re := globRegexp(p)
		if re == nil {
			continue
		}
		for _, f := range files {
			f = strings.TrimPrefix(path.Clean(strings.ReplaceAll(f, "\\", "/")), "./")
			if !strings.Contains(strings.TrimPrefix(strings.TrimSpace(p), "./"), "/") {
				f = path.Base(f)
			}
			if re.MatchString(f) {
				return true
			}
		}
	}
	return false
}

// globRegexp turns a file pattern into an anchored regexp: "**" any
// number of folders, "*" and "?" within one, a trailing "/" a folder and
// all under it. nil for an empty pattern.
func globRegexp(p string) *regexp.Regexp {
	p = strings.TrimPrefix(strings.TrimSpace(strings.ReplaceAll(p, "\\", "/")), "./")
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return nil
	}
	if strings.HasSuffix(p, "/") {
		p += "**"
	}
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c == '*' && i+1 < len(p) && p[i+1] == '*':
			i++
			if i+1 < len(p) && p[i+1] == '/' { // "**/": no folder or several
				i++
				b.WriteString("(?:.*/)?")
			} else {
				b.WriteString(".*")
			}
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return re
}
