// Package builtin is Flow Studio's set of built-in agent tools: fast,
// workspace-confined file, search, edit, command and web operations,
// modelled on the editor tools agents expect (read a file, edit a file,
// search text, list a directory, …). They are compiled into the app, so no
// user can change them, and each is exposed as its own MCP tool by the
// agentbridge server, available to every workflow step and playground
// prompt.
//
// Results are plain text shaped for language models: line-numbered file
// reads, "path:line: text" search hits grouped by file, explicit
// truncation notices, and errors that say how to fix the call.
package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/fsutil"

	"workflowstudio/internal/storage"
)

// Tool is one built-in tool.
type Tool struct {
	Name     string         `json:"name"`
	Title    string         `json:"title"`
	Group    string         `json:"group"` // read | search | edit | execute | web | plan
	Desc     string         `json:"description"`
	Schema   map[string]any `json:"inputSchema"`
	ReadOnly bool           `json:"readOnly"`
	// OutputBy is the shape of the output when an argument has a given
	// value (argument → value → shape): fetch_webpage with format=json.
	// Flow designer metadata; never sent to the AI.
	OutputBy map[string]map[string]*flow.Schema `json:"outputBy,omitempty"`
	run      func(ctx context.Context, b *Box, a args) (string, error)
}

// Box holds the state the tools share for one app: the workspace they are
// confined to, the environment commands run with, background commands and
// the todo list.
type Box struct {
	mu       sync.Mutex
	root     string
	env      func() []string
	trash    string
	problems func(ctx context.Context) (string, string, error) // command, output, err
	procs    map[string]*proc
	nextProc int
	todos    map[string][]Todo // per workspace
	cwd      func() string     // run_command's folder when none is given (workspace-relative)
	secret   func(ctx context.Context, name string) (string, error)
	notify   func(title, message, link string) error
	ask      func(ctx context.Context, r AskRequest) (AskReply, error)
	guides   func() []GuidePage // app_guide's pages from the app (tools' guides)
	// knowledge: the knowledge bases search_knowledge searches
	knowledge func() []KnowledgeInfo
	// saveKnowledge: save_knowledge
	saveKnowledge func(ctx context.Context, a SaveKnowledgeArgs) (string, error)
	// knowledgeBuild: the builder's tools
	knowledgeBuild func(ctx context.Context, tool string, a map[string]any) (string, error)
	// connectors and useConnector: use_connector
	connectors   func() []ConnectorInfo
	useConnector func(ctx context.Context, id string, values map[string]string) (string, error)
	// specIndex: spec_index
	specIndex func(ctx context.Context, q SpecQuery) (string, error)
	// specReport: spec_report
	specReport func(ctx context.Context, r SpecReportArgs) (string, error)
	// specPropose: spec_propose_obsolete
	specPropose func(ctx context.Context, r SpecProposeArgs) (string, error)
	work        func(ctx context.Context, c WorkCall) (string, error)
	// catalogFn: find_tools
	catalogFn func() []CatalogTool
	// browse: browse_page
	browse func(ctx context.Context, url string, wait time.Duration) (BrowsedPage, error)
	// shot: page_screenshot
	shot func(ctx context.Context, url string, o ShotRequest) ([]byte, error)
	// deckStyles: the folder of a person's own presentation styles
	deckStyles func() string
	// snapshot: dashboard_snapshot
	snapshot func(ctx context.Context, a SnapshotArgs) (SnapshotResult, error)
	// data: dashboard_data
	data func(ctx context.Context, a DataArgs) (string, error)
	// design, edit: dashboard_design and dashboard_edit
	design func(ctx context.Context, a DesignArgs) (string, error)
	edit   func(ctx context.Context, a EditArgs) (string, error)
}

// Config wires a Box to the app.
type Config struct {
	Env      func() []string                                   // extra environment for commands
	Trash    string                                            // where delete_path moves things
	Problems func(ctx context.Context) (string, string, error) // build/compile for get_problems
	// DefaultCwd is where run_command runs when the call names no cwd
	// (workspace-relative; "" = the root), e.g. the Spec Kit project folder
	// of the step in progress.
	DefaultCwd func() string
	// Secret looks up a secret by name (session, environment, keychain, or
	// asking the user); the value must also be registered for redaction.
	Secret func(ctx context.Context, name string) (string, error)
	// Notify shows a desktop notification (and the app's own message).
	Notify func(title, message, link string) error
	// Ask shows multiple-choice questions to a person and waits for the
	// answers (ask_user); ErrNoAnswer when nobody answers in time.
	Ask func(ctx context.Context, r AskRequest) (AskReply, error)
	// Guides adds pages to app_guide: the guides of the project's tools.
	Guides func() []GuidePage
	// Knowledge lists the knowledge bases search_knowledge searches.
	Knowledge func() []KnowledgeInfo
	// SaveKnowledge saves notes and project files into a knowledge base
	// (made when new) and indexes it: save_knowledge.
	SaveKnowledge func(ctx context.Context, a SaveKnowledgeArgs) (string, error)
	// KnowledgeBuild runs one of the Knowledge Builder's tools
	// (knowledge_gather, knowledge_structure, knowledge_publish) with its
	// arguments as they came; it answers in JSON.
	KnowledgeBuild func(ctx context.Context, tool string, a map[string]any) (string, error)
	// Connectors lists the project's connectors; UseConnector runs one
	// with the values of its per-call parameters (use_connector).
	Connectors   func() []ConnectorInfo
	UseConnector func(ctx context.Context, id string, values map[string]string) (string, error)
	// SpecIndex reads a Spec Kit feature's documents by section (core
	// specindex.go): what spec_index answers
	SpecIndex func(ctx context.Context, q SpecQuery) (string, error)
	// SpecReport records an Implement run's report on one task (core
	// queue.go): what spec_report does
	SpecReport func(ctx context.Context, r SpecReportArgs) (string, error)
	// SpecPropose records the AI's proposal that a requirement is
	// superseded or obsolete, for a person to confirm (core harness.go)
	SpecPropose func(ctx context.Context, r SpecProposeArgs) (string, error)
	// Work answers work_record, code_map and propose_revision: a piece of
	// Spec workflow work in a chat (core workrecord.go)
	Work func(ctx context.Context, c WorkCall) (string, error)
	// Catalog lists every tool an agent can call (built-in, Flow Studio's
	// own and the project's) for find_tools; nil: the built-ins only.
	Catalog func() []CatalogTool
	// Browse reads a page of a site the person signed in to, read-only and
	// on their allowlist (browse_page); nil: not available.
	Browse func(ctx context.Context, url string, wait time.Duration) (BrowsedPage, error)
	// Shot takes a PNG of a page on this computer (page_screenshot); nil: not
	// available.
	Shot func(ctx context.Context, url string, o ShotRequest) ([]byte, error)
	// DeckStyles is the folder holding a person's own presentation styles
	// (one .json each, deckstyle.go); nil: the built-in styles only.
	DeckStyles func() string
	// Snapshot makes a file of one of the project's dashboards
	// (dashboard_snapshot); nil: not available.
	Snapshot func(ctx context.Context, a SnapshotArgs) (SnapshotResult, error)
	// DashboardData reads a dataset a dashboard reads, with its filters
	// (dashboard_data); nil: not available.
	DashboardData func(ctx context.Context, a DataArgs) (string, error)
	// DashboardDesign gives a dashboard's design and its data's shape, now
	// or as one of its runs left it (dashboard_design); nil: not available.
	DashboardDesign func(ctx context.Context, a DesignArgs) (string, error)
	// DashboardEdit saves a new design for a dashboard, keeping the old one
	// as a version (dashboard_edit); nil: not available.
	DashboardEdit func(ctx context.Context, a EditArgs) (string, error)
}

// New returns a Box.
func New(c Config) *Box {
	return &Box{env: c.Env, trash: c.Trash, problems: c.Problems, cwd: c.DefaultCwd, secret: c.Secret, notify: c.Notify, ask: c.Ask, guides: c.Guides, knowledge: c.Knowledge, saveKnowledge: c.SaveKnowledge, knowledgeBuild: c.KnowledgeBuild, connectors: c.Connectors, useConnector: c.UseConnector, specIndex: c.SpecIndex, specReport: c.SpecReport, specPropose: c.SpecPropose, work: c.Work, catalogFn: c.Catalog, browse: c.Browse, shot: c.Shot, deckStyles: c.DeckStyles, snapshot: c.Snapshot, data: c.DashboardData, design: c.DashboardDesign, edit: c.DashboardEdit, procs: map[string]*proc{}, todos: map[string][]Todo{}}
}

// SetRoot points the tools at a workspace.
func (b *Box) SetRoot(root string) { b.mu.Lock(); b.root = root; b.mu.Unlock() }

// Root is the current workspace.
func (b *Box) Root() string { b.mu.Lock(); defer b.mu.Unlock(); return b.root }

// Tools lists every built-in tool in a stable order.
func Tools() []Tool { return toolList }

// toolList is registry, read through a variable so that tools (find_tools)
// can list the registry without an initialization cycle.
var toolList []Tool

func init() { toolList = registry }

// Find looks a tool up by name.
func Find(name string) (Tool, bool) {
	for _, t := range toolList {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

// Call runs a tool by name with JSON-like arguments.
func (b *Box) Call(ctx context.Context, name string, raw map[string]any) (string, error) {
	t, ok := Find(name)
	if !ok {
		return "", fmt.Errorf("unknown built-in tool %q", name)
	}
	if b.Root() == "" {
		return "", errors.New("no workspace is open in Flow Studio")
	}
	if raw == nil {
		raw = map[string]any{}
	}
	return t.run(ctx, b, args(raw))
}

// --- arguments ---------------------------------------------------------------

type args map[string]any

func (a args) str(k string) string {
	switch v := a[k].(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func (a args) need(k string) (string, error) {
	v := a.str(k)
	if v == "" {
		return "", fmt.Errorf("argument %q is required", k)
	}
	return v, nil
}

func (a args) num(k string, def, lo, hi int) int {
	n := def
	switch v := a[k].(type) {
	case float64:
		n = int(v)
	case int:
		n = v
	case json.Number:
		if i, err := v.Int64(); err == nil {
			n = int(i)
		}
	case string:
		_, _ = fmt.Sscan(v, &n)
	}
	if n < lo {
		n = lo
	}
	if hi > 0 && n > hi {
		n = hi
	}
	return n
}

func (a args) flag(k string) bool {
	switch v := a[k].(type) {
	case bool:
		return v
	case string:
		return v == "true" || v == "1" || v == "yes"
	}
	return false
}

func (a args) strs(k string) []string {
	switch v := a[k].(type) {
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return v
	case string:
		if v == "" {
			return nil
		}
		var out []string
		for _, s := range strings.Split(v, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// --- workspace sandbox ------------------------------------------------------

// resolve maps a tool path (relative to the workspace, or absolute inside
// it) to an absolute path, refusing anything outside the workspace,
// including through symlinks.
func (b *Box) resolve(p string) (abs, rel string, err error) {
	root := b.Root()
	if root == "" {
		return "", "", errors.New("no workspace is open")
	}
	p = strings.TrimSpace(p)
	if p == "" || p == "." || p == "/" {
		p = "."
	}
	cand := fsutil.Under(root, p)
	realRoot, _ := filepath.EvalSymlinks(root)
	if realRoot == "" {
		realRoot = root
	}
	check := cand
	// for a path that does not exist yet, check its nearest existing parent
	for {
		if _, err := os.Lstat(check); err == nil {
			break
		}
		parent := filepath.Dir(check)
		if parent == check {
			break
		}
		check = parent
	}
	real, err := filepath.EvalSymlinks(check)
	if err != nil {
		real = check
	}
	if !within(realRoot, real) && !within(root, cand) {
		return "", "", fmt.Errorf("%s is outside the workspace; use a path relative to the workspace root", p)
	}
	// Flow Studio's files kept on this computer: .codegen is a link to its
	// own folder (internal/storage), which counts as inside the workspace
	inData := false
	if within(filepath.Join(root, storage.Name), cand) {
		for _, t := range storage.KeptDirs(root) {
			rt, err := filepath.EvalSymlinks(t)
			if err != nil {
				rt = t
			}
			inData = inData || within(rt, real)
		}
	}
	if !within(realRoot, real) && !inData {
		return "", "", fmt.Errorf("%s resolves (through a symlink) outside the workspace", p)
	}
	r, _ := filepath.Rel(root, cand)
	return cand, filepath.ToSlash(r), nil
}

func within(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// --- small helpers ------------------------------------------------------------

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func human(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func p(typ, desc string) map[string]any { return map[string]any{"type": typ, "description": desc} }

func arr(item map[string]any, desc string) map[string]any {
	return map[string]any{"type": "array", "items": item, "description": desc}
}

// Close stops background commands.
func (b *Box) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, pr := range b.procs {
		pr.cancel()
	}
}

var _ = time.Now
