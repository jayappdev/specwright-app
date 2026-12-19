package kbbuild

// Structure: the kept items sorted into the template packs' entry types,
// and partitioned into entries, one topic and one type each, written in
// that type's template (internal/kbskill) and checked with the same checks
// save_knowledge runs, so nothing passes here that the save would refuse.
//
// An item's type is the person's, else the AI's (SortKnowledgeItems),
// else a guess from the index's own marker. The plan of entries is made
// here without AI (PlanEntries): the items of one document (or, with
// GroupType, of any document) and one type
// that follow each other go together up to about TargetWords; an item
// over MaxWords is split into parts that link to each other. The person,
// or the AI with a note, can change it.

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/kbskill"
)

// An entry's size in words: what a plan aims for, and the most one entry
// takes before it is split (the base template rule).
const (
	TargetWords = 400
	MaxWords    = 600
)

// Class is an item's entry type, how sure it is (0 to 100) and who chose
// it: you, ai, or guess.
type Class struct {
	Type string `json:"type"`
	Sure int    `json:"sure"`
	By   string `json:"by"`
}

// Plan is one entry: the items it is made from, in order, and once it is
// written, its Markdown (save_knowledge's content: the metadata block and
// the body).
type Plan struct {
	ID string `json:"id"`
	// Num: its id in the entries written, new-<Num>, kept while it is
	// planned (Numbered), so entries can link to each other
	Num   int      `json:"num"`
	Title string   `json:"title"`
	Type  string   `json:"type"`
	Items []string `json:"items"`
	// Part and Parts: a big item split; Part 1 of Parts (0: the whole)
	Part  int `json:"part,omitempty"`
	Parts int `json:"parts,omitempty"`
	// written
	Markdown string    `json:"markdown,omitempty"`
	Stamp    string    `json:"stamp,omitempty"` // of its items' words when written
	By       string    `json:"by,omitempty"`    // ai | you
	Written  time.Time `json:"written,omitzero"`
	// Versions: its earlier Markdown, oldest first (Version.Text), so a
	// rewrite by the AI or by you can be taken back
	Versions []Version `json:"versions,omitempty"`
}

// Rewrite gives a written entry new Markdown. The Markdown it had becomes
// a version, the newest MaxVersions kept; the same words change nothing
// but who wrote them and when.
func (p *Plan) Rewrite(md, stamp, by string, now time.Time) {
	if p.Markdown != "" && strings.TrimSpace(p.Markdown) != strings.TrimSpace(md) {
		p.Versions = append(p.Versions, Version{Text: p.Markdown, By: p.By, At: p.Written})
		if len(p.Versions) > MaxVersions {
			p.Versions = p.Versions[len(p.Versions)-MaxVersions:]
		}
	}
	p.Markdown, p.Stamp, p.By, p.Written = md, stamp, by, now
}

// How the plan groups passages into entries: the passages of one
// document together (the default), or every passage of one type
// together, whatever document it came from.
const (
	GroupDocument = ""
	GroupType     = "type"
)

// guessTypes: the index's own types (kbskill.Types: the section markers
// condensing writes) as the entry type nearest to each.
var guessTypes = map[string]string{
	"capability": "concept", "sub-capability": "concept", "entity": "concept", "concept": "concept", "rule": "business-rule",
	"process": "process", "role": "concept", "metric": "concept", "decision": "decision", "glossary": "term",
	"component": "system", "api": "interface", "data-model": "data-dictionary", "integration": "system", "config": "reference",
	"troubleshooting": "runbook", "convention": "policy",
}

// Guess is an item's type from what the index says of it: an entry type
// it names, the nearest entry type to the index's own, a table as a
// reference, else a concept, unsure.
func Guess(it Item) Class {
	if t, ok := kbskill.LookupType(it.Type); ok && !t.ByPerson {
		return Class{Type: t.Name, Sure: 50, By: "guess"}
	}
	if t := guessTypes[it.Type]; t != "" {
		return Class{Type: t, Sure: 40, By: "guess"}
	}
	if it.Kind == "table" {
		return Class{Type: "reference", Sure: 40, By: "guess"}
	}
	if it.Kind == kbskill.Technical {
		return Class{Type: "system", Sure: 15, By: "guess"}
	}
	return Class{Type: "concept", Sure: 15, By: "guess"}
}

// ClassOf is an item's type: the workspace's, else the guess.
func (ws Workspace) ClassOf(it Item) Class {
	if c, ok := ws.Classes[it.Key]; ok && c.Type != "" {
		return c
	}
	return Guess(it)
}

// Unsure: a type the AI or the guess is less sure of than this is shown
// first, to check.
const Unsure = 60

// Writable reports whether a type is one the AI may write (a pack's type,
// not a person's only).
func Writable(name string) bool {
	t, ok := kbskill.LookupType(name)
	return ok && !t.ByPerson
}

// Words counts words.
func Words(s string) int { return len(strings.Fields(s)) }

// PlanEntries partitions the kept items, in their order, into entries.
func PlanEntries(ws Workspace, kept []Item, text func(key string) string) []Plan {
	across := ws.Group == GroupType
	if across { // each type's passages together, types in the order first seen
		first := map[string]int{}
		for i, it := range kept {
			if _, ok := first[ws.ClassOf(it).Type]; !ok {
				first[ws.ClassOf(it).Type] = i
			}
		}
		kept = slices.Clone(kept)
		slices.SortStableFunc(kept, func(a, b Item) int {
			return first[ws.ClassOf(a).Type] - first[ws.ClassOf(b).Type]
		})
	}
	var out []Plan
	var cur *Plan
	curWords := 0
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
			cur = nil
		}
	}
	docOf := map[string]string{}
	for _, it := range kept {
		docOf[it.Key] = it.Doc
	}
	for _, it := range kept {
		c := ws.ClassOf(it)
		n := Words(text(it.Key))
		if n > MaxWords {
			flush()
			parts := len(Pieces(text(it.Key), (n+TargetWords-1)/TargetWords))
			for p := 1; p <= parts; p++ {
				out = append(out, Plan{Title: fmt.Sprintf("%s (%d of %d)", titleOf(it), p, parts), Type: c.Type, Items: []string{it.Key}, Part: p, Parts: parts})
			}
			continue
		}
		if cur != nil && cur.Type == c.Type && (across || docOf[cur.Items[0]] == it.Doc) && curWords+n <= TargetWords {
			cur.Items = append(cur.Items, it.Key)
			curWords += n
			continue
		}
		flush()
		cur, curWords = &Plan{Title: titleOf(it), Type: c.Type, Items: []string{it.Key}}, n
	}
	flush()
	return Named(out)
}

// titleOf: an entry's title from its first item: its heading's last part,
// else its document's title.
func titleOf(it Item) string {
	h := it.Heading
	if i := strings.LastIndex(h, "›"); i >= 0 {
		h = h[i+len("›"):]
	}
	if h = strings.TrimSpace(h); h != "" {
		return clipTitle(h)
	}
	return clipTitle(strings.TrimSpace(it.Title))
}

func clipTitle(s string) string {
	r := []rune(s)
	if len(r) > 70 {
		return strings.TrimSpace(string(r[:69])) + "…"
	}
	return s
}

// Named gives each entry its id (from its type, items and part, so the same
// entry keeps it when planned again) and a title no other entry has.
func Named(ps []Plan) []Plan {
	seenID := map[string]int{}
	seenTitle := map[string]int{}
	for i := range ps {
		p := &ps[i]
		id := "e" + Stamp(p.Type + "\n" + strings.Join(p.Items, "\n") + "\n" + strconv.Itoa(p.Part))[:8]
		if n := seenID[id]; n > 0 {
			id = fmt.Sprintf("%s-%d", id, n+1)
		}
		seenID[id]++
		p.ID = id
		p.Title = strings.TrimSpace(p.Title)
		if p.Title == "" {
			p.Title = "Untitled"
		}
		k := strings.ToLower(p.Title)
		if n := seenTitle[k]; n > 0 {
			p.Title = fmt.Sprintf("%s (%d)", p.Title, n+1)
		}
		seenTitle[k]++
	}
	return ps
}

// Numbered gives each entry its Num: the one it had before (by ID), else
// the next free one.
func Numbered(ps []Plan, before []Plan) []Plan {
	had := map[string]int{}
	next := 0
	for _, p := range before {
		had[p.ID] = p.Num
		next = max(next, p.Num)
	}
	used := map[int]bool{}
	got := make([]bool, len(ps))
	for i := range ps {
		if n, ok := had[ps[i].ID]; ok && n > 0 && !used[n] {
			ps[i].Num, got[i] = n, true
			used[n] = true
		}
	}
	for i := range ps {
		if !got[i] {
			next++
			ps[i].Num = next
		}
	}
	return ps
}

// EntryID is an entry's id in what is written: new-<Num>.
func EntryID(p Plan) string { return "new-" + strconv.Itoa(p.Num) }

// PieceText is the words of part of an item split for its size (Pieces).
func PieceText(text string, part, parts int) string {
	if parts <= 1 || part < 1 {
		return text
	}
	ps := Pieces(text, parts)
	if part > len(ps) {
		return ""
	}
	return ps[part-1]
}

// Pieces shares an item's words out into at most parts pieces of about
// the same size: by paragraph, and a paragraph bigger than a piece by
// sentence. None is empty.
func Pieces(text string, parts int) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if parts <= 1 {
		return []string{text}
	}
	each := (Words(text) + parts - 1) / parts
	type unit struct {
		s   string
		par bool // starts a paragraph
	}
	var us []unit
	for _, p := range strings.Split(text, "\n\n") {
		if Words(p) <= each {
			us = append(us, unit{p, true})
			continue
		}
		for i, s := range sentences(p) {
			us = append(us, unit{s, i == 0})
		}
	}
	var out []string
	var cur strings.Builder
	n := 0
	for _, u := range us {
		w := Words(u.s)
		if n > 0 && n+w > each && len(out) < parts-1 {
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
			n = 0
		}
		if cur.Len() > 0 {
			if u.par {
				cur.WriteString("\n\n")
			} else {
				cur.WriteString(" ")
			}
		}
		cur.WriteString(strings.TrimSpace(u.s))
		n += w
	}
	if t := strings.TrimSpace(cur.String()); t != "" {
		out = append(out, t)
	}
	return out
}

// sentences splits a paragraph after each ".", "!" or "?" followed by a space.
func sentences(p string) []string {
	var out []string
	start := 0
	for i := 0; i < len(p)-1; i++ {
		if (p[i] == '.' || p[i] == '!' || p[i] == '?') && (p[i+1] == ' ' || p[i+1] == '\n') {
			out = append(out, p[start:i+1])
			start = i + 2
		}
	}
	if start < len(p) {
		out = append(out, p[start:])
	}
	return out
}

// PlanText is an entry's passages, as they are now.
func PlanText(p Plan, text func(string) string) string {
	var parts []string
	for _, k := range p.Items {
		parts = append(parts, PieceText(text(k), p.Part, p.Parts))
	}
	return strings.Join(parts, "\n\n")
}

// CheckPlan says what is wrong with a plan of entries: an unknown type or
// one only a person writes, an item not kept, or in two entries.
func CheckPlan(ps []Plan, kept map[string]bool) error {
	in := map[string]string{}
	for _, p := range ps {
		if strings.TrimSpace(p.Title) == "" {
			return fmt.Errorf("an entry needs a title")
		}
		if !Writable(p.Type) {
			return fmt.Errorf("%q: %q is not a type the AI writes", p.Title, p.Type)
		}
		if len(p.Items) == 0 {
			return fmt.Errorf("%q has no passages", p.Title)
		}
		for _, k := range p.Items {
			if !kept[k] {
				return fmt.Errorf("%q has a passage that is not kept: keep it in Gather, or take it out", p.Title)
			}
			if o, ok := in[k]; ok && (p.Parts == 0 || o != p.Items[0]) {
				return fmt.Errorf("a passage is in two entries, %q and another: move it to one", p.Title)
			}
			in[k] = p.Items[0]
		}
	}
	return nil
}

// Proposed is one entry as the AI partitions: its title, type and items
// (by number).
type Proposed struct {
	Title string
	Type  string
	Nums  []int
}

var numsRe = regexp.MustCompile(`\d+`)

// ParsePartition reads "ENTRY: title | type | 1, 2, 3" lines. An item named
// twice stays in the first entry; types are checked by the caller.
func ParsePartition(reply string, n int) []Proposed {
	var out []Proposed
	seen := map[int]bool{}
	for _, line := range strings.Split(unfence(reply), "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*• "))
		if !strings.HasPrefix(strings.ToUpper(line), "ENTRY") {
			continue
		}
		rest := strings.TrimLeft(strings.TrimSpace(line[len("ENTRY"):]), ": ")
		parts := strings.Split(rest, "|")
		if len(parts) < 3 {
			continue
		}
		p := Proposed{Title: strings.TrimSpace(parts[0]), Type: strings.ToLower(strings.TrimSpace(parts[1]))}
		for _, f := range numsRe.FindAllString(strings.Join(parts[2:], " "), -1) {
			v, _ := strconv.Atoi(f)
			if v >= 1 && v <= n && !seen[v] {
				seen[v] = true
				p.Nums = append(p.Nums, v)
			}
		}
		if p.Title != "" && len(p.Nums) > 0 {
			out = append(out, p)
		}
	}
	return out
}

var sortRe = regexp.MustCompile(`^\s*(?:passage\s*)?(\d+)\s*[:.)\-–]\s*([a-z][a-z-]*)\s*(?:[|(,]\s*(\d{1,3}))?`)

// ParseSort reads "n: type | sure" lines (sure 0 to 100; 50 when not
// given), for the types the AI may write.
func ParseSort(reply string, n int) map[int]Class {
	out := map[int]Class{}
	for _, line := range strings.Split(unfence(reply), "\n") {
		m := sortRe.FindStringSubmatch(strings.ToLower(strings.TrimLeft(strings.TrimSpace(line), "-*• ")))
		if m == nil {
			continue
		}
		v, _ := strconv.Atoi(m[1])
		if v < 1 || v > n || !Writable(m[2]) {
			continue
		}
		sure := 50
		if m[3] != "" {
			sure, _ = strconv.Atoi(m[3])
			sure = min(max(sure, 0), 100)
		}
		if _, ok := out[v]; !ok {
			out[v] = Class{Type: m[2], Sure: sure, By: "ai"}
		}
	}
	return out
}

// ItemType is one kept item with its type, for Structure.
type ItemType struct {
	Key   string `json:"key"`
	Type  string `json:"type"`
	Pack  string `json:"pack"`
	Sure  int    `json:"sure"`
	By    string `json:"by"`
	Entry string `json:"entry,omitempty"` // the id of the entry it is in
}

// EntryView is one planned entry as Structure shows it.
type EntryView struct {
	Plan
	Pack     string            `json:"pack"`
	Kind     string            `json:"kind"`
	Words    int               `json:"words"` // of its passages, or of its body once written
	Stale    bool              `json:"stale"` // its passages changed since it was written
	Problems []kbskill.Problem `json:"problems"`
	Block    bool              `json:"block"` // a problem stops it being saved
	Sources  []string          `json:"sources"`
}

// TypeInfo is one type the AI writes, for choosing it: its pack, what it
// is for and its headings.
type TypeInfo struct {
	Name     string   `json:"name"`
	Pack     string   `json:"pack"`
	Label    string   `json:"label"` // the pack's
	Pick     string   `json:"pick"`
	Headings []string `json:"headings"`
}

// Types are the types the AI writes, pack by pack.
func Types() []TypeInfo {
	var out []TypeInfo
	for _, p := range kbskill.Packs {
		for _, t := range kbskill.EntryTypes {
			if t.Pack != p.Name || t.ByPerson {
				continue
			}
			ti := TypeInfo{Name: t.Name, Pack: p.Name, Label: p.Label, Pick: t.Pick}
			for _, sec := range t.Sections {
				h := sec.Title
				if sec.Optional {
					h += " (optional)"
				}
				ti.Headings = append(ti.Headings, h)
			}
			out = append(out, ti)
		}
	}
	return out
}

// Structured is the Structure step.
type Structured struct {
	Types    []TypeInfo     `json:"types"`
	Items    []ItemType     `json:"items"`
	Entries  []EntryView    `json:"entries"`
	Packs    map[string]int `json:"packs"` // kept items by pack
	Unsure   int            `json:"unsure"`
	Unplaced []string       `json:"unplaced"` // kept items in no entry
	Written  int            `json:"written"`
	Blocked  int            `json:"blocked"`
}

// Structure is the step for the kept items, with each written entry
// checked as save_knowledge checks it.
func Structure(ws Workspace, g Gathered, text func(string) string, o kbskill.CheckOptions) Structured {
	st := Structured{Types: Types(), Items: []ItemType{}, Entries: []EntryView{}, Packs: map[string]int{}, Unplaced: []string{}}
	in := map[string]string{}
	for _, p := range ws.Entries {
		for _, k := range p.Items {
			if _, ok := in[k]; !ok {
				in[k] = p.ID
			}
		}
	}
	at := map[string]Item{}
	for _, it := range g.Items {
		at[it.Key] = it
		if !it.Kept {
			continue
		}
		c := ws.ClassOf(it)
		t, _ := kbskill.LookupType(c.Type)
		st.Items = append(st.Items, ItemType{Key: it.Key, Type: c.Type, Pack: t.Pack, Sure: c.Sure, By: c.By, Entry: in[it.Key]})
		st.Packs[t.Pack]++
		if c.By != "you" && c.Sure < Unsure {
			st.Unsure++
		}
		if in[it.Key] == "" {
			st.Unplaced = append(st.Unplaced, it.Key)
		}
	}
	for _, p := range ws.Entries {
		t, _ := kbskill.LookupType(p.Type)
		v := EntryView{Plan: p, Pack: t.Pack, Kind: t.Kind(), Problems: []kbskill.Problem{}, Sources: []string{}}
		live := true
		for _, k := range p.Items {
			it, ok := at[k]
			if !ok || !it.Kept {
				live = false
				continue
			}
			if !slices.Contains(v.Sources, it.Title) {
				v.Sources = append(v.Sources, it.Title)
			}
		}
		v.Words = Words(PlanText(p, text))
		if p.Markdown != "" {
			st.Written++
			v.Stale = !live || Stamp(PlanText(p, text)) != p.Stamp
			es, stray, err := kbskill.ParseEntries(p.Markdown)
			switch {
			case err != nil:
				v.Problems = []kbskill.Problem{{Entry: 1, Check: "B1", Block: true, Text: err.Error()}}
			default:
				if len(es) == 1 {
					v.Words = Words(kbskill.StripMarkers(es[0].Body))
				}
				v.Problems = kbskill.Check(es, stray, o)
				if len(es) > 1 {
					v.Problems = append(v.Problems, kbskill.Problem{Entry: 2, Check: "B1", Block: true, Text: "One entry here, please: move the others to entries of their own."})
				}
			}
			v.Block = kbskill.Blocking(v.Problems)
			if v.Block {
				st.Blocked++
			}
		} else if !live {
			v.Stale = true
		}
		st.Entries = append(st.Entries, v)
	}
	return st
}
