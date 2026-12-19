// Package ctxfit chooses which parts of some texts fit a budget of tokens.
//
// A flow's Context step and the Knowledge Builder both have more text than
// one AI call should get. Both fit it the same way, without the AI:
//
//   - repeated parts (the same words, ignoring case and spacing) are left
//     out after their first appearance;
//   - with a purpose, the parts that say nothing about it are left out (a
//     source's start stays, and a source with no part about the purpose
//     keeps its parts, so nothing goes missing without a word);
//   - the budget is shared between sources by priority (high 3, normal 2,
//     low 1), and each source takes its best parts within its share;
//   - what is left goes to the best parts not kept yet, whichever source.
//
// The person can also keep or leave out a part by hand (a Pin): kept parts
// are taken first, whatever the budget says, and left-out parts are never
// taken.
package ctxfit

import (
	"crypto/sha256"
	"math"
	"sort"
	"strings"
	"unicode"
)

// ChunkChars is about how long a part Chunks cuts is.
const ChunkChars = 1200

// Tokens estimates the tokens of a text (about 4 characters each).
func Tokens(s string) int { return (len(s) + 3) / 4 }

var stopWords = map[string]bool{"the": true, "and": true, "for": true, "with": true, "that": true, "this": true, "what": true, "from": true, "are": true, "was": true, "will": true, "should": true, "about": true, "into": true, "which": true, "when": true, "where": true, "how": true, "why": true, "who": true, "all": true, "any": true, "not": true, "but": true, "can": true, "has": true, "have": true, "its": true, "our": true, "your": true, "their": true, "them": true, "they": true, "then": true, "than": true, "there": true, "these": true, "those": true, "does": true, "did": true, "is": true, "be": true, "to": true, "of": true, "in": true, "on": true, "a": true, "an": true, "or": true, "it": true, "as": true, "at": true, "by": true, "we": true, "if": true, "so": true, "do": true, "us": true}

// FocusWords are the words a purpose ranks by.
func FocusWords(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' }) {
		if len(w) < 3 || stopWords[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// Chunks cuts a text at blank lines, then at lines, into parts of about
// ChunkChars.
func Chunks(s string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			out = append(out, t)
		}
		cur.Reset()
	}
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n\n") {
		if cur.Len() > 0 && cur.Len()+len(para) > ChunkChars {
			flush()
		}
		if len(para) <= ChunkChars {
			if cur.Len() > 0 {
				cur.WriteString("\n\n")
			}
			cur.WriteString(para)
			continue
		}
		for _, line := range strings.Split(para, "\n") { // a long paragraph (code): by lines
			for len(line) > ChunkChars {
				flush()
				cur.WriteString(line[:ChunkChars])
				flush()
				line = line[ChunkChars:]
			}
			if cur.Len()+len(line) > ChunkChars {
				flush()
			}
			if cur.Len() > 0 {
				cur.WriteString("\n")
			}
			cur.WriteString(line)
		}
		flush()
	}
	flush()
	return out
}

// Score is how much a text is about the words.
func Score(text string, words []string) float64 {
	if len(words) == 0 {
		return 0
	}
	low := strings.ToLower(text)
	s := 0.0
	for _, w := range words {
		if c := strings.Count(low, w); c > 0 {
			s += 1 + math.Log(float64(c))
		}
	}
	return s / math.Sqrt(float64(len(low)/400+1)) // a little in favour of short, dense parts
}

// Weight is a priority's share of the budget.
func Weight(p string) float64 {
	switch p {
	case "high":
		return 3
	case "low":
		return 1
	}
	return 2
}

// Pin is what the person chose for a part.
type Pin int8

const (
	Auto Pin = 0  // the fitting decides
	Keep Pin = 1  // always kept
	Drop Pin = -1 // never kept
)

// Why a part was kept or left out.
const (
	Kept       = "kept"
	KeptByYou  = "kept by you"
	Repeat     = "repeat"
	OffTopic   = "not about the goal"
	OverBudget = "did not fit the budget"
	LeftByYou  = "left out by you"
)

// Source is one source's parts, in order.
type Source struct {
	Priority string // high | normal | low
	Focus    string // the source's own words to focus on
	Parts    []string
	Pins     []Pin // by part; shorter than Parts (or nil) means Auto for the rest
	// Heads: each part's heading, when it is not in the part's text; it
	// counts for ranking, not for repeats or tokens
	Heads []string
}

// PartUse is what became of one part.
type PartUse struct {
	Tokens int
	Score  float64
	Kept   bool
	Reason string // one of the reasons above
	// RepeatOf: for a repeat, the source and part it repeats
	RepeatOf [2]int
}

// SourceUse is what became of one source.
type SourceUse struct {
	Tokens     int // all of it
	Kept       int // tokens kept
	Chunks     int
	KeptChunks int
	Duplicates int
	Off        int
	Parts      []PartUse
}

// Result is the fitting's outcome.
type Result struct {
	Budget  int
	Used    int
	Focus   []string
	Sources []SourceUse
}

type cand struct {
	src, idx int
	text     string
	score    float64
	keep     bool
}

// Fit chooses the parts that fit the budget.
func Fit(purpose string, budget int, sources []Source) Result {
	focus := FocusWords(purpose)
	res := Result{Budget: budget, Focus: focus, Sources: make([]SourceUse, len(sources))}
	all := make([][]*cand, len(sources))
	seen := map[[32]byte][2]int{}
	pinned := 0
	for si, s := range sources {
		use := &res.Sources[si]
		use.Parts = make([]PartUse, len(s.Parts))
		words := append(append([]string{}, focus...), FocusWords(s.Focus)...)
		var cs []*cand
		for i, t := range s.Parts {
			pu := &use.Parts[i]
			pu.Tokens = Tokens(t)
			use.Tokens += pu.Tokens
			use.Chunks++
			pin := Auto
			if i < len(s.Pins) {
				pin = s.Pins[i]
			}
			if pin == Drop {
				pu.Reason = LeftByYou
				continue
			}
			h := sha256.Sum256([]byte(strings.Join(strings.Fields(strings.ToLower(t)), " ")))
			if first, ok := seen[h]; ok && pin != Keep {
				use.Duplicates++
				pu.Reason, pu.RepeatOf = Repeat, first
				continue
			} else if !ok {
				seen[h] = [2]int{si, i}
			}
			ranked := t
			if i < len(s.Heads) && s.Heads[i] != "" {
				ranked = s.Heads[i] + "\n" + t
			}
			sc := Score(ranked, words)
			if i == 0 {
				sc += 0.5 // a source's start (its title, its summary) is worth keeping
			}
			pu.Score = sc
			if pin == Keep {
				pu.Kept, pu.Reason = true, KeptByYou
				pinned += pu.Tokens
				continue
			}
			cs = append(cs, &cand{src: si, idx: i, text: t, score: sc})
		}
		if len(words) > 0 {
			about := false
			for _, c := range cs {
				about = about || (c.idx > 0 && c.score > 0) || c.score > 0.5
			}
			if about {
				var on []*cand
				for _, c := range cs {
					if c.idx == 0 || c.score > 0 {
						on = append(on, c)
					} else {
						use.Off++
						use.Parts[c.idx].Reason = OffTopic
					}
				}
				cs = on
			}
		}
		all[si] = cs
	}
	// shares by priority; each source takes its best parts within its share
	total := 0.0
	for si := range sources {
		if len(all[si]) > 0 {
			total += Weight(sources[si].Priority)
		}
	}
	room := max(budget-pinned, 0)
	left := room
	for si := range sources {
		if total == 0 || len(all[si]) == 0 {
			continue
		}
		share := int(float64(room) * Weight(sources[si].Priority) / total)
		r := append([]*cand{}, all[si]...)
		sort.SliceStable(r, func(i, j int) bool { return r[i].score > r[j].score })
		for _, c := range r {
			t := Tokens(c.text)
			if t > share {
				continue
			}
			c.keep, share, left = true, share-t, left-t
		}
	}
	// what is left goes to the best parts not kept yet, whichever source
	var rest []*cand
	for si := range sources {
		for _, c := range all[si] {
			if !c.keep {
				rest = append(rest, c)
			}
		}
	}
	sort.SliceStable(rest, func(i, j int) bool {
		wi, wj := rest[i].score*Weight(sources[rest[i].src].Priority), rest[j].score*Weight(sources[rest[j].src].Priority)
		return wi > wj
	})
	for _, c := range rest {
		if t := Tokens(c.text); t <= left {
			c.keep, left = true, left-t
		}
	}
	for si := range sources {
		use := &res.Sources[si]
		for _, c := range all[si] {
			pu := &use.Parts[c.idx]
			if c.keep {
				pu.Kept, pu.Reason = true, Kept
			} else {
				pu.Reason = OverBudget
			}
		}
		for _, pu := range use.Parts {
			if pu.Kept {
				use.Kept += pu.Tokens
				use.KeptChunks++
			}
		}
		res.Used += use.Kept
	}
	return res
}
