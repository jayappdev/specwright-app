package builtin

// search_knowledge: the project's knowledge bases (made on the Knowledge
// screen; core knowledge.go indexes them): full-text search over their
// documents, and read-only SQL over their tables.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/kbskill"
)

// KnowledgeInfo is a knowledge base the app gives search_knowledge: its
// id, name, what it holds, and the folder of its index.
type KnowledgeInfo struct {
	ID, Name, Desc, Dir string
	// Search: the indexes a search reads (the originals, their condensed
	// versions, or both); none: Dir
	Search []string
	// Contents: its table of contents file, when it reads condensed
	// versions (contents returns it)
	Contents string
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
	reads := a.strs("read")
	if r := strings.TrimSpace(a.str("read")); r != "" && len(reads) == 0 {
		reads = []string{r}
	}
	if a.flag("contents") || len(reads) > 0 {
		if len(kbs) != 1 {
			return "", errors.New(`name one knowledge base ("kb") for its contents or to read from it`)
		}
		if len(reads) > 0 {
			return kbRead(kbs[0], reads, a.num("from", 0, 0, 1<<30))
		}
		return kbContents(kbs[0])
	}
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
		o.WriteString("Knowledge bases (search them with query; contents with kb lists a knowledge base's documents and sections, read brings the ones you need in full; tables with sql and kb):\n")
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
	kind, typ, err := kindArg(a.str("kind"))
	if err != nil {
		return "", err
	}
	var hits []hit
	for _, kb := range kbs {
		for _, dir := range kb.searchDirs() {
			x, err := chat.OpenIndexAt(dir)
			if err != nil {
				continue
			}
			ps, _ := x.SearchKind(q, k, kind, typ)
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
				parts = append(parts, clip(kbskill.StripMarkers(p.Text)))
			}
		}
		shown[key(h.dir, h.p)] = true
		parts = append(parts, clip(kbskill.StripMarkers(h.p.Text)))
		for _, p := range after {
			if !shown[key(h.dir, p)] {
				shown[key(h.dir, p)] = true
				parts = append(parts, clip(kbskill.StripMarkers(p.Text)))
			}
		}
		if h.p.Kind != "" {
			where += " (" + h.p.Kind + " " + h.p.Type + ")"
		}
		fmt.Fprintf(&out, "## %s — %s\n%s\n\n", h.kb.Name, where, strings.Join(parts, "\n\n"))
		n++
	}
	if n == 0 && kind != "" {
		return fmt.Sprintf("Nothing %s in the knowledge bases matches. Search again without kind, or with other words.", strings.TrimSpace(kind+" "+typ)), nil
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
	Title   string   // the source the entries came from (their source field when they name none)
	Content string   // knowledge entries to save, in the knowledge skill's templates
	Paths   []string // project files or folders to add as sources
	// Check: run the checks on Content and save nothing (a flow checks its
	// entries, and has the AI fix them, before it saves)
	Check bool
	// Replace: the entries an earlier save with the same Title made in the
	// knowledge base are replaced (a flow run again for the same topic)
	Replace bool
}

func saveKnowledge(ctx context.Context, b *Box, a args) (string, error) {
	if b.saveKnowledge == nil {
		return "", errors.New("saving to a knowledge base is not available here")
	}
	// the templates notes are written in: asked for before writing, so the
	// first save is right (a save that does not follow them is refused
	// with what to fix)
	if a.flag("templates") && a.str("content") == "" {
		return kbskill.EntriesGuide(), nil
	}
	return b.saveKnowledge(ctx, SaveKnowledgeArgs{KB: a.str("kb"), Desc: a.str("description"), Title: a.str("title"), Content: a.str("content"), Paths: a.strs("paths"),
		Check: a.flag("check"), Replace: a.flag("replace")})
}

// kbReadMax: the characters read returns at once (more: call again with from)
const kbReadMax = 60000

// kbReadDir: the index contents and read use: the condensed versions when
// the knowledge base uses them (shorter), else the originals
func (k KnowledgeInfo) kbReadDir() string {
	d := k.searchDirs()
	return d[len(d)-1]
}

// kbContents lists a knowledge base's documents (a long condensed one in
// sections), each with its size and headings, so the AI can read only the
// ones a conversation needs
func kbContents(k KnowledgeInfo) (string, error) {
	if k.Contents != "" {
		if b, err := os.ReadFile(k.Contents); err == nil {
			return strings.TrimSpace(string(b)), nil
		}
	}
	x, err := chat.OpenIndexAt(k.kbReadDir())
	if err != nil {
		return "", err
	}
	defer x.Close()
	cat, err := x.Catalog()
	if err != nil {
		return "", err
	}
	var o strings.Builder
	fmt.Fprintf(&o, "Contents of %s. Bring in what the conversation needs with read (one or more names, or \"name#heading\" for one part of a document); read \"all\" only when the whole knowledge base is asked for.\n", k.Name)
	for _, e := range cat {
		if e.Kind == "table" {
			var cs []string
			for _, c := range e.Columns {
				cs = append(cs, c.Name)
			}
			fmt.Fprintf(&o, "- table %s (%d rows: %s): query it with sql\n", e.Table, e.Rows, strings.Join(cs, ", "))
			continue
		}
		fmt.Fprintf(&o, "- %s — %s (%s)\n", e.Name, e.Title, kbSize(e.Bytes))
		ps, _ := x.Passages(e.Name)
		var heads []string
		seen := map[string]bool{}
		for _, p := range ps {
			if p.Heading != "" && !seen[p.Heading] {
				seen[p.Heading] = true
				h := p.Heading
				if p.Kind != "" {
					h += " [" + p.Kind + " " + p.Type + "]"
				}
				heads = append(heads, h)
			}
		}
		if len(heads) > 1 {
			if len(heads) > 40 {
				heads = append(heads[:40], fmt.Sprintf("… %d more", len(heads)-40))
			}
			fmt.Fprintf(&o, "  headings: %s\n", strings.Join(heads, " · "))
		}
	}
	return strings.TrimSpace(o.String()), nil
}

// kindArg reads search_knowledge's kind: "business" or "technical",
// optionally with a type ("business rule"), or a type alone ("api")
func kindArg(s string) (kind, typ string, err error) {
	f := strings.Fields(strings.ToLower(strings.TrimSpace(s)))
	switch {
	case len(f) == 0:
		return "", "", nil
	case len(f) == 1 && kbskill.ValidKind(f[0]):
		return f[0], "", nil
	case len(f) == 1 && kbskill.KindOfType(f[0]) != "":
		return kbskill.KindOfType(f[0]), f[0], nil
	case len(f) == 2 && kbskill.ValidType(f[0], f[1]):
		return f[0], f[1], nil
	}
	return "", "", fmt.Errorf("kind %q: say business or technical, optionally with a type: business %s; technical %s", s, strings.Join(kbskill.Types[kbskill.Business], ", "), strings.Join(kbskill.Types[kbskill.Technical], ", "))
}

func kbSize(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.0fk characters", float64(n)/1000)
	}
	return fmt.Sprintf("%d characters", n)
}

// kbRead returns documents in full: names (a document, a condensed
// section, or "name#heading" for one heading's part), or "all"; from pages
// through what is longer than kbReadMax
func kbRead(k KnowledgeInfo, names []string, from int) (string, error) {
	dirs := k.searchDirs()
	read := k.kbReadDir()
	order := append([]string{read}, dirs...) // the read index first, then the others
	var idx []*chat.Index
	defer func() {
		for _, x := range idx {
			x.Close()
		}
	}()
	seenDir := map[string]bool{}
	for _, d := range order {
		if seenDir[d] {
			continue
		}
		seenDir[d] = true
		if x, err := chat.OpenIndexAt(d); err == nil {
			idx = append(idx, x)
		}
	}
	if len(idx) == 0 {
		return "", errors.New("the knowledge base is not indexed yet")
	}
	var b strings.Builder
	add := func(title string, ps []chat.Passage) {
		fmt.Fprintf(&b, "# %s\n\n%s\n\n", title, kbText(ps))
	}
	var missing []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if strings.EqualFold(n, "all") {
			cat, _ := idx[0].Catalog()
			sort.SliceStable(cat, func(i, j int) bool { return cat[i].Name == "summary.md" && cat[j].Name != "summary.md" })
			for _, e := range cat {
				if e.Kind == "table" {
					fmt.Fprintf(&b, "# table %s\n\n(%d rows: query it with sql)\n\n", e.Table, e.Rows)
					continue
				}
				ps, _ := idx[0].Passages(e.Name)
				add(e.Title, ps)
			}
			continue
		}
		found := false
		for _, x := range idx {
			if ps, _ := x.Passages(kbName(x, n)); len(ps) > 0 { // a document, or a condensed section
				add(ps[0].Title, ps)
				found = true
				break
			}
			doc, head, ok := strings.Cut(n, "#")
			if !ok {
				continue
			}
			ps, _ := x.Passages(doc)
			var part []chat.Passage
			for _, match := range []func(string, string) bool{chat.SlugMatch, chat.SlugEnds} { // exact first
				for _, p := range ps {
					if match(p.Heading, head) {
						part = append(part, p)
					}
				}
				if len(part) > 0 {
					break
				}
			}
			if len(part) > 0 {
				add(part[0].Title+" › "+part[0].Heading, part)
				found = true
				break
			}
		}
		if !found { // a condensed document, or part, is the knowledge entries it became
			for _, x := range idx {
				if names := kbEntriesOf(x, n); len(names) > 0 {
					for _, e := range names {
						ps, _ := x.Passages(e)
						if len(ps) > 0 {
							add(ps[0].Title, ps)
						}
					}
					found = true
					break
				}
			}
		}
		if !found {
			missing = append(missing, n)
		}
	}
	out := strings.TrimSpace(b.String())
	if len(missing) > 0 {
		note := fmt.Sprintf("Not in %s: %s (see its contents for the names).", k.Name, strings.Join(missing, ", "))
		if out == "" {
			return "", errors.New(note)
		}
		out += "\n\n" + note
	}
	if from > len(out) {
		from = len(out)
	}
	out = out[from:]
	if len(out) > kbReadMax {
		cut := strings.LastIndex(out[:kbReadMax], "\n\n")
		if cut < kbReadMax/2 {
			cut = kbReadMax
		}
		return out[:cut] + fmt.Sprintf("\n\n[%d more characters: call read again with from: %d]", len(out)-cut, from+cut), nil
	}
	return out, nil
}

// kbText: passages as text, each heading once
func kbText(ps []chat.Passage) string {
	var b strings.Builder
	last := ""
	for _, p := range ps {
		if p.Heading != "" && p.Heading != last {
			fmt.Fprintf(&b, "## %s\n\n", p.Heading)
			last = p.Heading
		}
		b.WriteString(strings.TrimSpace(p.Text) + "\n\n")
	}
	return strings.TrimSpace(b.String())
}

// kbName: the index's name for n: itself, or one that differs only in
// case, or a section named by its heading ("doc#Refund rules" for
// "doc#refund-rules")
// kbEntriesOf: the entries a condensed document or part became (named
// "<document>#kb-0001", "<document>#<part>#kb-0002"), for a read of the
// document or part by its name ("docs/manual.md", "docs/manual.md#Warranty")
func kbEntriesOf(x *chat.Index, n string) []string {
	cat, err := x.Catalog()
	if err != nil {
		return nil
	}
	groups := map[string][]string{}
	var keys []string
	for _, e := range cat {
		if i := strings.LastIndex(e.Name, "#kb-"); i > 0 {
			k := e.Name[:i]
			if groups[k] == nil {
				keys = append(keys, k)
			}
			groups[k] = append(groups[k], e.Name)
		}
	}
	doc, head, sec := strings.Cut(n, "#")
	for _, match := range []func(string, string) bool{chat.SlugMatch, chat.SlugEnds} { // exact first
		for _, k := range keys {
			if strings.EqualFold(k, n) {
				return groups[k]
			}
			if d, h, ok := strings.Cut(k, "#"); ok && sec && strings.EqualFold(d, doc) && match(h, head) {
				return groups[k]
			}
		}
	}
	// a long document by its name: all its parts' entries
	var all []string
	for _, k := range keys {
		if d, _, _ := strings.Cut(k, "#"); !sec && strings.EqualFold(d, n) {
			all = append(all, groups[k]...)
		}
	}
	return all
}

func kbName(x *chat.Index, n string) string {
	cat, err := x.Catalog()
	if err != nil {
		return n
	}
	doc, head, sec := strings.Cut(n, "#")
	for _, e := range cat {
		if e.Name == n {
			return n
		}
	}
	for _, match := range []func(string, string) bool{chat.SlugMatch, chat.SlugEnds} { // exact first
		for _, e := range cat {
			if strings.EqualFold(e.Name, n) {
				return e.Name
			}
			if d, h, ok := strings.Cut(e.Name, "#"); ok && sec && strings.EqualFold(d, doc) && match(h, head) {
				return e.Name
			}
		}
	}
	return n
}

// knowledgeBuild runs one of the Knowledge Builder's tools in the app:
// the builder's state lives there, not in the tool box.
func knowledgeBuild(name string) func(ctx context.Context, b *Box, a args) (string, error) {
	return func(ctx context.Context, b *Box, a args) (string, error) {
		if b.knowledgeBuild == nil {
			return "", errors.New("the Knowledge Builder is not available here")
		}
		return b.knowledgeBuild(ctx, name, a)
	}
}

// byAction gives one shape whatever action a call names: the tools always
// answer with the same JSON, so a flow's later steps can read it by field.
func byAction(arg string, s *flow.Schema, values ...string) map[string]map[string]*flow.Schema {
	m := map[string]*flow.Schema{"": s}
	for _, v := range values {
		m[v] = s
	}
	return map[string]map[string]*flow.Schema{arg: m}
}

func kbStr(name, desc string) flow.Prop {
	return flow.Prop{Name: name, Schema: &flow.Schema{Type: "string", Description: desc}}
}

func kbInt(name, desc string) flow.Prop {
	return flow.Prop{Name: name, Schema: &flow.Schema{Type: "integer", Description: desc}}
}

func kbBool(name, desc string) flow.Prop {
	return flow.Prop{Name: name, Schema: &flow.Schema{Type: "boolean", Description: desc}}
}

func kbList(name, desc string, item *flow.Schema) flow.Prop {
	return flow.Prop{Name: name, Schema: &flow.Schema{Type: "array", Description: desc, Items: item}}
}

// KnowledgeGatherShape is knowledge_gather's answer.
var KnowledgeGatherShape = &flow.Schema{Type: "object", Required: []string{"kb", "total", "used", "cap", "counts", "sources"}, Properties: flow.Props{
	kbStr("kb", "the knowledge base's id"),
	kbBool("indexed", "its sources have been read"),
	{Name: "settings", Schema: &flow.Schema{Type: "object", Description: "goal, budget, batches, priority"}},
	kbInt("total", "tokens of every passage"),
	kbInt("used", "tokens kept"),
	kbInt("cap", "tokens the AI can take: budget × AI calls"),
	{Name: "counts", Schema: &flow.Schema{Type: "object", Description: "passages kept, kept by you, repeats, off the goal, over the budget, left out by you, edited, open conflicts", Properties: flow.Props{
		kbInt("kept", ""), kbInt("keptByYou", ""), kbInt("repeat", ""), kbInt("offTopic", ""), kbInt("overBudget", ""), kbInt("leftByYou", ""), kbInt("edited", ""), kbInt("conflicts", ""),
	}}},
	kbList("sources", "each source", &flow.Schema{Type: "object", Properties: flow.Props{
		kbStr("key", ""), kbStr("label", ""), kbStr("priority", "high, normal or low"), kbInt("items", "passages"), kbInt("kept", "passages kept"), kbInt("tokens", "tokens kept"),
	}}),
	kbInt("openConflicts", "conflicts a person still has to settle in Shape"),
	kbList("items", "every passage, with items: true", &flow.Schema{Type: "object", Properties: flow.Props{
		kbStr("key", ""), kbStr("title", ""), kbStr("heading", ""), kbStr("source", ""), kbInt("tokens", ""), kbBool("kept", ""), kbStr("reason", "why it is kept or left out"), kbStr("pin", "keep or drop, when pinned"),
	}}),
	kbList("skipped", "what indexing could not read", &flow.Schema{Type: "string"}),
	kbStr("changed", "what this call did"),
}}

// KnowledgeStructureShape is knowledge_structure's answer.
var KnowledgeStructureShape = &flow.Schema{Type: "object", Required: []string{"kb", "planned", "written", "entries"}, Properties: flow.Props{
	kbStr("kb", "the knowledge base's id"),
	kbStr("group", "document or type"),
	kbInt("planned", "entries planned"),
	kbInt("written", "entries written"),
	kbInt("blocked", "entries with a problem that stops saving"),
	kbInt("stale", "entries out of date"),
	kbInt("unsure", "passages whose type the AI was not sure of"),
	kbInt("unplaced", "kept passages in no entry"),
	kbList("entries", "each entry", &flow.Schema{Type: "object", Properties: flow.Props{
		kbStr("id", ""), kbStr("title", ""), kbStr("type", ""), kbStr("pack", ""), kbInt("words", ""), kbBool("written", ""), kbStr("by", "ai or you"), kbBool("stale", ""), kbBool("blocked", ""),
		kbList("problems", "", &flow.Schema{Type: "string"}), kbStr("markdown", "with markdown: true"),
	}}),
	{Name: "fix", Schema: &flow.Schema{Type: "object", Description: "with action fix", Properties: flow.Props{
		kbStr("entry", ""), kbStr("after", "the entry as fixed"), kbList("problems", "left after the fix", &flow.Schema{Type: "string"}), kbBool("applied", "the fix was kept"),
	}}},
	kbStr("changed", "what this call did"),
}}

// KnowledgePublishShape is knowledge_publish's answer: the report.
var KnowledgePublishShape = &flow.Schema{Type: "object", Required: []string{"dry", "outcomes", "counts"}, Properties: flow.Props{
	kbBool("dry", "a preview: nothing was changed"),
	kbStr("at", "when"),
	kbList("outcomes", "each target and entry", &flow.Schema{Type: "object", Properties: flow.Props{
		kbStr("target", "drafts, files, confluence or connector"), kbStr("entry", ""), kbStr("title", ""), kbStr("action", "create, update, overwrite, append, skip, save, write or fail"), kbStr("link", ""), kbStr("note", ""),
	}}),
	{Name: "counts", Schema: &flow.Schema{Type: "object", Description: "outcomes by action"}},
	kbList("left", "entries not published, and why", &flow.Schema{Type: "object", Properties: flow.Props{kbStr("title", ""), kbStr("note", "")}}),
}}
