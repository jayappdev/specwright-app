package main

// App methods: Opening folders, the workspace and its files. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"fmt"
	"os"
	"path/filepath"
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

// TextFile is a text file the user chose, read for the UI.
type TextFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// maxOpenText caps OpenTextFile: imports are JSON a person exported.
const maxOpenText = 32 << 20

// OpenTextFile asks for a file and reads it (nil when cancelled); pattern
// filters the list (e.g. "*.json"). Imports use it rather than a page's
// file input: on Windows that runs WebView2's own chooser on the window's
// thread, where a crash (in it, or in a shell extension a managed laptop
// loads into every file dialog) closed the whole app. This dialog is the
// one the app's other pickers use, and Go reads the file.
func (a *App) OpenTextFile(title, pattern string) (*TextFile, error) {
	o := runtime.OpenDialogOptions{Title: title}
	if pattern != "" {
		o.Filters = []runtime.FileFilter{{DisplayName: pattern, Pattern: pattern}, {DisplayName: "All files", Pattern: "*.*"}}
	}
	p, err := runtime.OpenFileDialog(a.ctx, o)
	if err != nil || p == "" {
		return nil, err
	}
	return readTextFile(p)
}

func readTextFile(p string) (*TextFile, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxOpenText {
		return nil, fmt.Errorf("%s is too large to import (%d MB; at most %d MB)", filepath.Base(p), st.Size()>>20, maxOpenText>>20)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return &TextFile{Name: filepath.Base(p), Text: string(b)}, nil
}

// SaveTextFile asks where to save text produced by the UI (exports, CSV, JSONL).
func (a *App) SaveTextFile(name, content string) (string, error) {
	p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: name, Title: "Save " + name})
	if err != nil || p == "" {
		return "", err
	}
	return p, os.WriteFile(p, []byte(content), 0o644)
}
