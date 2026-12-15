package main

// App methods: Built-in tools. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"workflowstudio/internal/core"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/speckit"
	"workflowstudio/internal/workflow"
)

// --- built-in tools ----------------------------------------------------------

// FlowBuiltinTools lists the built-in tools a flow step can run (everyone:
// a flow runs them in the open project, like its other steps).
func (a *App) FlowBuiltinTools() []extension.Extension { return val(a.hub.FlowBuiltinTools()) }

// SpecKitInfo describes the open project's Spec Kit setup.
func (a *App) SpecKitInfo() speckit.Info { return val(a.hub.SpecKitInfo()) }

// SpecProjects lists the workspace's Spec Kit projects.
func (a *App) SpecProjects() ([]core.SpecProject, error) { return ok(a.hub.SpecProjects()) }

// SpecFolders lists the workspace's folders where Spec Kit can be set up
// around code that is already there.
func (a *App) SpecFolders() ([]core.SpecFolder, error) { return a.hub.SpecFolders() }

// SwitchSpecProject selects another Spec Kit project of the workspace.
func (a *App) SwitchSpecProject(project string) (core.WorkspaceState, error) {
	return ok(a.hub.SwitchSpecProject(project))
}

// DownloadSpecKit fetches Spec Kit through the configured proxy (force:
// again, for a newer release).
func (a *App) DownloadSpecKit(force bool) speckit.Info { return val(a.hub.DownloadSpecKit(force)) }

// InitSpecKit sets the project up with the downloaded Spec Kit.
func (a *App) InitSpecKit(project, integration string) (core.SpecKitSetup, error) {
	return ok(a.hub.InitSpecKit(project, integration))
}

// SwitchTrack opens the current project's workflow of a track: Feature
// (the Spec workflow), Bugfix, Change, Refactor, Modernize or Migrate.
func (a *App) SwitchTrack(track string) (*workflow.Workflow, error) {
	return ok(a.hub.SwitchTrack(track))
}

// SetAutopilot: read-only steps run without stopping, and the next step
// starts on its own once one is approved.
func (a *App) SetAutopilot(on bool) (*workflow.Workflow, error) { return a.hub.SetAutopilot(on) }

// TrackWork is a piece of work's record: its documents, impact map,
// verdict and the baseline ("" is the work under way).
func (a *App) TrackWork(folder string) (core.TrackWork, error) { return a.hub.TrackWorkOf(folder) }

// TrackRequirements is the baseline's requirements, with what a piece of
// work (its folder's name; "" = the current one) does to each.
func (a *App) TrackRequirements(folder string) (core.TrackReqs, error) {
	return a.hub.TrackRequirements(folder)
}

// ExportChangeReport writes a piece of work's change report (md, docx, pdf or html)
// into its folder and returns its path.
func (a *App) ExportChangeReport(folder, to string) (string, error) {
	return a.hub.ExportChangeReport(folder, to)
}

// CodeChanges lists the files a piece of work changed: since it started,
// or in one commit (a capability's) when commit is given.
func (a *App) CodeChanges(folder, commit string) (core.CodeChanges, error) {
	return a.hub.CodeChanges(folder, commit)
}

// FileChanges is a workspace file's uncommitted changes, before and
// after (the file preview's Changes tab).
func (a *App) FileChanges(path string) (core.FileDiff, error) { return a.hub.FileChanges(path) }

// FileCompare is one file of a piece of work, before and after.
func (a *App) FileCompare(folder, path, commit string) (core.FileDiff, error) {
	return a.hub.FileCompare(folder, path, commit)
}

// SuggestTrack picks the kind of work a sentence describes.
func (a *App) SuggestTrack(text string) core.TrackSuggestion { return core.SuggestTrack(text) }

// KBAddons lists the add-on pages a piece of work wrote for the knowledge
// bases it drew on (what it found missing in them).
func (a *App) KBAddons() ([]core.KBAddon, error) { return a.hub.KBAddons() }

// AddKBAddon adds a knowledge base's add-on page to it as one more source.
func (a *App) AddKBAddon(kb string) error { return a.hub.AddKBAddon(kb) }

// SavePlaybook saves a finished piece of work as a project skill.
func (a *App) SavePlaybook(folder, name string) (string, error) {
	return a.hub.SavePlaybook(folder, name)
}

// NextSlice sets a sliced track's slice and its check back to pending,
// for the next slice.
func (a *App) NextSlice() error { return a.hub.NextSlice() }

// ExportLibraryZip asks where to save the chosen knowledge bases,
// connectors and skills as a zip and writes it. An empty path means the
// dialog was cancelled.
func (a *App) ExportLibraryZip(sel core.LibrarySelection) (core.LibraryExport, error) {
	p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: a.hub.LibraryZipName(sel), Title: "Export as a zip",
		Filters: []runtime.FileFilter{{DisplayName: "Zip archive (*.zip)", Pattern: "*.zip"}}})
	if err != nil || p == "" {
		return core.LibraryExport{}, err
	}
	return ok(a.hub.ExportLibraryZip(p, sel))
}

// PickLibraryZip asks for a library zip and lists what it holds. An empty
// path means the dialog was cancelled.
func (a *App) PickLibraryZip() (core.LibraryPreview, error) {
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Import a zip of knowledge bases, connectors and skills",
		Filters: []runtime.FileFilter{{DisplayName: "Zip archive (*.zip)", Pattern: "*.zip"}}})
	if err != nil || p == "" {
		return core.LibraryPreview{Items: []core.LibraryItem{}}, err
	}
	return ok(a.hub.PreviewLibraryZip(p))
}

// ImportLibraryZip brings a library zip into the project; replace replaces
// what the project has already.
func (a *App) ImportLibraryZip(path string, replace bool) (core.LibraryImport, error) {
	return ok(a.hub.ImportLibraryZip(path, replace))
}

// ExportProjectZip asks where to save the project as a zip and writes it.
// An empty path means the dialog was cancelled.
func (a *App) ExportProjectZip(withContext bool) (core.ZipResult, error) {
	p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: a.hub.ProjectZipName(), Title: "Download the project as a zip",
		Filters: []runtime.FileFilter{{DisplayName: "Zip archive (*.zip)", Pattern: "*.zip"}}})
	if err != nil || p == "" {
		return core.ZipResult{}, err
	}
	return ok(a.hub.ExportProjectZip(p, withContext))
}

// BuiltinTools lists the built-in tools for the UI, in admin mode only.
// AgentTools lists the built-in and Workflow Studio tools agents are offered.
func (a *App) AgentTools() []core.AgentTool { return val(a.hub.AgentTools()) }

func (a *App) BuiltinTools() []core.BuiltinTool {
	if !a.hub.BuiltinsVisible() {
		return []core.BuiltinTool{}
	}
	return val(a.hub.BuiltinTools())
}
func (a *App) CallBuiltin(name string, args map[string]any) (string, error) {
	return ok(a.hub.CallBuiltin(name, args))
}

// PresentationStyles lists the looks a presentation can take: the built-in
// styles and the person's own.
func (a *App) PresentationStyles() core.PresentationStyles { return val(a.hub.PresentationStyles()) }
