package core

// Knowledge bases (docs/design/2026-12-04-tool-categories-and-knowledge.md):
// named sets of sources — project folders and files, web pages, the
// output of a connector tool (a Confluence or SharePoint export, a
// database query) — indexed so the AI can search them: documents become
// passages for full-text search, tables become SQL tables. Kept in
// .codegen/knowledge/ (knowledge.json, and <id>/index.db). The AI
// searches them with the search_knowledge built-in.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"codegen/internal/builtin"
	"codegen/internal/chat"
	"codegen/internal/flow"
)

// KnowledgeBase is a named, indexed set of sources.
type KnowledgeBase struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Desc    string     `json:"desc,omitempty"` // what it holds: the AI reads it to choose
	Sources []KBSource `json:"sources"`
	Indexed time.Time  `json:"indexed,omitzero"`
	Stats   KBStats    `json:"stats"`
}

// KBSource is one source: a project folder or file, a web page, or a
// project tool whose output is indexed (with its arguments).
type KBSource struct {
	Kind  string            `json:"kind"` // folder | file | url | tool
	Value string            `json:"value"`
	Args  map[string]string `json:"args,omitempty"` // tool: its arguments
}

// KBStats is what the last indexing found.
type KBStats struct {
	Documents int      `json:"documents"`
	Passages  int      `json:"passages"`
	Tables    int      `json:"tables"`
	Bytes     int      `json:"bytes"`
	Skipped   []string `json:"skipped,omitempty"` // and why
}

const (
	kbDir      = ".codegen/knowledge"
	kbMaxFile  = 2 << 20
	kbMaxBytes = 80 << 20
	kbMaxDocs  = 5000
)

// kbText: the files indexed from a folder (text, docs, data, code)
var kbText = map[string]bool{".md": true, ".markdown": true, ".txt": true, ".rst": true, ".adoc": true, ".html": true, ".htm": true,
	".json": true, ".jsonl": true, ".csv": true, ".tsv": true, ".yaml": true, ".yml": true, ".xml": true, ".sql": true,
	".java": true, ".go": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true, ".py": true, ".kt": true, ".cs": true,
	".rb": true, ".php": true, ".sh": true, ".properties": true, ".toml": true, ".ini": true, ".feature": true}

var kbSkipDirs = map[string]bool{".git": true, "node_modules": true, ".codegen": true, "target": true, "build": true, "dist": true, ".idea": true, ".venv": true, "vendor": true}

func (h *Hub) kbListPath(root string) string {
	return filepath.Join(root, filepath.FromSlash(kbDir), "knowledge.json")
}

func (h *Hub) kbIndexDir(root, id string) string {
	return filepath.Join(root, filepath.FromSlash(kbDir), id)
}

func (h *Hub) loadKBs(root string) []KnowledgeBase {
	var out []KnowledgeBase
	if b, err := os.ReadFile(h.kbListPath(root)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	if out == nil {
		out = []KnowledgeBase{}
	}
	return out
}

func (h *Hub) saveKBs(root string, list []KnowledgeBase) error {
	p := h.kbListPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(list, "", "  ")
	return os.WriteFile(p, b, 0o644)
}

// KnowledgeBases lists the project's knowledge bases.
func (h *Hub) KnowledgeBases() ([]KnowledgeBase, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	return h.loadKBs(root), nil
}

// SaveKnowledgeBase adds or changes one (its id comes from its name the
// first time). It is not indexed here: IndexKnowledgeBase does that.
func (h *Hub) SaveKnowledgeBase(kb KnowledgeBase) (KnowledgeBase, error) {
	root, err := h.need()
	if err != nil {
		return kb, err
	}
	kb.Name = strings.TrimSpace(kb.Name)
	if kb.Name == "" {
		return kb, errors.New("name the knowledge base")
	}
	kb.Desc = strings.TrimSpace(kb.Desc)
	var srcs []KBSource
	for _, s := range kb.Sources {
		s.Value = strings.TrimSpace(s.Value)
		if s.Value == "" {
			continue
		}
		switch s.Kind {
		case "folder", "file":
			if _, err := kbRel(root, s.Value); err != nil {
				return kb, fmt.Errorf("%s: %v", s.Value, err)
			}
		case "url":
			if !strings.HasPrefix(s.Value, "http://") && !strings.HasPrefix(s.Value, "https://") {
				return kb, fmt.Errorf("%s is not a web address", s.Value)
			}
		case "tool":
		default:
			return kb, fmt.Errorf("unknown source kind %q", s.Kind)
		}
		srcs = append(srcs, s)
	}
	if len(srcs) == 0 {
		return kb, errors.New("add at least one source: a folder, a file, a web page or a tool")
	}
	kb.Sources = srcs
	list := h.loadKBs(root)
	if kb.ID == "" {
		base := flow.Slug(kb.Name)
		if base == "" {
			base = "knowledge"
		}
		kb.ID = base
		for n := 2; slicesIndex(list, kb.ID) >= 0; n++ {
			kb.ID = fmt.Sprintf("%s-%d", base, n)
		}
		list = append(list, kb)
	} else if i := slicesIndex(list, kb.ID); i >= 0 {
		kb.Indexed, kb.Stats = list[i].Indexed, list[i].Stats
		list[i] = kb
	} else {
		return kb, fmt.Errorf("no knowledge base %q", kb.ID)
	}
	return kb, h.saveKBs(root, list)
}

func slicesIndex(list []KnowledgeBase, id string) int {
	for i, k := range list {
		if k.ID == id {
			return i
		}
	}
	return -1
}

// DeleteKnowledgeBase removes one and its index (to the trash).
func (h *Hub) DeleteKnowledgeBase(id string) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	list := h.loadKBs(root)
	i := slicesIndex(list, id)
	if i < 0 {
		return fmt.Errorf("no knowledge base %q", id)
	}
	if d := h.kbIndexDir(root, id); dirExists(d) {
		if err := h.toTrash(d); err != nil {
			return err
		}
	}
	return h.saveKBs(root, append(list[:i], list[i+1:]...))
}

// kbRel: a workspace-relative path inside the project (symlinks resolved)
func kbRel(root, p string) (string, error) {
	p = strings.TrimSpace(filepath.ToSlash(p))
	if p == "" || filepath.IsAbs(p) {
		return "", errors.New("give a path inside the project")
	}
	p = path.Clean(p)
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", errors.New("it is not inside the project")
	}
	abs := filepath.Join(root, filepath.FromSlash(p))
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		rr, _ := filepath.EvalSymlinks(root)
		if rel, err := filepath.Rel(rr, real); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", errors.New("it leads outside the project")
		}
	}
	return filepath.FromSlash(p), nil
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// IndexKnowledgeBase reads its sources again and rebuilds its index.
func (h *Hub) IndexKnowledgeBase(id string) (KnowledgeBase, error) {
	root, err := h.need()
	if err != nil {
		return KnowledgeBase{}, err
	}
	list := h.loadKBs(root)
	i := slicesIndex(list, id)
	if i < 0 {
		return KnowledgeBase{}, fmt.Errorf("no knowledge base %q", id)
	}
	kb := list[i]
	dir := h.kbIndexDir(root, id)
	tmp := dir + ".new"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return kb, err
	}
	x, err := chat.OpenIndexAt(tmp)
	if err != nil {
		return kb, err
	}
	st := KBStats{}
	add := func(name, title, content string) {
		if st.Documents >= kbMaxDocs || st.Bytes+len(content) > kbMaxBytes {
			st.Skipped = appendOnce(st.Skipped, "the rest: the knowledge base is full (5,000 documents or 80 MB)")
			return
		}
		e, err := x.Add(chat.Data{Name: name, Title: title}, content)
		if err != nil {
			st.Skipped = append(st.Skipped, name+": "+err.Error())
			return
		}
		st.Documents++
		st.Bytes += len(content)
		if e.Kind == "table" {
			st.Tables++
		}
		st.Passages += e.Passages
	}
	for _, s := range kb.Sources {
		h.kbRead(root, s, add, &st)
	}
	x.Close()
	_ = os.RemoveAll(dir)
	if err := os.Rename(tmp, dir); err != nil {
		return kb, err
	}
	kb.Indexed, kb.Stats = time.Now(), st
	list[i] = kb
	return kb, h.saveKBs(root, list)
}

// kbRead adds one source's documents.
func (h *Hub) kbRead(root string, s KBSource, add func(name, title, content string), st *KBStats) {
	switch s.Kind {
	case "folder", "file":
		rel, err := kbRel(root, s.Value)
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
			return
		}
		abs := filepath.Join(root, rel)
		fi, err := os.Stat(abs)
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": not found")
			return
		}
		one := func(p string) {
			info, err := os.Stat(p)
			if err != nil || info.Size() > kbMaxFile {
				r, _ := filepath.Rel(root, p)
				st.Skipped = append(st.Skipped, filepath.ToSlash(r)+": larger than 2 MB")
				return
			}
			b, err := os.ReadFile(p)
			if err != nil || !isText(b) {
				return
			}
			r, _ := filepath.Rel(root, p)
			r = filepath.ToSlash(r)
			add(r, r, string(b))
		}
		if !fi.IsDir() {
			one(abs)
			return
		}
		_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != abs && (kbSkipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
					return filepath.SkipDir
				}
				return nil
			}
			if kbText[strings.ToLower(filepath.Ext(d.Name()))] {
				one(p)
			}
			return nil
		})
	case "url":
		out, err := h.tools.Call(context.Background(), "fetch_webpage", map[string]any{"url": s.Value, "max_chars": 400000})
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
			return
		}
		add(s.Value, s.Value, out)
	case "tool":
		var tool *KBToolRef
		if exts, err := h.Extensions(); err == nil {
			for _, e := range exts {
				if e.Name == s.Value {
					args := map[string]any{}
					for k, v := range s.Args {
						args[k] = v
					}
					tool = &KBToolRef{run: func() (ToolRun, error) { return h.RunToolWith(e, args, nil, nil) }, approved: e.Approved || e.Managed != nil}
					break
				}
			}
		}
		if tool == nil || !tool.approved {
			st.Skipped = append(st.Skipped, s.Value+": no approved tool of that name")
			return
		}
		r, err := tool.run()
		if err == nil && !r.OK {
			err = errors.New(firstNonEmpty(r.Error, strings.Join(r.Problems, "; "), "it failed"))
		}
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
			return
		}
		add("tool-"+s.Value+"."+contentExt(r.Output), s.Value, r.Output)
	}
}

// KBToolRef is a tool a knowledge base runs.
type KBToolRef struct {
	run      func() (ToolRun, error)
	approved bool
}

// isText: not binary (no NUL in the first 8 KB)
func isText(b []byte) bool {
	n := min(len(b), 8192)
	for _, c := range b[:n] {
		if c == 0 {
			return false
		}
	}
	return true
}

// knowledgeForTools: the knowledge bases search_knowledge can search
func (h *Hub) knowledgeForTools() []builtin.KnowledgeInfo {
	root := h.Root()
	if root == "" {
		return nil
	}
	var out []builtin.KnowledgeInfo
	for _, k := range h.loadKBs(root) {
		if k.Indexed.IsZero() {
			continue
		}
		out = append(out, builtin.KnowledgeInfo{ID: k.ID, Name: k.Name, Desc: k.Desc, Dir: h.kbIndexDir(root, k.ID)})
	}
	return out
}
