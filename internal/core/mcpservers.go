package core

import (
	"errors"
	"strings"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
)

// MCPServers lists the MCP servers whose tools are this project's tools,
// then the ones found in MCP configuration files (the project's .mcp.json
// and .vscode/mcp.json, and your Copilot CLI, Claude Code and Claude
// Desktop settings) that can be imported.
func (h *Hub) MCPServers() []extension.MCPServer {
	var out []extension.MCPServer
	imported := map[string]bool{}
	if st := h.extStore(); st != nil {
		if all, err := st.List(); err == nil {
			out = extension.ImportedMCPServers(all)
		}
	}
	for _, s := range out {
		imported[s.Name] = true
	}
	for _, s := range extension.FindMCPServers(h.Root()) {
		if !imported[s.Name] {
			out = append(out, s)
		}
	}
	if out == nil {
		out = []extension.MCPServer{}
	}
	return out
}

// MCPImportResult names the project tools a server's tools became.
type MCPImportResult struct {
	Server string   `json:"server"`
	Tools  []string `json:"tools"`
	Info   string   `json:"info,omitempty"` // the server's own name and version
}

// ImportMCPServer starts the server, reads its tools and saves them as
// approved project tools (you chose to import it), replacing the tools an
// earlier import of the same server made. Workflow Studio runs the server
// for each call; no agent CLI loads it.
func (h *Hub) ImportMCPServer(s extension.MCPServer) (MCPImportResult, error) {
	root, err := h.need()
	if err != nil {
		return MCPImportResult{}, err
	}
	s.Name, s.Command = strings.TrimSpace(s.Name), strings.TrimSpace(s.Command)
	if err := extension.ValidMCPServer(s); err != nil {
		return MCPImportResult{}, err
	}
	secrets, err := h.ResolveSecrets(h.ctx, extension.Extension{Name: s.Name, Secrets: s.Env})
	if err != nil {
		return MCPImportResult{}, err
	}
	defs, err := extension.DiscoverMCPTools(h.ctx, root, s, secrets, h.Env())
	if err != nil {
		return MCPImportResult{}, err
	}
	if len(defs) == 0 {
		return MCPImportResult{}, errors.New(s.Name + " offers no tools")
	}
	taken := map[string]bool{}
	all, _ := h.extStore().List()
	for _, e := range all {
		if !(e.Kind == extension.KindMCP && e.Entry == s.Name) {
			taken[e.Name] = true
		}
	}
	for _, e := range h.managedTools() {
		taken[e.Name] = true
	}
	for _, t := range builtin.Tools() { // a project tool never shadows a built-in
		taken[t.Name] = true
	}
	tools := extension.MCPToolExtensions(root, s, defs, taken)
	if err := h.extStore().PutMCPTools(s.Name, tools); err != nil {
		return MCPImportResult{}, err
	}
	res := MCPImportResult{Server: s.Name}
	for _, e := range tools {
		res.Tools = append(res.Tools, e.Name)
	}
	h.Bus.Publish(bus.Event{Type: "mcp.server.imported", Summary: "Imported the MCP server " + s.Name + " → tools " + strings.Join(res.Tools, ", "),
		Data: map[string]any{"name": s.Name, "command": s.Command, "tools": res.Tools}})
	return res, nil
}

// RemoveMCPServer deletes the project tools a server's tools became.
func (h *Hub) RemoveMCPServer(name string) ([]string, error) {
	if _, err := h.need(); err != nil {
		return nil, err
	}
	gone, err := h.extStore().RemoveMCPTools(name)
	if err != nil {
		return nil, err
	}
	h.Bus.Publish(bus.Event{Type: "mcp.server.removed", Summary: "Removed the MCP server " + name + " and its tools " + strings.Join(gone, ", "),
		Data: map[string]any{"name": name, "tools": gone}})
	return gone, nil
}

// reimportMCP approves an MCP tool again: its server's tools are read
// afresh from the command it was imported with.
func (h *Hub) reimportMCP(e extension.Extension) (extension.Extension, error) {
	s, err := extension.MCPServerOf(e)
	if err != nil {
		return e, err
	}
	if _, err := h.ImportMCPServer(s); err != nil {
		return e, err
	}
	all, _ := h.extStore().List()
	for _, t := range all {
		if t.Kind == extension.KindMCP && t.Entry == s.Name && t.Tool == e.Tool {
			return t, nil
		}
	}
	return e, errors.New(s.Name + " no longer offers the tool " + e.Tool)
}
