package trace

// What the spec_index tool gives the AI: a feature's outline, one section,
// one item. Each answer says how many tokens it is, so a run's reading can
// be counted against the whole documents.

import (
	"fmt"
	"strings"
)

// Total is the tokens of all of docs.
func Total(docs []Doc) int {
	n := 0
	for _, d := range docs {
		n += d.Tokens
	}
	return n
}

func findDoc(docs []Doc, name string) (Doc, bool) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "./")
	for _, try := range []func(d Doc) bool{
		func(d Doc) bool { return d.Name == name || d.Path == name },
		func(d Doc) bool {
			return strings.EqualFold(d.Name, name) || strings.EqualFold(strings.TrimSuffix(d.Name, ".md"), name)
		},
		func(d Doc) bool { return strings.HasSuffix(d.Path, "/"+name) },
	} {
		for _, d := range docs {
			if try(d) {
				return d, true
			}
		}
	}
	return Doc{}, false
}

func docNames(docs []Doc) string {
	ns := make([]string, len(docs))
	for i, d := range docs {
		ns[i] = d.Name
	}
	return strings.Join(ns, ", ")
}

// Outline lists the documents (or one, doc) with their headings, each
// heading's size and the items it mentions.
func Outline(f Feature, docs []Doc, doc string) (string, error) {
	var b strings.Builder
	list := docs
	if doc != "" {
		d, ok := findDoc(docs, doc)
		if !ok {
			return "", fmt.Errorf("no document %q in %s (documents: %s)", doc, f.Name, docNames(docs))
		}
		list = []Doc{d}
	} else {
		fmt.Fprintf(&b, "Feature %s (%s): %d documents, about %s tokens in all. Read a part with section (doc and heading), an item with item, or search.\n", f.Name, f.Dir, len(docs), k(Total(docs)))
	}
	for _, d := range list {
		fmt.Fprintf(&b, "\n## %s (%s tokens)\n", d.Name, k(d.Tokens))
		for _, s := range d.Sections {
			if s.Level == 0 {
				continue
			}
			fmt.Fprintf(&b, "%s- %s (%s", strings.Repeat("  ", max(0, s.Level-1)), s.Heading(), k(s.Tokens))
			if s.Subtree > s.Tokens {
				fmt.Fprintf(&b, "; %s with its subsections", k(s.Subtree))
			}
			b.WriteString(")")
			if len(s.Items) > 0 {
				ids := s.Items
				more := ""
				if len(ids) > 12 {
					ids, more = ids[:12], fmt.Sprintf(" +%d", len(s.Items)-12)
				}
				fmt.Fprintf(&b, " · %s%s", strings.Join(ids, " "), more)
			}
			b.WriteString("\n")
		}
	}
	return b.String(), nil
}

// SectionText is one section of doc with its subsections, cut at max
// characters (saying so). It also gives its tokens.
func SectionText(docs []Doc, doc, heading string, maxChars int) (string, int, error) {
	d, ok := findDoc(docs, doc)
	if !ok {
		return "", 0, fmt.Errorf("no document %q (documents: %s)", doc, docNames(docs))
	}
	if strings.TrimSpace(heading) == "" {
		return clip(d.Path, d.Text, maxChars)
	}
	i, ok := Find(d.Sections, heading)
	if !ok {
		var hs []string
		for _, s := range d.Sections {
			if s.Level > 0 && s.Level <= 3 {
				hs = append(hs, s.Heading())
			}
		}
		return "", 0, fmt.Errorf("no heading %q in %s (headings: %s)", heading, d.Name, strings.Join(hs, "; "))
	}
	return clip(d.Sections[i].Title(), WithSubsections(d.Sections, i), maxChars)
}

func clip(title, text string, maxChars int) (string, int, error) {
	if maxChars <= 0 {
		maxChars = 12000
	}
	note := ""
	if len(text) > maxChars {
		cut := strings.LastIndex(text[:maxChars], "\n")
		if cut < maxChars/2 {
			cut = maxChars
		}
		note = fmt.Sprintf("\n\n[cut at %d of %d characters: read a subsection for the rest]", cut, len(text))
		text = text[:cut]
	}
	out := "# " + title + "\n\n" + text + note
	return out, Tokens(out), nil
}

// ItemText is one item: its text, EARS pattern and findings, and every
// section that mentions it (with the line that does).
func ItemText(docs []Doc, items []Item, id string) (string, int, error) {
	id = strings.ToUpper(strings.TrimSpace(id))
	var b strings.Builder
	found := false
	for _, it := range items {
		if it.ID != id {
			continue
		}
		found = true
		fmt.Fprintf(&b, "%s (%s): %s\n", it.ID, it.Kind, it.Text)
		if !it.Removed.IsZero() {
			b.WriteString("Removed from the spec.\n")
		}
		if it.EARS != nil {
			fmt.Fprintf(&b, "EARS pattern: %s\n", firstNonEmpty(it.Pattern, "none recognised"))
			for _, f := range it.EARS.Findings {
				fmt.Fprintf(&b, "- %s: %s\n", f.Level, f.Message)
			}
		}
	}
	var refs []string
	for _, d := range docs {
		for _, s := range d.Sections {
			if !contains(s.Items, id) {
				continue
			}
			found = true
			line := ""
			for _, ln := range strings.Split(s.Text, "\n") {
				if strings.Contains(ln, id) {
					line = strings.TrimSpace(ln)
					break
				}
			}
			if len(line) > 300 {
				line = line[:300] + "…"
			}
			refs = append(refs, "- "+s.Title()+": "+line)
		}
	}
	if !found {
		return "", 0, fmt.Errorf("no item %s in this feature", id)
	}
	if len(refs) > 0 {
		b.WriteString("\nMentioned in:\n" + strings.Join(refs, "\n") + "\n")
	}
	return b.String(), Tokens(b.String()), nil
}

func k(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}
