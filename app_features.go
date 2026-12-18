package main

import "workflowstudio/internal/features"

// Features is this build's edition: the optional features it has, and
// every one there is (internal/features). The UI shows only what is on.
func (a *App) Features() features.Edition { return features.Current() }

// featureOf: the UI calls that belong to optional features, and which:
// any one of them opens the call. Each one starts with gate(), so a build
// without its features refuses the call even when something asks for it
// outside the UI; app_features_test.go checks both. Ask AI has no calls of
// its own (it shares RunPrompt and the run history with Flows › Start), so
// it is left out in the UI only.
var featureOf = map[string][]string{}

func init() {
	add := func(ids []string, names ...string) {
		for _, n := range names {
			featureOf[n] = ids
		}
	}
	one := func(id string) []string { return []string{id} }
	add(one(features.Dashboards), "Dashboards", "LoadDashboard", "NewDashboard", "SaveDashboard", "DeleteDashboard",
		"DashboardView", "DashboardPreview", "DashboardRows", "DashboardSnapshot", "DraftSendFlow", "DashboardAlerts",
		"SnoozeDashboardAlert", "AckDashboardAlert", "FlowAlertTriggers", "Datasets", "DashboardRunPlan",
		"DashboardRunAgain", "DashboardRunFlow", "DashboardRunStale", "DashboardRuns", "LoadDashboardCSS",
		"SaveDashboardCSS", "PickDashboardFile", "DashboardVersions", "RestoreDashboardVersion", "DashboardNotes",
		"AddDashboardNote", "RemoveDashboardNote", "DashboardPins", "PinDashboard", "UnpinDashboard",
		"DashboardChatflow", "DescribeDashboard", "DashboardFromFlow")
	// making and changing knowledge bases; searching and reading the ones
	// there are (a library's, a persona's) stays in every build
	add(one(features.Knowledge), "SaveKnowledgeBase", "DeleteKnowledgeBase", "PickKnowledgeFile", "PickKnowledgeFolder",
		"SaveKnowledgeEntries", "PlanCondense", "CondenseKnowledgeBase", "StopCondense", "ReviewCondensed", "SetKnowledgeUse")
	add(one(features.Chats), "ChatSessions", "ChatSession", "ChatMessages", "ChatCatalog", "ChatData", "StartChatSession",
		"SendChatMessage", "AttachChatFile", "RefreshChatSession", "StopChatMessage", "RenameChatSession",
		"DeleteChatSession", "ArchiveChatSession", "ExportChatSession", "ChatRecipeMatch", "RunChatRecipe",
		"SetChatConnectors", "SetChatSkills")
	// the flow wizard: "New flow with AI" (the AI Flow Designer) and
	// Flows › Start's "Automate this as a flow" both work through it
	add([]string{features.Designer, features.Automate}, "WizardList", "WizardLoad", "WizardDelete", "WizardStart", "WizardStartWith", "WizardUpdate",
		"WizardClarify", "WizardPlan", "WizardDraft", "WizardRevise", "WizardDiscard", "WizardSaveDraftTest",
		"WizardRunDraft", "WizardApply")
	add(one(features.Designer), "DesignFlows") // Quick design, no questions
}

// gate is the first line of a feature's call: an error when this build
// has none of ids.
func gate(ids ...string) error {
	for _, id := range ids {
		if features.On(id) {
			return nil
		}
	}
	return features.Need(ids[0])
}
