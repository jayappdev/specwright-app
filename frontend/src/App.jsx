import { ErrorBoundary } from "./ErrorBoundary.jsx";
import { ConnectToolDialog } from "./components/ConnectTool.jsx";
import { GitHubImportDialog } from "./components/GitHubImport.jsx";
import { LibraryZipDialog } from "./components/LibraryZip.jsx";
import { Suspense, lazy, useEffect, useSyncExternalStore } from "react";
import { confirmDialog } from "./Dialog.jsx";
import { writeText } from "./CopyButton.jsx";
import { ago } from "./lib/time.js";
import { backend } from "./api/backend.js";
import {
  S,
  update,
  useApp,
  queueHubEvent,
  openWorkspace,
  refreshAdmin,
  totals,
  isCopilot,
  fmtK,
  currentStep,
  hideToast,
  toast,
  errMsg,
  toastHold,
  toastRelease,
  toastAct,
  loadEdition,
  viewOn,
} from "./store.js";
import { applyAppearance, onSystemThemeChange, resolveTheme } from "./theme.js";
import { Icon, Pill, Tabs, TabPanel, Badge, Spinner } from "./ui.jsx";
import { Logo } from "./Logo.jsx";
import { go as navGo, canBack, canForward, peek } from "./navigation.js";
import { register } from "./shortcuts.js";
import { SecretPrompt } from "./SecretPrompt.jsx";
import { QuestionPrompt, loadPendingQuestions } from "./QuestionPrompt.jsx";
import { PermissionPrompt } from "./PermissionPrompt.jsx";
import { RulesEditors } from "./views/RulesEditors.jsx";
import { LinkPanel } from "./LinkPanel.jsx";
import { Setup, agentLabel } from "./views/Setup.jsx";
import { Wizard } from "./views/Wizard.jsx";
import { Tools } from "./views/Tools.jsx";
import { Inputs } from "./views/Inputs.jsx";
import { Workflow } from "./views/Workflow.jsx";
import { ChangeReport } from "./views/ChangeReport.jsx";
import { CodeMap } from "./views/CodeMap.jsx";
import { WorkKindChip, WorkKindWizard } from "./views/WorkKind.jsx";
import { Playground } from "./views/Playground.jsx";
import { Home } from "./views/Home.jsx";
import { NewMenuHost, openNewMenu } from "./NewMenu.jsx";
import { KeysSheet, openKeysSheet } from "./KeysSheet.jsx";
import { needsYou } from "./attention.js";
import { Appearance } from "./views/Appearance.jsx";
import { Flows } from "./views/Flows.jsx";
import { Knowledge } from "./views/Knowledge.jsx";
import { Personas } from "./views/Personas.jsx";
import { FlowStart } from "./views/flows/FlowIntro.jsx";
import { FlowRun } from "./views/FlowRun.jsx";
import { showFlowRun, openFlowRunner } from "./views/flowrun/model.jsx";
import { Chats } from "./views/Chats.jsx";
import { FlowGuide, HelpPanel, openFlowGuide, openHelpFor, GUIDE_TYPES } from "./views/FlowGuide.jsx";
import { FilePreview } from "./FilePreview.jsx";
import { LibraryEditor } from "./views/LibraryEditor.jsx";
import { DialogHost } from "./Dialog.jsx";
import { listenToMenu, startFolder } from "./windows.js";
import { RunPicker, FilePicker } from "./views/Playground.jsx";
import { CompareDialog, TryVersionDialog } from "./views/flowrun/Rerun.jsx";
import { installFileLinks } from "./FileLinks.jsx";
import { installModalFocus, installTooltips } from "./a11y.js";
import { CommandPalette, useCommandPalette, openPalette } from "./CommandPalette.jsx";
import { Notices } from "./Notices.jsx";
import { Pane } from "./Pane.jsx";
import { openSettings } from "./views/Appearance.jsx";

// Screens most visits never open load when first shown, so the app starts
// with less to read. Each is its own chunk next to app.js.
const later = (load, name) => lazy(() => load().then((m) => ({ default: m[name] })));
const Requirements = later(() => import("./views/Requirements.jsx"), "Requirements");
const Dashboards = later(() => import("./views/Dashboards.jsx"), "Dashboards");
const Skills = later(() => import("./views/Skills.jsx"), "Skills");
const Files = later(() => import("./views/Files.jsx"), "Files");
const Admin = later(() => import("./views/Admin.jsx"), "Admin");
const History = later(() => import("./views/History.jsx"), "History");
const Metrics = later(() => import("./views/Metrics.jsx"), "Metrics");
const HoursGuide = later(() => import("./views/HoursGuide.jsx"), "HoursGuide");

// Every screen (view), by id, with its one name. The sidebar shows them by
// job: some entries are one screen, others a section of screens shown as
// tabs (SECTIONS). Outside its tabs a section's screen is "Section › Name"
// (placeLabel), in the palette, Back/Forward and the shortcut sheet.
const VIEWS = [
  { id: "home", label: "Home", icon: Icon.home, C: Home },
  { id: "wizard", label: "Setup", icon: Icon.wizard, C: Wizard },
  { id: "inputs", label: "Input", icon: Icon.inputs, C: Inputs },
  { id: "workflow", label: "Run", icon: Icon.workflow, C: Workflow },
  { id: "requirements", label: "Requirements", icon: Icon.check, C: Requirements },
  { id: "report", label: "Change report", icon: Icon.file, C: ChangeReport },
  { id: "codemap", label: "Code map", icon: Icon.folder, C: CodeMap },
  { id: "flowstart", label: "Start", icon: Icon.spark, C: FlowStart },
  { id: "flows", label: "Designer", icon: Icon.flow, C: Flows },
  { id: "flowrun", label: "Runs", icon: Icon.run, C: FlowRun },
  { id: "dashboards", label: "Dashboards", icon: Icon.metrics, C: Dashboards },
  { id: "chats", label: "Chats", icon: Icon.chat, C: Chats },
  { id: "playground", label: "Ask AI", icon: Icon.playground, C: Playground },
  { id: "tools", label: "Tools", icon: Icon.tool, C: Tools },
  { id: "knowledge", label: "Knowledge", icon: Icon.book, C: Knowledge },
  { id: "skills", label: "Skills", icon: Icon.spark, C: Skills },
  { id: "personas", label: "Personas", icon: Icon.user, C: Personas },
  { id: "files", label: "Files", icon: Icon.files, C: Files },
  { id: "history", label: "History", icon: Icon.history, C: History },
  { id: "flowguide", label: "Flow step guide", icon: Icon.book, C: FlowGuide },
  { id: "hoursguide", label: "How hours saved are worked out", icon: Icon.metrics, C: HoursGuide },
  { id: "metrics", label: "Metrics", icon: Icon.metrics, C: Metrics },
  { id: "appearance", label: "Settings", icon: Icon.appearance, C: Appearance },
  { id: "admin", label: "Admin", icon: Icon.shield, C: Admin },
];
const viewOf = (id) => VIEWS.find((v) => v.id === id);

// sections: one sidebar entry, its screens as tabs (in order)
export const SECTIONS = {
  spec: {
    label: "Spec workflow",
    short: "Spec",
    icon: Icon.workflow,
    views: ["wizard", "inputs", "workflow", "requirements", "report", "codemap"],
    // the first three are the workflow's steps, numbered; the rest are what it made
    steps: 3,
    first: "workflow",
  },
  flowsec: {
    label: "Flows",
    icon: Icon.flow,
    views: ["flowstart", "flows", "flowrun", "dashboards", "chats", "playground"],
    first: "flowstart",
  },
  // what flows and the AI build on: tools, knowledge, the project's files
  library: {
    label: "Library",
    icon: Icon.pkg,
    views: ["tools", "knowledge", "skills", "personas", "files"],
    first: "tools",
  },
  // what happened: past runs, and what they saved
  activity: {
    label: "Activity",
    icon: Icon.history,
    views: ["history", "metrics"],
    first: "history",
  },
};
// a page that belongs to a tab without being one (its help page)
const UNDER = { hoursguide: "metrics" };
const sectionOf = (view) =>
  Object.keys(SECTIONS).find((k) => SECTIONS[k].views.includes(UNDER[view] || view)) || "";
// a screen's name where its section's tabs are not beside it: "Flows › Runs"
export const placeLabel = (view) => {
  const v = viewOf(view),
    sec = SECTIONS[sectionOf(view)];
  if (!v) return view || "";
  return sec ? sec.label + " › " + v.label : v.label;
};

// the sidebar: entries (a view id, or a section id) by group
const GROUPS = [
  {
    id: "work",
    title: "Work",
    items: ["home", "spec", "flowsec", "library", "activity"],
  },
  { id: "more", title: "Settings and admin", bottom: true, items: ["appearance", "admin"] },
];
const entryOf = (id) =>
  SECTIONS[id]
    ? {
        id,
        label: SECTIONS[id].label,
        short: SECTIONS[id].short,
        icon: SECTIONS[id].icon,
        section: SECTIONS[id],
      }
    : { ...viewOf(id), label: id === "playground" ? "Ask AI" : viewOf(id).label };
// ⌘1…⌘9 and the palette: the sidebar's entries in order (a section opens
// its last tab), then the screens that are only tabs or reached otherwise
const NAV = [
  ...GROUPS.flatMap((g) =>
    g.items.map((id) => ({
      id: SECTIONS[id] ? SECTIONS[id].first : id,
      label: entryOf(id).label,
      group: g.title,
    })),
  ),
  ...[
    "wizard",
    "inputs",
    "requirements",
    "flows",
    "flowrun",
    "dashboards",
    "chats",
    "playground",
    "knowledge",
    "skills",
    "files",
    "metrics",
    "flowguide",
    "hoursguide",
  ].map((id) => ({
    id,
    label: placeLabel(id),
    group: sectionOf(id) ? "Work" : "Help",
  })),
].filter((x, i, all) => all.findIndex((y) => y.id === x.id && y.label === x.label) === i);

// Help: the guide for the screen in view (in the designer, the step guide)
const toggleHelp = () => {
  if (S.help) {
    S.help = null;
    update();
    return;
  }
  // the designer: the step guide at the selected step; elsewhere the guide's
  // section for this screen (guidePages.js)
  if (S.view === "flows" || S.view === "flowguide") {
    const n = S.view === "flows" && S.fl?.flow?.nodes?.find((x) => x.id === S.fl.sel);
    return openFlowGuide(n && GUIDE_TYPES.has(n.type) ? n.type : "");
  }
  openHelpFor(S.view);
};

// the tab a section opens on: the one you were on last
const lastTab = {};
const openEntry = (id) => {
  const sec = SECTIONS[id];
  S.view = sec ? lastTab[id] || sec.first : id;
  update();
};

// the sidebar shows labels when it is open: by choice, or automatically on wide windows
const WIDE = "(min-width: 1280px)";
const wide = () => window.matchMedia?.(WIDE).matches ?? true;
const onWide = (f) => {
  const m = window.matchMedia?.(WIDE);
  m?.addEventListener("change", f);
  return () => m?.removeEventListener("change", f);
};
const go = (view) => {
  S.view = view;
  update();
};
const toggleRail = () => {
  S.rail = S.railOpen ? "closed" : "open";
  update();
};

// the backend sends OS notifications only while this window is not in
// front (core/attention.go): tell it when that changes
function reportFocus() {
  const say = () => backend.SetWindowFocused?.(document.hasFocus()).catch(() => {});
  window.addEventListener("focus", say);
  window.addEventListener("blur", say);
  say();
}

let booted = false;
async function boot() {
  if (booted) return;
  booted = true;
  backend.on(queueHubEvent);
  reportFocus();
  loadPendingQuestions(); // questions asked before this window opened
  await loadEdition(); // what this build has, before any screen shows it
  S.info = await backend.Info().catch(() => null);
  // who is signed in to GitHub (else git's user.name), for greetings (not waited for: gh can be slow)
  backend
    .GitHubUser?.()
    .then((u) => u && ((S.ghUser = u), update()))
    .catch(() => {});
  // a runner window runs one flow (the desktop app's runner mode; in the
  // browser preview, ?runner=<flow id>)
  S.runner = S.info?.runner || new URLSearchParams(location.search).get("runner") || "";
  if (S.runner) {
    if (S.info?.workspace || S.lastWorkspace) await openWorkspace(S.info?.workspace || S.lastWorkspace);
    // a Chatflow's window chats; another flow's runs
    const chats = (await backend.Chatflows().catch(() => [])) || [];
    S.runnerChat = chats.some((f) => f.id === S.runner);
    if (!S.runnerChat) openFlowRunner(S.runner);
    update();
    return;
  }
  refreshAdmin();
  if (S.setup.done && S.setup.provider && S.setup.provider !== "skipped") {
    // the chosen agent is a UI preference; any token was session-only
    await backend.SetAgent(S.setup.provider, "", S.setup.model || "").catch(() => {});
    if (S.setup.copilotWeb) await backend.SetCopilotWeb(S.setup.copilotWeb).catch(() => {});
  }
  update();
  listenToMenu();
  // a window opened on a folder opens it (a New window: none); else the
  // dev server's open folder wins (the remembered one may be the mock's)
  const start = startFolder();
  const ws =
    start ??
    ((backend.kind === "dev" && S.info?.workspace) ||
      S.lastWorkspace ||
      (backend.kind === "mock" ? S.info?.workspace : ""));
  if (ws) await openWorkspace(ws);
}

export function App() {
  useApp();
  const isWide = useSyncExternalStore(onWide, wide);
  // Spatial canvas starts with the narrow rail of its wireframe: icons with
  // a short label under each; the other styles open it on a wide window.
  S.railOpen = S.rail ? S.rail === "open" : isWide && S.appearance.skin !== "spatial";
  useCommandPalette(
    NAV.filter((v) => viewOn(v.id)),
    toggleRail,
  );
  // the app (or a flow's window) crashed last time: say so, once, with the report
  useEffect(() => {
    showLastCrash();
  }, []);
  // Back / Forward (navigation.js): ⌘[ ⌘], Alt+← Alt+→, and the mouse's side buttons
  useEffect(() => {
    const off = [
      register({
        id: "keys",
        keys: ["shift+?", "?", "shift+/"],
        overDialogs: true,
        help: [["?", "Keyboard shortcuts"]],
        run: (e) => {
          e.preventDefault();
          openKeysSheet();
        },
      }),
      register({
        id: "help",
        keys: ["f1"],
        inFields: true,
        help: [["f1", "Help for this screen"]],
        run: (e) => {
          e.preventDefault();
          toggleHelp();
        },
      }),
      register({
        id: "new-menu",
        keys: ["mod+n"],
        inFields: true,
        help: [["mod+n", "New flow, tool, chat or prompt"]],
        run: (e) => {
          e.preventDefault();
          openNewMenu(document.querySelector(".activity-new"));
        },
      }),
      register({
        id: "nav-back",
        keys: ["mod+[", "alt+arrowleft"],
        help: [["mod+[", "Back"]],
        run: () => void navGo(-1),
      }),
      register({
        id: "nav-forward",
        keys: ["mod+]", "alt+arrowright"],
        help: [["mod+]", "Forward"]],
        run: () => void navGo(1),
      }),
    ];
    const mouse = (e) => {
      if (e.button === 3 || e.button === 4) {
        e.preventDefault();
        navGo(e.button === 3 ? -1 : 1);
      }
    };
    window.addEventListener("mouseup", mouse);
    return () => {
      off.forEach((f) => f());
      window.removeEventListener("mouseup", mouse);
    };
  }, []);
  useEffect(() => {
    installFileLinks();
    installModalFocus();
    installTooltips();
    boot();
    return onSystemThemeChange(() => {
      applyAppearance(S.appearance);
      update();
    });
  }, []);
  useEffect(
    () => applyAppearance(S.appearance),
    [S.appearance.theme, S.appearance.skin, S.appearance.fontSize, S.appearance.font, S.appearance.codeFont],
  );

  if (S.runner) {
    // a runner window: that flow's Run screen (a Chatflow: its chats), nothing else
    S.view = S.runnerChat ? "chats" : "flowrun";
    return (
      <div className="app runner-mode">
        <main className="main main-full" data-view={S.view}>
          <ErrorBoundary name={S.runnerChat ? "Chats" : "Runs"} resetKey="runner">
            {S.runnerChat ? <Chats /> : <FlowRun />}
          </ErrorBoundary>
        </main>
        <ErrorBoundary floating name="The prompts">
          <SecretPrompt />
          <QuestionPrompt />
          <PermissionPrompt />
          <FilePreview />
          <DialogHost />
        </ErrorBoundary>
        <Toasts />
      </div>
    );
  }
  if (!S.setup.done)
    return (
      <div className="app">
        <main className="main main-full">
          <Setup />
        </main>
      </div>
    );
  // a screen this build does not have (a link, Back, a remembered tab): Home
  if (!viewOn(S.view)) S.view = "home";
  const view = viewOf(S.view) || VIEWS[0];
  const sec = sectionOf(S.view);
  if (sec) lastTab[sec] = S.view;
  // the Spatial canvas style gives every screen a floating top bar
  const spatial = S.appearance.skin === "spatial";
  // a section's tabs, above its screen (not while a flow is open in the
  // designer, or in a runner window: they use the whole window)
  const tabs = sec && !S.runner && !(S.view === "flows" && S.fl?.flow) ? SECTIONS[sec] : null;
  const wf = S.wf,
    statuses = wf?.steps.map((s) => s.status) || [];
  const gate = statuses.includes("paused");
  const wfState = statuses.includes("running")
    ? "running"
    : gate
      ? "paused"
      : statuses.length && statuses.every((s) => s === "done")
        ? "done"
        : "idle";
  // flow runs count too: one waiting for review must show from every view
  const flowRuns = Object.values(S.flowRuns || {}),
    flowWait = flowRuns.filter((r) => r?.status === "review"),
    flowBusy = flowRuns.filter((r) => r?.status === "running");
  const runState =
    gate || flowWait.length ? "paused" : wfState === "running" || flowBusy.length ? "running" : wfState;
  const cur = wf ? currentStep(wf) : 0,
    allDone = statuses.length && statuses.every((s) => s === "done");
  const t = totals();
  const needs = needsYou();
  return (
    <>
      <div className={"app" + (S.railOpen ? " rail-open" : "")}>
        <nav className="activity" aria-label="Views">
          <button
            className="brand-mark"
            title="Flow Studio · Home"
            aria-label="Flow Studio home"
            onClick={() => {
              S.view = "home";
              update();
            }}
          >
            <Logo size={42} />
          </button>
          <NavArrows />
          <button
            className="activity-btn activity-new"
            title="New flow, tool, chat or prompt (⌘N / Ctrl+N)"
            aria-label="New"
            aria-haspopup="menu"
            onClick={(e) => openNewMenu(e.currentTarget)}
          >
            <Icon.plus />
            <span className="activity-text">New</span>
          </button>
          {GROUPS.map((g) => (
            <div
              key={g.id}
              className={"activity-group" + (g.bottom ? " activity-bottom" : "")}
              role="group"
              aria-label={g.title}
            >
              {g.items.map((id) => {
                const e = entryOf(id),
                  active = e.section ? e.section.views.includes(S.view) : S.view === id,
                  k = NAV.findIndex((x) => x.label === e.label);
                return (
                  <button
                    key={id}
                    className={"activity-btn" + (active ? " active" : "")}
                    title={`${e.label}${k >= 0 && k < 9 ? ` (⌘${k + 1})` : ""}`}
                    aria-label={e.label}
                    aria-current={active ? "page" : undefined}
                    onClick={() => openEntry(id)}
                  >
                    <e.icon />
                    <span className="activity-text">
                      {/* the narrow rail has room for one short word (its title has the rest) */}
                      {!S.railOpen && e.short ? e.short : e.label}
                    </span>
                    {id === "spec" && wf && !allDone && (
                      <span className="activity-meta">
                        {cur + 1}/{wf.steps.length}
                      </span>
                    )}
                    {id === "home" && needs.length > 0 && (
                      <span
                        className="activity-count"
                        aria-label={`${needs.length} thing${needs.length === 1 ? "" : "s"} need${needs.length === 1 ? "s" : ""} you`}
                      >
                        {needs.length}
                      </span>
                    )}
                    {id === "spec" && gate && <span className="activity-dot" aria-label="needs approval" />}
                    {id === "flowsec" && flowWait.length > 0 && (
                      <span
                        className="activity-dot"
                        aria-label={`${flowWait.length} flow run${flowWait.length === 1 ? "" : "s"} waiting for you`}
                      />
                    )}
                  </button>
                );
              })}
            </div>
          ))}
          <div className="activity-tools">
            <button
              className={"activity-btn" + (S.help ? " active" : "")}
              title="Help for this screen (F1)"
              aria-label="Help"
              aria-expanded={!!S.help}
              onClick={toggleHelp}
            >
              <Icon.book />
              <span className="activity-text">Help</span>
            </button>
            <button
              className="activity-btn"
              title="Search views, flows, chats, tools, runs, files and actions (⌘K / Ctrl+K)"
              aria-label="Search views, flows, chats, tools, runs, files and actions"
              onClick={openPalette}
            >
              <Icon.search />
              <span className="activity-text">
                Search… <kbd>⌘K</kbd>
              </span>
            </button>
            <button
              className="activity-btn"
              title={S.railOpen ? "Hide the labels" : "Show the labels"}
              aria-label={S.railOpen ? "Hide sidebar labels" : "Show sidebar labels"}
              aria-expanded={S.railOpen}
              onClick={toggleRail}
            >
              <span className="rail-chev" aria-hidden="true">
                {S.railOpen ? "«" : "»"}
              </span>
              <span className="activity-text">{S.railOpen ? "Hide labels" : "Labels"}</span>
            </button>
          </div>
        </nav>
        {S.railOpen && (
          <Pane
            k="rail"
            v="--rail-w"
            pane=":scope > .activity"
            min={160}
            max={360}
            label="Resize the sidebar"
            className="rail-handle"
          />
        )}
        <main className={"main" + (tabs || spatial ? " has-tabs" : "")} data-view={S.view}>
          {tabs && (
            <SectionTabs sec={tabs} wf={wf} cur={cur} allDone={allDone} gate={gate} flowWait={flowWait} />
          )}
          {!tabs && spatial && !(S.view === "flows" && S.fl?.flow) && <TopBar title={placeLabel(view.id)} />}
          {tabs === SECTIONS.spec && <WorkKindWizard />}
          {tabs ? (
            // the selected section tab's panel (SectionTabs idBase "sec")
            <TabPanel idBase="sec" value={UNDER[S.view] || S.view} className="section-panel">
              <ErrorBoundary name={placeLabel(view.id) || "This view"} resetKey={S.view}>
                <Suspense fallback={<Spinner label="Loading" />}>
                  <view.C />
                </Suspense>
              </ErrorBoundary>
            </TabPanel>
          ) : (
            <ErrorBoundary name={placeLabel(view.id) || "This view"} resetKey={S.view}>
              <Suspense fallback={<Spinner label="Loading" />}>
                <view.C />
              </Suspense>
            </ErrorBoundary>
          )}
        </main>
        <footer className="statusbar">
          <span className="status-item status-brand">
            <Logo size={18} />
            <b>Flow Studio</b>
          </span>
          <span className="status-item">
            <Pill s={runState} />
          </span>
          {wf && (
            <span className="status-item">
              {wf.name} ·{" "}
              {allDone
                ? "complete"
                : wf.steps[cur]
                  ? `step ${cur + 1}/${wf.steps.length} ${wf.steps[cur].title}`
                  : "no steps yet"}
            </span>
          )}
          {gate && (
            <button
              className="status-item status-warn status-btn"
              title="Go to the step that needs your approval"
              onClick={() => {
                S.sel = cur;
                S.view = "workflow";
                update();
              }}
            >
              approval needed
            </button>
          )}
          {flowWait.length > 0 && (
            <button
              className="status-item status-warn status-btn"
              title="Open the flow run that is waiting for your review"
              onClick={() => showFlowRun(flowWait[0].id)}
            >
              {flowWait.length === 1
                ? `flow waiting for you${flowWait[0].flowName ? ": " + flowWait[0].flowName : ""}`
                : `${flowWait.length} flows waiting for you`}
            </button>
          )}
          {!flowWait.length && flowBusy.length > 0 && (
            <button
              className="status-item status-btn"
              title="Open the running flow"
              onClick={() => showFlowRun(flowBusy[0].id)}
            >
              {flowBusy.length === 1
                ? `flow running${flowBusy[0].flowName ? ": " + flowBusy[0].flowName : ""}`
                : `${flowBusy.length} flows running`}
            </button>
          )}
          {t.in > 0 && (
            <button
              className="status-item status-btn"
              title="Used by this workflow · open Metrics"
              onClick={() => go("metrics")}
            >
              {fmtK(t.in + t.out)} tokens ·{" "}
              {isCopilot() ? t.premium + " premium req" : "$" + t.usd.toFixed(3)} · {t.tools} tools
            </button>
          )}
          <span className="status-spacer" />
          <Notices />
          <button
            className="status-item status-btn"
            title="Agent and model · open Settings"
            onClick={() => openSettings("agent")}
          >
            {agentLabel()}
            {S.setup.source ? " · " + S.setup.source : ""}
          </button>
          {S.ws && (
            <button
              className="status-item status-btn"
              title={S.ws.root + " · open Spec workflow › Input"}
              onClick={() => go("inputs")}
            >
              {S.ws.root.split("/").slice(-2).join("/")}
            </button>
          )}
          {S.admin?.hasKey && (
            <button
              className="status-item status-btn"
              title={
                S.admin.unlocked ? "Admin mode is unlocked · open Admin" : "Admin mode is locked · open Admin"
              }
              onClick={() => go("admin")}
            >
              <Icon.lock /> {S.admin.unlocked ? "admin unlocked" : "admin"}
            </button>
          )}
          <button
            className="status-item status-btn"
            title="Theme · open Settings"
            onClick={() => openSettings("appearance")}
          >
            {resolveTheme(S.appearance.theme).name}
          </button>
          <span className="status-item">
            {backend.kind === "desktop"
              ? "v" + (S.info?.version || "")
              : backend.kind === "dev"
                ? "browser preview · real backend"
                : "browser preview · mock backend"}
          </span>
        </footer>
      </div>
      <ErrorBoundary floating name="The rules editor">
        <RulesEditors />
      </ErrorBoundary>
      <ErrorBoundary floating name="The link panel">
        <LinkPanel />
      </ErrorBoundary>
      <ErrorBoundary floating name="The secret prompt">
        <SecretPrompt />
        <QuestionPrompt />
      </ErrorBoundary>
      <ErrorBoundary floating name="The permission prompt">
        <PermissionPrompt />
      </ErrorBoundary>
      <ErrorBoundary
        floating
        name="The file preview"
        resetKey={S.preview?.path || ""}
        onClose={() => {
          S.preview = null;
          update();
        }}
      >
        <FilePreview />
      </ErrorBoundary>
      <ErrorBoundary floating name="The library editor">
        <LibraryEditor />
      </ErrorBoundary>
      <ErrorBoundary floating name="The run picker">
        <RunPicker />
        <FilePicker />
        <ConnectToolDialog />
        <GitHubImportDialog />
        <LibraryZipDialog />
        <CompareDialog />
        <TryVersionDialog />
      </ErrorBoundary>
      <ErrorBoundary floating name="The dialog">
        <DialogHost />
      </ErrorBoundary>
      <ErrorBoundary floating name="The command palette">
        <CommandPalette />
      </ErrorBoundary>
      <ErrorBoundary floating name="The New menu">
        <NewMenuHost />
      </ErrorBoundary>
      <ErrorBoundary floating name="Help">
        <HelpPanel />
      </ErrorBoundary>
      <ErrorBoundary floating name="Keyboard shortcuts">
        <KeysSheet viewLabel={placeLabel(S.view)} />
      </ErrorBoundary>
      <Toasts />
    </>
  );
}

// Toasts: the message of the moment, polite or (errors) an alert, with its
// action's button when it has one (store.js toast)
function Toasts() {
  const act = S.toastAction && (
    <button className="btn secondary toast-act" onClick={toastAct}>
      {S.toastAction.label}
    </button>
  );
  return (
    <>
      <div className="toast" aria-live="polite" onMouseEnter={toastHold} onMouseLeave={toastRelease}>
        {S.toast && S.toastKind !== "error" && (
          <div className="banner toast-msg">
            <span>{S.toast}</span>
            {act}
            <button className="icon-btn" aria-label="Close message" title="Close" onClick={hideToast}>
              <Icon.x />
            </button>
          </div>
        )}
      </div>
      <div className="toast" role="alert" onMouseEnter={toastHold} onMouseLeave={toastRelease}>
        {S.toast && S.toastKind === "error" && (
          <div className="banner error toast-error">
            <Icon.warn />
            <span>{S.toast}</span>
            {act}
            <button className="icon-btn" aria-label="Close message" title="Close" onClick={hideToast}>
              <Icon.x />
            </button>
          </div>
        )}
      </div>
    </>
  );
}

// SectionTabs: a section's screens as tabs (Spec workflow: 1 Setup · 2 Input ·
// 3 Run | Requirements · Change report · Code map; Flows: Start · Designer ·
// Runs · Chats · Ask AI), with what each needs at a glance. Only the Spec
// workflow's steps are numbered; what they made sits after a divider.
function SectionTabs({ sec, wf, cur, allDone, gate, flowWait }) {
  return (
    <nav className="section-tabs" aria-label={sec.label}>
      <span className="section-tabs-title">{sec.label}</span>
      <Tabs
        className="section-tabs-list"
        tabClass="section-tab"
        onClass="on"
        label={sec.label}
        idBase="sec"
        items={sec.views.filter(viewOn).map((id, i) => {
          const step = sec.steps && i < sec.steps;
          return {
            id,
            className:
              (sec.steps && !step ? "section-tab-after" : "") +
              (sec.steps && i === sec.steps ? " section-tab-first-after" : ""),
            label: (
              <>
                {step && <span className="section-tab-num">{i + 1}</span>}
                {viewOf(id).label}
                {id === "inputs" && S.ws?.speckit?.initialized && <Icon.check />}
                {id === "workflow" && wf?.steps?.length > 0 && !allDone && (
                  <span className="section-tab-meta">
                    step {cur + 1}/{wf.steps.length}
                  </span>
                )}
                {id === "workflow" && gate && <Badge tone="warn">approval</Badge>}
                {id === "flowrun" && flowWait.length > 0 && (
                  <Badge tone="warn">{flowWait.length} waiting</Badge>
                )}
              </>
            ),
          };
        })}
        value={UNDER[S.view] || S.view}
        onChange={(id) => {
          S.view = id;
          update();
        }}
      />
      {sec === SECTIONS.spec && <WorkKindChip />}
      {S.appearance.skin === "spatial" && <TopTools />}
    </nav>
  );
}

// TopBar: the Spatial canvas style's bar above a screen that has no section
// tabs (Home, Settings, Admin): where you are, and the same tools as beside
// the tabs.
function TopBar({ title }) {
  return (
    <nav className="section-tabs topbar" aria-label={title}>
      <h2 className="section-tabs-title">{title}</h2>
      <TopTools />
    </nav>
  );
}

// TopTools: search (the command palette) and the open folder, at the right
// of the top bar. They do what the rail's Search and the status bar's folder
// do, where the wireframes put them.
function TopTools() {
  const mac = typeof navigator !== "undefined" && /Mac/.test(navigator.platform || navigator.userAgent);
  return (
    <div className="top-tools">
      <button
        className="top-search"
        title="Search views, flows, chats, tools, runs, files and actions"
        // The name keeps what the search button in the sidebar said before it
        // moved here, and starts with the words you see, so voice control
        // finds it by them.
        aria-label="Search or do: views, flows, chats, tools, runs, files and actions"
        aria-keyshortcuts={mac ? "Meta+K" : "Control+K"}
        onClick={openPalette}
      >
        <Icon.search />
        <span className="top-search-text">Search or do</span>
        <kbd>{mac ? "⌘K" : "Ctrl+K"}</kbd>
      </button>
      {S.ws && (
        <button
          className="btn secondary top-folder"
          title={S.ws.root + " · open Spec workflow › Input"}
          onClick={() => go("inputs")}
        >
          <Icon.folder />
          <span className="top-folder-name">{S.ws.root.split(/[\\/]/).filter(Boolean).pop()}</span>
        </button>
      )}
    </div>
  );
}

// Back and Forward, under the logo: their tooltips name where they lead
const placeName = (e) => {
  if (!e) return "";
  const v = VIEWS.find((x) => x.id === e.view);
  const key = String(e.key || "").replace(/^(run|flow):/, "");
  return (
    (v ? placeLabel(v.id) : e.view) + (key ? " · " + (key.length > 28 ? key.slice(0, 27) + "…" : key) : "")
  );
};
function NavArrows() {
  const mac = typeof navigator !== "undefined" && /Mac/.test(navigator.platform || navigator.userAgent);
  const b = peek(-1),
    f = peek(1);
  return (
    <div className="nav-arrows" role="group" aria-label="Back and forward">
      <button
        className="icon-btn"
        disabled={!canBack()}
        aria-label={b ? "Back to " + placeName(b) : "Back"}
        title={b ? `Back to ${placeName(b)} (${mac ? "⌘[" : "Alt+←"})` : "Back"}
        onClick={() => navGo(-1)}
      >
        <Icon.back />
      </button>
      <button
        className="icon-btn"
        disabled={!canForward()}
        aria-label={f ? "Forward to " + placeName(f) : "Forward"}
        title={f ? `Forward to ${placeName(f)} (${mac ? "⌘]" : "Alt+→"})` : "Forward"}
        onClick={() => navGo(1)}
      >
        <Icon.forward />
      </button>
    </div>
  );
}

// A crash closes the window without a word (internal/crashlog keeps why):
// the next start says when and what, and copies the report to send on.
async function showLastCrash() {
  let r;
  try {
    r = await backend.LastCrash();
  } catch {
    return;
  }
  if (!r) return;
  const who = r.kind === "runner" ? "A flow's window" : "Flow Studio";
  const reason = (r.text || "").split("\n").find((l) => l.trim()) || "no reason was written";
  const ok = await confirmDialog(
    `${who} closed unexpectedly (${ago(r.at)}): ${reason}. The crash report is saved at ${r.path}. Copy it, to send it on?`,
    { title: who + " closed unexpectedly", ok: "Copy report" },
  );
  if (!ok) return;
  try {
    await writeText(r.text);
    toast("Crash report copied");
  } catch (e) {
    toast(errMsg(e), "error");
  }
}
