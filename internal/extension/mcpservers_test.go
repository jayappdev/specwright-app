package extension

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/mcpclient/mcptest"
)

func TestFindMCPServers(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("COPILOT_HOME", filepath.Join(home, ".copilot"))
	writeFile(t, filepath.Join(root, ".mcp.json"), `{"mcpServers": {
		"Files": {"command": "npx", "args": ["-y", "@scope/server-files@1.0.0", "${workspaceFolder}/docs"], "env": {"API_KEY": "sk-literal", "TOKEN": "${env:GH_TOKEN}"}},
		"remote": {"type": "http", "url": "https://mcp.example.com/mcp"}}}`)
	writeFile(t, filepath.Join(root, ".vscode", "mcp.json"), `{"servers": {"files": {"type": "stdio", "command": "other"}, "db": {"command": "uvx", "args": ["db-server"]}}}`)
	writeFile(t, filepath.Join(home, ".claude.json"), `{"projects": {"`+filepath.ToSlash(root)+`": {"mcpServers": {"mine": {"command": "node", "args": ["srv.js"]}}}}, "mcpServers": {"glob": {"command": "g"}}}`)

	got := map[string]MCPServer{}
	var order []string
	for _, s := range FindMCPServers(root) {
		got[s.Name] = s
		order = append(order, s.Name)
	}
	if strings.Join(order, ",") != "files,remote,db,mine,glob" {
		t.Fatalf("servers = %v", order)
	}
	f := got["files"]
	if f.Source != ".mcp.json" || f.Command != "npx -y @scope/server-files@1.0.0 ./docs" {
		t.Errorf("files = %+v", f)
	}
	if len(f.Env) != 2 || f.Env[0].Name != "API_KEY" || f.Env[0].Env != "" || f.Env[1].Name != "TOKEN" || f.Env[1].Env != "GH_TOKEN" {
		t.Errorf("env = %+v", f.Env)
	}
	for _, s := range FindMCPServers(root) { // values are never copied
		for _, e := range s.Env {
			if strings.Contains(e.Desc+e.Env+e.Name, "sk-literal") {
				t.Errorf("a configured value was copied: %+v", e)
			}
		}
	}
	if got["remote"].Remote != "https://mcp.example.com/mcp" || ValidMCPServer(got["remote"]) == nil {
		t.Errorf("remote = %+v", got["remote"])
	}
	if got["mine"].Source != "Claude Code" || got["glob"].Command != "g" {
		t.Errorf("claude code servers = %+v %+v", got["mine"], got["glob"])
	}
}

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestMCPToolsRun imports the fake server's tools, runs them, and checks
// that a changed server program needs approving again.
func TestMCPToolsRun(t *testing.T) {
	root := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_MCP", "1")
	s := MCPServer{Name: "fake", Command: JoinWords([]string{exe}), Env: []Secret{{Name: "FAKE_API_KEY"}}}
	if err := ValidMCPServer(s); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	defs, err := DiscoverMCPTools(ctx, root, s, map[string]string{"FAKE_API_KEY": "v1"}, []string{mcptest.Env})
	if err != nil {
		t.Fatal(err)
	}
	tools := MCPToolExtensions(root, s, defs, map[string]bool{"echo": true})
	if len(tools) != 3 || tools[0].Name != "fake-echo" || tools[1].Name != "fail" {
		t.Fatalf("tools = %+v", tools)
	}
	echo := tools[0]
	if len(echo.Params) != 1 || echo.Params[0].Name != "text" || !echo.Params[0].Required || echo.Runnable() != nil {
		t.Errorf("echo = %+v", echo)
	}
	st := NewStore(root)
	if err := st.PutMCPTools("fake", tools); err != nil {
		t.Fatal(err)
	}
	r := Exec(ctx, root, echo, map[string]any{"text": "hello"}, map[string]string{"FAKE_API_KEY": "v1"}, nil, 10*time.Second)
	if !r.OK || r.Output != "hello\nsecret=v1" {
		t.Fatalf("echo run = %+v", r)
	}
	// a secret the tool does not declare is not passed (safeenv)
	t.Setenv("FAKE_API_KEY", "from-env")
	r = Exec(ctx, root, echo, map[string]any{"text": "x"}, nil, nil, 10*time.Second)
	if r.Output != "x\nsecret=" {
		t.Errorf("undeclared env reached the server: %q", r.Output)
	}
	r = Exec(ctx, root, tools[1], nil, nil, nil, 10*time.Second)
	if r.OK || r.ExitCode != 1 || r.Output != "it went wrong" {
		t.Errorf("fail run = %+v", r)
	}
	if r := Exec(ctx, root, echo, nil, nil, nil, 10*time.Second); r.Error == "" {
		t.Errorf("a missing required argument ran: %+v", r)
	}

	list, _ := st.List()
	srv := ImportedMCPServers(list)
	if len(srv) != 1 || srv[0].Name != "fake" || len(srv[0].Tools) != 3 || srv[0].Changed {
		t.Fatalf("imported = %+v", srv)
	}
	gone, err := st.RemoveMCPTools("fake")
	if err != nil || len(gone) != 3 {
		t.Fatalf("remove = %v, %v", gone, err)
	}
}

func TestMCPTreeCoversProgramFiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "srv", "index.js"), "a")
	writeFile(t, filepath.Join(root, "srv", "lib.js"), "b")
	writeFile(t, filepath.Join(root, "docs", "notes.md"), "n")
	cmd := "node srv/index.js docs"
	before := mcpTree(root, cmd)
	writeFile(t, filepath.Join(root, "docs", "notes.md"), "changed")
	if mcpTree(root, cmd) != before {
		t.Error("a data folder the server works on changed its fingerprint")
	}
	writeFile(t, filepath.Join(root, "srv", "lib.js"), "changed")
	if mcpTree(root, cmd) == before {
		t.Error("a change to the server's own module went unnoticed")
	}
	e := Extension{Kind: KindMCP, Command: cmd, Entry: "s", Tool: "t", Tree: before, Approved: true}
	e.Hash = e.Fingerprint()
	exts := []Extension{e}
	refreshMCP(root, exts)
	if exts[0].Status != "needs approval" || exts[0].Runnable() == nil {
		t.Errorf("changed server = %+v", exts[0])
	}
}
