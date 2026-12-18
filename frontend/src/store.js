// App state. Server data (workspace, workflow, runs) comes from the backend;
// UI preferences (appearance, current view, chosen agent) live in
// localStorage. Components read `S` and call `update()` after mutating it.
import { keepNewer } from "./lib/flowstate.js";
import { useRef, useSyncExternalStore } from "react";
import { createAreas, sameShallow } from "./lib/areas.js";
import { backend } from "./api/backend.js";
import { cached } from "./lib/evCache.js";

const PREFS_KEY = "codegen.prefs.v1";
const loadPrefs = () => {
  try {
    return JSON.parse(localStorage.getItem(PREFS_KEY) || "null");
  } catch {
    return null;
  }
};
// savePrefs writes the persisted fields, but only when they changed: update()
// runs for every streamed event and keystroke, and most of those touch no pref.
let savedPrefs = "";
const savePrefs = () => {
  const text = JSON.stringify({
    appearance: S.appearance,
    view: S.view,
    setup: S.setup,
    lastWorkspace: S.ws?.root || S.lastWorkspace,
    recent: S.recent,
    tab: S.run.tab,
    panes: S.panes,
    layout: S.layout,
    rail: S.rail,
    inspOpen: S.inspOpen,
  });
  if (text === savedPrefs) return;
  try {
    localStorage.setItem(PREFS_KEY, text);
    savedPrefs = text;
  } catch {
    /* storage unavailable */
  }
};

const p = loadPrefs() || {};
// layout flags (see S.layout), e.g. "flows:pal:c" = Flow designer palette collapsed
const LAYOUT_FLAGS = [
  "files:ai:c",
  "files:ai:open",
  "flows:insp:c",
  "flows:list:c",
  "flows:pal:c",
  "flows:pal:full",
  "flows:insp:keep",
  "fr:ai:open",
  "wf:lc:c",
  "wf:lc:full",
  "wf:steps:full",
  "wiz:all",
];
// appearanceOf: the saved appearance over the defaults. Spatial canvas is the
// default style. Every install saved the old default ("workbench") whether
// or not you picked it, so a style counts as yours only once you choose one
// in Settings (skinChosen); until then it moves to Spatial canvas.
export function appearanceOf(saved) {
  const a = { theme: "system", skin: "spatial", fontSize: 13, font: "", codeFont: "", ...(saved || {}) };
  if (!a.skinChosen) a.skin = "spatial";
  return a;
}
export const S = {
  appearance: appearanceOf(p.appearance),
  view: p.view || "home",
  setup: { done: false, provider: "", source: "", model: "", ...(p.setup || {}) },
  lastWorkspace: p.lastWorkspace || "",
  recent: Array.isArray(p.recent) ? p.recent.filter((r) => typeof r === "string") : [], // windows.js
  // side pane widths in px, by pane key (PaneHandle); persisted
  panes: Object.fromEntries(
    Object.entries(p.panes || {}).filter(([k, v]) => typeof v === "number" && !LAYOUT_FLAGS.includes(k)),
  ),
  // hidden/collapsed parts of the layout, by key (true when on); persisted.
  // Older prefs kept these in panes: they move over here.
  layout: {
    ...Object.fromEntries(LAYOUT_FLAGS.filter((k) => p.panes?.[k]).map((k) => [k, true])),
    ...(p.layout || {}),
  },
  rail: p.rail || "", // sidebar labels: "open" | "closed" | "" (automatic: open on wide windows)
  info: null,
  edition: null, // the optional features this build has (featureOn)
  ws: null, // WorkspaceState from the hub
  wsError: "",
  wf: null, // workflow
  specAttention: [], // tracked steps with items waiting for a person (attention.js)
  sel: 0, // selected step index
  events: {}, // runId -> events[]
  loaded: {}, // runId -> true when history was fetched
  run: { tab: p.tab || "now", dbgFilter: "all", dbgOpen: [], dbgAll: false },
  files: { list: [], sel: "", content: "", open: {}, compile: null },
  tb: null, // tool builder state
  secrets: {}, // name -> bool: has a value without asking; values never kept here
  secretInfo: {}, // name -> { source, env, envSet, via: session|env|ask|missing }
  permAsks: [], // pending "permission.request" events (the AI asks to use a tool)
  secretAsks: [], // pending "secret.request" events (a tool waits for the user)
  questionAsks: [], // pending "question.request" events (ask_user waits for the user)
  flowRuns: {}, // flow run id → latest state (from "flow.state" events)
  results: {}, // run id → its results folder (RunResults), loaded on demand
  threads: {}, // run id → the conversation it continues (RunThread)
  history: { runs: [], sel: "", pos: 0, playing: false },
  // tool reliability: name → latest calls' numbers (toolStats.js)
  toolStats: null,
  // the flow lists' search and tag filters, per list (flowLists.jsx)
  flowFilter: {},
  metrics: null,
  wizSection: "w-lang",
  toast: "",
  toastKind: "", // "info" | "error"
  toastAction: null, // { label, run }: a button on the toast (toast())
  notices: [], // the last 20 toasts { msg, kind, at }, newest first (Notices.jsx)
  noticesUnread: 0,

  // --- session state owned by one feature module (created there on first use) ---
  // Each module keeps its own factory with defaults (e.g. fl() in Flows.jsx);
  // they are listed here so the whole shape of S is in one place.
  admin: null, // AdminStatus from the hub (store.refreshAdmin)
  managed: null, // managed tool catalog (store.js, Admin.jsx)
  builtins: null, // built-in tools (Builtins.jsx)
  flowBuiltins: null, // built-in tools usable as flow steps (Flows.jsx, Inputs.jsx)
  toolTags: null, // tool name -> tags (Tools.jsx)
  pkg: null, // package and proxy settings (Packages.jsx)
  housekeeping: null, // auto-archive settings (RunHousekeeping.jsx)
  models: null, // model list for ModelPicker
  recentRuns: null, // runs offered by "Refer to earlier runs" (Playground.jsx)
  tf: null, // Tools list filter (Tools.jsx tf())
  bt: null, // selected built-in tool (Builtins.jsx)
  cx: null, // selected Copilot extension (CopilotExts.jsx)
  sk: null, // Spec Kit card state (Inputs.jsx sk())
  fa: null, // Files › Ask AI (Files.jsx fa())
  pg: null, // Prompt playground (Playground.jsx pg())
  pgPicker: null, // "Refer to earlier runs" dialog (Playground.jsx)
  fl: null, // Flow designer (Flows.jsx fl())
  flowClip: null, // copied flow steps (Flows.jsx)
  frun: null, // Run flows (FlowRun.jsx frs())
  guide: "", // Flow step guide: step type in view (FlowGuide.jsx)
  hk: null, // run list selection and groups (RunHousekeeping.jsx)
  rulesUi: null, // rule drawer and bulk editor (RulesEditors.jsx)
  libEdit: null, // skill / script editor drawer (LibraryEditor.jsx)
  preview: null, // file preview panel (FilePreview.jsx)
  dialog: null, // confirm / ask dialog (Dialog.jsx)
  palette: null, // command palette { q } while open (CommandPalette.jsx)
  cmdFlows: null, // flows listed in the command palette
  metricsRange: null, // Metrics range (Metrics.jsx)
  metricsShown: null,
  metricsLoading: false,
  settingsTab: "appearance", // Settings tab (Appearance.jsx)
  themeFamily: "", // theme family tab in Settings › Appearance
  m3seed: "", // Android theme: own seed color and brightness
  m3dark: true,
  railOpen: false, // computed by App from rail and the window width
  scrollTo: "", // one-shot: element id to scroll to after a view opens
  wfChanges: false, // approval banner: "Request changes" field open (Workflow.jsx)
  zipBusy: false, // project zip being written
  toolShare: null, // Tools export / import dialog (views/tools/Share.jsx)

  // --- more feature state, created on first use ---
  // undefined until the feature first sets it (some code tells undefined
  // from null: S.connectors is fetched when undefined).
  // App and its panels
  help: undefined, // the help topic open (App.jsx, FlowGuide.jsx)
  keysSheet: undefined, // true while the keyboard shortcuts sheet is open (KeysSheet.jsx)
  newMenu: undefined, // where the New menu is open ({ left, top }) (NewMenu.jsx)
  cmdChats: undefined, // chats the command palette offers (CommandPalette.jsx)
  link: undefined, // the link preview panel ({ url, at, loading }) (LinkPanel.jsx)
  ctxPanel: undefined, // the context panel is open (ContextPanel.jsx)
  ctxPanelNarrow: false, // opened in a narrow window, until it is resized (ContextPanel.jsx)
  pager: undefined, // list id → { page, size, sig } (Pager.jsx)
  lists: undefined, // list layouts of the open project (listLayout.jsx)
  listHidden: undefined, // list id → hidden (ListPane.jsx)
  itemTags: undefined, // item → tags (ItemTags.jsx)
  feedback: undefined, // answer id → { open, rating, comment, busy } (AnswerFeedback.jsx)
  ghUser: undefined, // the signed-in GitHub user (App.jsx, FlowIntro.jsx)
  runner: undefined, // the flow this window runs on its own (App.jsx, FlowRun.jsx)
  runnerChat: undefined, // that flow is a Chatflow (App.jsx)
  _wsInput: undefined, // the folder typed in the wizard (Wizard.jsx)
  // Home, chats and connectors
  home: undefined, // { flows, chats, runs } (Home.jsx)
  chat: undefined, // the open chat (Chats.jsx, attention.js)
  connectors: undefined, // connectors to chat with; fetched while undefined (ChatConnectors.jsx)
  connectTool: undefined, // the Connect a tool dialog (ConnectTool.jsx)
  works: undefined, // Spec workflow works offered as sources (Sources.jsx)
  revisions: undefined, // proposed document revisions (WorkChat.jsx, attention.js)
  revisedAt: undefined, // when a revision was last applied: views reload (WorkChat.jsx)
  // Spec workflow
  harness: undefined, // the step's harness: people, reviews, approvals (Harness.jsx, GateCard.jsx)
  trackLeads: undefined, // { key, leads }: the lead persona per step (Harness.jsx)
  personas: undefined, // { list, sel, draft, kbs, error, newFor } (Personas.jsx)
  peOpen: undefined, // persona editor: section → open (Personas.jsx)
  req: undefined, // Requirements tab (Requirements.jsx)
  changeReport: undefined, // Change report tab (ChangeReport.jsx)
  codeMap: undefined, // Code map tab (CodeMap.jsx)
  codeChanges: undefined, // Code changes view (CodeChanges.jsx)
  buildCheck: undefined, // the build check (BuildCheck.jsx)
  slices: undefined, // the slices of the work under way (notes.jsx)
  specSources: undefined, // { kbs, cons }: sources a step may use (Inputs.jsx)
  workKind: undefined, // the kind-of-work chooser (WorkKind.jsx)
  oq: undefined, // step id → its open questions (OpenQuestions.jsx)
  wfMove: undefined, // a step being moved (workflow/steps.jsx)
  wfComment: undefined, // the approval comment being written (GateCard.jsx)
  wfApproveAs: undefined, // the approver chosen (GateCard.jsx)
  _prompt: undefined, // the step whose full prompt is shown (ReadyCard.jsx)
  // Knowledge and skills
  kn: undefined, // knowledge bases list (Knowledge.jsx)
  knOpen: undefined, // card → open (Knowledge.jsx)
  knView: undefined, // the knowledge base being read (KBView.jsx)
  knLast: undefined, // per knowledge base: the document and tab last open in KBView
  knReview: undefined, // reviewing a condensed knowledge base (CondenseReview.jsx)
  knSkills: undefined, // skills offered as sources (Knowledge.jsx, Sources.jsx)
  condense: undefined, // knowledge base id → its condensing (KnowledgeCondense.jsx)
  skOpen: undefined, // the skill open in Skills (Skills.jsx)
  skVers: undefined, // skill → its versions (Skills.jsx)
  skillTag: undefined, // the tag the skills are filtered by (Skills.jsx)
  ghImport: undefined, // the GitHub import dialog (GitHubImport.jsx)
  libZip: undefined, // the library zip import/export dialog (LibraryZip.jsx)
  // Tools, the playground and secrets
  agentTools: undefined, // the agent's own tools (Playground.jsx)
  toolCats: undefined, // tool → category (Sources.jsx, Palette.jsx, Finder.jsx)
  toolHist: undefined, // tool → its test history (tools/model.jsx)
  pgFiles: undefined, // files attached in the playground (Playground.jsx, filePick.js)
  pgStale: undefined, // the playground's run list needs reloading (Playground.jsx)
  projectSecrets: undefined, // the project's secrets (flows/Fields.jsx, RefComplete.jsx)
  projectSecretsFor: undefined, // the project they were loaded for (SecretsSettings.jsx)
  // Flows and their runs
  wiz: undefined, // the flow wizard (FlowWizard.jsx)
  wizProgress: undefined, // the wizard's progress ({ id, phase, msg, at }) (FlowWizard.jsx)
  wizSessFilter: undefined, // { q, phase } (WizardSessions.jsx)
  flIntro: undefined, // the flows' intro card (FlowIntro.jsx)
  inspOpen: p.inspOpen || undefined, // inspector: section → open (Inspector.jsx), kept between sessions
  compare: undefined, // two runs compared ({ a, b }) (flowrun/Rerun.jsx)
  tryVersion: undefined, // trying another version of a flow (flowrun/Rerun.jsx)
  // Metrics
  mx: undefined, // the metrics explorer: measure, split, filters (Metrics.jsx)
  mRange: undefined, // the range shown (Metrics.jsx)
  mPrev: undefined, // the metrics of the range before, to compare (Metrics.jsx)
  mRows: undefined, // the explorer's rows (Metrics.jsx)
  mValue: undefined, // what an hour is worth (Metrics.jsx)
  mValueEdit: undefined, // that value being edited (Metrics.jsx)
  mFlowIds: undefined, // ids of the flows that still exist (Metrics.jsx)
};

// Every update, and the areas of the screen each touched (lib/areas.js).
const areas = createAreas();
const subs = new Set();
// afterUpdate: called after every update, before the screen redraws (the
// Back / Forward history records where you are: navigation.js)
export const afterUpdate = new Set();
export const savePrefsNow = () => savePrefs();
// update() after changing S. Several calls in one task (an event handler, a
// burst of streamed events) share one notification, sent in a microtask: it
// still runs before any timer, so code that does update() then setTimeout(…)
// sees the new render.
//
// update(area) is for changes only one area of the screen shows, made many
// times a second: a step dragged on the canvas ("canvas"), a field typed in
// the Flow designer ("designer"). Only the components that follow that area
// (useArea) redraw, not the whole app. A plain update() redraws everything,
// so a change that is not tagged can never leave a stale screen.
//
// Typing is the exception: a text box bound to S must re-render inside the
// input event. Otherwise React puts the old value back when the event ends
// and the new one arrives a moment later, which moves the caret to the end,
// so text could only be typed at the end of a box. React batches these
// notifications itself and renders once, before the event ends.
let pending = false;
const TYPING = new Set([
  "input",
  "change",
  "beforeinput",
  "compositionend",
  "paste",
  "cut",
  "drop",
  "keydown",
]);
export function update(area) {
  areas.bump(area);
  const ev = typeof window !== "undefined" ? window.event : undefined;
  if (ev && TYPING.has(ev.type)) subs.forEach((f) => f());
  if (pending) return;
  pending = true;
  queueMicrotask(() => {
    pending = false;
    savePrefs();
    afterUpdate.forEach((f) => f());
    subs.forEach((f) => f());
  });
}
const subscribe = (f) => (subs.add(f), () => subs.delete(f));

// useApp: the app's root follows the whole store (every plain update()).
export function useApp() {
  const get = () => areas.version();
  return useSyncExternalStore(subscribe, get, get);
}

// useArea: a component that also redraws for updates to these areas (and,
// like everything, for plain updates). Wrap a child that should not
// redraw with its parent in memo().
export function useArea(...names) {
  const get = () => areas.version(names);
  return useSyncExternalStore(subscribe, get, get);
}

// useStore(select): the part of the store a component shows. It redraws
// when that part changes, not on every update: a memo() component that
// reads only S.toast, say, skips the redraws that change other things.
// S is changed in place, so select values (strings, numbers, ids, a new
// array of them), not an object that stays the same while its insides
// change. Results are compared one level deep.
export function useStore(select) {
  const last = useRef(/** @type {{ v: any } | null} */ (null));
  const get = () => {
    const v = select(S);
    if (last.current && sameShallow(last.current.v, v)) return last.current.v;
    last.current = { v };
    return v;
  };
  return useSyncExternalStore(subscribe, get, get);
}

// toast(msg, kind, action): kind "error" stays 8 s (and can be closed), the
// rest 3.2 s; pointer over the toast holds it (toastHold/toastRelease).
// action, optional: { label, run } shown as a button on the toast (Undo,
// Open…, Show in folder); a toast with one stays 8 s, and its button closes
// it. Checks of what someone typed belong by the field, not here.
let toastTimer;
const TOAST_MS = { error: 8000, warn: 8000 };
export function hideToast() {
  clearTimeout(toastTimer);
  S.toast = "";
  S.toastKind = "";
  S.toastAction = null;
  update();
}
export function toastRelease() {
  clearTimeout(toastTimer);
  if (S.toast) toastTimer = setTimeout(hideToast, S.toastAction ? 8000 : TOAST_MS[S.toastKind] || 3200);
}
// runs the toast's action and closes it
export function toastAct() {
  const a = S.toastAction;
  hideToast();
  try {
    const r = a?.run?.();
    r?.catch?.((e) => toast(errMsg(e), "error"));
  } catch (e) {
    toast(errMsg(e), "error");
  }
}
export function toastHold() {
  clearTimeout(toastTimer);
}
export function toast(msg, kind = "info", action = null) {
  S.toast = String(msg);
  S.toastKind = kind;
  S.toastAction = action?.label && action?.run ? action : null;
  // the message list on the status bar keeps them after the toast is gone
  S.notices = [{ msg: S.toast, kind, at: Date.now() }, ...(S.notices || [])].slice(0, 20);
  S.noticesUnread = (S.noticesUnread || 0) + 1;
  update();
  toastRelease();
}
export const errMsg = (e) => String(e?.message || e || "error").replace(/^Error:\s*/, "");
export async function call(fn, ...args) {
  try {
    return await fn(...args);
  } catch (e) {
    toast(errMsg(e), "error");
    throw e;
  }
}

// Debounced saves so typing does not write a file per keystroke.
const timers = {};
export function debounce(key, ms, fn) {
  clearTimeout(timers[key]);
  timers[key] = setTimeout(fn, ms);
}
export const saveProfile = () =>
  debounce(
    "profile",
    350,
    () => S.ws && backend.SaveProfile(S.ws.profile).catch((e) => toast(errMsg(e), "error")),
  );
// S.wfSaved counts the saves that landed: what reads the saved workflow
// back (the cost estimates) keys on it, not on the edit, which is saved
// a moment later.
export const saveWorkflow = () =>
  debounce(
    "workflow",
    350,
    () =>
      S.wf &&
      backend.SaveWorkflow(S.wf).then(
        () => ((S.wfSaved = (S.wfSaved || 0) + 1), update()),
        (e) => toast(errMsg(e), "error"),
      ),
  );

export async function openWorkspace(path, viaPicker) {
  try {
    const ws = viaPicker ? await backend.PickFolder() : await backend.OpenWorkspace(path);
    if (!ws || !ws.root) return;
    // Go encodes empty slices as null
    ws.libraries = ws.libraries || [];
    ws.extensions = ws.extensions || [];
    if (ws.profile)
      for (const k of ["global", "project", "folders", "rules"]) ws.profile[k] = ws.profile[k] || [];
    if (ws.workflow) ws.workflow.steps ||= [];
    S.ws = ws;
    S.wf = ws.workflow;
    S.wsError = "";
    S.lastWorkspace = ws.root;
    S.recent = [ws.root, ...(S.recent || []).filter((r) => r !== ws.root)].slice(0, 8); // windows.js
    if (ws.movedOut)
      toast(
        `Flow Studio's working files for ${ws.name} moved out of the project to ${ws.movedOut}. ` +
          "Only Spec Kit's files, the specs, the code and the agent's instructions and skills stay in the project.",
        "warn",
      );
    if (ws.library)
      toast(
        `${ws.library.added} flows, knowledge bases, tools, connectors and skills from your projects are now in Flow Studio's shared library (~/.flowwright/library), used by every folder` +
          (ws.library.from?.length
            ? `. Flow Studio's files were moved out of ${ws.library.from.join(", ")} to ~/.flowwright/projects, every file kept`
            : "") +
          (ws.library.renamed?.length
            ? `. Renamed, as the library had others of the same name: ${ws.library.renamed.join("; ")}`
            : "") +
          ".",
        ws.library.renamed?.length ? "warn" : "info",
      );
    S.sel = currentStep(S.wf);
    S.files = { list: [], sel: "", content: "", open: {}, compile: null };
    S.history = { runs: [], sel: "", pos: 0, playing: false };
    S.pkg = null;
    update();
    loadStepEvents(S.sel);
    refreshSecrets();
    loadSpecAttention();
    loadHarness();
    loadSlices();
    // the revisions proposed in chats about a work (components/WorkChat.jsx)
    if (typeof window !== "undefined") window.dispatchEvent(new CustomEvent("specwright:revisions"));
  } catch (e) {
    S.wsError = errMsg(e);
    if (S.ws) toast(S.wsError, "error"); // still on the folder that was open
    update();
  }
}

export async function refreshWorkflow() {
  if (!S.ws) return;
  const wf = await backend.Workflow();
  // keep local edits that may not have been saved yet
  if (!wf) return;
  wf.steps ||= [];
  if (S.wf)
    for (const st of wf.steps) {
      const o = S.wf.steps.find((x) => x.id === st.id);
      if (o)
        Object.assign(st, {
          input: o.input,
          instructions: o.instructions,
          options: o.options,
          feedback: o.feedback,
        });
    }
  S.wf = wf;
  update();
  loadSpecAttention();
  loadHarness();
  loadSlices();
}

// loadSlices: how far the slices of the change under way have got (core
// slices.go SliceProgress), for Modernize and Migrate
let slicesSeq = 0;
export async function loadSlices() {
  if (!S.ws || !S.wf || S.wf.id?.startsWith("speckit")) {
    S.slices = null;
    return;
  }
  const n = ++slicesSeq;
  try {
    const p = await backend.SliceProgress();
    if (n !== slicesSeq) return;
    S.slices = p?.slices?.length ? p : null;
  } catch {
    S.slices = null;
  }
  update();
}

// loadHarness: the Spec workflow's harness (core harness.go): each step's
// people and document version, the record, the open proposals
let harnessSeq = 0;
export function loadHarness() {
  if (!S.ws || !S.wf?.id?.startsWith("speckit")) {
    S.harness = null;
    return Promise.resolve(null);
  }
  const n = ++harnessSeq;
  return Promise.resolve(backend.SpecHarness?.(""))
    .then((h) => {
      if (n !== harnessSeq) return;
      S.harness = h || null;
      update();
    })
    .catch(() => {});
}

// approverName: who approves a step by default (its named approver, else
// git's user.name)
export function approverName(step) {
  const h = S.harness;
  return h?.steps?.find((x) => x.rule.step === step)?.assignment?.approver || h?.me || "";
}

// loadSpecAttention: the Spec workflow's items that wait for a person, for
// Home (attention.js)
export function loadSpecAttention() {
  backend
    .SpecAttention?.()
    .then((x) => {
      S.specAttention = x || [];
      update();
    })
    .catch(() => {});
}

export async function refreshExtensions() {
  if (!S.ws) return;
  S.ws.extensions = (await backend.Extensions().catch(() => [])) || [];
  update();
}

// The optional features this build has (internal/features: fixed when
// the app is built, never a setting). The screens, menus and buttons of
// the others are not shown; the backend refuses their calls too. Nothing
// optional shows until the edition is known (loadEdition, at start).
export const featureOn = (id) => !!S.edition?.on?.includes(id);

// The screens that belong to an optional feature.
const VIEW_FEATURE = {
  dashboards: "dashboards",
  chats: "chats",
  playground: "askai",
  knowledge: "knowledge",
};
export const viewOn = (view) => !VIEW_FEATURE[view] || featureOn(VIEW_FEATURE[view]);

export async function loadEdition() {
  S.edition = await backend.Features().catch(() => null);
  update();
}

// Admin mode state (key, lock, trust) and the global managed tools.
export async function refreshAdmin() {
  S.admin = await backend.AdminStatus().catch(() => null);
  S.managed = (await backend.ManagedTools().catch(() => [])) || [];
  update();
}

export async function refreshSecrets() {
  // the draft being edited wins over the saved copy of the same secret
  const byName = new Map();
  for (const s of (S.ws?.extensions || []).flatMap((e) => e.secrets || [])) byName.set(s.name, s);
  for (const s of S.tb?.draft?.secrets || []) byName.set(s.name, s);
  if (!byName.size) return;
  const info = await backend.SecretInfo([...byName.values()]).catch(() => []);
  for (const st of info || []) {
    S.secretInfo[st.name] = st;
    S.secrets[st.name] = st.via === "session" || st.via === "env";
  }
  update();
}
export const refreshSecretsSoon = () => debounce("secrets", 250, refreshSecrets);

export async function loadStepEvents(i) {
  const st = S.wf?.steps[i];
  if (!st?.lastRun || S.loaded[st.lastRun]) return;
  S.loaded[st.lastRun] = true;
  const evs = await backend.RunEvents(st.lastRun).catch(() => []);
  const live = S.events[st.lastRun] || [];
  const seen = new Set(evs.map((e) => e.seq));
  S.events[st.lastRun] = evs.concat(live.filter((e) => !seen.has(e.seq))).sort((a, b) => a.seq - b.seq);
  update();
}

// wfComplete: every step is done, an optional one (the Spec workflow's
// Document) aside unless it is running or waiting for approval
export const wfComplete = (wf) =>
  wf.steps.every(
    (s) => s.status === "done" || (s.optional && s.status !== "running" && s.status !== "paused"),
  );

export const currentStep = (wf) => {
  if (!wf) return 0;
  const k = wf.steps.findIndex((s) => s.status !== "done");
  return k === -1 ? wf.steps.length - 1 : k;
};

// Events from the hub.
let wfTimer;
// Events of every run seen in a session would otherwise stay in memory. Keep
// the runs on screen, the live ones and the last MAX_RUNS touched; others are
// dropped and fetched again (S.loaded) when opened.
const MAX_RUNS = 30;
const touched = new Map(); // run id -> last time an event arrived or it was shown
export function touchRun(id) {
  if (id) touched.set(id, Date.now());
}
function onScreen() {
  const ids = new Set([
    S.history?.sel,
    S.pg?.sel,
    S.frun?.runId,
    S.fa?.runId,
    ...(S.wf?.steps || []).map((s) => s.lastRun),
  ]);
  for (const [id, st] of Object.entries(S.flowRuns || {}))
    if (["running", "review", "scheduled"].includes(st?.status)) ids.add(id);
  return ids;
}
function pruneEvents() {
  const ids = Object.keys(S.events);
  if (ids.length <= MAX_RUNS) return;
  const keep = onScreen();
  const old = ids
    .filter((id) => !keep.has(id) && (S.events[id] || []).some((x) => x.type === "run.end"))
    .sort((a, b) => (touched.get(a) || 0) - (touched.get(b) || 0));
  for (const id of old.slice(0, ids.length - MAX_RUNS)) {
    delete S.events[id];
    delete S.loaded[id];
    touched.delete(id);
  }
}

// the Chats screen's event handler (set by views/Chats.jsx)
let chatListener = null;
export const setChatListener = (f) => (chatListener = f);

// putFlowRun saves a flow run's state, unless the screen already has it
// finished (flowstate.js: a fast run's last event can beat the reply that
// started it)
export function putFlowRun(st, id = st?.id) {
  if (!st || !id) return S.flowRuns[id];
  S.flowRuns[id] = keepNewer(S.flowRuns[id], st);
  return S.flowRuns[id];
}

// backend events come one task each, so each gave a render of the whole
// app: a running flow sends dozens a second. queueHubEvent handles them
// together once a frame (P4), or after 100 ms where frames stop (a hidden
// window): their update() calls then make one render.
let hubQueue = [];
function flushHub() {
  const q = hubQueue;
  hubQueue = [];
  for (const e of q) onHubEvent(e);
}
export function queueHubEvent(e) {
  if (hubQueue.push(e) > 1) return;
  let done = false;
  const run = () => !done && ((done = true), flushHub());
  if (typeof requestAnimationFrame === "function") requestAnimationFrame(run);
  setTimeout(run, 100);
}

export function onHubEvent(e) {
  if (e.run_id && e.type !== "workflow.changed") {
    if (!S.events[e.run_id]) pruneEvents();
    touchRun(e.run_id);
    const arr = (S.events[e.run_id] ||= []);
    // each "flow.state" carries the whole run, every step's output included:
    // only the newest is kept, or memory grew with the square of the steps (P5)
    if (e.type === "flow.state") {
      let i = arr.length - 1;
      while (i >= 0 && arr[i].type !== "flow.state") i--;
      if (i >= 0 && !(arr[i].seq > e.seq)) arr.splice(i, 1);
    }
    // an event without a number (a permission or secret request) is never a repeat
    if (!e.seq || !arr.length || arr[arr.length - 1].seq < e.seq) arr.push(e);
    else if (!arr.some((x) => x.seq === e.seq)) {
      arr.push(e);
      arr.sort((a, b) => a.seq - b.seq);
    }
    // a run the Playground list does not have yet (a trigger's or an
    // agent's): it reads the list again
    if (
      (e.type === "run.start" || e.type === "run.end") &&
      S.pg?.runs &&
      !S.pg.runs.some((x) => x.id === e.run_id)
    )
      S.pgStale = true;
  }
  // a flow run started or ended, or published data: an open dashboard reads again
  if (e.type === "dashboard.data" || e.type === "run.start" || e.type === "run.end")
    S.dashTick = (S.dashTick || 0) + 1;
  // the AI changed a dashboard (Ask AI's dashboard_edit): its list and an
  // open view follow, and you are told, with the way back
  if (e.type === "dashboard.saved") {
    S.dashTick = (S.dashTick || 0) + 1;
    const id = e.dashboard;
    import("./views/Dashboards.jsx").then((m) => m.loadDashboards());
    if (e.by === "ai" && id)
      toast(e.summary + " Undo it from the dashboard’s ⋯ › Versions.", "ok", {
        label: "Open the dashboard",
        run: () => import("./views/Dashboards.jsx").then((m) => m.showDashboard(id)),
      });
  }
  // slices.md written or ticked: the slice count follows
  if ((e.type === "fs.write" || e.type === "fs.edit") && /(^|\/)slices\.md$/.test(e.path || "")) loadSlices();
  switch (e.type) {
    case "workflow.changed":
      clearTimeout(wfTimer);
      wfTimer = setTimeout(refreshWorkflow, 60);
      break;
    case "harness.changed":
      loadHarness();
      break;
    case "info.probed": // the agent CLIs' versions and the installed languages are known now (P2)
      backend
        .Info()
        .then((i) => i && ((S.info = { ...S.info, agents: i.agents, runtimes: i.runtimes }), update()))
        .catch(() => {});
      break;
    case "sliceloop.stopped":
    case "autopilot.stopped":
      toast(e.summary, "warn");
      break;
    case "slice.unchanged":
      toast(e.summary);
      break;
    case "sliceloop.revisit":
      toast(e.summary);
      loadSlices();
      break;
    case "sliceloop.aside":
      toast(e.summary, "warn");
      loadSlices();
      break;
    case "sliceloop.done":
      toast(e.summary);
      loadSlices();
      break;
    case "buildcheck.changed":
      // the build check ran a command or ended (views/BuildCheck.jsx listens)
      if (typeof window !== "undefined") window.dispatchEvent(new CustomEvent("specwright:buildcheck"));
      break;
    case "revision.proposed":
    case "revision.decided":
      // a chat proposed (or someone decided) a revision of a work's
      // document (components/WorkChat.jsx listens)
      if (typeof window !== "undefined") window.dispatchEvent(new CustomEvent("specwright:revisions"));
      break;
    case "workspace.files":
      // flows changed on disk (an agent in the Playground, another window, git):
      // the Flow designer reloads them or asks (views/Flows.jsx listens)
      if (
        typeof window !== "undefined" &&
        (e.changes || []).some((c) => c.path.startsWith(".codegen/flows/"))
      )
        window.dispatchEvent(new CustomEvent("specwright:flows-changed", { detail: e.changes }));
      if (S.view === "files" && S.ws)
        backend
          .ListFiles()
          .then((l) => {
            S.files.list = l || [];
            update();
          })
          .catch(() => {});
      if (
        (e.changes || []).some(
          (c) =>
            c.path === "package.json" ||
            c.path.startsWith(".codegen/skills") ||
            c.path.startsWith(".codegen/scripts") ||
            c.path === ".codegen/extensions.json" || // tools changed by an agent or another window
            c.path.startsWith(".codegen/tools/") ||
            c.path.startsWith(".github/extensions/"),
        )
      )
        backend
          .Workspace()
          .then((ws) => {
            S.ws = { ...S.ws, extensions: ws.extensions || [], libraries: ws.libraries || [] };
            update();
          })
          .catch(() => {});
      break;
    case "build.line":
      if (S.files.compile?.running) S.files.compile.out += (S.files.compile.out ? "\n" : "") + e.summary;
      break;
    case "store.error": // run history could not be written (disk full, no access)
    case "results.error": // a run's results folder could not be written
      toast(e.summary || "Could not save run history.", "error");
      break;
    case "results.saved":
      delete S.results[e.run_id];
      break;
    case "flow.state":
      if (e.state) putFlowRun(e.state, e.run_id);
      break;
    case "chat.session":
    case "chat.text":
    case "chat.message":
    case "chat.step":
      chatListener?.(e); // views/Chats.jsx
      break;
    case "question.request":
      if (!S.questionAsks.some((r) => r.id === e.id))
        S.questionAsks.push({
          id: e.id,
          title: e.title || "",
          intro: e.intro || "",
          for: e.for || "",
          questions: e.questions || [],
          deadline: e.deadline,
          step: e.step || "",
          run: e.run_id || "",
        });
      break;
    case "question.resolved":
      S.questionAsks = S.questionAsks.filter((r) => r.id !== e.id);
      break;
    case "secret.request":
      if (!S.secretAsks.some((r) => r.id === e.id))
        S.secretAsks.push({
          id: e.id,
          tool: e.tool,
          secrets: e.secrets || [],
          reason: e.reason || "",
          step: e.step || "",
          run: e.run_id || "",
          at: Date.now(),
        });
      break;
    case "notify": {
      // the notify tool, and how a background run ended: also shown in the
      // app (the OS shows its own notification). A run's link opens it.
      // A dashboard alert's link opens its dashboard.
      const run = /^flowrun:(.+)$/.exec(e.link || "")?.[1],
        dash = /^dashboard:(.+)$/.exec(e.link || "")?.[1];
      toast(
        (e.title || e.summary) + (e.message ? ": " + e.message : ""),
        /failed$/.test(e.title || "") || /^Critical/.test(e.title || "") ? "error" : "info",
        run
          ? {
              label: "Open the run",
              run: () => import("./views/flowrun/model.jsx").then((m) => m.showFlowRun(run)),
            }
          : dash
            ? {
                label: "Open the dashboard",
                run: () => import("./views/Dashboards.jsx").then((m) => m.showDashboard(dash)),
              }
            : null,
      );
      break;
    }
    case "trigger.queued": // a run waits for its turn (or was cancelled): Run flows shows it
      if (S.frun)
        backend
          .TriggerQueue()
          .then((q) => {
            S.frun.queue = q || [];
            update();
          })
          .catch(() => {});
      break;
    case "trigger.fired": // a trigger started a run: Run flows and History list it
      if (S.frun)
        backend
          .FlowRuns(100)
          .then((runs) => {
            S.frun.runs = runs || [];
            return backend.FlowTriggers("");
          })
          .then((t) => {
            S.frun.triggers = t || [];
            return backend.TriggerQueue();
          })
          .then((q) => {
            S.frun.queue = q || [];
            update();
          })
          .catch(() => {});
      if (S.view === "history" && S.history)
        backend
          .AllRuns(500)
          .then((r) => {
            S.history.runs = r || [];
            update();
          })
          .catch(() => {});
      break;
    case "kb.condense": // condensing a knowledge base: progress, or done
      import("./views/KnowledgeCondense.jsx").then((m) => m.onCondenseEvent(e));
      break;
    case "kb.confluence": // preparing a knowledge base's pages for Confluence
      import("./views/KnowledgeConfluence.jsx").then((m) => m.onConfluenceEvent(e));
      break;
    case "design.progress": // the flow wizard's AI calls: what it is doing now
      if (e.wizard) {
        S.wizProgress = { id: e.wizard, phase: e.phase || "", msg: e.summary || "", at: Date.now() };
        update();
      }
      break;
    case "permission.request":
      if (!S.permAsks.some((r) => r.id === e.id))
        S.permAsks.push({
          id: e.id,
          tool: e.tool,
          input: e.input || {},
          target: e.target || "",
          conversation: !!e.conversation, // part of a conversation: "allow in this conversation"
          scope: e.scope || null, // the narrow "always allow" (a host, a command's start, a folder)
          step: e.step || "",
          run: e.run_id || "",
          at: Date.now(),
        });
      break;
    case "permission.resolved":
      S.permAsks = S.permAsks.filter((r) => r.id !== e.id);
      break;
    case "secret.resolved":
      S.secretAsks = S.secretAsks.filter((r) => r.id !== e.id);
      refreshSecrets();
      break;
    case "gen.model.text":
    case "gen.tool.call":
      if (S.tb?.gen) S.tb.gen.lines.push(e.summary);
      break;
  }
  update();
}

// Usage of one run, computed from its events exactly as the Go runner does.
export const usageOf = cached(usage);

function usage(evs = []) {
  const u = {
    in: 0,
    out: 0,
    cached: 0,
    calls: 0,
    premium: 0,
    usd: 0,
    tools: 0,
    toolErr: 0,
    files: [],
    ms: 0,
  };
  for (const e of evs) {
    switch (e.type) {
      case "model.request":
        u.in += e.input_tokens || 0;
        u.cached += e.cached_tokens || 0;
        u.calls++;
        break;
      case "model.response":
        u.out += e.output_tokens || 0;
        break;
      case "model.usage":
        u.usd += e.cost_usd || 0;
        u.premium += e.premium_requests || 0;
        if (e.source === "tool") u.calls += e.calls || 0; // AI a tool used itself
        if (e.input_tokens) {
          u.in += e.input_tokens;
          u.out += e.output_tokens || 0;
          u.cached += e.cached_tokens || 0;
        }
        break;
      case "tool.call":
        u.tools++;
        break;
      case "tool.result":
        if (!e.ok) u.toolErr++;
        break;
      case "fs.write":
      case "fs.edit":
      case "fs.delete": {
        const f = u.files.find((x) => x.path === e.path);
        const op = e.type === "fs.write" ? "created" : e.type === "fs.edit" ? "modified" : "deleted";
        if (f) {
          f.added += e.added || 0;
          f.removed += e.removed || 0;
          if (f.op !== "created") f.op = op;
        } else u.files.push({ path: e.path, op, added: e.added || 0, removed: e.removed || 0 });
        break;
      }
    }
    if (e.dt > u.ms) u.ms = e.dt;
  }
  return u;
}

export function stepUsage(st) {
  return usageOf(st?.lastRun ? S.events[st.lastRun] : []);
}
export function totals() {
  const t = { in: 0, out: 0, premium: 0, usd: 0, tools: 0, files: 0 };
  for (const st of S.wf?.steps || []) {
    const u = stepUsage(st);
    t.in += u.in;
    t.out += u.out;
    t.premium += u.premium;
    t.usd += u.usd;
    t.tools += u.tools;
    t.files += u.files.length;
  }
  return t;
}
export const isCopilot = () => S.setup.provider === "copilot";
// What this computer calls its keychain: Keychain (macOS), Credential Manager (Windows), keyring (Linux).
export const isWindows = () =>
  S.info?.os === "windows" || (!S.info?.os && /Win/.test(navigator.platform || ""));
export const kcName = () =>
  isWindows() ? "Credential Manager" : S.info?.os === "linux" ? "keyring" : "Keychain";
export const fmtK = (n) => (n >= 1000 ? (n / 1000).toFixed(n >= 10000 ? 0 : 1) + "k" : String(n));
export const fmtMs = (ms) => (ms < 1000 ? ms + " ms" : (ms / 1000).toFixed(1) + " s");
export const fmtCredits = (u) =>
  isCopilot() ? `${u.premium} premium req` : `$${u.usd.toFixed(u.usd < 1 ? 3 : 2)}`;

// Save text: native dialog in the desktop app, a download in the browser.
export async function saveText(name, text, type = "text/plain") {
  if (backend.kind === "desktop") {
    const p = await call(backend.SaveTextFile, name, text);
    if (p) toast("Saved " + p);
    return;
  }
  const a = document.createElement("a");
  a.href = URL.createObjectURL(new Blob([text], { type }));
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}

// openText asks for a text file to import and reads it: { name, text }, or
// null when cancelled. The desktop app uses its own file dialog
// (App.OpenTextFile), not a page file input: on Windows that one runs in
// WebView2 and could close the app; the browser preview uses an input.
export async function openText(title, accept = ".json") {
  if (backend.kind === "desktop") {
    const pattern = accept
      .split(",")
      .map((e) => "*" + e.trim())
      .join(";");
    return backend.OpenTextFile(title, accept ? pattern : "");
  }
  return new Promise((resolve) => {
    const input = document.createElement("input");
    input.type = "file";
    input.accept = accept;
    input.onchange = async () => {
      const f = input.files?.[0];
      resolve(f ? { name: f.name, text: await f.text() } : null);
    };
    input.oncancel = () => resolve(null);
    input.click();
  });
}

// Download the project (the Spec Kit project folder, with the skills, rules
// and diagrams it uses) as a zip.
export async function downloadProjectZip(withContext = true) {
  if (S.zipBusy) return;
  S.zipBusy = true;
  update();
  try {
    const r = await backend.ExportProjectZip(withContext);
    if (r?.path)
      toast(
        `Saved ${r.files} files (${r.bytes >= 1 << 20 ? (r.bytes / (1 << 20)).toFixed(1) + " MB" : Math.max(1, Math.round(r.bytes / 1024)) + " KB"}) to ${r.path}${r.skipped?.length ? ` · ${r.skipped.length} large file(s) left out` : ""}`,
      );
  } catch (e) {
    toast(errMsg(e), "error");
  }
  S.zipBusy = false;
  update();
}

// Select another Spec Kit project of the workspace ("" = the top folder):
// its workflow, progress and history become the current ones.
export async function switchProject(name) {
  try {
    const ws = await backend.SwitchSpecProject(name);
    S.ws = { ...S.ws, ...ws };
    S.wf = ws.workflow;
    S.sel = currentStep(ws.workflow);
    toast(`Now working on ${name ? name + "/" : "the top folder"}.`);
    update();
    loadStepEvents(S.sel);
    loadSpecAttention();
    loadHarness();
    loadSlices();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}
