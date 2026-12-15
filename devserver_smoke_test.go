package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// readOnlyCalls are UI calls that only read, so each can be called on a new
// project without arguments. Calling them through devCall goes the way the
// browser preview does (reflection and JSON), which catches a method that
// panics on an empty project or returns something JSON cannot carry. Calls
// that open dialogs, change things or reach the network are left out.
var readOnlyCalls = []string{
	"Info", "LastCrash", "AdminStatus", "FlowWrightHome", "SecretKeyStatus",
	"ManagedTools", "BrowserState", "ProjectPermissions",
	"PackageSettings", "FlowBuiltinTools", "SpecKitInfo", "SpecProjects",
	"SpecFolders", "KBAddons", "AgentTools", "BuiltinTools",
	"Chatflows", "UserPreferences", "ProjectPreferences", "ChatMemorySettings",
	"ProjectSecrets", "SecretRefUses", "KeychainAvailable", "Flows", "WizardList",
	"RunGroups", "NotifySettings", "Housekeeping", "WorkAreaSpace",
	"KnowledgeChanged", "Tags", "ToolTags", "Connectors", "SpecAttention", "ToolConnections", "KnowledgeBases", "TrackLeads",
	"BuildCheck", "Works", "CodeMap", "ToolCategories", "FlowOps", "Extensions",
	"ListLayout", "PendingQuestions", "Libraries", "ManagedLibraries", "Workflow",
	"SliceProgress", "Live", "MetricsValue", "EstimateWorkflow", "WorkflowSpend",
	"ModelMultipliers", "HoursSavedRules", "ToolStats", "HistoryDBInfo",
	"TriggerQueue", "Personas", "People", "Workspace", "ListFiles", "Metrics",
}

// refusedOnNewProject are read-only calls that have nothing to give on a new
// project; each must say so in words rather than fail some other way.
var refusedOnNewProject = map[string]string{
	"AdminPolicySnippet": "admin key",
	"NextSlice":          "slices",
	"ExportPreset":       "Spec Kit",
}

func TestDevServerReadOnlyCalls(t *testing.T) {
	t.Setenv("FLOWWRIGHT_HOME", t.TempDir())
	app, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown(context.Background())
	ws, _ := json.Marshal(t.TempDir())
	if _, err := devCall(app, "OpenWorkspace", []json.RawMessage{ws}); err != nil {
		t.Fatal(err)
	}
	for _, name := range readOnlyCalls {
		t.Run(name, func(t *testing.T) {
			res, err := devCall(app, name, nil)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if _, err := json.Marshal(res); err != nil {
				t.Fatalf("%s: the result cannot be sent to the page: %v", name, err)
			}
		})
	}
	for name, want := range refusedOnNewProject {
		if _, err := devCall(app, name, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want a refusal about %q, got %v", name, want, err)
		}
	}
}
