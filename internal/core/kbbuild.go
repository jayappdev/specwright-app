package core

// The Knowledge Builder (docs/design/2026-12-19-knowledge-builder.md): a
// workspace over one knowledge base's indexed passages, in five steps:
// Sources, Gather, Shape, Structure and Publish. The workspace itself and
// the fitting are in internal/kbbuild; this file reads the index into it
// and keeps what the person chose.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/chat"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/kbbuild"
)

// KBBuildState is the builder as the UI shows it.
type KBBuildState struct {
	Workspace kbbuild.Workspace `json:"workspace"`
	Sources   []kbbuild.Source  `json:"sources"`
	Indexed   time.Time         `json:"indexed,omitzero"` // zero: not indexed yet, so there is nothing to gather
	Gathered  *kbbuild.Gathered `json:"gathered,omitempty"`
	// Structure: the kept passages' types and the entries planned, each
	// written one checked (kbstructure.go)
	Structure *kbbuild.Structured `json:"structure,omitempty"`
}

// kbBuildMu keeps two saves of a workspace from crossing.
var kbBuildMu sync.Mutex

// kbBuildPath: one knowledge base's workspace. Not in its index folder,
// which each indexing rebuilds; the dot keeps it apart from every id.
func kbBuildPath(root, id string) string {
	return filepath.Join(root, filepath.FromSlash(kbDir), ".build", id+".json")
}

func loadKBBuild(root, id string) kbbuild.Workspace {
	ws := kbbuild.Workspace{KB: id}
	if b, err := os.ReadFile(kbBuildPath(root, id)); err == nil {
		_ = json.Unmarshal(b, &ws)
	}
	ws.KB = id
	ws.Settings = ws.Settings.Fixed()
	ws.Publish = ws.Publish.Fixed()
	if !slices.Contains(kbbuild.Steps, ws.Step) {
		ws.Step = "sources"
	}
	return ws
}

func saveKBBuild(root string, ws kbbuild.Workspace) error {
	ws.Updated = time.Now()
	b, err := json.MarshalIndent(ws, "", "  ")
	if err != nil {
		return err
	}
	p := kbBuildPath(root, ws.KB)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(p, b, 0o644)
}

// KnowledgeBuild is the builder for one knowledge base: what was chosen,
// and (once it is indexed) what Gather keeps.
func (h *Hub) KnowledgeBuild(id string) (KBBuildState, error) {
	root, err := h.need()
	if err != nil {
		return KBBuildState{}, err
	}
	return h.kbBuildState(root, id, loadKBBuild(root, id))
}

// SaveKnowledgeBuild keeps the step open and Gather's settings, and
// gathers again with them.
func (h *Hub) SaveKnowledgeBuild(id, step string, set kbbuild.Settings) (KBBuildState, error) {
	root, err := h.need()
	if err != nil {
		return KBBuildState{}, err
	}
	if slicesIndex(h.loadKBs(root), id) < 0 {
		return KBBuildState{}, fmt.Errorf("no knowledge base %q", id)
	}
	kbBuildMu.Lock()
	ws := loadKBBuild(root, id)
	if slices.Contains(kbbuild.Steps, step) {
		ws.Step = step
	}
	ws.Settings = set.Fixed()
	err = saveKBBuild(root, ws)
	kbBuildMu.Unlock()
	if err != nil {
		return KBBuildState{}, err
	}
	return h.kbBuildState(root, id, ws)
}

// PinKnowledgeItems keeps (pin "keep") or leaves out ("drop") items by
// hand, or gives them back to Gather (""), and gathers again.
func (h *Hub) PinKnowledgeItems(id string, keys []string, pin string) (KBBuildState, error) {
	root, err := h.need()
	if err != nil {
		return KBBuildState{}, err
	}
	if pin != "" && pin != "keep" && pin != "drop" {
		return KBBuildState{}, fmt.Errorf("%q: keep, drop, or empty to let Gather choose", pin)
	}
	if slicesIndex(h.loadKBs(root), id) < 0 {
		return KBBuildState{}, fmt.Errorf("no knowledge base %q", id)
	}
	kbBuildMu.Lock()
	ws := loadKBBuild(root, id)
	if ws.Pins == nil {
		ws.Pins = map[string]string{}
	}
	for _, k := range keys {
		if pin == "" {
			delete(ws.Pins, k)
		} else {
			ws.Pins[k] = pin
		}
	}
	err = saveKBBuild(root, ws)
	kbBuildMu.Unlock()
	if err != nil {
		return KBBuildState{}, err
	}
	return h.kbBuildState(root, id, ws)
}

func (h *Hub) kbBuildState(root, id string, ws kbbuild.Workspace) (KBBuildState, error) {
	list := h.loadKBs(root)
	i := slicesIndex(list, id)
	if i < 0 {
		return KBBuildState{}, fmt.Errorf("no knowledge base %q", id)
	}
	kb := list[i]
	st := KBBuildState{Workspace: ws, Sources: kbBuildSources(kb), Indexed: kb.Indexed}
	if kb.Indexed.IsZero() {
		return st, nil
	}
	docs, err := h.kbBuildDocs(id, kbDocSource(kb, h.kbIndexDir(root, id)))
	if err != nil {
		return st, err
	}
	// the drafts Publish saved into this knowledge base are what the
	// builder made, not something to build from again
	if ws.Published.KB == id && len(ws.Published.Files) > 0 {
		docs = slices.DeleteFunc(docs, func(d kbbuild.Doc) bool { return slices.Contains(ws.Published.Files, d.Name) })
	}
	g := kbbuild.Gather(ws, st.Sources, docs)
	st.Gathered = &g
	orig := map[string]string{}
	for _, d := range docs {
		for i, k := range kbbuild.PartKeys(d) {
			orig[k] = d.Parts[i].Text
		}
	}
	str := kbbuild.Structure(ws, g, func(k string) string { return ws.TextOf(k, orig[k]) }, kbCheckOptions(kb, ws))
	st.Structure = &str
	return st, nil
}

// kbBuildSources are the knowledge base's sources, named as the person
// knows them.
func kbBuildSources(kb KnowledgeBase) []kbbuild.Source {
	out := []kbbuild.Source{}
	for _, s := range kb.Sources {
		label := s.Value
		switch {
		case s.Args["chat"] != "": // a conversation saved as a source (kbchat.go)
			label = "Conversation: " + s.Args["chat"]
		case s.Args["diagram"] != "": // a picture read into words (kbdiagram.go)
			label = "Diagram: " + s.Args["diagram"]
		case s.Args["from"] != "":
			label = s.Args["from"]
		case s.Kind == "github":
			if g, err := ParseGitHubURL(s.Value); err == nil {
				label = g.Label()
			}
		}
		switch s.Kind {
		case "confluence":
			label = "Confluence " + kbConfLabel(s)
		case "website", "signedin":
			if n := kbArgNum(s, "follow", 0, 0, kbWebStepsMax); n > 0 {
				label += fmt.Sprintf(" (and links %d step%s away)", n, map[bool]string{true: "", false: "s"}[n == 1])
			}
		}
		if kbExcelChoice(s) {
			var bits []string
			if sh := kbSheets(s); len(sh) > 0 {
				bits = append(bits, strings.Join(sh, ", "))
			}
			if c := strings.TrimSpace(s.Args["cells"]); c != "" {
				bits = append(bits, c)
			}
			label += " (" + strings.Join(bits, ", ") + ")"
		}
		out = append(out, kbbuild.Source{Key: kbbuild.SourceKey(s.Kind, s.Value), Label: label, Kind: s.Kind})
	}
	return out
}

// kbDocSource finds which source gave a document: as indexing noted it
// (kbOwnersFile), else (an index from before that) by the names indexing
// gives documents (kbRead), the longest match winning, so a file listed on
// its own is not counted in the folder around it.
func kbDocSource(kb KnowledgeBase, dir string) func(name string) string {
	var owners map[string]string
	if b, err := os.ReadFile(filepath.Join(dir, kbOwnersFile)); err == nil {
		_ = json.Unmarshal(b, &owners)
	}
	type match struct {
		key, prefix string
		exact       bool
	}
	var ms []match
	for _, s := range kb.Sources {
		key := kbbuild.SourceKey(s.Kind, s.Value)
		switch s.Kind {
		case "folder", "file":
			ms = append(ms, match{key: key, prefix: path.Clean(filepath.ToSlash(s.Value))})
		case "github":
			if g, err := ParseGitHubURL(s.Value); err == nil {
				ms = append(ms, match{key: key, prefix: path.Clean("github/" + g.Owner + "/" + g.Repo + "/" + g.Path)})
			}
		case "url":
			ms = append(ms, match{key: key, prefix: s.Value, exact: true})
		case "tool":
			ms = append(ms, match{key: key, prefix: "tool-" + s.Value + "."})
		}
	}
	return func(name string) string {
		if k, ok := owners[name]; ok {
			return k
		}
		best, n := "", -1
		for _, m := range ms {
			ok := name == m.prefix
			if !m.exact && !ok {
				ok = strings.HasPrefix(name, strings.TrimSuffix(m.prefix, "/")+"/") || (strings.HasSuffix(m.prefix, ".") && strings.HasPrefix(name, m.prefix))
			}
			if ok && len(m.prefix) > n {
				best, n = m.key, len(m.prefix)
			}
		}
		return best
	}
}

// kbBuildTableRows: how much of a table one item shows.
const kbBuildTableRows = 20

// kbBuildDocs reads every document of the index, its passages in order; a
// table is one part: its columns, its size and its first rows.
func (h *Hub) kbBuildDocs(id string, source func(string) string) ([]kbbuild.Doc, error) {
	x, _, err := h.openKB(id)
	if err != nil {
		return nil, err
	}
	defer x.Close()
	cat, err := x.Catalog()
	if err != nil {
		return nil, err
	}
	var out []kbbuild.Doc
	for _, e := range cat {
		d := kbbuild.Doc{Name: e.Name, Title: e.Title, Source: source(e.Name)}
		if e.Kind == "table" {
			d.Parts = []kbbuild.Part{{Heading: e.Title, Text: kbTableText(x, e), Kind: "table"}}
		} else {
			ps, err := x.Passages(e.Name)
			if err != nil {
				return nil, err
			}
			for _, p := range ps {
				d.Parts = append(d.Parts, kbbuild.Part{Heading: p.Heading, Text: p.Text, Kind: p.Kind, Type: p.Type})
			}
		}
		if len(d.Parts) > 0 {
			out = append(out, d)
		}
	}
	return out, nil
}

func kbTableText(x *chat.Index, e chat.Entry) string {
	var cols []string
	for _, c := range e.Columns {
		cols = append(cols, c.Name)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Table %s: %d rows. Columns: %s.", e.Title, e.Rows, strings.Join(cols, ", "))
	head, rows, more, err := x.Query(context.Background(), `SELECT * FROM "`+strings.ReplaceAll(e.Table, `"`, `""`)+`"`, kbBuildTableRows)
	if err != nil || len(rows) == 0 {
		return b.String()
	}
	b.WriteString("\n\n" + strings.Join(head, "\t"))
	for _, r := range rows {
		b.WriteString("\n" + strings.Join(r, "\t"))
	}
	if more {
		fmt.Fprintf(&b, "\n… and %d more rows", max(e.Rows-len(rows), 0))
	}
	return b.String()
}

// kbConfLabel says what a Confluence source reads.
func kbConfLabel(s KBSource) string {
	c, err := kbParseConfluence(s)
	if err != nil {
		return s.Value
	}
	u, _ := url.Parse(c.Base)
	what := ""
	switch {
	case c.CQL != "":
		what = "search " + c.CQL
	case c.Page != "" && s.Args["children"] == "no":
		what = "page " + c.Page
	case c.Page != "":
		what = "page " + c.Page + " and the pages under it"
	case c.Space != "":
		what = "space " + c.Space
	default:
		what = "the whole site"
	}
	if c.Words != "" && c.CQL == "" {
		what += ", pages with " + strconv.Quote(c.Words)
	}
	return u.Host + " · " + what
}
