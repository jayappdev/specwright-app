package core

// Connectors (Knowledge › Connectors): a project tool set up once for one
// data source — a Postgres or Oracle database, DuckDB, a web site, a REST
// API — with its configuration fixed (host, database, base URL…) and its
// credentials saved (the tool's secrets: session or project, secrets.go).
// Only some parameters change per call — the SQL, the link, the search —
// and the AI decides those: in Ask AI and on Flows › Start with the
// use_connector built-in, in Chats with the chat tool connector:<id>. The
// fixed configuration cannot be changed by a call.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/chat"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/textutil"
)

// Connector is a tool set up for one data source.
type Connector struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Desc string `json:"desc,omitempty"` // what it reaches: the AI reads it to choose
	Tool string `json:"tool"`
	// Fixed: the configuration, the same for every call
	Fixed map[string]string `json:"fixed"`
	// Dynamic: the parameters each call sets (the AI decides them)
	Dynamic []string  `json:"dynamic"`
	Updated time.Time `json:"updated,omitzero"`
}

// connectorsPath is .codegen/connectors.json, or, when the folder's tools
// are Flow Studio's shared library (internal/library), the library's
// .codegen/tools/connectors.json, which every folder uses.
func connectorsPath(root string) string {
	tools := apphome.ProjectDir(root, "tools")
	if fi, err := os.Lstat(tools); err == nil && (fi.Mode()&os.ModeSymlink != 0 || fi.Mode()&os.ModeIrregular != 0) {
		return filepath.Join(tools, "connectors.json")
	}
	return apphome.ProjectDir(root, "connectors.json")
}

// connMu: every folder's saves of the connectors, which folders using the
// shared library share
var connMu sync.Mutex

// dynamicParam: a parameter that usually changes per call (a suggestion)
var dynamicParam = regexp.MustCompile(`(?i)(query|sql|statement|url|link|path|endpoint|search|filter|jql|expression|^q$|question|keyword)`)

// SuggestDynamic: the parameters of a tool the AI would usually decide.
func SuggestDynamic(names []string) []string {
	var out []string
	for _, n := range names {
		if dynamicParam.MatchString(n) {
			out = append(out, n)
		}
	}
	return out
}

func (h *Hub) loadConnectors(root string) []Connector {
	var out []Connector
	if b, err := os.ReadFile(connectorsPath(root)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	if out == nil {
		out = []Connector{}
	}
	return out
}

func (h *Hub) saveConnectors(root string, list []Connector) error {
	p := connectorsPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	b, _ := json.MarshalIndent(list, "", "  ")
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return fsutil.Replace(p+".tmp", p)
}

// Connectors lists the project's connectors.
func (h *Hub) Connectors() ([]Connector, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	return h.loadConnectors(root), nil
}

// SaveConnector adds or changes one (its id comes from its name the first
// time). Every parameter is fixed or decided per call; a required one must
// be one of the two.
func (h *Hub) SaveConnector(c Connector) (Connector, error) {
	root, err := h.need()
	if err != nil {
		return c, err
	}
	c.Name, c.Desc = strings.TrimSpace(c.Name), strings.TrimSpace(c.Desc)
	if c.Name == "" {
		return c, errors.New("name the connector")
	}
	e, err := h.connectorTool(c.Tool)
	if err != nil {
		return c, err
	}
	params := map[string]bool{}
	for _, p := range e.Params {
		params[p.Name] = true
	}
	fixed := map[string]string{}
	for k, v := range c.Fixed {
		if !params[k] {
			return c, fmt.Errorf("%s has no parameter %q", c.Tool, k)
		}
		if strings.TrimSpace(v) != "" && !slices.Contains(c.Dynamic, k) {
			fixed[k] = v
		}
	}
	var dyn []string
	for _, k := range c.Dynamic {
		if !params[k] {
			return c, fmt.Errorf("%s has no parameter %q", c.Tool, k)
		}
		if !slices.Contains(dyn, k) {
			dyn = append(dyn, k)
		}
	}
	for _, p := range e.Params {
		if p.Required && fixed[p.Name] == "" && !slices.Contains(dyn, p.Name) {
			return c, fmt.Errorf("%s is required: give it a value, or let the AI decide it", p.Name)
		}
	}
	c.Fixed, c.Dynamic, c.Updated = fixed, dyn, time.Now()
	connMu.Lock()
	defer connMu.Unlock()
	list := h.loadConnectors(root)
	if c.ID == "" {
		base := textutil.FirstNonEmpty(flow.Slug(c.Name), "connector")
		c.ID = base
		for n := 2; connectorIndex(list, c.ID) >= 0; n++ {
			c.ID = fmt.Sprintf("%s-%d", base, n)
		}
		list = append(list, c)
	} else if i := connectorIndex(list, c.ID); i >= 0 {
		list[i] = c
	} else {
		return c, fmt.Errorf("no connector %q", c.ID)
	}
	return c, h.saveConnectors(root, list)
}

func connectorIndex(list []Connector, id string) int {
	for i, c := range list {
		if c.ID == id {
			return i
		}
	}
	return -1
}

// DeleteConnector removes one.
func (h *Hub) DeleteConnector(id string) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	connMu.Lock()
	defer connMu.Unlock()
	list := h.loadConnectors(root)
	i := connectorIndex(list, id)
	if i < 0 {
		return fmt.Errorf("no connector %q", id)
	}
	return h.saveConnectors(root, append(list[:i], list[i+1:]...))
}

// UseConnector runs a connector with the values of its per-call
// parameters (the query, the link…); its fixed configuration and saved
// credentials do the rest. A value for a fixed parameter is refused.
func (h *Hub) UseConnector(ctx context.Context, id string, values map[string]string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	list := h.loadConnectors(root)
	i := connectorIndex(list, id)
	if i < 0 {
		return "", fmt.Errorf("no connector %q (they are listed on the Knowledge screen)", id)
	}
	c := list[i]
	e, err := h.connectorTool(c.Tool)
	if err != nil {
		return "", err
	}
	args := map[string]any{}
	for k, v := range c.Fixed {
		args[k] = v
	}
	for k, v := range values {
		if !slices.Contains(c.Dynamic, k) {
			return "", fmt.Errorf("%s is part of the connector's fixed configuration; a call sets only: %s", k, strings.Join(c.Dynamic, ", "))
		}
		if strings.TrimSpace(v) != "" {
			args[k] = v
		}
	}
	r, err := h.RunToolWith(e, args, h.connectorSecrets(c.ID, e), nil) // its own credentials first
	if err != nil {
		return "", err
	}
	if len(r.Problems) > 0 {
		return "", errors.New(strings.Join(r.Problems, "; "))
	}
	if !r.OK {
		return "", fmt.Errorf("%s did not run: %s", c.Name, textutil.FirstNonEmpty(r.Error, clipText(r.Output, 400)))
	}
	return h.Store.Redactor().String(r.Output), nil
}

// connectorsForTools: the connectors use_connector lists
func (h *Hub) connectorsForTools() []builtin.ConnectorInfo {
	root := h.Root()
	if root == "" {
		return nil
	}
	var out []builtin.ConnectorInfo
	for _, c := range h.loadConnectors(root) {
		out = append(out, builtin.ConnectorInfo{ID: c.ID, Name: c.Name, Desc: c.Desc, Dynamic: c.Dynamic})
	}
	return out
}

// connectorsText: the connectors a chat may use, for its prompt
func (h *Hub) connectorsText(root string, ids []string) string {
	var b strings.Builder
	for _, c := range h.loadConnectors(root) {
		if !slices.Contains(ids, c.ID) {
			continue
		}
		fmt.Fprintf(&b, "\n- tool %q — %s", "connector:"+c.ID, c.Name)
		if c.Desc != "" {
			fmt.Fprintf(&b, ": %s", c.Desc)
		}
		fmt.Fprintf(&b, ". args: %s (you decide them, e.g. the SQL or the link; its configuration and credentials are set and cannot be changed)", strings.Join(c.Dynamic, ", "))
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n\nCONNECTORS (live data sources; run one like the tools above, with only its args; its result becomes session data you can query with data.query):" + b.String()
}

// runChatConnector runs connector:<id> for a chat: the values it chose,
// its result saved as the message's data (indexed: a table is queried
// with data.query)
func (h *Hub) runChatConnector(ctx context.Context, d *chatData, c chatCall, n int) (chat.StepRun, string) {
	id := strings.TrimPrefix(c.Tool, "connector:")
	run := chat.StepRun{Tool: c.Tool, Args: c.Args, Title: "Connector " + id}
	if root := h.Root(); root != "" {
		if i := connectorIndex(h.loadConnectors(root), id); i >= 0 {
			run.Title = h.loadConnectors(root)[i].Name
		}
	}
	pub := func(status string) { d.h.Bus.Publish(chatStepEvent(d.s, run, status)) }
	pub("running")
	t0 := time.Now()
	out, err := h.UseConnector(ctx, id, c.args)
	run.DurationMS = time.Since(t0).Milliseconds()
	if err != nil {
		run.Error = err.Error()
		pub("failed")
		return run, run.Error
	}
	name := fmt.Sprintf("m%03d-%s.%s", n, flow.Slug("connector-"+id), textutil.ContentExt(out))
	if _, err := d.st.PutData(d.s.Flow, d.s.ID, chat.Data{Name: name, Step: c.Tool, Title: run.Title}, out); err == nil {
		run.Data = name
	}
	pub("done")
	return run, out
}

// ---- before an AI run: the connectors' connections and credentials ----

// ConnectorCheck is one connector, checked before an AI run that may use it.
type ConnectorCheck struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Ready bool   `json:"ready"`
	Note  string `json:"note,omitempty"` // what is wrong, or where its credentials come from
}

// PrepareConnectors checks the connectors an AI run may use before it
// starts: each one's tool is there and approved, and its credentials are
// got now, fresh (project secrets are read again; a missing or "ask" one is
// asked for now, not halfway through the run). A connector that is not
// ready is reported, so the AI is told rather than failing on it.
func (h *Hub) PrepareConnectors(ctx context.Context, ids []string) ([]ConnectorCheck, error) {
	if len(ids) == 0 {
		return []ConnectorCheck{}, nil
	}
	all, err := h.Connectors()
	if err != nil {
		return nil, err
	}
	exts, _ := h.Extensions()
	out := make([]ConnectorCheck, 0, len(ids))
	for _, id := range ids {
		ck := ConnectorCheck{ID: id, Name: id}
		var c *Connector
		for i := range all {
			if all[i].ID == id {
				c = &all[i]
			}
		}
		if c == nil {
			ck.Note = "this connector no longer exists"
			out = append(out, ck)
			continue
		}
		ck.Name = c.Name
		var e *extension.Extension
		for i := range exts {
			if exts[i].Name == c.Tool {
				e = &exts[i]
			}
		}
		switch {
		case e == nil:
			ck.Note = "its tool " + c.Tool + " is not in the project any more"
		case !e.Approved && e.Managed == nil:
			ck.Note = "its tool " + c.Tool + " is not approved"
		default:
			if _, err := h.resolveConnectorSecrets(ctx, c.ID, *e); err != nil {
				ck.Note = "its credentials could not be got: " + err.Error()
			} else {
				ck.Ready = true
				var via []string
				creds, _ := h.ConnectorCredentials(c.ID, "")
				for _, st := range creds {
					if !st.Optional {
						via = append(via, st.Name+" ("+st.Via+map[bool]string{true: ", its own", false: ""}[st.Own]+")")
					}
				}
				if len(via) > 0 {
					ck.Note = "credentials ready: " + strings.Join(via, ", ")
				}
			}
		}
		out = append(out, ck)
	}
	return out, nil
}

// notReadyText tells the AI which connectors cannot be used now ("" when
// all are ready).
func notReadyText(cks []ConnectorCheck) string {
	var l []string
	for _, c := range cks {
		if !c.Ready {
			l = append(l, fmt.Sprintf("- connector:%s (%s): %s", c.ID, c.Name, c.Note))
		}
	}
	if len(l) == 0 {
		return ""
	}
	return "\n\nNOT READY NOW (checked just before this answer): do not run these; tell the person what is missing instead:\n" + strings.Join(l, "\n")
}
