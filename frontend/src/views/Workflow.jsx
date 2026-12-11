import { useEffect } from "react";
import { backend } from "../backend.js";
import { Pane } from "../Pane.jsx";
import { ModelPicker } from "../ModelPicker.jsx";
import { ProjectPicker } from "../ProjectPicker.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { LinkifyExisting } from "../FileLinks.jsx";
import {
  S,
  update,
  toast,
  errMsg,
  saveWorkflow,
  currentStep,
  wfComplete,
  totals,
  isCopilot,
  fmtK,
  loadStepEvents,
  downloadProjectZip,
  approverName,
  loadHarness,
} from "../store.js";
import { stepIndex } from "./stepIndex.js";
import { Icon } from "../ui.jsx";
import { FileDrop, saveDropped } from "../Attachments.jsx";
import { StepQueue } from "./StepQueue.jsx";
import { OpenQuestionsCard, openCount } from "./OpenQuestions.jsx";
import { BuildCheckCard, NEEDS_BUILD } from "./BuildCheck.jsx";
import { loadChangeReport } from "./ChangeReport.jsx";
import { loadCodeMap } from "./CodeMap.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { agentLabel } from "./Setup.jsx";
import { RunPanel } from "../components/RunPanel.jsx";
import { RunSettings } from "../components/RunSettings.jsx";
import { StepPeople, ApproveAs, GateEvidence, TrackLead } from "../components/Harness.jsx";

export const STATE_LABEL = {
  locked: "Locked",
  collecting: "Collecting inputs",
  ready: "Ready to run",
  running: "Running…",
  paused: "Awaiting approval",
  done: "Approved",
  failed: "Rejected",
  cancelled: "Cancelled",
  interrupted: "Interrupted",
};
const STATE_PILL = {
  locked: "pending",
  collecting: "pending",
  ready: "running",
  running: "running",
  paused: "paused",
  done: "done",
  failed: "failed",
  cancelled: "cancelled",
  interrupted: "interrupted",
};
const PHASES = [
  ["Govern", 0, 0],
  ["Define", 1, 2],
  ["Design", 3, 4],
  ["Build", 5, 5],
];

export function stepState(wf, k) {
  const raw = wf.steps[k].status;
  if (raw !== "pending") return raw;
  if (k > 0 && wf.steps[k - 1].status !== "done") return "locked";
  return wf.steps[k].input.trim() ? "ready" : "collecting";
}
const statePill = (st) => <span className={`pill pill-${STATE_PILL[st]}`}>{STATE_LABEL[st]}</span>;

// Moving to the next step: for a moment the whole picture shows (the full
// lifecycle and step list), the approved step's tick pops, the arrow draws
// in and "You are here" travels to the next step. Then it settles: the
// lifecycle folds to a one-line strip and the step list to a rail, to
// leave the screen to the step. Each can be kept open (S.layout).
const MOVE_MS = 2300,
  SETTLE_MS = 380;
const lastCur = {};
function trackMove(wf, cur) {
  const key = wf.id + ":" + trackOf(wf).id;
  const prev = lastCur[key];
  lastCur[key] = cur;
  if (prev === undefined || cur <= prev || S.wfMove?.key === key) return;
  const m = { key, from: prev, to: cur, phase: "move" };
  S.wfMove = m;
  setTimeout(() => {
    if (S.wfMove !== m) return;
    m.phase = "settle";
    update();
    setTimeout(() => S.wfMove === m && ((S.wfMove = null), update()), SETTLE_MS);
  }, MOVE_MS);
}
const moving = (wf) => (S.wfMove?.key === wf.id + ":" + trackOf(wf).id ? S.wfMove : null);

// the lifecycle as one line: each step a chip, the current one marked
function LifecycleStrip({ wf, cur, allDone }) {
  return (
    <ol className="lc-strip" aria-label="Steps">
      {wf.steps.map((s, k) => {
        const st = stepState(wf, k),
          here = k === cur && !allDone;
        return (
          <li key={s.id}>
            {k > 0 && (
              <span className="lc-strip-arrow" aria-hidden="true">
                ›
              </span>
            )}
            <button
              className={"lc-chip lc-chip-" + st + (here ? " here" : "") + (S.sel === k ? " sel" : "")}
              aria-current={here ? "step" : undefined}
              title={`${s.title}: ${STATE_LABEL[st]}`}
              onClick={() => {
                S.sel = k;
                update();
                loadStepEvents(k);
              }}
            >
              <span className="lc-chip-n">{st === "done" ? <Icon.check /> : k + 1}</span>
              {s.title}
            </button>
          </li>
        );
      })}
    </ol>
  );
}

function Lifecycle({ wf }) {
  const n = wf.steps.length,
    W = 132,
    G = 52,
    X0 = 14,
    Y = 72,
    H = 62,
    cur = currentStep(wf),
    allDone = wfComplete(wf),
    mv = moving(wf);
  const x = (k) => X0 + k * (W + G),
    total = x(n - 1) + W + X0;
  const tone = {
    done: "--ok",
    running: "--info",
    paused: "--warn",
    failed: "--error",
    cancelled: "--muted",
    interrupted: "--error",
    ready: "--focus",
    collecting: "--muted",
    locked: "--border",
  };
  const by = Y + H + 52,
    sx = x(Math.min(1, n - 1)) + 16,
    ex = x(n - 1) + W - 16;
  const marker = (id, v) => (
    <marker
      id={"lc-arrow-" + id}
      viewBox="0 0 10 10"
      refX="9"
      refY="5"
      markerWidth="7"
      markerHeight="7"
      orient="auto-start-reverse"
    >
      <path d="M0 0 L10 5 L0 10z" style={{ fill: `var(${v})` }} />
    </marker>
  );
  // keep the step being arrived at in view while the diagram scrolls
  useEffect(() => {
    if (!mv) return;
    const box = document.querySelector(".lc-scroll"),
      svg = box?.querySelector("svg");
    if (!box || !svg || box.scrollWidth <= box.clientWidth) return;
    const scale = svg.getBoundingClientRect().width / total;
    box.scrollTo({ left: Math.max(0, (x(mv.to) + W / 2) * scale - box.clientWidth / 2), behavior: "smooth" });
  }, [mv?.to]);
  const phases = n === 6 && trackOf(wf).id === "feature" ? PHASES : []; // the Spec workflow's phases only
  return (
    <svg
      className="lc-svg"
      viewBox={`0 0 ${total} ${by + 26}`}
      style={{ minWidth: Math.round(total * 0.78) }}
      role="group"
      aria-label="Spec workflow lifecycle"
    >
      <defs>
        {marker("ok", "--ok")}
        {marker("dim", "--faint")}
        {marker("warn", "--warn")}
      </defs>
      {phases.map(([name, a, b]) => {
        const x1 = x(a) - 6,
          x2 = x(b) + W + 6;
        return (
          <g key={name}>
            <path d={`M${x1} 26 V20 H${x2} V26`} style={{ fill: "none", stroke: "var(--border)" }} />
            <text x={(x1 + x2) / 2} y="14" textAnchor="middle" className="lc-phase">
              {name.toUpperCase()}
            </text>
          </g>
        );
      })}
      {wf.steps.slice(0, -1).map((s, k) => {
        const ax = x(k) + W,
          bx = x(k + 1),
          my = Y + H / 2,
          cx = (ax + bx) / 2,
          col = s.status === "done" ? "--ok" : s.status === "paused" ? "--warn" : "--faint";
        return (
          <g key={"c" + k}>
            <path
              className={mv && k === mv.to - 1 ? "lc-draw" : undefined}
              d={`M${ax} ${my} H${bx - 2}`}
              style={{ fill: "none", stroke: `var(${col})`, strokeWidth: 1.5 }}
              markerEnd={`url(#lc-arrow-${s.status === "done" ? "ok" : "dim"})`}
            />
            {s.gate && (
              <g>
                <title>Human approval gate</title>
                <rect
                  x={cx - 7}
                  y={my - 7}
                  width="14"
                  height="14"
                  transform={`rotate(45 ${cx} ${my})`}
                  style={{ fill: "var(--bg)", stroke: `var(${col})`, strokeWidth: 1.5 }}
                />
                {s.status === "done" && (
                  <path
                    d={`M${cx - 3.5} ${my} l2.5 2.5 l4.5 -5`}
                    style={{ fill: "none", stroke: "var(--ok)", strokeWidth: 1.6 }}
                  />
                )}
              </g>
            )}
          </g>
        );
      })}
      {wf.steps.map((s, k) => {
        const st = stepState(wf, k),
          col = tone[st],
          sel = S.sel === k,
          here = k === cur && !allDone,
          dim = st === "locked" || st === "collecting";
        const pick = () => {
          S.sel = k;
          update();
          loadStepEvents(k);
        };
        return (
          <g key={s.id}>
            <g
              className={
                "lc-node" +
                (mv && k >= mv.from && k < mv.to ? " lc-approved" : "") +
                (mv && k === mv.to ? " lc-arrive" : "")
              }
              role="button"
              tabIndex={0}
              aria-label={`${s.title}: ${STATE_LABEL[st]}${here ? ", current step" : ""}`}
              onClick={pick}
              onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && (e.preventDefault(), pick())}
            >
              <rect
                x={x(k)}
                y={Y}
                width={W}
                height={H}
                rx="8"
                style={{
                  fill: `var(${sel ? "--select-bg" : "--surface"})`,
                  stroke: `var(${here ? "--focus" : col})`,
                  strokeWidth: here ? 2.5 : 1.3,
                  strokeDasharray: st === "locked" ? "4 3" : undefined,
                }}
              />
              <circle cx={x(k) + 18} cy={Y + 21} r="9" style={{ fill: `var(${dim ? "--code-bg" : col})` }} />
              <text
                x={x(k) + 18}
                y={Y + 25}
                textAnchor="middle"
                className="lc-num"
                style={{ fill: `var(${dim ? "--muted" : "--bg"})` }}
              >
                {st === "done" ? "✓" : k + 1}
              </text>
              <text x={x(k) + 34} y={Y + 25} className="lc-title">
                {s.title}
              </text>
              <text
                x={x(k) + 12}
                y={Y + 47}
                className="lc-state"
                style={{ fill: `var(${st === "locked" ? "--faint" : col === "--border" ? "--muted" : col})` }}
              >
                {STATE_LABEL[st]}
              </text>
            </g>
            {here && (
              <g
                aria-hidden="true"
                className={mv ? "lc-here-move" : undefined}
                style={mv ? { "--lc-dx": `${x(mv.from) - x(k)}px` } : undefined}
              >
                <path d={`M${x(k) + W / 2 - 6} ${Y - 9} h12 l-6 7z`} style={{ fill: "var(--focus)" }} />
                <rect
                  x={x(k) + W / 2 - 40}
                  y={Y - 27}
                  width="80"
                  height="17"
                  rx="8.5"
                  style={{ fill: "var(--focus)" }}
                />
                <text x={x(k) + W / 2} y={Y - 15} textAnchor="middle" className="lc-here">
                  YOU ARE HERE
                </text>
              </g>
            )}
          </g>
        );
      })}
      {!allDone &&
        (() => {
          const a = x(cur) + W * 0.72,
            b = x(cur) + W * 0.28;
          return (
            <>
              <path
                d={`M${a} ${Y + H} C ${a} ${Y + H + 24}, ${b} ${Y + H + 24}, ${b} ${Y + H + 3}`}
                style={{ fill: "none", stroke: "var(--warn)", strokeWidth: 1.3, strokeDasharray: "3 3" }}
                markerEnd="url(#lc-arrow-warn)"
              />
              <text
                x={x(cur) + W / 2}
                y={Y + H + 34}
                textAnchor="middle"
                className="lc-note"
                style={{ fill: "var(--warn)" }}
              >
                request changes ↺ rerun
              </text>
            </>
          );
        })()}
      <path
        d={`M${ex} ${Y + H} V${by} H${sx} V${Y + H + 4}`}
        style={{
          fill: "none",
          stroke: `var(${allDone ? "--ok" : "--faint"})`,
          strokeWidth: 1.3,
          strokeDasharray: "5 4",
        }}
        markerEnd={`url(#lc-arrow-${allDone ? "ok" : "dim"})`}
      />
      <text x={(sx + ex) / 2} y={by + 16} textAnchor="middle" className="lc-note">
        {trackOf(wf).id === "feature"
          ? "next feature or iteration: back to Specify (constitution stays)"
          : trackOf(wf).slices
            ? "next slice: back to Next slice; next change: back to the start (the baseline stays)"
            : `next ${trackOf(wf).next}: back to the start (${trackOf(wf).folder === "bugs" ? "each bug keeps its own folder" : "the baseline stays"})`}
      </text>
    </svg>
  );
}

const OPTS = [
  ["rules", "Apply functionality rules", () => `${S.ws.profile.rules.length} rules from .codegen/rules`],
  [
    "global",
    "Use corporate skills",
    () =>
      S.ws.libraries
        .filter((l) => S.ws.profile.global.includes(l.id))
        .map((l) => l.name)
        .join(", ") || "none selected",
  ],
  [
    "project",
    "Use project skills",
    () =>
      S.ws.libraries
        .filter((l) => S.ws.profile.project.includes(l.id))
        .map((l) => l.name)
        .join(", ") || "none selected",
  ],
  [
    "diagrams",
    "Attach input diagrams",
    () => Object.keys(S.ws.profile.diagrams || {}).join(" + ") || "none attached",
  ],
  [
    "tools",
    "Allow tools and extensions",
    () =>
      (S.ws.extensions || [])
        .filter((t) => t.approved && t.status !== "in review" && t.status !== "needs approval")
        .map((t) => t.name)
        .join(", ") || "none approved",
  ],
];

async function decide(st, kind) {
  try {
    // the person deciding, and their comment, go into the record (core harness.go)
    const by = (S.wfApproveAs ?? approverName(st.id)) || "";
    const comment = kind === "changes" ? st.feedback || "" : S.wfComment || "";
    await backend.Decide(st.lastRun, kind, comment, by);
    S.wfComment = "";
    S.wfApproveAs = undefined;
    if (kind === "changes") {
      st.feedback = "";
      saveWorkflow();
    }
    if (kind === "approve" && S.sel < S.wf.steps.length - 1) S.sel++;
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function runStep(st) {
  try {
    await backend.SaveWorkflow(S.wf);
    const id = await backend.RunStep(st.id);
    st.lastRun = id;
    st.status = "running";
    S.loaded[id] = true;
    S.events[id] ||= [];
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

function goSetUpSpecKit() {
  S.view = "inputs";
  update();
  setTimeout(() => document.querySelector(".sk-card")?.scrollIntoView({ block: "start" }), 50);
}

// What the project's work is (core/tracks.go, workflow/tracks.go): a new
// feature (the Spec workflow), or a change to the existing project, which
// documents what exists first (its baseline) and then changes it.
//   next: what Start the next … starts; slices: done a slice at a time
export const TRACKS = [
  {
    id: "feature",
    when: "Build something that does not exist yet",
    example: "A loyalty points page for customers",
    steps: ["Constitution", "Specify", "Plan", "Tasks", "Implement", "Verify"],
    name: "New feature",
    hint: "Spec first: constitution, spec, plan, tasks, implement, verify (Spec Kit)",
    next: "iteration",
  },
  {
    id: "bugfix",
    when: "Something is broken or gives a wrong result",
    example: "Checkout fails with HTTP 500 at 100% off",
    steps: ["Reproduce", "Root cause", "Fix", "Verify"],
    name: "Fix a bug",
    hint: "A failing test first, then the root cause, the smallest fix, and a check that nothing else broke",
    next: "bug",
    folder: "bugs",
    intro:
      "Paste the report below: what happens, what should happen, how to make it happen, logs or a ticket link. A failing test comes first, then the cause, the smallest fix, and a check that nothing else broke.",
  },
  {
    id: "change",
    when: "It works; make it do something different",
    example: "Add a STUDENT15 discount code",
    steps: ["Discover", "Specify the change", "Plan", "Implement", "Verify"],
    name: "Change existing code",
    hint: "Document what exists, specify the change against it (add, change, remove, keep), plan, implement, verify",
    next: "change",
    folder: "changes",
    intro:
      "Discover documents the project as it is now in baseline/ (what it does as requirements, with their code and tests, and its conventions), once, then only what changed. The change is then specified against it: each requirement added, changed, removed, or kept, and Verify checks the kept ones still hold.",
  },
  {
    id: "refactor",
    when: "Same behaviour, cleaner code",
    example: "Split the 2,000-line OrderService",
    steps: ["Discover", "Pin behaviour", "Plan", "Refactor", "Verify"],
    name: "Refactor",
    hint: "Pin today's behaviour with tests, then restructure in small steps; behaviour stays the same",
    next: "change",
    folder: "changes",
    intro:
      "Discover documents the project as it is now (baseline/). Pin behaviour then writes tests that hold what the code does today, before anything changes; the refactoring goes in small steps, and Verify shows the behaviour is unchanged.",
  },
  {
    id: "modernize",
    when: "Same system, newer technology",
    example: "Java 8 to 21, Spring Boot 2 to 3",
    steps: ["Discover", "Inventory", "Pin behaviour", "Plan slices", "Slice by slice"],
    name: "Modernize",
    hint: "Upgrade a framework or language: inventory, pin behaviour, plan slices, then a slice at a time",
    next: "change",
    slices: true,
    folder: "changes",
    intro:
      "Discover documents the project as it is now (baseline/). The inventory lists what the upgrade touches; tests pin today's behaviour; the work is cut into slices, each shippable on its own, and done one at a time: after each slice is verified, Next slice takes the next.",
  },
  {
    id: "migrate",
    when: "Move to another database, cloud or API",
    example: "Oracle to PostgreSQL",
    steps: ["Discover", "Map", "Pin behaviour", "Plan slices", "Compare old and new"],
    name: "Migrate",
    hint: "Move to another database, cloud or API: map, pin behaviour, plan slices and cutover, compare old and new",
    next: "change",
    slices: true,
    folder: "changes",
    intro:
      "Discover documents the project as it is now (baseline/). The mapping covers both sides' data and contracts; tests pin today's behaviour; slices come with a cutover and rollback plan, and each slice is checked by running old and new on the same inputs.",
  },
];
export const trackOf = (wf) => {
  const t = (wf?.id || "").split("@")[0];
  return TRACKS.find((x) => x.id === t) || TRACKS[0];
};

export async function switchTrack(track) {
  try {
    const wf = await backend.SwitchTrack(track);
    S.wf = wf;
    S.sel = currentStep(wf);
    update();
    loadHarness();
    loadStepEvents(S.sel);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}
async function nextIteration(wf) {
  const t = trackOf(wf);
  const msg =
    t.next === "iteration"
      ? "Every step goes back to pending; inputs are kept."
      : `Every step goes back to pending, ready for the next ${t.next}. This ${t.next}'s folder (${t.folder}/…) stays as it is; the baseline is reused.`;
  if (await confirmDialog(msg, { title: `Start the next ${t.next}?`, ok: "Start" })) {
    await backend.ResetWorkflow().catch((e) => toast(errMsg(e), "error"));
  }
}

// Autopilot (core/autopilot.go): the steps that only read the code and
// write documents run without stopping, and each approved step starts the
// next; it still stops for approval at every step that changes code
function AutopilotSwitch({ wf }) {
  return (
    <label
      className="wf-autopilot"
      title="Discover, Root cause, Inventory and Map run without stopping, and the next step starts once one is approved. Every step that changes code or tests, and the last check, still waits for your approval."
    >
      <input
        type="checkbox"
        checked={!!wf.autopilot}
        onChange={async (e) => {
          try {
            S.wf = await backend.SetAutopilot(e.target.checked);
            update();
          } catch (err) {
            toast(errMsg(err), "error");
          }
        }}
      />
      Autopilot
    </label>
  );
}

// Discover's code map in short (the whole of it is on the Code map tab):
// how many units it indexed, and the links that lead nowhere
function CodeMapNote({ wf }) {
  const statuses = wf.steps.map((x) => x.status).join();
  useEffect(() => {
    loadCodeMap();
  }, [wf.id, statuses]);
  const m = S.codeMap?.map;
  if (!m?.exists) return null;
  const bad = m.problems.length;
  return (
    <div className={"banner wf-impact" + (bad ? " warn" : "")}>
      {bad ? <Icon.warn /> : <Icon.info />}
      <span>
        <b>Code map:</b> {m.modules.length} modules, {m.units.length} code units, {m.glossary.length} glossary
        terms.
        {bad > 0 && (
          <>
            {" "}
            <b>
              {bad} link{bad === 1 ? "" : "s"} lead nowhere
            </b>
            : fix them before the next step.
          </>
        )}
      </span>
      <button
        className="link"
        style={{ marginLeft: "auto" }}
        onClick={() => ((S.view = "codemap"), update())}
      >
        Open the code map
      </button>
    </div>
  );
}

// the first step that asks for input
export const firstAsk = (wf) => (wf.steps.find((x) => !x.input?.trim()) || wf.steps[0]).id;

// the impact map, in short, on the steps after the plan (the whole of it
// is on the Change report tab)
const IMPACT_STEPS = ["implement", "verify", "plan"];
function ImpactNote({ wf, st }) {
  const statuses = wf.steps.map((x) => x.status).join();
  useEffect(() => {
    loadChangeReport("");
  }, [wf.id, statuses]);
  const w = S.changeReport?.work;
  const im = w?.impact;
  if (!im || !IMPACT_STEPS.includes(st.id)) return null;
  const n = (k) => im.requirements?.filter((r) => r.kind === k).length || 0;
  return (
    <div className={"banner wf-impact" + (w.untested ? " warn" : "")}>
      {w.untested ? <Icon.warn /> : <Icon.info />}
      <span>
        <b>Impact:</b> {n("ADD")} added, {n("CHANGE")} changed, {n("REMOVE")} removed, {n("KEEP")} kept;{" "}
        {im.files?.length || 0} files.
        {w.untested > 0 && (
          <>
            {" "}
            <b>
              {w.untested} kept requirement{w.untested === 1 ? " has" : "s have"} no test
            </b>
            : write {w.untested === 1 ? "it" : "them"} first.
          </>
        )}
      </span>
      <button className="link" style={{ marginLeft: "auto" }} onClick={() => ((S.view = "report"), update())}>
        Open the impact map
      </button>
    </div>
  );
}

// what comes after the last step: the next slice (sliced tracks), or the
// next bug, change or iteration
function NextActions({ wf, link }) {
  const t = trackOf(wf);
  const cls = link ? "link" : "btn secondary";
  return (
    <>
      {t.slices && (
        <button
          className={link ? "link" : "btn primary"}
          style={link ? { marginLeft: "auto" } : undefined}
          title="When slices.md has slices left: the slice and its check go back to pending"
          onClick={() => backend.NextSlice().catch((e) => toast(errMsg(e), "error"))}
        >
          Next slice
        </button>
      )}
      <button
        className={cls}
        style={link && !t.slices ? { marginLeft: "auto" } : undefined}
        onClick={() => nextIteration(wf)}
      >
        {t.next === "iteration" ? "Start next iteration" : `Start the next ${t.next}`}
      </button>
    </>
  );
}

// the heading the step's input lists dropped files under
const FILES_HEAD = "Files (saved in the project; read them):";

export function Workflow() {
  if (!S.ws || !S.wf) return <NeedWorkspace what="the workflow" />;
  const wf = S.wf;
  if (!wf.steps?.length)
    return (
      <section className="view">
        <p className="muted">This workflow has no steps yet. Pick a kind of work above to start one.</p>
      </section>
    );
  const i = stepIndex(S.sel, wf.steps.length),
    st = wf.steps[i],
    state = stepState(wf, i),
    cur = stepIndex(currentStep(wf), wf.steps.length);
  const allDone = wfComplete(wf);
  trackMove(wf, cur);
  const mv = moving(wf);
  // the whole picture while moving to the next step; compact once settled
  const lcFull = !!mv || !!S.layout["wf:lc:full"];
  const rail = !mv && !S.layout["wf:steps:full"];
  const keep = (k) => {
    if (S.layout[k]) delete S.layout[k];
    else S.layout[k] = 1;
    update();
  };
  const editable = !["running", "paused"].includes(state);
  const evs = st.lastRun ? S.events[st.lastRun] || [] : [];
  // a run waiting at its gate (not one that ended: a tracked step waits
  // for its items after its runs, StepQueue.jsx)
  const gate =
    state === "paused" && !evs.some((e) => e.type === "run.end")
      ? [...evs].reverse().find((e) => e.type === "gate.wait")?.gate || "approval"
      : null;
  const blocking = S.harness?.steps?.find((x) => x.rule.step === st.id)?.blocking || [];
  const prov = S.setup.provider;
  const checks = [
    [
      i === 0 || wf.steps[i - 1].status === "done",
      i === 0 ? "No earlier step" : `${wf.steps[i - 1].title} approved`,
    ],
    [!!st.input.trim(), "Inputs collected"],
    [prov && prov !== "skipped", `Agent: ${agentLabel()}${S.setup.source ? " · " + S.setup.source : ""}`],
  ];
  // the backend refuses /speckit.* steps until Spec Kit is set up for the project (hub.go RunStep)
  const needsSpecKit = st.cmd.startsWith("/speckit") && !S.ws.speckit?.initialized;
  if (st.cmd.startsWith("/speckit")) checks.push([!needsSpecKit, "Spec Kit set up for this project"]);
  const canRun = checks.every((c) => c[0]) && editable;
  const t = totals();
  const opts = st.options;
  const edit = (k, v) => {
    st[k] = v;
    update();
    saveWorkflow();
  };
  return (
    <div className={"wf" + (rail ? " wf-rail" : "") + (mv ? " wf-moving wf-" + mv.phase : "")}>
      {!rail && (
        <Pane k="wf" v="--pane-l" pane=".wf-steps" min={200} max={420} label="Resize the step list" />
      )}
      <nav className="wf-steps" aria-label={wf.name + " steps"}>
        <div className="wf-steps-head">
          <h1>{wf.name}</h1>
          <button
            className="icon-btn wf-rail-btn"
            aria-pressed={!rail}
            title={rail ? "Show the step list in full, and keep it" : "Fold the step list to a narrow rail"}
            aria-label={rail ? "Show the step list in full" : "Fold the step list"}
            onClick={() => keep("wf:steps:full")}
          >
            {rail ? "»" : "«"}
          </button>
        </div>
        {wf.steps.map((s, k) => {
          const ks = stepState(wf, k);
          return (
            <button
              key={s.id}
              className={
                "wf-step" +
                (k === i ? " active" : "") +
                (mv && k === mv.to ? " wf-arrive" : "") +
                (mv && k >= mv.from && k < mv.to ? " wf-approved" : "")
              }
              title={rail ? `${k + 1}. ${s.title}: ${STATE_LABEL[ks]}` : undefined}
              aria-current={k === cur ? "step" : undefined}
              onClick={() => {
                S.sel = k;
                update();
                loadStepEvents(k);
              }}
            >
              <span className={"card-index" + (ks === "done" ? " done" : "")}>
                {ks === "done" ? <Icon.check /> : k + 1}
              </span>
              <span className="grow">
                {s.title}
                {s.optional && <span className="muted"> (optional)</span>}
                {k === cur && !allDone && (
                  <>
                    {" "}
                    <span className="badge badge-info">current</span>
                  </>
                )}
                <code>{s.cmd}</code>
              </span>
            </button>
          );
        })}
        <p className="wf-gate-note">
          After every gated step the run stops for your approval. It moves to the next step only when you
          approve.
        </p>
        <RunSettings wf={wf} />
      </nav>
      <div className="wf-pane">
        <div className={"card lc-card" + (lcFull ? "" : " is-collapsed")}>
          <div className="card-head">
            <h3>
              <button
                className="lc-toggle"
                aria-expanded={lcFull}
                aria-controls="lc-body"
                title={
                  lcFull
                    ? "Fold the lifecycle to one line"
                    : "Show the lifecycle diagram in full, and keep it"
                }
                onClick={() => keep("wf:lc:full")}
              >
                <span className="lc-caret" aria-hidden="true">
                  {lcFull ? "▾" : "▸"}
                </span>{" "}
                Lifecycle
              </button>
            </h3>
            {!lcFull && <LifecycleStrip wf={wf} cur={cur} allDone={allDone} />}
            {t.in > 0 && (
              <>
                <span className="badge">{fmtK(t.in + t.out)} tokens</span>
                <span className="badge">
                  {isCopilot() ? t.premium + " premium req" : "$" + t.usd.toFixed(3)}
                </span>
                <span className="badge">{t.tools} tool calls</span>
                <span className="badge">{t.files} files</span>
              </>
            )}
            <span className="muted lc-where" style={{ marginLeft: "auto" }}>
              Step {cur + 1} of {wf.steps.length} · {wf.steps[cur].title} · {STATE_LABEL[stepState(wf, cur)]}
            </span>
          </div>
          {lcFull && (
            <div id="lc-body" className="lc-body">
              <div className="lc-scroll">
                <Lifecycle wf={wf} />
              </div>
              <div className="lc-legend">
                <span>
                  <i style={{ borderColor: "var(--focus)" }} />
                  current
                </span>
                <span>
                  <i style={{ borderColor: "var(--ok)" }} />
                  approved
                </span>
                <span>
                  <i style={{ borderColor: "var(--warn)" }} />
                  awaiting approval
                </span>
                <span>
                  <i className="dash" />
                  locked
                </span>
                <span>
                  <b className="gate" />
                  approval gate
                </span>
                {allDone && <NextActions wf={wf} link />}
              </div>
            </div>
          )}
          {!lcFull && allDone && (
            <div className="row-actions">
              <NextActions wf={wf} />
            </div>
          )}
        </div>

        <header className="view-head">
          <h1>
            {i + 1} · {st.title}{" "}
            <span className="muted" style={{ fontWeight: 400, fontSize: ".7em" }}>
              <code>{st.cmd}</code>
            </span>
          </h1>
          {statePill(state)}
          {trackOf(wf).id !== "feature" && <AutopilotSwitch wf={wf} />}
          {(S.ws.projects || []).length > 0 && (
            <span className="wf-project" title="Each project has its own workflow progress">
              <ProjectPicker
                value={S.ws.speckit?.project || ""}
                disabled={state === "running" || state === "paused"}
                onNew={() => {
                  S.sk = { ...(S.sk || {}), newMode: true, name: "", result: null };
                  S.view = "inputs";
                  update();
                  setTimeout(
                    () => document.querySelector(".sk-card")?.scrollIntoView({ block: "start" }),
                    50,
                  );
                }}
              />
            </span>
          )}
          <span className="wf-model">
            <ModelPicker
              compact
              label="Model for workflow steps"
              value={S.wf.model || ""}
              disabled={state === "running"}
              onChange={(v) => {
                S.wf.model = v;
                update();
                saveWorkflow();
              }}
            />
          </span>
          {trackOf(wf).id !== "feature" && (
            <span
              className="wf-model"
              title="Discover, Root cause, Inventory and Map only read the code and write documents: a cheaper model is often enough"
            >
              <span className="muted">Reading steps</span>
              <ModelPicker
                compact
                label="Model for reading steps"
                value={S.wf.readModel || ""}
                disabled={state === "running"}
                onChange={(v) => {
                  S.wf.readModel = v;
                  update();
                  saveWorkflow();
                }}
              />
            </span>
          )}
        </header>
        {wf.steps.some((x) => x.id === "implement" && x.status === "done") && (
          <div className="banner ok zip-banner">
            <Icon.check />{" "}
            <span>
              <b>Implementation is done.</b> Download the whole project
              {S.ws.speckit?.project ? (
                <>
                  {" "}
                  (<code className="inline-code">{S.ws.speckit.project}/</code> with the skills, rules and
                  diagrams it uses)
                </>
              ) : null}{" "}
              as one zip.
            </span>
            <button className="btn primary" disabled={S.zipBusy} onClick={() => downloadProjectZip(true)}>
              {S.zipBusy ? "Zipping…" : "Download project (.zip)"}
            </button>
          </div>
        )}
        {i !== cur && !allDone && state !== "locked" && (
          <div className="banner">
            You are viewing <b>{st.title}</b>. The workflow is currently at <b>{wf.steps[cur].title}</b>.{" "}
            <button
              className="link"
              onClick={() => {
                S.sel = cur;
                update();
                loadStepEvents(cur);
              }}
            >
              Go to current step
            </button>
          </div>
        )}
        {trackOf(wf).id !== "feature" && <ImpactNote wf={wf} st={st} />}
        {st.id === "discover" && <CodeMapNote wf={wf} />}
        {trackOf(wf).id !== "feature" &&
          (st.id === "discover" || NEEDS_BUILD.has(st.cmd)) &&
          state !== "done" && <BuildCheckCard st={st} />}
        {trackOf(wf).intro && i === 0 && state !== "done" && (
          <div className="banner wf-bug-note">
            <Icon.info />{" "}
            <span>
              <b>{trackOf(wf).name}.</b> {trackOf(wf).intro} Each {trackOf(wf).next} keeps its documents in{" "}
              <code className="inline-code">{trackOf(wf).folder}/NNN-…/</code>.
            </span>
          </div>
        )}
        {wf.id?.startsWith("speckit") && <StepPeople stepId={st.id} locked={!editable} />}
        {!wf.id?.startsWith("speckit") && <TrackLead wf={wf} stepId={st.id} />}
        <StepQueue step={st} />
        {trackOf(wf).id !== "feature" && (
          <OpenQuestionsCard st={st} waiting={!!gate} autopilot={wf.autopilot} />
        )}
        {gate && (
          <div className={"gate-banner" + (gate === "loop" ? " loop" : "")}>
            <div className="gate-text">
              <Icon.warn />
              <div>
                {gate === "loop" ? (
                  <>
                    <b>The agent seems stuck in a loop</b>
                    <p>
                      The run was stopped. Accept what it produced, send feedback and rerun, or reject the
                      step.
                    </p>
                  </>
                ) : (
                  <>
                    <b>Human approval needed</b>
                    <p>
                      Review the {st.title.toLowerCase()} output below. Approving{" "}
                      {i < wf.steps.length - 1 ? (
                        <>
                          unlocks <b>{wf.steps[i + 1].title}</b>
                        </>
                      ) : (
                        "finishes the workflow"
                      )}
                      .
                    </p>
                  </>
                )}
              </div>
            </div>
            {gate !== "loop" && S.harness && wf.id?.startsWith("speckit") && (
              <GateEvidence
                stepId={st.id}
                runId={st.lastRun}
                onRequestChanges={(text) => {
                  st.feedback = text;
                  S.wfChanges = true;
                  update();
                  setTimeout(() => document.getElementById("wf-feedback")?.focus(), 30);
                }}
              />
            )}
            {!S.wfChanges && gate !== "loop" && S.harness && (
              <ApproveAs
                value={S.wfApproveAs ?? approverName(st.id)}
                onChange={(v) => ((S.wfApproveAs = v), update())}
                comment={S.wfComment || ""}
                onComment={(v) => ((S.wfComment = v), update())}
              />
            )}
            {!S.wfChanges ? (
              <div className="gate-actions">
                <button
                  className="btn primary"
                  disabled={gate !== "loop" && blocking.length > 0}
                  title={
                    gate !== "loop" && blocking.length
                      ? "Cannot be approved yet: " + blocking.join("; ")
                      : undefined
                  }
                  onClick={async () => {
                    const n = gate !== "loop" && trackOf(wf).id !== "feature" ? openCount(st) : 0;
                    if (
                      n &&
                      !(await confirmDialog(
                        `${n === 1 ? "1 question is" : n + " questions are"} still open. ${i < wf.steps.length - 1 ? wf.steps[i + 1].title + " will have to work around " + (n === 1 ? "it" : "them") : "They stay open"}; answering ${n === 1 ? "it" : "them"} first is safer.`,
                        { title: "Approve with open questions?", ok: "Approve anyway" },
                      ))
                    )
                      return;
                    decide(st, "approve");
                  }}
                >
                  {gate === "loop"
                    ? "Accept output"
                    : S.harness
                      ? `Approve as ${(S.wfApproveAs ?? approverName(st.id)) || "…"}`
                      : "Approve and continue"}
                </button>
                <button
                  className="btn secondary"
                  aria-expanded="false"
                  onClick={() => {
                    S.wfChanges = true;
                    update();
                    setTimeout(() => document.getElementById("wf-feedback")?.focus(), 30);
                  }}
                >
                  {gate === "loop" ? "Send feedback and rerun…" : "Request changes…"}
                </button>
                <button
                  className="btn secondary danger-quiet"
                  onClick={async () => {
                    if (
                      await confirmDialog(
                        `The ${st.title} step is marked as rejected; you can run it again later.`,
                        { title: "Reject this output?", ok: "Reject", danger: true },
                      )
                    )
                      decide(st, "reject");
                  }}
                >
                  Reject
                </button>
              </div>
            ) : (
              <div className="gate-changes">
                <label className="field">
                  <span className="muted">
                    What should change? The agent reruns the step with this feedback.
                  </span>
                  <textarea
                    id="wf-feedback"
                    rows={3}
                    value={st.feedback || ""}
                    placeholder="e.g. Add a principle about accessibility; keep it under one page."
                    onChange={(e) => {
                      st.feedback = e.target.value;
                      update();
                      saveWorkflow();
                    }}
                    onKeyDown={(e) => {
                      if ((e.metaKey || e.ctrlKey) && e.key === "Enter" && st.feedback?.trim()) {
                        e.preventDefault();
                        S.wfChanges = false;
                        decide(st, "changes");
                      }
                    }}
                  />
                </label>
                <div className="gate-actions">
                  <button
                    className="btn primary"
                    disabled={!st.feedback?.trim()}
                    title="⌘Enter / Ctrl+Enter"
                    onClick={() => {
                      S.wfChanges = false;
                      decide(st, "changes");
                    }}
                  >
                    Send and rerun
                  </button>
                  <button
                    className="btn secondary"
                    onClick={() => {
                      S.wfChanges = false;
                      update();
                    }}
                  >
                    Cancel
                  </button>
                </div>
              </div>
            )}
          </div>
        )}
        {state === "locked" && (
          <div className="banner wf-locked">
            <Icon.lock />
            <span>
              <b>{st.title}</b> is locked until <b>{wf.steps[i - 1].title}</b> is approved. You can prepare
              its inputs and instructions now.
            </span>
            {i !== cur && !allDone && (
              <button
                className="btn secondary"
                onClick={() => {
                  S.sel = cur;
                  update();
                  loadStepEvents(cur);
                }}
              >
                Go to {wf.steps[cur].title}
              </button>
            )}
          </div>
        )}
        {state === "interrupted" && (
          <div className="banner error">
            The app closed while this step was running. Run it again to continue.
          </div>
        )}

        <div className="two-col">
          <FileDrop
            className="card"
            disabled={!editable}
            label="Drop files to give them to this step"
            onFiles={async (files) => {
              // saved in the project; the input lists them, so the agent opens them
              const saved = await saveDropped(files);
              if (!saved.length) return;
              const list = saved.map((f) => "- `" + f.path + "`").join("\n");
              const now = st.input.trimEnd();
              edit(
                "input",
                now.includes(FILES_HEAD)
                  ? now + "\n" + list
                  : (now ? now + "\n\n" : "") + FILES_HEAD + "\n" + list,
              );
              toast(
                saved.length === 1
                  ? `${saved[0].name} is saved in the project and listed in the ${st.title} step's input.`
                  : `${saved.length} files are saved in the project and listed in the ${st.title} step's input.`,
              );
            }}
          >
            <div className="card-head">
              <span className="card-index">1</span>
              <h3>Inputs</h3>
              {st.input.trim() ? (
                <span className="badge badge-ok">collected</span>
              ) : (
                <span className="badge">needed</span>
              )}
            </div>
            <p className="wf-desc">
              {st.ask}. Passed to <code className="inline-code">{st.cmd}</code> as its argument. Drop files
              here to give them to the step.
            </p>
            <textarea
              rows={5}
              placeholder={st.placeholder}
              disabled={!editable}
              value={st.input}
              onChange={(e) => edit("input", e.target.value)}
            />
          </FileDrop>
          <div className="card">
            <div className="card-head">
              <span className="card-index">2</span>
              <h3>Instructions for the agent</h3>
              {st.template && (
                <button className="link" onClick={() => edit("instructions", st.template)}>
                  Use template
                </button>
              )}
            </div>
            <p className="wf-desc">
              How the agent should work on this step. Sent with the command; not part of the spec.
            </p>
            <textarea
              rows={5}
              placeholder={st.template}
              disabled={!editable}
              value={st.instructions}
              onChange={(e) => edit("instructions", e.target.value)}
            />
            <ul className="lib-list">
              {OPTS.map(([k, l, d]) => (
                <li key={k}>
                  <input
                    type="checkbox"
                    id={"opt-" + k}
                    checked={!!opts[k]}
                    disabled={!editable}
                    onChange={(e) => {
                      opts[k] = e.target.checked;
                      update();
                      saveWorkflow();
                    }}
                  />
                  <label className="grow" htmlFor={"opt-" + k}>
                    {l}
                    <small>{d()}</small>
                  </label>
                </li>
              ))}
            </ul>
          </div>
        </div>

        <div className={"card ready-card" + (canRun ? " is-ready" : "")}>
          <div className="card-head">
            <span className="card-index">3</span>
            <h3>
              {canRun
                ? "Ready to run"
                : state === "running"
                  ? "Running"
                  : state === "paused"
                    ? "Ran — awaiting your approval"
                    : "Not ready yet"}
            </h3>
          </div>
          <ul className="checklist">
            {checks.map(([ok, l]) => (
              <li key={l} className={ok ? "ok" : ""}>
                {ok ? <Icon.check /> : <Icon.x />}
                <span>{l}</span>
                {!ok && l.startsWith("Spec Kit") && (
                  <button className="link" onClick={goSetUpSpecKit}>
                    Set up Spec Kit
                  </button>
                )}
              </li>
            ))}
            <li className="ok">
              <Icon.check />
              <span>
                {st.gate ? "Pauses for approval when done" : "No approval gate (runs straight through)"}
              </span>
            </li>
          </ul>
          <pre className="code" aria-label="Command preview">
            {st.cmd} {st.input.trim().split("\n")[0].slice(0, 90) || "…"}
            {st.instructions.trim() && (
              <>
                {"\n"}
                <span className="syn-comment">
                  # instructions: {st.instructions.trim().split("\n")[0].slice(0, 80)}
                </span>
              </>
            )}
            {"\n"}
            <span className="syn-comment">
              # context:{" "}
              {OPTS.filter(([k]) => opts[k])
                .map(([, l]) => l.toLowerCase())
                .join(", ") || "none"}
            </span>
          </pre>
          <div className="row-actions">
            <button
              className="btn primary"
              disabled={!canRun}
              aria-describedby={!canRun && editable ? "wf-why" : undefined}
              onClick={() => runStep(st)}
            >
              {["done", "failed", "cancelled", "interrupted"].includes(state) ? "Run again" : "Run " + st.cmd}
            </button>
            {!canRun && editable && (
              <span id="wf-why" className="muted run-why">
                Needed first: {checks.find((c) => !c[0])?.[1]}
              </span>
            )}
            {state === "running" && (
              <button
                className="btn secondary"
                onClick={() => backend.CancelRun(st.lastRun).catch((e) => toast(errMsg(e), "error"))}
              >
                Cancel run
              </button>
            )}
            <button
              className="link"
              onClick={async () => {
                try {
                  const p = await backend.Compose(st.id, "");
                  S._prompt = S._prompt === p ? null : p;
                  update();
                } catch (e) {
                  toast(errMsg(e), "error");
                }
              }}
            >
              {S._prompt ? "Hide full prompt" : "Show full prompt"}
            </button>
            <span className="muted">
              Agent: {agentLabel()} · reads {S.ws.root}
            </span>
          </div>
          {S._prompt && (
            <pre className="code console-out">
              <LinkifyExisting text={S._prompt} />
            </pre>
          )}
        </div>
        <RunPanel st={st} evs={evs} running={state === "running"} />
      </div>
    </div>
  );
}
