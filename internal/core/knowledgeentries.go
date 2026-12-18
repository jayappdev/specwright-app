package core

// Knowledge entries: knowledge the AI writes from a conversation (Flows ›
// Start › Save as knowledge, and save_knowledge in Ask AI, Chats and flow
// steps) is saved only as entries that follow the knowledge skill's
// templates (kbskill entrytypes.go). Each entry is checked; any that fail a
// blocking check stop the save, and the AI is told what to fix with only the
// failing types' templates, as the template packs prescribe. A saved entry
// is a page of its own under the knowledge notes folder, named by its
// permanent id.

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/textutil"
)

// KnowledgeEntries is one save of entries into a knowledge base.
type KnowledgeEntries struct {
	KB   string `json:"kb"`             // an existing knowledge base's id or name; "" makes a new one
	Name string `json:"name,omitempty"` // a new knowledge base's name
	Desc string `json:"desc,omitempty"` // and what it holds
	// Files: the entries saved before from the same conversation, which
	// this save replaces
	Files []string `json:"files,omitempty"`
	// Source: written in each entry's source when it names none (the
	// conversation's first question, say)
	Source   string `json:"source,omitempty"`
	Markdown string `json:"markdown"`
}

// SavedEntries is what a save made.
type SavedEntries struct {
	KB       KnowledgeBase     `json:"kb"`
	Files    []string          `json:"files"`
	IDs      []string          `json:"ids"`
	Problems []kbskill.Problem `json:"problems,omitempty"` // the warnings left, for a person to look at
}

// entryIDFile keeps the last id given, so an id is never given twice even
// after its entry is gone.
const entryIDFile = kbDir + "/entry-ids"

var entryIDMu sync.Mutex

// savedEntry is an entry already in the notes folder.
type savedEntry struct {
	File  string
	Entry kbskill.Entry
}

// savedEntries reads the entries in the notes folder, by id.
func savedEntries(root string) map[string]savedEntry {
	out := map[string]savedEntry{}
	des, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(kbNotesDir)))
	for _, d := range des {
		if d.IsDir() || path.Ext(d.Name()) != ".md" {
			continue
		}
		rel := kbNotesDir + "/" + d.Name()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		es, stray, err := kbskill.ParseEntries(string(b))
		if err != nil || stray != "" || len(es) != 1 {
			continue
		}
		if id := strings.TrimSpace(es[0].Fields["id"]); id != "" {
			out[id] = savedEntry{File: rel, Entry: es[0]}
		}
	}
	return out
}

// entryContext: the ids links may name, and the knowledge base's tags so
// far.
func (h *Hub) entryContext(root, kbRef string) (map[string]bool, []string) {
	saved := savedEntries(root)
	known := map[string]bool{}
	for id := range saved {
		known[id] = true
	}
	var tags []string
	if kbRef == "" {
		return known, nil
	}
	for _, kb := range h.loadKBs(root) {
		if !strings.EqualFold(kb.ID, kbRef) && !strings.EqualFold(kb.Name, kbRef) {
			continue
		}
		in := map[string]bool{}
		for _, s := range kb.Sources {
			in[path.Clean(filepath.ToSlash(s.Value))] = true
		}
		for _, se := range saved {
			if in[se.File] {
				for _, t := range se.Entry.List("tags") {
					if !slices.Contains(tags, t) {
						tags = append(tags, t)
					}
				}
			}
		}
		slices.Sort(tags)
	}
	return known, tags
}

// prepareEntries reads, repairs and checks entries.
func (h *Hub) prepareEntries(root string, n KnowledgeEntries, byPerson bool) ([]kbskill.Entry, []kbskill.Problem, error) {
	es, stray, err := kbskill.ParseEntries(n.Markdown)
	if err != nil {
		return nil, nil, err
	}
	known, tags := h.entryContext(root, n.KB)
	o := kbskill.CheckOptions{ByPerson: byPerson, Known: known, Tags: tags, Today: kbskill.Today(),
		Source: textutil.FirstNonEmpty(strings.TrimSpace(n.Source), "Conversation of "+kbskill.Today())}
	es = kbskill.Repair(es, o)
	return es, kbskill.Check(es, stray, o), nil
}

// CheckKnowledgeEntries runs the checks without saving (the Review step of
// Save as knowledge shows them as the person edits).
func (h *Hub) CheckKnowledgeEntries(n KnowledgeEntries) ([]kbskill.Problem, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	_, ps, err := h.prepareEntries(root, n, true)
	if err != nil {
		return []kbskill.Problem{{Check: "B1", Block: true, Text: err.Error()}}, nil
	}
	return ps, nil
}

// ErrEntries is a save the checks stopped; its text says what to fix.
type ErrEntries struct {
	Problems []kbskill.Problem
	Message  string
}

func (e *ErrEntries) Error() string { return e.Message }

// SaveKnowledgeEntries checks the entries, gives them their ids, writes
// each as a page, adds them to the knowledge base (made when new) and
// indexes it. byPerson: a person reviewed them (Save as knowledge) rather
// than the AI saving on its own (save_knowledge).
func (h *Hub) SaveKnowledgeEntries(n KnowledgeEntries, byPerson bool) (SavedEntries, error) {
	root, err := h.need()
	if err != nil {
		return SavedEntries{}, err
	}
	if strings.TrimSpace(n.Markdown) == "" {
		return SavedEntries{}, errors.New("there are no entries to save")
	}
	var kb KnowledgeBase
	found := false
	if ref := strings.TrimSpace(n.KB); ref != "" {
		for _, k := range h.loadKBs(root) {
			if strings.EqualFold(k.ID, ref) || strings.EqualFold(k.Name, ref) {
				kb, found = k, true
				break
			}
		}
		if !found && n.Name == "" {
			n.Name = ref
		}
	}
	if !found {
		kb = KnowledgeBase{Name: strings.TrimSpace(n.Name), Desc: strings.TrimSpace(n.Desc)}
		if kb.Name == "" {
			return SavedEntries{}, errors.New("name the knowledge base")
		}
		n.KB = ""
	} else {
		n.KB = kb.ID
	}
	es, ps, err := h.prepareEntries(root, n, byPerson)
	if err != nil {
		return SavedEntries{}, err
	}
	if kbskill.Blocking(ps) {
		return SavedEntries{}, &ErrEntries{Problems: ps, Message: kbskill.FixMessage(es, ps)}
	}

	entryIDMu.Lock()
	defer entryIDMu.Unlock()
	saved := savedEntries(root)
	// the earlier save's entries: their ids go to the entries with the same
	// title; the rest are removed
	var before []savedEntry
	for _, f := range n.Files {
		f = path.Clean(filepath.ToSlash(strings.TrimSpace(f)))
		for _, se := range saved {
			if se.File == f {
				before = append(before, se)
			}
		}
	}
	assigned := map[string]string{} // temporary id -> permanent
	next := nextEntryID(root, saved)
	ids := make([]string, len(es))
	for i, e := range es {
		id := strings.TrimSpace(e.Fields["id"])
		if _, ok := saved[id]; ok && strings.HasPrefix(id, "kb-") {
			ids[i] = id // an entry already saved, written again
		} else if j := slices.IndexFunc(before, func(se savedEntry) bool { return strings.EqualFold(se.Entry.Title(), e.Title()) }); j >= 0 {
			ids[i] = strings.TrimSpace(before[j].Entry.Fields["id"])
			before = slices.Delete(before, j, j+1)
		} else {
			ids[i] = fmt.Sprintf("kb-%04d", next)
			next++
		}
		assigned[id] = ids[i]
	}
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(kbNotesDir)), 0o755); err != nil {
		return SavedEntries{}, err
	}
	if err := fsutil.WriteFileAtomic(filepath.Join(root, filepath.FromSlash(entryIDFile)), []byte(strconv.Itoa(next-1)+"\n"), 0o644); err != nil {
		return SavedEntries{}, err
	}
	out := SavedEntries{IDs: ids}
	inKB := func(rel string) int {
		return slices.IndexFunc(kb.Sources, func(s KBSource) bool {
			return s.Kind == "file" && path.Clean(filepath.ToSlash(s.Value)) == rel
		})
	}
	for i := range es {
		e := &es[i]
		e.Set("id", ids[i])
		for _, k := range []string{"related", "depends_on", "supersedes", "broader", "narrower"} {
			if l := e.List(k); len(l) > 0 {
				for j, v := range l {
					if p, ok := assigned[v]; ok {
						l[j] = p
					}
				}
				e.SetList(k, l)
			}
		}
		rel := entryFile(ids[i], e.Title())
		if se, ok := saved[ids[i]]; ok && se.File != rel {
			_ = os.Remove(filepath.Join(root, filepath.FromSlash(se.File))) // renamed with its title
			if j := inKB(se.File); j >= 0 {
				kb.Sources = slices.Delete(kb.Sources, j, j+1)
			}
		}
		if err := fsutil.WriteFileAtomic(filepath.Join(root, filepath.FromSlash(rel)), []byte(kbskill.Render(*e)+"\n"), 0o644); err != nil {
			return out, err
		}
		if inKB(rel) < 0 {
			kb.Sources = append(kb.Sources, KBSource{Kind: "file", Value: rel})
		}
		out.Files = append(out.Files, rel)
	}
	for _, se := range before { // the earlier save's entries no longer there
		_ = os.Remove(filepath.Join(root, filepath.FromSlash(se.File)))
		if j := inKB(se.File); j >= 0 {
			kb.Sources = slices.Delete(kb.Sources, j, j+1)
		}
	}
	if kb.Desc == "" {
		kb.Desc = entrySummary(es[0])
	}
	if kb, err = h.SaveKnowledgeBase(kb); err != nil {
		return out, err
	}
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil {
		return out, err
	}
	out.KB = kb
	for _, p := range ps {
		if !p.Block {
			out.Problems = append(out.Problems, p)
		}
	}
	return out, nil
}

var reEntryNum = regexp.MustCompile(`^kb-(\d+)$`)

// nextEntryID: one past the last id given (kept in entryIDFile) or seen
func nextEntryID(root string, saved map[string]savedEntry) int {
	last := 0
	if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entryIDFile))); err == nil {
		last, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	for id := range saved {
		if m := reEntryNum.FindStringSubmatch(id); m != nil {
			if v, _ := strconv.Atoi(m[1]); v > last {
				last = v
			}
		}
	}
	return last + 1
}

// entryFile: <id>-<short-title>.md in the notes folder
func entryFile(id, title string) string {
	s := flow.Slug(title)
	if len(s) > 50 {
		s = strings.TrimRight(s[:50], "-")
	}
	if s == "" {
		return kbNotesDir + "/" + id + ".md"
	}
	return kbNotesDir + "/" + id + "-" + s + ".md"
}

// entrySummary: an entry's Summary as one line, for a new knowledge base's
// description
func entrySummary(e kbskill.Entry) string {
	in := false
	var b []string
	for _, l := range strings.Split(e.Body, "\n") {
		if strings.HasPrefix(l, "## ") {
			if in {
				break
			}
			in = strings.EqualFold(strings.TrimSpace(l[3:]), "Summary")
			continue
		}
		if in && strings.TrimSpace(l) != "" {
			b = append(b, strings.TrimSpace(l))
		}
	}
	return textutil.FirstNonEmpty(strings.Join(b, " "), e.Title())
}

// entriesCondense: Save as knowledge's request to the AI (%s: the
// conversation's name, %s: the entries skill)
const entriesCondense = `Turn this conversation into knowledge base entries that the AI and colleagues will search later. Follow the knowledge entries skill below exactly: plan the topics, choose each one's type, then write each entry with its type's template.

- The source is this conversation: write source: %s
- Today is %s.
- Use only what is in the conversation. Leave out greetings, dead ends, retries and the back-and-forth.
- Put every SQL query, command or API call that gave a result in the entry it belongs to (a reference, how-to, runbook or interface), in a fenced block with its language, with one line on what it returns. When an answer does not show the exact SQL or tool input that was run, read it in the run's results folder.
- Never include passwords, tokens, keys, or connection strings with credentials.
- Answer with the entries only, one after another: no preamble, no closing remarks.

THE KNOWLEDGE ENTRIES SKILL

%s`

// KnowledgeEntriesPrompt is the request that turns a conversation into
// entries.
func KnowledgeEntriesPrompt(source string) string {
	source = strings.Join(strings.Fields(source), " ")
	if r := []rune(source); len(r) > 80 {
		source = string(r[:79]) + "…"
	}
	source = textutil.FirstNonEmpty(source, "Conversation of "+kbskill.Today())
	return fmt.Sprintf(entriesCondense, source, kbskill.Today(), kbskill.EntriesGuide())
}
