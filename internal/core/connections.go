package core

// Connections: a project tool connected to a conversation (Flows › Start)
// or a knowledge base (Knowledge), with its parameters and credentials, so
// it can run behind the scenes and its data join the context.
//
//   - Parameters: for this conversation only (kept with it), or saved for
//     the project (.codegen/connections.json) as the tool's defaults there.
//   - Credentials: for this app session (SetSecret), or saved for the
//     project, encrypted (project secrets): a tool's secret of the same
//     name is then found without asking (secrets.go ResolveSecrets).
//   - RunConnector runs the tool now and saves what it gave in
//     .codegen/connections/<tool>/, for the conversation to read or query.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// ToolConnection is a tool's saved parameters for the project.
type ToolConnection struct {
	Args    map[string]string `json:"args"`
	Updated time.Time         `json:"updated"`
}

const connectionsFile = apphome.ProjectDirName + "/connections.json"

func connectionsPath(root string) string {
	return filepath.Join(root, filepath.FromSlash(connectionsFile))
}

// ToolConnections lists the project's saved tool parameters, by tool.
func (h *Hub) ToolConnections() (map[string]ToolConnection, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	out := map[string]ToolConnection{}
	if b, err := os.ReadFile(connectionsPath(root)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out, nil
}

// SaveToolConnection saves a tool's parameters for the project (no
// arguments: forgets them) and returns them all.
func (h *Hub) SaveToolConnection(tool string, args map[string]string) (map[string]ToolConnection, error) {
	all, err := h.ToolConnections()
	if err != nil {
		return nil, err
	}
	if _, err := h.connectorTool(tool); err != nil {
		return nil, err
	}
	clean := map[string]string{}
	for k, v := range args {
		if k = strings.TrimSpace(k); k != "" && strings.TrimSpace(v) != "" {
			clean[k] = v
		}
	}
	if len(clean) == 0 {
		delete(all, tool)
	} else {
		all[tool] = ToolConnection{Args: clean, Updated: time.Now()}
	}
	root := h.Root()
	if err := os.MkdirAll(filepath.Dir(connectionsPath(root)), 0o755); err != nil {
		return nil, err
	}
	b, _ := json.MarshalIndent(all, "", "  ")
	return all, os.WriteFile(connectionsPath(root), b, 0o644)
}

// connectorTool: a tool that may run (approved, or a verified managed one)
func (h *Hub) connectorTool(name string) (extension.Extension, error) {
	exts, err := h.Extensions()
	if err != nil {
		return extension.Extension{}, err
	}
	for _, e := range exts {
		if e.Name == name {
			if !e.Approved && (e.Managed == nil || e.Managed.Status != extension.ManagedVerified) {
				return e, fmt.Errorf("%s is not approved yet: test and approve it on the Tools screen", name)
			}
			return e, nil
		}
	}
	return extension.Extension{}, fmt.Errorf("no tool %q", name)
}

// ConnectorData is what a tool gave when it ran for a conversation.
type ConnectorData struct {
	Path    string `json:"path"`    // where it is saved (in the project)
	Kind    string `json:"kind"`    // data (a table or JSON) | file (text)
	Bytes   int    `json:"bytes"`   //
	Preview string `json:"preview"` // its start
}

// RunConnector runs a tool now with args (its credentials found as usual:
// this session, the project's secrets, the environment, the keychain, or
// asked) and saves what it gave for the conversation.
func (h *Hub) RunConnector(tool string, args map[string]string) (ConnectorData, error) {
	root, err := h.need()
	if err != nil {
		return ConnectorData{}, err
	}
	e, err := h.connectorTool(tool)
	if err != nil {
		return ConnectorData{}, err
	}
	a := map[string]any{}
	for k, v := range args {
		if strings.TrimSpace(v) != "" {
			a[k] = v
		}
	}
	r, err := h.RunToolWith(e, a, nil, nil)
	if err != nil {
		return ConnectorData{}, err
	}
	if len(r.Problems) > 0 {
		return ConnectorData{}, errors.New(strings.Join(r.Problems, "; "))
	}
	if !r.OK {
		return ConnectorData{}, fmt.Errorf("%s did not run: %s", tool, textutil.FirstNonEmpty(r.Error, clipText(r.Output, 300)))
	}
	out := h.Store.Redactor().String(r.Output)
	ext := textutil.ContentExt(out)
	rel := filepath.ToSlash(filepath.Join(apphome.ProjectDirName, "connections", flow.Slug(tool), time.Now().Format("20060102-150405")+"."+ext))
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return ConnectorData{}, err
	}
	if err := os.WriteFile(abs, []byte(out), 0o644); err != nil {
		return ConnectorData{}, err
	}
	kind := "file"
	if ext == "json" || ext == "csv" {
		kind = "data"
	}
	return ConnectorData{Path: rel, Kind: kind, Bytes: len(out), Preview: clipText2(out, 400)}, nil
}

// projectSecretNames: the names of the project's saved secrets
func (h *Hub) projectSecretNames() map[string]bool {
	out := map[string]bool{}
	root := h.Root()
	if root == "" {
		return out
	}
	projectSecretsMu.Lock()
	pf, err := readProjectSecrets(root)
	projectSecretsMu.Unlock()
	if err != nil {
		return out
	}
	for n := range pf.Secrets {
		out[n] = true
	}
	return out
}
