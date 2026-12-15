package main

// App methods: Project tools (extensions): editing, approving, testing and their metadata. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"workflowstudio/internal/builtin"

	"workflowstudio/internal/core"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/workflow"
)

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

// RenameTool renames a project tool written in Workflow Studio.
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

// MCPServers lists the project's imported MCP servers and the ones found
// in MCP configuration files.
func (a *App) MCPServers() []extension.MCPServer { return val(a.hub.MCPServers()) }

// ImportMCPServer makes an MCP server's tools project tools.
func (a *App) ImportMCPServer(s extension.MCPServer) (core.MCPImportResult, error) {
	return ok(a.hub.ImportMCPServer(s))
}

// RemoveMCPServer deletes the project tools an MCP server's tools became.
func (a *App) RemoveMCPServer(name string) ([]string, error) { return ok(a.hub.RemoveMCPServer(name)) }
