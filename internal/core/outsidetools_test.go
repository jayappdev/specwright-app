package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/storage"
)

// Every kind of tool whose files are kept in ~/.flowwright works on a
// project folder outside it, the way an agent calls it (agentbridge):
// project tools in Bash, Node.js and Python (kept in
// ~/.flowwright/projects through the .codegen link), an admin's managed
// tool (kept in ~/.flowwright's data folder) and the built-in tools. Each
// works in the Spec workflow's folder of existing code and finds its own
// files, the same on every call.
func TestToolsFromFlowWrightsHomeWorkOutside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash tools")
	}
	usePolicy(t, "")
	home := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", home)
	h, err := New(Options{StoreDir: filepath.Join(home, "data"), Agent: "mock", DataOutOfProjects: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	h.Agents.Add(agent.NewMock())
	ws := filepath.Join(t.TempDir(), "repos", "billing")
	code := filepath.Join(ws, "legacy-billing")
	_ = os.MkdirAll(filepath.Join(code, "src"), 0o755)
	_ = os.WriteFile(filepath.Join(code, "VERSION"), []byte("7.1\n"), 0o644)
	if _, err := h.OpenWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	if storage.Mode(ws) != storage.Local || !strings.HasPrefix(storage.Target(ws), filepath.Join(home, "projects")) {
		t.Fatalf("Workflow Studio's files for the project are not in %s: %s", home, storage.Target(ws))
	}
	seedSpecKit(t, h)
	if _, err := h.InitSpecKit("legacy-billing", "claude"); err != nil {
		t.Fatal(err)
	}

	bash := "#!/usr/bin/env bash\necho \"dir=$(pwd -P)\"\necho \"version=$(cat VERSION)\"\necho \"self=$(cd \"$(dirname \"$0\")\" && pwd -P)\"\necho \"home=$FLOWWRIGHT_HOME\"\n"
	tools := []extension.Extension{
		{Name: "where_bash", Desc: "Where it runs.", Lang: "Bash", Command: "bash .codegen/tools/where_bash.sh", Script: bash},
	}
	if _, err := exec.LookPath("node"); err == nil {
		tools = append(tools, extension.Extension{Name: "where_node", Desc: "Where it runs.", Lang: "Node.js", Command: "node .codegen/tools/where_node.js",
			Script: "const fs = require('fs');\nconsole.log('dir=' + fs.realpathSync(process.cwd()));\nconsole.log('version=' + fs.readFileSync('VERSION', 'utf8').trim());\nconsole.log('self=' + fs.realpathSync(__dirname));\n"})
	}
	if _, err := exec.LookPath("python3"); err == nil {
		tools = append(tools, extension.Extension{Name: "where_py", Desc: "Where it runs.", Lang: "Python", Command: "python3 .codegen/tools/where_py.py",
			Script: "import os\nprint('dir=' + os.path.realpath(os.getcwd()))\nprint('version=' + open('VERSION').read().strip())\nprint('self=' + os.path.dirname(os.path.realpath(__file__)))\n"})
	}
	for _, e := range tools {
		if _, err := h.SaveExtension(e); err != nil {
			t.Fatalf("%s: %v", e.Name, err)
		}
	}
	// an admin's managed tool, kept in Workflow Studio's data folder
	if _, err := h.CreateAdminKey("Ada Admin", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveManagedTool(extension.Extension{Name: "corp-where", Desc: "Where it runs.", Lang: "Bash",
		Command: "bash .codegen/tools/corp-where.sh", Script: bash}); err != nil {
		t.Fatal(err)
	}
	h.LockAdmin()

	for _, kv := range h.Bridge.Env() {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	realCode, _ := filepath.EvalSymlinks(code)
	realHome, _ := filepath.EvalSymlinks(home)
	names := []string{"corp-where"}
	for _, e := range tools {
		names = append(names, e.Name)
	}
	var in []string
	id := 1
	for round := 0; round < 2; round++ { // the same every time
		for _, n := range names {
			in = append(in, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"extension_managed","arguments":{"name":%q,"arguments":{}}}}`, id, n))
			id++
		}
	}
	// built-in tools read the code and Workflow Studio's files through the link
	in = append(in,
		fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"read_file","arguments":{"path":"legacy-billing/VERSION"}}}`, id),
		fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"read_file","arguments":{"path":".codegen/tools/project/where_bash.sh"}}}`, id+1))
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- extension.ServeMCP(strings.NewReader(strings.Join(in, "\n")), &out) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Minute):
		t.Fatal("the tools did not answer")
	}
	// answers by id: read-only calls (read_file) may answer out of order
	byID := map[int]string{}
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var a struct{ ID int }
		_ = json.Unmarshal([]byte(l), &a)
		byID[a.ID] = l
	}
	if len(byID) != len(in) {
		t.Fatalf("%d answers to %d calls:\n%s", len(byID), len(in), out.String())
	}
	for i := 0; i < 2*len(names); i++ {
		l, n := byID[i+1], names[i%len(names)]
		for _, want := range []string{"dir=" + realCode, "version=7.1", "self=" + realHome} {
			if !strings.Contains(l, want) {
				t.Fatalf("%s does not show %q:\n%s", n, want, l)
			}
		}
		if strings.Contains(l, `"isError":true`) {
			t.Fatalf("%s failed: %s", n, l)
		}
	}
	if l := byID[id]; !strings.Contains(l, "7.1") || strings.Contains(l, `"isError":true`) {
		t.Fatalf("read_file of the code: %s", l)
	}
	if l := byID[id+1]; !strings.Contains(l, "pwd -P") || strings.Contains(l, `"isError":true`) {
		t.Fatalf("read_file of a tool kept in ~/.flowwright: %s", l)
	}
	t.Logf("checked %v", names)
}
