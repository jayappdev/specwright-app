package builtin

// app_guide: the FlowWright guide (guide/*.md, built into the app), so the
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

var (
	guideOnce sync.Once
	guideIdx  []guideSection
	guidePage = map[string]string{} // page name → its whole text
	guideList []string              // page names, in order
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

func loadGuide() {
	guideOnce.Do(func() {
		names, _ := fs.Glob(guideFS, "guide/*.md")
		sort.Strings(names)
		for _, n := range names {
			b, _ := guideFS.ReadFile(n)
			page := strings.TrimSuffix(strings.TrimPrefix(n, "guide/"), ".md")
			text := string(b)
			guidePage[page] = text
			guideList = append(guideList, page)
			title := page
			if strings.HasPrefix(text, "# ") {
				title = strings.TrimSpace(strings.SplitN(text[2:], "\n", 2)[0])
			}
			for i, part := range strings.Split("\n"+text, "\n## ") {
				heading, body := "", part
				if i > 0 {
					l := strings.SplitN(part, "\n", 2)
					heading = strings.TrimSpace(l[0])
					body = ""
					if len(l) > 1 {
						body = l[1]
					}
				}
				body = strings.TrimSpace(body)
				if i == 0 && strings.HasPrefix(body, "# ") { // the page's title line
					body = strings.TrimSpace(strings.SplitN(body, "\n", 2)[len(strings.SplitN(body, "\n", 2))-1])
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
				guideIdx = append(guideIdx, s)
			}
		}
	})
}

func appGuide(_ context.Context, _ *Box, a args) (string, error) {
	loadGuide()
	if t := strings.ToLower(strings.TrimSpace(a.str("topic"))); t != "" {
		for _, p := range guideList {
			if p == t || strings.Contains(strings.ToLower(strings.SplitN(guidePage[p], "\n", 2)[0]), t) {
				return guidePage[p], nil
			}
		}
	}
	q := guideWords(a.str("query") + " " + a.str("topic"))
	if len(q) == 0 {
		var b strings.Builder
		b.WriteString("The FlowWright guide. Pages (ask with topic for a whole page, or query to search):\n")
		for _, p := range guideList {
			var hs []string
			for _, s := range guideIdx {
				if s.page == p && s.heading != "" {
					hs = append(hs, s.heading)
				}
			}
			fmt.Fprintf(&b, "- %s: %s", p, strings.TrimPrefix(strings.SplitN(guidePage[p], "\n", 2)[0], "# "))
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
	for i := range guideIdx {
		s := &guideIdx[i]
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
		return "Nothing in the FlowWright guide matches. Call app_guide with no arguments for its pages.", nil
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
		fmt.Fprintf(&b, "## %s (page %s)\n%s\n\n", where, h.s.page, h.s.text)
	}
	return strings.TrimSpace(b.String()), nil
}
