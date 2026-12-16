package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"workflowstudio/internal/chat"
)

// Viewing a knowledge base (the Knowledge screen's View): what its index
// holds, one document as indexed, and what a search finds in it, the way
// search_knowledge finds it.

// KBDoc is one indexed document: a text's passages, or a table's columns
// and its first rows.
type KBDoc struct {
	chat.Entry
	Passages []chat.Passage `json:"passages,omitempty"`
	Head     []string       `json:"head,omitempty"`
	Rows     [][]string     `json:"rowsShown,omitempty"`
	More     bool           `json:"more,omitempty"`
	File     string         `json:"file,omitempty"` // the project file it came from, when it still is one
}

const kbViewRows = 200

// openKB opens a knowledge base's index, read only by use
func (h *Hub) openKB(id string) (*chat.Index, string, error) {
	root, err := h.need()
	if err != nil {
		return nil, "", err
	}
	i := slicesIndex(h.loadKBs(root), id)
	if i < 0 {
		return nil, "", fmt.Errorf("no knowledge base %q", id)
	}
	dir := h.kbIndexDir(root, id)
	if _, err := os.Stat(filepath.Join(dir, chat.IndexFile)); err != nil {
		return nil, "", errors.New("it is not indexed yet: index it first")
	}
	x, err := chat.OpenIndexAt(dir)
	return x, root, err
}

// KnowledgeDocuments lists what a knowledge base's index holds.
func (h *Hub) KnowledgeDocuments(id string) ([]chat.Entry, error) {
	x, _, err := h.openKB(id)
	if err != nil {
		return nil, err
	}
	defer x.Close()
	l, err := x.Catalog()
	if l == nil {
		l = []chat.Entry{}
	}
	return l, err
}

// KnowledgeDocument is one document as indexed.
func (h *Hub) KnowledgeDocument(id, name string) (KBDoc, error) {
	x, root, err := h.openKB(id)
	if err != nil {
		return KBDoc{}, err
	}
	defer x.Close()
	all, err := x.Catalog()
	if err != nil {
		return KBDoc{}, err
	}
	var d KBDoc
	for _, e := range all {
		if e.Name == name {
			d.Entry = e
		}
	}
	if d.Name == "" {
		return d, fmt.Errorf("%s is not in this knowledge base", name)
	}
	if rel, err := kbRel(root, name); err == nil {
		if fi, err := os.Stat(filepath.Join(root, rel)); err == nil && !fi.IsDir() {
			d.File = filepath.ToSlash(rel)
		}
	}
	if d.Kind == "table" {
		d.Head, d.Rows, d.More, err = x.Query(context.Background(), `SELECT * FROM "`+strings.ReplaceAll(d.Table, `"`, `""`)+`"`, kbViewRows)
		return d, err
	}
	d.Passages, err = x.Passages(name)
	return d, err
}

// KBHit is a passage a search found, and which version it is from:
// "original", "condensed", or "original" for a part whose condensed
// version was rejected
type KBHit struct {
	chat.Passage
	Version string `json:"version"`
}

// SearchKnowledgeBase is what a search finds in one knowledge base: what
// the AI would find, so in what its search reads (the originals, the
// condensed versions or both, best first); kind keeps it to business or
// technical sections ("" for both).
func (h *Hub) SearchKnowledgeBase(id, q, kind string) ([]KBHit, error) {
	x, root, err := h.openKB(id)
	if err != nil {
		return nil, err
	}
	x.Close()
	kb := h.loadKBs(root)[slicesIndex(h.loadKBs(root), id)]
	cond := filepath.Join(condenseDir(root, id), "index")
	out := []KBHit{}
	for _, dir := range h.kbSearchDirs(root, kb) {
		y, err := chat.OpenIndexAt(dir)
		if err != nil {
			return out, err
		}
		ps, err := y.SearchKind(q, 20, kind, "")
		y.Close()
		if err != nil {
			return out, err
		}
		for _, p := range ps {
			v := "original"
			if dir == cond && !strings.HasSuffix(p.Title, " (original)") {
				v = "condensed"
			}
			p.Title = strings.TrimSuffix(strings.TrimSuffix(p.Title, " (condensed)"), " (original)")
			out = append(out, KBHit{Passage: p, Version: v})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score < out[j].Score })
	if len(out) > 20 {
		out = out[:20]
	}
	return out, nil
}
