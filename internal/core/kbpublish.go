package core

// The Knowledge Builder's Publish step: the written entries that nothing
// stops saving go to the targets chosen (kbbuild/publish.go): drafts in a
// knowledge base (the same save as save_knowledge), a folder or zip,
// Confluence through its REST API, and a connector with a field map. A dry
// run says what each would do and changes nothing; Confluence is only read
// for it. A page that is not this builder's is replaced only when the
// person confirmed that page after a dry run.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/kbbuild"
	"workflowstudio/internal/kbpages"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/textutil"
)

// kbPubEntry is one entry ready to publish.
type kbPubEntry struct {
	plan  kbbuild.EntryView
	entry kbskill.Entry
}

// kbManagedLabel marks the Confluence pages Publish made, so publishing
// again updates them and never someone else's page unasked.
const kbManagedLabel = "kb-managed"

// SaveKnowledgePublish keeps the targets chosen without publishing.
func (h *Hub) SaveKnowledgePublish(id string, set kbbuild.PublishSettings) (KBBuildState, error) {
	return h.kbShapeSave(id, func(ws *kbbuild.Workspace) error {
		ws.Publish = set.Fixed()
		return nil
	})
}

// PublishKnowledge publishes the written entries to the targets chosen, or
// with dry says what it would do. overwrite: the ids of the Confluence
// pages, not made by this, the person confirmed may be replaced.
func (h *Hub) PublishKnowledge(id string, set kbbuild.PublishSettings, dry bool, overwrite []string) (kbbuild.Report, error) {
	if _, err := h.need(); err != nil {
		return kbbuild.Report{}, err
	}
	set = set.Fixed()
	if !set.Drafts && set.Path == "" && !set.Confluence.On && !set.Connector.On {
		return kbbuild.Report{}, errors.New("choose where to publish")
	}
	if _, err := h.SaveKnowledgePublish(id, set); err != nil {
		return kbbuild.Report{}, err
	}
	return h.publishKnowledge(id, set, dry, overwrite)
}

// publishKnowledge publishes to set's targets without keeping them as the
// builder's choice (knowledge_publish narrows them for one run).
func (h *Hub) publishKnowledge(id string, set kbbuild.PublishSettings, dry bool, overwrite []string) (kbbuild.Report, error) {
	root, err := h.need()
	if err != nil {
		return kbbuild.Report{}, err
	}
	st, err := h.KnowledgeBuild(id)
	if err != nil {
		return kbbuild.Report{}, err
	}
	kb := h.loadKBs(root)[slicesIndex(h.loadKBs(root), id)]
	rep := kbbuild.Report{Dry: dry, At: time.Now(), Counts: map[string]int{}}
	es := kbPubEntries(st, &rep)
	if len(es) == 0 {
		return rep, errors.New("no entries are ready: write them in Structure, and fix what stops saving")
	}
	pub := st.Workspace.Published
	if set.Drafts {
		h.kbPubDrafts(id, kb, set, es, dry, &rep, &pub)
	}
	if set.Path != "" {
		kbPubFiles(kb, set, es, kbDiagramFiles(root, st.Workspace), dry, &rep)
	}
	if set.Confluence.On {
		h.kbPubConfluence(kb, set.Confluence, es, dry, overwrite, &rep)
	}
	if set.Connector.On {
		h.kbPubConnector(kb, set.Connector, es, dry, &rep)
	}
	if _, err := h.kbShapeSave(id, func(ws *kbbuild.Workspace) error {
		if !dry {
			pub.Last = &rep
			ws.Published = pub
			// a new knowledge base, once made, is where the drafts go
			// next time, not another new one
			if ws.Publish.Into == "new" && pub.KB != "" {
				ws.Publish.Into, ws.Publish.IntoName = pub.KB, ""
			}
		}
		return nil
	}); err != nil {
		return rep, err
	}
	if !dry {
		h.onKnowledgeEvent(root, id, "published", kbPublishedVars(rep)) // kbtrigger.go
	}
	return rep, nil
}

// kbPubEntries: the entries written and checked; the others go in the
// report's Left with the reason.
func kbPubEntries(st KBBuildState, rep *kbbuild.Report) []kbPubEntry {
	var out []kbPubEntry
	if st.Structure == nil {
		return nil
	}
	for _, ev := range st.Structure.Entries {
		left := func(why string) {
			rep.Left = append(rep.Left, kbbuild.Outcome{Entry: ev.ID, Title: ev.Title, Action: "skip", Note: why})
		}
		if strings.TrimSpace(ev.Markdown) == "" {
			left("not written yet")
			continue
		}
		if ev.Block {
			left("a problem stops it being saved: fix it in Structure")
			continue
		}
		parsed, _, err := kbskill.ParseEntries(ev.Markdown)
		if err != nil || len(parsed) == 0 {
			left("it could not be read: write it again")
			continue
		}
		out = append(out, kbPubEntry{plan: ev, entry: parsed[0]})
	}
	return out
}

func (e kbPubEntry) title() string {
	return textutil.FirstNonBlank(e.entry.Title(), e.plan.Title)
}

// kbPubDrafts saves the entries into a knowledge base as save_knowledge
// does, replacing the drafts the last publish saved there.
func (h *Hub) kbPubDrafts(id string, kb KnowledgeBase, set kbbuild.PublishSettings, es []kbPubEntry, dry bool, rep *kbbuild.Report, pub *kbbuild.Published) {
	into, name := id, ""
	switch set.Into {
	case "":
	case "new":
		into, name = "", textutil.FirstNonBlank(set.IntoName, kb.Name+" entries")
	default:
		into = set.Into
	}
	where := "this knowledge base"
	if into == "" {
		where = "a new knowledge base, " + name
	} else if into != id {
		where = into
		if root, err := h.need(); err == nil {
			if i := slicesIndex(h.loadKBs(root), into); i >= 0 {
				where = h.loadKBs(root)[i].Name
			} else {
				rep.Add(kbbuild.Outcome{Target: "drafts", Title: into, Action: "fail", Note: "there is no knowledge base " + into})
				return
			}
		}
	}
	if dry {
		for _, e := range es {
			rep.Add(kbbuild.Outcome{Target: "drafts", Entry: e.plan.ID, Title: e.title(), Action: "save", Note: "as a draft in " + where})
		}
		return
	}
	var md []string
	for _, e := range es {
		md = append(md, strings.TrimSpace(e.plan.Markdown))
	}
	var files []string
	if pub.KB != "" && pub.KB == into {
		files = pub.Files // the drafts saved before: replaced
	}
	r, err := h.SaveKnowledgeEntries(KnowledgeEntries{KB: into, Name: name, Files: files, Source: kb.Name, Markdown: strings.Join(md, "\n\n")}, false)
	if err != nil {
		for _, e := range es {
			rep.Add(kbbuild.Outcome{Target: "drafts", Entry: e.plan.ID, Title: e.title(), Action: "fail", Note: err.Error()})
		}
		return
	}
	pub.KB, pub.Files = r.KB.ID, r.Files
	for i, e := range es {
		o := kbbuild.Outcome{Target: "drafts", Entry: e.plan.ID, Title: e.title(), Action: "save", Note: "as a draft in " + r.KB.Name}
		if i < len(r.Files) {
			o.Link = r.Files[i]
		}
		rep.Add(o)
	}
}

// kbPubFiles writes each entry as its page (by pack and type), an index,
// the sources and a manifest, in a folder or a zip; with storage, each
// page in Confluence's storage format beside it. images are the diagrams'
// pictures (kbDiagramFiles), which sources.md shows.
func kbPubFiles(kb KnowledgeBase, set kbbuild.PublishSettings, es []kbPubEntry, images map[string][]byte, dry bool, rep *kbbuild.Report) {
	p := set.Path
	if !filepath.IsAbs(p) {
		rep.Add(kbbuild.Outcome{Target: "files", Title: p, Action: "fail", Note: "choose the folder or zip again"})
		return
	}
	isZip := strings.EqualFold(filepath.Ext(p), ".zip")
	files := map[string][]byte{}
	var rows []kbbuild.IndexRow
	type manifestEntry struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Type  string `json:"type"`
		Pack  string `json:"pack"`
		File  string `json:"file"`
	}
	var manifest []manifestEntry
	var done []kbbuild.Outcome // added once the files are written, with what happened
	for _, e := range es {
		rel := kbbuild.EntryFile(e.plan.Pack, e.plan.Type, e.plan.Num, e.title())
		page := kbskill.Render(e.entry)
		files[rel] = []byte(page + "\n")
		if set.Storage {
			files[strings.TrimSuffix(rel, ".md")+".storage.xhtml"] = []byte(kbPubStorage(page))
		}
		rows = append(rows, kbbuild.IndexRow{Title: e.title(), Type: e.plan.Type, Pack: e.plan.Pack, File: rel})
		manifest = append(manifest, manifestEntry{ID: e.plan.ID, Title: e.title(), Type: e.plan.Type, Pack: e.plan.Pack, File: rel})
		done = append(done, kbbuild.Outcome{Target: "files", Entry: e.plan.ID, Title: e.title(), Action: "write", Link: rel})
	}
	files["index.md"] = []byte(kbbuild.IndexMarkdown(kb.Name, rows, rep.At))
	var srcs strings.Builder
	srcs.WriteString("# Sources\n\n")
	for _, s := range kbBuildSources(kb) {
		srcs.WriteString("- " + s.Label + "\n")
	}
	if len(images) > 0 {
		srcs.WriteString("\n## Diagrams\n\n")
		names := slices.Sorted(maps.Keys(images))
		for _, n := range names {
			files[n] = images[n]
			fmt.Fprintf(&srcs, "![%s](%s)\n\n", strings.TrimSuffix(path.Base(n), path.Ext(n)), n)
		}
	}
	files["sources.md"] = []byte(srcs.String())
	mj, _ := json.MarshalIndent(map[string]any{"knowledgeBase": kb.Name, "published": rep.At, "entries": manifest}, "", "  ")
	files["manifest.json"] = mj
	if dry {
		for _, o := range done {
			rep.Add(o)
		}
		return
	}
	var err error
	if isZip {
		var b bytes.Buffer
		if err = kbpages.WriteZip(&b, strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), files); err == nil {
			err = fsutil.WriteFileAtomic(p, b.Bytes(), 0o644)
		}
	} else {
		for rel, data := range files {
			abs := filepath.Join(p, filepath.FromSlash(path.Clean(rel)))
			if err = os.MkdirAll(filepath.Dir(abs), 0o755); err == nil {
				err = fsutil.WriteFileAtomic(abs, data, 0o644)
			}
			if err != nil {
				break
			}
		}
	}
	for _, o := range done {
		if err != nil {
			o.Action, o.Note = "fail", err.Error()
		}
		rep.Add(o)
	}
}

// kbPubStorage: an entry's page in Confluence's storage format, without
// its metadata block (the page's own index shows the fields).
func kbPubStorage(page string) string {
	if strings.HasPrefix(page, "---\n") {
		if i := strings.Index(page[4:], "\n---"); i >= 0 {
			page = strings.TrimLeft(page[4+i+4:], "\n")
		}
	}
	return kbpages.Storage(page, nil)
}

// kbConfPageInfo is a Confluence page found by its title.
type kbConfPageInfo struct {
	ID      string
	Version int
	Made    bool // labelled by an earlier publish
	Body    string
	Link    string
}

// kbConfCall calls Confluence's REST API with the secret named; it gives
// the status and the JSON answer.
func (h *Hub) kbConfCall(c kbConf, method, u string, body any) (int, map[string]any, error) {
	a := map[string]any{"method": method, "url": u, "auth_secret": c.Secret, "auth_scheme": c.scheme(), "format": "json", "timeout_seconds": 60}
	if body != nil {
		a["json"] = body
	}
	out, err := h.tools.Call(context.Background(), "http_request", a)
	if err != nil {
		return 0, nil, err
	}
	var r struct {
		Status int            `json:"status"`
		JSON   map[string]any `json:"json"`
		Body   string         `json:"body"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		return 0, nil, fmt.Errorf("could not read the answer: %v", err)
	}
	if r.Status >= 400 {
		msg := ""
		if m, ok := r.JSON["message"].(string); ok {
			msg = ": " + textutil.ClipLine(m, 200)
		}
		switch r.Status {
		case 401, 403:
			return r.Status, r.JSON, fmt.Errorf("Confluence did not accept the secret (%d)%s", r.Status, msg)
		}
		return r.Status, r.JSON, fmt.Errorf("Confluence answered %d%s", r.Status, msg)
	}
	return r.Status, r.JSON, nil
}

// kbConfFind finds the page of a title in a space.
func (h *Hub) kbConfFind(c kbConf, space, title string) (*kbConfPageInfo, error) {
	u := c.Base + "/rest/api/content?" + url.Values{"spaceKey": {space}, "title": {title}, "type": {"page"}, "expand": {"version,metadata.labels,body.storage"}}.Encode()
	_, j, err := h.kbConfCall(c, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	var res struct {
		Results []struct {
			ID      string `json:"id"`
			Version struct {
				Number int `json:"number"`
			} `json:"version"`
			Metadata struct {
				Labels struct {
					Results []struct {
						Name string `json:"name"`
					} `json:"results"`
				} `json:"labels"`
			} `json:"metadata"`
			Body struct {
				Storage struct {
					Value string `json:"value"`
				} `json:"storage"`
			} `json:"body"`
			Links struct {
				WebUI string `json:"webui"`
			} `json:"_links"`
		} `json:"results"`
	}
	raw, _ := json.Marshal(j)
	_ = json.Unmarshal(raw, &res)
	if len(res.Results) == 0 {
		return nil, nil
	}
	p := res.Results[0]
	info := &kbConfPageInfo{ID: p.ID, Version: p.Version.Number, Body: p.Body.Storage.Value, Link: c.Base + p.Links.WebUI}
	for _, l := range p.Metadata.Labels.Results {
		if l.Name == kbManagedLabel {
			info.Made = true
		}
	}
	return info, nil
}

// kbConfSpace: the space a link names, or the space of the page it names.
func (h *Hub) kbConfSpace(c kbConf) (string, error) {
	if c.Space != "" {
		return c.Space, nil
	}
	if c.Page == "" {
		return "", errors.New("link to a Confluence space or to the page to put the entries under")
	}
	_, j, err := h.kbConfCall(c, "GET", c.Base+"/rest/api/content/"+c.Page+"?expand=space", nil)
	if err != nil {
		return "", err
	}
	sp, _ := j["space"].(map[string]any)
	key, _ := sp["key"].(string)
	if key == "" {
		return "", errors.New("could not find the page's space")
	}
	return key, nil
}

// kbConfWrite creates a page or replaces its body, and labels a page it
// made so the next publish knows it.
func (h *Hub) kbConfWrite(c kbConf, space, parent, title, body string, old *kbConfPageInfo, label bool) (string, string, error) {
	page := map[string]any{"type": "page", "title": title, "space": map[string]any{"key": space},
		"body": map[string]any{"storage": map[string]any{"value": body, "representation": "storage"}}}
	var j map[string]any
	var err error
	if old == nil {
		if parent != "" {
			page["ancestors"] = []any{map[string]any{"id": parent}}
		}
		_, j, err = h.kbConfCall(c, "POST", c.Base+"/rest/api/content", page)
	} else {
		page["id"] = old.ID
		page["version"] = map[string]any{"number": old.Version + 1}
		_, j, err = h.kbConfCall(c, "PUT", c.Base+"/rest/api/content/"+old.ID, page)
	}
	if err != nil {
		return "", "", err
	}
	id, _ := j["id"].(string)
	link := ""
	if l, ok := j["_links"].(map[string]any); ok {
		if w, _ := l["webui"].(string); w != "" {
			link = c.Base + w
		}
	}
	if label && id != "" {
		if _, _, err := h.kbConfCall(c, "POST", c.Base+"/rest/api/content/"+id+"/label", []any{map[string]any{"prefix": "global", "name": kbManagedLabel}}); err != nil {
			return id, link, fmt.Errorf("written, but not labelled, so the next publish will not know it: %v", err)
		}
	}
	return id, link, nil
}

// kbPubConfluence publishes the entries under an index page named after
// the knowledge base, under the page the link names (or at the top of the
// space).
func (h *Hub) kbPubConfluence(kb KnowledgeBase, t kbbuild.ConfluenceTarget, es []kbPubEntry, dry bool, overwrite []string, rep *kbbuild.Report) {
	fail := func(title string, err error) {
		rep.Add(kbbuild.Outcome{Target: "confluence", Title: title, Action: "fail", Note: err.Error()})
	}
	c, err := kbParseConfluence(KBSource{Kind: "confluence", Value: t.Link, Args: map[string]string{"secret": t.Secret, "auth": t.Auth}})
	if err != nil {
		fail("Confluence", err)
		return
	}
	space, err := h.kbConfSpace(c)
	if err != nil {
		fail("Confluence", err)
		return
	}
	// one page: what to do with it, then (not in a dry run) do it
	put := func(entry, title, body, parent string) string {
		old, err := h.kbConfFind(c, space, title)
		if err != nil {
			fail(title, err)
			return ""
		}
		o := kbbuild.Outcome{Target: "confluence", Entry: entry, Title: title, Action: "create"}
		if old != nil {
			o.Action, o.Page, o.Link = kbbuild.ExistingAction(t.Exists, old.Made), old.ID, old.Link
			switch {
			case o.Action == "skip" && t.Exists == kbbuild.ExistsUpdate:
				o.Note = "a page of this title is there, not made by this: left as it is"
			case o.Action == "skip":
				o.Note = "a page of this title is there: left as it is"
			case o.Action == "overwrite" && !dry && !slices.Contains(overwrite, old.ID):
				o.Action, o.Note = "skip", "not replaced: you did not confirm this page"
			}
		}
		if dry || o.Action == "skip" {
			rep.Add(o)
			if old != nil {
				return old.ID
			}
			return ""
		}
		write := body
		if o.Action == "append" {
			write = kbbuild.AppendStorage(old.Body, body, rep.At)
		}
		id, link, err := h.kbConfWrite(c, space, parent, title, write, old, o.Action != "append")
		if err != nil {
			o.Action, o.Note = "fail", err.Error()
		}
		o.Page, o.Link = textutil.FirstNonBlank(id, o.Page), textutil.FirstNonBlank(link, o.Link)
		rep.Add(o)
		return o.Page
	}
	// the index page: each entry, by pack, a link to its page
	var b strings.Builder
	fmt.Fprintf(&b, "<p>%d entries from the knowledge base %s, published %s.</p>\n<ul>\n", len(es), htmlText(kb.Name), rep.At.Format("2 January 2006"))
	for _, e := range es {
		fmt.Fprintf(&b, `<li><ac:link><ri:page ri:content-title="%s"/></ac:link> (%s)</li>`+"\n", htmlAttr(e.title()), htmlText(e.plan.Type))
	}
	b.WriteString("</ul>")
	index := put("", kb.Name+": knowledge", b.String(), c.Page)
	parent := textutil.FirstNonBlank(index, c.Page)
	for _, e := range es {
		put(e.plan.ID, e.title(), kbPubStorage(kbskill.Render(e.entry)), parent)
	}
}

func htmlText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func htmlAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// kbPubConnector runs a connector that writes once for each entry, its
// parameters filled from the field map.
func (h *Hub) kbPubConnector(kb KnowledgeBase, t kbbuild.ConnectorTarget, es []kbPubEntry, dry bool, rep *kbbuild.Report) {
	e, err := h.connectorTool(t.Tool)
	if err != nil {
		rep.Add(kbbuild.Outcome{Target: "connector", Title: textutil.FirstNonBlank(t.Tool, "Connector"), Action: "fail", Note: err.Error()})
		return
	}
	for _, p := range e.Params {
		if p.Required && strings.TrimSpace(t.Map[p.Name]) == "" {
			rep.Add(kbbuild.Outcome{Target: "connector", Title: t.Tool, Action: "fail", Note: "fill in " + p.Name + " in the field map"})
			return
		}
	}
	for _, x := range es {
		page := kbskill.Render(x.entry)
		vals := map[string]string{
			"title": x.title(), "body": strings.TrimSpace(x.entry.Body), "markdown": page, "type": x.plan.Type, "pack": x.plan.Pack,
			"id": x.plan.ID, "summary": x.entry.Get("summary"), "source": kb.Name, "date": rep.At.Format("2006-01-02"),
		}
		args := map[string]any{}
		for k, tmpl := range t.Map {
			if v := kbbuild.Fill(tmpl, vals); strings.TrimSpace(v) != "" {
				args[k] = v
			}
		}
		o := kbbuild.Outcome{Target: "connector", Entry: x.plan.ID, Title: x.title(), Action: "write", Note: t.Tool}
		if !dry {
			r, err := h.RunToolWith(e, args, nil, nil)
			if err == nil && !r.OK {
				err = errors.New(textutil.FirstNonEmpty(r.Error, strings.Join(r.Problems, "; "), "it failed"))
			}
			if err != nil {
				o.Action, o.Note = "fail", err.Error()
			}
		}
		rep.Add(o)
	}
}
