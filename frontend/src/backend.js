// The UI talks to core.Hub through app.go (Wails bindings) when running in
// the desktop shell, and to mockBackend.js in a plain browser.

const METHODS = [
  "Info",
  "DetectCredentials",
  "SetAgent",
  "ClearToken",
  "OpenWorkspace",
  "Workspace",
  "SaveProfile",
  "BuildRules",
  "SaveRulesDoc",
  "ListFiles",
  "RenderPlantUML",
  "ReadFile",
  "SetDiagram",
  "PickFolder",
  "SetStorage",
  "OpenNewWindow",
  "ChooseFolder",
  "PickKnowledgeFile",
  "PickKnowledgeFolder",
  "PickDiagram",
  "SaveTextFile",
  "Compile",
  "Metrics",
  "MetricsIn",
  "MetricsRows",
  "MetricsRowsPacked",
  "OpenQuestionsOf",
  "ExistingFiles",
  "TrackLeads",
  "CodeMap",
  "FixCodeMap",
  "Works",
  "BuildCheck",
  "SaveBuildCommands",
  "RunBuildCheck",
  "SkipBuildCheck",
  "Revisions",
  "ApplyRevision",
  "DeclineRevision",
  "AnswerOpenQuestions",
  "FlowSecretStatus",
  "CheckKeychain",
  "SaveToKeychain",
  "Workflow",
  "SaveWorkflow",
  "ResetWorkflow",
  "Compose",
  "RunStep",
  "RunPrompt",
  "Decide",
  "CancelRun",
  "SliceProgress",
  "RunAllSlices",
  "StopSliceLoop",
  "SetSliceCommands",
  "SetSliceAside",
  "SteerRun",
  "Live",
  "Runs",
  "AllRuns",
  "BringInFolder",
  "RunEvents",
  "RunEventsBrief",
  "SearchHistory",
  "FlowLessons",
  "AddFlowLesson",
  "UpdateLesson",
  "DeleteLesson",
  "ToolStats",
  "ToolArgExamples",
  "HistoryDBInfo",
  "BackupHistoryNow",
  "TriggerQueue",
  "CancelQueued",
  "Extensions",
  "SaveExtension",
  "ApproveExtension",
  "DeleteExtension",
  "GenerateExtension",
  "GenerateExtensionTrace",
  "AgentTools",
  "RenameFlow",
  "SetFlowTags",
  "PendingQuestions",
  "ChartPNG",
  "ReadToolFile",
  "AnswerQuestions",
  "ListLayout",
  "SaveListLayout",
  "RenameTool",
  "ToolFromReply",
  "GenerateScript",
  "TestExtension",
  "TestExtensionWith",
  "SaveAttachment",
  "PreviewFile",
  "RunResults",
  "RunThread",
  "RecentRuns",
  "RevealPath",
  "Flows",
  "LoadFlow",
  "NewFlow",
  "SaveFlow",
  "DeleteFlow",
  "ValidateFlow",
  "ExportFlow",
  "ImportFlow",
  "PreviewFlowStep",
  "FlowShapes",
  "ParseSchema",
  "DesignFlows",
  "SaveFlowVersion",
  "FixFlowStep",
  "TryStepFix",
  "ApplyStepFix",
  "PlanRerun",
  "RerunFromStep",
  "TryStepEdit",
  "SaveTrialAsVersion",
  "TryVersionOnRun",
  "VersionRuns",
  "ArchiveRuns",
  "GroupRuns",
  "RunGroups",
  "Housekeeping",
  "SaveHousekeeping",
  "NotifySettings",
  "SaveNotifySettings",
  "SetWindowFocused",
  "WorkAreaSpace",
  "CleanUpNow",
  "ToolTags",
  "SetToolTags",
  "Tags",
  "SetTags",
  "ToolCategories",
  "KnowledgeBases",
  "KnowledgeChanged",
  "PlanCondense",
  "CondenseKnowledgeBase",
  "CondenseStatus",
  "StopCondense",
  "CondensedDocument",
  "SetKnowledgeUse",
  "ReviewCondensed",
  "ProposeFeedback",
  "ApplyFeedback",
  "ToolConnections",
  "Connectors",
  "SpecRequirements",
  "FixRequirementCase",
  "ExportTrace",
  "PrepareTracking",
  "StepQueue",
  "SetStepQueue",
  "RunQueue",
  "StopQueue",
  "QueueItemAction",
  "ApproveQueue",
  "SpecHarness",
  "AssignStep",
  "ApproveDoc",
  "People",
  "SavePeople",
  "DecideProposal",
  "MarkObsolete",
  "DecideWaiver",
  "ReviewStep",
  "PersonaHistory",
  "DismissFinding",
  "Personas",
  "SavePersona",
  "SetPersonaKnowledge",
  "ResetPersona",
  "SpecAttention",
  "SetItemBudget",
  "SetQueueParallel",
  "ExportPreset",
  "SaveConnector",
  "DeleteConnector",
  "SetChatConnectors",
  "SetChatSkills",
  "ConnectorCredentials",
  "SetConnectorSecret",
  "ExecutedIn",
  "PrepareConnectors",
  "SaveToolConnection",
  "RunConnector",
  "SaveKnowledgeBase",
  "IndexKnowledgeBase",
  "SaveKnowledgeNotes",
  "KnowledgeDocuments",
  "KnowledgeDocument",
  "SearchKnowledgeBase",
  "KnowledgeBrief",
  "DeleteKnowledgeBase",
  "SetToolCategory",
  "FlowOps",
  "RunFlow",
  "FlowRun",
  "FlowRuns",
  "DecideFlow",
  "StopFlowRun",
  "FlowCredentials",
  "SaveSecretToKeychain",
  "RemoveSecretFromKeychain",
  "KeychainAvailable",
  "GitHubUser",
  "Libraries",
  "SaveProjectLibrary",
  "DeleteProjectLibrary",
  "SaveSkillFile",
  "DeleteSkillFile",
  "GitHubSkills",
  "ImportGitHubSkills",
  "SkillVersions",
  "SaveSkillVersion",
  "UseSkillVersion",
  "DeleteSkillVersion",
  "ManagedLibraries",
  "SaveManagedLibrary",
  "DeleteManagedLibrary",
  "SaveManagedLibraryFile",
  "DeleteManagedLibraryFile",
  "SetSecret",
  "SecretStatus",
  "BuiltinTools",
  "FlowBuiltinTools",
  "SpecKitInfo",
  "SpecProjects",
  "SwitchSpecProject",
  "SpecFolders",
  "DownloadSpecKit",
  "InitSpecKit",
  "ExportProjectZip",
  "ExportLibraryZip",
  "SwitchTrack",
  "NextSlice",
  "SetAutopilot",
  "TrackWork",
  "TrackRequirements",
  "ExportChangeReport",
  "CodeChanges",
  "FileCompare",
  "FileChanges",
  "SuggestTrack",
  "SavePlaybook",
  "KBAddons",
  "AddKBAddon",
  "PickLibraryZip",
  "ImportLibraryZip",
  "CallBuiltin",
  "AdminStatus",
  "CreateAdminKey",
  "UnlockAdmin",
  "SecretKeyStatus",
  "ProtectSecretKey",
  "UnlockSecretKey",
  "LockSecretKey",
  "LockAdmin",
  "FlowWrightHome",
  "RequestHomeMove",
  "CancelHomeMove",
  "AdminPolicySnippet",
  "TrustAdminKey",
  "UntrustAdminKey",
  "ManagedTools",
  "SaveManagedTool",
  "DeleteManagedTool",
  "SecretInfo",
  "BrowserState",
  "SetBrowserDomains",
  "SetBrowserSignInHosts",
  "BrowserSignIn",
  "BrowserSignOut",
  "BrowserTestRead",
  "LastCrash",
  "HoursSavedRules",
  "SaveStepHours",
  "StepEstimate",
  "EstimateWorkflow",
  "WorkflowSpend",
  "ModelMultipliers",
  "SaveModelMultipliers",
  "ReportTimeSaved",
  "RunHoursSaved",
  "MetricsValue",
  "SaveMetricsValue",
  "ReadLinkPage",
  "OpenURL",
  "AnswerSecrets",
  "CancelSecrets",
  "AnswerPermission",
  "ProjectPermissions",
  "RemoveProjectPermission",
  "Models",
  "CopilotExtensions",
  "LoadCopilotExtension",
  "RemoveCopilotExtension",
  "ArchiveTool",
  "PackageSettings",
  "SavePackageSettings",
  "CheckRegistries",
  "PickCAFile",
  "FlowCommands",
  "ApproveFlowCommands",
  "FlowAIActions",
  "SetFlowAIActions",
  "SetCopilotWeb",
  "ExportTools",
  "PreviewToolImport",
  "ImportTools",
  "WizardList",
  "WizardLoad",
  "WizardDelete",
  "WizardStart",
  "WizardStartWith",
  "WizardUpdate",
  "WizardClarify",
  "WizardPlan",
  "WizardDraft",
  "WizardRevise",
  "WizardDiscard",
  "WizardSaveDraftTest",
  "WizardRunDraft",
  "WizardApply",
  "InspectTool",
  "RefineToolWithAI",
  "SaveToolMeta",
  "RunToolWith",
  "SaveToolGuide",
  "OpenRunnerWindow",
  "Chatflows",
  "ChatSessions",
  "ChatSession",
  "ChatMessages",
  "ChatData",
  "ChatCatalog",
  "ProjectSecrets",
  "SetProjectSecret",
  "DeleteProjectSecret",
  "SecretRefUses",
  "StartChatSession",
  "ChatMemoryHints",
  "ChatRecipeMatch",
  "RunChatRecipe",
  "FlowFromRecipe",
  "ChatMemoryOff",
  "UserPreferences",
  "SaveUserPreferences",
  "ProjectPreferences",
  "MoveToUserPreferences",
  "SetChatMemoryOff",
  "ClearChatMemory",
  "ExportChatMemory",
  "ChatMemory",
  "UpdateChatMemory",
  "ChatSummaries",
  "ChatMemorySettings",
  "SaveChatMemorySettings",
  "SendChatMessage",
  "StopChatMessage",
  "RenameChatSession",
  "DeleteChatSession",
  "AttachChatFile",
  "RefreshChatSession",
  "ArchiveChatSession",
  "ExportChatSession",
  "GenerateToolGuide",
  "RunToolExample",
  "RunToolTests",
  "FlowTriggers",
  "PreviewSchedule",
  "SaveTriggerSecrets",
  "RunTriggerNow",
];

function wailsBackend() {
  const app = window.go.main.App;
  const api = { kind: "desktop" };
  for (const m of METHODS) api[m] = (...a) => app[m](...a);
  api.on = (cb) => window.runtime.EventsOn("hub:event", cb);
  api.onMenu = (cb) => window.runtime.EventsOn("menu", cb); // File menu (main.go appMenu)
  return api;
}

// The real Go backend over HTTP, for the browser preview (`FlowWright devserver`
// prints the URL to open: #devbackend=http://127.0.0.1:5174&token=…, a
// fragment, so the token never reaches a server). The address and token are
// kept for the browser tab's session.
function devConfig() {
  if (typeof window === "undefined") return null;
  try {
    const q = new URLSearchParams(window.location.hash.slice(1) || window.location.search);
    if (q.get("devbackend") && q.get("token")) {
      sessionStorage.setItem(
        "devbackend",
        JSON.stringify({ url: q.get("devbackend"), token: q.get("token") }),
      );
      // the token does not stay in the address bar
      window.history.replaceState(null, "", window.location.pathname);
    }
    return JSON.parse(sessionStorage.getItem("devbackend") || "null");
  } catch {
    return null;
  }
}

function devBackend({ url, token }) {
  const api = { kind: "dev" };
  for (const m of METHODS)
    api[m] = async (...args) => {
      const r = await fetch(url + "/api/call", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Dev-Token": token },
        body: JSON.stringify({ method: m, args }),
      });
      if (!r.ok) throw new Error(`dev server: ${r.status} ${await r.text()}`);
      const j = await r.json();
      if (j.error) throw new Error(j.error);
      return j.result;
    };
  // the event stream, read with fetch so the token goes in a header (an
  // EventSource can only put it in the URL); reconnects after a drop
  api.on = (cb) => {
    const ctl = new AbortController();
    const listen = async () => {
      while (!ctl.signal.aborted) {
        try {
          const r = await fetch(url + "/api/events", {
            headers: { "X-Dev-Token": token },
            signal: ctl.signal,
          });
          if (!r.ok || !r.body) throw new Error(`dev server events: ${r.status}`);
          const reader = r.body.pipeThrough(new TextDecoderStream()).getReader();
          let buf = "";
          for (;;) {
            const { value, done } = await reader.read();
            if (done) break;
            buf += value;
            let i;
            while ((i = buf.indexOf("\n\n")) >= 0) {
              const block = buf.slice(0, i);
              buf = buf.slice(i + 2);
              const data = block
                .split("\n")
                .filter((l) => l.startsWith("data: "))
                .map((l) => l.slice(6))
                .join("\n");
              if (data) cb(JSON.parse(data));
            }
          }
        } catch {
          if (ctl.signal.aborted) return;
        }
        await new Promise((res) => setTimeout(res, 1000));
      }
    };
    listen();
    return () => ctl.abort();
  };
  return api;
}

export const isDesktop = typeof window !== "undefined" && !!window.go?.main?.App;
const dev = !isDesktop && devConfig();
// desktop app: Wails bindings; browser preview: the dev server if given, else
// the mock. The mock (10k lines) is its own chunk, loaded only in a plain
// browser, so the desktop app does not parse it at start (P3).
export const backend = isDesktop
  ? wailsBackend()
  : dev
    ? devBackend(dev)
    : (await import("./mockBackend.js")).createMockBackend(METHODS);
