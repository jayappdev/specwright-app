package builtin

// search_knowledge: the project's knowledge bases (made on the Knowledge
// screen; core knowledge.go indexes them): full-text search over their
// documents, and read-only SQL over their tables.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"codegen/internal/chat"
)

// KnowledgeInfo is a knowledge base the app gives search_knowledge: its
// id, name, what it holds, and the folder of its index.
type KnowledgeInfo struct {
	ID, Name, Desc, Dir string
	// Search: the indexes a search reads (the originals, their condensed
	// versions, or both); none: Dir
	Search []string
}

func (k KnowledgeInfo) searchDirs() []string {
	if len(k.Search) > 0 {
		return k.Search
	}
	return []string{k.Dir}
}

const kbPassageMax = 1500

func searchKnowledge(ctx context.Context, b *Box, a args) (string, error) {
	var all []KnowledgeInfo
	if b.knowledge != nil {
		all = b.knowledge()
	}
	if len(all) == 0 {
		return "This project has no knowledge bases yet (they are made on the Knowledge screen).", nil
	}
	// which: kb (one, or several separated by commas) and kbs; none: all
	var picks []string
	for _, p := range append(strings.Split(a.str("kb"), ","), a.strs("kbs")...) {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			picks = append(picks, p)
		}
	}
	var kbs []KnowledgeInfo
	for _, k := range all {
		if len(picks) == 0 || slices.Contains(picks, strings.ToLower(k.ID)) || slices.Contains(picks, strings.ToLower(k.Name)) {
			kbs = append(kbs, k)
		}
	}
	for _, p := range picks {
		found := false
		for _, k := range kbs {
			found = found || strings.ToLower(k.ID) == p || strings.ToLower(k.Name) == p
		}
		if !found {
			return "", fmt.Errorf("no knowledge base %q; call search_knowledge with no arguments to list them", p)
		}
	}
	open := func(k KnowledgeInfo) (*chat.Index, error) { return chat.OpenIndexAt(k.Dir) }
	q, sqlq := strings.TrimSpace(a.str("query")), strings.TrimSpace(a.str("sql"))
	switch {
	case sqlq != "":
		if len(kbs) != 1 {
			return "", errors.New(`name one knowledge base ("kb") to run SQL on`)
		}
		x, err := open(kbs[0])
		if err != nil {
			return "", err
		}
		defer x.Close()
		cols, rows, more, err := x.Query(ctx, sqlq, a.num("max_rows", 200, 1, 1000))
		if err != nil {
			return "", err
		}
		list := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			m := map[string]any{}
			for i, c := range cols {
				m[c] = cell(r[i])
			}
			list = append(list, m)
		}
		out, _ := json.MarshalIndent(map[string]any{"columns": cols, "rows": list, "count": len(rows), "more": more}, "", "  ")
		return string(out), nil
	case q == "":
		var o strings.Builder
		o.WriteString("Knowledge bases (search them with query; tables with sql and kb):\n")
		for _, k := range kbs {
			fmt.Fprintf(&o, "- %s (kb %q)", k.Name, k.ID)
			if k.Desc != "" {
				fmt.Fprintf(&o, ": %s", k.Desc)
			}
			if x, err := open(k); err == nil {
				if cat, err := x.Catalog(); err == nil {
					docs, tables := 0, []string{}
					for _, e := range cat {
						docs++
						if e.Kind == "table" {
							var cs []string
							for _, c := range e.Columns {
								cs = append(cs, c.Name)
							}
							tables = append(tables, fmt.Sprintf("%s(%s)", e.Table, strings.Join(cs, ", ")))
						}
					}
					fmt.Fprintf(&o, " — %d documents", docs)
					if len(tables) > 0 {
						fmt.Fprintf(&o, "; tables: %s", strings.Join(tables, "; "))
					}
				}
				x.Close()
			}
			o.WriteString("\n")
		}
		return o.String(), nil
	}
	// the best passages of all of them together, best first (each
	// knowledge base gives its k best; their BM25 scores are compared)
	k := a.num("max_results", 6, 1, 15)
	type hit struct {
		kb  KnowledgeInfo
		dir string // the index it is in: the originals or the condensed versions
		p   chat.Passage
	}
	var hits []hit
	for _, kb := range kbs {
		for _, dir := range kb.searchDirs() {
			x, err := chat.OpenIndexAt(dir)
			if err != nil {
				continue
			}
			ps, _ := x.Search(q, k)
			x.Close()
			for _, p := range ps {
				hits = append(hits, hit{kb, dir, p})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].p.Score < hits[j].p.Score })
	// around: each passage with the ones before and after it in its
	// document, so an answer is not cut off mid-thought (each shown once)
	around := a.num("around", 0, 0, 2)
	opened := map[string]*chat.Index{}
	defer func() {
		for _, x := range opened {
			x.Close()
		}
	}()
	shown := map[string]bool{}
	key := func(dir string, p chat.Passage) string { return dir + "\x00" + strconv.FormatInt(p.Seq, 10) }
	clip := func(t string) string {
		if t = strings.TrimSpace(t); len(t) > kbPassageMax {
			return t[:kbPassageMax] + "…"
		}
		return t
	}
	var out strings.Builder
	n := 0
	for _, h := range hits {
		if n == k {
			break
		}
		if shown[key(h.dir, h.p)] { // already shown around an earlier one
			continue
		}
		where := h.p.Title
		if h.p.Heading != "" {
			where += " › " + h.p.Heading
		}
		var before, after []chat.Passage
		if around > 0 {
			x := opened[h.dir]
			if x == nil {
				if x, _ = chat.OpenIndexAt(h.dir); x != nil {
					opened[h.dir] = x
				}
			}
			if x != nil {
				before, after, _ = x.Around(h.p, around)
			}
		}
		var parts []string
		for _, p := range before {
			if !shown[key(h.dir, p)] {
				shown[key(h.dir, p)] = true
				parts = append(parts, clip(p.Text))
			}
		}
		shown[key(h.dir, h.p)] = true
		parts = append(parts, clip(h.p.Text))
		for _, p := range after {
			if !shown[key(h.dir, p)] {
				shown[key(h.dir, p)] = true
				parts = append(parts, clip(p.Text))
			}
		}
		fmt.Fprintf(&out, "## %s — %s\n%s\n\n", h.kb.Name, where, strings.Join(parts, "\n\n"))
		n++
	}
	if n == 0 {
		return "Nothing in the knowledge bases matches. Search again with other words before concluding they do not say: synonyms, related terms, the names and abbreviations the documents may use (e.g. \"return refund exchange send back\"). Or list them (no arguments) to see what each holds.", nil
	}
	return strings.TrimSpace(out.String()), nil
}

// SaveKnowledgeArgs is one save_knowledge call.
type SaveKnowledgeArgs struct {
	KB      string   // an existing knowledge base's id or name, or a new one's name
	Desc    string   // a new knowledge base: what it holds
	Title   string   // the notes' title
	Content string   // Markdown notes to save
	Paths   []string // project files or folders to add as sources
}

func saveKnowledge(ctx context.Context, b *Box, a args) (string, error) {
	if b.saveKnowledge == nil {
		return "", errors.New("saving to a knowledge base is not available here")
	}
	return b.saveKnowledge(ctx, SaveKnowledgeArgs{KB: a.str("kb"), Desc: a.str("description"), Title: a.str("title"), Content: a.str("content"), Paths: a.strs("paths")})
}
