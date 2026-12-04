package core

// The Spec workflow's document index (docs/design/2026-12-03-spec-
// traceability.md §3.5a, M1): a feature's documents by section, so a step
// reads the part it needs (spec_index) instead of whole files again and
// again; its requirements with their EARS check, kept in trace.json; and
// what each step run read through the index, against the whole documents.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"codegen/internal/builtin"
	"codegen/internal/bus"
	"codegen/internal/chat"
	"codegen/internal/speckit"
	"codegen/internal/trace"
)

// SpecReport is a feature's requirements and documents, for the
// Requirements view.
type SpecReport struct {
	Features []trace.Feature `json:"features"`
	Feature  trace.Feature   `json:"feature"`
	System   string          `json:"system,omitempty"` // the spec's system name ("" = THE SYSTEM)
	Items    []trace.Item    `json:"items"`            // from trace.json, each present one with its EARS check
	Docs     []SpecDoc       `json:"docs"`
	Total    int             `json:"total"`           // tokens of all the documents
	Reads    []SpecRead      `json:"reads,omitempty"` // the last step runs' reading
	Template bool            `json:"template"`        // the EARS spec template is installed
}

// SpecDoc is one indexed document.
type SpecDoc struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Tokens   int    `json:"tokens"`
	Sections int    `json:"sections"`
}

// SpecRead is what one step run read through spec_index.
type SpecRead struct {
	Run   string    `json:"run"`
	Step  string    `json:"step"`
	Calls int       `json:"calls"`
	Read  int       `json:"read"`  // tokens it was given
	Total int       `json:"total"` // tokens of the feature's documents
	At    time.Time `json:"at"`
}

// specIndexState: the run being counted, and the last runs' reading.
type specIndexState struct {
	cur   SpecRead
	reads []SpecRead
}

// specFeature finds the Spec Kit project folder and a feature in it.
func (h *Hub) specFeature(name string) (string, trace.Feature, error) {
	if h.Root() == "" {
		return "", trace.Feature{}, errors.New("no workspace is open")
	}
	dir := h.specDir()
	f, err := trace.Pick(dir, name)
	return dir, f, err
}

// specIndexDir is where a feature's search index lives (rebuilt from the
// documents; never committed).
func (h *Hub) specIndexDir(f trace.Feature) string {
	name := f.Name
	if rel := h.specRel(); rel != "" {
		name = strings.ReplaceAll(rel, "/", "_") + "--" + name
	}
	return filepath.Join(h.Root(), ".codegen", "trace", name)
}

// SpecIndex answers spec_index.
func (h *Hub) SpecIndex(_ context.Context, q builtin.SpecQuery) (string, error) {
	dir, f, err := h.specFeature(q.Feature)
	if err != nil {
		return "", err
	}
	docs := trace.Docs(dir, f)
	var out string
	n := 0
	switch {
	case strings.TrimSpace(q.Item) != "":
		items := []trace.Item(nil)
		if len(docs) > 0 && docs[0].Name == "spec.md" {
			items = trace.Requirements(docs[0])
		}
		out, n, err = trace.ItemText(docs, items, q.Item)
	case strings.TrimSpace(q.Query) != "":
		out, n, err = h.searchSpec(f, docs, q.Query)
	case strings.TrimSpace(q.Heading) != "":
		out, n, err = trace.SectionText(docs, firstNonEmpty(q.Doc, "spec.md"), q.Heading, q.MaxChars)
	default:
		out, err = trace.Outline(f, docs, q.Doc)
		n = trace.Tokens(out)
	}
	if err != nil {
		return "", err
	}
	h.countSpecRead(n, trace.Total(docs))
	return out, nil
}

// searchSpec finds the sections best matching words (SQLite FTS5, the
// knowledge bases' engine), after bringing the index up to date with the
// documents.
func (h *Hub) searchSpec(f trace.Feature, docs []trace.Doc, q string) (string, int, error) {
	x, err := chat.OpenIndexAt(h.specIndexDir(f))
	if err != nil {
		return "", 0, err
	}
	defer x.Close()
	byName := map[string]trace.Doc{}
	items := make([]chat.Data, 0, len(docs))
	for _, d := range docs {
		byName[d.Name] = d
		items = append(items, chat.Data{Name: d.Name, Title: d.Name, Bytes: len(d.Text), At: d.Modified})
	}
	if err := x.Sync(items, func(d chat.Data) (string, error) {
		// a heading first, so a document that is one table stays text
		return "# " + d.Name + "\n\n" + byName[d.Name].Text, nil
	}); err != nil {
		return "", 0, err
	}
	ps, err := x.Search(q, 6)
	if err != nil {
		return "", 0, err
	}
	if len(ps) == 0 {
		return fmt.Sprintf("Nothing in %s matches %q. Try other words, or the outline (no arguments).", f.Name, q), 0, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The best parts of %s for %q (read one whole with doc and heading):\n", f.Name, q)
	for _, p := range ps {
		text := strings.TrimSpace(p.Text)
		if len(text) > 1500 {
			text = text[:1500] + "…"
		}
		fmt.Fprintf(&b, "\n## %s › %s\n%s\n", p.Name, firstNonEmpty(p.Heading, "(start)"), text)
	}
	return b.String(), trace.Tokens(b.String()), nil
}

// countSpecRead adds to what the running Spec workflow step has read.
func (h *Hub) countSpecRead(n, total int) {
	a := h.activeRun()
	if a == nil || a.Session.Step == PlaygroundStep {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	c := &h.specIdx.cur
	if c.Run != a.Session.ID {
		*c = SpecRead{Run: a.Session.ID, Step: a.Session.Step}
	}
	c.Calls++
	c.Read += n
	c.Total = total
}

// specReadDone closes the count of a step run that ended: it is kept for
// the Requirements view and written into the run's history.
func (h *Hub) specReadDone(stepID, runID string) {
	h.mu.Lock()
	c := h.specIdx.cur
	if c.Run != runID || c.Calls == 0 {
		h.mu.Unlock()
		return
	}
	c.At = time.Now()
	h.specIdx.cur = SpecRead{}
	h.specIdx.reads = append([]SpecRead{c}, h.specIdx.reads...)
	if len(h.specIdx.reads) > 10 {
		h.specIdx.reads = h.specIdx.reads[:10]
	}
	h.mu.Unlock()
	summary := fmt.Sprintf("Read %s of the feature's documents through the index, in %d call%s (they hold %s tokens in all)",
		tokensK(c.Read), c.Calls, map[bool]string{true: "", false: "s"}[c.Calls == 1], tokensK(c.Total))
	_ = h.Store.Append(h.Bus.Publish(bus.Event{Type: "spec.read", RunID: runID, Step: stepID, Summary: summary,
		Data: map[string]any{"read": c.Read, "total": c.Total, "calls": c.Calls}}))
}

func tokensK(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk tokens", float64(n)/1000)
	}
	return fmt.Sprintf("%d tokens", n)
}

// SpecRequirements reads a feature ("" = the current one): its
// requirements with their EARS check, brought into its trace.json, and
// its documents.
func (h *Hub) SpecRequirements(feature string) (SpecReport, error) {
	dir, f, err := h.specFeature(feature)
	if err != nil {
		return SpecReport{Features: trace.Features(h.specDir())}, err
	}
	docs := trace.Docs(dir, f)
	r := SpecReport{Features: trace.Features(dir), Feature: f, Items: []trace.Item{}, Total: trace.Total(docs), Template: speckit.EARSInstalled(dir)}
	var now []trace.Item
	for _, d := range docs {
		r.Docs = append(r.Docs, SpecDoc{Name: d.Name, Path: d.Path, Tokens: d.Tokens, Sections: len(d.Sections)})
		if d.Name == "spec.md" {
			now = trace.Requirements(d)
			r.System = trace.SystemName(d.Text)
		}
	}
	t, err := trace.Load(dir, f)
	if err != nil {
		return r, err
	}
	if trace.Merge(&t, now, time.Now().UTC().Truncate(time.Second)) {
		if err := trace.Save(dir, f, t); err != nil {
			return r, err
		}
	}
	checks := map[string]*trace.EARS{}
	for _, it := range now {
		checks[it.ID] = it.EARS
	}
	for _, it := range t.Items {
		if it.Removed.IsZero() {
			it.EARS = checks[it.ID]
		}
		r.Items = append(r.Items, it)
	}
	h.mu.RLock()
	r.Reads = append(r.Reads, h.specIdx.reads...)
	h.mu.RUnlock()
	return r, nil
}

// FixRequirementCase puts the EARS keywords of requirements ids (all,
// when none) in capitals in the feature's spec.md, nothing else.
func (h *Hub) FixRequirementCase(feature string, ids []string) (SpecReport, error) {
	dir, f, err := h.specFeature(feature)
	if err != nil {
		return SpecReport{}, err
	}
	if _, err := trace.FixCase(dir, f, ids); err != nil {
		return SpecReport{}, err
	}
	return h.SpecRequirements(f.Name)
}

// earsFindings is the EARS check's findings for the Clarify step's prompt:
// one line per requirement that has any ("" when none, or no feature yet).
func earsFindings(dir string) string {
	f, err := trace.Pick(dir, "")
	if err != nil {
		return ""
	}
	var lines []string
	for _, d := range trace.Docs(dir, f) {
		if d.Name != "spec.md" {
			continue
		}
		for _, it := range trace.Requirements(d) {
			if it.EARS == nil || len(it.EARS.Findings) == 0 {
				continue
			}
			var ms []string
			for _, x := range it.EARS.Findings {
				ms = append(ms, x.Message)
			}
			lines = append(lines, "- "+it.ID+": "+strings.Join(ms, " "))
		}
	}
	if len(lines) > 40 {
		lines = append(lines[:40], fmt.Sprintf("- … and %d more", len(lines)-40))
	}
	return strings.Join(lines, "\n")
}
