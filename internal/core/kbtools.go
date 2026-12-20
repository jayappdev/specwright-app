package core

// The Knowledge Builder's steps as tools, for flows and the AI
// (knowledge_gather, knowledge_structure, knowledge_publish in
// internal/builtin): each wraps what the builder's screen does, so a
// scheduled flow can rebuild and publish a knowledge base. They follow the
// same rules as the screen: what a person chose (passages kept or left
// out, edits, settled conflicts, entries they wrote) is never undone; a
// fix the AI proposes is only kept when the call says apply; Publish only
// replaces Confluence pages this made, or pages a person confirmed on the
// screen. Each answers in JSON, for a flow's later steps.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"workflowstudio/internal/kbbuild"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/textutil"
)

// kbToolArgs is what the three tools are called with (builtin passes its
// arguments as they came).
type kbToolArgs map[string]any

func (a kbToolArgs) str(k string) string {
	s, _ := a[k].(string)
	return strings.TrimSpace(s)
}

func (a kbToolArgs) flag(k string) bool {
	switch v := a[k].(type) {
	case bool:
		return v
	case string:
		return v == "true" || v == "yes"
	}
	return false
}

func (a kbToolArgs) num(k string) (int, bool) {
	switch v := a[k].(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	case json.Number:
		n, err := v.Int64()
		return int(n), err == nil
	case string:
		var n int
		_, err := fmt.Sscan(v, &n)
		return n, err == nil
	}
	return 0, false
}

func (a kbToolArgs) strs(k string) []string {
	var out []string
	switch v := a[k].(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []string:
		out = v
	case string: // a flow's template gives one value, or several a line or a comma apart
		for _, s := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '\n' }) {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// knowledgeBuildForTool runs one of the builder's tools.
func (h *Hub) knowledgeBuildForTool(_ context.Context, tool string, raw map[string]any) (string, error) {
	a := kbToolArgs(raw)
	root, err := h.need()
	if err != nil {
		return "", err
	}
	name := a.str("kb")
	if name == "" {
		return "", errors.New(`name the knowledge base ("kb"): its id or name`)
	}
	id := ""
	for _, k := range h.loadKBs(root) {
		if strings.EqualFold(k.ID, name) || strings.EqualFold(k.Name, name) {
			id = k.ID
			break
		}
	}
	if id == "" {
		return "", fmt.Errorf("no knowledge base %q: search_knowledge with no arguments lists them", name)
	}
	var out any
	switch tool {
	case "knowledge_gather":
		out, err = h.kbToolGather(id, a)
	case "knowledge_structure":
		out, err = h.kbToolStructure(id, a)
	case "knowledge_publish":
		out, err = h.kbToolPublish(id, a)
	default:
		return "", fmt.Errorf("no tool %q", tool)
	}
	if err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(out, "", "  ")
	return string(b), err
}

// --- Gather ----------------------------------------------------------------

// KBToolGathered is knowledge_gather's answer.
type KBToolGathered struct {
	KB       string           `json:"kb"`
	Indexed  bool             `json:"indexed"`
	Settings kbbuild.Settings `json:"settings"`
	Total    int              `json:"total"` // tokens of every passage
	Used     int              `json:"used"`  // tokens kept
	Cap      int              `json:"cap"`   // budget × AI calls
	Counts   kbbuild.Counts   `json:"counts"`
	Sources  []KBToolSource   `json:"sources"`
	Open     int              `json:"openConflicts"` // conflicts a person still has to settle (Shape)
	Items    []KBToolItem     `json:"items,omitempty"`
	Skipped  []string         `json:"skipped,omitempty"` // what indexing could not read
	Changed  string           `json:"changed,omitempty"` // what this call did
	Problems []string         `json:"problems,omitempty"`
}

// KBToolSource is one source in Gather.
type KBToolSource struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Priority string `json:"priority"`
	Items    int    `json:"items"`
	Kept     int    `json:"kept"`
	Tokens   int    `json:"tokens"`
}

// KBToolItem is one passage, for a flow's rows.
type KBToolItem struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Heading string `json:"heading,omitempty"`
	Source  string `json:"source,omitempty"`
	Tokens  int    `json:"tokens"`
	Kept    bool   `json:"kept"`
	Reason  string `json:"reason"`
	Pin     string `json:"pin,omitempty"`
	Edited  string `json:"edited,omitempty"`
}

func (h *Hub) kbToolGather(id string, a kbToolArgs) (KBToolGathered, error) {
	changed := ""
	switch action := textutil.FirstNonBlank(a.str("action"), "status"); action {
	case "status":
	case "index":
		if _, err := h.IndexKnowledgeBase(id); err != nil {
			return KBToolGathered{}, err
		}
		changed = "indexed again"
	case "settings":
		st, err := h.KnowledgeBuild(id)
		if err != nil {
			return KBToolGathered{}, err
		}
		set := st.Workspace.Settings
		if _, ok := a["goal"]; ok {
			set.Goal = a.str("goal")
		}
		if n, ok := a.num("budget"); ok {
			set.Budget = n
		}
		if n, ok := a.num("batches"); ok {
			set.Batches = n
		}
		if pr, ok := a["priority"].(map[string]any); ok {
			if set.Priority == nil {
				set.Priority = map[string]string{}
			}
			for k, v := range pr {
				s, _ := v.(string)
				if s != "high" && s != "normal" && s != "low" {
					return KBToolGathered{}, fmt.Errorf("priority of %q: high, normal or low, not %q", k, s)
				}
				key := kbToolSourceKey(st.Sources, k)
				if key == "" {
					return KBToolGathered{}, fmt.Errorf("no source %q: give its key or label from sources", k)
				}
				set.Priority[key] = s
			}
		}
		if _, err := h.SaveKnowledgeBuild(id, "", set); err != nil {
			return KBToolGathered{}, err
		}
		changed = "settings saved"
	case "pin":
		pin := a.str("pin")
		if pin != "keep" && pin != "drop" && pin != "" {
			return KBToolGathered{}, fmt.Errorf(`pin: "keep", "drop" or "" (as Gather chooses), not %q`, pin)
		}
		keys := a.strs("keys")
		if len(keys) == 0 {
			return KBToolGathered{}, errors.New(`give "keys": the passages' keys (from items)`)
		}
		if _, err := h.PinKnowledgeItems(id, keys, pin); err != nil {
			return KBToolGathered{}, err
		}
		changed = fmt.Sprintf("%d passages pinned %s", len(keys), textutil.FirstNonBlank(pin, "as Gather chooses"))
	default:
		return KBToolGathered{}, fmt.Errorf("action: status, index, settings or pin, not %q", action)
	}
	st, err := h.KnowledgeBuild(id)
	if err != nil {
		return KBToolGathered{}, err
	}
	out := KBToolGathered{KB: id, Indexed: !st.Indexed.IsZero(), Settings: st.Workspace.Settings, Sources: []KBToolSource{}, Changed: changed}
	if list := h.loadKBs(h.Root()); slicesIndex(list, id) >= 0 {
		out.Skipped = list[slicesIndex(list, id)].Stats.Skipped
	}
	g := st.Gathered
	if g == nil {
		out.Problems = append(out.Problems, "not indexed yet: call with action index")
		return out, nil
	}
	out.Total, out.Used, out.Cap, out.Counts, out.Settings = g.Total, g.Used, g.Cap, g.Counts, g.Settings
	for _, s := range g.Sources {
		out.Sources = append(out.Sources, KBToolSource{Key: s.Key, Label: s.Label, Priority: s.Priority, Items: s.Items, Kept: s.Kept, Tokens: s.Tokens})
	}
	for _, c := range g.Conflicts {
		if c.Choice == "" {
			out.Open++
		}
	}
	if a.flag("items") {
		for _, it := range g.Items {
			out.Items = append(out.Items, KBToolItem{Key: it.Key, Title: it.Title, Heading: it.Heading, Source: it.Source, Tokens: it.Tokens, Kept: it.Kept, Reason: it.Reason, Pin: it.Pin, Edited: it.Edited})
		}
	}
	return out, nil
}

// kbToolSourceKey finds a source by its key or label.
func kbToolSourceKey(ss []kbbuild.Source, k string) string {
	for _, s := range ss {
		if s.Key == k || strings.EqualFold(s.Label, k) {
			return s.Key
		}
	}
	return ""
}

// --- Structure ---------------------------------------------------------------

// KBToolStructured is knowledge_structure's answer.
type KBToolStructured struct {
	KB       string        `json:"kb"`
	Group    string        `json:"group"` // document | type
	Planned  int           `json:"planned"`
	Written  int           `json:"written"`
	Blocked  int           `json:"blocked"`
	Stale    int           `json:"stale"`
	Unsure   int           `json:"unsure"`   // passages whose type the AI was not sure of
	Unplaced int           `json:"unplaced"` // kept passages in no entry
	Entries  []KBToolEntry `json:"entries"`
	Fix      *KBToolFix    `json:"fix,omitempty"`
	Changed  string        `json:"changed,omitempty"`
}

// KBToolEntry is one entry, for a flow's rows.
type KBToolEntry struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Type     string   `json:"type"`
	Pack     string   `json:"pack"`
	Words    int      `json:"words"`
	Written  bool     `json:"written"`
	By       string   `json:"by,omitempty"` // ai | you
	Stale    bool     `json:"stale"`
	Blocked  bool     `json:"blocked"`
	Problems []string `json:"problems,omitempty"`
	Markdown string   `json:"markdown,omitempty"` // with markdown: true
}

// KBToolFix is a fix the AI proposed, kept or not.
type KBToolFix struct {
	Entry    string   `json:"entry"`
	After    string   `json:"after"`
	Problems []string `json:"problems,omitempty"` // left after the fix
	Applied  bool     `json:"applied"`
}

func (h *Hub) kbToolStructure(id string, a kbToolArgs) (KBToolStructured, error) {
	var fix *KBToolFix
	changed := ""
	switch action := textutil.FirstNonBlank(a.str("action"), "status"); action {
	case "status":
	case "sort":
		if _, err := h.SortKnowledgeItems(id); err != nil {
			return KBToolStructured{}, err
		}
		changed = "passages sorted into types with AI (types a person chose stay)"
	case "plan":
		group := a.str("group")
		switch group {
		case "", "document":
			group = kbbuild.GroupDocument
		case "type":
		default:
			return KBToolStructured{}, fmt.Errorf(`group: "document" or "type", not %q`, group)
		}
		if group == "" && a.str("group") == "" { // not said: as planned last
			if st, err := h.KnowledgeBuild(id); err == nil {
				group = st.Workspace.Group
			}
		}
		if _, err := h.PlanKnowledgeEntries(id, group); err != nil {
			return KBToolStructured{}, err
		}
		changed = "entries planned again (entries whose passages and type stay keep their words)"
	case "write":
		ids := a.strs("entries")
		if len(ids) == 0 && a.flag("all") {
			st, err := h.KnowledgeBuild(id)
			if err != nil || st.Structure == nil {
				return KBToolStructured{}, errors.New("nothing to write: plan the entries first")
			}
			for _, e := range st.Structure.Entries {
				ids = append(ids, e.ID)
			}
		}
		if _, err := h.WriteKnowledgeEntries(id, ids); err != nil {
			return KBToolStructured{}, err
		}
		changed = "entries written with AI"
	case "fix":
		entry := a.str("entry")
		if entry == "" {
			return KBToolStructured{}, errors.New(`give "entry": the entry's id`)
		}
		f, err := h.FixKnowledgeEntry(id, entry, a.str("note"))
		if err != nil {
			return KBToolStructured{}, err
		}
		fix = &KBToolFix{Entry: entry, After: f.After, Problems: kbToolProblems(f.Problems)}
		if a.flag("apply") {
			if slices.ContainsFunc(f.Problems, func(p kbskill.Problem) bool { return p.Block }) {
				return KBToolStructured{}, fmt.Errorf("the fix still has problems that stop saving, so it is not kept: %s", strings.Join(fix.Problems, "; "))
			}
			if _, err := h.SaveKnowledgeEntry(id, entry, f.After, "ai"); err != nil {
				return KBToolStructured{}, err
			}
			fix.Applied = true
			changed = "the fix kept"
		} else {
			changed = "a fix proposed, not kept (apply: true keeps it)"
		}
	default:
		return KBToolStructured{}, fmt.Errorf("action: status, sort, plan, write or fix, not %q", action)
	}
	st, err := h.KnowledgeBuild(id)
	if err != nil {
		return KBToolStructured{}, err
	}
	out := KBToolStructured{KB: id, Group: textutil.FirstNonBlank(st.Workspace.Group, "document"), Entries: []KBToolEntry{}, Fix: fix, Changed: changed}
	s := st.Structure
	if s == nil {
		return out, errors.New("not indexed yet: knowledge_gather with action index first")
	}
	out.Planned, out.Written, out.Blocked, out.Unsure, out.Unplaced = len(s.Entries), s.Written, s.Blocked, s.Unsure, len(s.Unplaced)
	for _, e := range s.Entries {
		te := KBToolEntry{ID: e.ID, Title: e.Title, Type: e.Type, Pack: e.Pack, Words: e.Words, Written: e.Markdown != "", By: e.By, Stale: e.Stale, Blocked: e.Block, Problems: kbToolProblems(e.Problems)}
		if a.flag("markdown") {
			te.Markdown = e.Markdown
		}
		if e.Stale {
			out.Stale++
		}
		out.Entries = append(out.Entries, te)
	}
	return out, nil
}

func kbToolProblems(ps []kbskill.Problem) []string {
	var out []string
	for _, p := range ps {
		w := "check"
		if p.Block {
			w = "stops saving"
		}
		out = append(out, fmt.Sprintf("%s (%s): %s", p.Check, w, p.Text))
	}
	return out
}

// --- Publish -------------------------------------------------------------------

// kbToolTargets are the targets a call can name in "only".
var kbToolTargets = []string{"drafts", "files", "confluence", "connector"}

func (h *Hub) kbToolPublish(id string, a kbToolArgs) (kbbuild.Report, error) {
	st, err := h.KnowledgeBuild(id)
	if err != nil {
		return kbbuild.Report{}, err
	}
	set := st.Workspace.Publish
	if only := a.strs("only"); len(only) > 0 {
		for _, t := range only {
			if !slices.Contains(kbToolTargets, t) {
				return kbbuild.Report{}, fmt.Errorf("only: %s, not %q", strings.Join(kbToolTargets, ", "), t)
			}
		}
		set.Drafts = set.Drafts && slices.Contains(only, "drafts")
		if !slices.Contains(only, "files") {
			set.Path = ""
		}
		set.Confluence.On = set.Confluence.On && slices.Contains(only, "confluence")
		set.Connector.On = set.Connector.On && slices.Contains(only, "connector")
	}
	if !set.Drafts && set.Path == "" && !set.Confluence.On && !set.Connector.On {
		return kbbuild.Report{}, errors.New("no target is chosen: choose where to publish in the Knowledge Builder's Publish step first (the tool uses those targets)")
	}
	dry := a.flag("preview")
	if a.flag("all_ready") && st.Structure != nil {
		var left []string
		for _, e := range st.Structure.Entries {
			if e.Markdown == "" || e.Block || e.Stale {
				left = append(left, e.Title)
			}
		}
		if len(left) > 0 {
			return kbbuild.Report{}, fmt.Errorf("not published: %d entries are not ready (not written, out of date, or with a problem that stops saving): %s", len(left), strings.Join(left, "; "))
		}
	}
	// a tool never confirms replacing a page a person wrote: only pages
	// this made are updated; the others are left as the targets say
	return h.publishKnowledge(id, set, dry, nil)
}
