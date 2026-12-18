package main

// App methods: The flow wizard: requirements, questions, plan, drafts. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"workflowstudio/internal/chat"
	"workflowstudio/internal/core"
	"workflowstudio/internal/features"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/store"
)

// --- flow wizard: requirements → clarify → plan → draft flows → apply ---

// WizardList lists the project's flow wizard sessions.
func (a *App) WizardList() ([]core.WizardSummary, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return nil, err
	}
	return ok(a.hub.WizardList())
}

// WizardLoad returns one flow wizard session.
func (a *App) WizardLoad(id string) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardLoad(id))
}

// WizardDelete removes a flow wizard session (to the trash).
func (a *App) WizardDelete(id string) error {
	if err := gate(features.Designer, features.Automate); err != nil {
		return err
	}
	return a.hub.WizardDelete(id)
}

// WizardStart starts a session: the AI derives the requirements and asks.
func (a *App) WizardStart(request, model string) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardStart(request, model))
}

// WizardStartWith starts a session with the start page's answers (how
// often it runs, without AI, chat afterwards).
func (a *App) WizardStartWith(request, model string, in core.WizIntent) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardStartWith(request, model, in))
}

// WizardUpdate saves edits (answers, requirements, plan…) without the AI.
func (a *App) WizardUpdate(id string, e core.WizardEdit) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardUpdate(id, e))
}

// WizardClarify sends the answers to the AI, which updates the requirements.
func (a *App) WizardClarify(id string, e core.WizardEdit) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardClarify(id, e))
}

// WizardPlan has the AI write or revise the plan.
func (a *App) WizardPlan(id, feedback string) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardPlan(id, feedback))
}

// WizardDraft makes draft flows from the plan.
func (a *App) WizardDraft(id string, n int, feedback string) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardDraft(id, n, feedback))
}

// WizardRevise has the AI revise one draft.
func (a *App) WizardRevise(id, draftID, feedback string) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardRevise(id, draftID, feedback))
}

// WizardDiscard hides (or restores) a draft.
func (a *App) WizardDiscard(id, draftID string, discard bool) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardDiscard(id, draftID, discard))
}

// WizardSaveDraftTest changes a draft's sample data and tries it again.
func (a *App) WizardSaveDraftTest(id, draftID string, test flow.DryTest) (core.WizardSession, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.WizardSession{}, err
	}
	return ok(a.hub.WizardSaveDraftTest(id, draftID, test))
}

// WizardRunDraft runs a draft for real without saving it as a flow.
func (a *App) WizardRunDraft(id, draftID string, o core.FlowRunOptions) (core.FlowRunState, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.FlowRunState{}, err
	}
	return ok(a.hub.WizardRunDraft(id, draftID, o))
}

// WizardApply saves a draft as a flow.
func (a *App) WizardApply(id, draftID, name string) (core.FlowState, error) {
	if err := gate(features.Designer, features.Automate); err != nil {
		return core.FlowState{}, err
	}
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

// WorkAreaSpace: what the open project's .codegen and Flow Studio's data
// folder take on disk.
func (a *App) WorkAreaSpace() core.WorkAreaSpace { return a.hub.WorkAreaSpace() }

// CleanUpNow applies the housekeeping settings now.
func (a *App) CleanUpNow() core.HousekeepingSettings { return a.hub.CleanUpNow() }

// PlanCondense says what condensing a knowledge base would do.
func (a *App) PlanCondense(id string) (core.CondensePlan, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.CondensePlan{}, err
	}
	return a.hub.PlanCondense(id)
}

// CondenseKnowledgeBase starts condensing a knowledge base. redoEdited:
// condense the documents you edited by hand again too; otherwise they are
// kept.
func (a *App) CondenseKnowledgeBase(id string, redoEdited bool) (core.CondenseState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.CondenseState{}, err
	}
	return ok(a.hub.CondenseKnowledgeBase(id, redoEdited))
}

// CondenseStatus is a knowledge base's condensing as it stands.
func (a *App) CondenseStatus(id string) (core.CondenseState, error) {
	return ok(a.hub.CondenseStatus(id))
}

// StopCondense stops a knowledge base's condensing.
func (a *App) StopCondense(id string) error {
	if err := gate(features.Knowledge); err != nil {
		return err
	}
	return a.hub.StopCondense(id)
}

// CondensedDocument is one document's condensed version.
func (a *App) CondensedDocument(id, name string) (core.CondensedDocument, error) {
	return ok(a.hub.CondensedDocument(id, name))
}

// ReviewCondensed approves or rejects condensed versions ("" undoes it).
func (a *App) ReviewCondensed(id string, names []string, verdict string) (core.CondenseState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.CondenseState{}, err
	}
	return ok(a.hub.ReviewCondensed(id, names, verdict))
}

// SetKnowledgeUse says what a knowledge base's search reads.
func (a *App) SetKnowledgeUse(id, use string) (core.KnowledgeBase, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KnowledgeBase{}, err
	}
	return ok(a.hub.SetKnowledgeUse(id, use))
}

// PlanConfluence says what preparing a knowledge base's pages for
// Confluence would read.
func (a *App) PlanConfluence(id string) (core.ConfluencePlan, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.ConfluencePlan{}, err
	}
	return a.hub.PlanConfluence(id)
}

// PrepareConfluence starts preparing a knowledge base's pages for
// Confluence: kinds are business, technical or both.
func (a *App) PrepareConfluence(id string, kinds []string) (core.ConfluenceState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.ConfluenceState{}, err
	}
	return ok(a.hub.PrepareConfluence(id, kinds))
}

// ConfluenceStatus is a knowledge base's pages for Confluence as they
// stand.
func (a *App) ConfluenceStatus(id string) (core.ConfluenceState, error) {
	return ok(a.hub.ConfluenceStatus(id))
}

// StopConfluence stops preparing a knowledge base's pages.
func (a *App) StopConfluence(id string) error {
	if err := gate(features.Knowledge); err != nil {
		return err
	}
	return a.hub.StopConfluence(id)
}

// ConfluencePage is one prepared page ("index": the master index), as
// Markdown and in Confluence's storage format.
func (a *App) ConfluencePage(id, page string) (core.ConfluencePageDoc, error) {
	return ok(a.hub.ConfluencePage(id, page))
}

// ExportConfluence asks where to save the prepared pages as a zip and
// writes it. An empty path means the dialog was cancelled.
func (a *App) ExportConfluence(id string) (string, error) {
	if err := gate(features.Knowledge); err != nil {
		return "", err
	}
	p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: a.hub.ConfluenceZipName(id), Title: "Save the pages for Confluence",
		Filters: []runtime.FileFilter{{DisplayName: "Zip archive (*.zip)", Pattern: "*.zip"}}})
	if err != nil || p == "" {
		return "", err
	}
	return a.hub.ExportConfluence(id, p)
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
	if err := gate(features.Chats); err != nil {
		return chat.Session{}, err
	}
	return ok(a.hub.SetChatConnectors(flowID, id, ids))
}

// SetChatSkills sets the skills added to a chat session.
func (a *App) SetChatSkills(flowID, id string, skills []chat.Skill) (chat.Session, error) {
	if err := gate(features.Chats); err != nil {
		return chat.Session{}, err
	}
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
	if err := gate(features.Knowledge); err != nil {
		return core.KnowledgeBase{}, err
	}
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
func (a *App) SearchKnowledgeBase(id, q, kind string) ([]core.KBHit, error) {
	return ok(a.hub.SearchKnowledgeBase(id, q, kind))
}

// KnowledgeBrief is sent with a question: what the connected knowledge
// bases hold, and the passages a search for the question finds in them.
func (a *App) KnowledgeBrief(ids []string, q string) (string, error) {
	return ok(a.hub.KnowledgeBrief(ids, q))
}

// KnowledgeEntriesPrompt is what the AI is asked to turn a conversation
// into knowledge entries with (Flows › Start › Save as knowledge): the
// entries skill's templates, which the app's checks then hold the entries
// to. source names the conversation.
func (a *App) KnowledgeEntriesPrompt(source string) string {
	return core.KnowledgeEntriesPrompt(source)
}

// CheckKnowledgeEntries checks entries against their templates without
// saving them, for the Review step.
func (a *App) CheckKnowledgeEntries(n core.KnowledgeEntries) ([]kbskill.Problem, error) {
	return ok(a.hub.CheckKnowledgeEntries(n))
}

// SaveKnowledgeEntries saves a conversation's knowledge entries, which you
// reviewed, into a knowledge base and indexes it. Entries that fail a
// blocking check are not saved.
func (a *App) SaveKnowledgeEntries(n core.KnowledgeEntries) (core.SavedEntries, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.SavedEntries{}, err
	}
	return ok(a.hub.SaveKnowledgeEntries(n, true))
}

// KBSections lists a document's sections in its condensed copy.
func (a *App) KBSections(id, name string) ([]core.KBSection, error) {
	return ok(a.hub.KBSections(id, name))
}

// SaveKBSection saves a section of a condensed copy you edited (Index -1
// adds one); the page's index, the contents and search follow.
func (a *App) SaveKBSection(e core.KBSectionEdit) ([]core.KBSection, error) {
	if err := gate(features.Knowledge); err != nil {
		return nil, err
	}
	return ok(a.hub.SaveKBSection(e))
}

// RemoveKBSection takes a section out of a condensed copy.
func (a *App) RemoveKBSection(id, doc string, index int, stamp string) ([]core.KBSection, error) {
	if err := gate(features.Knowledge); err != nil {
		return nil, err
	}
	return ok(a.hub.RemoveKBSection(id, doc, index, stamp))
}

// RedoKBSection has the AI write a section again from the original, with
// your note (with draft: improving its earlier new version); nothing is
// saved until you use it (SaveKBSection).
func (a *App) RedoKBSection(id, doc string, index int, stamp, note, draft string) (core.KBSectionRedo, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBSectionRedo{}, err
	}
	return ok(a.hub.RedoKBSection(id, doc, index, stamp, note, draft))
}

// MoveKBSection moves a section of a condensed copy to another place in
// its page.
func (a *App) MoveKBSection(id, doc string, index int, stamp string, to int) ([]core.KBSection, error) {
	if err := gate(features.Knowledge); err != nil {
		return nil, err
	}
	return ok(a.hub.MoveKBSection(id, doc, index, stamp, to))
}

// KBPage gives a condensed page to edit whole, its sections as ## headings.
func (a *App) KBPage(id, doc string) (core.KBPage, error) {
	return ok(a.hub.KBPage(id, doc))
}

// SaveKBPage saves a condensed page you edited whole (or the AI's new
// sections, with From).
func (a *App) SaveKBPage(p core.KBPageSave) ([]core.KBSection, error) {
	if err := gate(features.Knowledge); err != nil {
		return nil, err
	}
	return ok(a.hub.SaveKBPage(p))
}

// ResectionKBPage has the AI cut a condensed page into sections again;
// nothing is saved until you use it (SaveKBPage).
func (a *App) ResectionKBPage(id, doc, note string) (core.KBResection, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBResection{}, err
	}
	return ok(a.hub.ResectionKBPage(id, doc, note))
}

// KBPageVersions lists a condensed page's earlier versions, newest first.
func (a *App) KBPageVersions(id, doc string) ([]core.KBPageVersion, error) {
	return ok(a.hub.KBPageVersions(id, doc))
}

// KBPageVersionText gives an earlier version of a condensed page to preview.
func (a *App) KBPageVersionText(id, doc, version string) (core.KBPageVersionText, error) {
	return ok(a.hub.KBPageVersionText(id, doc, version))
}

// RestoreKBPage puts an earlier version of a condensed page back.
func (a *App) RestoreKBPage(id, doc, version string) ([]core.KBSection, error) {
	if err := gate(features.Knowledge); err != nil {
		return nil, err
	}
	return ok(a.hub.RestoreKBPage(id, doc, version))
}

// IndexKnowledgeBase reads a knowledge base's sources and rebuilds its index.
func (a *App) IndexKnowledgeBase(id string) (core.KnowledgeBase, error) {
	return ok(a.hub.IndexKnowledgeBase(id))
}

// DeleteKnowledgeBase removes a knowledge base and its index.
func (a *App) DeleteKnowledgeBase(id string) error {
	if err := gate(features.Knowledge); err != nil {
		return err
	}
	return a.hub.DeleteKnowledgeBase(id)
}

// ToolCategories returns every tool's category (Connector, Data
// transformer, Knowledge, Action), worked out or chosen.
func (a *App) ToolCategories() map[string]core.ToolCategory { return a.hub.ToolCategories() }

// SetToolCategory chooses a project tool's category ("" works it out again).
func (a *App) SetToolCategory(tool, category string) (map[string]core.ToolCategory, error) {
	return ok(a.hub.SetToolCategory(tool, category))
}

// FlowOps lists the designer's transformations, merge modes and formats.
func (a *App) FlowOps() map[string]any { return val(a.hub.FlowOps()) }
