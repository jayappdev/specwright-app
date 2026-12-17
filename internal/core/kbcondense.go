package core

// Condense a knowledge base: the AI rewrites each of its documents to be
// concise and precise without losing anything, following the app's
// knowledge skill (kbskill): one section per topic, each marked business
// or technical with its type, a summary and keywords; the app then puts
// each condensed document's own index at its top ("On this page"). It also
// writes a summary of the whole (its topics, its key terms with their
// synonyms, the questions it answers).
//
//   - Each condensed document is checked against its original: every
//     number, ID, code, link, path and name in the original must still be
//     in it. What is missing goes back to the AI once; what is still
//     missing is shown for a person to review.
//   - Kept in the project: .codegen/knowledge/condensed/<id>/ (the
//     Markdown files, condensed.json, summary.md and their own index).
//   - Condensing again redoes only the documents that changed.
//   - The knowledge base's Use says what search reads: the originals
//     (default), the condensed versions, or both.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/kbfiles"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
)

const (
	kbCondensedDir   = kbDir + "/condensed"
	condenseChunk    = 20000 // characters of a document sent in one AI call
	condenseSummary  = 20000 // characters of the condensed documents the summary is written from
	condenseShowMax  = 40    // missing items kept per document
	condenseSmall    = 3000  // characters: a document this short goes with others in one AI call
	condenseBatchMax = 8     // documents in one AI call
	condenseParallel = 3     // AI calls at once
)

// Use: what a knowledge base's search reads
const (
	KBUseOriginal  = ""          // the original documents (the default)
	KBUseCondensed = "condensed" // the condensed versions
	KBUseBoth      = "both"
)

// CondensedDoc is one document's condensed version.
type CondensedDoc struct {
	Name    string    `json:"name"`  // the document's name in the knowledge base
	Title   string    `json:"title"` // its title
	File    string    `json:"file"`  // the condensed Markdown, in the project
	Stamp   string    `json:"stamp"` // the original's content hash when it was condensed
	Bytes   int       `json:"bytes"` // the original's size
	Size    int       `json:"size"`  // the condensed version's size
	Missing []string  `json:"missing,omitempty"`
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
	// a section of a long document: Doc is the document's name, Part its
	// place in it (from 1)
	Doc  string `json:"doc,omitempty"`
	Part int    `json:"part,omitempty"`
	// Review: the person's decision on it: "" not reviewed yet,
	// "approved", or "rejected" (search reads the original in its place,
	// and condensing again redoes it); a new condensed version clears it
	Review string `json:"review,omitempty"`
	// Format: the format it was condensed in (condenseFormat); one
	// condensed in an older format is condensed again
	Format int `json:"format,omitempty"`
	// Edited: when you last changed its sections (Knowledge › View).
	// Condensing again keeps it, unless you choose to condense the
	// documents you edited again too.
	Edited time.Time `json:"edited,omitzero"`
	// Changed: the original changed since it was condensed; it was kept
	// because you edited it
	Changed bool `json:"changed,omitempty"`
}

// keptEdited: a condensed version you edited, which condensing again
// keeps (unless you ask otherwise) though it would redo it
func (d CondensedDoc) keptEdited(root string) bool {
	return !d.Edited.IsZero() && d.Error == "" && fileExists(filepath.Join(root, filepath.FromSlash(d.File)))
}

// condenseFormat: the format condensed documents are written in. 1 (or
// none): "What to do" and "How to do"; 2: the knowledge skill's sections,
// each marked business or technical, with the document's own index.
const condenseFormat = 2

// current: a condensed version that condensing again would keep
func (d CondensedDoc) current(root string, s condenseSource) bool {
	return d.Stamp == s.stamp && d.Error == "" && d.Review != ReviewRejected && d.Format == condenseFormat && fileExists(filepath.Join(root, filepath.FromSlash(d.File)))
}

const (
	ReviewApproved = "approved"
	ReviewRejected = "rejected"
)

// docKey: the document a condensed version belongs to, for ordering
func (d CondensedDoc) docKey() string { return textutil.FirstNonEmpty(d.Doc, d.Name) }

// sortCondensed: documents by name, a document's sections in its order
func sortCondensed(ds []CondensedDoc) {
	sort.SliceStable(ds, func(i, j int) bool {
		a, b := ds[i].docKey(), ds[j].docKey()
		if a != b {
			return a < b
		}
		return ds[i].Part < ds[j].Part
	})
}

// CondenseState is a knowledge base's condensing: running or done.
type CondenseState struct {
	KB       string         `json:"kb"`
	Running  bool           `json:"running"`
	Done     int            `json:"done"`  // documents condensed in this run
	Total    int            `json:"total"` // documents to condense in this run
	Doing    string         `json:"doing,omitempty"`
	Started  time.Time      `json:"started,omitzero"`
	Finished time.Time      `json:"finished,omitzero"`
	Docs     []CondensedDoc `json:"docs"`
	Summary  string         `json:"summary,omitempty"` // summary.md
	Tables   []string       `json:"tables,omitempty"`  // tables: searched as they are, not condensed
	Error    string         `json:"error,omitempty"`
	Usage    store.Usage    `json:"usage"`
	// the Ask AI conversation its AI calls are in (its first run), and the
	// run working now: watch it there
	Conversation string `json:"conversation,omitempty"`
	Run          string `json:"run,omitempty"`
	// AI requests in this run: done, and planned (a long document is
	// several, a put-back one more)
	Calls     int `json:"calls"`
	CallsPlan int `json:"callsPlan"`
	// OldFormat: condensed documents in an older format, which condensing
	// again rewrites in the knowledge skill's format
	OldFormat int `json:"oldFormat,omitempty"`
}

// condenseCall is the AI call, an Ask AI run (tests replace it).
var condenseCall = func(h *Hub, ctx context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
	return h.sideAI(ctx, prompt, c)
}

// aiFunc: a condensing job's AI. call makes one request (ask is what Ask
// AI shows); plan adds requests to the progress's plan (a put-back)
type aiFunc struct {
	call func(prompt, ask string) (string, store.Usage, error)
	plan func(n int)
}

// jobAI: a job's AI calls, with the agent's fast model, in one Ask AI
// conversation (the first call starts it: the others wait for it), each
// run shown on the card while it works
func (h *Hub) jobAI(ctx context.Context, kb KnowledgeBase, job *condenseJob, model string) aiFunc {
	gate := make(chan struct{}) // closed once the conversation has its first run
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	leading := false
	plan := func(n int) {
		condenseMu.Lock()
		job.state.CallsPlan += n
		condenseMu.Unlock()
	}
	return aiFunc{plan: plan, call: func(prompt, ask string) (string, store.Usage, error) {
		condenseMu.Lock()
		conv := job.state.Conversation
		lead := conv == "" && !leading
		if lead {
			leading = true
		}
		condenseMu.Unlock()
		if conv == "" && !lead {
			select {
			case <-gate:
			case <-ctx.Done():
				return "", store.Usage{}, ctx.Err()
			}
			condenseMu.Lock()
			conv = job.state.Conversation
			condenseMu.Unlock()
		}
		title, jobName := "Condense the knowledge base "+kb.Name, "Condense "+kb.Name
		if job.title != "" {
			title, jobName = job.title, job.title
		}
		c := sideCall{Title: title, Ask: ask, Parent: conv, Model: model,
			Ledger: ledgerKnowledge, LedgerStep: kb.Name, Job: jobName, Started: func(id string) {
				condenseMu.Lock()
				if job.state.Conversation == "" {
					job.state.Conversation = id
				}
				job.state.Run = id
				condenseMu.Unlock()
				open()
				h.condenseProgress(job, ask)
			}}
		out, _, u, err := condenseCall(h, ctx, prompt, c)
		if errors.Is(err, errSideStopped) && job.cancel != nil {
			job.cancel() // stopped in Ask AI: the whole job stops, as Stop on the card does
		}
		condenseMu.Lock()
		job.state.Calls++
		job.state.CallsPlan = max(job.state.CallsPlan, job.state.Calls)
		condenseMu.Unlock()
		if lead {
			open() // it failed before it started: the others go on
		}
		return out, u, err
	}}
}

type condenseJob struct {
	cancel context.CancelFunc
	state  *CondenseState
	// another job using the same AI calls (preparing pages for
	// Confluence): its Ask AI title, and its own progress event
	title    string
	progress func(msg string)
}

var (
	condenseMu   sync.Mutex
	condenseJobs = map[string]*condenseJob{} // root + "\x00" + id → running job
)

func condenseDir(root, id string) string {
	return filepath.Join(root, filepath.FromSlash(kbCondensedDir), id)
}

func loadCondensed(root, id string) CondenseState {
	st := CondenseState{KB: id}
	if b, err := os.ReadFile(filepath.Join(condenseDir(root, id), "condensed.json")); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	st.KB, st.Running = id, false
	return st
}

func saveCondensed(root string, st CondenseState) error {
	d := condenseDir(root, st.KB)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	st.Running, st.Doing = false, ""
	b, _ := json.MarshalIndent(st, "", "  ")
	// whole or not at all: a reader never sees it half written, and the
	// sections saved at once each write a file of their own first
	f, err := os.CreateTemp(d, "condensed-*.tmp")
	if err != nil {
		return err
	}
	_, werr := f.Write(append(b, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(f.Name(), 0o644)
	}
	if werr == nil {
		werr = fsutil.Replace(f.Name(), filepath.Join(d, "condensed.json"))
	}
	if werr != nil {
		_ = os.Remove(f.Name())
	}
	return werr
}

// CondenseStatus is a knowledge base's condensing as it stands.
func (h *Hub) CondenseStatus(id string) (CondenseState, error) {
	root, err := h.need()
	if err != nil {
		return CondenseState{}, err
	}
	condenseMu.Lock()
	defer condenseMu.Unlock()
	if j := condenseJobs[root+"\x00"+id]; j != nil {
		return *j.state, nil
	}
	st := loadCondensed(root, id)
	for _, d := range st.Docs {
		if d.File != "" && d.Format != condenseFormat {
			st.OldFormat++
		}
	}
	return st, nil
}

// StopCondense stops a knowledge base's condensing; what is done is kept.
func (h *Hub) StopCondense(id string) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	condenseMu.Lock()
	defer condenseMu.Unlock()
	if j := condenseJobs[root+"\x00"+id]; j != nil {
		j.cancel()
	}
	return nil
}

// condenseSource is one document of the knowledge base, as indexed.
type condenseSource struct {
	name, title, text, stamp string
	doc                      string // a section's document ("": a whole document)
	part                     int
}

// a document longer than condenseSplit is condensed in sections of about
// condenseSection characters, cut at its headings: they run side by side,
// and when it changes only the sections that changed are condensed again
const (
	condenseSplit   = 16000
	condenseSection = 10000
)

// splitSections groups a document's passages into sections at its
// headings: a heading starts a new section when the section so far and
// the heading's passages together would pass condenseSection
func splitSections(ps []chat.Passage) [][]chat.Passage {
	var out [][]chat.Passage
	var cur []chat.Passage
	size, last := 0, "\x00"
	for i, p := range ps {
		if p.Heading != last && len(cur) > 0 {
			group := 0 // this heading's passages
			for _, q := range ps[i:] {
				if q.Heading != p.Heading {
					break
				}
				group += len(q.Text)
			}
			if size+group > condenseSection {
				out = append(out, cur)
				cur, size = nil, 0
			}
		}
		last = p.Heading
		cur = append(cur, p)
		size += len(p.Text)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// passageText: passages as Markdown, each heading once
func passageText(ps []chat.Passage) string {
	var b strings.Builder
	last := ""
	for _, p := range ps {
		if p.Heading != "" && p.Heading != last {
			fmt.Fprintf(&b, "\n### %s\n", p.Heading)
			last = p.Heading
		}
		b.WriteString(strings.TrimSpace(p.Text) + "\n\n")
	}
	return strings.TrimSpace(b.String())
}

func stampOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

// CondensePlan says what condensing a knowledge base would do: how many
// documents (one AI call each, more for long ones) and how many are
// already condensed and unchanged.
type CondensePlan struct {
	Documents int `json:"documents"` // text documents
	// Parts: what is condensed one by one, the documents with the long
	// ones' sections (Split of them, cut at their headings); ToDo of them
	// are new or changed since they were condensed
	Parts  int `json:"parts"`
	Split  int `json:"split"`
	ToDo   int `json:"toDo"`
	Calls  int `json:"calls"`  // AI calls, about (and one for the summary)
	Tables int `json:"tables"` // left as they are
	// AI calls go Parallel at a time, with Model: the agent's fast model
	// ("" = the model in Settings)
	Parallel int    `json:"parallel"`
	Model    string `json:"model,omitempty"`
	// Edited: of ToDo, the ones you edited by hand: condensing again
	// keeps them unless you choose otherwise
	Edited int `json:"edited,omitempty"`
}

func (h *Hub) condenseSources(id string) ([]condenseSource, []string, error) {
	x, _, err := h.openKB(id)
	if err != nil {
		return nil, nil, err
	}
	defer x.Close()
	cat, err := x.Catalog()
	if err != nil {
		return nil, nil, err
	}
	var out []condenseSource
	var tables []string
	for _, e := range cat {
		if e.Kind == "table" {
			tables = append(tables, e.Name)
			continue
		}
		ps, err := x.Passages(e.Name)
		if err != nil || len(ps) == 0 {
			continue
		}
		text := passageText(ps)
		if len(text) <= condenseSplit {
			out = append(out, condenseSource{name: e.Name, title: e.Title, text: text, stamp: stampOf(text)})
			continue
		}
		// long: in sections, each named by its first heading
		seen := map[string]bool{}
		for n, sec := range splitSections(ps) {
			head := ""
			for _, p := range sec {
				if head = p.Heading; head != "" {
					break
				}
			}
			slug := flow.Slug(head)
			if slug == "" {
				slug = "start"
			}
			if len(slug) > 60 {
				slug = strings.TrimRight(slug[:60], "-")
			}
			for k, base := 2, slug; seen[slug]; k++ {
				slug = fmt.Sprintf("%s-%d", base, k)
			}
			seen[slug] = true
			t := passageText(sec)
			title := e.Title + " › " + textutil.FirstNonEmpty(head, "start")
			out = append(out, condenseSource{name: e.Name + "#" + slug, title: title, text: t, stamp: stampOf(t), doc: e.Name, part: n + 1})
		}
	}
	return out, tables, nil
}

// PlanCondense counts what condensing would do, before it starts.
func (h *Hub) PlanCondense(id string) (CondensePlan, error) {
	root, err := h.need()
	if err != nil {
		return CondensePlan{}, err
	}
	srcs, tables, err := h.condenseSources(id)
	if err != nil {
		return CondensePlan{}, err
	}
	old := map[string]CondensedDoc{}
	for _, d := range loadCondensed(root, id).Docs {
		old[d.Name] = d
	}
	p := CondensePlan{Parts: len(srcs), Tables: len(tables), Parallel: condenseParallel, Model: h.cheapModel("")}
	docs, split := map[string]bool{}, map[string]bool{}
	for _, s := range srcs {
		docs[textutil.FirstNonEmpty(s.doc, s.name)] = true
		if s.doc != "" {
			split[s.doc] = true
		}
	}
	p.Documents, p.Split = len(docs), len(split)
	var todo []condenseSource
	for _, s := range srcs {
		d, ok := old[s.name]
		if ok && d.current(root, s) {
			continue
		}
		if ok && d.keptEdited(root) {
			p.Edited++
		}
		todo = append(todo, s)
	}
	p.ToDo = len(todo)
	for _, u := range condenseUnits(todo) {
		p.Calls += unitCalls(u)
	}
	if p.ToDo > 0 || len(srcs) > 0 {
		p.Calls++ // the summary
	}
	return p, nil
}

// CondenseKnowledgeBase starts condensing a knowledge base in the
// background (progress: "kb.condense" events) and returns its state.
// redoEdited: condense the documents you edited by hand again too (their
// edits are lost); otherwise they are kept as they are.
func (h *Hub) CondenseKnowledgeBase(id string, redoEdited bool) (CondenseState, error) {
	root, err := h.need()
	if err != nil {
		return CondenseState{}, err
	}
	list := h.loadKBs(root)
	i := slicesIndex(list, id)
	if i < 0 {
		return CondenseState{}, fmt.Errorf("no knowledge base %q", id)
	}
	if list[i].Indexed.IsZero() {
		return CondenseState{}, errors.New("index it first: condensing reads its documents as indexed")
	}
	srcs, tables, err := h.condenseSources(id)
	if err != nil {
		return CondenseState{}, err
	}
	key := root + "\x00" + id
	condenseMu.Lock()
	if j := condenseJobs[key]; j != nil {
		st := *j.state
		condenseMu.Unlock()
		return st, nil
	}
	st := loadCondensed(root, id)
	st.Running, st.Done, st.Total, st.Error, st.Started, st.Finished, st.Tables = true, 0, 0, "", time.Now(), time.Time{}, tables
	st.Usage = store.Usage{}
	old := map[string]CondensedDoc{}
	for _, d := range st.Docs {
		old[d.Name] = d
	}
	var todo []condenseSource
	var keep []CondensedDoc
	for _, s := range srcs {
		d, ok := old[s.name]
		if ok && d.current(root, s) {
			keep = append(keep, d)
			continue
		}
		if ok && !redoEdited && d.keptEdited(root) {
			d.Changed = d.Changed || d.Stamp != s.stamp
			keep = append(keep, d)
			continue
		}
		if ok {
			keepVersion(root, id, d, "condense") // condensing it again replaces it
		}
		todo = append(todo, s)
	}
	st.Docs, st.Total = keep, len(todo)
	ctx, cancel := context.WithCancel(h.ctx)
	job := &condenseJob{cancel: cancel, state: &st}
	condenseJobs[key] = job
	snapshot := st
	condenseMu.Unlock()
	// what the knowledge base no longer has: its condensed files go
	gone := map[string]bool{}
	for name, d := range old {
		gone[name] = true
		for _, s := range srcs {
			if s.name == name {
				delete(gone, name)
			}
		}
		if gone[name] {
			keepVersion(root, id, d, "remove")
			_ = os.Remove(filepath.Join(root, filepath.FromSlash(d.File)))
		}
	}
	go h.runCondense(ctx, root, list[i], todo, job, len(gone) > 0 || len(todo) > 0 || st.Summary == "")
	return snapshot, nil
}

func (h *Hub) condenseProgress(job *condenseJob, msg string) {
	if job.progress != nil {
		job.progress(msg)
		return
	}
	condenseMu.Lock()
	st := *job.state
	condenseMu.Unlock()
	h.Bus.Publish(bus.Event{Type: "kb.condense", Summary: msg, Data: map[string]any{"kb": st.KB, "done": st.Done, "total": st.Total, "running": st.Running,
		"run": st.Run, "conversation": st.Conversation, "calls": st.Calls, "callsPlan": st.CallsPlan}})
}

func (h *Hub) runCondense(ctx context.Context, root string, kb KnowledgeBase, todo []condenseSource, job *condenseJob, resummarise bool) {
	st := job.state
	defer func() {
		condenseMu.Lock()
		st.Doing, st.Finished = "", time.Now()
		sortCondensed(st.Docs)
		final := *st
		final.Docs = append([]CondensedDoc(nil), st.Docs...)
		condenseMu.Unlock()
		// saved before it reads as ended and before the job goes, so no one
		// told it is done reads an older (or half-written) save
		_ = saveCondensed(root, final)
		condenseMu.Lock()
		st.Running = false
		delete(condenseJobs, root+"\x00"+kb.ID)
		condenseMu.Unlock()
		// its AI calls are Ask AI runs: Metrics counts them there
		h.condenseProgress(job, "done")
	}()
	units := condenseUnits(todo)
	condenseMu.Lock()
	st.Calls, st.CallsPlan = 0, 0
	for _, u := range units {
		st.CallsPlan += unitCalls(u)
	}
	if resummarise {
		st.CallsPlan++
	}
	condenseMu.Unlock()
	ai := h.jobAI(ctx, kb, job, h.cheapModel(""))
	dir := condenseDir(root, kb.ID)
	_ = os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	used := map[string]bool{} // files in docs/, by their path there
	docsDir := kbCondensedDir + "/" + kb.ID + "/docs/"
	for _, d := range st.Docs {
		used[strings.TrimPrefix(d.File, docsDir)] = true
	}
	// save keeps one document's condensed version (or its error)
	save := func(s condenseSource, md string, missing []string, u store.Usage, err error) {
		d := CondensedDoc{Name: s.name, Title: s.title, Stamp: s.stamp, Bytes: len(s.text), Missing: missing, At: time.Now(), Doc: s.doc, Part: s.part, Format: condenseFormat}
		if err == nil {
			md = condensedPage(s, md)
		}
		condenseMu.Lock()
		if err != nil {
			d.Error = kbfiles.ShortErr(err)
		} else {
			rel := docsDir + condensePath(s, used)
			_ = os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(rel))), 0o755)
			if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(md+"\n"), 0o644); err != nil {
				d.Error = kbfiles.ShortErr(err)
			} else {
				d.File, d.Size = rel, len(md)
			}
		}
		st.Docs = append(st.Docs, d)
		st.Done++
		st.Usage.Add(u)
		snap := *st
		condenseMu.Unlock()
		_ = saveCondensed(root, snap) // so a stop or a crash keeps what is done
		h.condenseProgress(job, "condensed "+s.title)
	}
	sem := make(chan struct{}, condenseParallel)
	var wg sync.WaitGroup
	for _, un := range units {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(un condenseUnit) {
			defer func() { <-sem; wg.Done() }()
			h.condenseUnit(ctx, ai, un, save)
		}(un)
	}
	wg.Wait()
	if ctx.Err() != nil {
		condenseMu.Lock()
		st.Error = "stopped: the rest is not condensed"
		condenseMu.Unlock()
		return
	}
	if resummarise && ctx.Err() == nil {
		h.condenseProgress(job, "writing the summary")
		condenseMu.Lock()
		st.Doing = "the summary"
		docs := append([]CondensedDoc(nil), st.Docs...)
		condenseMu.Unlock()
		sum, u, err := h.condenseSummary(root, ai, kb, docs)
		condenseMu.Lock()
		st.Usage.Add(u)
		if err != nil {
			st.Error = "the summary: " + kbfiles.ShortErr(err)
		} else {
			st.Summary = sum
		}
		condenseMu.Unlock()
		if err == nil {
			_ = os.WriteFile(filepath.Join(dir, "summary.md"), []byte(sum+"\n"), 0o644)
		}
	}
	condenseMu.Lock()
	docs := append([]CondensedDoc(nil), st.Docs...)
	sum := st.Summary
	condenseMu.Unlock()
	if err := h.indexCondensed(root, kb.ID, docs, sum); err != nil {
		condenseMu.Lock()
		st.Error = "its index: " + kbfiles.ShortErr(err)
		condenseMu.Unlock()
	}
}

// condensedPage puts a condensed document's title and its own index at its
// top: its properties (the document it condenses, the kinds of knowledge
// it holds) and each section with its kind, type, summary and keywords.
func condensedPage(s condenseSource, md string) string {
	md = strings.TrimSpace(md)
	if !strings.HasPrefix(md, "# ") {
		md = "# " + s.title + "\n\n" + md
	}
	n := kbskill.Counts(kbskill.Outline(s.name, md))
	props := []kbskill.Prop{
		{Name: "Condensed from", Value: textutil.FirstNonEmpty(s.doc, s.name)},
		{Name: "Holds", Value: kbskill.KindsLabel(n)},
		{Name: "Sections", Value: fmt.Sprintf("%d business, %d technical", n[kbskill.Business], n[kbskill.Technical])},
	}
	return strings.TrimSpace(kbskill.WithIndex(s.name, md, props))
}

// condensePath: where a condensed version goes in docs/: a document as
// one file named after it; a long document's sections in a folder named
// after it, one file each, numbered in its order ("manual/02-refunds.md")
func condensePath(s condenseSource, used map[string]bool) string {
	if s.doc == "" {
		return condenseFileName(s.name, used)
	}
	folder := strings.TrimSuffix(condenseFileName(s.doc, map[string]bool{}), ".md")
	_, sec, _ := strings.Cut(s.name, "#")
	sub := map[string]bool{}
	for f := range used {
		if rest, ok := strings.CutPrefix(f, folder+"/"); ok {
			sub[rest] = true
		}
	}
	f := folder + "/" + condenseFileName(fmt.Sprintf("%02d-%s", s.part, sec), sub)
	used[f] = true
	return f
}

// condenseFileName: the document's condensed file, named after it
func condenseFileName(name string, used map[string]bool) string {
	base := flow.Slug(strings.TrimSuffix(name, filepath.Ext(name)))
	if base == "" {
		base = "document"
	}
	if len(base) > 80 {
		base = strings.TrimRight(base[:80], "-")
	}
	f := base + ".md"
	for n := 2; used[f]; n++ {
		f = fmt.Sprintf("%s-%d.md", base, n)
	}
	used[f] = true
	return f
}

// condenseRules: how a condensed document is written; the knowledge
// skill (kbskill.Prompt) goes with it
const condenseRules = `Rules:
- Follow the knowledge skill above: classify every section business or technical, and put its marker on the line right after its heading.
- Keep every fact: each number, amount, percentage, date, limit, name, ID, code, command, SQL, path and URL, every condition and every exception, written exactly as in the document.
- Remove only repetition, filler and boilerplate (greetings, navigation, repeated notices).
- Add nothing that is not in the document, and do not generalise or interpret.
- One "##" section per topic of the document, named in the words a reader would search with, and "###" for its parts. A section that mixes business rules and how a system does it is split in two.
- Business rules follow the business skill's rule format; technical details the technical skill's formats; procedures as numbered steps; commands, code and SQL in code blocks, unchanged.
- Keep tables whole (as Markdown tables).
- Do not write a title, page properties or an "On this page" index: the app adds them.`

const condensePrompt = `Rewrite one document of a knowledge base so that it is concise and precise, and loses nothing.

%s

` + condenseRules + `
- Reply with the Markdown only: no preamble, no notes about what you did.

DOCUMENT: %s
<<<
%s
>>>`

const condenseBatchPrompt = `Rewrite each document of a knowledge base below so that it is concise and precise, and loses nothing. Each one on its own: do not merge them.

%s

` + condenseRules + `
- Reply with each document's Markdown after a line "=== DOCUMENT <its number>", in order, and nothing else: no preamble, no notes.

%s`

const condensePutBack = `For each document below, its condensed version left out the items listed, word for word. Write only what to add so that each item is back, with what the original says about it, each line under the heading of the condensed version where it belongs:
### <a heading of the condensed version, written exactly as there>
- <a line to add>
When no heading fits, use a new "## " heading named after the topic, with its marker on the next line (<!-- kb: business|technical <type> | summary: … | keywords: … -->).
Reply, for each document, after a line "=== DOCUMENT <its number>", with its additions only, and nothing else.

%s`

const condensePutBackMax = 12000 // characters of an original a put-back is shown: the paragraphs with the items

// condenseUnit is what one AI call condenses: one document (in parts when
// long), or several short ones together
type condenseUnit []condenseSource

// condenseUnits groups the short documents, up to condenseChunk
// characters and condenseBatchMax documents a call.
func condenseUnits(todo []condenseSource) []condenseUnit {
	var out []condenseUnit
	var batch condenseUnit
	size := 0
	flush := func() {
		if len(batch) > 0 {
			out = append(out, batch)
			batch, size = nil, 0
		}
	}
	for _, s := range todo {
		if len(s.text) >= condenseSmall {
			out = append(out, condenseUnit{s})
			continue
		}
		if size+len(s.text) > condenseChunk || len(batch) == condenseBatchMax {
			flush()
		}
		batch = append(batch, s)
		size += len(s.text)
	}
	flush()
	return out
}

// unitCalls: a unit's AI calls, before any put-back
func unitCalls(u condenseUnit) int {
	if len(u) != 1 {
		return 1
	}
	return (len(u[0].text) + condenseChunk - 1) / condenseChunk
}

var reBatchDoc = regexp.MustCompile(`(?m)^=== DOCUMENT (\d+)[^\n]*$`)

// condenseUnit condenses a unit and saves each of its documents. A batch's
// document the reply lacks is condensed on its own.
func (h *Hub) condenseUnit(ctx context.Context, ai aiFunc, un condenseUnit, save func(condenseSource, string, []string, store.Usage, error)) {
	if len(un) == 1 {
		md, missing, u, err := h.condenseDoc(ctx, ai, un[0])
		save(un[0], md, missing, u, err)
		return
	}
	var b strings.Builder
	titles := make([]string, len(un))
	for i, s := range un {
		fmt.Fprintf(&b, "=== DOCUMENT %d: %s\n<<<\n%s\n>>>\n\n", i+1, s.title, s.text)
		titles[i] = s.title
	}
	out, u, err := ai.call(fmt.Sprintf(condenseBatchPrompt, kbskill.Prompt(), b.String()), fmt.Sprintf("Condense %d documents: %s", len(un), strings.Join(titles, ", ")))
	parts := map[int]string{}
	if err == nil {
		parts = splitBatch(out)
	}
	var done []putBackItem
	for i, s := range un {
		if ctx.Err() != nil {
			return
		}
		md := cleanCondensed(parts[i+1])
		if md == "" { // not in the reply: on its own
			md2, missing, u2, err := h.condenseDoc(ctx, ai, s)
			u2.Add(u)
			u = store.Usage{}
			save(s, md2, missing, u2, err)
			continue
		}
		done = append(done, putBackItem{src: s, md: md, missing: condenseMissing(s.text, md)})
	}
	// what they left out: one put-back request for them all
	var pu store.Usage
	h.putBack(ctx, ai, done, &pu)
	u.Add(pu)
	for _, d := range done {
		save(d.src, d.md, showMissing(condenseMissing(d.src.text, d.md)), u, nil)
		u = store.Usage{} // the calls' usage, counted once
	}
}

// splitBatch: a batch reply's documents, by their number
func splitBatch(out string) map[int]string {
	parts := map[int]string{}
	idx := reBatchDoc.FindAllStringSubmatchIndex(out, -1)
	for k, m := range idx {
		n, _ := strconv.Atoi(out[m[2]:m[3]])
		end := len(out)
		if k+1 < len(idx) {
			end = idx[k+1][0]
		}
		parts[n] = strings.TrimSpace(out[m[1]:end])
	}
	return parts
}

func showMissing(missing []string) []string {
	if len(missing) > condenseShowMax {
		missing = append(missing[:condenseShowMax], fmt.Sprintf("… and %d more", len(missing)-condenseShowMax))
	}
	return missing
}

// condenseDoc condenses one document (in parts when long), checks it
// against the original, and asks once for what it dropped.
func (h *Hub) condenseDoc(ctx context.Context, ai aiFunc, s condenseSource) (string, []string, store.Usage, error) {
	var total store.Usage
	var parts []string
	chunks := splitChunks(s.text, condenseChunk)
	for i, chunk := range chunks {
		if ctx.Err() != nil {
			return "", nil, total, ctx.Err()
		}
		ask, title := "Condense "+s.title, s.title
		if len(chunks) > 1 { // a long document: in parts, merged after
			ask = fmt.Sprintf("Condense %s, part %d of %d", s.title, i+1, len(chunks))
			title = fmt.Sprintf("%s (part %d of %d)", s.title, i+1, len(chunks))
		}
		md, u, err := ai.call(fmt.Sprintf(condensePrompt, kbskill.Prompt(), title, chunk), ask)
		total.Add(u)
		if err != nil {
			return "", nil, total, err
		}
		parts = append(parts, cleanCondensed(md))
	}
	md := mergeParts(parts)
	if strings.TrimSpace(md) == "" {
		return "", nil, total, errors.New("the AI gave nothing back")
	}
	// what it left out: one put-back for the whole document, its parts merged
	if missing := condenseMissing(s.text, md); len(missing) > 0 {
		items := []putBackItem{{src: s, md: md, missing: missing}}
		h.putBack(ctx, ai, items, &total)
		md = items[0].md
	}
	return md, showMissing(condenseMissing(s.text, md)), total, nil
}

// putBackItem is a condensed document and what it left out
type putBackItem struct {
	src     condenseSource
	md      string
	missing []string
}

// putBack asks once, for all the documents that left something out, for
// only the lines that put it back (short to write, so quick), shown only
// the paragraphs of each original that have the items; it merges them
// under their headings and keeps each result that lacks less.
func (h *Hub) putBack(ctx context.Context, ai aiFunc, items []putBackItem, total *store.Usage) {
	var b strings.Builder
	var want []int // the items asked about, by their number in the request
	var titles []string
	n := 0
	for i, it := range items {
		if len(it.missing) == 0 {
			continue
		}
		var heads []string
		for _, l := range strings.Split(it.md, "\n") {
			if strings.HasPrefix(l, "#") {
				heads = append(heads, strings.TrimSpace(l))
			}
		}
		n++
		want = append(want, i)
		titles = append(titles, it.src.title)
		fmt.Fprintf(&b, "=== DOCUMENT %d: %s\nLEFT OUT:\n- %s\nITS HEADINGS:\n%s\nWHAT THE ORIGINAL SAYS ABOUT THEM:\n<<<\n%s\n>>>\n\n",
			n, it.src.title, strings.Join(it.missing, "\n- "), strings.Join(heads, "\n"), aroundItems(it.src.text, it.missing, condensePutBackMax))
	}
	if n == 0 || ctx.Err() != nil {
		return
	}
	if ai.plan != nil {
		ai.plan(1) // one more request than planned
	}
	ask := fmt.Sprintf("Condense %s: put back %d items it left out", titles[0], len(items[want[0]].missing))
	if n > 1 {
		ask = fmt.Sprintf("Condense: put back what %d documents left out (%s)", n, strings.Join(titles, ", "))
	}
	out, u, err := ai.call(fmt.Sprintf(condensePutBack, b.String()), ask)
	total.Add(u)
	if err != nil || strings.TrimSpace(out) == "" {
		return
	}
	adds := splitBatch(out)
	if len(adds) == 0 && n == 1 { // one document, no marker line
		adds = map[int]string{1: out}
	}
	for k, i := range want {
		add := cleanCondensed(adds[k+1])
		if add == "" {
			continue
		}
		merged := mergeAdditions(items[i].md, add)
		if len(condenseMissing(items[i].src.text, merged)) < len(items[i].missing) {
			items[i].md = merged
		}
	}
}

// aroundItems: the paragraphs of text that have any of the items, up to
// max characters (the start of the text when none has)
func aroundItems(text string, items []string, max int) string {
	var b strings.Builder
	for _, para := range strings.Split(text, "\n\n") {
		for _, it := range items {
			if strings.Contains(para, it) || strings.Contains(strings.ToLower(para), strings.ToLower(it)) {
				if b.Len()+len(para) > max {
					return strings.TrimSpace(b.String())
				}
				b.WriteString(strings.TrimSpace(para) + "\n\n")
				break
			}
		}
	}
	if b.Len() == 0 {
		return fbClip(text, max)
	}
	return strings.TrimSpace(b.String())
}

// mergeParts joins a long document's condensed parts into one: one "##"
// section of each name, in the order they first come, and under it one
// "###" topic of each name, their lines in the parts' order (and one
// section marker each). Parts condensed in the old format keep "What to
// do" before "How to do".
func mergeParts(parts []string) string {
	if len(parts) == 1 {
		return parts[0]
	}
	type sub struct {
		head  string
		lines []string
	}
	type top struct {
		head string
		subs []*sub // the first: lines before any ### (head "")
	}
	var tops []*top
	find := func(h string) *top {
		for _, t := range tops {
			if t.head == h {
				return t
			}
		}
		t := &top{head: h, subs: []*sub{{}}}
		tops = append(tops, t)
		return t
	}
	for _, p := range parts {
		for _, t := range tops { // a part's last blank line is not the next one's first
			for _, x := range t.subs {
				for len(x.lines) > 0 && strings.TrimSpace(x.lines[len(x.lines)-1]) == "" {
					x.lines = x.lines[:len(x.lines)-1]
				}
			}
		}
		cur := find("")
		cs := cur.subs[0]
		for _, l := range strings.Split(p, "\n") {
			tl := strings.TrimSpace(l)
			switch {
			case strings.HasPrefix(tl, "## "):
				cur = find(tl)
				cs = cur.subs[0]
				continue
			case strings.HasPrefix(tl, "### "):
				cs = nil
				for _, x := range cur.subs {
					if x.head == tl {
						cs = x
					}
				}
				if cs == nil {
					cs = &sub{head: tl}
					cur.subs = append(cur.subs, cs)
				}
				continue
			}
			if tl == "" && (len(cs.lines) == 0 || strings.TrimSpace(cs.lines[len(cs.lines)-1]) == "") {
				continue
			}
			if _, ok := kbskill.ParseMarker(tl); ok && hasMarker(cs.lines) { // the same section in another part
				continue
			}
			cs.lines = append(cs.lines, l)
		}
	}
	rank := func(h string) int {
		switch strings.ToLower(h) {
		case "":
			return 0
		case "## what to do":
			return 1
		case "## how to do":
			return 2
		}
		return 3
	}
	sort.SliceStable(tops, func(i, j int) bool { return rank(tops[i].head) < rank(tops[j].head) })
	var b strings.Builder
	for _, t := range tops {
		var body strings.Builder
		for _, x := range t.subs {
			text := strings.TrimSpace(strings.Join(x.lines, "\n"))
			if text == "" {
				continue
			}
			if x.head != "" {
				body.WriteString(x.head + "\n")
			}
			body.WriteString(text + "\n\n")
		}
		if body.Len() == 0 {
			continue
		}
		if t.head != "" {
			b.WriteString(t.head + "\n")
		}
		b.WriteString(body.String())
	}
	return strings.TrimSpace(b.String())
}

// mergeAdditions puts each "### heading" block of add at the end of that
// heading's section in md, or at the end when md has no such heading.
func hasMarker(lines []string) bool {
	for _, l := range lines {
		if _, ok := kbskill.ParseMarker(l); ok {
			return true
		}
	}
	return false
}

func mergeAdditions(md, add string) string {
	type block struct {
		head  string
		lines []string
	}
	var blocks []block
	for _, l := range strings.Split(add, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			blocks = append(blocks, block{head: strings.TrimSpace(l)})
			continue
		}
		if strings.TrimSpace(l) == "" {
			continue
		}
		if len(blocks) == 0 {
			blocks = append(blocks, block{})
		}
		blocks[len(blocks)-1].lines = append(blocks[len(blocks)-1].lines, l)
	}
	lines := strings.Split(md, "\n")
	for _, b := range blocks {
		if len(b.lines) == 0 {
			continue
		}
		at := -1
		for i, l := range lines {
			if b.head != "" && strings.TrimSpace(l) == b.head {
				at = i
				break
			}
		}
		if at < 0 { // a heading it does not have: a section at the end
			if b.head != "" {
				lines = append(lines, "", b.head)
			}
			lines = append(lines, b.lines...)
			continue
		}
		end := len(lines) // the section's end: the next heading
		for i := at + 1; i < len(lines); i++ {
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "#") {
				end = i
				break
			}
		}
		for end > at+1 && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		lines = append(lines[:end], append(append([]string(nil), b.lines...), lines[end:]...)...)
	}
	return strings.Join(lines, "\n")
}

// cleanCondensed drops a code fence the whole reply was wrapped in
func cleanCondensed(md string) string {
	md = strings.TrimSpace(md)
	if strings.HasPrefix(md, "```") && strings.HasSuffix(md, "```") {
		if i := strings.Index(md, "\n"); i > 0 {
			md = strings.TrimSpace(strings.TrimSuffix(md[i+1:], "```"))
		}
	}
	return md
}

// splitChunks cuts text into parts of about n characters, at paragraphs.
func splitChunks(text string, n int) []string {
	if len(text) <= n {
		return []string{text}
	}
	var out []string
	var b strings.Builder
	for _, para := range strings.SplitAfter(text, "\n\n") {
		if b.Len() > 0 && b.Len()+len(para) > n {
			out = append(out, b.String())
			b.Reset()
		}
		for len(para) > n { // one paragraph longer than a part
			out = append(out, para[:n])
			para = para[n:]
		}
		b.WriteString(para)
	}
	if strings.TrimSpace(b.String()) != "" {
		out = append(out, b.String())
	}
	return out
}

// the items a condensed version must keep, word for word
var (
	reURL     = regexp.MustCompile(`https?://[^\s)<>\]"'` + "`" + `]+`)
	reEmail   = regexp.MustCompile(`[\w.+-]+@[\w-]+(\.[\w-]+)+`)
	reCode    = regexp.MustCompile("`([^`\n]{1,80})`")
	reID      = regexp.MustCompile(`\b[A-Z][A-Z0-9]*[-_]?\d+[A-Z0-9]*\b`)                          // FR-012, T021, ABC123, ISO27001
	reNumber  = regexp.MustCompile(`\d+(?:[.,:/-]\d+)*\s?%?`)                                      // 30, 1,000, 4.5, 2026-12-10, 14:30, 15%
	reIdent   = regexp.MustCompile(`\b(?:[a-z]+[A-Z][A-Za-z0-9]*|[A-Z][a-z]+[A-Z][A-Za-z0-9]*)\b`) // camelCase, PascalCase
	reSnake   = regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9]*_[A-Za-z0-9_]+\b`)                       // snake_case, CONSTANT_NAME
	rePath    = regexp.MustCompile(`(?:\.{0,2}/)?(?:[\w.-]+/)+[\w.-]+\.\w{1,5}\b`)                 // src/main/Order.java
	reNumNorm = regexp.MustCompile(`(\d),(\d{3})`)
	// a one-digit amount with its unit: "2 days", "5 kg", "3 EUR"
	reSmallQty = regexp.MustCompile(`(?i)\b(\d)\s?(` + qtyUnits + `)\b`)
)

const qtyUnits = `days?|weeks?|months?|years?|hours?|hrs?|minutes?|mins?|seconds?|secs?|business|working|kg|g|km|m|cm|mm|l|ml|eur|usd|gbp|chf|inr|times|items?|users?|people|persons?|attempts?|retries|tries|pieces?|parts?|levels?|approvals?|approvers?|copies|steps|versions?|replicas?|nodes?|gb|mb|tb|kb`

// condenseMissing: the items of the original (numbers, IDs, code, links,
// paths, identifiers) that the condensed text does not have
func condenseMissing(orig, cond string) []string {
	norm := func(s string) string {
		s = reNumNorm.ReplaceAllString(s, "$1$2") // 1,000 = 1000
		return strings.Join(strings.Fields(s), " ")
	}
	have := norm(cond)
	haveLower := strings.ToLower(have)
	seen := map[string]bool{}
	var out []string
	check := func(item string, caseless bool) {
		item = strings.TrimRight(strings.TrimSpace(item), ".,;:")
		if item == "" || seen[item] {
			return
		}
		seen[item] = true
		n := norm(item)
		if caseless {
			if strings.Contains(haveLower, strings.ToLower(n)) {
				return
			}
		} else if strings.Contains(have, n) {
			return
		}
		out = append(out, item)
	}
	for _, m := range reURL.FindAllString(orig, -1) {
		check(m, false)
	}
	for _, m := range reEmail.FindAllString(orig, -1) {
		check(m, true)
	}
	for _, m := range reCode.FindAllStringSubmatch(orig, -1) {
		check(m[1], false)
	}
	for _, m := range rePath.FindAllString(orig, -1) {
		check(m, false)
	}
	for _, m := range reID.FindAllString(orig, -1) {
		check(m, false)
	}
	for _, m := range reIdent.FindAllString(orig, -1) {
		check(m, false)
	}
	for _, m := range reSnake.FindAllString(orig, -1) {
		check(m, false)
	}
	for _, m := range reSmallQty.FindAllStringSubmatch(orig, -1) {
		item := m[1] + " " + strings.ToLower(m[2])
		if seen[item] {
			continue
		}
		seen[item] = true
		unit := strings.TrimSuffix(strings.ToLower(m[2]), "s")
		if !regexp.MustCompile(`(?i)\b` + m[1] + `\s?` + regexp.QuoteMeta(unit) + `s?\b`).MatchString(cond) {
			out = append(out, m[1]+" "+m[2])
		}
	}
	for _, m := range reNumber.FindAllString(orig, -1) {
		m = strings.TrimSpace(m)
		if len(strings.Trim(m, "%")) < 2 && !strings.HasSuffix(m, "%") {
			continue // one digit: list numbers, "step 3": too common to check
		}
		check(m, false)
	}
	return out
}

const condenseSummaryPrompt = `Below are the condensed documents of the knowledge base "%s"%s. Write its summary in Markdown, exactly these three parts:

## Topics
Bullet points: what it covers, one line each.

## Key terms
One line: the terms its documents use, each with the other words people may ask with in brackets, comma separated, e.g. "refund (money back, reimbursement), RMA (return number)".

## Answers questions like
Five to eight example questions it answers.

Reply with the Markdown only.

%s`

func (h *Hub) condenseSummary(root string, ai aiFunc, kb KnowledgeBase, docs []CondensedDoc) (string, store.Usage, error) {
	var b strings.Builder
	for _, d := range docs {
		if d.File == "" {
			continue
		}
		t, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File)))
		if err != nil {
			continue
		}
		room := condenseSummary - b.Len()
		if room < 300 {
			break
		}
		text := string(t)
		if per := max(600, condenseSummary/max(1, len(docs))); len(text) > per {
			text = text[:per] + "…"
		}
		if len(text) > room {
			text = text[:room]
		}
		fmt.Fprintf(&b, "=== %s\n%s\n\n", d.Title, strings.TrimSpace(text))
	}
	if b.Len() == 0 {
		return "", store.Usage{}, errors.New("no condensed documents to sum up")
	}
	desc := ""
	if kb.Desc != "" {
		desc = " (" + kb.Desc + ")"
	}
	md, u, err := ai.call(fmt.Sprintf(condenseSummaryPrompt, kb.Name, desc, b.String()), "Summarise "+kb.Name+": topics, key terms, questions it answers")
	return cleanCondensed(md), u, err
}

// indexCondensed builds the condensed versions' own index (and the summary
// as one more document), swapped in at the end.
func (h *Hub) indexCondensed(root, id string, docs []CondensedDoc, summary string) error {
	defer h.writeContents(root, id, docs, summary)
	// a rejected one: its original, so search loses nothing
	orig := map[string]condenseSource{}
	for _, d := range docs {
		if d.Review == ReviewRejected {
			srcs, _, _ := h.condenseSources(id)
			for _, s := range srcs {
				orig[s.name] = s
			}
			break
		}
	}
	dir := filepath.Join(condenseDir(root, id), "index")
	tmp := dir + ".new"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	x, err := chat.OpenIndexAt(tmp)
	if err != nil {
		return err
	}
	x.Classify = true
	for _, d := range docs {
		if s, ok := orig[d.Name]; ok && d.Review == ReviewRejected {
			if _, err := x.Add(chat.Data{Name: d.Name, Title: d.Title + " (original)"}, s.text); err != nil {
				x.Close()
				return err
			}
			continue
		}
		if d.File == "" {
			continue
		}
		t, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File)))
		if err != nil {
			continue
		}
		if _, err := x.Add(chat.Data{Name: d.Name, Title: d.Title + " (condensed)"}, kbskill.StripIndex(string(t))); err != nil {
			x.Close()
			return err
		}
	}
	if strings.TrimSpace(summary) != "" {
		if _, err := x.Add(chat.Data{Name: "summary.md", Title: "Summary of the knowledge base"}, summary); err != nil {
			x.Close()
			return err
		}
	}
	x.Close()
	_ = os.RemoveAll(dir)
	return fsutil.Replace(tmp, dir)
}

// CondensedDocument is one document's condensed version, for review.
type CondensedDocument struct {
	CondensedDoc
	Markdown string `json:"markdown"`
	Original string `json:"original"` // the original, as condensed, to compare
}

// CondensedDocument reads a document's condensed version.
func (h *Hub) CondensedDocument(id, name string) (CondensedDocument, error) {
	d, err := h.condensedDocument(id, name)
	if err == nil {
		if srcs, _, e := h.condenseSources(id); e == nil {
			var parts []string
			for _, s := range srcs {
				if s.name == name || s.doc == name {
					parts = append(parts, s.text)
				}
			}
			d.Original = strings.Join(parts, "\n\n")
		}
	}
	return d, err
}

func (h *Hub) condensedDocument(id, name string) (CondensedDocument, error) {
	root, err := h.need()
	if err != nil {
		return CondensedDocument{}, err
	}
	for _, d := range loadCondensed(root, id).Docs {
		if d.Name == name {
			out := CondensedDocument{CondensedDoc: d}
			if d.File != "" {
				b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File)))
				if err != nil {
					return out, err
				}
				out.Markdown = string(b)
			}
			return out, nil
		}
	}
	// a long document: its sections, each under its heading, in order
	var out CondensedDocument
	var md []string
	for _, d := range loadCondensed(root, id).Docs { // in order (sortCondensed)
		if d.Doc != name {
			continue
		}
		if out.Name == "" {
			out.CondensedDoc = CondensedDoc{Name: name, Title: name, Stamp: d.Stamp, At: d.At}
		}
		out.Bytes += d.Bytes
		out.Size += d.Size
		switch { // the document's review: rejected if a section is, approved when all are
		case out.Part == 0:
			out.Review, out.Part = d.Review, 1
		case d.Review == ReviewRejected || out.Review == ReviewRejected:
			out.Review = ReviewRejected
		case d.Review != out.Review:
			out.Review = ""
		}
		out.Missing = append(out.Missing, d.Missing...)
		if d.At.After(out.At) {
			out.At = d.At
		}
		_, head, _ := strings.Cut(d.Title, " › ")
		if d.Error != "" {
			out.Error = textutil.FirstNonEmpty(out.Error, head+": "+d.Error)
			continue
		}
		if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File))); err == nil {
			md = append(md, "# "+head+"\n\n"+strings.TrimSpace(string(b)))
		}
	}
	if out.Name != "" {
		out.Part = 0
		out.Markdown = strings.Join(md, "\n\n") + "\n"
		return out, nil
	}
	return CondensedDocument{}, fmt.Errorf("%s is not condensed yet", name)
}

// SetKnowledgeUse says what a knowledge base's search reads: the
// originals (""), the condensed versions ("condensed") or both ("both").
func (h *Hub) SetKnowledgeUse(id, use string) (KnowledgeBase, error) {
	root, err := h.need()
	if err != nil {
		return KnowledgeBase{}, err
	}
	if use != KBUseOriginal && use != KBUseCondensed && use != KBUseBoth {
		return KnowledgeBase{}, fmt.Errorf("search reads the originals, the condensed versions or both, not %q", use)
	}
	list := h.loadKBs(root)
	i := slicesIndex(list, id)
	if i < 0 {
		return KnowledgeBase{}, fmt.Errorf("no knowledge base %q", id)
	}
	if use != KBUseOriginal && !fileExists(filepath.Join(condenseDir(root, id), "index", chat.IndexFile)) {
		return list[i], errors.New("condense it first")
	}
	list[i].Use = use
	return list[i], h.saveKBs(root, list)
}

// kbSearchDirs: the indexes a knowledge base's search reads, by its Use
// (the originals when it has no condensed index)
func (h *Hub) kbSearchDirs(root string, kb KnowledgeBase) []string {
	orig := h.kbIndexDir(root, kb.ID)
	cond := filepath.Join(condenseDir(root, kb.ID), "index")
	if kb.Use == KBUseOriginal || !fileExists(filepath.Join(cond, chat.IndexFile)) {
		return []string{orig}
	}
	if kb.Use == KBUseCondensed {
		return []string{cond}
	}
	return []string{orig, cond}
}

// keyTerms: the summary's key terms line, for the knowledge base's
// description where the AI picks what to search
func keyTerms(root, id string) string {
	b, err := os.ReadFile(filepath.Join(condenseDir(root, id), "summary.md"))
	if err != nil {
		return ""
	}
	_, rest, ok := strings.Cut(string(b), "## Key terms")
	if !ok {
		return ""
	}
	for _, l := range strings.Split(rest, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			if strings.HasPrefix(l, "## ") {
				return ""
			}
			if len(l) > 400 {
				l = l[:400] + "…"
			}
			return l
		}
	}
	return ""
}

// contentsFile: the condensed versions' table of contents, beside them
const contentsFile = "contents.md"

// writeContents writes contents.md: each document, a long one's sections
// in order, with its file, size, the topics it covers and its review, and
// the name search_knowledge reads it by. The AI reads it to pull in only
// what a conversation needs; people open it to find their way.
func (h *Hub) writeContents(root, id string, docs []CondensedDoc, summary string) {
	name := id
	if list := h.loadKBs(root); len(list) > 0 {
		for _, k := range list {
			if k.ID == id {
				name = k.Name
			}
		}
	}
	dir := condenseDir(root, id)
	var b strings.Builder
	parts, docN := 0, map[string]bool{}
	for _, d := range docs {
		if d.File != "" || d.Review == ReviewRejected {
			parts++
			docN[d.docKey()] = true
		}
	}
	fmt.Fprintf(&b, "# Contents of %s\n\n%d documents", name, len(docN))
	if parts > len(docN) {
		fmt.Fprintf(&b, " in %d parts", parts)
	}
	b.WriteString(". Read one with search_knowledge `read` and its name; `\"all\"` only when all of it is needed.\n")
	if strings.TrimSpace(summary) != "" {
		b.WriteString("\nThe summary (topics, key terms, questions it answers): [summary.md](summary.md)\n")
	}
	last := ""
	for _, d := range docs {
		if d.File == "" && d.Review != ReviewRejected {
			continue
		}
		indent := ""
		if d.Doc != "" {
			if d.Doc != last {
				fmt.Fprintf(&b, "\n## %s\n\n", d.Doc)
			}
			indent = ""
		} else {
			fmt.Fprintf(&b, "\n## %s\n\n", d.Name)
		}
		last = d.docKey()
		title := d.Title
		if d.Doc != "" {
			if _, h, ok := strings.Cut(d.Title, " › "); ok {
				title = h
			}
		}
		state := map[string]string{"": "to review", ReviewApproved: "approved", ReviewRejected: "rejected: the original is read"}[d.Review]
		link := title
		if d.File != "" {
			link = fmt.Sprintf("[%s](%s)", title, strings.TrimPrefix(d.File, kbCondensedDir+"/"+id+"/"))
		}
		fmt.Fprintf(&b, "%s- %s — `%s` · %s → %s · %s\n", indent, link, d.Name, kbChars(d.Bytes), kbChars(d.Size), state)
		if d.File != "" && d.Review != ReviewRejected {
			if t, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File))); err == nil {
				var topics []string
				for _, hd := range kbskill.Outline(d.Name, string(t)) {
					if hd.Level > 3 {
						continue
					}
					topics = append(topics, fmt.Sprintf("%s [%s %s]", hd.Title, hd.Class.Kind, hd.Class.Type))
				}
				if len(topics) > 0 {
					if len(topics) > 25 {
						topics = append(topics[:25], fmt.Sprintf("… %d more", len(topics)-25))
					}
					fmt.Fprintf(&b, "%s  - topics: %s\n", indent, strings.Join(topics, " · "))
				}
			}
		}
	}
	_ = os.WriteFile(filepath.Join(dir, contentsFile), []byte(b.String()), 0o644)
}

func kbChars(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}

// ReviewCondensed records the person's decision on condensed versions
// (by name; a long document's name covers its sections): approved,
// rejected (search reads the original instead, and condensing again
// redoes it) or "" (not reviewed). Search's index and the contents follow.
func (h *Hub) ReviewCondensed(id string, names []string, verdict string) (CondenseState, error) {
	root, err := h.need()
	if err != nil {
		return CondenseState{}, err
	}
	if verdict != "" && verdict != ReviewApproved && verdict != ReviewRejected {
		return CondenseState{}, fmt.Errorf("a review is approved, rejected or none, not %q", verdict)
	}
	condenseMu.Lock()
	if condenseJobs[root+"\x00"+id] != nil {
		condenseMu.Unlock()
		return CondenseState{}, errors.New("it is condensing: review when it is done")
	}
	condenseMu.Unlock()
	st := loadCondensed(root, id)
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	n := 0
	for i, d := range st.Docs {
		if (want[d.Name] || want[d.Doc]) && (d.File != "" || verdict != ReviewApproved) {
			st.Docs[i].Review = verdict
			n++
		}
	}
	if n == 0 {
		return st, errors.New("none of those is condensed")
	}
	if err := saveCondensed(root, st); err != nil {
		return st, err
	}
	if err := h.indexCondensed(root, id, st.Docs, st.Summary); err != nil {
		return st, err
	}
	return st, nil
}
