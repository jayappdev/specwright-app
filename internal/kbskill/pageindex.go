package kbskill

import (
	"fmt"
	"regexp"
	"strings"
)

// Heading is one section heading of a page, with its classification.
type Heading struct {
	Level  int    `json:"level"`
	Title  string `json:"title"`
	Anchor string `json:"anchor"` // its link target in the page ("#" + Anchor)
	Class  Class  `json:"class"`
	// Path: its heading and those above it ("Refunds › Limits")
	Path string `json:"path,omitempty"`
	// Text: the section's own text, up to the next heading (markers in it)
	Text string `json:"-"`
}

var reHeading = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)

// Anchor is a heading's link target as Markdown viewers make it: lower
// case, punctuation dropped, spaces as hyphens.
func Anchor(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case r == ' ' || r == '-':
			b.WriteRune('-')
		case r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Outline lists a page's ## to #### headings, each classified: by its
// marker, or guessed from its text (doc names the page for the guess).
// The page's own index, which the app writes, is left out.
func Outline(doc, md string) []Heading {
	md = stripIndex(md)
	var out []Heading
	var secs []Section
	var stack []string
	inFence, collect := false, false
	for _, l := range strings.Split(md, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		if m := reHeading.FindStringSubmatch(l); m != nil && !inFence {
			level := len(m[1])
			if level == 1 {
				stack, collect = stack[:0], false
				continue
			}
			for len(stack) > level-2 {
				stack = stack[:len(stack)-1]
			}
			stack = append(stack, m[2])
			if level <= 4 {
				out = append(out, Heading{Level: level, Title: m[2], Anchor: Anchor(m[2])})
				secs = append(secs, Section{Heading: strings.Join(stack, " › ")})
			}
			collect = level <= 4
			continue
		}
		if collect && len(secs) > 0 {
			secs[len(secs)-1].Text += l + "\n"
		}
	}
	for i, c := range ClassifyDoc(doc, secs) {
		out[i].Class = c
		out[i].Path = secs[i].Heading
		out[i].Text = strings.TrimSpace(secs[i].Text)
	}
	return out
}

// Prop is one page property.
type Prop struct{ Name, Value string }

const (
	indexStart = "<!-- kb-index -->"
	indexEnd   = "<!-- /kb-index -->"
)

var reIndex = regexp.MustCompile(`(?s)\n?` + regexp.QuoteMeta(indexStart) + `.*?` + regexp.QuoteMeta(indexEnd) + `\n?`)

func stripIndex(md string) string { return reIndex.ReplaceAllString(md, "\n") }

// StripIndex removes the page's own index that WithIndex wrote (what is
// searched is the sections, not their list).
func StripIndex(md string) string { return strings.TrimLeft(stripIndex(md), "\n") }

// Counts says how many sections of a page are of each kind.
func Counts(hs []Heading) map[string]int {
	n := map[string]int{}
	for _, h := range hs {
		n[h.Class.Kind]++
	}
	return n
}

// KindsLabel says which kinds a page holds: "Business", "Technical" or
// "Business and technical".
func KindsLabel(n map[string]int) string {
	switch {
	case n[Business] > 0 && n[Technical] > 0:
		return "Business and technical"
	case n[Technical] > 0:
		return "Technical"
	case n[Business] > 0:
		return "Business"
	}
	return ""
}

// KindLabel is a kind as people read it.
func KindLabel(k string) string {
	switch k {
	case Business:
		return "Business"
	case Technical:
		return "Technical"
	}
	return ""
}

// WithIndex returns the page with its own index after its title (and
// page marker): its properties, then "On this page", each section and
// subsection with its kind, type, summary and keywords, linked. Writing
// it again replaces the one before.
func WithIndex(doc, md string, props []Prop) string {
	md = strings.TrimRight(stripIndex(md), "\n")
	hs := Outline(doc, md)
	var b strings.Builder
	b.WriteString(indexStart + "\n")
	if len(props) > 0 {
		b.WriteString("| Page property | Value |\n|---|---|\n")
		for _, p := range props {
			if p.Value != "" {
				fmt.Fprintf(&b, "| %s | %s |\n", cell(p.Name), cell(p.Value))
			}
		}
		b.WriteString("\n")
	}
	if len(hs) > 0 {
		b.WriteString("**On this page**\n\n| Section | Kind | Type | Summary | Keywords |\n|---|---|---|---|---|\n")
		for _, h := range hs {
			ind := strings.Repeat("↳ ", max(0, h.Level-2))
			fmt.Fprintf(&b, "| %s[%s](#%s) | %s | %s | %s | %s |\n", ind, cell(h.Title), h.Anchor, KindLabel(h.Class.Kind), h.Class.Type, cell(h.Class.Summary), cell(strings.Join(h.Class.Keywords, ", ")))
		}
	}
	b.WriteString(indexEnd)
	block := b.String()
	// after the title and the page marker, else at the top
	lines := strings.Split(md, "\n")
	at, from := 0, 0
	// a knowledge entry's metadata block stays first
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for j := 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "---" {
				at, from = j+1, j+1
				break
			}
		}
	}
	for i, l := range lines {
		if i < from {
			continue
		}
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "# ") || rePage.MatchString(t) {
			at = i + 1
			continue
		}
		break
	}
	head := strings.TrimRight(strings.Join(lines[:at], "\n"), "\n")
	rest := strings.TrimLeft(strings.Join(lines[at:], "\n"), "\n")
	if head != "" {
		head += "\n\n"
	}
	return head + block + "\n\n" + rest + "\n"
}

// cell keeps a value inside one table cell
func cell(s string) string {
	return strings.TrimSpace(strings.NewReplacer("|", "\\|", "\n", " ").Replace(s))
}

// Normalize makes notes follow the skill's format at no AI cost: a marker
// (its kind and type guessed) after each ## to #### heading that has none,
// and the page's own index at the top, when it has sections.
func Normalize(doc, md string) string {
	md = stripIndex(md)
	hs := Outline(doc, md)
	if len(hs) == 0 {
		return strings.TrimSpace(md)
	}
	lines := strings.Split(md, "\n")
	var out []string
	k, inFence := 0, false
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		out = append(out, l)
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		m := reHeading.FindStringSubmatch(l)
		if m == nil || inFence || len(m[1]) == 1 || len(m[1]) > 4 || k >= len(hs) {
			continue
		}
		h := hs[k]
		k++
		// a marker already there (blank lines aside)
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
			j++
		}
		if j < len(lines) && reMarker.MatchString(lines[j]) {
			continue
		}
		out = append(out, Marker(h.Class))
	}
	md = strings.Join(out, "\n")
	n := Counts(Outline(doc, md))
	return strings.TrimSpace(WithIndex(doc, md, []Prop{{Name: "Holds", Value: KindsLabel(n)}}))
}
