package core

import (
	"os"
	"strings"
	"testing"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
)

// An imported MCP server's tools are project tools: agents can call them,
// a flow can use one as a step, and Workflow Studio runs the server itself.
func TestImportedMCPServerIsAProjectTool(t *testing.T) {
	usePolicy(t, "")
	t.Setenv("FAKE_MCP", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h, _ := newHub(t)
	if _, err := h.ImportMCPServer(extension.MCPServer{Name: "Bad name", Command: "x"}); err == nil {
		t.Fatal("an invalid name was accepted")
	}
	r, err := h.ImportMCPServer(extension.MCPServer{Name: "fake", Command: extension.JoinWords([]string{exe})})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.Tools, ",") != "echo,fail,roots" {
		t.Fatalf("tools = %v", r.Tools)
	}
	found := false
	for _, e := range h.Callable() {
		found = found || (e.Name == "echo" && e.Kind == extension.KindMCP)
	}
	if !found {
		t.Fatal("echo must be callable by agents")
	}
	if _, err := h.SaveExtension(extension.Extension{Name: "echo", Kind: extension.KindMCP, Entry: "fake"}); err == nil {
		t.Fatal("MCP tools change by importing the server again, not SaveExtension")
	}
	if srv := h.MCPServers(); len(srv) == 0 || srv[0].Name != "fake" || !srv[0].Imported || len(srv[0].Tools) != 3 {
		t.Fatalf("servers = %+v", srv)
	}

	f := flow.New("echoer", "Echo")
	f.Nodes = append(f.Nodes, flow.Node{ID: "e", Type: "tool", Tool: "echo", Args: map[string]string{"text": "from a flow"}, X: 200})
	f.Edges = []flow.Edge{{From: "start", To: "e"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	st, err := h.RunFlow("echoer", FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Status != "done" {
		t.Fatalf("%s %s %+v", st.Status, st.Error, st.Steps)
	}
	for _, s := range st.Steps {
		if s.ID == "e" && !strings.Contains(s.Output, "from a flow") {
			t.Fatalf("step output %q", s.Output)
		}
	}

	// approving one tool again reads the server's tools afresh
	if e, err := h.ApproveExtension("echo"); err != nil || e.Kind != extension.KindMCP || e.Tool != "echo" {
		t.Fatalf("approve: %+v %v", e, err)
	}
	if _, err := h.RenameTool("echo", "echo2"); err == nil {
		t.Fatal("an MCP tool's name comes from its server")
	}
	gone, err := h.RemoveMCPServer("fake")
	if err != nil || len(gone) != 3 {
		t.Fatalf("remove: %v %v", gone, err)
	}
	for _, e := range h.Callable() {
		if e.Kind == extension.KindMCP {
			t.Fatal("a removed server's tools must not stay callable")
		}
	}
}
