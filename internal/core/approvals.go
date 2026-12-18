package core

// Approvals: fewer permission prompts in conversations (Ask AI, Flows ›
// Start), without giving up the ones that matter.
//
//   - A conversation's permission mode decides what needs no question:
//     "ask" asks for everything without standing permission (as before);
//     "reads" (the default) lets reading and, when the conversation's Web
//     access is on, the web through, and asks before changes and commands;
//     "all" lets everything through, except changes to files outside the
//     project.
//   - Web access off denies web tools without asking.
//   - "Allow in this conversation" is remembered for every later message of
//     the conversation (its runs share a key: the first run's id), not only
//     the agent process that asked.
//   - "Always allow in this project" saves a rule (.codegen/permissions.json),
//     for any use of a tool or narrowed to a host, a command's start or a
//     folder. Every run in the project follows the rules; Settings ›
//     Approvals lists them and removes them.

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/fsutil"
)

// Permission modes of a conversation.
const (
	PermAsk   = "ask"
	PermReads = "reads"
	PermAll   = "all"
)

// convPolicy is what one conversation's runs may do without asking.
type convPolicy struct {
	conv string // the conversation's key: its first run's id
	mode string
	web  bool
}

var (
	webToolRE  = regexp.MustCompile(`(?i)^(WebFetch|WebSearch|fetch_webpage|html_extract|web_fetch|web_search|url)$`)
	readToolRE = regexp.MustCompile(`(?i)^(Read|Glob|Grep|LS|NotebookRead|TodoWrite|TodoRead|view|read|read_file|glob|grep|ls|list_directory|file_search|text_search|read_outline|read_symbol|read_document|secret_scan|validate_data|data_diff|search|find)$`)
	editToolRE = regexp.MustCompile(`(?i)^(Write|Edit|MultiEdit|NotebookEdit|create_file|edit_file|apply_edits|delete_path|move_path|write|create|edit|str_replace_editor)$`)
	cmdToolRE  = regexp.MustCompile(`(?i)^(Bash|run_command|shell|powershell|.*_shell)$`)
)

// permKind: "web", "read", "edit", "command" or "" (another tool)
func permKind(tool string) string {
	switch {
	case webToolRE.MatchString(tool):
		return "web"
	case readToolRE.MatchString(tool):
		return "read"
	case editToolRE.MatchString(tool):
		return "edit"
	case cmdToolRE.MatchString(tool):
		return "command"
	}
	return ""
}

// setConvPolicy registers a conversation run's policy. The conversation is
// the one of the run it continues (its first parent), or a new one.
func (h *Hub) setConvPolicy(runID string, parents []string, mode string, web *bool) {
	switch mode {
	case PermAsk, PermReads, PermAll:
	default:
		mode = PermReads
	}
	p := convPolicy{conv: runID, mode: mode, web: web == nil || *web}
	h.perms.mu.Lock()
	defer h.perms.mu.Unlock()
	if h.perms.policy == nil {
		h.perms.policy = map[string]convPolicy{}
	}
	if len(parents) > 0 {
		p.conv = parents[0]
		if q, ok := h.perms.policy[parents[0]]; ok {
			p.conv = q.conv
		}
	}
	h.perms.policy[runID] = p
}

// policyOf is the policy of the run asking (none for flows and workflows).
func (h *Hub) policyOf(ctx context.Context) (convPolicy, bool) {
	id, _ := ctx.Value(permRunKey{}).(string) // tests name the run
	if id == "" {
		a := h.runOf(ctx)
		if a == nil {
			return convPolicy{}, false
		}
		id = a.Session.ID
	}
	h.perms.mu.Lock()
	defer h.perms.mu.Unlock()
	p, ok := h.perms.policy[id]
	return p, ok
}

// permRunKey names the run asking, where the context cannot tell (tests)
type permRunKey struct{}

// decidePolicy answers without asking when the conversation's mode, its
// Web access, its earlier answers or the project's rules settle it.
// ok=false: ask the person.
func (h *Hub) decidePolicy(ctx context.Context, req extension.PermissionRequest) (extension.PermissionAnswer, bool) {
	if unapproved(req.Input) { // a tool's changed, unapproved version: always the person's call
		return extension.PermissionAnswer{}, false
	}
	kind := permKind(req.Tool)
	if p, has := h.policyOf(ctx); has {
		if kind == "web" && !p.web {
			return extension.PermissionAnswer{Message: "Web access is off for this conversation: " + req.Tool + " was not run. Answer from the project and the connected sources, or say that the web is needed."}, true
		}
		h.perms.mu.Lock()
		conv := h.perms.convAllowed[p.conv][req.Tool]
		h.perms.mu.Unlock()
		if conv {
			return extension.PermissionAnswer{Allow: true}, true
		}
		switch p.mode {
		case PermReads:
			if kind == "web" || kind == "read" {
				return extension.PermissionAnswer{Allow: true}, true
			}
		case PermAll: // known kinds and connected (MCP) tools; edits only inside the project
			if (kind != "" && kind != "edit") || strings.HasPrefix(req.Tool, "mcp__") || (kind == "edit" && h.insideProject(permTarget(req.Input))) {
				return extension.PermissionAnswer{Allow: true}, true
			}
		}
	}
	if h.projectAllows(req.Tool, req.Input) || kind == "command" && h.sliceLoopAllows(ctx, req.Input) {
		return extension.PermissionAnswer{Allow: true}, true
	}
	return extension.PermissionAnswer{}, false
}

// unapproved: the request runs a tool version nobody approved yet
func unapproved(in map[string]any) bool { b, _ := in["unapproved"].(bool); return b }

// insideProject: a path in the project (relative paths are)
func (h *Hub) insideProject(p string) bool {
	root, err := h.need()
	if err != nil || strings.TrimSpace(p) == "" {
		return false
	}
	rel, err := filepath.Rel(root, fsutil.Under(root, p))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// allowInConversation remembers "allow in this conversation" for the run
// asking; false when it is not part of a conversation.
func (h *Hub) allowInConversation(ctx context.Context, tool string) bool {
	p, has := h.policyOf(ctx)
	if !has {
		return false
	}
	h.perms.mu.Lock()
	defer h.perms.mu.Unlock()
	if h.perms.convAllowed == nil {
		h.perms.convAllowed = map[string]map[string]bool{}
	}
	if h.perms.convAllowed[p.conv] == nil {
		h.perms.convAllowed[p.conv] = map[string]bool{}
	}
	h.perms.convAllowed[p.conv][tool] = true
	return true
}

// --- the project's rules ------------------------------------------------------------------

// PermissionRule always allows a tool in the project: any use of it, or only
// a host (web), the start of a command, or a folder (files).
type PermissionRule struct {
	Tool  string `json:"tool"`
	Match string `json:"match,omitempty"` // "" = any use
	Kind  string `json:"kind,omitempty"`  // host | prefix
	Added string `json:"added,omitempty"`
	// Sig ties the rule to this computer and project: permissions.json can
	// be committed with a repository or written by an AI's file tools, so
	// a rule only counts when it was saved here, by a person.
	Sig string `json:"sig,omitempty"`
	// Off: the rule came from somewhere else (no valid Sig) and is not used.
	Off bool `json:"off,omitempty"`
}

func (r PermissionRule) signData(root string) string {
	return root + "\x00" + strings.ToLower(r.Tool) + "\x00" + r.Match + "\x00" + r.Kind
}

// PermissionScope is the narrower rule a prompt offers for a request.
type PermissionScope struct {
	Match string `json:"match"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// scopeOf suggests the narrow rule for a request: the URL's host, a
// command's first two words, a file's folder.
func scopeOf(tool string, in map[string]any) *PermissionScope {
	t := strings.TrimSpace(permTarget(in))
	if t == "" {
		return nil
	}
	if u, err := url.Parse(t); err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") {
		return &PermissionScope{Match: u.Hostname(), Kind: "host", Label: "only " + u.Hostname()}
	}
	switch permKind(tool) {
	case "command":
		f := strings.Fields(t)
		if len(f) > 2 {
			f = f[:2]
		}
		m := strings.Join(f, " ")
		return &PermissionScope{Match: m, Kind: "prefix", Label: "only commands starting “" + m + "”"}
	case "edit", "read":
		// Slashed on every system: agents give paths with / on Windows
		// too, and a rule saved with \ never matched them.
		d := path.Dir(filepath.ToSlash(t))
		if d == "." || d == "/" {
			return nil
		}
		return &PermissionScope{Match: d + "/", Kind: "prefix", Label: "only in " + d + "/"}
	}
	return nil
}

func (r PermissionRule) allows(tool string, in map[string]any) bool {
	if !strings.EqualFold(r.Tool, tool) {
		return false
	}
	if r.Match == "" {
		return true
	}
	t := strings.TrimSpace(permTarget(in))
	if r.Kind == "host" {
		u, err := url.Parse(t)
		if err != nil {
			return false
		}
		host := strings.ToLower(u.Hostname())
		m := strings.ToLower(r.Match)
		return host == m || strings.HasSuffix(host, "."+m)
	}
	if k := permKind(tool); k == "edit" || k == "read" {
		return strings.HasPrefix(filepath.ToSlash(t), filepath.ToSlash(r.Match))
	}
	return strings.HasPrefix(t, r.Match)
}

func (h *Hub) permissionsFile() (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	return apphome.ProjectDir(root, "permissions.json"), nil
}

// ProjectPermissions are the project's "always allow" rules.
func (h *Hub) ProjectPermissions() ([]PermissionRule, error) {
	f, err := h.permissionsFile()
	if err != nil {
		return nil, err
	}
	var d struct {
		Allow []PermissionRule `json:"allow"`
	}
	b, err := os.ReadFile(f)
	if errors.Is(err, os.ErrNotExist) {
		return []PermissionRule{}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, errors.New(apphome.ProjectDirName + "/permissions.json is not valid JSON: " + err.Error())
	}
	if d.Allow == nil {
		d.Allow = []PermissionRule{}
	}
	root, _ := h.need()
	for i := range d.Allow {
		d.Allow[i].Off = !extension.SignedHere(d.Allow[i].signData(root), d.Allow[i].Sig)
	}
	return d.Allow, nil
}

func (h *Hub) saveProjectPermissions(rules []PermissionRule) error {
	f, err := h.permissionsFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	for i := range rules {
		rules[i].Off = false // worked out again when read
	}
	b, _ := json.MarshalIndent(map[string]any{"allow": rules}, "", "  ")
	return os.WriteFile(f, append(b, '\n'), 0o600)
}

// addProjectPermission saves an "always allow" rule (a rule already there
// is not added twice).
func (h *Hub) addProjectPermission(r PermissionRule) error {
	r.Tool = strings.TrimSpace(r.Tool)
	if r.Tool == "" {
		return errors.New("which tool?")
	}
	if r.Match == "" {
		r.Kind = ""
	}
	h.perms.mu.Lock()
	defer h.perms.mu.Unlock()
	rules, err := h.ProjectPermissions()
	if err != nil {
		return err
	}
	for i, x := range rules {
		if strings.EqualFold(x.Tool, r.Tool) && x.Match == r.Match {
			if !x.Off {
				return nil
			}
			// the same rule from elsewhere: saving it here makes it count
			rules = append(rules[:i], rules[i+1:]...)
			break
		}
	}
	root, err := h.need()
	if err != nil {
		return err
	}
	r.Added = time.Now().Format(time.RFC3339)
	r.Sig = extension.Sign(r.signData(root))
	return h.saveProjectPermissions(append(rules, r))
}

// removeProjectPermission removes the rule for tool and match.
func (h *Hub) removeProjectPermission(tool, match string) error {
	h.perms.mu.Lock()
	defer h.perms.mu.Unlock()
	rules, err := h.ProjectPermissions()
	if err != nil {
		return err
	}
	out := rules[:0]
	for _, x := range rules {
		if !(strings.EqualFold(x.Tool, tool) && x.Match == match) {
			out = append(out, x)
		}
	}
	return h.saveProjectPermissions(out)
}

func (h *Hub) projectAllows(tool string, in map[string]any) bool {
	rules, err := h.ProjectPermissions()
	if err != nil {
		return false
	}
	for _, r := range rules {
		if !r.Off && r.allows(tool, in) {
			return true
		}
	}
	return false
}
