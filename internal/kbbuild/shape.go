package kbbuild

// Shape: the person's work on the items before they are structured. An
// edit replaces an item's words and keeps the earlier ones; an order puts
// the items in the person's sequence (the batches follow it); a conflict
// is two or more items that disagree, with what the person chose. All of
// it is kept by item key, so it lasts through indexing again as long as
// the passage's words in its source did not change.
//
// The AI's answers for Shape are read here too (ParseChanges, ParseOrder,
// ParseConflicts): plain markers, read leniently, since a model may wrap
// its answer in a fence or add a line around it.

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MaxVersions: the earlier versions an edit keeps.
const MaxVersions = 10

// Edit is an item's words as the person (or the AI, accepted by the
// person) changed them. Doc, Title and Heading say where it came from, so
// an edit whose passage changed in its source can still be shown.
type Edit struct {
	Text     string    `json:"text"` // "" once it is back to its original
	By       string    `json:"by"`   // you | ai
	At       time.Time `json:"at"`
	Note     string    `json:"note,omitempty"` // what the AI was asked
	Doc      string    `json:"doc,omitempty"`
	Title    string    `json:"title,omitempty"`
	Heading  string    `json:"heading,omitempty"`
	Versions []Version `json:"versions,omitempty"` // earlier words, oldest first
}

// Version is an item's earlier words.
type Version struct {
	Text string    `json:"text"`
	By   string    `json:"by"` // you | ai | source (the original)
	At   time.Time `json:"at"`
}

// Conflict is items that disagree about the same thing.
type Conflict struct {
	ID     string `json:"id"`
	Topic  string `json:"topic"`
	Sides  []Side `json:"sides"`
	Choice string `json:"choice,omitempty"` // "" (open) | use | both | ask
	Use    string `json:"use,omitempty"`    // with use: the item kept
	Note   string `json:"note,omitempty"`   // with ask: the question for the owner
	// Pinned: the items the choice left out, so opening it again gives
	// them back
	Pinned []string  `json:"pinned,omitempty"`
	Found  time.Time `json:"found"`
}

// Side is one item of a conflict and what it says.
type Side struct {
	Key  string `json:"key"`
	Says string `json:"says"`
}

// Lost is an edit whose passage is no longer in the knowledge base.
type Lost struct {
	Key     string `json:"key"`
	Doc     string `json:"doc"`
	Title   string `json:"title"`
	Heading string `json:"heading,omitempty"`
	Text    string `json:"text"`
}

// textOf is an item's words: the edit's, else the source's.
func (ws Workspace) textOf(key, original string) string {
	if e, ok := ws.Edits[key]; ok && e.Text != "" {
		return e.Text
	}
	return original
}

// TextOf is an item's current words (an edit's, else its original).
func (ws Workspace) TextOf(key, original string) string { return ws.textOf(key, original) }

// Stamp names an item's words as they are, so a change made from them is
// refused once they changed meanwhile.
func Stamp(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:6])
}

// SetEdit puts new words on an item. The words it had become a version;
// words the same as its original take the edit away (its versions stay).
func (ws *Workspace) SetEdit(it Item, original, text, by, note string, now time.Time) {
	if ws.Edits == nil {
		ws.Edits = map[string]Edit{}
	}
	e := ws.Edits[it.Key]
	cur, curBy := ws.textOf(it.Key, original), e.By
	if e.Text == "" {
		curBy = "source"
	}
	if strings.TrimSpace(cur) == strings.TrimSpace(text) {
		return
	}
	e.Versions = append(e.Versions, Version{Text: cur, By: curBy, At: now})
	if len(e.Versions) > MaxVersions {
		e.Versions = e.Versions[len(e.Versions)-MaxVersions:]
	}
	e.Doc, e.Title, e.Heading, e.At, e.By, e.Note = it.Doc, it.Title, it.Heading, now, by, note
	e.Text = text
	if strings.TrimSpace(text) == strings.TrimSpace(original) {
		e.Text, e.By, e.Note = "", "", ""
	}
	ws.Edits[it.Key] = e
}

// Ordered puts items in the order of keys; the items it does not name
// follow, in their own order, each after the item it came after in the
// sources (so a passage new to the source lands next to its neighbour).
func Ordered(items []Item, keys []string) []Item {
	if len(keys) == 0 {
		return items
	}
	pos := map[string]int{}
	for i, k := range keys {
		if _, ok := pos[k]; !ok {
			pos[k] = i
		}
	}
	type ranked struct {
		it       Item
		at, sub  int
		original int
	}
	rs := make([]ranked, len(items))
	last, sub := -1, 0
	for i, it := range items {
		if p, ok := pos[it.Key]; ok {
			last, sub = p, 0
			rs[i] = ranked{it, p, 0, i}
		} else {
			sub++
			rs[i] = ranked{it, last, sub, i}
		}
	}
	slices.SortStableFunc(rs, func(a, b ranked) int {
		if a.at != b.at {
			return a.at - b.at
		}
		return a.sub - b.sub
	})
	out := make([]Item, len(rs))
	for i, r := range rs {
		out[i] = r.it
	}
	return out
}

// Change is what the AI (or a find and replace) would make of one item.
type Change struct {
	N      int    // the item's number in the prompt, from 1
	Text   string // its new words
	Remove bool   // leave it out (merged into another)
}

var passageMark = regexp.MustCompile(`(?m)^\s*(?:#+\s*)?=+\s*PASSAGE\s+(\d+)\b[^\n]*$`)

// ParseChanges reads the AI's answer to a correction: "=== PASSAGE n"
// and its new words, "=== PASSAGE n UNCHANGED" or "=== PASSAGE n REMOVE".
// Items it leaves unnamed, or gives back the same, are unchanged; so are
// numbers outside 1..n.
func ParseChanges(reply string, n int, before []string) []Change {
	reply = unfence(reply)
	marks := passageMark.FindAllStringSubmatchIndex(reply, -1)
	var out []Change
	seen := map[int]bool{}
	for i, m := range marks {
		num, _ := strconv.Atoi(reply[m[2]:m[3]])
		if num < 1 || num > n || seen[num] {
			continue
		}
		seen[num] = true
		head := strings.ToUpper(reply[m[0]:m[1]])
		end := len(reply)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		body := strings.TrimSpace(reply[m[1]:end])
		switch {
		case strings.Contains(head, "REMOVE"):
			out = append(out, Change{N: num, Remove: true})
		case strings.Contains(head, "UNCHANGED"):
		default:
			body = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body, "<<<"), ">>>"))
			if body == "" || strings.EqualFold(body, "UNCHANGED") || same(body, before[num-1]) {
				continue
			}
			out = append(out, Change{N: num, Text: body})
		}
	}
	return out
}

// ParseOrder reads the AI's order: the numbers 1..n in the order given,
// each once; those it left out follow in their own order.
func ParseOrder(reply string, n int) []int {
	seen := map[int]bool{}
	var out []int
	for _, f := range regexp.MustCompile(`\d+`).FindAllString(reply, -1) {
		v, _ := strconv.Atoi(f)
		if v >= 1 && v <= n && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for v := 1; v <= n; v++ {
		if !seen[v] {
			out = append(out, v)
		}
	}
	return out
}

// Found is one conflict as the AI named it: the topic and what each item
// (by number) says.
type Found struct {
	Topic string
	Says  map[int]string
	Nums  []int // in the order named
}

var sideRe = regexp.MustCompile(`^\s*(?:passage\s*)?(\d+)\s*[:.)\-–]\s*(.+)$`)

// ParseConflicts reads "CONFLICT: topic | n: what n says | m: what m says"
// lines; a line with fewer than two passages, or NONE, is no conflict.
func ParseConflicts(reply string, n int) []Found {
	var out []Found
	for _, line := range strings.Split(unfence(reply), "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*• "))
		up := strings.ToUpper(line)
		if !strings.HasPrefix(up, "CONFLICT") {
			continue
		}
		rest := strings.TrimSpace(line[len("CONFLICT"):])
		rest = strings.TrimSpace(strings.TrimLeft(rest, ":"))
		parts := strings.Split(rest, "|")
		f := Found{Topic: strings.TrimSpace(parts[0]), Says: map[int]string{}}
		for _, p := range parts[1:] {
			m := sideRe.FindStringSubmatch(strings.TrimSpace(p))
			if m == nil {
				continue
			}
			v, _ := strconv.Atoi(m[1])
			if v < 1 || v > n {
				continue
			}
			if _, ok := f.Says[v]; !ok {
				f.Nums = append(f.Nums, v)
			}
			f.Says[v] = strings.TrimSpace(m[2])
		}
		if f.Topic != "" && len(f.Nums) >= 2 {
			out = append(out, f)
		}
	}
	return out
}

// ConflictID names a conflict by its topic and items, so finding the same
// one again keeps what the person chose.
func ConflictID(topic string, keys []string) string {
	ks := slices.Clone(keys)
	slices.Sort(ks)
	h := sha256.Sum256([]byte(strings.ToLower(strings.Join(strings.Fields(topic), " ")) + "\n" + strings.Join(ks, "\n")))
	return hex.EncodeToString(h[:5])
}

// Contains says whether text has find in it, whatever the case.
func Contains(text, find string) bool {
	return find != "" && strings.Contains(strings.ToLower(text), strings.ToLower(find))
}

// Replace puts with in place of every find in text, whatever the case.
func Replace(text, find, with string) string {
	if find == "" {
		return text
	}
	re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(find))
	return re.ReplaceAllLiteralString(text, with)
}

// same: the same words, whatever the spacing.
func same(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == strings.Join(strings.Fields(b), " ")
}

// unfence drops a code fence the whole of s was wrapped in.
func unfence(s string) string {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "```") {
		return s
	}
	nl := strings.IndexByte(t, '\n')
	if nl < 0 || !strings.HasSuffix(t, "```") || len(t) < nl+4 {
		return s
	}
	return strings.TrimSpace(t[nl+1 : len(t)-3])
}
