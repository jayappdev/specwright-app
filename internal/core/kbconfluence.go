package core

// Prepare a knowledge base for Confluence: its sections (the condensed
// versions' when it is condensed in the current format, else the
// originals'), each classified business or technical, are arranged by the
// AI into a page tree following the knowledge skill (business: capability
// › sub-capability or business entity, their rules as sections;
// technical: system › component), then each page is written from its
// sections, checked against them like a condensed document, and given its
// own index. The app adds the master index of every capability and
// system. The pages are kept in the project
// (.codegen/knowledge/confluence/<id>/) and exported as a zip: Markdown,
// Confluence's storage format, a manifest and a script that publishes them
// to Confluence Cloud.
//
// Preparing again plans again only when the sections changed, and
// rewrites only the pages whose sections or place changed.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/kbfiles"
	"workflowstudio/internal/kbpages"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
)

const (
	kbConfluenceDir  = kbDir + "/confluence"
	confluenceMaxSec = 1500  // sections one plan can arrange
	confluenceChunk  = 30000 // characters of sources a page is written from in one AI call
)

// ConfluenceState is a knowledge base's pages for Confluence: being
// prepared, or ready.
type ConfluenceState struct {
	KB       string    `json:"kb"`
	Kinds    []string  `json:"kinds"` // business, technical
	Running  bool      `json:"running"`
	Done     int       `json:"done"`  // pages written in this run
	Total    int       `json:"total"` // pages to write in this run
	Doing    string    `json:"doing,omitempty"`
	Started  time.Time `json:"started,omitzero"`
	Finished time.Time `json:"finished,omitzero"`
	Error    string    `json:"error,omitempty"`
	// Source: what the pages were written from: "condensed" or "original"
	Source   string       `json:"source,omitempty"`
	Sections int          `json:"sections"` // sections arranged
	Tree     kbpages.Tree `json:"tree"`
	// Unplaced: sections the plan left out, put on an "Other …" page
	Unplaced     int         `json:"unplaced,omitempty"`
	Usage        store.Usage `json:"usage"`
	Conversation string      `json:"conversation,omitempty"`
	Run          string      `json:"run,omitempty"`
	Calls        int         `json:"calls"`
	CallsPlan    int         `json:"callsPlan"`
	// Planned: the sections the tree was planned from (their keys), to
	// plan again only when they change
	Planned []string `json:"planned,omitempty"`
	// Stale: prepared pages that are older than the sections they are
	// written from (you edited or condensed them since); Replan: sections
	// were added, removed or renamed since, so the pages are planned again.
	// Both are worked out when read, never stored.
	Stale  int  `json:"stale,omitempty"`
	Replan bool `json:"replan,omitempty"`
	// Exported: where the pages' zip was last saved, and when
	Exported   string    `json:"exported,omitempty"`
	ExportedAt time.Time `json:"exportedAt,omitzero"`
}

// ConfluencePlan says what preparing would read, before it starts.
type ConfluencePlan struct {
	Source    string `json:"source"` // condensed | original
	Business  int    `json:"business"`
	Technical int    `json:"technical"`
	// OldFormat: condensed documents in the old format (condense again
	// first, for sections the AI classified)
	OldFormat int    `json:"oldFormat,omitempty"`
	Pages     int    `json:"pages"` // pages prepared before
	Model     string `json:"model,omitempty"`
}

// ConfluencePageDoc is one prepared page: its Markdown and its storage
// format, for the preview.
type ConfluencePageDoc struct {
	kbpages.Page
	Markdown string `json:"markdown"`
	Storage  string `json:"storage"`
}

type confluenceJob struct {
	cancel context.CancelFunc
	state  *ConfluenceState
	prog   *CondenseState // the AI calls' progress (jobAI)
}

var confluenceJobs = map[string]*confluenceJob{} // root + "\x00" + id, under condenseMu

func confluenceDir(root, id string) string {
	return filepath.Join(root, filepath.FromSlash(kbConfluenceDir), id)
}

func loadConfluence(root, id string) ConfluenceState {
	st := ConfluenceState{KB: id}
	if b, err := os.ReadFile(filepath.Join(confluenceDir(root, id), "state.json")); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	st.KB, st.Running = id, false
	if st.Tree.Pages == nil {
		st.Tree.Pages = []kbpages.Page{}
	}
	return st
}

func saveConfluence(root string, st ConfluenceState) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(filepath.Join(confluenceDir(root, st.KB), "state.json"), append(b, '\n'), 0o644)
}

// kbSection is one section a page is written from.
type kbSection struct {
	Key   string // doc#path, unique
	Doc   string
	Path  string
	Class kbskill.Class
	Text  string
}

// kbSections reads a knowledge base's sections: from its condensed
// versions when every one of them is in the current format, else from
// the originals as indexed.
func (h *Hub) kbSections(root string, kb KnowledgeBase) ([]kbSection, string, error) {
	cs := loadCondensed(root, kb.ID)
	condensed := len(cs.Docs) > 0
	for _, d := range cs.Docs {
		if d.File != "" && d.Format != condenseFormat {
			condensed = false
		}
	}
	var out []kbSection
	seen := map[string]int{}
	add := func(doc, path string, c kbskill.Class, text string) {
		text = strings.TrimSpace(kbskill.StripMarkers(text))
		if text == "" {
			return
		}
		key := doc + "#" + path
		if n := seen[key]; n > 0 {
			seen[key] = n + 1
			key = fmt.Sprintf("%s~%d", key, n+1)
		} else {
			seen[key] = 1
		}
		out = append(out, kbSection{Key: key, Doc: doc, Path: path, Class: c, Text: text})
	}
	if condensed {
		for _, d := range cs.Docs {
			if d.File == "" || d.Review == ReviewRejected {
				continue
			}
			b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File)))
			if err != nil {
				continue
			}
			for _, hd := range kbskill.Outline(d.Name, string(b)) {
				add(d.Name, hd.Path, hd.Class, hd.Text)
			}
		}
		return out, "condensed", nil
	}
	x, _, err := h.openKB(kb.ID)
	if err != nil {
		return nil, "", err
	}
	defer x.Close()
	cat, err := x.Catalog()
	if err != nil {
		return nil, "", err
	}
	for _, e := range cat {
		if e.Kind == "table" {
			continue
		}
		ps, _ := x.Passages(e.Name)
		for i := 0; i < len(ps); {
			j := i
			var b strings.Builder
			for j < len(ps) && ps[j].Heading == ps[i].Heading {
				b.WriteString(ps[j].Text + "\n\n")
				j++
			}
			c := kbskill.Class{Kind: ps[i].Kind, Type: ps[i].Type}
			if m, ok := kbskill.ParseMarker(b.String()); ok {
				c = m
			}
			add(e.Name, textutil.FirstNonEmpty(ps[i].Heading, e.Title), c, b.String())
			i = j
		}
	}
	return out, "original", nil
}

func keepKinds(secs []kbSection, kinds []string) []kbSection {
	var out []kbSection
	for _, s := range secs {
		if slices.Contains(kinds, s.Class.Kind) {
			out = append(out, s)
		}
	}
	return out
}

func confluenceKinds(kinds []string) []string {
	var out []string
	for _, k := range []string{kbskill.Business, kbskill.Technical} {
		if slices.Contains(kinds, k) || len(kinds) == 0 {
			out = append(out, k)
		}
	}
	return out
}

// PlanConfluence counts what preparing a knowledge base for Confluence
// would read.
func (h *Hub) PlanConfluence(id string) (ConfluencePlan, error) {
	root, err := h.need()
	if err != nil {
		return ConfluencePlan{}, err
	}
	list := h.loadKBs(root)
	i := slicesIndex(list, id)
	if i < 0 {
		return ConfluencePlan{}, fmt.Errorf("no knowledge base %q", id)
	}
	if list[i].Indexed.IsZero() {
		return ConfluencePlan{}, errors.New("index it first")
	}
	secs, src, err := h.kbSections(root, list[i])
	if err != nil {
		return ConfluencePlan{}, err
	}
	p := ConfluencePlan{Source: src, Model: h.cheapModel(""), Pages: len(loadConfluence(root, id).Tree.Pages)}
	for _, s := range secs {
		if s.Class.Kind == kbskill.Technical {
			p.Technical++
		} else {
			p.Business++
		}
	}
	for _, d := range loadCondensed(root, id).Docs {
		if d.File != "" && d.Format != condenseFormat {
			p.OldFormat++
		}
	}
	return p, nil
}

// ConfluenceStatus is a knowledge base's pages for Confluence as they
// stand.
func (h *Hub) ConfluenceStatus(id string) (ConfluenceState, error) {
	root, err := h.need()
	if err != nil {
		return ConfluenceState{}, err
	}
	condenseMu.Lock()
	defer condenseMu.Unlock()
	if j := confluenceJobs[root+"\x00"+id]; j != nil {
		return j.snapshot(), nil
	}
	st := loadConfluence(root, id)
	h.markStale(root, &st)
	return st, nil
}

// markStale says which prepared pages are older than the sections they
// were written from: prepared pages stay as they were until you prepare
// them again, and without this they look current after you edit.
func (h *Hub) markStale(root string, st *ConfluenceState) {
	st.Stale, st.Replan = 0, false
	if len(st.Tree.Pages) == 0 {
		return
	}
	list := h.loadKBs(root)
	i := slicesIndex(list, st.KB)
	if i < 0 {
		return
	}
	secs, src, err := h.kbSections(root, list[i])
	if err != nil {
		return
	}
	secs = keepKinds(secs, confluenceKinds(st.Kinds))
	keys := make([]string, len(secs))
	byKey := make(map[string]kbSection, len(secs))
	for i, s := range secs {
		keys[i], byKey[s.Key] = s.Key, s
	}
	if src != st.Source || !slices.Equal(st.Planned, keys) {
		st.Replan, st.Stale = true, len(st.Tree.Pages)
		return
	}
	for _, p := range st.Tree.Pages {
		if p.Stamp != "" && p.Stamp != pageStamp(st.Tree, p, byKey) {
			st.Stale++
		}
	}
}

// snapshot: the state with the AI calls' progress (under condenseMu)
func (j *confluenceJob) snapshot() ConfluenceState {
	st := *j.state
	st.Conversation, st.Run, st.Calls, st.CallsPlan = j.prog.Conversation, j.prog.Run, j.prog.Calls, j.prog.CallsPlan
	st.Tree.Pages = append([]kbpages.Page(nil), j.state.Tree.Pages...)
	return st
}

// StopConfluence stops preparing pages.
func (h *Hub) StopConfluence(id string) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	condenseMu.Lock()
	j := confluenceJobs[root+"\x00"+id]
	condenseMu.Unlock()
	if j == nil {
		return errors.New("it is not being prepared")
	}
	j.cancel()
	return nil
}

// PrepareConfluence starts preparing a knowledge base's pages for
// Confluence in the background (progress: "kb.confluence" events): kinds
// are the kinds of knowledge to put in pages (business, technical; none:
// both).
func (h *Hub) PrepareConfluence(id string, kinds []string) (ConfluenceState, error) {
	root, err := h.need()
	if err != nil {
		return ConfluenceState{}, err
	}
	list := h.loadKBs(root)
	i := slicesIndex(list, id)
	if i < 0 {
		return ConfluenceState{}, fmt.Errorf("no knowledge base %q", id)
	}
	kb := list[i]
	if kb.Indexed.IsZero() {
		return ConfluenceState{}, errors.New("index it first: the pages are written from its documents as indexed")
	}
	kinds = confluenceKinds(kinds)
	secs, src, err := h.kbSections(root, kb)
	if err != nil {
		return ConfluenceState{}, err
	}
	secs = keepKinds(secs, kinds)
	if len(secs) == 0 {
		return ConfluenceState{}, fmt.Errorf("it has no %s sections", strings.Join(kinds, " or "))
	}
	if len(secs) > confluenceMaxSec {
		return ConfluenceState{}, fmt.Errorf("it has %d sections; pages can be prepared from up to %d at once: split it into smaller knowledge bases (by domain or system)", len(secs), confluenceMaxSec)
	}
	key := root + "\x00" + id
	condenseMu.Lock()
	if j := confluenceJobs[key]; j != nil {
		st := j.snapshot()
		condenseMu.Unlock()
		return st, nil
	}
	if j := condenseJobs[key]; j != nil {
		condenseMu.Unlock()
		return ConfluenceState{}, errors.New("it is being condensed: prepare its pages once that is done")
	}
	st := loadConfluence(root, id)
	prev := st
	st.Running, st.Done, st.Total, st.Error, st.Started, st.Finished = true, 0, 0, "", time.Now(), time.Time{}
	st.Usage, st.Source, st.Sections, st.Unplaced = store.Usage{}, src, len(secs), 0
	if !slices.Equal(st.Kinds, kinds) {
		st.Planned = nil // other kinds: plan again
	}
	st.Kinds = kinds
	st.Tree.Name = kb.Name
	ctx, cancel := context.WithCancel(h.ctx)
	job := &confluenceJob{cancel: cancel, state: &st, prog: &CondenseState{KB: id}}
	confluenceJobs[key] = job
	snap := job.snapshot()
	condenseMu.Unlock()
	go h.runConfluence(ctx, root, kb, secs, prev, job)
	return snap, nil
}

func (h *Hub) confluenceProgress(job *confluenceJob, msg string) {
	condenseMu.Lock()
	st := job.snapshot()
	condenseMu.Unlock()
	h.Bus.Publish(bus.Event{Type: "kb.confluence", Summary: msg, Data: map[string]any{"kb": st.KB, "done": st.Done, "total": st.Total, "running": st.Running,
		"doing": st.Doing, "calls": st.Calls, "callsPlan": st.CallsPlan, "conversation": st.Conversation, "run": st.Run}})
}

func (h *Hub) runConfluence(ctx context.Context, root string, kb KnowledgeBase, secs []kbSection, prev ConfluenceState, job *confluenceJob) {
	st := job.state
	dir := confluenceDir(root, kb.ID)
	defer func() {
		condenseMu.Lock()
		st.Doing, st.Finished = "", time.Now()
		final := job.snapshot()
		final.Running = false
		condenseMu.Unlock()
		_ = saveConfluence(root, final)
		condenseMu.Lock()
		st.Running = false
		delete(confluenceJobs, root+"\x00"+kb.ID)
		condenseMu.Unlock()
		h.confluenceProgress(job, "done")
	}()
	fail := func(msg string) {
		condenseMu.Lock()
		st.Error = msg
		condenseMu.Unlock()
	}
	_ = os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	cj := &condenseJob{cancel: job.cancel, state: job.prog, title: "Prepare " + kb.Name + " for Confluence",
		progress: func(msg string) {
			condenseMu.Lock()
			st.Doing = msg
			condenseMu.Unlock()
			h.confluenceProgress(job, msg)
		}}
	ai := h.jobAI(ctx, kb, cj, h.cheapModel(""))
	addUsage := func(u store.Usage) {
		condenseMu.Lock()
		st.Usage.Add(u)
		condenseMu.Unlock()
	}

	// the tree: planned again only when the sections changed
	keys := make([]string, len(secs))
	for i, s := range secs {
		keys[i] = s.Key
	}
	tree := prev.Tree
	tree.Name = kb.Name
	if !slices.Equal(prev.Planned, keys) || len(tree.Pages) == 0 {
		condenseMu.Lock()
		job.prog.CallsPlan++
		st.Doing = "planning the pages"
		condenseMu.Unlock()
		h.confluenceProgress(job, "planning the pages")
		out, u, err := ai.call(confluencePlanPrompt(kb, st.Kinds, secs), fmt.Sprintf("Plan the Confluence pages of %s from its %d sections", kb.Name, len(secs)))
		addUsage(u)
		if err != nil {
			fail("planning the pages: " + kbfiles.ShortErr(err))
			return
		}
		pages, unplaced, err := parsePagePlan(out, secs, st.Kinds)
		if err != nil {
			fail("planning the pages: " + err.Error())
			return
		}
		tree.Pages = pages
		condenseMu.Lock()
		st.Unplaced, st.Planned = unplaced, keys
		condenseMu.Unlock()
	}
	condenseMu.Lock()
	st.Tree = tree
	condenseMu.Unlock()

	// each page: written again when its sources or its place changed
	byKey := map[string]kbSection{}
	for _, s := range secs {
		byKey[s.Key] = s
	}
	old := map[string]kbpages.Page{}
	for _, p := range prev.Tree.Pages {
		old[p.ID] = p
	}
	var todo []int
	for i := range tree.Pages {
		p := &tree.Pages[i]
		p.Stamp = pageStamp(tree, *p, byKey)
		p.File = filepath.ToSlash(filepath.Join(kbConfluenceDir, kb.ID, "pages", kbpages.FileName(p.ID)))
		if o, ok := old[p.ID]; ok && o.Stamp == p.Stamp && o.Error == "" && fileExists(filepath.Join(root, filepath.FromSlash(o.File))) {
			p.Missing = o.Missing
			continue
		}
		todo = append(todo, i)
	}
	condenseMu.Lock()
	st.Tree.Pages = append([]kbpages.Page(nil), tree.Pages...)
	st.Total = len(todo)
	for _, i := range todo {
		job.prog.CallsPlan += len(pageChunks(tree.Pages[i], byKey))
	}
	condenseMu.Unlock()
	reviewed := time.Now().Format("2006-01-02")
	sem := make(chan struct{}, condenseParallel)
	var wg sync.WaitGroup
	for _, i := range todo {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(i int) {
			defer func() { <-sem; wg.Done() }()
			p := tree.Pages[i]
			body, missing, u, err := h.writePage(ctx, ai, kb, tree, p, byKey)
			addUsage(u)
			if err == nil {
				md := tree.Render(p, body, reviewed)
				err = os.WriteFile(filepath.Join(root, filepath.FromSlash(p.File)), []byte(md), 0o644)
			}
			condenseMu.Lock()
			q := &st.Tree.Pages[i]
			q.Missing, q.Error = showMissing(missing), ""
			if err != nil {
				q.Error = kbfiles.ShortErr(err)
			}
			st.Done++
			snap := job.snapshot()
			condenseMu.Unlock()
			_ = saveConfluence(root, snap)
			h.confluenceProgress(job, "wrote "+p.Title)
		}(i)
	}
	wg.Wait()
	if ctx.Err() != nil {
		fail("stopped: the rest of the pages are not written")
	}
	// pages no longer in the tree go; the master index is written again
	condenseMu.Lock()
	final := append([]kbpages.Page(nil), st.Tree.Pages...)
	condenseMu.Unlock()
	keep := map[string]bool{kbpages.FileName(kbpages.IndexID): true}
	for _, p := range final {
		keep[kbpages.FileName(p.ID)] = true
	}
	if ents, err := os.ReadDir(filepath.Join(dir, "pages")); err == nil {
		for _, e := range ents {
			if !keep[e.Name()] {
				_ = os.Remove(filepath.Join(dir, "pages", e.Name()))
			}
		}
	}
	tree.Pages = final
	_ = os.WriteFile(filepath.Join(dir, "pages", kbpages.FileName(kbpages.IndexID)), []byte(tree.MasterIndex()), 0o644)
}

// pageStamp: what a page is written from (its place in the tree and its
// sources' text), to write it again only when that changed
func pageStamp(t kbpages.Tree, p kbpages.Page, byKey map[string]kbSection) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00", condenseFormat, p.Title, p.Kind, p.Type, p.Parent, p.Domain, p.Purpose, strings.Join(p.Implements, ","))
	for _, c := range t.Children(p.ID) {
		b.WriteString(c.Title + "\x00")
	}
	for _, k := range p.Sources {
		b.WriteString(byKey[k].Text + "\x00")
	}
	return stampOf(b.String())
}

// pageChunks: a page's sources, in parts of about confluenceChunk
// characters (one AI call each)
func pageChunks(p kbpages.Page, byKey map[string]kbSection) []string {
	var out []string
	var b strings.Builder
	for _, k := range p.Sources {
		s, ok := byKey[k]
		if !ok {
			continue
		}
		part := fmt.Sprintf("=== FROM %s › %s (%s %s)\n%s\n\n", s.Doc, s.Path, s.Class.Kind, s.Class.Type, s.Text)
		if b.Len() > 0 && b.Len()+len(part) > confluenceChunk {
			out = append(out, b.String())
			b.Reset()
		}
		b.WriteString(part)
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out // none: a page with only pages under it
}

// pageFacts: the text of a page's sources, what its sections must keep
func pageFacts(p kbpages.Page, byKey map[string]kbSection) string {
	var b strings.Builder
	for _, k := range p.Sources {
		b.WriteString(byKey[k].Text + "\n\n")
	}
	return b.String()
}

const confluencePlanPrompt0 = `Arrange the sections of the knowledge base "%s" into pages for Confluence, following the knowledge skill below.

%s

---

The page tree:
%s- Every section below goes on exactly one page: the one a reader would look on. A capability's overview, scope, key terms and the rules for the whole capability go on the capability page; a system's overview on the system page.
- Make a page only for what the sections say something about. Page ids: lower case words joined by hyphens, unique. Titles: the names the business or the engineers use.
- purpose: one line saying what the page is about. keywords: 3 to 8 key terms and the other words people ask with.

Reply with JSON only, no other text:
{"pages":[{"id":"refunds","title":"Refunds","kind":"business","type":"capability","parent":"","domain":"Payments","purpose":"…","keywords":["refund","money back"],"implements":[],"sections":["S1","S4"]}]}

SECTIONS (id | kind and type | where it is from | summary or start | keywords):
%s`

func confluencePlanPrompt(kb KnowledgeBase, kinds []string, secs []kbSection) string {
	var tree strings.Builder
	if slices.Contains(kinds, kbskill.Business) {
		tree.WriteString(`- Business: a page per capability (type "capability", parent "", with its domain); under it (parent: the capability's id) a page per sub-capability or business entity (type "sub-capability" or "entity") that has rules or details of its own. Rules are sections of those pages, never pages.` + "\n")
	}
	if slices.Contains(kinds, kbskill.Technical) {
		tree.WriteString(`- Technical: a page per system (type "system", parent ""; its domain is the system's name); under it a page per component (type "component"). A technical page's "implements" lists the ids of the business capabilities it implements, when the sections say so.` + "\n")
	}
	var cat strings.Builder
	for i, s := range secs {
		sum := s.Class.Summary
		if sum == "" {
			sum = textutil.Clip(strings.Join(strings.Fields(s.Text), " "), 120)
		}
		fmt.Fprintf(&cat, "S%d | %s %s | %s › %s | %s | %s\n", i+1, s.Class.Kind, s.Class.Type, s.Doc, s.Path, sum, strings.Join(s.Class.Keywords, ", "))
	}
	return fmt.Sprintf(confluencePlanPrompt0, kb.Name, kbskill.Prompt(kinds...), tree.String(), cat.String())
}

// planPage is one page of the AI's plan.
type planPage struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Kind       string   `json:"kind"`
	Type       string   `json:"type"`
	Parent     string   `json:"parent"`
	Domain     string   `json:"domain"`
	Purpose    string   `json:"purpose"`
	Keywords   []string `json:"keywords"`
	Implements []string `json:"implements"`
	Sections   []string `json:"sections"`
}

// parsePagePlan reads the AI's plan and makes it a sound tree: unique
// ids, two levels per kind with the skill's types, every section on one
// page (those it left out on an "Other …" page), no empty pages.
func parsePagePlan(out string, secs []kbSection, kinds []string) ([]kbpages.Page, int, error) {
	out = cleanCondensed(out)
	i, j := strings.Index(out, "{"), strings.LastIndex(out, "}")
	if i < 0 || j < i {
		return nil, 0, errors.New("the AI gave no plan")
	}
	var plan struct {
		Pages []planPage `json:"pages"`
	}
	if err := json.Unmarshal([]byte(out[i:j+1]), &plan); err != nil {
		return nil, 0, fmt.Errorf("the AI's plan is not JSON: %v", err)
	}
	ids := map[string]bool{}
	rename := map[string]string{} // the plan's id → the page's
	var pages []kbpages.Page
	for _, pp := range plan.Pages {
		id := kbpages.Slug(textutil.FirstNonEmpty(pp.ID, pp.Title))
		if id == "" || id == kbpages.IndexID {
			id = "page"
		}
		for n, base := 2, id; ids[id]; n++ {
			id = fmt.Sprintf("%s-%d", base, n)
		}
		ids[id] = true
		if _, seen := rename[pp.ID]; !seen {
			rename[pp.ID] = id
		}
		kind := pp.Kind
		if !kbskill.ValidKind(kind) {
			kind = textutil.FirstNonEmpty(kbskill.KindOfType(pp.Type), kbskill.Business)
		}
		if !slices.Contains(kinds, kind) {
			continue
		}
		pages = append(pages, kbpages.Page{ID: id, Title: textutil.FirstNonEmpty(strings.TrimSpace(pp.Title), id), Kind: kind, Type: pp.Type, Parent: pp.Parent,
			Domain: strings.TrimSpace(pp.Domain), Purpose: strings.TrimSpace(pp.Purpose), Keywords: pp.Keywords, Implements: pp.Implements, Sources: pp.Sections})
	}
	byID := map[string]*kbpages.Page{}
	for k := range pages {
		byID[pages[k].ID] = &pages[k]
	}
	// parents: of the same kind, two levels at most; types by level
	for k := range pages {
		p := &pages[k]
		p.Parent = rename[p.Parent]
		if par := byID[p.Parent]; par == nil || par.Kind != p.Kind || par.ID == p.ID {
			p.Parent = ""
		}
	}
	for k := range pages {
		p := &pages[k]
		for n := 0; p.Parent != "" && byID[p.Parent].Parent != "" && n < 10; n++ {
			p.Parent = byID[p.Parent].Parent // a grandchild goes under the top page
		}
		top, child := "capability", []string{"sub-capability", "entity"}
		if p.Kind == kbskill.Technical {
			top, child = "system", []string{"component"}
		}
		if p.Parent == "" {
			p.Type = top
		} else if !slices.Contains(child, p.Type) {
			p.Type = child[0]
		}
		if p.Kind == kbskill.Technical && p.Domain == "" {
			if par := byID[p.Parent]; par != nil {
				p.Domain = par.Title
			} else {
				p.Domain = p.Title
			}
		}
		if p.Kind == kbskill.Business && p.Domain == "" && byID[p.Parent] != nil {
			p.Domain = byID[p.Parent].Domain
		}
	}
	// implements: business pages that exist
	for k := range pages {
		var imp []string
		for _, b := range pages[k].Implements {
			if q := byID[rename[b]]; q != nil && q.Kind == kbskill.Business && !slices.Contains(imp, q.ID) {
				imp = append(imp, q.ID)
			}
		}
		pages[k].Implements = imp
	}
	// sections: each on one page
	placed := map[string]bool{}
	for k := range pages {
		var src []string
		for _, s := range pages[k].Sources {
			var n int
			if _, err := fmt.Sscanf(strings.TrimSpace(s), "S%d", &n); err != nil || n < 1 || n > len(secs) {
				continue
			}
			key := secs[n-1].Key
			if placed[key] || secs[n-1].Class.Kind != pages[k].Kind && len(kinds) == 1 {
				continue
			}
			placed[key] = true
			src = append(src, key)
		}
		pages[k].Sources = src
	}
	unplaced := 0
	for _, kind := range kinds {
		var left []string
		for _, s := range secs {
			if s.Class.Kind == kind && !placed[s.Key] {
				left = append(left, s.Key)
			}
		}
		if len(left) == 0 {
			continue
		}
		unplaced += len(left)
		title, typ := "Other business knowledge", "capability"
		if kind == kbskill.Technical {
			title, typ = "Other technical knowledge", "system"
		}
		id := "other-" + kind
		for n := 2; byID[id] != nil; n++ {
			id = fmt.Sprintf("other-%s-%d", kind, n)
		}
		pages = append(pages, kbpages.Page{ID: id, Title: title, Kind: kind, Type: typ, Purpose: "Sections that fit no other page.", Sources: left})
		byID = map[string]*kbpages.Page{}
		for k := range pages {
			byID[pages[k].ID] = &pages[k]
		}
	}
	// no page without sections or pages under it
	var out2 []kbpages.Page
	for _, p := range pages {
		has := len(p.Sources) > 0
		for _, q := range pages {
			has = has || q.Parent == p.ID && len(q.Sources) > 0
		}
		if has {
			out2 = append(out2, p)
		}
	}
	if len(out2) == 0 {
		return nil, 0, errors.New("the AI's plan has no pages")
	}
	return out2, unplaced, nil
}

const confluencePagePrompt = `Write the page "%s" of the knowledge base "%s" for Confluence, following the knowledge skill below.

%s

---

The page: %s
%s
Rules:
- Write its sections from the source sections below, in the order the skill gives for a %s page. Business rules in the skill's rule format.
- Keep every fact: each number, amount, percentage, date, limit, name, ID, code, command, SQL, path and URL, every condition and every exception, written exactly as in the sources. Remove only repetition and filler. Add nothing that is not in them.
- Put each section's marker on the line right after its heading.
- Do not write a title, page properties, an "On this page" index or a list of the pages under it: the app adds them.
- Reply with the Markdown only: no preamble, no notes.

SOURCE SECTIONS%s:
<<<
%s
>>>`

// writePage writes one page's sections from its sources (in parts when
// long), checks them against the sources and asks once for what they left
// out.
func (h *Hub) writePage(ctx context.Context, ai aiFunc, kb KnowledgeBase, t kbpages.Tree, p kbpages.Page, byKey map[string]kbSection) (string, []string, store.Usage, error) {
	var total store.Usage
	about := fmt.Sprintf("%s, a %s %s page", p.Title, kbskill.KindLabel(p.Kind), strings.ReplaceAll(p.Type, "-", " "))
	if par, ok := t.Page(p.Parent); ok {
		about += fmt.Sprintf(` under "%s"`, par.Title)
	}
	var more strings.Builder
	if p.Domain != "" {
		fmt.Fprintf(&more, "Domain or system: %s\n", p.Domain)
	}
	if p.Purpose != "" {
		fmt.Fprintf(&more, "Purpose: %s\n", p.Purpose)
	}
	if cs := t.Children(p.ID); len(cs) > 0 {
		var names []string
		for _, c := range cs {
			names = append(names, c.Title)
		}
		fmt.Fprintf(&more, "Pages under it (their own rules and details are there): %s\n", strings.Join(names, ", "))
	}
	chunks := pageChunks(p, byKey)
	if len(chunks) == 0 { // only pages under it: its purpose, no AI call
		if p.Purpose == "" {
			return "", nil, total, nil
		}
		typ := "capability"
		if p.Kind == kbskill.Technical {
			typ = "system"
		}
		return "## Purpose\n" + kbskill.Marker(kbskill.Class{Kind: p.Kind, Type: typ, Summary: p.Purpose}) + "\n" + p.Purpose, nil, total, nil
	}
	var parts []string
	for n, chunk := range chunks {
		if ctx.Err() != nil {
			return "", nil, total, ctx.Err()
		}
		which, ask := "", "Write the Confluence page "+p.Title
		if len(chunks) > 1 {
			which = fmt.Sprintf(" (part %d of %d: write the sections for these; the other parts are written apart and merged)", n+1, len(chunks))
			ask = fmt.Sprintf("Write the Confluence page %s, part %d of %d", p.Title, n+1, len(chunks))
		}
		md, u, err := ai.call(fmt.Sprintf(confluencePagePrompt, p.Title, kb.Name, kbskill.Prompt(p.Kind), about, more.String(), p.Type, which, chunk), ask)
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
	src := pageFacts(p, byKey)
	if missing := condenseMissing(src, md); len(missing) > 0 {
		items := []putBackItem{{src: condenseSource{name: p.ID, title: p.Title, text: src}, md: md, missing: missing}}
		h.putBack(ctx, ai, items, &total)
		md = items[0].md
	}
	return md, condenseMissing(src, md), total, nil
}

// ConfluencePage reads one prepared page (or the master index, "index").
func (h *Hub) ConfluencePage(id, page string) (ConfluencePageDoc, error) {
	root, err := h.need()
	if err != nil {
		return ConfluencePageDoc{}, err
	}
	st, _ := h.ConfluenceStatus(id)
	t := st.Tree
	if t.Name == "" {
		t.Name = id
	}
	titles := map[string]string{kbpages.FileName(kbpages.IndexID): t.IndexTitle()}
	for _, p := range t.Pages {
		titles[kbpages.FileName(p.ID)] = p.Title
	}
	var doc ConfluencePageDoc
	if page == kbpages.IndexID {
		doc.Page = kbpages.Page{ID: kbpages.IndexID, Title: t.IndexTitle()}
		doc.Markdown = t.MasterIndex()
	} else {
		p, ok := t.Page(page)
		if !ok {
			return doc, fmt.Errorf("no page %q", page)
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p.File)))
		if err != nil {
			return doc, errors.New("this page is not written yet")
		}
		doc.Page, doc.Markdown = p, string(b)
	}
	doc.Storage = kbpages.Storage(doc.Markdown, titles)
	return doc, nil
}

// ConfluenceZipName is the zip's suggested file name.
func (h *Hub) ConfluenceZipName(id string) string {
	name := id
	if root, err := h.need(); err == nil {
		if i := slicesIndex(h.loadKBs(root), id); i >= 0 {
			name = h.loadKBs(root)[i].Name
		}
	}
	return textutil.FirstNonEmpty(kbpages.Slug(name), "knowledge") + "-confluence.zip"
}

// ExportConfluence writes the prepared pages as a zip at path: Markdown,
// storage format, the manifest, the publish script and a README.
func (h *Hub) ExportConfluence(id, path string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	st, err := h.ConfluenceStatus(id)
	if err != nil {
		return "", err
	}
	if st.Running {
		return "", errors.New("the pages are still being prepared")
	}
	pages := map[string]string{}
	for _, p := range st.Tree.Pages {
		if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p.File))); err == nil {
			pages[p.ID] = string(b)
		}
	}
	if len(pages) == 0 {
		return "", errors.New("no pages are prepared yet")
	}
	var b bytes.Buffer
	if err := kbpages.WriteZip(&b, strings.TrimSuffix(filepath.Base(path), ".zip"), st.Tree.Files(pages)); err != nil {
		return "", err
	}
	if err := fsutil.WriteFileAtomic(path, b.Bytes(), 0o644); err != nil {
		return "", err
	}
	// where it went, to show it again later (a toast is gone once you
	// leave the screen)
	condenseMu.Lock()
	if confluenceJobs[root+"\x00"+id] == nil {
		kept := loadConfluence(root, id)
		kept.Exported, kept.ExportedAt = path, time.Now()
		if err := saveConfluence(root, kept); err != nil {
			slog.Warn("keeping where the Confluence zip went", "kb", id, "err", err)
		}
	}
	condenseMu.Unlock()
	return path, nil
}
