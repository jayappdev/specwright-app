package extension

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/mcpclient"
	"workflowstudio/internal/safeenv"
)

// KindMCP is the Extension.Kind of a tool an MCP server offers. Workflow
// Studio starts the server itself for each call, so the agent CLI never
// loads an MCP server: the tool reaches the agent through the bridge, the
// Copilot extension and the tool command like any project tool.
const KindMCP = "mcp"

// MCPServer is an MCP server program: one found in an MCP configuration
// file, or one you added by its command.
type MCPServer struct {
	Name    string `json:"name"`
	Command string `json:"command"` // the program and its arguments, as a tool's command
	// Env names the environment variables it needs. Values are never
	// copied from a configuration file: each is a secret, filled in from
	// this session, the keychain or your environment like any tool's.
	Env []Secret `json:"env"`
	// Source is where it was found (".mcp.json", "Copilot CLI", …), or
	// "this project" for one already imported.
	Source string `json:"source"`
	// Remote is set for a server reached over HTTP, which cannot be
	// imported yet (only programs that talk over standard input and output).
	Remote string `json:"remote,omitempty"`
	// Imported: its tools are project tools (Tools); Changed: its command
	// or files changed since, so its tools need approving again.
	Imported bool     `json:"imported"`
	Changed  bool     `json:"changed,omitempty"`
	Tools    []string `json:"tools"`
}

// mcpConfigs are the MCP configuration files read for servers, project
// ones first. Each maps a server name to {command, args, env, type, url}.
func mcpConfigs(root string) []struct{ path, label, key string } {
	var out []struct{ path, label, key string }
	add := func(p, label, key string) { out = append(out, struct{ path, label, key string }{p, label, key}) }
	if root != "" {
		add(filepath.Join(root, ".mcp.json"), ".mcp.json", "mcpServers")
		add(filepath.Join(root, ".vscode", "mcp.json"), ".vscode/mcp.json", "servers")
	}
	if h := CopilotHome(); h != "" {
		add(filepath.Join(h, "mcp-config.json"), "Copilot CLI", "mcpServers")
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(filepath.Join(home, ".claude.json"), "Claude Code", "mcpServers")
		switch runtime.GOOS {
		case "darwin":
			add(filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json"), "Claude Desktop", "mcpServers")
		case "windows":
			if a := os.Getenv("APPDATA"); a != "" {
				add(filepath.Join(a, "Claude", "claude_desktop_config.json"), "Claude Desktop", "mcpServers")
			}
		default:
			add(filepath.Join(home, ".config", "Claude", "claude_desktop_config.json"), "Claude Desktop", "mcpServers")
		}
	}
	return out
}

type mcpEntry struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
}

// maxMCPConfig: a configuration file larger than this is skipped
// (~/.claude.json holds a history and can grow).
const maxMCPConfig = 32 << 20

// FindMCPServers lists the MCP servers in the configuration files of the
// project (root) and of your agent CLIs. A name found twice keeps the
// first (the project's).
func FindMCPServers(root string) []MCPServer {
	var out []MCPServer
	seen := map[string]bool{}
	for _, c := range mcpConfigs(root) {
		fi, err := os.Stat(c.path)
		if err != nil || fi.Size() > maxMCPConfig {
			continue
		}
		b, err := os.ReadFile(c.path)
		if err != nil {
			continue
		}
		var doc map[string]json.RawMessage
		if json.Unmarshal(b, &doc) != nil {
			continue
		}
		var groups []map[string]mcpEntry
		var top map[string]mcpEntry
		if json.Unmarshal(doc[c.key], &top) == nil {
			groups = append(groups, top)
		}
		if c.label == "Claude Code" && root != "" { // its per-project servers
			var projects map[string]struct {
				MCPServers map[string]mcpEntry `json:"mcpServers"`
			}
			if json.Unmarshal(doc["projects"], &projects) == nil {
				for dir, p := range projects {
					if sameDir(dir, root) {
						groups = append([]map[string]mcpEntry{p.MCPServers}, groups...)
					}
				}
			}
		}
		for _, g := range groups {
			names := make([]string, 0, len(g))
			for n := range g {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				name := sanitizeName(n)
				if seen[name] {
					continue
				}
				seen[name] = true
				out = append(out, mcpServerOf(name, c.label, g[n]))
			}
		}
	}
	return out
}

func sameDir(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// varRE finds ${NAME}, ${env:NAME} and ${input:NAME} in a configured value.
var varRE = regexp.MustCompile(`\$\{(?:env:|input:)?([A-Za-z_][A-Za-z0-9_.-]*)\}`)

func mcpServerOf(name, source string, e mcpEntry) MCPServer {
	s := MCPServer{Name: name, Source: source, Env: []Secret{}, Tools: []string{}}
	if e.Command == "" || e.Type == "http" || e.Type == "sse" || e.Type == "streamable-http" {
		s.Remote = e.URL
		if s.Remote == "" {
			s.Remote = "(no command)"
		}
		return s
	}
	words := []string{e.Command}
	for _, a := range e.Args {
		// the project's folder is where the server runs
		a = strings.ReplaceAll(a, "${workspaceFolder}", ".")
		words = append(words, a)
	}
	s.Command = JoinWords(words)
	keys := make([]string, 0, len(e.Env))
	for k := range e.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		sec := Secret{Name: k, Desc: "Environment variable " + k + " of the MCP server " + name}
		// a value that names another variable reads that one
		if m := varRE.FindStringSubmatch(e.Env[k]); m != nil && m[0] == strings.TrimSpace(e.Env[k]) && m[1] != k {
			sec.Env = m[1]
		}
		s.Env = append(s.Env, sec)
	}
	return s
}

// ValidMCPServer checks a server you add by hand.
func ValidMCPServer(s MCPServer) error {
	if !NameRE.MatchString(s.Name) {
		return errors.New("the server's name must start with a letter and use lowercase letters, digits, - and _ (max 40)")
	}
	if s.Remote != "" {
		return errors.New("only MCP servers that run as a program (standard input and output) can be imported; servers reached over HTTP are not supported yet")
	}
	if len(SplitWords(s.Command)) == 0 {
		return errors.New("give the command that starts the server")
	}
	for _, e := range s.Env {
		if !envNameRE.MatchString(e.Name) || (e.Env != "" && !envNameRE.MatchString(e.Env)) {
			return fmt.Errorf("%q is not an environment variable name", e.Name)
		}
	}
	return nil
}

var envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// MCPStartTimeout bounds starting a server and its handshake (npx may
// download the package first).
const MCPStartTimeout = 90 * time.Second

// mcpServerEnv is the environment a server runs with: yours without
// secrets (safeenv), Workflow Studio's (proxy, registries, places), and
// the secrets it declares.
func mcpServerEnv(root string, decl []Secret, secrets map[string]string, extraEnv []string) []string {
	env := append(safeenv.Clean(os.Environ()), extraEnv...)
	env = append(env, WorkspaceEnv+"="+root)
	for _, s := range decl {
		if v, ok := secrets[s.Name]; ok {
			env = append(env, s.Name+"="+v)
		}
	}
	return env
}

// MCPServerArgv is the program a server's command runs, its own files
// (under Workflow Studio's folder) made absolute.
func MCPServerArgv(root, command string) []string {
	return Anchor(root, SplitWords(command))
}

// DiscoverMCPTools starts the server and lists its tools.
func DiscoverMCPTools(ctx context.Context, root string, s MCPServer, secrets map[string]string, extraEnv []string) ([]mcpclient.Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, MCPStartTimeout)
	defer cancel()
	c, err := mcpclient.Start(ctx, mcpclient.Server{Argv: MCPServerArgv(root, s.Command), Dir: root, Env: mcpServerEnv(root, s.Env, secrets, extraEnv)})
	if err != nil {
		return nil, fmt.Errorf("starting the MCP server %s: %v", s.Name, err)
	}
	defer c.Close()
	tools, err := c.ListTools(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the tools of %s: %v", s.Name, err)
	}
	return tools, nil
}

// MCPToolExtensions turns a server's tools into approved project tools.
// taken are names already used; a clashing name gets the server's name in
// front.
func MCPToolExtensions(root string, s MCPServer, defs []mcpclient.Tool, taken map[string]bool) []Extension {
	tree := mcpTree(root, s.Command)
	var out []Extension
	for _, d := range defs {
		desc := d.Description
		if desc == "" {
			desc = d.Title
		}
		e := Extension{Name: copilotToolName(s.Name, d.Name, taken), Desc: desc, Kind: KindMCP, Scope: "project", Status: "untested",
			Params: jsonSchemaParams(d.InputSchema), Secrets: append([]Secret{}, s.Env...), Perms: []string{"runs the MCP server " + s.Name},
			Command: s.Command, Entry: s.Name, Tool: d.Name, Tree: tree, Revision: 1, Approved: true, ApprovedAt: time.Now()}
		if e.Params == nil {
			e.Params = []Param{}
		}
		e.Hash = e.Fingerprint()
		taken[e.Name] = true
		out = append(out, e)
	}
	return out
}

// mcpTree fingerprints the local program files a server's command runs
// (a script or program: node server/index.js, python tools/srv.py), so a
// changed server needs approving again. Inside the workspace the whole
// folder of that file is covered (a server's other modules), unless the
// folder is the workspace itself; outside it, the file alone. Folders and
// data files the server is only given to work on are not covered (their
// changes are not changes to the server), nor is a server run from a
// package (npx, uvx): its command names the package and its version.
func mcpTree(root, command string) string {
	h := sha256.New()
	for i, w := range SplitWords(command) {
		if k := strings.Index(w, "="); k > 0 && strings.HasPrefix(w, "-") {
			w = w[k+1:]
		}
		if w == "" || (i > 0 && !programExt[strings.ToLower(filepath.Ext(w))]) {
			continue
		}
		p := w
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, filepath.FromSlash(p))
		}
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		dir := filepath.Dir(p)
		rel, rerr := filepath.Rel(root, dir)
		inside := rerr == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
		fmt.Fprintf(h, "%s\x00", w)
		if !inside {
			if b, err := os.ReadFile(p); err == nil {
				fmt.Fprintf(h, "%d\x00", len(b))
				h.Write(b)
			}
			continue
		}
		_ = walkCopilotExt(dir, func(rel string, info fs.FileInfo) error {
			if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
				fmt.Fprintf(h, "%s\x00%d\x00", rel, len(b))
				h.Write(b)
			}
			return nil
		})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// programExt are the file kinds a server's command runs as its program.
var programExt = map[string]bool{".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".mts": true, ".py": true, ".jar": true,
	".sh": true, ".ps1": true, ".bat": true, ".cmd": true, ".rb": true, ".pl": true, ".php": true, ".exe": true, ".dll": true, ".go": true}

// execMCP runs one tool of an MCP server: the server is started, asked
// for the tool, and stopped.
func execMCP(ctx context.Context, root string, e Extension, args map[string]any, secrets map[string]string, extraEnv []string, timeout time.Duration) RunResult {
	argv := MCPServerArgv(root, e.Command)
	res := RunResult{Command: e.Command + "  ⟶ " + e.Tool, Argv: argv}
	if len(argv) == 0 {
		res.Error = "the MCP server has no command"
		return res
	}
	if args == nil {
		args = map[string]any{}
	}
	start := time.Now()
	defer func() { res.DurationMS = time.Since(start).Milliseconds() }()
	// starting the server has its own allowance: the tool's timeout is
	// for the call
	sctx, cancel := context.WithTimeout(ctx, MCPStartTimeout)
	defer cancel()
	c, err := mcpclient.Start(sctx, mcpclient.Server{Argv: argv, Dir: root, Env: mcpServerEnv(root, e.Secrets, secrets, extraEnv)})
	if err != nil {
		res.Error = "starting the MCP server " + e.Entry + ": " + err.Error()
		res.ExitCode = 1
		return res
	}
	defer c.Close()
	cctx, ccancel := context.WithTimeout(ctx, timeout)
	defer ccancel()
	r, err := c.CallTool(cctx, e.Tool, args)
	switch {
	case cctx.Err() == context.DeadlineExceeded:
		res.Error, res.ExitCode = fmt.Sprintf("timed out after %s", timeout), 1
		return res
	case err != nil:
		res.Error, res.ExitCode = err.Error(), 1
		return res
	}
	out := r.Text
	if len(out) > MaxToolOutput {
		out, res.Truncated = out[:MaxToolOutput], true
	}
	res.Output = strings.TrimRight(out, "\n")
	res.OK = !r.IsError
	if r.IsError {
		res.ExitCode = 1
	}
	return res
}

// PutMCPTools replaces the saved tools of one server with tools, keeping
// what you refined by hand (parameters, output, tests, guide).
func (s *Store) PutMCPTools(server string, tools []Extension) error {
	storeMu.Lock()
	defer storeMu.Unlock()
	exts, err := s.read()
	if err != nil {
		return err
	}
	keep := exts[:0]
	refined := map[string]Extension{}
	for _, e := range exts {
		if !(e.Kind == KindMCP && e.Entry == server) {
			keep = append(keep, e)
		} else if !e.MetaAt.IsZero() || e.Guide != nil {
			refined[e.Tool] = e
		}
	}
	for i := range tools {
		if r, ok := refined[tools[i].Tool]; ok {
			if !r.MetaAt.IsZero() {
				tools[i].Params, tools[i].Output, tools[i].OutputBy, tools[i].Tests = r.Params, r.Output, r.OutputBy, r.Tests
			}
			tools[i].MetaAt, tools[i].Guide = r.MetaAt, r.Guide
		}
	}
	return s.write(append(keep, tools...))
}

// RemoveMCPTools deletes a server's tools and returns their names.
func (s *Store) RemoveMCPTools(server string) ([]string, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	exts, err := s.read()
	if err != nil {
		return nil, err
	}
	keep := exts[:0]
	var gone []string
	for _, e := range exts {
		if e.Kind == KindMCP && e.Entry == server {
			gone = append(gone, e.Name)
			continue
		}
		keep = append(keep, e)
	}
	if len(gone) == 0 {
		return nil, fmt.Errorf("no tools of the MCP server %s in this project", server)
	}
	return gone, s.write(keep)
}

// MCPServerOf is the server a tool comes from, as it was imported.
func MCPServerOf(e Extension) (MCPServer, error) {
	if e.Kind != KindMCP || e.Entry == "" {
		return MCPServer{}, fmt.Errorf("%s is not an MCP server's tool", e.Name)
	}
	return MCPServer{Name: e.Entry, Command: e.Command, Env: append([]Secret{}, e.Secrets...), Source: "this project", Imported: true, Tools: []string{}}, nil
}

// ImportedMCPServers groups the project's MCP tools by server.
func ImportedMCPServers(exts []Extension) []MCPServer {
	byName := map[string]*MCPServer{}
	var order []string
	for _, e := range exts {
		if e.Kind != KindMCP {
			continue
		}
		s, ok := byName[e.Entry]
		if !ok {
			v, err := MCPServerOf(e)
			if err != nil {
				continue
			}
			s = &v
			byName[e.Entry] = s
			order = append(order, e.Entry)
		}
		s.Tools = append(s.Tools, e.Name)
		if e.Status == "needs approval" {
			s.Changed = true
		}
	}
	sort.Strings(order)
	out := make([]MCPServer, 0, len(order))
	for _, n := range order {
		out = append(out, *byName[n])
	}
	return out
}

// refreshMCP brings each MCP tool's files fingerprint up to date, so a
// changed server shows as needing approval.
func refreshMCP(root string, exts []Extension) {
	trees := map[string]string{}
	for i, e := range exts {
		if e.Kind != KindMCP {
			continue
		}
		t, ok := trees[e.Command]
		if !ok {
			t = mcpTree(root, e.Command)
			trees[e.Command] = t
		}
		exts[i].Tree = t
		if exts[i].Approved && exts[i].Hash != exts[i].Fingerprint() {
			exts[i].Status = "needs approval"
		}
	}
}
