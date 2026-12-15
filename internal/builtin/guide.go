package builtin

// app_guide: the Workflow Studio guide (guide/*.md, built into the app), so the
// AI can answer questions about the app itself — concepts, screens, how to
// do something, with examples. The guide is split into sections and
// indexed once, on first use; a search returns the best sections.

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"
	"unicode"
)

//go:embed guide/*.md
var guideFS embed.FS

// guideSection is one "## " section of a guide page (or its introduction).
type guideSection struct {
	page, title, heading, text string
	words                      map[string]int // body words
	head                       map[string]bool
}

// GuidePage is a page of the guide: a name, and Markdown whose "## "
// headings split it into sections. The app adds pages of its own at run
// time (Config.Guides: the guides of the project's tools).
type GuidePage struct {
	Name string
	Text string
}

// guideIndex: pages and their sections
type guideIndex struct {
	pages    map[string]string
	order    []string
	sections []guideSection
}

var (
	guideOnce   sync.Once
	guideStatic guideIndex // the built-in pages, indexed once
)

var guideStop = map[string]bool{"the": true, "and": true, "for": true, "are": true, "with": true, "what": true, "how": true, "can": true, "does": true, "this": true, "that": true, "you": true, "your": true, "its": true, "from": true, "into": true, "about": true, "when": true, "which": true, "why": true, "use": true, "using": true, "app": true, "flowwright": true}

func guideWords(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' }) {
		if len(w) < 3 || guideStop[w] {
			continue
		}
		out = append(out, stem(w))
	}
	return out
}

// stem: a light plural/-ing trim, so "flows" finds "flow"
func stem(w string) string {
	for _, suf := range []string{"ing", "es", "s"} {
		if len(w) > len(suf)+3 && strings.HasSuffix(w, suf) {
			return strings.TrimSuffix(w, suf)
		}
	}
	return w
}

func (x *guideIndex) add(page, text string) {
	if x.pages == nil {
		x.pages = map[string]string{}
	}
	x.pages[page] = text
	x.order = append(x.order, page)
	title := page
	if strings.HasPrefix(text, "# ") {
		title = strings.TrimSpace(strings.SplitN(text[2:], "\n", 2)[0])
	}
	for i, part := range strings.Split("\n"+text, "\n## ") {
		heading, body := "", strings.TrimSpace(part)
		if i > 0 {
			l := strings.SplitN(part, "\n", 2)
			heading, body = strings.TrimSpace(l[0]), ""
			if len(l) > 1 {
				body = strings.TrimSpace(l[1])
			}
		} else if strings.HasPrefix(body, "# ") { // the page's title line
			l := strings.SplitN(body, "\n", 2)
			body = ""
			if len(l) > 1 {
				body = strings.TrimSpace(l[1])
			}
		}
		if body == "" {
			continue
		}
		s := guideSection{page: page, title: title, heading: heading, text: body, words: map[string]int{}, head: map[string]bool{}}
		for _, w := range guideWords(body) {
			s.words[w]++
		}
		for _, w := range guideWords(title + " " + heading) {
			s.head[w] = true
		}
		x.sections = append(x.sections, s)
	}
}

func loadGuide() *guideIndex {
	guideOnce.Do(func() {
		names, _ := fs.Glob(guideFS, "guide/*.md")
		sort.Strings(names)
		for _, n := range names {
			b, _ := guideFS.ReadFile(n)
			guideStatic.add(strings.TrimSuffix(strings.TrimPrefix(n, "guide/"), ".md"), string(b))
		}
	})
	return &guideStatic
}

// guideFor: the built-in pages, and the app's own (indexed per call: small)
func (b *Box) guideFor() *guideIndex {
	st := loadGuide()
	if b == nil || b.guides == nil {
		return st
	}
	extra := b.guides()
	if len(extra) == 0 {
		return st
	}
	x := &guideIndex{pages: map[string]string{}, order: append([]string(nil), st.order...), sections: append([]guideSection(nil), st.sections...)}
	for k, v := range st.pages {
		x.pages[k] = v
	}
	for _, p := range extra {
		if _, dup := x.pages[p.Name]; !dup && strings.TrimSpace(p.Text) != "" {
			x.add(p.Name, p.Text)
		}
	}
	return x
}

// guideSectionMax: how much of one section a search returns
const guideSectionMax = 3500

func appGuide(_ context.Context, bx *Box, a args) (string, error) {
	g := bx.guideFor()
	if t := strings.ToLower(strings.TrimSpace(a.str("topic"))); t != "" {
		for _, p := range g.order {
			if p == t || strings.Contains(strings.ToLower(strings.SplitN(g.pages[p], "\n", 2)[0]), t) {
				return g.pages[p], nil
			}
		}
	}
	q := guideWords(a.str("query") + " " + a.str("topic"))
	if len(q) == 0 {
		var b strings.Builder
		b.WriteString("The Workflow Studio guide. Pages (ask with topic for a whole page, or query to search):\n")
		for _, p := range g.order {
			var hs []string
			for _, s := range g.sections {
				if s.page == p && s.heading != "" {
					hs = append(hs, s.heading)
				}
			}
			fmt.Fprintf(&b, "- %s: %s", p, strings.TrimPrefix(strings.SplitN(g.pages[p], "\n", 2)[0], "# "))
			if len(hs) > 12 {
				hs = append(hs[:12], fmt.Sprintf("and %d more", len(hs)-12))
			}
			if len(hs) > 0 {
				fmt.Fprintf(&b, " (%s)", strings.Join(hs, "; "))
			}
			b.WriteString("\n")
		}
		return b.String(), nil
	}
	type hit struct {
		s     *guideSection
		score int
	}
	var hits []hit
	for i := range g.sections {
		s := &g.sections[i]
		n, matched := 0, 0
		for _, w := range q {
			c := s.words[w]
			if s.head[w] {
				c += 6
			}
			if c > 0 {
				matched++
			}
			n += min(c, 8)
		}
		if n > 0 {
			hits = append(hits, hit{s, n + matched*4})
		}
	}
	if len(hits) == 0 {
		return "Nothing in the Workflow Studio guide matches. Call app_guide with no arguments for its pages.", nil
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	max := a.num("max_sections", 4, 1, 8)
	var b strings.Builder
	for i, h := range hits {
		if i == max {
			break
		}
		where := h.s.title
		if h.s.heading != "" {
			where += " › " + h.s.heading
		}
		text := h.s.text
		if len(text) > guideSectionMax {
			text = text[:guideSectionMax] + "… (more: call app_guide with topic " + h.s.page + ")"
		}
		fmt.Fprintf(&b, "## %s (page %s)\n%s\n\n", where, h.s.page, text)
	}
	return strings.TrimSpace(b.String()), nil
}
