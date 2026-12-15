package main

import (
	"context"
	"flowwright/internal/builtin"
	"flowwright/internal/crashlog"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"flowwright/internal/agent"
	"flowwright/internal/browser"
	"flowwright/internal/bus"
	"flowwright/internal/chat"
	"flowwright/internal/core"
	"flowwright/internal/extension"
	"flowwright/internal/flow"
	"flowwright/internal/harness"
	"flowwright/internal/library"
	"flowwright/internal/memory"
	"flowwright/internal/speckit"
	"flowwright/internal/store"
	"flowwright/internal/workflow"
)

// App exposes core.Hub to the UI. Wails binds every exported method; the
// frontend calls them as window.go.main.App.<Method>(...) and receives hub
// events on the "hub:event" channel.
type App struct {
	ctx   context.Context
	hub   *core.Hub
	unsub func()
}

// lastCrash is the crash report of the app's last run, shown once.
var (
	lastCrash   *crashlog.Report
	lastCrashMu sync.Mutex
)

// LastCrash is the report of a crash that closed the app (or a flow's
// window) since it was last shown, once; nil when there is none.
func (a *App) LastCrash() *crashlog.Report {
	lastCrashMu.Lock()
	defer lastCrashMu.Unlock()
	r := lastCrash
	lastCrash = nil
	return r
}

// NewApp creates the hub.
func NewApp() (*App, error) { return newApp("") }

// newApp creates the hub with its data in storeDir ("" = the app's usual folder).
func newApp(storeDir string) (*App, error) { return newAppWith(core.Options{StoreDir: storeDir}) }

// newAppWith creates the hub with these options (a runner window's, say).
func newAppWith(o core.Options) (*App, error) {
	// a Finder-launched app gets a minimal PATH: borrow the login shell's so
	// claude, copilot, node, go and mvn are found
	core.UseLoginShellPath()
	exe, _ := os.Executable()
	o.AIShimExe = exe
	o.DataOutOfProjects = true // FlowWright's files stay out of the person's project unless they move them in
	h, err := core.New(o)
	if err != nil {
		return nil, err
	}
	return &App{hub: h}, nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.hub.Clipboard = func(text string) error { return runtime.ClipboardSetText(ctx, text) }
	a.hub.SetOnFocus(func() { // another window asked for this one (core/windows.go)
		runtime.WindowUnminimise(ctx)
		runtime.WindowShow(ctx)
		runtime.Show(ctx)
	})
	ch, unsub := a.hub.Bus.Subscribe(1024, nil)
	a.unsub = unsub
	go func() {
		for e := range ch {
			if e.Type == "workspace.opened" && a.hub.RunnerFlow() == "" { // the title names the folder
				runtime.WindowSetTitle(ctx, filepath.Base(e.Summary)+" — FlowWright")
			}
			runtime.EventsEmit(ctx, "hub:event", e)
		}
	}()
}

func (a *App) shutdown(context.Context) {
	if a.unsub != nil {
		a.unsub()
	}
	a.hub.Close()
}

// --- app & agent ---------------------------------------------------------

func (a *App) Info() core.Info                            { return val(a.hub.Info()) }
func (a *App) DetectCredentials() []core.CredentialSource { return val(a.hub.DetectCredentials()) }
func (a *App) SetAgent(name, token, model string) error   { return a.hub.SetAgent(name, token, model) }
func (a *App) ClearToken()                                { a.hub.ClearToken() }

// OpenNewWindow opens folder in a new FlowWright window ("" = one with no
// folder); a folder open in another window brings that one forward.
func (a *App) OpenNewWindow(folder string) (core.NewWindowResult, error) {
	return ok(a.hub.OpenNewWindow(folder))
}

// ChooseFolder asks for a folder without opening it here ("" = cancelled).
func (a *App) ChooseFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder to open in a new window", CanCreateDirectories: true})
}

// OpenRunnerWindow opens a flow in a FlowWright window of its own, where
// it can be run and watched apart from the rest of the app.
func (a *App) OpenRunnerWindow(flowID string) error { return a.hub.OpenRunnerWindow(flowID) }

// ExportTools returns a tool file (*.tools.json) with the named tools.
func (a *App) ExportTools(names, exts []string) (core.ToolExport, error) {
	return ok(a.hub.ExportTools(names, exts))
}

// PreviewToolImport lists the tools in a tool file for review before importing.
func (a *App) PreviewToolImport(data string) (core.ToolImportPreview, error) {
	return ok(a.hub.PreviewToolImport(data))
}

// ImportTools imports a tool file's tools (needing approval), by action per name.
func (a *App) ImportTools(data string, actions map[string]string) (core.ToolImportResult, error) {
	return ok(a.hub.ImportTools(data, actions))
}

// SetCopilotWeb sets which web pages Copilot may open in runs.
func (a *App) SetCopilotWeb(w agent.WebAccess) error { return a.hub.SetCopilotWeb(w) }

// --- workspace -----------------------------------------------------------

func (a *App) OpenWorkspace(path string) (core.WorkspaceState, error) {
	return ok(a.hub.OpenWorkspace(path))
}
func (a *App) Workspace() (core.WorkspaceState, error) { return ok(a.hub.Workspace()) }

// SetStorage moves the folder's FlowWright files: "local" (on this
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
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a file for the knowledge base"})
}

func (a *App) PickKnowledgeFolder() (string, error) {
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

// --- workflow ------------------------------------------------------------

func (a *App) Workflow() (*workflow.Workflow, error)  { return ok(a.hub.Workflow()) }
func (a *App) SaveWorkflow(w workflow.Workflow) error { return a.hub.SaveWorkflow(w) }
func (a *App) ResetWorkflow() error                   { return a.hub.ResetWorkflow() }
func (a *App) Compose(step, feedback string) (string, error) {
	return ok(a.hub.Compose(step, feedback))
}
func (a *App) RunStep(step string) (string, error) { return ok(a.hub.RunStep(step)) }

// RunPrompt runs a free-form playground prompt and returns the run id.
func (a *App) RunPrompt(prompt string, o core.PromptOptions) (string, error) {
	return ok(a.hub.RunPrompt(prompt, o))
}

// Decide answers a paused run's gate as a named person ("" = git's
// user.name). In the Spec workflow the decision is recorded first.
func (a *App) Decide(runID, kind, feedback, by string) error {
	return a.hub.DecideAs(runID, kind, feedback, by)
}
func (a *App) CancelRun(runID string) error { return a.hub.CancelRun(runID) }

// SliceProgress: how many slices of the work under way are done and left.
func (a *App) SliceProgress() (core.SliceProgress, error) { return ok(a.hub.SliceProgress()) }

// SteerRun sends an instruction to a running step's agent.
func (a *App) SteerRun(runID, text string) error { return a.hub.SteerRun(runID, text) }
func (a *App) Live() *core.LiveRun               { return val(a.hub.Live()) }

// MetricsValue: the hourly rate and prices behind Metrics' return on
// investment.
func (a *App) MetricsValue() core.ValueSettings { return val(a.hub.MetricsValue()) }

// SaveMetricsValue stores them.
func (a *App) SaveMetricsValue(v core.ValueSettings) (core.ValueSettings, error) {
	return ok(a.hub.SaveMetricsValue(v))
}

// RunHoursSaved is what a run added to hours saved, and how (History).
func (a *App) RunHoursSaved(runID string) (core.RunHours, error) {
	return ok(a.hub.RunHoursSaved(runID))
}

// SaveStepHours stores the team's hours per spec workflow step (empty: the
// defaults again).
func (a *App) SaveStepHours(hours map[string]float64) (core.HoursRules, error) {
	return ok(a.hub.SaveStepHours(hours))
}

// StepEstimate is what a step of the open workflow will cost (Copilot
// premium requests, or dollars from the history).
func (a *App) StepEstimate(step string) (core.Estimate, error) {
	return ok(a.hub.StepEstimate(step))
}

// EstimateWorkflow is what the steps not approved yet will cost.
func (a *App) EstimateWorkflow() (core.WorkflowEstimate, error) {
	return ok(a.hub.EstimateWorkflow())
}

// WorkflowSpend is what the open workflow's runs spent, all of them.
func (a *App) WorkflowSpend() (core.WorkflowSpend, error) { return ok(a.hub.WorkflowSpend()) }

// ModelMultipliers are the Copilot model multipliers set in Settings.
func (a *App) ModelMultipliers() map[string]float64 { return a.hub.ModelMultipliers() }

// SaveModelMultipliers sets them (0 or less removes a model).
func (a *App) SaveModelMultipliers(m map[string]float64) error {
	return a.hub.SaveModelMultipliers(m)
}

// ReportTimeSaved records the minutes an Ask AI answer saved, as its asker
// says (0 takes it back).
func (a *App) ReportTimeSaved(runID string, minutes int) (core.RunHours, error) {
	return ok(a.hub.ReportTimeSaved(runID, minutes))
}

// HoursSavedRules is how Metrics works out hours saved (its help page).
func (a *App) HoursSavedRules() core.HoursRules { return a.hub.HoursSavedRules() }

func (a *App) Runs(limit int) ([]store.Run, error)    { return ok(a.hub.Runs(limit)) }
func (a *App) AllRuns(limit int) ([]store.Run, error) { return ok(a.hub.AllRuns(limit)) }

// BringInFolder brings another folder's flows, knowledge bases, tools,
// connectors and skills into the shared library.
func (a *App) BringInFolder(dir string) (library.Report, error) { return a.hub.BringInFolder(dir) }
func (a *App) RunEvents(runID string) ([]bus.Event, error)      { return ok(a.hub.RunEvents(runID)) }

// RunEventsBrief is RunEvents with long values cut to about max characters
// (answers whole): for Ask AI, which shows a run rather than its record.
func (a *App) RunEventsBrief(runID string, max int) ([]bus.Event, error) {
	return ok(a.hub.RunEventsBrief(runID, max))
}
func (a *App) SearchHistory(q string, limit int) ([]store.Hit, error) {
	return ok(a.hub.SearchHistory(q, limit))
}

// lessons from reviews, and tool reliability (core/lessons.go, core/toolstats.go)
func (a *App) FlowLessons(flowID string) ([]store.Lesson, error) {
	return ok(a.hub.FlowLessons(flowID))
}
func (a *App) AddFlowLesson(flowID, step, text string) (store.Lesson, error) {
	return ok(a.hub.AddFlowLesson(flowID, step, text))
}
func (a *App) UpdateLesson(id int64, text string, off bool) error {
	return a.hub.UpdateLesson(id, text, off)
}
func (a *App) DeleteLesson(id int64) error                   { return a.hub.DeleteLesson(id) }
func (a *App) ToolStats() (map[string]store.ToolStat, error) { return ok(a.hub.ToolStats()) }

// the history database's size and copies; the trigger queue
func (a *App) HistoryDBInfo() store.DBInfo                 { return a.hub.Store.Info() }
func (a *App) BackupHistoryNow() (store.BackupFile, error) { return ok(a.hub.Store.Backup()) }
func (a *App) TriggerQueue() ([]core.QueueView, error)     { return ok(a.hub.TriggerQueue()) }
func (a *App) CancelQueued(id int64) error                 { return a.hub.CancelQueued(id) }
func (a *App) ToolArgExamples(tool string) ([]map[string]any, error) {
	return ok(a.hub.ToolArgExamples(tool))
}

// --- extensions ----------------------------------------------------------

func (a *App) Extensions() ([]extension.Extension, error) { return ok(a.hub.Extensions()) }
func (a *App) SaveExtension(e extension.Extension) (extension.Extension, error) {
	return ok(a.hub.SaveExtension(e))
}
func (a *App) ApproveExtension(name string) (extension.Extension, error) {
	return ok(a.hub.ApproveExtension(name))
}
func (a *App) DeleteExtension(name string) error { return a.hub.DeleteExtension(name) }
func (a *App) GenerateExtension(r core.GenerateRequest) (extension.Extension, error) {
	return ok(a.hub.GenerateExtension(r))
}

// ListLayout returns the headings of the Tools and Flows lists.
func (a *App) ListLayout() (core.ListLayout, error) { return ok(a.hub.Layout()) }

// SaveListLayout stores the headings of the Tools and Flows lists.
func (a *App) SaveListLayout(l core.ListLayout) (core.ListLayout, error) {
	return ok(a.hub.SaveLayout(l))
}

// ReadToolFile reads the tools in a tool file without saving them.
func (a *App) ReadToolFile(data string) ([]extension.Extension, error) {
	return ok(a.hub.ReadToolFile(data))
}

// ChartPNG saves a PNG of a chart (its SVG) in the project.
func (a *App) ChartPNG(svg, path string) (string, error) { return ok(a.hub.ChartPNG(svg, path)) }

// PendingQuestions are the ask_user questions waiting for you.
func (a *App) PendingQuestions() []core.QuestionRequest { return val(a.hub.PendingQuestions()) }

// AnswerQuestions sends your answers to waiting ask_user questions.
func (a *App) AnswerQuestions(id string, answers []builtin.Answer, recommended bool) error {
	return a.hub.AnswerQuestions(id, answers, recommended)
}

// SetFlowTags replaces a flow's tags.
func (a *App) SetFlowTags(id string, tags []string) ([]string, error) {
	return ok(a.hub.SetFlowTags(id, tags))
}

// RenameFlow renames a flow; its id (file) follows the name.
func (a *App) RenameFlow(id, name string) (core.FlowState, error) {
	return ok(a.hub.RenameFlow(id, name))
}

// RenameTool renames a project tool written in FlowWright.
func (a *App) RenameTool(old, name string) (extension.Extension, error) {
	return ok(a.hub.RenameTool(old, name))
}

// GenerateExtensionTrace writes or revises a tool and tells how: the
// prompt, the agent's reply and what it says it changed.
func (a *App) GenerateExtensionTrace(r core.GenerateRequest) (core.GenTrace, error) {
	return ok(a.hub.GenerateExtensionTrace(r))
}

// ToolFromReply reads a revised tool from a Prompt Playground answer.
func (a *App) ToolFromReply(text string, draft extension.Extension) (core.GenTrace, error) {
	return ok(a.hub.ToolFromReply(text, draft))
}

// SaveManagedLibraryFile adds or changes a file of a corporate skill and re-signs it (admin).
func (a *App) SaveManagedLibraryFile(name, file, content, oldFile string) ([]workflow.Library, error) {
	return ok(a.hub.SaveManagedLibraryFile(name, file, content, oldFile))
}

// DeleteManagedLibraryFile removes a file from a corporate skill and re-signs it (admin).
func (a *App) DeleteManagedLibraryFile(name, file string) ([]workflow.Library, error) {
	return ok(a.hub.DeleteManagedLibraryFile(name, file))
}

// SaveSkillFile creates, updates or renames a file in a project skill's folder.
func (a *App) SaveSkillFile(r core.SkillFileSave) ([]workflow.Library, error) {
	return ok(a.hub.SaveSkillFile(r))
}

// DeleteSkillFile moves a file of a project skill to the trash.
func (a *App) DeleteSkillFile(skill, file string) ([]workflow.Library, error) {
	return ok(a.hub.DeleteSkillFile(skill, file))
}

// GenerateScript has the AI write or revise a project script (not saved).
func (a *App) GenerateScript(r core.ScriptRequest) (core.ScriptDraft, error) {
	return ok(a.hub.GenerateScript(r))
}
func (a *App) TestExtension(e extension.Extension, question string) (extension.TestResult, error) {
	return ok(a.hub.TestExtension(e, question))
}

// TestExtensionWith tests a tool with files attached to the question;
// model ("" = the app's setting) picks the AI model for the test.
func (a *App) TestExtensionWith(e extension.Extension, question string, files []string, model string) (extension.TestResult, error) {
	return ok(a.hub.TestExtensionWith(e, question, files, model))
}

// CopilotExtensions lists your Copilot CLI extensions and the project's.
func (a *App) CopilotExtensions() []extension.CopilotExt { return val(a.hub.CopilotExtensions()) }

// LoadCopilotExtension copies one of your Copilot extensions into the project.
func (a *App) LoadCopilotExtension(name string, replace, install bool) (core.CopilotLoadResult, error) {
	return ok(a.hub.LoadCopilotExtension(name, replace, install))
}

// RemoveCopilotExtension archives the project's copy of an extension.
func (a *App) RemoveCopilotExtension(name string) (core.ArchiveResult, error) {
	return ok(a.hub.RemoveCopilotExtension(name))
}

// ArchiveTool deletes a project tool by moving it to .codegen/archive/<datetime>/.
func (a *App) ArchiveTool(name string) (core.ArchiveResult, error) {
	return ok(a.hub.ArchiveTool(name))
}

// GitHubUser says who is signed in to GitHub (the GitHub CLI), for greetings.
func (a *App) GitHubUser() core.GitHubUser { return val(a.hub.GitHubUser()) }

// Models lists the AI models each agent offers, for the model pickers.
func (a *App) Models() []core.AgentModels { return val(a.hub.Models()) }

// Libraries rescans the project's skills and scripts (corporate ones synced first).
func (a *App) Libraries() ([]workflow.Library, error) { return ok(a.hub.Libraries()) }

// SaveProjectLibrary creates or updates a project skill or script.
func (a *App) SaveProjectLibrary(r core.LibrarySave) ([]workflow.Library, error) {
	return ok(a.hub.SaveProjectLibrary(r))
}

// DeleteProjectLibrary moves a project skill or script to the trash.
func (a *App) DeleteProjectLibrary(path string) ([]workflow.Library, error) {
	return ok(a.hub.DeleteProjectLibrary(path))
}

// GitHubSkills fetches a GitHub repository or folder and lists the skills in it.
func (a *App) GitHubSkills(link string) (core.GitHubSkillList, error) {
	return ok(a.hub.GitHubSkills(link))
}

// ImportGitHubSkills copies the chosen skills from GitHub into the project.
func (a *App) ImportGitHubSkills(r core.GitHubSkillImport) ([]workflow.Library, error) {
	return ok(a.hub.ImportGitHubSkills(r))
}

// ManagedLibraries lists the corporate libraries (everyone can read them).
func (a *App) ManagedLibraries() []extension.ManagedLibrary { return val(a.hub.ManagedLibraries()) }

// SaveManagedLibrary signs and publishes a corporate skill (admin mode).
func (a *App) SaveManagedLibrary(name, desc, content string) ([]workflow.Library, error) {
	return ok(a.hub.SaveManagedLibrary(name, desc, content))
}

// DeleteManagedLibrary retires a corporate skill (admin mode).
func (a *App) DeleteManagedLibrary(name string) ([]workflow.Library, error) {
	return ok(a.hub.DeleteManagedLibrary(name))
}

// --- flow designer ---

// Flows lists the project's flows.
func (a *App) Flows() ([]flow.Summary, error) { return ok(a.hub.Flows()) }

// LoadFlow reads a flow.
func (a *App) LoadFlow(id string) (*flow.Flow, error) { return ok(a.hub.LoadFlow(id)) }

// NewFlow creates an empty flow.
func (a *App) NewFlow(name string) (*flow.Flow, error) { return ok(a.hub.NewFlow(name)) }

// SaveFlow stores a flow and returns its check results.
func (a *App) SaveFlow(f flow.Flow) (core.FlowState, error) { return ok(a.hub.SaveFlow(f)) }

// RunFlowTests runs a saved flow's tests; TryFlowTests those of a flow as
// it is being edited; KeepRunAsTest saves a finished run as a test.
func (a *App) RunFlowTests(id string) ([]flow.TestResult, error) { return ok(a.hub.RunFlowTests(id)) }
func (a *App) TryFlowTests(f flow.Flow) []flow.TestResult        { return val(a.hub.TryFlowTests(f)) }
func (a *App) KeepRunAsTest(runID, name string) (core.FlowState, error) {
	return ok(a.hub.KeepRunAsTest(runID, name))
}

// DeleteFlow removes a flow.
func (a *App) DeleteFlow(id string) error { return a.hub.DeleteFlow(id) }

// ValidateFlow checks a flow.
func (a *App) ValidateFlow(f flow.Flow) []flow.Issue { return val(a.hub.ValidateFlow(f)) }

// ExportFlow returns a portable flow file.
func (a *App) ExportFlow(id string) (string, error) { return ok(a.hub.ExportFlow(id)) }

// ImportFlow adds an exported flow to the project.
func (a *App) ImportFlow(data string) (core.FlowState, error) { return ok(a.hub.ImportFlow(data)) }

// PreviewFlowStep runs a merge, transform or output step on sample data.
func (a *App) PreviewFlowStep(f flow.Flow, nodeID string, sample flow.Data) core.FlowPreview {
	return val(a.hub.PreviewFlowStep(f, nodeID, sample))
}

// FlowShapes works out what data every step of a flow gets and gives.
func (a *App) FlowShapes(f flow.Flow, samples map[string]string) map[string]flow.StepShape {
	return val(a.hub.FlowShapes(f, samples))
}

// ParseSchema reads a JSON Schema, or learns one from example JSON.
func (a *App) ParseSchema(text string) (*flow.Schema, error) { return ok(flow.ParseSchema(text)) }

// DesignFlows asks the AI designer for flow options (new, or improvements of a flow).
func (a *App) DesignFlows(r core.DesignRequest) (core.DesignResult, error) {
	return ok(a.hub.DesignFlows(r))
}

// --- triggers (schedules) ---

// FlowTriggers lists a flow's triggers with their state ("" = every flow's).
func (a *App) FlowTriggers(flowID string) ([]core.TriggerView, error) {
	return ok(a.hub.FlowTriggers(flowID))
}

// PreviewSchedule lists a schedule's next run times.
func (a *App) PreviewSchedule(s flow.Schedule) ([]time.Time, error) {
	return ok(a.hub.PreviewSchedule(s))
}

// SaveTriggerSecrets keeps a trigger's secret values, encrypted on this computer.
func (a *App) SaveTriggerSecrets(flowID, triggerID string, values map[string]string) ([]string, error) {
	return ok(a.hub.SaveTriggerSecrets(flowID, triggerID, values))
}

// RunTriggerNow starts a trigger's run now.
func (a *App) RunTriggerNow(flowID, triggerID string) (core.FlowRunState, error) {
	return ok(a.hub.RunTriggerNow(flowID, triggerID))
}

// --- tool metadata and direct tests ---

// InspectTool works out a tool's parameters without AI.
func (a *App) InspectTool(e extension.Extension) (core.ToolInspect, error) {
	return ok(a.hub.InspectTool(e))
}

// RefineToolWithAI proposes a tool's parameters, output shape and test cases.
func (a *App) RefineToolWithAI(e extension.Extension, model, ask string) (core.ToolRefine, error) {
	return ok(a.hub.RefineToolWithAI(e, model, ask))
}

// SaveToolMeta saves a tool's parameters, output shape and test cases.
func (a *App) SaveToolMeta(name string, m extension.ToolMeta) (extension.Extension, error) {
	return ok(a.hub.SaveToolMeta(name, m))
}

// SaveToolGuide saves a tool's usage guide (nil removes it).
func (a *App) SaveToolGuide(name string, g *extension.ToolGuide) (extension.Extension, error) {
	return ok(a.hub.SaveToolGuide(name, g))
}

// GenerateToolGuide drafts a tool's usage guide with AI.
func (a *App) GenerateToolGuide(e extension.Extension, model, ask string) (core.ToolGuideDraft, error) {
	return ok(a.hub.GenerateToolGuide(e, model, ask))
}

// RunToolExample runs one example of a tool's guide.
func (a *App) RunToolExample(e extension.Extension, ex extension.ToolExample, secrets map[string]string) (core.ToolRun, error) {
	return ok(a.hub.RunToolExample(e, ex, secrets))
}

// RunToolWith runs a tool with the test form's arguments.
func (a *App) RunToolWith(e extension.Extension, args map[string]any, secrets map[string]string, expect *extension.ToolExpect) (core.ToolRun, error) {
	return ok(a.hub.RunToolWith(e, args, secrets, expect))
}

// RunToolTests runs a tool's test cases.
func (a *App) RunToolTests(e extension.Extension, tests []extension.ToolTest, secrets map[string]string) ([]core.ToolTestResult, error) {
	return ok(a.hub.RunToolTests(e, tests, secrets))
}

// --- flow wizard: requirements → clarify → plan → draft flows → apply ---

// WizardList lists the project's flow wizard sessions.
func (a *App) WizardList() ([]core.WizardSummary, error) { return ok(a.hub.WizardList()) }

// WizardLoad returns one flow wizard session.
func (a *App) WizardLoad(id string) (core.WizardSession, error) { return ok(a.hub.WizardLoad(id)) }

// WizardDelete removes a flow wizard session (to the trash).
func (a *App) WizardDelete(id string) error { return a.hub.WizardDelete(id) }

// WizardStart starts a session: the AI derives the requirements and asks.
func (a *App) WizardStart(request, model string) (core.WizardSession, error) {
	return ok(a.hub.WizardStart(request, model))
}

// WizardStartWith starts a session with the start page's answers (how
// often it runs, without AI, chat afterwards).
func (a *App) WizardStartWith(request, model string, in core.WizIntent) (core.WizardSession, error) {
	return ok(a.hub.WizardStartWith(request, model, in))
}

// WizardUpdate saves edits (answers, requirements, plan…) without the AI.
func (a *App) WizardUpdate(id string, e core.WizardEdit) (core.WizardSession, error) {
	return ok(a.hub.WizardUpdate(id, e))
}

// WizardClarify sends the answers to the AI, which updates the requirements.
func (a *App) WizardClarify(id string, e core.WizardEdit) (core.WizardSession, error) {
	return ok(a.hub.WizardClarify(id, e))
}

// WizardPlan has the AI write or revise the plan.
func (a *App) WizardPlan(id, feedback string) (core.WizardSession, error) {
	return ok(a.hub.WizardPlan(id, feedback))
}

// WizardDraft makes draft flows from the plan.
func (a *App) WizardDraft(id string, n int, feedback string) (core.WizardSession, error) {
	return ok(a.hub.WizardDraft(id, n, feedback))
}

// WizardRevise has the AI revise one draft.
func (a *App) WizardRevise(id, draftID, feedback string) (core.WizardSession, error) {
	return ok(a.hub.WizardRevise(id, draftID, feedback))
}

// WizardDiscard hides (or restores) a draft.
func (a *App) WizardDiscard(id, draftID string, discard bool) (core.WizardSession, error) {
	return ok(a.hub.WizardDiscard(id, draftID, discard))
}

// WizardSaveDraftTest changes a draft's sample data and tries it again.
func (a *App) WizardSaveDraftTest(id, draftID string, test flow.DryTest) (core.WizardSession, error) {
	return ok(a.hub.WizardSaveDraftTest(id, draftID, test))
}

// WizardRunDraft runs a draft for real without saving it as a flow.
func (a *App) WizardRunDraft(id, draftID string, o core.FlowRunOptions) (core.FlowRunState, error) {
	return ok(a.hub.WizardRunDraft(id, draftID, o))
}

// WizardApply saves a draft as a flow.
func (a *App) WizardApply(id, draftID, name string) (core.FlowState, error) {
	return ok(a.hub.WizardApply(id, draftID, name))
}

// SaveFlowVersion saves a flow as a new version of another.
func (a *App) SaveFlowVersion(baseID string, f flow.Flow) (core.FlowState, error) {
	return ok(a.hub.SaveFlowVersion(baseID, f))
}

// FixFlowStep asks the AI for a changed definition of one step of a run.
func (a *App) FixFlowStep(r core.StepFixRequest) (core.StepFix, error) {
	return ok(a.hub.FixFlowStep(r))
}

// TryStepFix runs a trial of a changed step on an unsaved copy of the flow.
func (a *App) TryStepFix(f core.StepFix) (core.FlowRunState, error) { return ok(a.hub.TryStepFix(f)) }

// ApplyStepFix writes a trial's changed steps into the saved flow.
func (a *App) ApplyStepFix(runID string) (core.FlowState, error) {
	return ok(a.hub.ApplyStepFix(runID))
}

// Running part of a flow again (flowrerun.go).
func (a *App) PlanRerun(runID, stepID string) (core.RerunPlan, error) {
	return ok(a.hub.PlanRerun(runID, stepID))
}
func (a *App) RerunFromStep(r core.RerunRequest) (core.FlowRunState, error) {
	return ok(a.hub.RerunFromStep(r))
}
func (a *App) TryStepEdit(runID string, n flow.Node) (core.FlowRunState, error) {
	return ok(a.hub.TryStepEdit(runID, n))
}
func (a *App) SaveTrialAsVersion(runID string) (core.FlowState, error) {
	return ok(a.hub.SaveTrialAsVersion(runID))
}
func (a *App) TryVersionOnRun(flowID, runID string) (core.FlowRunState, error) {
	return ok(a.hub.TryVersionOnRun(flowID, runID))
}
func (a *App) VersionRuns(flowID string) ([]store.Run, error) { return ok(a.hub.VersionRuns(flowID)) }

// ArchiveRuns archives (or restores) runs.
func (a *App) ArchiveRuns(ids []string, archived bool) (int, error) {
	return ok(a.hub.ArchiveRuns(ids, archived))
}

// GroupRuns puts runs in a group ("" removes them from it).
func (a *App) GroupRuns(ids []string, group string) error { return a.hub.GroupRuns(ids, group) }

// RunGroups lists the groups runs use.
func (a *App) RunGroups() []string { return val(a.hub.RunGroups()) }

// NotifySettings returns which waits send an OS notification.
func (a *App) NotifySettings() core.NotifySettings { return a.hub.NotifySettings() }

// SaveNotifySettings stores which waits send an OS notification.
func (a *App) SaveNotifySettings(s core.NotifySettings) (core.NotifySettings, error) {
	return ok(a.hub.SaveNotifySettings(s))
}

// SetWindowFocused: the UI says whether this window has the focus (no OS
// notifications while it has).
func (a *App) SetWindowFocused(on bool) { a.hub.SetWindowFocused(on) }

// Housekeeping returns the auto-archive settings.
func (a *App) Housekeeping() core.HousekeepingSettings { return val(a.hub.Housekeeping()) }

// SaveHousekeeping stores the auto-archive settings and applies them.
func (a *App) SaveHousekeeping(s core.HousekeepingSettings) (core.HousekeepingSettings, error) {
	return ok(a.hub.SaveHousekeeping(s))
}

// WorkAreaSpace: what the open project's .codegen and FlowWright's data
// folder take on disk.
func (a *App) WorkAreaSpace() core.WorkAreaSpace { return a.hub.WorkAreaSpace() }

// CleanUpNow applies the housekeeping settings now.
func (a *App) CleanUpNow() core.HousekeepingSettings { return a.hub.CleanUpNow() }

// PlanCondense says what condensing a knowledge base would do.
func (a *App) PlanCondense(id string) (core.CondensePlan, error) { return a.hub.PlanCondense(id) }

// CondenseKnowledgeBase starts condensing a knowledge base.
func (a *App) CondenseKnowledgeBase(id string) (core.CondenseState, error) {
	return ok(a.hub.CondenseKnowledgeBase(id))
}

// CondenseStatus is a knowledge base's condensing as it stands.
func (a *App) CondenseStatus(id string) (core.CondenseState, error) {
	return ok(a.hub.CondenseStatus(id))
}

// StopCondense stops a knowledge base's condensing.
func (a *App) StopCondense(id string) error { return a.hub.StopCondense(id) }

// CondensedDocument is one document's condensed version.
func (a *App) CondensedDocument(id, name string) (core.CondensedDocument, error) {
	return ok(a.hub.CondensedDocument(id, name))
}

// ReviewCondensed approves or rejects condensed versions ("" undoes it).
func (a *App) ReviewCondensed(id string, names []string, verdict string) (core.CondenseState, error) {
	return ok(a.hub.ReviewCondensed(id, names, verdict))
}

// SetKnowledgeUse says what a knowledge base's search reads.
func (a *App) SetKnowledgeUse(id, use string) (core.KnowledgeBase, error) {
	return ok(a.hub.SetKnowledgeUse(id, use))
}

// ProposeFeedback turns feedback on an answer into proposals.
func (a *App) ProposeFeedback(r core.FeedbackRequest) (core.FeedbackProposals, error) {
	return ok(a.hub.ProposeFeedback(r))
}

// ApplyFeedback adds an accepted proposal to a knowledge base or a skill.
func (a *App) ApplyFeedback(p core.FeedbackProposal) (core.FeedbackApplied, error) {
	return a.hub.ApplyFeedback(p)
}

// KnowledgeChanged lists the knowledge bases whose files changed since
// they were indexed.
func (a *App) KnowledgeChanged() ([]string, error) { return ok(a.hub.KnowledgeChanged()) }

// Tags returns the project's knowledge base and skill tags.
func (a *App) Tags() (map[string][]string, error) { return ok(a.hub.Tags()) }

// SetTags replaces a knowledge base's or a skill's tags.
func (a *App) SetTags(key string, tags []string) (map[string][]string, error) {
	return ok(a.hub.SetTags(key, tags))
}

// ToolTags returns every tool's tags.
func (a *App) ToolTags() map[string][]string { return val(a.hub.ToolTags()) }

// SetToolTags replaces one tool's tags.
func (a *App) SetToolTags(tool string, tags []string) (map[string][]string, error) {
	return ok(a.hub.SetToolTags(tool, tags))
}

// Connectors lists the project's connectors (Knowledge › Connectors).
func (a *App) Connectors() ([]core.Connector, error) { return ok(a.hub.Connectors()) }

// SpecRequirements: a Spec Kit feature's requirements with their EARS
// check, and its indexed documents ("" = the current feature).
func (a *App) SpecRequirements(feature string) (core.SpecReport, error) {
	return a.hub.SpecRequirements(feature)
}

// StepQueue: a tracked Spec workflow step's items (Clarify, Plan, Tasks: the
// requirements; Implement: the tasks) and where each stands.
func (a *App) StepQueue(step string) (core.StepQueueView, error) { return a.hub.StepQueue(step) }

// SetStepQueue sets how open items run (together, per requirement, one per
// item) and whether verified tasks are accepted without review.
func (a *App) SetStepQueue(step, runs string, auto bool) (core.StepQueueView, error) {
	return a.hub.SetStepQueue(step, runs, auto)
}

// RunQueue runs a step's open items; StopQueue stops them after the run
// going on now.
func (a *App) RunQueue(step string) error  { return a.hub.RunQueue(step) }
func (a *App) StopQueue(step string) error { return a.hub.StopQueue(step) }

// QueueItemAction: accept, redo (with feedback), waive (with a reason) or
// reopen one item.
func (a *App) QueueItemAction(step, id, action, note string) (core.StepQueueView, error) {
	return a.hub.QueueItemAction(step, id, action, note)
}

// SetItemBudget caps what a run of open items may spend per item.
func (a *App) SetItemBudget(step string, usd float64, tokens int) (core.StepQueueView, error) {
	return a.hub.SetItemBudget(step, usd, tokens)
}

// ExportPreset writes the templates as a Spec Kit preset and gives its folder.
func (a *App) ExportPreset() (string, error) { return a.hub.ExportPreset() }

// SetQueueParallel sets how many runs of open [P] tasks may go at once.
func (a *App) SetQueueParallel(step string, n int) (core.StepQueueView, error) {
	return a.hub.SetQueueParallel(step, n)
}

// SpecAttention: tracked steps with items waiting for a person (Home).
func (a *App) SpecAttention() []core.SpecWaiting { return a.hub.SpecAttention() }

// ApproveQueue approves a tracked step once every item is done or waived.
func (a *App) ApproveQueue(step, by string) error { return a.hub.ApproveQueueAs(step, by) }

// PrepareTracking: one AI run that numbers a feature's design elements and
// tags its tasks, for a feature planned before traceability.
func (a *App) PrepareTracking(feature string) (string, error) { return a.hub.PrepareTracking(feature) }

// ExportTrace writes the traceability matrix as Markdown or CSV next to
// the spec and gives its path.
func (a *App) ExportTrace(feature, format string) (string, error) {
	return a.hub.ExportTrace(feature, format)
}

// FixRequirementCase puts the EARS keywords of requirements in capitals.
func (a *App) FixRequirementCase(feature string, ids []string) (core.SpecReport, error) {
	return a.hub.FixRequirementCase(feature, ids)
}

// SaveConnector adds or changes a connector: a tool with its configuration
// fixed and the parameters the AI decides per call.
func (a *App) SaveConnector(c core.Connector) (core.Connector, error) {
	return ok(a.hub.SaveConnector(c))
}

// DeleteConnector removes a connector.
func (a *App) DeleteConnector(id string) error { return a.hub.DeleteConnector(id) }

// PrepareConnectors checks connectors before an AI run: their tools and
// credentials, got now (asked for when missing).
func (a *App) PrepareConnectors(ids []string) ([]core.ConnectorCheck, error) {
	return a.hub.PrepareConnectors(a.ctx, ids)
}

// ConnectorCredentials says where each credential of a connector comes
// from (its own, or its tool's); with no id, those of tool.
func (a *App) ConnectorCredentials(id, tool string) ([]core.ConnectorCredential, error) {
	return a.hub.ConnectorCredentials(id, tool)
}

// SetConnectorSecret keeps a connector's own credential, for the session
// or saved for the project.
func (a *App) SetConnectorSecret(id, name, value, scope string) error {
	return a.hub.SetConnectorSecret(id, name, value, scope)
}

// ExecutedIn: what ran in these runs (each tool and command, its
// arguments, whether it worked, the start of what it gave), as text for an
// AI that continues from them.
func (a *App) ExecutedIn(runs []string) string { return a.hub.ExecutedIn(runs) }

// SetChatConnectors sets the connectors a chat session can use.
func (a *App) SetChatConnectors(flowID, id string, ids []string) (chat.Session, error) {
	return ok(a.hub.SetChatConnectors(flowID, id, ids))
}

// SetChatSkills sets the skills added to a chat session.
func (a *App) SetChatSkills(flowID, id string, skills []chat.Skill) (chat.Session, error) {
	return ok(a.hub.SetChatSkills(flowID, id, skills))
}

// ToolConnections lists the project's saved tool parameters.
func (a *App) ToolConnections() (map[string]core.ToolConnection, error) {
	return ok(a.hub.ToolConnections())
}

// SaveToolConnection saves (or, with no arguments, forgets) a tool's
// parameters for the project.
func (a *App) SaveToolConnection(tool string, args map[string]string) (map[string]core.ToolConnection, error) {
	return ok(a.hub.SaveToolConnection(tool, args))
}

// RunConnector runs a tool now and saves what it gave for the conversation.
func (a *App) RunConnector(tool string, args map[string]string) (core.ConnectorData, error) {
	return ok(a.hub.RunConnector(tool, args))
}

// KnowledgeBases lists the project's knowledge bases.
func (a *App) KnowledgeBases() ([]core.KnowledgeBase, error) { return ok(a.hub.KnowledgeBases()) }

// SaveKnowledgeBase adds or changes a knowledge base (not indexed yet).
func (a *App) SaveKnowledgeBase(kb core.KnowledgeBase) (core.KnowledgeBase, error) {
	return ok(a.hub.SaveKnowledgeBase(kb))
}

// ExistingFiles keeps the paths a preview can open (the links a prompt
// shows: it names files the step will write).
func (a *App) ExistingFiles(paths []string) []string { return a.hub.ExistingFiles(paths) }

// TrackLeads names the lead persona of each step of an existing-project
// track.
func (a *App) TrackLeads() (map[string]core.StepLead, error) { return ok(a.hub.TrackLeads()) }

// BuildCheck reads the project's build files and checks the tools they need.
func (a *App) BuildCheck() (core.BuildCheck, error) { return ok(a.hub.BuildCheck()) }

// SaveBuildCommands keeps the person's own build commands.
func (a *App) SaveBuildCommands(cmds []core.CheckCommand) (core.BuildCheck, error) {
	return ok(a.hub.SaveBuildCommands(cmds))
}

// RunBuildCheck installs the dependencies, builds and tests, in the background.
func (a *App) RunBuildCheck() (core.BuildCheck, error) { return ok(a.hub.RunBuildCheck()) }

// SkipBuildCheck lets the code-changing steps go ahead without a working build.
func (a *App) SkipBuildCheck(why string) (core.BuildCheck, error) {
	return ok(a.hub.SkipBuildCheck(why))
}

// Works lists the project's pieces of Spec workflow work, for a chat
// about one.
func (a *App) Works() ([]core.WorkRef, error) { return ok(a.hub.Works()) }

// Revisions lists the proposed revisions of work documents ("" = all).
func (a *App) Revisions(work string) ([]core.Revision, error) { return ok(a.hub.Revisions(work)) }

// ApplyRevision writes a proposed revision and records it.
func (a *App) ApplyRevision(id string) (core.Revision, error) { return ok(a.hub.ApplyRevision(id, "")) }

// DeclineRevision declines a proposed revision.
func (a *App) DeclineRevision(id string) (core.Revision, error) {
	return ok(a.hub.DeclineRevision(id, ""))
}

// CodeMap reads and checks the baseline's index of the code (index.md,
// code-units/, glossary.md).
func (a *App) CodeMap() (core.CodeMap, error) { return ok(a.hub.CodeMapOf()) }

// FixCodeMap sends the code map's broken links back to Discover.
func (a *App) FixCodeMap() (string, error) { return ok(a.hub.FixCodeMap()) }

// OpenQuestionsOf lists the open questions a track step's document has.
func (a *App) OpenQuestionsOf(stepID string) (core.OpenQuestions, error) {
	return ok(a.hub.OpenQuestionsOf(stepID))
}

// AnswerOpenQuestions sends a person's answers to a step's open questions.
func (a *App) AnswerOpenQuestions(stepID string, answers []core.QuestionAnswer) (string, error) {
	return ok(a.hub.AnswerOpenQuestions(stepID, answers))
}

// MetricsRows lists the usage ledger's entries in a time range, as rows
// Activity › Metrics filters and groups.
func (a *App) MetricsRows(r core.MetricsRange) ([]core.MetricsRow, error) {
	return ok(a.hub.MetricsRows(r))
}

// MetricsRowsPacked is MetricsRows in a compact form, for the Metrics screen.
func (a *App) MetricsRowsPacked(r core.MetricsRange) (core.PackedRows, error) {
	return ok(a.hub.MetricsRowsPacked(r))
}

// KnowledgeDocuments lists what a knowledge base's index holds.
func (a *App) KnowledgeDocuments(id string) ([]chat.Entry, error) {
	return ok(a.hub.KnowledgeDocuments(id))
}

// KnowledgeDocument is one of a knowledge base's documents, as indexed.
func (a *App) KnowledgeDocument(id, name string) (core.KBDoc, error) {
	return ok(a.hub.KnowledgeDocument(id, name))
}

// SearchKnowledgeBase is what a search finds in one knowledge base.
func (a *App) SearchKnowledgeBase(id, q string) ([]core.KBHit, error) {
	return ok(a.hub.SearchKnowledgeBase(id, q))
}

// KnowledgeBrief is sent with a question: what the connected knowledge
// bases hold, and the passages a search for the question finds in them.
func (a *App) KnowledgeBrief(ids []string, q string) (string, error) {
	return ok(a.hub.KnowledgeBrief(ids, q))
}

// SavedNotes is what SaveKnowledgeNotes made: the knowledge base, indexed,
// and the notes file's project path.
type SavedNotes struct {
	KB   core.KnowledgeBase `json:"kb"`
	File string             `json:"file"`
}

// SaveKnowledgeNotes saves a conversation's condensed notes into a
// knowledge base (Flows › Start › Save as knowledge) and indexes it.
func (a *App) SaveKnowledgeNotes(n core.KnowledgeNotes) (SavedNotes, error) {
	kb, file, err := a.hub.SaveKnowledgeNotes(n)
	return ok(SavedNotes{kb, file}, err)
}

// IndexKnowledgeBase reads a knowledge base's sources and rebuilds its index.
func (a *App) IndexKnowledgeBase(id string) (core.KnowledgeBase, error) {
	return ok(a.hub.IndexKnowledgeBase(id))
}

// DeleteKnowledgeBase removes a knowledge base and its index.
func (a *App) DeleteKnowledgeBase(id string) error { return a.hub.DeleteKnowledgeBase(id) }

// ToolCategories returns every tool's category (Connector, Data
// transformer, Knowledge, Action), worked out or chosen.
func (a *App) ToolCategories() map[string]core.ToolCategory { return a.hub.ToolCategories() }

// SetToolCategory chooses a project tool's category ("" works it out again).
func (a *App) SetToolCategory(tool, category string) (map[string]core.ToolCategory, error) {
	return ok(a.hub.SetToolCategory(tool, category))
}

// FlowOps lists the designer's transformations, merge modes and formats.
func (a *App) FlowOps() map[string]any { return val(a.hub.FlowOps()) }

// --- flow runs ---

// FlowCommands lists a flow's command steps and whether each is approved.
func (a *App) FlowCommands(id string) ([]core.FlowCommand, error) { return ok(a.hub.FlowCommands(id)) }

// ApproveFlowCommands approves the commands of these steps for the open project.
func (a *App) ApproveFlowCommands(id string, steps []string) ([]core.FlowCommand, error) {
	return ok(a.hub.ApproveFlowCommands(id, steps))
}

// FlowAIActions / SetFlowAIActions: what a flow's AI steps may do without
// asking (flowaiapprovals.go).
func (a *App) FlowAIActions(id string) (core.FlowAIActions, error) {
	return ok(a.hub.FlowAIActions(id))
}
func (a *App) SetFlowAIActions(id string, kinds []string) (core.FlowAIActions, error) {
	return ok(a.hub.SetFlowAIActions(id, kinds))
}

// RunFlow starts a flow run.
func (a *App) RunFlow(id string, o core.FlowRunOptions) (core.FlowRunState, error) {
	return ok(a.hub.RunFlow(id, o))
}

// FlowRun returns a run's current or final state.
func (a *App) FlowRun(id string) (core.FlowRunState, error) { return ok(a.hub.FlowRun(id)) }

// FlowRuns lists recorded flow runs.
func (a *App) FlowRuns(limit int) ([]store.Run, error) { return ok(a.hub.FlowRuns(limit)) }

// DecideFlow answers a run waiting for review.
func (a *App) DecideFlow(runID string, d core.FlowDecision) error { return a.hub.DecideFlow(runID, d) }

// StopFlowRun stops a run.
func (a *App) StopFlowRun(runID string) error { return a.hub.StopFlowRun(runID) }

// FlowCredentials lists the secrets a flow's tools need.
func (a *App) FlowCredentials(id string) ([]core.FlowCredential, error) {
	return ok(a.hub.FlowCredentials(id))
}

// SaveSecretToKeychain keeps a secret in the system keychain.
func (a *App) SaveSecretToKeychain(name, value string) error {
	return a.hub.SaveSecretToKeychain(name, value)
}

// RemoveSecretFromKeychain deletes a stored secret.
func (a *App) RemoveSecretFromKeychain(name string) error {
	return a.hub.RemoveSecretFromKeychain(name)
}

// ProjectSecrets lists the project's encrypted secrets (names only).
func (a *App) ProjectSecrets() ([]core.ProjectSecret, error) { return ok(a.hub.ProjectSecrets()) }

// SetProjectSecret saves a project secret ({{project_secret.NAME}}); an
// empty value changes only its description.
func (a *App) SetProjectSecret(name, value, desc string) error {
	return a.hub.SetProjectSecret(name, value, desc)
}

// DeleteProjectSecret removes a project secret.
func (a *App) DeleteProjectSecret(name string) error { return a.hub.DeleteProjectSecret(name) }

// SecretRefUses lists the project and keychain secrets the flows read.
func (a *App) SecretRefUses() ([]core.SecretRefUse, error) { return ok(a.hub.SecretRefUses()) }

// KeychainAvailable reports whether the system keychain can be used.
func (a *App) KeychainAvailable() bool { return core.KeychainAvailable() }

// --- run results and continuing conversations ---

// RunResults returns a run's results folder (written when the run ended).
func (a *App) RunResults(id string) (core.RunResults, error) { return ok(a.hub.Results(id)) }

// RunThread returns the runs id continues from, oldest first, ending with id.
func (a *App) RunThread(id string) ([]core.RunDigest, error) { return ok(a.hub.Thread(id)) }

// RecentRuns lists recent runs of every kind (to continue from).
func (a *App) RecentRuns(limit int) ([]core.RunDigest, error) { return ok(a.hub.RecentRuns(limit)) }

// RevealPath shows a project path in the file manager.
func (a *App) RevealPath(rel string) error { return a.hub.RevealPath(rel) }

// PreviewFile returns a file's content for the quick-preview panel.
func (a *App) PreviewFile(path string) (core.FilePreview, error) { return ok(a.hub.PreviewFile(path)) }

// SaveAttachment stores a pasted, dropped or picked file (base64) in the
// workspace for a test question.
func (a *App) SaveAttachment(name, dataB64 string) (core.Attachment, error) {
	return ok(a.hub.SaveAttachment(name, dataB64))
}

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
// AgentTools lists the built-in and FlowWright tools agents are offered.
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

// --- admin -----------------------------------------------------------------

func (a *App) AdminStatus() core.AdminStatus { return val(a.hub.AdminStatus()) }
func (a *App) CreateAdminKey(name, passphrase string) (core.AdminStatus, error) {
	return ok(a.hub.CreateAdminKey(name, passphrase))
}
func (a *App) UnlockAdmin(passphrase string) (core.AdminStatus, error) {
	return ok(a.hub.UnlockAdmin(passphrase))
}
func (a *App) LockAdmin() { a.hub.LockAdmin() }

// FlowWright's home (~/.flowwright) and the admin-only move to it
func (a *App) FlowWrightHome() core.HomeStatus { return a.hub.FlowWrightHome() }
func (a *App) RequestHomeMove() (core.HomeStatus, error) {
	return ok(a.hub.RequestHomeMove())
}
func (a *App) CancelHomeMove() (core.HomeStatus, error) { return ok(a.hub.CancelHomeMove()) }

// --- secrets key (item 8 of the security review) ---------------------------

func (a *App) SecretKeyStatus() core.SecretKeyStatus { return a.hub.SecretKeyStatus() }
func (a *App) ProtectSecretKey(passphrase string) (core.SecretKeyStatus, error) {
	return ok(a.hub.ProtectSecretKey(passphrase))
}
func (a *App) UnlockSecretKey(passphrase string) (core.SecretKeyStatus, error) {
	return ok(a.hub.UnlockSecretKey(passphrase))
}
func (a *App) LockSecretKey() core.SecretKeyStatus { return a.hub.LockSecretKey() }
func (a *App) AdminPolicySnippet() (string, error) { return ok(a.hub.AdminPolicySnippet()) }
func (a *App) TrustAdminKey(name, publicKey string) error {
	return a.hub.TrustAdminKey(name, publicKey)
}
func (a *App) UntrustAdminKey(id string) error     { return a.hub.UntrustAdminKey(id) }
func (a *App) ManagedTools() []extension.Extension { return val(a.hub.ManagedTools()) }
func (a *App) DeleteManagedTool(name string) error { return a.hub.DeleteManagedTool(name) }
func (a *App) SaveManagedTool(e extension.Extension) (extension.Extension, error) {
	return ok(a.hub.SaveManagedTool(e))
}

func (a *App) SetSecret(name, value string)                { a.hub.SetSecret(name, value) }
func (a *App) SecretStatus(names []string) map[string]bool { return val(a.hub.SecretStatus(names)) }

// Signed-in sites (core/browser.go): the domains browse_page may read,
// the sign-in window, and forgetting the sign-ins.
func (a *App) BrowserState() browser.State { return a.hub.BrowserState() }
func (a *App) SetBrowserDomains(domains []string) (browser.State, error) {
	return ok(a.hub.SetBrowserDomains(domains))
}
func (a *App) SetBrowserSignInHosts(hosts []string) (browser.State, error) {
	return ok(a.hub.SetBrowserSignInHosts(hosts))
}
func (a *App) BrowserSignIn(url string) error              { return a.hub.BrowserSignIn(url) }
func (a *App) BrowserSignOut() error                       { return a.hub.BrowserSignOut() }
func (a *App) BrowserTestRead(url string) core.BrowserTest { return a.hub.BrowserTestRead(url) }

// ReadLinkPage reads the page a clicked link points to, for the reader panel.
func (a *App) ReadLinkPage(url string) core.LinkPage { return a.hub.ReadLinkPage(url) }

// OpenURL opens a web (or mailto) address in the person's own browser: a
// link never takes over the app's window.
func (a *App) OpenURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return fmt.Errorf("only web and mail addresses open in the browser")
	}
	if a.ctx == nil {
		return fmt.Errorf("the app is not ready")
	}
	runtime.BrowserOpenURL(a.ctx, u.String())
	return nil
}

// SecretInfo says where each secret's value will come from (session, env, ask).
func (a *App) SecretInfo(secrets []extension.Secret) []core.SecretState {
	return val(a.hub.SecretInfo(secrets))
}

// ProjectPermissions are the project's "always allow" rules
// (.codegen/permissions.json), for Settings › Approvals.
func (a *App) ProjectPermissions() ([]core.PermissionRule, error) { return a.hub.ProjectPermissions() }

// RemoveProjectPermission removes an "always allow" rule.
func (a *App) RemoveProjectPermission(tool, match string) error {
	return a.hub.RemoveProjectPermission(tool, match)
}

// AnswerPermission answers a "permission.request": decision is once, run,
// conversation, project, project-scope or deny.
func (a *App) AnswerPermission(id, decision, note string) error {
	return a.hub.AnswerPermission(id, decision, note)
}

// AnswerSecrets answers a "secret.request" event; remember keeps the values for the session.
func (a *App) AnswerSecrets(id string, values map[string]string, remember bool) error {
	return a.hub.AnswerSecrets(id, values, remember)
}

// CancelSecrets declines a "secret.request"; the tool call fails.
func (a *App) CancelSecrets(id string) error { return a.hub.CancelSecrets(id) }

// --- packages & proxy ----------------------------------------------------

func (a *App) PackageSettings() (core.PackageView, error) { return ok(a.hub.PackageSettings()) }
func (a *App) SavePackageSettings(s extension.PackageSettings) error {
	return a.hub.SavePackageSettings(s)
}
func (a *App) CheckRegistries() ([]extension.RegistryCheck, error) {
	return ok(a.hub.CheckRegistries())
}

// PickCAFile lets the user choose the corporate root CA bundle (PEM).
func (a *App) PickCAFile() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose the corporate CA bundle",
		Filters: []runtime.FileFilter{{DisplayName: "Certificates", Pattern: "*.pem;*.crt;*.cer"}}})
}

// --- Chatflows (core/chatflow.go) ---------------------------------------------

// Chatflows lists the project's Chatflows.
func (a *App) Chatflows() ([]core.ChatflowInfo, error) { return ok(a.hub.Chatflows()) }

// ChatSessions lists a Chatflow's chat sessions ("" for all).
func (a *App) ChatSessions(flowID string) ([]chat.Session, error) {
	return ok(a.hub.ChatSessions(flowID))
}

// ChatSession reads one chat session.
func (a *App) ChatSession(flowID, id string) (chat.Session, error) {
	return ok(a.hub.ChatSession(flowID, id))
}

// ChatMessages reads a chat session's conversation.
func (a *App) ChatMessages(flowID, id string) ([]chat.Message, error) {
	return ok(a.hub.ChatMessages(flowID, id))
}

// ChatCatalog lists a chat session's indexed data: tables and documents.
func (a *App) ChatCatalog(flowID, id string) ([]chat.Entry, error) {
	return ok(a.hub.ChatCatalog(flowID, id))
}

// ChatData reads one of a chat session's data items.
func (a *App) ChatData(flowID, id, name string) (string, error) {
	return ok(a.hub.ChatData(flowID, id, name))
}

// StartChatSession starts a chat session with the Chatflow's inputs.
// ChatMemory lists a Chatflow's memories, or those a search finds
// ("year:2026 kind:recipe revenue").
func (a *App) ChatMemory(flowID, query string) ([]memory.Memory, error) {
	return ok(a.hub.ChatMemory(flowID, query))
}

// ChatSummaries lists a Chatflow's latest session summaries.
// UserPreferences returns the person's preferences (Settings › Your preferences).
func (a *App) UserPreferences() core.UserPreferences { return a.hub.UserPreferences() }

// SaveUserPreferences stores them.
func (a *App) SaveUserPreferences(p core.UserPreferences) (core.UserPreferences, error) {
	return a.hub.SaveUserPreferences(p)
}

// ProjectPreferences reads the open project's .codegen/preferences.md.
func (a *App) ProjectPreferences() (core.ProjectPreferences, error) {
	return a.hub.ProjectPreferences()
}

// MoveToUserPreferences moves a Chatflow preference to the person's preferences.
func (a *App) MoveToUserPreferences(flowID, id string) (core.UserPreferences, error) {
	return a.hub.MoveToUserPreferences(flowID, id)
}

// ChatMemoryOff reports whether memory is off for a Chatflow.
func (a *App) ChatMemoryOff(flowID string) (bool, error) { return a.hub.ChatMemoryOff(flowID) }

// SetChatMemoryOff turns a Chatflow's memory off or on.
func (a *App) SetChatMemoryOff(flowID string, off bool) error {
	return a.hub.SetChatMemoryOff(flowID, off)
}

// ClearChatMemory deletes everything a Chatflow remembers.
func (a *App) ClearChatMemory(flowID string) (int, error) { return a.hub.ClearChatMemory(flowID) }

// ExportChatMemory is what a Chatflow remembers, as Markdown.
func (a *App) ExportChatMemory(flowID string) (string, error) { return a.hub.ExportChatMemory(flowID) }

// ChatRecipeMatch finds a saved query that answers a question being typed.
func (a *App) ChatRecipeMatch(flowID, question string) (*core.RecipeMatch, error) {
	return a.hub.ChatRecipeMatch(flowID, question)
}

// FlowFromRecipe makes a new flow from a Chatflow's saved query.
func (a *App) FlowFromRecipe(flowID, recipeID string) (string, error) {
	return a.hub.FlowFromRecipe(flowID, recipeID)
}

// RunChatRecipe answers with a saved query, without the AI.
func (a *App) RunChatRecipe(flowID, id, recipeID string) (chat.Message, error) {
	return a.hub.RunChatRecipe(flowID, id, recipeID)
}

func (a *App) ChatSummaries(flowID string) ([]memory.Summary, error) {
	return ok(a.hub.ChatSummaries(flowID))
}

// ChatMemorySettings: whether ended sessions are summed up by the AI.
func (a *App) ChatMemorySettings() core.ChatMemorySettings { return val(a.hub.ChatMemorySettings()) }

// SaveChatMemorySettings stores them.
func (a *App) SaveChatMemorySettings(s core.ChatMemorySettings) (core.ChatMemorySettings, error) {
	return ok(a.hub.SaveChatMemorySettings(s))
}

// UpdateChatMemory keeps, forgets, pins or rewords one of them.
func (a *App) UpdateChatMemory(flowID, id string, c core.MemoryChange) (memory.Memory, error) {
	return ok(a.hub.UpdateChatMemory(flowID, id, c))
}

// ChatMemoryHints: a Chatflow's arguments used before and its frequent
// questions (chatmemory.go)
func (a *App) ChatMemoryHints(flowID string) (core.ChatMemoryHints, error) {
	return ok(a.hub.ChatMemoryHints(flowID))
}

func (a *App) StartChatSession(flowID string, inputs map[string]string) (chat.Session, error) {
	return ok(a.hub.StartChatSession(flowID, inputs))
}

// SendChatMessage asks the session's AI a question (with attached files: their data names).
func (a *App) SendChatMessage(flowID, id, text string, files []string) (chat.Message, error) {
	return ok(a.hub.SendChatMessage(flowID, id, text, files))
}

// AttachChatFile keeps a file attached to a chat session (base64 content).
func (a *App) AttachChatFile(flowID, id, name, content string) (chat.Data, error) {
	return ok(a.hub.AttachChatFile(flowID, id, name, content))
}

// RefreshChatSession runs a chat session's setup again.
func (a *App) RefreshChatSession(flowID, id string) (chat.Session, error) {
	return ok(a.hub.RefreshChatSession(flowID, id))
}

// StopChatMessage stops the answer being written.
func (a *App) StopChatMessage(flowID, id string) error { return a.hub.StopChatMessage(flowID, id) }

// RenameChatSession renames a chat session.
func (a *App) RenameChatSession(flowID, id, title string) (chat.Session, error) {
	return ok(a.hub.RenameChatSession(flowID, id, title))
}

// DeleteChatSession removes a chat session.
func (a *App) DeleteChatSession(flowID, id string) error { return a.hub.DeleteChatSession(flowID, id) }

// ArchiveChatSession archives (or restores) a chat session.
func (a *App) ArchiveChatSession(flowID, id string, archived bool) (chat.Session, error) {
	return ok(a.hub.ArchiveChatSession(flowID, id, archived))
}

// ExportChatSession writes a chat session as Markdown and returns its path.
func (a *App) ExportChatSession(flowID, id string) (string, error) {
	return ok(a.hub.ExportChatSession(flowID, id))
}

// SkillVersions lists a project skill's saved versions (Library › Skills).
func (a *App) SkillVersions(name string) (core.SkillVersionList, error) {
	return a.hub.SkillVersions(name)
}

// SaveSkillVersion saves a project skill's folder as a version.
func (a *App) SaveSkillVersion(name, version, note string) (core.SkillVersionList, error) {
	return a.hub.SaveSkillVersion(name, version, note)
}

// UseSkillVersion puts a saved version in the skill's folder.
func (a *App) UseSkillVersion(name, version string) (core.SkillVersionList, error) {
	return a.hub.UseSkillVersion(name, version)
}

// DeleteSkillVersion moves a saved version to the trash.
func (a *App) DeleteSkillVersion(name, version string) (core.SkillVersionList, error) {
	return a.hub.DeleteSkillVersion(name, version)
}

// ---- the Spec workflow's harness (core harness.go) ----

// SpecHarness is a feature's harness: each step's people and document
// version, the record and the open proposals.
func (a *App) SpecHarness(feature string) (core.HarnessView, error) {
	return a.hub.SpecHarness(feature)
}

// AssignStep names who is responsible for a step and who approves it.
func (a *App) AssignStep(step string, responsible []string, approver, waiver string) (core.HarnessView, error) {
	return a.hub.AssignStep(step, responsible, approver, waiver)
}

// PersonaHistory is a persona's versions, what changed and the runs that used each.
func (a *App) PersonaHistory(id string) ([]core.PersonaVersion, error) {
	return a.hub.PersonaHistory(id)
}

// ReviewStep runs a Spec workflow step's reviews again.
func (a *App) ReviewStep(step string) (core.HarnessView, error) { return a.hub.ReviewStep(step) }

// DismissFinding sets a review's finding aside, as the step's approver.
func (a *App) DismissFinding(step, reviewID, findingID, by, reason string) (core.HarnessView, error) {
	return a.hub.DismissFinding(step, reviewID, findingID, by, reason)
}

// DecideWaiver approves or rejects the waiver for a departure from an
// enterprise standard in plan.md, as Plan's waiver approver.
func (a *App) DecideWaiver(standard string, approve bool, by, comment string) (core.HarnessView, error) {
	return a.hub.DecideWaiver(standard, approve, by, comment)
}

// Personas lists the Spec workflow's personas.
func (a *App) Personas() ([]harness.Persona, error) { return a.hub.Personas() }

// SetPersonaKnowledge sets a persona's knowledge bases (key knowledge) or
// standards (key standards), raising its version.
func (a *App) SetPersonaKnowledge(id, key string, ids []string) ([]harness.Persona, error) {
	return a.hub.SetPersonaKnowledge(id, key, ids)
}

// SavePersona saves a persona file in the project.
func (a *App) SavePersona(text string) ([]harness.Persona, error) { return a.hub.SavePersona(text) }

// ResetPersona goes back to a built-in persona.
func (a *App) ResetPersona(id string) ([]harness.Persona, error) { return a.hub.ResetPersona(id) }

// ApproveDoc approves a step's document again after it changed.
func (a *App) ApproveDoc(step, by, comment string) (core.HarnessView, error) {
	return a.hub.ApproveDoc(step, by, comment)
}

// People are the project's people.
func (a *App) People() ([]harness.Person, error) { return a.hub.People() }

// SavePeople saves the project's people.
func (a *App) SavePeople(ps []harness.Person) ([]harness.Person, error) { return a.hub.SavePeople(ps) }

// DecideProposal confirms or declines a superseded or obsolete proposal.
func (a *App) DecideProposal(feature, id string, confirm bool, by, note string) (core.HarnessView, error) {
	return a.hub.DecideProposal(feature, id, confirm, by, note)
}

// MarkObsolete marks a requirement superseded or obsolete, as a person.
func (a *App) MarkObsolete(feature, item, supersededBy, reason, by string) (core.HarnessView, error) {
	return a.hub.MarkObsolete(feature, item, supersededBy, reason, by)
}

// RunAllSlices runs Next slice and Verify slice, slice after slice,
// without stopping for approval, until every slice passed its check.
func (a *App) RunAllSlices() (*workflow.Workflow, error) { return ok(a.hub.RunAllSlices()) }

// SetSliceCommands: while Run all slices is on, its steps run the build
// check's commands and read-only git commands without asking.
func (a *App) SetSliceCommands(on bool) (*workflow.Workflow, error) {
	return ok(a.hub.SetSliceCommands(on))
}

// StopSliceLoop stops Run all slices after the step under way.
func (a *App) StopSliceLoop() (*workflow.Workflow, error) { return ok(a.hub.StopSliceLoop()) }

// SetSliceAside sets slice n's failed check aside to revisit later, or
// takes it back so Next slice fixes it next (n 0: every slice set aside).
func (a *App) SetSliceAside(n int, aside bool) (core.SliceProgress, error) {
	return ok(a.hub.SetSliceAside(n, aside))
}
