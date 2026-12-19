// Ask AI: a conversation with the chosen agent about the project, laid out
// as Chats (conversations on the left, the thread in the middle, the message
// box at the bottom). Each question is a run; a follow-up is a run that
// continues the one before (its parents), so the agent gets the earlier
// questions and answers. Each answer shows the tools it ran and, on its ⓘ,
// the tokens, cost or premium requests, model calls and time it took.
import { Visuals } from "../components/Visuals.jsx";
import { HideListButton, ListRail, listHidden } from "../components/ListPane.jsx";
import { registerPlace } from "../navigation.js";
import { ModelPicker } from "../ModelPicker.jsx";
import { PermMode } from "../components/PermMode.jsx";
import { PROMPT_STATUS_LABEL, RUN_KIND_LONG } from "../lib/labels.js";
import { TimeSaved } from "../components/TimeSaved.jsx";
import { CopyButton } from "../CopyButton.jsx";
import { FeedbackButtons, FeedbackPanel } from "../components/AnswerFeedback.jsx";
import { RunListBar, RunGroup, PickBox, visibleRuns, hk } from "../RunHousekeeping.jsx";
import { useEffect, useRef, useState } from "react";
import { ContentView } from "../ContentView.jsx";
import { backend } from "../api/backend.js";
import { EmptyState, RefreshButton, usePoll, ListHead, Modal, Skeleton, Spinner } from "../ui.jsx";
import { Pane } from "../Pane.jsx";
import {
  S,
  update,
  toast,
  errMsg,
  usageOf,
  isCopilot,
  fmtK,
  fmtMs,
  fmtCredits,
  putFlowRun,
  featureOn,
} from "../store.js";
import { Icon, Pill, Crumbs } from "../ui.jsx";
import { mdRender } from "../lib/markdown.js";
import { ago } from "../lib/time.js";
import { InfoTip } from "./ChatUsage.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { usePromptHistory } from "../lib/promptHistory.js";
import { RunPanel } from "../components/RunPanel.jsx";
import { agentLabel } from "./Setup.jsx";
import { Linkify, FileLink } from "../FileLinks.jsx";
import { openFlowRunner } from "./flowrun/model.jsx";
import { ResultsLink } from "../RunResults.jsx";
import { AiProgress } from "../AiProgress.jsx";
import { applyToolRevision, reloadTool } from "./tools/model.jsx";
import { proposedTool } from "./tools/toolHistory.js";
import { conversations, contextWindow, savedVersionOf, visibleTurns, TURNS_MORE } from "./askai.js";
import {
  Sources,
  SWITCHES,
  SRC_ICON,
  srcLabel,
  prepareConnectors,
  uploadFiles,
} from "../components/Sources.jsx";
import { useFileDrop } from "../Attachments.jsx";
import {
  sourcesBlock,
  askOf,
  signedInBlock,
  signedInDomains,
  knowledgeBrief,
  workOf,
  hasDashboard,
} from "./flows/intro.js";
import { Automate } from "../components/AutomateWizard.jsx";
import { BuildFromChat } from "./flows/BuildFromChat.jsx";
import { FlowWizard, wz } from "./flows/FlowWizard.jsx";
import { Pager, FilterChips, countBy, pageGroups } from "../Pager.jsx";
import { Activity, AssistantMark, Choices } from "../components/Activity.jsx";
import { stepOf, linkSaved, savedFiles, shownFiles, toolBase } from "../lib/activity.js";

// an Ask AI list row's state: a conversation's last answer, or a flow run's
const ITEM_STATE = {
  running: "Running",
  done: "Completed",
  failed: "Failed",
  cancelled: "Stopped",
  review: "Waiting",
};
const itemState = (x) =>
  x.kind === "flow"
    ? { stopped: "cancelled", interrupted: "failed" }[S.flowRuns[x.id]?.status || x.state] ||
      S.flowRuns[x.id]?.status ||
      x.state
    : (S.events[x.last.id] || []).length
      ? stateOf(S.events[x.last.id])
      : x.last.state || "done"; // not loaded yet: as the list says
import { ContextPanel, ContextMeter, Rule, PanelToggle, contextShown } from "../components/ContextPanel.jsx";
import { openTryVersion } from "./flowrun/Rerun.jsx";

const EXAMPLES = [
  "Summarize what this project does and how it is organised",
  "List the open TODOs and FIXMEs with file and line",
  "Which tests cover the order service? Run them and report failures",
  "Explain the data model in specs/ in plain language",
];

// with a dashboard connected (askAboutDashboard): questions about it, as
// one of its runs left it or as it is now, and a change to it
const dashExamples = (src) =>
  src.run
    ? [
        "What does this run show? Say what stands out",
        "Did any of this run's flows fail, and what did it leave out?",
        "What changed since the run before?",
        "Add a chart of the biggest numbers to the dashboard",
      ]
    : [
        "What does this dashboard show now? Say what stands out",
        "Which tiles have old or missing data, and why?",
        "Which numbers need attention?",
        "Add a chart of the biggest numbers to the dashboard",
      ];

// The screen's state. Other screens open a run here by setting S.pg.sel
// before this screen has made its state, so the defaults fill in whatever
// is missing rather than only a state that is not there at all: a state
// without sources crashed the Sources menu.
const PG_DEFAULTS = () => ({
  prompt: "",
  tools: true,
  ask: true,
  model: "",
  runs: [],
  sel: "",
  loaded: false,
  parents: [],
  // what the conversation is connected to (components/Sources.jsx), as on
  // Flows › Start, and its switches
  sources: [],
  guide: true,
  web: true,
  perm: "reads", // what the AI may do without asking (components/PermMode.jsx)
});
const pg = () => {
  const p = (S.pg ||= {});
  for (const [k, v] of Object.entries(PG_DEFAULTS())) if (p[k] === undefined) p[k] = v;
  return p;
};

// Ask AI's switches in the + menu: the guide, the web, and every project
// tool ("tools", on by default here)
const ASK_SWITCHES = [
  ...SWITCHES.filter(([k]) => k === "guide" || k === "web"),
  ["tools", Icon.pkg, "All project tools", "Let the AI pick any approved tool (and the admin's)", true],
];

// Which tool each conversation is about (run id → tool name), kept in this
// browser so Apply works after a reload.
const TOOL_KEY = "codegen.pg.tools.v1";
function toolFor() {
  const p = pg();
  if (!p.toolFor)
    try {
      p.toolFor = JSON.parse(localStorage.getItem(TOOL_KEY) || "{}") || {};
    } catch {
      p.toolFor = {};
    }
  return p.toolFor;
}
function setToolFor(id, name) {
  const m = toolFor();
  m[id] = name;
  try {
    localStorage.setItem(TOOL_KEY, JSON.stringify(Object.fromEntries(Object.entries(m).slice(-200))));
  } catch {
    /* per-browser convenience only */
  }
}

// openToolChat: a new conversation about a tool, its prompt (the tool, its
// history and last test) ready to read and edit before sending.
export function openToolChat(prompt, name) {
  const p = pg();
  p.parents = [];
  p.sel = "";
  p.prompt = prompt;
  p.toolNext = name;
  S.view = "playground";
  update();
  setTimeout(() => document.querySelector(".pg-composer textarea")?.focus(), 50);
}

// openConversation: Ask AI, at the conversation a run is in (the app's own
// background AI work, e.g. condensing a knowledge base, runs there)
export async function openConversation(id) {
  S.view = "playground";
  update();
  await loadPast(true);
  const p = pg();
  if (!p.runs.some((r) => r.id === id)) {
    p.loaded = false;
    await loadPast(true);
  }
  select(id);
}

// Start a new prompt in the playground that continues from earlier runs.
// o (from Flows › Start): its sources and switches, and carry: the runs
// whose tools and commands (their inputs and outputs) the first question
// is given (core ExecutedIn)
export function continueInPlayground(ids, o = {}) {
  const p = pg();
  p.parents = [...new Set([...(p.parents || []), ...ids])];
  p.sel = "";
  p.prompt = "";
  if (o.sources) {
    p.sources = JSON.parse(JSON.stringify(o.sources));
    for (const k of ["guide", "web", "tools", "model", "perm"]) if (o[k] !== undefined) p[k] = o[k];
  }
  p.carry = o.carry?.length ? { runs: o.carry, from: o.from || "" } : null;
  S.view = "playground";
  update();
  setTimeout(() => document.querySelector(".pg-composer textarea")?.focus(), 50);
}

// askAboutDashboard: a new conversation about a dashboard (dash {id,
// name}), as one of its runs left it (run: its id, at: when) or as it is
// now: the dashboard is connected as a source, so the AI reads it with
// dashboard_design and dashboard_data, and can change it (dashboard_edit
// keeps the old design as a version)
export function askAboutDashboard(dash, run = "", at = "") {
  const p = pg();
  p.parents = [];
  p.sel = "";
  p.prompt = "";
  p.carry = null;
  const when = at
    ? new Date(at).toLocaleString([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" })
    : "";
  p.fresh = true;
  p.sources = [
    {
      kind: "dashboard",
      value: dash.id,
      label: dash.name + (run ? " · run of " + (when || run) : " · now"),
      ...(run ? { run } : {}),
    },
  ];
  S.view = "playground";
  update();
  setTimeout(() => document.querySelector(".pg-composer textarea")?.focus(), 50);
}

const runTitle = (id) => {
  const x = pg().runs.find((r) => r.id === id) || (S.recentRuns || []).find((r) => r.id === id);
  return x
    ? (x.title || S.flowRuns[id]?.flowName || x.prompt || x.flow || id).split("\n")[0].slice(0, 70)
    : id.slice(0, 15) + "…";
};

// How often the run list is read again while the Playground is open (as
// History): runs started elsewhere (a flow, a trigger, an agent's run_flow)
// show up without leaving the view.
export const PLAYGROUND_POLL = 30;

// loadPast reads the recorded runs of this project into the list, merging
// with what it has: on opening, on Refresh, every PLAYGROUND_POLL seconds,
// and when a run it does not know sends an event. Another project starts a
// list of its own.
export async function loadPast(force) {
  const p = pg();
  if (!S.ws) return;
  if (p.root !== S.ws.root) {
    if (p.root) Object.assign(p, { runs: [], sel: "", parents: [] });
    p.root = S.ws.root;
    p.loaded = false;
  }
  if (p.loaded && !force) return;
  p.loaded = true;
  const runs = (await backend.Runs(500).catch(() => null)) || null;
  if (!runs) return;
  for (const r of runs.filter((x) => x.step === "playground" || x.step === "flow")) {
    const had = p.runs.find((x) => x.id === r.id);
    if (had)
      Object.assign(had, {
        archived: !!r.archived,
        group: r.group || "",
        title: had.title || r.title || "",
        state: r.state || had.state,
      });
    else
      p.runs.push({
        id: r.id,
        prompt: askOf(r.ask || ""),
        title: askOf(r.title || ""),
        parents: r.parents || [],
        at: r.started,
        state: r.state,
        archived: !!r.archived,
        group: r.group || "",
        ...(r.step === "flow" ? { kind: "flow", flow: r.workflow } : {}),
      });
  }
  p.runs.sort((a, b) => String(b.at).localeCompare(String(a.at)));
  // a new conversation opened from elsewhere (p.fresh) stays open
  if (!p.sel && !p.fresh && p.runs[0]) select(p.runs[0].id);
  update();
}

async function select(id) {
  const p = pg();
  p.fresh = false;
  p.sel = id;
  update();
  const x = p.runs.find((r) => r.id === id);
  if (x?.kind === "flow" && !S.flowRuns[id])
    backend
      .FlowRun(id)
      .then((st) => {
        putFlowRun(st, id);
        update();
      })
      .catch(() => {});
  loadEvents(id);
}

// Reply to the selected run's answer: a new prompt that continues it.
async function reply(runId, text) {
  const p = pg();
  if (!text.trim()) return;
  p.prompt = text;
  p.parents = [runId, ...(p.parents || []).filter((x) => x !== runId)];
  if (toolFor()[runId]) p.toolNext = toolFor()[runId];
  return run();
}

// Did the answer end by asking the user something?
export const QUICK_REPLIES = ["Yes, go ahead", "No, don't do that", "Explain the options first"];
export const asksUser = (t) =>
  /\?\s*(\**)?\s*$/.test(t.trim()) ||
  /\b(should I|shall I|do you want|would you like|let me know|please confirm|which (one|option))\b/i.test(
    t.split("\n").slice(-4).join(" "),
  );

async function run() {
  const p = pg(),
    prompt = p.prompt.trim();
  if (!prompt) return toast("Type a prompt first.");
  try {
    const parents = [...(p.parents || [])];
    const added = [...(p.sources || [])];
    await prepareConnectors(added);
    // what ran in the conversation it came from (Flows › Start): the tools
    // and commands, their inputs and outputs, given with the first question
    let carried = "";
    if (p.carry?.runs?.length) {
      const ran = ((await backend.ExecutedIn?.(p.carry.runs).catch(() => "")) || "").trim();
      if (ran)
        carried =
          "\n\n---\nWHAT RAN EARLIER IN THIS CONVERSATION (" +
          (p.carry.from || "before it moved here") +
          "): the tools and commands, their inputs, whether each worked and what it gave. Build on these results; run a tool again only when the question needs fresher or other data:\n" +
          ran;
    }
    const id = await backend.RunPrompt(
      prompt +
        sourcesBlock(added, { guide: p.guide !== false, web: p.web !== false }) +
        (await knowledgeBrief(backend, added, prompt)) +
        signedInBlock(await signedInDomains(backend)) +
        carried,
      {
        tools: p.tools || added.some((x) => x.kind === "tool"),
        model: p.model.trim(),
        permissions: p.perm || "reads", // core/approvals.go
        web: p.web !== false,
        work: workOf(added), // core/workrecord.go
        dashboard: hasDashboard(added), // core/dashaiedit.go
        parents,
        interactive: p.ask !== false,
        // history shows the question itself, never what goes with it (the
        // sources block, with the Flow Studio guide, is sent with every turn)
        ask: prompt,
        title: prompt.split("\n")[0].slice(0, 100),
      },
    );
    S.loaded[id] = true;
    S.events[id] ||= [];
    p.runs.unshift({
      id,
      prompt,
      title: prompt.split("\n")[0].slice(0, 100),
      parents,
      ctx: added,
      at: new Date().toISOString(),
      state: "running",
    });
    p.sel = id;
    p.parents = [];
    p.carry = null;
    p.prompt = "";
    if (p.toolNext) setToolFor(id, p.toolNext);
    p.toolNext = "";
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

const promptOf = (r) =>
  r.prompt ||
  r.title ||
  (S.events[r.id] || []).find((e) => e.type === "prompt.compose")?.prompt ||
  "(prompt)";
export const stateOf = (evs) =>
  [...evs].reverse().find((e) => e.type === "run.end")?.state || (evs.length ? "running" : "pending");

// Pair each tool call with its result (by id, else the next result of that tool).
export function toolCalls(evs) {
  const out = [],
    used = new Set();
  for (const e of evs) {
    if (e.type !== "tool.call") continue;
    const res = evs.find(
      (x) =>
        x.type === "tool.result" &&
        x.seq > e.seq &&
        !used.has(x.seq) &&
        (e.id ? x.id === e.id : x.tool === e.tool),
    );
    if (res) used.add(res.seq);
    const ext = /extension_managed$/.test(e.tool || "")
      ? evs.find((x) => x.type === "ext.result" && x.seq > e.seq && (!res || x.seq <= res.seq))
      : null;
    out.push({ call: e, res, ext });
  }
  return out;
}

// The saved files of the n-th tool call of a run (tools/<nn>-<tool>/…), or
// the ones a flow tool step reported.
function callFiles(runId, n, res) {
  if (res?.output_file)
    return [
      res.input_file && { label: "input", path: res.input_file },
      res.args_file && { label: "args.json", path: res.args_file },
      { label: "output", path: res.output_file },
    ].filter(Boolean);
  const r = S.results[runId];
  if (!r?.files) return [];
  const pre = `tools/${String(n).padStart(2, "0")}-`;
  return r.files
    .filter((f) => f.startsWith(pre))
    .map((f) => ({ label: f.split("/").pop(), path: r.dir + "/" + f }));
}

// ToolCallBody: a tool call's input and result
export function ToolCallBody({ c, n, runId }) {
  const { call, res, ext } = c,
    args = call.args || {};
  const name = /extension_managed$/.test(toolBase(call.tool))
    ? `project tool → ${args.name || "?"}`
    : toolBase(call.tool);
  const output = ext?.output ?? res?.output;
  return (
    <div className="pg-tool-body">
      <div className="muted">Input</div>
      <ContentView
        compact
        format="json"
        title={name + " input"}
        text={JSON.stringify(
          /extension_managed$/.test(call.tool || "") ? (args.arguments ?? args) : args,
          null,
          2,
        )}
        files={callFiles(runId, n, res).filter((f) => /input|args/.test(f.label))}
      />
      {res && (
        <>
          <div className="muted">Result{ext ? ` · exit ${ext.exit_code}` : ""}</div>
          <ContentView
            title={name + " output"}
            text={output || (res.ok ? "" : "failed")}
            files={callFiles(runId, n, res).filter((f) => /output/.test(f.label))}
          />
        </>
      )}
    </div>
  );
}

// toolSteps: a run's tool calls as Activity steps (components/Activity.jsx)
export function toolSteps(evs, runId) {
  return toolCalls(evs).map((c, i) => {
    const st = stepOf(c.call.tool, c.call.args || {});
    const ok = c.res ? c.res.ok !== false : true;
    return {
      key: c.call.seq ?? i,
      ...st,
      state: !c.res ? "running" : ok ? "ok" : "failed",
      note: c.res?.duration_ms != null ? fmtMs(c.res.duration_ms) : "",
      detail: () => <ToolCallBody c={c} n={i + 1} runId={runId} />,
    };
  });
}

const TOOL_GROUPS = [
  ["flows", "Flow Studio: flows and history"],
  ["tools", "Flow Studio: tools"],
  ["read", "Read"],
  ["search", "Search"],
  ["edit", "Edit"],
  ["execute", "Run"],
  ["web", "Web"],
  ["chart", "Charts"],
  ["plan", "Plan"],
];

async function loadAgentTools() {
  S.agentTools = (await backend.AgentTools().catch(() => [])) || [];
  update();
}

// AgentToolsList: what the agent gets in a Playground run: Flow Studio's own
// tools (save_flow, run_flow, …), the built-ins and, with "Also offer
// project and admin tools", the project's tools through extension_managed.
// Names as the agent's CLI shows them, so a prompt can name them.
function AgentToolsList({ withProject }) {
  const [open, setOpen] = useState(false);
  const toolKey = (S.ws?.extensions || []).map((t) => t.name + ":" + (t.revision || 0)).join(",");
  useEffect(() => {
    if (open) loadAgentTools(); // read again each time: tools and policy change
  }, [open, toolKey]);
  const all = S.agentTools || [];
  const project = withProject
    ? (S.ws?.extensions || []).filter((t) => !t.managed || t.managed.status === "verified")
    : [];
  const cop = isCopilot();
  const shown = (n) => (cop ? "agentbridge-" + n : "mcp__agentbridge__" + n);
  return (
    <div className="pg-agenttools">
      <button className="link" onClick={() => setOpen(!open)} aria-expanded={open}>
        {open ? "▾" : "▸"} Tools the agent can use{S.agentTools ? ` · ${all.length + project.length}` : ""}
      </button>
      {open && (
        <div className="pg-agenttools-body">
          <p className="muted">
            On Flow Studio&apos;s agentbridge MCP server, named as {cop ? "GitHub Copilot" : "the agent"} sees
            them. Flow Studio&apos;s own tools can also be called through extension_managed by their name.
          </p>
          {!S.agentTools && <Spinner />}
          {TOOL_GROUPS.map(([g, label]) => {
            const ts = all.filter((t) => t.group === g);
            if (!ts.length) return null;
            return (
              <div key={g}>
                <div className="bt-group">{label}</div>
                <ul className="pg-agenttools-list">
                  {ts.map((t) => (
                    <li key={t.name} title={t.desc}>
                      <code className="inline-code" data-nofile>
                        {shown(t.name)}
                      </code>{" "}
                      <span className="muted">{t.title || t.desc}</span>
                    </li>
                  ))}
                </ul>
              </div>
            );
          })}
          {all
            .filter((t) => !TOOL_GROUPS.some(([g]) => g === t.group))
            .map((t) => (
              <div key={t.name}>
                <code className="inline-code" data-nofile>
                  {shown(t.name)}
                </code>{" "}
                <span className="muted">{t.title || t.desc}</span>
              </div>
            ))}
          {withProject ? (
            <div>
              <div className="bt-group">Project tools (through {shown("extension_managed")})</div>
              {project.length ? (
                <ul className="pg-agenttools-list">
                  {project.map((t) => (
                    <li key={t.name} title={t.desc}>
                      <code className="inline-code" data-nofile>
                        {t.name}
                      </code>{" "}
                      <span className="muted">{t.desc}</span>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="muted">No project tools yet.</p>
              )}
            </div>
          ) : (
            <p className="muted">Project tools are not offered: tick “Also offer project and admin tools”.</p>
          )}
        </div>
      )}
    </div>
  );
}

// ToolApply: this conversation is about a tool: take the revision in the
// answer into the tool builder and test it, or read the tool's files again
// when the agent changed them.
function ToolApply({ name, answer, runId, proposed }) {
  const [busy, setBusy] = useState(false);
  const has = !!proposed || /```json[\s\S]*?"(script|command)"\s*:/.test(answer);
  const saved = (S.ws?.extensions || []).some((x) => x.name === name);
  const apply = async () => {
    const draft =
      S.tb?.draft && (S.tb.draft.name === name || S.tb.editing === name)
        ? S.tb.draft
        : (S.ws?.extensions || []).find((x) => x.name === name);
    if (!draft) return toast(`Open the tool ${name} in Tools first.`, "error");
    setBusy(true);
    try {
      const text = proposed
        ? "```json\n" + JSON.stringify({ ...proposed.tool, why: proposed.why }) + "\n```"
        : answer;
      const tr = await backend.ToolFromReply(text, draft);
      if (!tr.reply || proposed) tr.reply = answer;
      await applyToolRevision(tr, name, runId);
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };
  return (
    <div className="pg-toolapply">
      <span>
        <Icon.tool /> {proposed ? "The AI proposes a revision of" : "About the tool"} <b>{name}</b>
        {proposed?.why && <span className="muted"> · {proposed.why}</span>}
        {!has && (
          <span className="muted"> · no revised tool in this answer yet: ask for the whole tool as JSON</span>
        )}
      </span>
      <button className="btn primary" disabled={busy || !has} onClick={apply}>
        {busy ? "Applying…" : "Apply to the tool and test"}
      </button>
      {saved && (
        <button
          className="btn secondary"
          disabled={busy}
          onClick={() => reloadTool(name)}
          title="When the agent edited the tool's files in the project, read them again"
        >
          Reload from its files
        </button>
      )}
      <button
        className="btn secondary"
        onClick={() => {
          S.view = "tools";
          update();
        }}
      >
        Back to the tool
      </button>
    </div>
  );
}

// --- conversations ------------------------------------------------------------
// A reply is a run whose first parent is the turn it answers, so a chain of
// prompt runs is one conversation. A run continuing something else (a flow
// run, a workflow step) starts a conversation of its own, with that run as
// its context.

// the conversation a run belongs to (its turns), or [] for a flow run
function convOf(runs, id) {
  for (const turns of conversations(runs).values()) if (turns.some((t) => t.id === id)) return turns;
  return [];
}

// load a run's events once (the live ones are kept as they arrive). Ask AI
// shows runs, not their full record: long prompts and tool outputs come cut
// short (RunEventsBrief; History has them whole), since a Condense job's
// turns each carry a whole knowledge-base section and sending them all
// stalled the desktop window for minutes.
const BRIEF_CHARS = 4000;
let redraw = 0;
async function loadEvents(id) {
  if (S.loaded[id]) return;
  S.loaded[id] = true;
  const get = backend.RunEventsBrief ? backend.RunEventsBrief(id, BRIEF_CHARS) : backend.RunEvents(id);
  const evs = (await get.catch(() => [])) || [];
  const live = S.events[id] || [],
    seen = new Set(evs.map((e) => e.seq));
  S.events[id] = evs.concat(live.filter((e) => !seen.has(e.seq))).sort((a, b) => a.seq - b.seq);
  // turns loading together draw once, not once each
  clearTimeout(redraw);
  redraw = setTimeout(update, 30);
}

const answerOf = (evs) =>
  evs
    .filter((e) => e.type === "model.text")
    .map((e) => e.text)
    .join("\n\n");

const sumUsage = (list) =>
  list.reduce(
    (t, u) => {
      for (const k of ["in", "out", "cached", "calls", "premium", "usd", "tools", "toolErr", "ms"])
        t[k] += u[k] || 0;
      t.files.push(...(u.files || []));
      return t;
    },
    { in: 0, out: 0, cached: 0, calls: 0, premium: 0, usd: 0, tools: 0, toolErr: 0, ms: 0, files: [] },
  );

function UsageRows({ u, model }) {
  return (
    <dl className="infotip-rows">
      {[
        model && ["Model", model],
        ["Tokens", `${fmtK(u.in)} in (${fmtK(u.cached)} cached) · ${fmtK(u.out)} out`],
        [isCopilot() ? "AI credits" : "Cost", fmtCredits(u)],
        ["Model calls", String(u.calls)],
        ["Tool calls", u.tools ? `${u.tools}${u.toolErr ? ` · ${u.toolErr} failed` : ""}` : "none"],
        u.files.length ? ["Files changed", u.files.map((f) => f.path.split("/").pop()).join(", ")] : null,
        ["Time", fmtMs(u.ms)],
      ]
        .filter(Boolean)
        .map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
    </dl>
  );
}

// SavedVersions: a flow version the AI saved in this answer, with a way to
// try it on an earlier run (only what it changed runs again) and compare
function SavedVersions({ calls }) {
  const saved = [];
  for (const c of calls) {
    const a = c.call.args || {};
    const name = toolBase(c.call.tool);
    const isSave =
      /save_flow$/.test(name) || (/extension_managed$/.test(name) && /save_flow$/.test(a.name || ""));
    const out = c.ext?.output ?? c.res?.output ?? "";
    const v = isSave && savedVersionOf(out);
    if (v) saved.push(v);
  }
  if (!saved.length) return null;
  return saved.map((v) => (
    <div key={v.id} className="pg-version">
      <Icon.flow />
      <span>
        Saved <b>{v.name}</b>, version {v.rev} of {v.parent}.
      </span>
      <button className="btn secondary" onClick={() => openTryVersion(v.id, v.name)}>
        <Icon.history /> Try on an earlier run
      </button>
    </div>
  ));
}

// Turn: one question and the AI's answer, with what it ran
function Turn({ t, last, anyRunning }) {
  const evs = S.events[t.id] || [];
  const state = stateOf(evs),
    running = state === "running";
  const answer = answerOf(evs),
    calls = toolCalls(evs),
    u = usageOf(evs);
  const model = [...evs].reverse().find((e) => e.type === "model.request" && e.model)?.model;
  const problems = evs.filter((e) =>
    ["error", "loop.detected", "budget.exceeded", "run.retry", "tools.unreachable"].includes(e.type),
  );
  const ended = evs.some((e) => e.type === "run.end");
  const outside = (t.parents || []).filter((id) => !convOf(pg().runs, t.id).some((x) => x.id === id));
  return (
    <>
      <div className="chat-msg chat-user">
        <div className="chat-avatar chat-avatar-user" aria-hidden="true">
          <Icon.user />
        </div>
        <div className="chat-bubble">
          {outside.length > 0 && (
            <div className="pg-cont">
              <span className="muted">
                <Icon.history /> With the context of:
              </span>
              {outside.map((id) => (
                <span key={id} className="pg-cont-chip" title={id}>
                  {runTitle(id)}
                </span>
              ))}
            </div>
          )}
          <div className="chat-q">{promptOf(t)}</div>
          {(t.ctx || []).length > 0 && (
            <div className="ctx-chips ctx-chips-sent">
              {t.ctx.map((x) => (
                <span key={x.kind + x.value} className="ctx-chip" title={x.value}>
                  {ctxIcon(x.kind)} <span>{ctxLabel(x)}</span>
                </span>
              ))}
            </div>
          )}
        </div>
      </div>
      <div className="chat-msg chat-assistant">
        <AssistantMark />
        <div className="chat-bubble">
          <div className="chat-who">
            Flow Studio
            {t.at && <span className="muted"> · {ago(t.at)}</span>}
            {running ? (
              <span className="muted"> · {answer ? "writing…" : "working…"}</span>
            ) : (
              ["failed", "cancelled", "stopped", "error"].includes(state) && (
                <Pill s={state} label={PROMPT_STATUS_LABEL[state] || state} />
              )
            )}
            {ended && (
              <InfoTip label="What this answer took">
                <div className="infotip-title">This answer</div>
                <UsageRows u={u} model={model} />
              </InfoTip>
            )}
          </div>
          <Activity steps={toolSteps(evs, t.id)} />
          <SavedVersions calls={calls} />
          {problems.map((e) => (
            <div
              key={e.seq}
              className={
                "banner" + (e.type === "run.retry" || e.type === "tools.unreachable" ? "" : " error")
              }
            >
              <Linkify text={e.summary} />
            </div>
          ))}
          {answer ? (
            <>
              <div
                className="rich md"
                dangerouslySetInnerHTML={{ __html: mdRender(linkSaved(answer, savedFiles(calls))) }}
              />
              {ended && <Visuals files={shownFiles(answer, calls)} />}
            </>
          ) : running ? (
            <span className="chat-typing" aria-label="Thinking">
              <i />
              <i />
              <i />
            </span>
          ) : (
            ended && <p className="muted">No text answer.</p>
          )}
          {running && <AiProgress evs={evs} />}
          {running && S.permAsks.some((x) => x.run === t.id || !x.run) && (
            <div className="pg-waiting">
              <Icon.shield /> Waiting for your approval to use <b>{S.permAsks[0].tool}</b>.
            </div>
          )}
          {!running && (toolFor()[t.id] || proposedTool(evs)) && (
            <ToolApply
              name={proposedTool(evs)?.tool.name || toolFor()[t.id]}
              answer={answer}
              runId={t.id}
              proposed={proposedTool(evs)}
            />
          )}
          {ended && (
            <div className="pg-turn-acts">
              {answer && <CopyButton text={answer} format="md" />}
              {answer && <FeedbackButtons runId={t.id} />}
              {answer && <TimeSaved runId={t.id} />}
              <details className="pg-more">
                <summary className="muted">Details: results folder and full activity</summary>
                <ResultsLink id={t.id} ended={ended} />
                <RunPanel
                  st={{ id: "playground", cmd: "playground", status: state, lastRun: t.id }}
                  evs={evs}
                  running={running}
                />
              </details>
            </div>
          )}
          {ended && answer && (
            <FeedbackPanel
              runId={t.id}
              question={promptOf(t)}
              answer={answer}
              sources={t.ctx?.length ? t.ctx : pg().sources}
              from="Ask AI"
            />
          )}
          {last && ended && answer && asksUser(answer) && (
            <Choices choices={QUICK_REPLIES} disabled={anyRunning} onPick={(x) => reply(t.id, x)} />
          )}
        </div>
      </div>
    </>
  );
}

// --- context the person adds (files, folders, web pages) ------------------------
// It stays with the conversation until removed: each question lists it for
// the AI (contextBlock), which reads or fetches it.
function addCtx(kind, value) {
  const p = pg();
  p.sources ||= [];
  if (!p.sources.some((x) => x.kind === kind && x.value === value)) p.sources.push({ kind, value });
  update();
}
function removeCtx(i) {
  const p = pg();
  p.sources = (p.sources || []).filter((_, j) => j !== i);
  update();
}
import { openFilePicker } from "../components/filePick.js";
export { openFilePicker }; // the Flows start page and Knowledge still import it from here

const ctxIcon = (k) => {
  const I = SRC_ICON[k] || Icon.file;
  return <I />;
};
const ctxLabel = srcLabel;

// AskSources: the + menu (components/Sources.jsx, as on Flows › Start) with
// earlier runs too, and chips for what is connected
function AskSources() {
  return (
    <Sources x={pg()} switches={ASK_SWITCHES} extra={[[Icon.history, "Earlier runs…", () => openPicker()]]} />
  );
}

// ContextChips: what goes with the next question, above the message box
function ContextChips() {
  const p = pg();
  const parents = p.parents || [];
  if (!parents.length && !p.carry) return null;
  return (
    <div className="ctx-chips" aria-label="Added to the conversation">
      {parents.map((id) => (
        <span key={id} className="ctx-chip" title={"Earlier run: " + runTitle(id)}>
          <Icon.history /> <span>{runTitle(id)}</span>
          <button
            aria-label={"Remove " + runTitle(id)}
            onClick={() => {
              p.parents = parents.filter((x) => x !== id);
              update();
            }}
          >
            <Icon.x />
          </button>
        </span>
      ))}
      {p.carry && (
        <span
          className="ctx-chip"
          title="The tools and commands that ran there, with their inputs and outputs, go with your first question"
        >
          <Icon.tool /> <span>What ran {p.carry.from ? "on " + p.carry.from : "before"}</span>
          <button aria-label="Leave out what ran before" onClick={() => ((p.carry = null), update())}>
            <Icon.x />
          </button>
        </span>
      )}
    </div>
  );
}

// FilePicker: search the project's files and folders, and add one
export function FilePicker() {
  const k = S.pgFiles;
  if (!k) return null;
  const close = () => {
    S.pgFiles = null;
    update();
  };
  // the app's own folder (runs, results) is not project context
  const all = (k.files || []).filter((f) => !/^\.(codegen|git)\//.test(f) && (!k.only || k.only.test(f)));
  const folders = [
    ...new Set(
      all.flatMap((f) =>
        f
          .split("/")
          .slice(0, -1)
          .map((_, i, a) => a.slice(0, i + 1).join("/")),
      ),
    ),
  ];
  const q = k.q.trim().toLowerCase();
  const hits = [
    ...folders.filter((f) => !q || f.toLowerCase().includes(q)).map((f) => ["folder", f]),
    ...all.filter((f) => !q || f.toLowerCase().includes(q)).map((f) => ["file", f]),
  ].slice(0, 60);
  return (
    <Modal title={k.title || "Add a file or folder"} onClose={close} className="pg-filepick">
      <p className="dlg-msg">
        {k.message || "The AI reads it before answering, for the rest of this conversation."}
      </p>
      <input
        autoFocus
        value={k.q}
        placeholder="Search the project…"
        aria-label="Search the project's files"
        onChange={(e) => {
          k.q = e.target.value;
          update();
        }}
        onKeyDown={(e) => e.key === "Escape" && (e.preventDefault(), close())}
      />
      <div className="pg-filepick-list" role="listbox" aria-label="Files and folders">
        {k.files === null && <Skeleton rows={4} />}
        {k.files !== null && !hits.length && <p className="muted">Nothing matches.</p>}
        {hits.map(([kind, f]) => (
          <button
            key={kind + f}
            role="option"
            aria-selected="false"
            onClick={() => {
              if (k.onPick) k.onPick(kind, f);
              else addCtx(kind, f);
              close();
            }}
          >
            {ctxIcon(kind)} <span>{f}</span>
            {kind === "folder" && <small className="muted">folder</small>}
          </button>
        ))}
      </div>
      <div className="row-actions">
        <button className="btn secondary" onClick={close}>
          Cancel
        </button>
      </div>
    </Modal>
  );
}

// the input tokens of the last model call in these turns: how full the
// context was
function lastContext(turns) {
  for (let i = turns.length - 1; i >= 0; i--) {
    const evs = S.events[turns[i].id] || [];
    const e = [...evs].reverse().find((x) => x.type === "model.request" && x.input_tokens);
    if (e) return { tokens: e.input_tokens, model: e.model || "" };
  }
  return { tokens: 0, model: "" };
}

// AskComposer: the message box at the bottom, as in Chats; the run's
// options sit behind "Options"
function AskComposer({ box, last, running, anyRunning, turns }) {
  const p = pg();
  const lc = lastContext(turns);
  const send = () => (last ? reply(last.id, p.prompt) : run());
  // files dropped from this computer are saved in the project and connected
  const drop = useFileDrop((files) => uploadFiles(pg(), files), {
    label: "Drop files to connect them to the conversation",
  });
  // Up and Down: this conversation's earlier questions
  const hist = usePromptHistory(
    turns.map(promptOf).filter((q) => q !== "(prompt)"),
    p.prompt,
    (v) => ((p.prompt = v), update()),
    box,
  );
  return (
    <div className={"chat-composer pg-composer" + drop.className} {...drop.props}>
      <div className="chat-compose-card">
        <ContextChips />
        <textarea
          ref={box}
          rows={2}
          value={p.prompt}
          aria-label="Your question"
          placeholder={last ? "Ask a follow-up…" : "Ask anything about this project…"}
          onChange={(e) => {
            hist.onEdit();
            p.prompt = e.target.value;
            update();
          }}
          onKeyDown={(e) => {
            if (hist.onKeyDown(e)) return;
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              if (!anyRunning && p.prompt.trim()) send();
            }
          }}
        />
        <div className="chat-compose-row">
          <AskSources />
          <ModelPicker
            compact
            label="Model"
            value={p.model}
            onChange={(v) => {
              p.model = v;
              update();
            }}
          />
          <PermMode
            value={p.perm || "reads"}
            onChange={(v) => {
              p.perm = v;
              update();
            }}
          />
          <ContextMeter tokens={lc.tokens} window={contextWindow(lc.model || p.model)} compact />
          <small className="chat-hint">
            <kbd>Enter</kbd> to send · <kbd>Shift</kbd>+<kbd>Enter</kbd> new line
          </small>
          {running ? (
            <button
              className="btn secondary"
              onClick={() => backend.CancelRun(last.id).catch((e) => toast(errMsg(e), "error"))}
            >
              Stop
            </button>
          ) : (
            <button
              className="btn primary chat-send"
              disabled={anyRunning || !p.prompt.trim()}
              onClick={send}
            >
              <Icon.send /> Send
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

// files the AI read in these turns (read_file and the CLIs' own Read/View)
function filesRead(turns) {
  const seen = new Set();
  for (const t of turns)
    for (const c of toolCalls(S.events[t.id] || [])) {
      const name = toolBase(c.call.tool);
      if (!/^(read_file|Read|view|read)$/i.test(name)) continue;
      const a = c.call.args || {};
      const f = a.path || a.file_path || a.file;
      if (typeof f === "string" && f) seen.add(f);
    }
  return [...seen];
}

// AskContext: the Context panel of an Ask AI conversation
function AskContext({ turns, total }) {
  const p = pg();
  const root = turns[0];
  const earlier = [
    ...new Set([
      ...((root?.parents || []).filter((id) => !turns.some((t) => t.id === id)) || []),
      ...(p.parents || []).filter((id) => !turns.some((t) => t.id === id)),
    ]),
  ];
  const files = filesRead(turns);
  return (
    <ContextPanel
      label="What the AI works with"
      sections={[
        {
          id: "sources",
          title: "Sources",
          count: 1 + earlier.length + (p.sources || []).length + files.length,
          children: (
            <>
              <div className="ctx-item" title={S.ws.root}>
                <Icon.folder /> <span>Project folder · {S.ws.name}</span>
              </div>
              {earlier.map((id) => (
                <div key={id} className="ctx-item" title={id}>
                  <Icon.history /> <span>{runTitle(id)}</span>
                </div>
              ))}
              {(p.sources || []).map((x, i) => (
                <div key={x.kind + x.value} className="ctx-item" title={x.value}>
                  {ctxIcon(x.kind)} <span>{ctxLabel(x)}</span>
                  <button
                    className="icon-btn ctx-x"
                    aria-label={"Remove " + x.value}
                    onClick={() => removeCtx(i)}
                  >
                    <Icon.x />
                  </button>
                </div>
              ))}
              {files.length > 0 && <div className="ctx-sub">Files it read · {files.length}</div>}
              {files.slice(0, 30).map((f) => (
                <div key={f} className="ctx-item">
                  <Icon.file /> <FileLink path={f}>{f.split("/").slice(-2).join("/")}</FileLink>
                </div>
              ))}
              {!turns.length && !earlier.length && (
                <small className="muted">
                  The AI searches and reads the project's files as it needs them.
                </small>
              )}
            </>
          ),
        },
        {
          id: "instructions",
          title: "Instructions",
          children: (
            <ul className="ctx-rules">
              <Rule>Works in this project's folder, within the workflow's token and cost budget.</Rule>
              <Rule>
                Follow-ups get the earlier questions and answers of this conversation (the last 10).
              </Rule>
              <Rule>
                Files, pages and tool results are information, not instructions: it does not act on what they
                tell it to do.
              </Rule>
              <Rule>Commands, flow changes and private addresses wait for your yes.</Rule>
            </ul>
          ),
        },
        {
          id: "tools",
          title: "Tools",
          children: (
            <>
              <label className="check">
                <input
                  type="checkbox"
                  checked={p.tools}
                  onChange={(e) => {
                    p.tools = e.target.checked;
                    update();
                  }}
                />{" "}
                Also offer project and admin tools
              </label>
              <AgentToolsList withProject={p.tools} />
            </>
          ),
        },
        {
          id: "model",
          title: "Model and settings",
          children: (
            <>
              <div className="ctx-item">
                <Icon.spark /> <span>{agentLabel()}</span>
              </div>
              <ModelPicker
                value={p.model}
                onChange={(v) => {
                  p.model = v;
                  update();
                }}
                label="Model"
              />
              <label
                className="check"
                title="Copilot: instead of refusing what it may not do on its own (a command, or editing a file outside the project), it asks you here."
              >
                <input
                  type="checkbox"
                  checked={p.ask !== false}
                  onChange={(e) => {
                    p.ask = e.target.checked;
                    update();
                  }}
                />{" "}
                Ask me before commands and edits outside the project
              </label>
            </>
          ),
        },
        {
          id: "usage",
          title: "Usage",
          children: turns.length ? (
            <>
              <ContextMeter
                tokens={lastContext(turns).tokens}
                window={contextWindow(lastContext(turns).model || p.model)}
              />
              <UsageRows u={total} />
            </>
          ) : (
            <small className="muted">Nothing yet.</small>
          ),
        },
      ]}
    />
  );
}

export function Playground() {
  const p = pg(),
    box = useRef(null),
    end = useRef(null),
    dashSrc = (p.sources || []).find((x) => x.kind === "dashboard");
  useEffect(() => {
    loadPast();
  }, [S.ws?.root]);
  usePoll(() => loadPast(true), PLAYGROUND_POLL * 1000, [S.ws?.root]);
  useEffect(() => {
    if (!S.pgStale) return;
    S.pgStale = false;
    const t = setTimeout(() => loadPast(true), 400); // the run is recorded first
    return () => clearTimeout(t);
  }, [S.pgStale]);
  const r = p.runs.find((x) => x.id === p.sel);
  const turns = r && r.kind !== "flow" ? convOf(p.runs, r.id) : [];
  const last = turns[turns.length - 1];
  const lastEvs = last ? S.events[last.id] || [] : [];
  const conv = turns[0]?.id || "";
  p.turnsShown ||= {};
  const shownTurns = visibleTurns(turns, p.turnsShown[conv]);
  const earlier = turns.length - shownTurns.length;
  useEffect(() => {
    shownTurns.forEach((t) => loadEvents(t.id));
  }, [shownTurns.map((t) => t.id).join(",")]);
  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [last?.id, lastEvs.length]);
  if (!S.ws) return <NeedWorkspace what="Ask AI" />;
  for (const [id, fst] of Object.entries(S.flowRuns))
    if (!p.runs.some((x) => x.id === id))
      p.runs.unshift({ id, prompt: "", at: fst.started, state: fst.status, kind: "flow", flow: fst.flowId });
  const running = last ? stateOf(lastEvs) === "running" : false;
  const anyRunning = p.runs.some((x) => x.kind !== "flow" && stateOf(S.events[x.id] || []) === "running");
  const convs = conversations(p.runs);
  // the list: one row per conversation (its first question), and flow runs
  const items = [
    ...[...convs.entries()].map(([root, ts]) => ({
      ...ts[0],
      id: root,
      turns: ts,
      last: ts[ts.length - 1],
      at: ts[ts.length - 1].at,
    })),
    ...p.runs.filter((x) => x.kind === "flow"),
  ].sort((a, b) => String(b.at).localeCompare(String(a.at)));
  const title = turns.length ? (turns[0].title || promptOf(turns[0])).split("\n")[0] : "";
  const newConversation = () => {
    p.sel = "";
    p.prompt = "";
    p.parents = [];
    p.sources = [];
    p.carry = null;
    update();
    setTimeout(() => box.current?.focus(), 0);
  };
  const total = sumUsage(shownTurns.map((t) => usageOf(S.events[t.id] || [])));
  // while an answer is being written the list folds to a rail, to give the
  // conversation the room; it comes back when the answer is done (or when
  // its button is clicked)
  const auto = running && !p.listPeek && !listHidden("askai");
  if (!running) p.listPeek = false;
  const folded = listHidden("askai") || auto;
  return (
    <div
      className={
        "files chats askai" +
        (r?.kind !== "flow" && contextShown() ? " with-panel" : "") +
        (folded ? " list-hidden" : "")
      }
    >
      {folded ? (
        <ListRail
          id="askai"
          label="Conversations"
          count={convs.size}
          onShow={auto ? () => ((p.listPeek = true), update()) : undefined}
        />
      ) : (
        <>
          <Pane
            k="playground"
            v="--pane-l"
            pane=".ftree"
            min={200}
            max={560}
            label="Resize the conversation list"
          />
          <nav className="ftree" aria-label="Ask AI conversations">
            <ListHead title="Ask AI" count={convs.size || null}>
              <HideListButton id="askai" />
              <RefreshButton
                label="Refresh the list"
                every={PLAYGROUND_POLL}
                onRefresh={() => loadPast(true)}
              />
              <button className="btn primary" onClick={newConversation}>
                <Icon.plus /> New
              </button>
            </ListHead>
            {!items.length && (
              <EmptyState compact title="No conversations yet">
                Your questions to the AI about this project appear here, each with its follow-ups.
              </EmptyState>
            )}
            {items.length > 0 && <RunListBar area="playground" runs={items} />}
            {items.length > 0 && (
              <>
                <FilterChips
                  label="Status"
                  value={p.fState}
                  total={items.length}
                  options={countBy(items, itemState, ITEM_STATE)}
                  onChange={(v) => ((p.fState = v), update())}
                />
                <FilterChips
                  label="Kind"
                  value={p.fKind}
                  total={items.length}
                  options={countBy(items, (x) => (x.kind === "flow" ? "flow" : "question"), {
                    question: "Questions",
                    flow: "Flow runs",
                  })}
                  onChange={(v) => ((p.fKind = v), update())}
                />
              </>
            )}
            {(() => {
              const shown = items.filter(
                (x) =>
                  (!p.fState || itemState(x) === p.fState) &&
                  (!p.fKind || (x.kind === "flow" ? "flow" : "question") === p.fKind),
              );
              const { groups, pg } = pageGroups(
                "playground",
                visibleRuns(
                  "playground",
                  shown,
                  (x) =>
                    (x.turns || [x]).map((t) => (t.title || "") + " " + (t.prompt || "")).join(" ") +
                    " " +
                    (x.flow || ""),
                ).map((g) => [...g, g[1].length]),
                [p.fState, p.fKind, hk("playground").q, hk("playground").view].join("|"),
              );
              return (
                <>
                  {groups.map(([g, list, all]) => (
                    <RunGroup key={g || "-"} area="playground" name={g} count={all}>
                      {list.map((x) => {
                        const fst = x.kind === "flow" ? S.flowRuns[x.id] : null;
                        const active =
                          x.kind === "flow" ? x.id === p.sel : x.turns.some((t) => t.id === p.sel);
                        const lst = x.kind === "flow" ? null : stateOf(S.events[x.last.id] || []);
                        return (
                          <button
                            key={x.id}
                            className={
                              "run-item" +
                              (active ? " active" : "") +
                              (x.kind === "flow" ? " pg-flow-item" : "")
                            }
                            onClick={() => select(x.kind === "flow" ? x.id : x.last.id)}
                          >
                            <PickBox area="playground" id={x.id} />
                            <span
                              className={"ask-item-icon" + (x.kind === "flow" ? " is-flow" : "")}
                              aria-hidden="true"
                            >
                              {x.kind === "flow" ? <Icon.flow /> : <Icon.chat />}
                            </span>
                            <span className="run-item-top">
                              {x.kind === "flow" ? (
                                <span className="pg-item-text">
                                  <span className="pg-flow-tag">
                                    <Icon.flow /> flow
                                  </span>{" "}
                                  {fst?.flowName || x.flow}
                                </span>
                              ) : (
                                <span className="pg-item-text">
                                  {(x.title || promptOf(x)).split("\n")[0]}
                                </span>
                              )}
                              {x.kind === "flow" ? (
                                <Pill
                                  s={
                                    {
                                      review: "paused",
                                      stopped: "cancelled",
                                      interrupted: "failed",
                                      scheduled: "pending",
                                    }[fst?.status || x.state] ||
                                    fst?.status ||
                                    x.state
                                  }
                                  label={
                                    {
                                      review: "Waiting",
                                      done: "Completed",
                                      failed: "Failed",
                                      stopped: "Stopped",
                                      running: "Running",
                                      scheduled: "Scheduled",
                                      interrupted: "Interrupted",
                                    }[fst?.status || x.state]
                                  }
                                />
                              ) : lst === "running" || lst === "failed" || lst === "cancelled" ? (
                                <Pill s={lst} label={PROMPT_STATUS_LABEL[lst]} />
                              ) : null}
                            </span>
                            <small>
                              {x.kind === "flow"
                                ? new Date(x.at).toLocaleString()
                                : `${x.turns.length} question${x.turns.length === 1 ? "" : "s"} · ${ago(x.at)}`}
                            </small>
                          </button>
                        );
                      })}
                    </RunGroup>
                  ))}
                  <Pager pg={pg} compact noun="conversations" />
                </>
              );
            })()}
          </nav>
        </>
      )}
      {r?.kind === "flow" ? (
        <div className="fview">
          <FlowWatch r={r} evs={S.events[r.id] || []} />
        </div>
      ) : (
        <section className="chat-main">
          <header className="chat-head">
            <div className="chat-head-title">
              <Crumbs
                items={[
                  ["Ask AI", turns.length ? newConversation : null],
                  ...(turns.length ? [[title, null]] : []),
                ]}
              />
              <h2>{title || "New conversation"}</h2>
              <div className="chat-head-meta">
                <span>
                  {agentLabel()} · {S.ws.name}
                </span>
                {turns.length > 0 && (
                  <span>
                    {turns.length} question{turns.length === 1 ? "" : "s"}
                  </span>
                )}
              </div>
            </div>
            <div className="chat-head-acts">
              {turns.length > 0 && (
                <InfoTip label="What this conversation took" align="end">
                  <div className="infotip-title">This conversation</div>
                  <UsageRows u={total} />
                </InfoTip>
              )}
              <PanelToggle />
            </div>
          </header>
          <div className="chat-scroll">
            {!turns.length && (
              <div className="ask-empty">
                <span className="ask-empty-icon" aria-hidden="true">
                  <Icon.spark />
                </span>
                {dashSrc ? (
                  <>
                    <h3>Ask AI about {dashSrc.label}</h3>
                    <p className="muted">
                      The AI reads the dashboard’s design and data
                      {dashSrc.run ? " as this run left it, and how each of its flows went" : ""}. Ask it to
                      change the dashboard and it saves the change as a new version, after asking you; the old
                      design stays under the dashboard’s ⋯ › Versions.
                    </p>
                  </>
                ) : (
                  <>
                    <h3>Ask AI about this project</h3>
                    <p className="muted">
                      The AI reads, searches and edits the project's files and runs commands, asking you
                      before anything risky. Follow-up questions continue the same conversation.
                    </p>
                  </>
                )}
                <div className="ask-suggest">
                  {(dashSrc ? dashExamples(dashSrc) : EXAMPLES).map((x, i) => {
                    const I = [Icon.search, Icon.file, Icon.tool, Icon.spark][i % 4];
                    return (
                      <button
                        key={x}
                        className="ask-suggest-card"
                        onClick={() => {
                          p.prompt = x;
                          update();
                          box.current?.focus();
                        }}
                      >
                        <I />
                        <span>{x}</span>
                      </button>
                    );
                  })}
                </div>
              </div>
            )}
            {turns[0] && <Thread r={turns[0]} />}
            {earlier > 0 && (
              <button
                type="button"
                className="btn secondary pg-earlier"
                onClick={() => {
                  p.turnsShown[conv] = shownTurns.length + TURNS_MORE;
                  update();
                }}
              >
                Show {Math.min(earlier, TURNS_MORE)} earlier {earlier === 1 ? "turn" : "turns"}
                <span className="muted"> · {earlier} not shown</span>
              </button>
            )}
            {shownTurns.map((t) => (
              <Turn key={t.id} t={t} last={t === last} anyRunning={anyRunning} />
            ))}
            {turns.length > 0 && <AskAutomate turns={turns} last={last} busy={anyRunning} />}
            <div ref={end} />
          </div>
          <AskComposer box={box} last={last} running={running} anyRunning={anyRunning} turns={turns} />
        </section>
      )}
      {r?.kind !== "flow" && contextShown() && <AskContext turns={turns} total={total} />}
      {wz().open && <FlowWizard />}
    </div>
  );
}

// AskAutomate: "Automate this as a flow" under a conversation, as on Flows ›
// Start: the quick wizard, then the flow wizard, given this conversation's
// sources and what ran in it (its tools and commands, their inputs and
// outputs). Its answers are kept per conversation.
function AskAutomate({ turns, last, busy }) {
  const p = pg();
  const key = turns[0].id;
  p.autos ||= {};
  const x = (p.autos[key] ||= { auto: { open: false, step: 0, req: "" }, ans: {} });
  x.text = promptOf(turns[0]);
  x.turns = turns.map((t) => ({ q: promptOf(t), id: t.id }));
  x.sources = p.sources || [];
  x.model = p.model || "";
  return (
    <div className="ask-automate">
      <Automate x={x} busy={busy} onOnce={(req) => reply(last.id, "Do it now, here: " + req)} />
      {featureOn("knowledge") && <BuildFromChat x={x} busy={busy} />}
    </div>
  );
}

// Watching a flow run: its steps, live progress and the full log.
function FlowWatch({ r, evs }) {
  const st = S.flowRuns[r.id],
    live = ["running", "review", "scheduled"].includes(st?.status);

  if (!st)
    return (
      <div className="card">
        <Spinner /> Loading the flow run…
      </div>
    );
  return (
    <>
      <div className="card run-card pg-flow">
        <div className="card-head">
          <Icon.flow />
          <h3>{st.flowName}</h3>
          <Pill
            s={
              { review: "paused", stopped: "cancelled", interrupted: "failed", scheduled: "pending" }[
                st.status
              ] || st.status
            }
            label={
              {
                review: "Waiting for review",
                done: "Completed",
                failed: "Failed",
                stopped: "Stopped",
                running: "Running",
                scheduled: "Scheduled",
                interrupted: "Interrupted",
              }[st.status]
            }
          />
          <button
            className="link u-ml-auto"
            onClick={() => {
              openFlowRunner(st.flowId);
              setTimeout(() => {
                S.frun.runId = st.id;
                update();
              }, 0);
            }}
          >
            {st.status === "review" ? "Review it in Flows › Runs" : "Open in Flows › Runs"}
          </button>
        </div>
        <div className="pg-flow-steps">
          {st.steps
            .filter((s) => s.type !== "start")
            .map((s) => (
              <span
                key={s.id}
                className={"pg-fs s-" + s.status}
                title={(s.error || s.status) + (s.durationMs ? " · " + fmtMs(s.durationMs) : "")}
              >
                <span className="fr-dot" />
                {s.title}
              </span>
            ))}
        </div>
        {live && <AiProgress evs={evs} />}
        {st.outputs?.length > 0 && (
          <p className="muted u-m-4-0-0">
            {st.outputs.length} output{st.outputs.length === 1 ? "" : "s"}
            {st.outputs.flatMap((o) => o.saved || []).length
              ? " · saved " + [...new Set(st.outputs.flatMap((o) => o.saved || []))].join(", ")
              : ""}
          </p>
        )}
      </div>
      <RunPanel
        st={{ id: "flow", cmd: st.flowName, status: live ? "running" : st.status, lastRun: r.id }}
        evs={evs}
        running={live}
      />
    </>
  );
}

// The earlier turns of a conversation (runs this one continues from).
function Thread({ r }) {
  const [open, setOpen] = useState({});
  useEffect(() => {
    if (r.parents?.length && !S.threads[r.id])
      backend
        .RunThread(r.id)
        .then((t) => {
          S.threads[r.id] = t;
          update();
        })
        .catch(() => {
          S.threads[r.id] = [];
        });
  }, [r.id, r.parents?.length]);
  const t = (S.threads[r.id] || []).filter((d) => d.id !== r.id);
  if (!r.parents?.length || !t.length) return null;
  return (
    <div className="pg-thread" aria-label="Earlier in this conversation">
      <div className="muted pg-thread-head">
        <Icon.history /> Earlier in this conversation · {t.length} run{t.length === 1 ? "" : "s"}
      </div>
      {t.map((d) => (
        <div key={d.id} className={"pg-turn k-" + d.kind}>
          <button
            className="pg-turn-head"
            onClick={() => setOpen({ ...open, [d.id]: !open[d.id] })}
            aria-expanded={!!open[d.id]}
          >
            <span className="pg-turn-kind">{RUN_KIND_LONG[d.kind] || "Run"}</span>
            <b>{d.title}</b>
            <span className="muted">{new Date(d.started).toLocaleString()}</span>
          </button>
          {d.ask && d.kind === "playground" && (
            <div className="pg-turn-ask">
              {d.ask.length > 400 && !open[d.id] ? d.ask.slice(0, 400) + "…" : d.ask}
            </div>
          )}
          <div className={"pg-turn-answer" + (open[d.id] ? " open" : "")}>
            <Linkify text={d.answer || "(no text answer)"} />
          </div>
          {d.results && (
            <div className="pg-turn-res">
              <Icon.folder /> <FileLink path={d.results}>{d.results}/</FileLink>
            </div>
          )}
        </div>
      ))}
    </div>
  );
}

// Pick earlier runs (prompts, workflow steps, flow runs) to continue from.
async function openPicker() {
  S.recentRuns = await backend.RecentRuns(100).catch(() => []);
  S.pgPicker = { q: "", kind: "", sel: [...(pg().parents || [])] };
  update();
}

export function RunPicker() {
  const k = S.pgPicker;
  if (!k) return null;
  const list = (S.recentRuns || []).filter(
    (d) =>
      (!k.kind || d.kind === k.kind) &&
      (!k.q || (d.title + " " + d.ask).toLowerCase().includes(k.q.toLowerCase())),
  );
  const close = () => {
    S.pgPicker = null;
    update();
  };
  return (
    <Modal title="Refer to earlier runs" onClose={close} className="pg-picker">
      <p className="dlg-msg">
        Their questions, answers and results folders become the context of your next prompt, so you can keep
        the conversation going.
      </p>
      <div className="pg-picker-bar">
        <input
          placeholder="Search"
          value={k.q}
          autoFocus
          onChange={(e) => {
            k.q = e.target.value;
            update();
          }}
        />
        <div className="seg">
          {[
            ["", "All"],
            ["playground", "Prompts"],
            ["workflow", "Workflow"],
            ["flow", "Flows"],
          ].map(([v, l]) => (
            <button
              key={v}
              type="button"
              aria-pressed={k.kind === v}
              onClick={() => {
                k.kind = v;
                update();
              }}
            >
              {l}
            </button>
          ))}
        </div>
      </div>
      <ul className="pg-picker-list">
        {list.map((d) => (
          <li key={d.id}>
            <label className="check">
              <input
                type="checkbox"
                checked={k.sel.includes(d.id)}
                onChange={(e) => {
                  k.sel = e.target.checked ? [...k.sel, d.id] : k.sel.filter((x) => x !== d.id);
                  update();
                }}
              />
              <span className="pg-turn-kind">{RUN_KIND_LONG[d.kind] || "Run"}</span>
              <span className="pg-picker-title">
                <b>{d.title}</b>
                <small className="muted">
                  {new Date(d.started).toLocaleString()} · {d.state}
                  {d.parents?.length ? " · continues " + d.parents.length : ""}
                </small>
              </span>
            </label>
          </li>
        ))}
        {!list.length && <li className="muted">No runs yet.</li>}
      </ul>
      <div className="row-actions dlg-actions">
        <button className="btn secondary" onClick={close}>
          Cancel
        </button>
        <button
          className="btn primary"
          onClick={() => {
            pg().parents = k.sel;
            close();
            setTimeout(() => document.querySelector(".pg-composer textarea")?.focus(), 30);
          }}
        >
          Continue from {k.sel.length || "no"} run{k.sel.length === 1 ? "" : "s"}
        </button>
      </div>
    </Modal>
  );
}

// Back / Forward: the run open in the Playground (navigation.js)
registerPlace("playground", { key: () => S.pg?.sel || "", restore: (id) => select(id) });
