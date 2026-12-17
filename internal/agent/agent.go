// Package agent drives AI coding CLIs (Claude Code, GitHub Copilot CLI) as
// child processes and normalizes what they print into Events. The app never
// stores CLI credentials: children inherit the user's environment and the
// CLIs' own logins, plus at most a token held in memory for this session.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/storage"
)

// Event is a normalized agent event. Types:
//
//	model.request  input_tokens, cached_tokens, model
//	model.response output_tokens, stop_reason, text?
//	model.delta    text (streamed partial text, copilot)
//	tool.call      tool, args, id
//	tool.result    tool, ok, id, output, duration_ms
//	run.usage      cost_usd, premium_requests, input_tokens, output_tokens
//	agent.log      line (stderr / unparsed output)
type Event struct {
	Type    string
	Summary string
	Data    map[string]any
}

// Int reads a numeric field from Data: a number decoded from JSON, an int,
// or a json.Number; 0 when it is missing or not a number.
func (e Event) Int(k string) int {
	switch v := e.Data[k].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case json.Number:
		i, _ := v.Int64()
		return int(i)
	}
	return 0
}

// Request is one agent invocation.
type Request struct {
	Purpose string // step | generate | test
	Step    string // workflow step id, e.g. "specify"
	Prompt  string
	Dir     string // working directory (the workspace, or the Spec Kit project folder in it)
	// AddDirs are more folders the agent may read and write (the workspace
	// when Dir is a project folder inside it).
	AddDirs []string
	// ReadDirs are folders the agent may read but should not change (a
	// conversation's connected sources outside the project). Copilot
	// otherwise refuses to read them in -p mode, with nobody to ask.
	ReadDirs []string
	Model    string   // optional model override
	Env      []string // extra KEY=VALUE pairs (session token, bridge address)
	// MCPConfig is a path to an MCP config JSON naming the agentbridge server.
	MCPConfig  string
	AllowTools []string
	// Interactive: a person is watching (the Playground) and answers
	// permission questions in the app. Copilot then lets the hook decide
	// about paths outside the project too, instead of refusing them, and
	// asks about edits outside it (see Copilot.argsWith).
	Interactive bool
	// SessionID names the AI conversation (a UUID the caller makes). With
	// Resume it is an earlier conversation to continue: the AI still has
	// everything said in it (gathered context, answers), so the prompt is
	// only the new question. Without Resume it names the new conversation,
	// so it can be continued later.
	SessionID string
	Resume    bool
	// ReadOnly: the agent may read and answer, not edit files or run
	// commands (a Chatflow's chat: what it may do runs as the Chatflow's
	// own steps).
	ReadOnly bool
	// AskPermission asks the person in the app whether the agent may use a
	// tool (Copilot hosted through its SDK, in an interactive run); agentID
	// scopes "allow for this run". AutoAllow says which calls need no
	// question (Flow Studio's own tools, edits inside the run's folders).
	AskPermission func(ctx context.Context, agentID, tool string, input map[string]any) (allow bool, message string)
	AutoAllow     func(tool string, input map[string]any) bool
	// AskUser puts the agent's question to the person (choices, or their
	// own words when freeform); it returns the answer and whether it was
	// typed rather than chosen.
	AskUser func(ctx context.Context, question string, choices []string, freeform bool) (answer string, typed bool, err error)
	// Hints are used only by the mock driver to decide which extension to call.
	Hints []ToolHint
}

// ToolHint names an extension a test expects the agent to call.
type ToolHint struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

// Result is the outcome of a run.
type Result struct {
	Text            string
	Model           string
	CostUSD         float64
	PremiumRequests int
	ExitCode        int
	SessionID       string // the conversation it ran in ("" when the CLI cannot name one)
	// UsageSoFar: the usage it reported (tokens, premium requests, cost)
	// is the conversation's so far, not this run's (Copilot reports a
	// resumed session's totals)
	UsageSoFar bool
}

// Status describes whether a driver can run on this machine.
type Status struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
	Problem   string `json:"problem,omitempty"`
	Billing   string `json:"billing"` // usd | premium | none
}

// Driver runs one agent CLI.
type Driver interface {
	Name() string
	Status(ctx context.Context) Status
	Run(ctx context.Context, req Request, emit func(Event)) (Result, error)
}

// ErrNotInstalled is returned when the CLI binary is not on PATH.
var ErrNotInstalled = errors.New("agent CLI not found on PATH")

// Registry holds the available drivers by name.
type Registry struct{ m map[string]Driver }

// NewRegistry returns a registry with Claude, Copilot and the mock.
func NewRegistry() *Registry {
	r := &Registry{m: map[string]Driver{}}
	r.Add(NewClaude())
	r.Add(NewCopilot())
	r.Add(NewMock())
	return r
}

// Add registers d (replacing any driver of the same name).
func (r *Registry) Add(d Driver) { r.m[d.Name()] = d }

// Get looks up a driver.
func (r *Registry) Get(name string) (Driver, error) {
	if d, ok := r.m[name]; ok {
		return d, nil
	}
	return nil, fmt.Errorf("unknown agent %q", name)
}

// Names lists registered driver names.
func (r *Registry) Names() []string {
	var n []string
	for k := range r.m {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

func findBinary(names ...string) (string, error) {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p, nil
		}
	}
	return "", ErrNotInstalled
}

// versions caches `--version` answers by binary path, size and mtime, so
// asking again (every Info) starts no process until the binary changes.
var versions sync.Map

type cachedOnlyKey struct{}

// CachedOnly makes Status answer from the version cache only: a binary not
// asked yet gets no version, and NeedsProbe says so (core.Hub.Info).
func CachedOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, cachedOnlyKey{}, true)
}

func versionKey(bin string) string {
	fi, err := os.Stat(bin)
	if err != nil {
		return bin
	}
	return fmt.Sprintf("%s|%d|%d", bin, fi.Size(), fi.ModTime().UnixNano())
}

// NeedsProbe reports whether bin's version has not been asked yet.
func NeedsProbe(bin string) bool {
	_, ok := versions.Load(versionKey(bin))
	return !ok
}

func version(ctx context.Context, bin string) string {
	key := versionKey(bin)
	if v, ok := versions.Load(key); ok {
		return v.(string)
	}
	if ctx.Value(cachedOnlyKey{}) != nil {
		return ""
	}
	out, err := procutil.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		if ctx.Err() == nil { // a timeout is asked again next time
			versions.Store(key, "")
		}
		return ""
	}
	s := strings.TrimSpace(string(out))
	if i := strings.IndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	versions.Store(key, s)
	return s
}

func short(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// toolTarget picks the most useful argument to show next to a tool name.
func toolTarget(args map[string]any) string {
	for _, k := range []string{"file_path", "path", "pattern", "command", "name", "url", "query"} {
		if v, ok := args[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

// WithKeptFolders adds, to the folders the agent may use, where its
// folders' Flow Studio files are kept when they are kept on this computer:
// .codegen is then a link into ~/.flowwright/projects (internal/storage),
// and an agent that checks the real path of a file would otherwise refuse
// the skills, rules, tools and run files there.
func WithKeptFolders(req Request) Request {
	dirs := append([]string{}, req.AddDirs...)
	seen := map[string]bool{}
	for _, d := range dirs {
		seen[filepath.Clean(d)] = true
	}
	for _, d := range append([]string{req.Dir}, req.AddDirs...) {
		if d == "" {
			continue
		}
		for _, t := range storage.KeptDirs(d) { // its own folder, and the shared library's
			if !seen[t] {
				seen[t] = true
				dirs = append(dirs, t)
			}
		}
	}
	req.AddDirs = dirs
	return req
}
