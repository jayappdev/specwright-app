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
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"workflowstudio/internal/fsutil"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/kbbuild"
	"workflowstudio/internal/kbfiles"
	"workflowstudio/internal/textutil"
)

// KnowledgeBase is a named, indexed set of sources.
type KnowledgeBase struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Desc    string     `json:"desc,omitempty"` // what it holds: the AI reads it to choose
	Sources []KBSource `json:"sources"`
	Indexed time.Time  `json:"indexed,omitzero"`
	Stats   KBStats    `json:"stats"`
	// IndexVersion: how its index was made; another version is rebuilt
	// in full (instead of re-reading only the files that changed)
	IndexVersion int `json:"indexVersion,omitempty"`
	// Use: what search reads, once condensed (kbcondense.go): "" the
	// originals, "condensed" the condensed versions, "both"
	Use string `json:"use,omitempty"`
}

// KBSource is one source: a project folder or file, a web page, or a
// project tool whose output is indexed (with its arguments).
type KBSource struct {
	Kind  string            `json:"kind"` // folder | file | url | tool | github (a github.com link: fetched again at each indexing)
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
	Kept      int      `json:"kept,omitempty"`    // documents unchanged since the last indexing, not read again
	// Sources: what each source gave, in the order of the sources
	Sources []KBSourceRead `json:"sources,omitempty"`
}

// KBSourceRead is what one source gave when it was last read.
type KBSourceRead struct {
	Key       string   `json:"key"` // kbbuild.SourceKey
	Documents int      `json:"documents"`
	Filtered  int      `json:"filtered,omitempty"` // left out by its include and leave-out words
	Skipped   []string `json:"skipped,omitempty"`
}

// kbOwnersFile: which source gave each document (name → source key),
// written with the index, so the builder need not guess from names
const kbOwnersFile = "sources.json"

const (
	kbDir      = apphome.ProjectDirName + "/knowledge"
	kbMaxBytes = 80 << 20
	kbMaxDocs  = 5000
	// kbIndexVersion: raise it when what an index holds for a file changes
	// (how files are read or split), so every index is rebuilt once
	// 3: PDFs are read, Word tables kept as tables; 4: each passage
	// classified business or technical (kbskill)
	kbIndexVersion = 4
)

var kbSkipDirs = map[string]bool{".git": true, "node_modules": true, apphome.ProjectDirName: true, "target": true, "build": true, "dist": true, ".idea": true, ".venv": true, "vendor": true}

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
	list := h.loadKBs(root)
	isNew := kb.ID == ""
	if isNew {
		base := flow.Slug(kb.Name)
		if base == "" {
			base = "knowledge"
		}
		kb.ID = base
		for n := 2; slicesIndex(list, kb.ID) >= 0; n++ {
			kb.ID = fmt.Sprintf("%s-%d", base, n)
		}
	} else if slicesIndex(list, kb.ID) < 0 {
		return kb, fmt.Errorf("no knowledge base %q", kb.ID)
	}
	var srcs []KBSource
	for _, s := range kb.Sources {
		s.Value = strings.TrimSpace(s.Value)
		if s.Value == "" {
			continue
		}
		switch s.Kind {
		case "folder", "file":
			abs, outside, err := kbSourcePath(root, s.Value)
			if err != nil {
				return kb, fmt.Errorf("%s: %v", s.Value, err)
			}
			if outside { // copied into the project: it no longer needs the original
				rel, err := kbCopyIn(root, kb.ID, abs)
				if err != nil {
					return kb, fmt.Errorf("%s: %v", s.Value, err)
				}
				s.Args = maps.Clone(s.Args) // the sheets and cells chosen stay
				if s.Args == nil {
					s.Args = map[string]string{}
				}
				s.Args["from"] = abs
				s.Value = rel
			}
			if err := kbCheckExcelChoice(s, abs); err != nil {
				return kb, fmt.Errorf("%s: %v", s.Value, err)
			}
		case "url":
			if !strings.HasPrefix(s.Value, "http://") && !strings.HasPrefix(s.Value, "https://") {
				return kb, fmt.Errorf("%s is not a web address", s.Value)
			}
		case "github":
			g, err := ParseGitHubURL(s.Value)
			if err != nil {
				return kb, err
			}
			s.Value = g.String()
		case "tool":
		case "website", "signedin":
			if err := h.kbCheckWebSource(s); err != nil {
				return kb, fmt.Errorf("%s: %v", s.Value, err)
			}
		case "confluence":
			if _, err := kbParseConfluence(s); err != nil {
				return kb, fmt.Errorf("%s: %v", s.Value, err)
			}
		case "connector":
			if _, err := h.connectorTool(s.Value); err != nil {
				return kb, err
			}
		default:
			return kb, fmt.Errorf("unknown source kind %q", s.Kind)
		}
		srcs = append(srcs, s)
	}
	if len(srcs) == 0 {
		return kb, errors.New("add at least one source: a folder, a file, a web page, a GitHub link or a tool")
	}
	kb.Sources = srcs
	if isNew {
		list = append(list, kb)
	} else {
		i := slicesIndex(list, kb.ID)
		kb.Indexed, kb.Stats, kb.IndexVersion, kb.Use = list[i].Indexed, list[i].Stats, list[i].IndexVersion, list[i].Use
		list[i] = kb
	}
	if err := h.saveKBs(root, list); err != nil {
		return kb, err
	}
	h.kbDropUnusedCopies(root, kb)
	return kb, nil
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
	_ = h.StopCondense(id)
	for _, d := range []string{h.kbIndexDir(root, id), kbCopyDir(root, id), condenseDir(root, id), confluenceDir(root, id)} {
		if dirExists(d) {
			if err := h.toTrash(d); err != nil {
				return err
			}
		}
	}
	_ = os.Remove(kbBuildPath(root, id)) // the builder's choices: nothing in it is the person's writing
	if err := h.saveKBs(root, append(list[:i], list[i+1:]...)); err != nil {
		return err
	}
	dropTags(root, "kb:"+id)
	return nil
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
		inside := false
		for _, base := range kbRealBases(root, p) {
			if within(base, real) {
				inside = true
				break
			}
		}
		if !inside {
			return "", errors.New("it leads outside the project")
		}
	}
	return filepath.FromSlash(p), nil
}

// readKBFile reads a file a knowledge base's saved state names. The state
// comes from the project or an imported library zip, so a name such as
// ../../.aws/credentials must not reach outside the project.
func readKBFile(root, rel string) ([]byte, error) {
	r, err := kbRel(root, rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(root, r))
}

// kbRealBases: the real folders a project path may lead into. The project
// itself; and for the app's own folder, where it really is: .codegen is a
// link into the app's home and its knowledge folder one into the shared
// library, so notes and copies kept there are the project's own.
func kbRealBases(root, p string) []string {
	var out []string
	for _, d := range []string{"", apphome.ProjectDirName, kbDir} {
		if d != "" && p != d && !strings.HasPrefix(p, d+"/") {
			continue
		}
		if real, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(d))); err == nil {
			out = append(out, real)
		}
	}
	return out
}

// within reports whether p is base or inside it.
func within(base, p string) bool {
	rel, err := filepath.Rel(base, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// kbSourcePath is where a folder or file source is: a path in the project,
// or one outside it (a full path the person picked); outside reports which.
func kbSourcePath(root, value string) (string, bool, error) {
	v := strings.TrimSpace(value)
	if fsutil.IsNetworkPath(v) {
		// reading it would sign in to that server with the person's
		// Windows login; copy the files into the project instead
		return "", false, errors.New("network shares cannot be a source; copy the files into the project first")
	}
	v = apphome.ExpandHome(v)
	if filepath.IsAbs(v) || filepath.IsAbs(filepath.FromSlash(v)) {
		abs := filepath.Clean(filepath.FromSlash(v))
		if _, err := os.Stat(abs); err != nil {
			return "", false, errors.New("not found")
		}
		// inside the project after all: keep it as a project path
		if r, err := filepath.Rel(root, abs); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return abs, false, nil
		}
		return abs, true, nil
	}
	rel, err := kbRel(root, v)
	if err != nil {
		return "", false, err
	}
	return filepath.Join(root, rel), false, nil
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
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
	// a knowledge base saved before copies were made: its files from
	// outside the project are copied in now, while they are still there
	if kbAdoptOutside(root, &kb) {
		list[i] = kb
		if err := h.saveKBs(root, list); err != nil {
			return kb, err
		}
	}
	// Built in a copy, swapped in at the end (searches keep the old one
	// meanwhile). An index of this version starts from the old one: a file
	// it has with the same time and size is kept, not read again.
	started := time.Now()
	dir := h.kbIndexDir(root, id)
	tmp := dir + ".new"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return kb, err
	}
	incremental := kb.IndexVersion == kbIndexVersion && !kb.Indexed.IsZero() && fileExists(filepath.Join(dir, chat.IndexFile))
	if incremental {
		if old, err := chat.OpenIndexAt(dir); err == nil {
			err = old.CopyTo(filepath.Join(tmp, chat.IndexFile))
			old.Close()
			if err != nil {
				_ = os.RemoveAll(tmp)
				_ = os.MkdirAll(tmp, 0o755)
				incremental = false
			}
		} else {
			incremental = false
		}
	}
	x, err := chat.OpenIndexAt(tmp)
	if err != nil {
		return kb, err
	}
	x.Classify = true // business or technical, section by section (kbskill)
	_ = x.Bulk()      // a throwaway copy until it is swapped in: no syncing, no journal
	st := KBStats{}
	seen := map[string]bool{}
	count := func(e chat.Entry) {
		st.Documents++
		st.Bytes += e.Bytes
		if e.Kind == "table" {
			st.Tables++
		}
		st.Passages += e.Passages
	}
	full := func() bool {
		if st.Documents >= kbMaxDocs || st.Bytes >= kbMaxBytes {
			st.Skipped = appendOnce(st.Skipped, "the rest: the knowledge base is full (5,000 documents or 80 MB)")
			return true
		}
		return false
	}
	owners := map[string]string{}
	sink := kbSink{
		owners: owners,
		// a file of the project (or a copy): kept when unchanged
		unchanged: func(name string, fi os.FileInfo) bool {
			if !incremental || full() {
				return false
			}
			e, ok := x.Unchanged(chat.Data{Name: name, At: fi.ModTime(), Bytes: int(fi.Size())})
			if ok {
				seen[name] = true
				count(e)
				st.Kept++
			}
			return ok
		},
		add: func(name, title, content string, fi os.FileInfo) {
			if full() || st.Bytes+len(content) > kbMaxBytes {
				st.Skipped = appendOnce(st.Skipped, "the rest: the knowledge base is full (5,000 documents or 80 MB)")
				return
			}
			d := chat.Data{Name: name, Title: title}
			if fi != nil {
				d.At, d.Bytes = fi.ModTime(), int(fi.Size())
			}
			e, err := x.Add(d, content)
			if err != nil {
				st.Skipped = append(st.Skipped, name+": "+err.Error())
				return
			}
			seen[name] = true
			count(e)
		},
	}
	for _, s := range kb.Sources {
		h.kbRead(root, s, sink, &st)
	}
	// what the old index had and the sources no longer give
	if incremental {
		if cat, err := x.Catalog(); err == nil {
			for _, e := range cat {
				if !seen[e.Name] {
					_ = x.Remove(e.Name)
				}
			}
		}
	}
	x.Close()
	if err := fsutil.WriteJSON(filepath.Join(tmp, kbOwnersFile), owners, 0o644); err != nil {
		slog.Warn("knowledge: which source gave each document is not saved", "kb", id, "err", err)
	}
	_ = os.RemoveAll(dir)
	if err := fsutil.Replace(tmp, dir); err != nil {
		return kb, err
	}
	kb.Indexed, kb.Stats, kb.IndexVersion = started, st, kbIndexVersion
	list = h.loadKBs(root) // (saved again meanwhile: a description edited)
	if i = slicesIndex(list, id); i < 0 {
		return kb, fmt.Errorf("knowledge base %q was deleted while it was indexed", id)
	}
	list[i].Indexed, list[i].Stats, list[i].IndexVersion = kb.Indexed, kb.Stats, kb.IndexVersion
	if err := h.saveKBs(root, list); err != nil {
		return list[i], err
	}
	// flows that follow this knowledge base (kbtrigger.go); their runs
	// start on their own, so whoever indexed it carries on at once
	h.onKnowledgeEvent(root, id, "indexed", map[string]string{"entries": fmt.Sprint(kb.Stats.Documents)})
	return list[i], nil
}

// kbSink takes what indexing reads: unchanged says a file (by its name in
// the index, its time and size) is already indexed as it is; add indexes
// a document (fi: the file it was read from, or nil: a page or a tool's
// output, read again every time).
type kbSink struct {
	unchanged func(name string, fi os.FileInfo) bool
	add       func(name, title, content string, fi os.FileInfo)
	// owners: which source gave each document (filled by kbRead)
	owners map[string]string
}

// kbRead adds one source's documents: with its include and leave-out
// words, and noting what it gave and which documents are its own.
func (h *Hub) kbRead(root string, s KBSource, add kbSink, st *KBStats) {
	key := kbbuild.SourceKey(s.Kind, s.Value)
	read := KBSourceRead{Key: key}
	skipped, docs := len(st.Skipped), st.Documents
	f := kbFilterOf(s)
	inner := add
	inner.add = func(name, title, content string, fi os.FileInfo) {
		if f.active() && !f.keep(name, title, content) {
			read.Filtered++
			return
		}
		before := st.Documents
		add.add(name, title, content, fi)
		if st.Documents > before && add.owners != nil {
			add.owners[name] = key
		}
	}
	switch {
	case f.active():
		// read again each time: a file unchanged since the last indexing
		// may not match words that changed since
		inner.unchanged = nil
	case add.unchanged != nil:
		inner.unchanged = func(name string, fi os.FileInfo) bool {
			ok := add.unchanged(name, fi)
			if ok && add.owners != nil {
				add.owners[name] = key
			}
			return ok
		}
	}
	h.kbReadKind(root, s, inner, st)
	read.Documents = st.Documents - docs
	read.Skipped = append([]string(nil), st.Skipped[skipped:]...)
	if read.Filtered > 0 {
		st.Skipped = append(st.Skipped, fmt.Sprintf("%s: %d left out by its include and leave-out words", s.Value, read.Filtered))
	}
	st.Sources = append(st.Sources, read)
}

// kbReadKind reads one source by its kind.
func (h *Hub) kbReadKind(root string, s KBSource, add kbSink, st *KBStats) {
	switch s.Kind {
	case "website", "signedin":
		h.kbReadWeb(s, add, st)
	case "confluence":
		h.kbReadConfluence(s, add, st)
	case "connector":
		h.kbReadConnector(s, add, st)
	case "folder", "file":
		abs, outside, err := kbSourcePath(root, s.Value)
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
			return
		}
		fi, err := os.Stat(abs)
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": not found")
			return
		}
		// a document's name: its path in the project, or (from outside it)
		// the source's own name and the path under it
		name := func(p string) string {
			if !outside {
				r, _ := filepath.Rel(root, p)
				return filepath.ToSlash(r)
			}
			base := filepath.Base(abs)
			if r, err := filepath.Rel(abs, p); err == nil && r != "." {
				return "outside/" + base + "/" + filepath.ToSlash(r)
			}
			return "outside/" + base
		}
		from := s.Args["from"]       // a copy: titled with where the original was
		chatTitle := s.Args["chat"]  // a conversation saved as a source (kbchat.go)
		diagram := s.Args["diagram"] // a picture read into words (kbdiagram.go)
		title := func(p string) string {
			switch {
			case chatTitle != "":
				return "Conversation: " + chatTitle
			case diagram != "":
				return "Diagram: " + diagram
			case outside:
				return p
			case from != "":
				if r, err := filepath.Rel(abs, p); err == nil && r != "." {
					return filepath.Join(from, r)
				}
				return from
			}
			return name(p)
		}
		if !fi.IsDir() && kbExcelChoice(s) {
			// only the sheets or cells chosen; read again at each indexing,
			// since a new choice leaves the file itself unchanged
			t, err := kbfiles.ExcelRead(abs, kbSheets(s), s.Args["cells"])
			if err != nil {
				st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
				return
			}
			add.add(name(abs), title(abs), t, fi)
			return
		}
		kbReadTree(abs, fi.IsDir(), s.Value, name, title, add, st)
	case "github":
		// fetched again at each indexing (only the folder or file named),
		// read as a folder, then removed
		g, err := ParseGitHubURL(s.Value)
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
			return
		}
		fetch := filepath.Join(root, filepath.FromSlash(kbDir), ".fetch")
		_ = os.MkdirAll(fetch, 0o755)
		tmp, err := os.MkdirTemp(fetch, "gh-")
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
			return
		}
		defer os.RemoveAll(tmp)
		dest := filepath.Join(tmp, "repo")
		if _, err := h.fetchGitHub(g, dest); err != nil {
			st.Skipped = append(st.Skipped, g.Label()+": "+err.Error())
			return
		}
		abs := dest
		if g.Path != "" {
			abs = filepath.Join(dest, filepath.FromSlash(g.Path))
		}
		fi, err := os.Stat(abs)
		if err != nil {
			st.Skipped = append(st.Skipped, g.Label()+": not found")
			return
		}
		// a document's name: github/owner/repo/<path in the repository>
		name := func(p string) string {
			r, _ := filepath.Rel(dest, p)
			return "github/" + g.Owner + "/" + g.Repo + "/" + filepath.ToSlash(r)
		}
		kbReadTree(abs, fi.IsDir(), g.Label(), name, name, add, st)
	case "url":
		out, err := h.tools.Call(context.Background(), "fetch_webpage", map[string]any{"url": s.Value, "max_chars": 400000})
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
			return
		}
		add.add(s.Value, s.Value, out, nil)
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
			err = errors.New(textutil.FirstNonEmpty(r.Error, strings.Join(r.Problems, "; "), "it failed"))
		}
		if err != nil {
			st.Skipped = append(st.Skipped, s.Value+": "+err.Error())
			return
		}
		add.add("tool-"+s.Value+"."+textutil.ContentExt(r.Output), s.Value, r.Output, nil)
	}
}

// KBToolRef is a tool a knowledge base runs.
type KBToolRef struct {
	run      func() (ToolRun, error)
	approved bool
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
		desc := k.Desc
		if t := keyTerms(root, k.ID); t != "" {
			desc = strings.TrimSpace(desc + " Key terms: " + t)
		}
		info := builtin.KnowledgeInfo{ID: k.ID, Name: k.Name, Desc: desc, Dir: h.kbIndexDir(root, k.ID), Search: h.kbSearchDirs(root, k)}
		if c := filepath.Join(condenseDir(root, k.ID), contentsFile); k.Use != KBUseOriginal && fileExists(c) {
			info.Contents = c // its table of contents, written when it was condensed
		}
		out = append(out, info)
	}
	return out
}

// kbReadTree adds the files of a folder (or one file) at abs: name and
// title say what each document is called.
func kbReadTree(abs string, isDir bool, label string, name, title func(string) string, add kbSink, st *KBStats) {
	var skip kbfiles.Skips
	before := st.Documents
	one := func(p string) {
		fi, err := os.Stat(p)
		if err == nil && add.unchanged != nil && add.unchanged(name(p), fi) {
			return
		}
		t, why := kbfiles.Read(p)
		if why != "" {
			skip.Add(why, name(p))
			return
		}
		add.add(name(p), title(p), t, fi)
	}
	if !isDir {
		one(abs)
	} else {
		_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				skip.Add("could not be read: "+kbfiles.ShortErr(err), name(p))
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if p != abs && (kbSkipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
					skip.Add("in a folder that is left out (hidden, .git, node_modules, build, target, dist, vendor)", name(p)+"/")
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 {
				if info, err := os.Stat(p); err != nil || info.IsDir() {
					return nil // a link to a folder, or a broken one
				}
			}
			one(p)
			return nil
		})
	}
	st.Skipped = append(st.Skipped, skip.Lines()...)
	if st.Documents == before && skip.Len() == 0 {
		st.Skipped = append(st.Skipped, label+": no files in it")
	}
}

// KnowledgeChanged lists the indexed knowledge bases whose project files
// (or copies) changed since they were indexed: a file or folder was
// added, edited, renamed or removed. Pages, GitHub and tools are read
// again at each indexing, so they never count.
func (h *Hub) KnowledgeChanged() ([]string, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, kb := range h.loadKBs(root) {
		if kb.Indexed.IsZero() {
			continue
		}
		for _, s := range kb.Sources {
			if s.Kind != "folder" && s.Kind != "file" {
				continue
			}
			abs, _, err := kbSourcePath(root, s.Value)
			if err == nil && kbChangedSince(abs, kb.Indexed) {
				out = append(out, kb.ID)
				break
			}
		}
	}
	return out, nil
}

// kbChangedSince: a file or folder at or under abs (as indexing reads it)
// changed after t, or abs is gone
func kbChangedSince(abs string, t time.Time) bool {
	fi, err := os.Stat(abs)
	if err != nil || fi.ModTime().After(t) {
		return true
	}
	if !fi.IsDir() {
		return false
	}
	changed, n := false, 0
	_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil || changed {
			return filepath.SkipDir
		}
		if n++; n > 20000 { // a very large folder: not worth the time
			return filepath.SkipAll
		}
		if d.IsDir() && p != abs && (kbSkipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		if i, err := d.Info(); err == nil && i.ModTime().After(t) {
			changed = true
			return filepath.SkipAll
		}
		return nil
	})
	return changed
}

// kbExcelChoice: a file source that keeps to some sheets or cells of an
// Excel workbook (args "sheets", comma-separated, and "cells", a range).
func kbExcelChoice(s KBSource) bool {
	ext := strings.ToLower(filepath.Ext(s.Value))
	return s.Kind == "file" && (ext == ".xlsx" || ext == ".xlsm") && (strings.TrimSpace(s.Args["sheets"]) != "" || strings.TrimSpace(s.Args["cells"]) != "")
}

func kbSheets(s KBSource) []string {
	var out []string
	for _, n := range strings.Split(s.Args["sheets"], ",") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// kbCheckExcelChoice says, when the source is saved, that a range cannot
// be read or a sheet chosen is not in the workbook.
func kbCheckExcelChoice(s KBSource, abs string) error {
	if !kbExcelChoice(s) {
		return nil
	}
	if _, err := kbfiles.ParseRange(s.Args["cells"]); err != nil {
		return err
	}
	have, err := kbfiles.ExcelSheets(abs)
	if err != nil {
		return err
	}
	for _, want := range kbSheets(s) {
		if !slices.ContainsFunc(have, func(h string) bool { return strings.EqualFold(h, want) }) {
			return fmt.Errorf("no sheet named %q; its sheets: %s", want, strings.Join(have, ", "))
		}
	}
	return nil
}
