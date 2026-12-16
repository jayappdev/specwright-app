package main

// App methods: Opening folders, the workspace and its files. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"os"
	"workflowstudio/internal/features"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"workflowstudio/internal/core"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/workflow"
)

// --- workspace -----------------------------------------------------------

func (a *App) OpenWorkspace(path string) (core.WorkspaceState, error) {
	return ok(a.hub.OpenWorkspace(path))
}
func (a *App) Workspace() (core.WorkspaceState, error) { return ok(a.hub.Workspace()) }

// SetStorage moves the folder's Flow Studio files: "local" (on this
// computer) or "project" (.codegen in the folder); internal/storage.
func (a *App) SetStorage(mode string) (core.WorkspaceState, error) { return ok(a.hub.SetStorage(mode)) }
func (a *App) SaveProfile(p workflow.Profile) error                { return a.hub.SaveProfile(p) }
func (a *App) BuildRules(section, mode string) (string, error) {
	return ok(a.hub.BuildRules(section, mode))
}

// SaveRulesDoc writes the bulk-edited rules as rules.md or rules.html.
func (a *App) SaveRulesDoc(format, content string) (string, error) {
	return ok(a.hub.SaveRulesDoc(format, content))
}
func (a *App) ListFiles() ([]string, error)        { return ok(a.hub.ListFiles()) }
func (a *App) ReadFile(rel string) (string, error) { return ok(a.hub.ReadFile(rel)) }

// RenderPlantUML draws a PlantUML diagram as SVG, on this computer (plantuml.go).
func (a *App) RenderPlantUML(src string) (string, error) { return ok(a.hub.RenderPlantUML(src)) }
func (a *App) SetDiagram(kind, rel string) error         { return a.hub.SetDiagram(kind, rel) }
func (a *App) Compile() (core.BuildResult, error)        { return ok(a.hub.Compile()) }
func (a *App) Metrics() (core.Metrics, error)            { return ok(a.hub.Metrics()) }

// FlowSecretStatus: where each secret input of a flow gets its value (never the value).
func (a *App) FlowSecretStatus(id string) ([]core.SecretInputState, error) {
	return ok(a.hub.FlowSecretStatus(id))
}

// CheckKeychain: whether a keychain entry exists (never its value).
func (a *App) CheckKeychain(ref flow.KeychainRef) core.KeychainStatus {
	return a.hub.CheckKeychain(ref)
}

// SaveToKeychain stores a value in the system keychain.
func (a *App) SaveToKeychain(ref flow.KeychainRef, value string) error {
	return a.hub.SaveToKeychain(ref, value)
}

// MetricsIn: the metrics of the ledger entries between r.From and r.To.
func (a *App) MetricsIn(r core.MetricsRange) (core.Metrics, error) { return ok(a.hub.MetricsIn(r)) }

// PickFolder shows the native folder dialog and opens the chosen workspace.
func (a *App) PickFolder() (core.WorkspaceState, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose the project folder", CanCreateDirectories: true})
	if err != nil || dir == "" {
		return core.WorkspaceState{}, err
	}
	return ok(a.hub.OpenWorkspace(dir))
}

// PickKnowledgeFile and PickKnowledgeFolder let the user choose a file or
// folder anywhere on this computer as a knowledge base's source ("" when
// they cancel).
func (a *App) PickKnowledgeFile() (string, error) {
	if err := gate(features.Knowledge); err != nil {
		return "", err
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a file for the knowledge base"})
}

func (a *App) PickKnowledgeFolder() (string, error) {
	if err := gate(features.Knowledge); err != nil {
		return "", err
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder for the knowledge base"})
}

// PickDiagram lets the user choose a diagram file and copies it into the workspace.
func (a *App) PickDiagram(kind string) (string, error) {
	f, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a diagram",
		Filters: []runtime.FileFilter{{DisplayName: "Diagrams", Pattern: "*.drawio;*.svg;*.png;*.puml;*.md"}}})
	if err != nil || f == "" {
		return "", err
	}
	return ok(a.hub.ImportDiagram(kind, f))
}

// SaveTextFile asks where to save text produced by the UI (exports, CSV, JSONL).
func (a *App) SaveTextFile(name, content string) (string, error) {
	p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: name, Title: "Save " + name})
	if err != nil || p == "" {
		return "", err
	}
	return p, os.WriteFile(p, []byte(content), 0o644)
}
