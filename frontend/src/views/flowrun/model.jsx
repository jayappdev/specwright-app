// Run flows: the state of the screen (frs), opening and starting a flow, and
// the pieces the run views share. No view imports: the views import this.
import { dateDefault } from "../../lib/dates.js";
import { backend } from "../../api/backend.js";
import { S, update, toast, errMsg, putFlowRun } from "../../store.js";
import { Icon } from "../../ui.jsx";

export const frs = () =>
  (S.frun ||= {
    flows: null,
    flowId: "",
    flow: null,
    creds: [],
    keychain: false,
    runs: [],
    runId: "",
    inputs: {},
    files: {},
    opts: defaultOpts(),
    secretVals: {},
    showOpts: false,
    tab: "refine",
    decision: {},
  });
export const defaultOpts = () => ({
  review: "ai",
  repeat: 1,
  forEach: { input: "", split: "lines", filter: "", max: 100 },
  timeoutMinutes: 0,
  stepTimeoutSeconds: 0,
  startAt: "",
  skip: [],
  stopAfter: "",
  model: "",
});
export const LIVE = ["running", "review", "scheduled"];
export const pill = (s) =>
  ({
    review: "paused",
    scheduled: "pending",
    interrupted: "failed",
    stopped: "cancelled",
    skipped: "pending",
  })[s] || s;

// Open the runner on a flow (from the designer's Run button).
export function openFlowRunner(id) {
  const r = frs();
  r.flowId = id;
  r.runId = "";
  S.view = "flowrun";
  loadFlow(id);
  update();
}

// how often the list refreshes by itself (seconds)
export const FLOWRUN_POLL = 30;

export async function loadAll() {
  const r = frs();
  // Chatflows are listed too: their run is a chat's setup (Start chat)
  r.flows = (await backend.Flows().catch(() => [])) || [];
  // with a time filter (Flows › Runs › When), the runs of a longer period
  r.runs = await backend.FlowRuns(S.flowFilter?.runner?.when ? 500 : 100).catch(() => []);
  r.triggers = (await backend.FlowTriggers("").catch(() => [])) || [];
  r.queue = (await backend.TriggerQueue().catch(() => [])) || [];
  r.keychain = await backend.KeychainAvailable().catch(() => false);
  if (!r.flowId && r.flows.length) await loadFlow(r.flows[0].id);
  update();
}

export async function loadFlow(id) {
  const r = frs();
  try {
    r.flow = await backend.LoadFlow(id);
    r.flowId = id;
    r.inputs = {};
    r.files = {};
    for (const i of r.flow.inputs) {
      r.inputs[i.name] =
        i.type === "secret"
          ? ""
          : i.type === "date" || i.type === "datetime"
            ? dateDefault(i.type, i.default)
            : i.default || "";
      r.files[i.name] = (i.files || []).map((p) => ({
        path: p,
        name: p.split("/").pop(),
        kind: /\.pdf$/i.test(p) ? "pdf" : /\.(png|jpe?g|gif|webp)$/i.test(p) ? "image" : "text",
        size: 0,
      }));
    }
    r.creds = await backend.FlowCredentials(id).catch(() => []);
    r.cmds = (await backend.FlowCommands(id).catch(() => [])) || [];
    r.ai = await backend.FlowAIActions(id).catch(() => null);
    r.secretStatus = Object.fromEntries(
      ((await backend.FlowSecretStatus(id).catch(() => [])) || []).map((s) => [s.name, s]),
    );
    r.typeSecret = {};
    r.saveSecret = {};
    r.reveal = {};
  } catch (e) {
    toast(errMsg(e), "error");
  }
  update();
}

// showFlowRun opens Run flows on one run (used by the status bar).
// openRunnerWindow opens a flow in a Flow Studio window of its own (the
// desktop app starts a runner window; the browser preview a tab).
export async function openRunnerWindow(id) {
  if (backend.kind !== "desktop") {
    window.open(location.origin + location.pathname + "?runner=" + encodeURIComponent(id), "_blank");
    return;
  }
  try {
    await backend.OpenRunnerWindow(id);
    toast("Opening it in its own window…");
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

export function showFlowRun(id) {
  S.view = "flowrun";
  update();
  openRun(id);
}

export async function openRun(id) {
  const r = frs();
  r.runId = id;
  if (!S.flowRuns[id]) {
    try {
      S.flowRuns[id] = await backend.FlowRun(id);
    } catch (e) {
      toast(errMsg(e), "error");
    }
  }
  if (!S.loaded[id]) {
    S.loaded[id] = true;
    const evs = (await backend.RunEvents(id).catch(() => [])) || [];
    const seen = new Set((S.events[id] || []).map((e) => e.seq));
    S.events[id] = [...(S.events[id] || []), ...evs.filter((e) => !seen.has(e.seq))].sort(
      (a, b) => a.seq - b.seq,
    );
  }
  const st = S.flowRuns[id];
  if (st && st.flowId !== r.flowId) await loadFlow(st.flowId);
  update();
}

// isChatflow: the flow has a Chat step (Run flows starts a chat with it)
export const isChatflow = (f) => !!f?.nodes?.some((n) => n.type === "chat");

// start runs the flow; for a Chatflow it starts a chat (its setup as a run
// that hands over to a chat session), or with mode "setup-only" its setup
// alone. Mode "background" starts it and stays on the form: the run pauses
// only at steps marked for review, and a note says how it ended.
export async function start(mode) {
  const r = frs(),
    f = r.flow,
    o = r.opts;
  const inputs = { ...r.inputs },
    files = {};
  if (f.inputs.some((i) => (r.files[i.name] || []).some((a) => a.saving)))
    return toast("Wait until the attached files are saved.");
  // files go separately; the backend checks them and builds each input's value by its type
  for (const i of f.inputs) {
    const paths = (r.files[i.name] || []).filter((a) => a.path).map((a) => a.path);
    if (["file", "files", "clipboard", "multiline"].includes(i.type) && paths.length) files[i.name] = paths;
    if (["file", "files"].includes(i.type) && paths.length) inputs[i.name] = "";
  }
  const saveSecrets = f.inputs
    .filter((i) => i.type === "secret" && r.saveSecret?.[i.name] && inputs[i.name])
    .map((i) => i.name);
  const opts = {
    inputs,
    files,
    saveSecrets,
    review: o.review,
    repeat: +o.repeat || 1,
    timeoutMinutes: +o.timeoutMinutes || 0,
    stepTimeoutSeconds: +o.stepTimeoutSeconds || 0,
    skip: o.skip,
    stopAfter: o.stopAfter,
    model: o.model.trim(),
  };
  if (o.forEach.input)
    opts.forEach = {
      input: o.forEach.input,
      split: o.forEach.split,
      filter: o.forEach.filter,
      max: +o.forEach.max || 100,
    };
  if (o.startAt) opts.startAt = new Date(o.startAt).toISOString();
  if (mode === "background") opts.background = true;
  if (isChatflow(f)) {
    opts.chat = { role: mode === "setup-only" ? "setup-only" : "setup" };
    delete opts.startAt; // a chat starts now, once, with its whole setup
    delete opts.forEach;
    opts.repeat = 1;
    opts.skip = [];
    opts.stopAfter = "";
  }
  try {
    const st = await backend.RunFlow(f.id, opts);
    putFlowRun(st);
    S.loaded[st.id] = true;
    S.events[st.id] ||= [];
    if (mode === "background")
      toast(`${f.name} is running in the background. You get a note when it ends.`, "ok", {
        label: "Open the run",
        run: () => showFlowRun(st.id),
      });
    else r.runId = st.id;
    r.decision = {};
    if (saveSecrets.length) {
      for (const n of saveSecrets) {
        r.saveSecret[n] = false;
        r.typeSecret[n] = false;
        r.inputs[n] = "";
      }
      backend.FlowSecretStatus(f.id).then(
        (l) => {
          r.secretStatus = Object.fromEntries((l || []).map((x) => [x.name, x]));
          update();
        },
        () => {},
      );
    }
    r.runs = [{ id: st.id, workflow: f.id, state: st.status, started: st.started, usage: {} }, ...r.runs];
    update();
  } catch (e) {
    // refused for unapproved commands (they may have changed since the flow was loaded): show the list
    if (/not approved yet/.test(errMsg(e))) {
      r.cmds = (await backend.FlowCommands(f.id).catch(() => r.cmds)) || [];
      update();
      document.querySelector(".fr-cmds")?.scrollIntoView({ block: "center" });
    }
    toast(errMsg(e), "error");
  }
}

export async function approveCommands(steps) {
  const r = frs();
  try {
    r.cmds = (await backend.ApproveFlowCommands(r.flow.id, steps)) || [];
    update();
    toast(
      steps.length === 1
        ? "Command approved for this project."
        : `${steps.length} commands approved for this project.`,
    );
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// Commands: a flow's "Run a command" steps, and its steps that send data out
// of the computer (an HTTP POST, a Slack message), must be approved for the
// project before it runs
export function Commands() {
  const r = frs(),
    cmds = r.cmds || [],
    todo = cmds.filter((c) => !c.approved),
    sends = cmds.some((c) => c.kind === "sends"),
    shell = cmds.some((c) => c.kind !== "sends");
  if (!cmds.length) return null;
  return (
    <div
      className={"card fr-cmds" + (todo.length ? " needs" : "")}
      role="region"
      aria-label="Commands this flow runs"
    >
      <div className="card-head">
        <Icon.warn />
        <h3>
          {sends && !shell
            ? "What this flow sends out"
            : sends
              ? "Commands and what this flow sends out"
              : "Commands this flow runs"}
        </h3>
        {todo.length ? (
          <span className="badge badge-warn">{todo.length} not approved</span>
        ) : (
          <span className="badge badge-ok">approved</span>
        )}
      </div>
      <p className="wf-desc">
        {shell && "Some steps run shell commands in the project folder. "}
        {sends &&
          "Some steps send data out of this computer (an HTTP request that changes things, a message to Slack, Teams or a webhook). "}
        Flows can come from files, pasted steps or the AI, so each must be approved for this project before
        the flow runs; a changed step needs a new approval.
      </p>
      <ul className="fr-cmd-list">
        {cmds.map((c) => (
          <li key={c.step}>
            <b>{c.title}</b>
            <code className="fr-cmd">
              {c.kind === "sends" ? "↗ " : "$ "}
              {c.command}
            </code>
            {c.approved ? (
              <span className="badge badge-ok">approved</span>
            ) : (
              <button className="btn secondary" onClick={() => approveCommands([c.step])}>
                Approve
              </button>
            )}
          </li>
        ))}
      </ul>
      {todo.length > 1 && (
        <div className="row-actions">
          <button className="btn secondary" onClick={() => approveCommands(todo.map((c) => c.step))}>
            Approve all {todo.length}
          </button>
        </div>
      )}
    </div>
  );
}

// what a flow's AI steps may do without asking (each kind otherwise waits
// for a person's yes, which a scheduled run cannot get)
export const AI_KINDS = [
  [
    "commands",
    "Run shell commands and commit",
    "run_command in the project folder; git commits and branches",
  ],
  ["flows", "Change or run flows and tools", "save, run or schedule a flow; propose a tool"],
  [
    "send",
    "Send data out",
    "HTTP calls that change things; Slack, Teams or webhook messages; git pushes and pull requests",
  ],
  [
    "network",
    "Open local and intranet addresses",
    "this computer, and private networks such as Confluence or internal APIs",
  ],
];

export function AIActions() {
  const r = frs(),
    ai = r.ai;
  if (!ai?.hasAI) return null;
  const allowed = ai.allowed || [];
  const toggle = async (k, on) => {
    const next = on ? [...allowed, k] : allowed.filter((x) => x !== k);
    try {
      r.ai = await backend.SetFlowAIActions(r.flow.id, next);
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  // folded to one line unless opened (remembered): the run's button stays in view
  const open = !!S.layout["fr:ai:open"];
  const names = (on) =>
    AI_KINDS.filter(([k]) => allowed.includes(k) === on)
      .map(([, label]) => label.toLowerCase())
      .join(", ");
  return (
    <div
      className={"card fr-ai-actions" + (open ? "" : " folded")}
      role="region"
      aria-label="What the AI may do without asking"
    >
      <button
        className="card-head fr-ai-toggle"
        aria-expanded={open}
        onClick={() => {
          if (open) delete S.layout["fr:ai:open"];
          else S.layout["fr:ai:open"] = 1;
          update();
        }}
      >
        <Icon.shield />
        <h3>What the AI may do without asking</h3>
        {allowed.length ? (
          <span className="badge badge-warn">{allowed.length} allowed</span>
        ) : (
          <span className="badge">asks first</span>
        )}
        {!open && (
          <span className="muted fr-ai-sum">
            {allowed.length ? `Unasked: ${names(true)}` : "Asks before every one of them"}
            {allowed.length && allowed.length < AI_KINDS.length ? ` · asks first: ${names(false)}` : ""}
          </span>
        )}
        <span className="fr-ai-caret" aria-hidden="true">
          {open ? "▾" : "▸"}
        </span>
      </button>
      {open && (
        <div className="fr-ai-body">
          <p className="wf-desc">
            This flow's AI steps ask you before these actions. A scheduled or triggered run has nobody to
            answer, so the step waits 10 minutes and then fails. Tick what this flow's AI may do unasked; it
            applies to this flow in this project only, and other flows still ask.
          </p>
          <ul className="fr-ai-list">
            {AI_KINDS.map(([k, label, hint]) => (
              <li key={k}>
                <label className="check">
                  <input
                    type="checkbox"
                    checked={allowed.includes(k)}
                    onChange={(e) => toggle(k, e.target.checked)}
                  />
                  <span>
                    <b>{label}</b> <span className="muted">· {hint}</span>
                  </span>
                </label>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

export async function decide(action, extra = {}) {
  const r = frs();
  try {
    await backend.DecideFlow(r.runId, { action, ...extra });
    r.decision = {};
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}
