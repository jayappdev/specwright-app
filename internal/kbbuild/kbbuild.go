// Package kbbuild is the Knowledge Builder's workspace: the passages of a
// knowledge base as items the person gathers, shapes, structures and
// publishes.
//
// Gather fits the items to what the AI steps after it can take: a budget
// of tokens for each AI call, and a most number of calls (batches). It
// uses the same fitting as a flow's Context step (ctxfit), so repeats and
// parts that say nothing about the goal are left out first, and each
// source gets a share by its priority. The person can keep or leave out
// any item by hand; those choices are kept by the item's key (its document
// and its words), so they survive a new indexing that leaves it unchanged.
package kbbuild

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/ctxfit"
)

// The budget's bounds, in tokens for one AI call, and the batches'.
const (
	DefaultBudget  = 24000
	MinBudget      = 1000
	MaxBudget      = 400000
	DefaultBatches = 4
	MaxBatches     = 50
	previewChars   = 320
)

// Settings are what the person chose in Gather.
type Settings struct {
	Goal    string `json:"goal,omitempty"`
	Budget  int    `json:"budget,omitempty"`  // tokens for one AI call
	Batches int    `json:"batches,omitempty"` // the most AI calls
	// Priority: high | normal | low, by source key (SourceKey)
	Priority map[string]string `json:"priority,omitempty"`
}

// Fixed are the settings within their bounds.
func (s Settings) Fixed() Settings {
	if s.Budget <= 0 {
		s.Budget = DefaultBudget
	}
	s.Budget = min(max(s.Budget, MinBudget), MaxBudget)
	if s.Batches <= 0 {
		s.Batches = DefaultBatches
	}
	s.Batches = min(s.Batches, MaxBatches)
	s.Goal = strings.TrimSpace(s.Goal)
	pr := map[string]string{}
	for k, v := range s.Priority {
		if v == "high" || v == "low" { // normal is the default, so it is not stored
			pr[k] = v
		}
	}
	s.Priority = pr
	return s
}

// Workspace is what is stored for one knowledge base.
type Workspace struct {
	KB       string            `json:"kb"`
	Step     string            `json:"step,omitempty"` // the step last open (Steps)
	Settings Settings          `json:"settings"`
	Pins     map[string]string `json:"pins,omitempty"` // item key → keep | drop
	// Shape: the person's edits by item key, their order of the items
	// (keys; the others follow in the sources' order), and the conflicts
	// found between items
	Edits     map[string]Edit `json:"edits,omitempty"`
	Order     []string        `json:"order,omitempty"`
	Conflicts []Conflict      `json:"conflicts,omitempty"`
	// Structure: the items' types (by key) and the entries planned
	Classes map[string]Class `json:"classes,omitempty"`
	Entries []Plan           `json:"entries,omitempty"`
	// Group: how the plan groups passages (GroupDocument, GroupType)
	Group string `json:"group,omitempty"`
	// From: the conversation the builder was last started from, so Shape
	// can say where its passages came from and offer the way back to the
	// sources
	From *Origin `json:"from,omitempty"`
	// Diagrams: the pictures brought in, each read into words that the
	// knowledge base reads as a source (diagram.go)
	Diagrams []Diagram `json:"diagrams,omitempty"`
	// Publish: the targets chosen, and what the last publish made
	Publish   PublishSettings `json:"publish"`
	Published Published       `json:"published"`
	Updated   time.Time       `json:"updated,omitzero"`
}

// Origin is a conversation saved as a source (Flows › Start, Ask AI).
type Origin struct {
	Title  string    `json:"title"`
	Source string    `json:"source"` // its source key (SourceKey)
	File   string    `json:"file"`   // the project path the conversation was saved to
	Turns  int       `json:"turns"`
	At     time.Time `json:"at"`
}

// Steps are the builder's steps, in order.
var Steps = []string{"sources", "gather", "shape", "structure", "publish"}

// Source is one source of the knowledge base, as Gather shows it.
type Source struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

// SourceKey names a source for its priority: its kind and value.
func SourceKey(kind, value string) string { return kind + ":" + value }

// Doc is one indexed document, read for Gather.
type Doc struct {
	Name   string
	Title  string
	Source string // its source's key; "" when no source says it gave it
	Parts  []Part
}

// Part is one passage of a document (a table is one part).
type Part struct {
	Heading string
	Text    string
	Kind    string // business | technical (kbskill), "table" for a table
	Type    string // the type within the kind
}

// Item is one part in the workspace.
type Item struct {
	Key      string `json:"key"`
	Doc      string `json:"doc"`
	Title    string `json:"title"`
	Heading  string `json:"heading,omitempty"`
	Source   string `json:"source,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Type     string `json:"type,omitempty"`
	Preview  string `json:"preview"`
	Tokens   int    `json:"tokens"`
	Kept     bool   `json:"kept"`
	Reason   string `json:"reason"`
	Pin      string `json:"pin,omitempty"`      // keep | drop
	Batch    int    `json:"batch,omitempty"`    // 1, 2, …; 0 when left out
	RepeatOf string `json:"repeatOf,omitempty"` // the key of the item it repeats
	Edited   string `json:"edited,omitempty"`   // who changed its words: you | ai
	Conflict string `json:"conflict,omitempty"` // the id of an open conflict it is in
}

// SourceSum is one source's totals.
type SourceSum struct {
	Source
	Priority   string `json:"priority"`
	Items      int    `json:"items"`
	Kept       int    `json:"kept"`
	Tokens     int    `json:"tokens"`
	KeptTokens int    `json:"keptTokens"`
}

// Gathered is what Gather chose.
type Gathered struct {
	Settings Settings    `json:"settings"`
	Focus    []string    `json:"focus,omitempty"`
	Total    int         `json:"total"`   // tokens of every item
	Used     int         `json:"used"`    // tokens kept
	Cap      int         `json:"cap"`     // budget × batches
	Planned  int         `json:"planned"` // batches the kept items need
	Items    []Item      `json:"items"`
	Sources  []SourceSum `json:"sources"`
	Counts   Counts      `json:"counts"`
	// Conflicts whose items are still there (at least two of them); Lost:
	// edits of passages whose words changed in their source, so they no
	// longer apply
	Conflicts []Conflict `json:"conflicts"`
	Lost      []Lost     `json:"lost,omitempty"`
}

// Counts are the items by what became of them.
type Counts struct {
	Kept       int `json:"kept"`
	KeptByYou  int `json:"keptByYou"`
	Repeat     int `json:"repeat"`
	OffTopic   int `json:"offTopic"`
	OverBudget int `json:"overBudget"`
	LeftByYou  int `json:"leftByYou"`
	Edited     int `json:"edited"`
	Conflicts  int `json:"conflicts"` // open conflicts
}

// ItemKey names a part: its document and a hash of its words, so the same
// words in the same document keep their key across indexings.
func ItemKey(doc, text string) string {
	h := sha256.Sum256([]byte(strings.Join(strings.Fields(strings.ToLower(text)), " ")))
	return doc + "#" + hex.EncodeToString(h[:6])
}

// Gather fits the documents' parts to the workspace's budget, with the
// person's edits in place of the words they changed.
func Gather(ws Workspace, sources []Source, docs []Doc) Gathered {
	set := ws.Settings.Fixed()
	g := Gathered{Settings: set, Cap: set.Budget * set.Batches, Items: []Item{}, Sources: []SourceSum{}, Conflicts: []Conflict{}}
	srcs := make([]ctxfit.Source, len(docs))
	keys := make([][]string, len(docs))
	for di, d := range docs {
		keys[di] = PartKeys(d)
		pins := make([]ctxfit.Pin, len(d.Parts))
		texts := make([]string, len(d.Parts))
		heads := make([]string, len(d.Parts))
		for pi, p := range d.Parts {
			k := keys[di][pi]
			texts[pi], heads[pi] = ws.textOf(k, p.Text), p.Heading // the heading is worth ranking by
			switch ws.Pins[k] {
			case "keep":
				pins[pi] = ctxfit.Keep
			case "drop":
				pins[pi] = ctxfit.Drop
			}
		}
		srcs[di] = ctxfit.Source{Priority: set.Priority[d.Source], Parts: texts, Pins: pins, Heads: heads}
	}
	fit := ctxfit.Fit(set.Goal, g.Cap, srcs)
	g.Focus, g.Used = fit.Focus, fit.Used
	sums := map[string]*SourceSum{}
	var order []string
	sum := func(key string) *SourceSum {
		if s, ok := sums[key]; ok {
			return s
		}
		s := &SourceSum{Source: Source{Key: key, Label: "Other documents", Kind: "other"}, Priority: "normal"}
		for _, src := range sources {
			if src.Key == key {
				s.Source = src
			}
		}
		if p := set.Priority[key]; p != "" {
			s.Priority = p
		}
		sums[key] = s
		order = append(order, key)
		return s
	}
	for _, src := range sources {
		sum(src.Key)
	}
	present := map[string]bool{}
	for di, d := range docs {
		s := sum(d.Source)
		for pi, p := range d.Parts {
			pu := fit.Sources[di].Parts[pi]
			k := keys[di][pi]
			present[k] = true
			it := Item{Key: k, Doc: d.Name, Title: d.Title, Heading: p.Heading, Source: d.Source,
				Kind: p.Kind, Type: p.Type, Preview: preview(ws.textOf(k, p.Text)), Tokens: pu.Tokens, Kept: pu.Kept, Reason: pu.Reason,
				Pin: ws.Pins[k]}
			if e, ok := ws.Edits[k]; ok && e.Text != "" {
				it.Edited = e.By
				g.Counts.Edited++
			}
			if pu.Reason == ctxfit.Repeat {
				it.RepeatOf = keys[pu.RepeatOf[0]][pu.RepeatOf[1]]
			}
			g.Total += it.Tokens
			s.Items++
			s.Tokens += it.Tokens
			if it.Kept {
				s.Kept++
				s.KeptTokens += it.Tokens
			}
			g.Counts.add(it.Reason)
			g.Items = append(g.Items, it)
		}
	}
	g.Items = Ordered(g.Items, ws.Order)
	// kept items go to the batches in their order; one that is bigger than
	// a whole batch has one of its own
	batch, room := 1, set.Budget
	for i := range g.Items {
		it := &g.Items[i]
		if !it.Kept {
			continue
		}
		if it.Tokens > room && room < set.Budget {
			batch, room = batch+1, set.Budget
		}
		it.Batch, room = batch, room-it.Tokens
		g.Planned = batch
	}
	at := map[string]int{}
	for i, it := range g.Items {
		at[it.Key] = i
	}
	for _, c := range ws.Conflicts {
		var sides []Side
		for _, sd := range c.Sides {
			if present[sd.Key] {
				sides = append(sides, sd)
			}
		}
		if len(sides) < 2 {
			continue // an item of it is gone: nothing to choose between
		}
		c.Sides = sides
		g.Conflicts = append(g.Conflicts, c)
		if c.Choice == "" {
			g.Counts.Conflicts++
			for _, sd := range sides {
				if g.Items[at[sd.Key]].Conflict == "" {
					g.Items[at[sd.Key]].Conflict = c.ID
				}
			}
		}
	}
	for k, e := range ws.Edits {
		if !present[k] && e.Text != "" {
			g.Lost = append(g.Lost, Lost{Key: k, Doc: e.Doc, Title: e.Title, Heading: e.Heading, Text: e.Text})
		}
	}
	slices.SortFunc(g.Lost, func(a, b Lost) int { return strings.Compare(a.Key, b.Key) })
	for _, k := range order {
		g.Sources = append(g.Sources, *sums[k])
	}
	return g
}

// PartKeys are the keys of a document's parts: ItemKey, and the same words
// twice in one document numbered on.
func PartKeys(d Doc) []string {
	seen := map[string]int{}
	out := make([]string, len(d.Parts))
	for i, p := range d.Parts {
		base := ItemKey(d.Name, p.Text)
		out[i] = base
		if n := seen[base]; n > 0 {
			out[i] = fmt.Sprintf("%s-%d", base, n+1)
		}
		seen[base]++
	}
	return out
}

func (c *Counts) add(reason string) {
	switch reason {
	case ctxfit.Kept:
		c.Kept++
	case ctxfit.KeptByYou:
		c.KeptByYou++
	case ctxfit.Repeat:
		c.Repeat++
	case ctxfit.OffTopic:
		c.OffTopic++
	case ctxfit.OverBudget:
		c.OverBudget++
	case ctxfit.LeftByYou:
		c.LeftByYou++
	}
}

// preview is the start of a part's text, on one line, cut at a word.
func preview(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= previewChars {
		return s
	}
	cut := strings.LastIndex(s[:previewChars], " ")
	if cut < previewChars/2 {
		cut = previewChars
	}
	return strings.ToValidUTF8(s[:cut], "") + "…"
}
