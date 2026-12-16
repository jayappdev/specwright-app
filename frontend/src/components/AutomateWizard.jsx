// "Automate this as a flow": the quick wizard (how often, what starts it,
// without AI, chat afterwards, review) that opens the flow wizard, built on what the
// conversation used (core flowintent.go). Flows › Start and Ask AI show it.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { update, featureOn } from "../store.js";
import { Icon } from "../ui.jsx";
import { describeTrigger } from "../lib/schedule.js";
import { SRC_ICON, srcLabel } from "./Sources.jsx";
import { startWizardWith } from "../views/flows/FlowWizard.jsx";
import { intentOf, checkStart } from "../views/flows/intro.js";

// openAuto: show the quick wizard (from its first question)
export function openAuto(x, open = true) {
  x.auto = { open, step: 0, req: x.auto?.req || x.turns[0]?.q || x.text };
  update();
  if (open)
    setTimeout(() => {
      document.querySelector(".fi-auto")?.scrollIntoView({ behavior: "smooth", block: "nearest" });
    }, 60);
}

// the sources a flow can be built on (the guide is about the app, not data)
export const usedSources = (x) => (x.sources || []).filter((s) => s.kind !== "guide");

// automateContext: what the AI flow designer is given from this
// conversation (core flowintent.go): its sources (connectors, tools with
// their arguments, knowledge bases, files, pages, skills) and its runs, from
// which the app takes what ran (tools, commands, their outputs), not the
// conversation's text
export function automateContext(x) {
  const sources = usedSources(x).map((s) => ({
    kind: s.kind,
    value: s.value,
    ...(s.label ? { label: s.label } : {}),
    ...(s.args && Object.keys(s.args).length ? { args: s.args } : {}),
  }));
  const runs = x.turns.map((t) => t.id).filter(Boolean);
  return { sources, ...(runs.length ? { runs } : {}) };
}

// the quick wizard's questions: [key, step label, question, hint, options [value, title, detail, icon]]
const QUESTIONS = {
  often: [
    "Frequency",
    "How often will this run?",
    "",
    [
      ["once", "Once, now", "The AI does it here, in this conversation", Icon.spark],
      ["many", "Again and again", "On demand or on a schedule: it becomes a flow", Icon.history],
    ],
  ],
  start: [
    "Start",
    "What starts it?",
    "A flow that starts by itself runs with nobody there: its inputs get default values and its result is saved or sent.",
    [
      ["manual", "On demand", "You press Run and give its inputs each time", Icon.run],
      ["schedule", "On a schedule", "Daily, weekly or every few hours", Icon.clock],
      ["files", "When files change", "A file is added or changed in a folder", Icon.folder],
      ["flow", "After another flow", "When one of your flows finishes", Icon.flow],
    ],
  ],
  noAI: [
    "AI",
    "Should it work when AI is unavailable?",
    "Without AI it runs on tools and rules only: offline, the same result every time, no AI cost.",
    [
      [true, "Yes, without AI", "Tools and rules only", Icon.tool],
      [false, "AI may help", "Where judgement or writing is useful", Icon.spark],
    ],
  ],
  chat: [
    "Results",
    "Will you want to chat about the results afterwards, or see them on a dashboard?",
    "",
    [
      [true, "Yes, let me ask about them", "Also make a Chatflow over the results", Icon.chat],
      [
        "dashboard",
        "Show them on a dashboard",
        "The flow keeps its results, and a dashboard shows them",
        Icon.metrics,
      ],
      ["both", "Both", "A dashboard, and a Chatflow to ask about the results", Icon.spark],
      [false, "No, the results are enough", "A report, a file or a message", Icon.check],
    ],
  ],
};

// stepsOf: the quick wizard's steps ("Once, now" ends it at the first: the
// AI does it in this conversation). The results question only when this
// build has Chats or Dashboards to offer.
const stepsOf = () =>
  ["often", "start", "noAI", featureOn("chats") || featureOn("dashboards") ? "chat" : "", "review"].filter(
    Boolean,
  );

// questionOf: a question as this build asks it. The results question
// offers only the answers this build has (store featureOn).
function questionOf(k) {
  const q = QUESTIONS[k];
  if (k !== "chat") return q;
  const chat = featureOn("chats"),
    dash = featureOn("dashboards");
  const keep = (v) => (v === true ? chat : v === "dashboard" ? dash : v === "both" ? chat && dash : true);
  const ask =
    chat && dash
      ? q[1]
      : chat
        ? "Will you want to chat about the results afterwards?"
        : "Will you want to see the results on a dashboard?";
  return [q[0], ask, q[2], q[3].filter(([v]) => keep(v))];
}

// Automate: "Automate this as a flow" and its quick wizard, for a
// conversation's state x (x.text, x.turns [{q, id}], x.sources, x.auto,
// x.ans: Flows › Start's, or an Ask AI conversation's). onOnce(request):
// "Once, now": the AI does it in that conversation.
export function Automate({ x, busy, onOnce }) {
  const au = x.auto || {};
  const open = !!au.open;
  return (
    <section className={"fi-auto" + (open ? " is-open" : "")} aria-label="Automate this as a flow">
      <button
        className="fi-auto-head"
        aria-expanded={open}
        disabled={busy && !open}
        onClick={() => openAuto(x, !open)}
      >
        <span className="fi-auto-icon" aria-hidden="true">
          <Icon.flow />
        </span>
        <span className="fi-auto-title">
          <b>Automate this as a flow</b>
          <span className="muted">
            Run it on demand, on a schedule or when files change. Four quick questions, then the flow wizard
            builds it with you. Or have the AI do it once, here.
          </span>
        </span>
        <span className="fi-auto-chev" aria-hidden="true">
          ›
        </span>
      </button>
      {open && <QuickWizard x={x} onOnce={onOnce} />}
    </section>
  );
}

function QuickWizard({ x, onOnce }) {
  const au = x.auto,
    a = x.ans;
  const steps = stepsOf(x);
  const step = Math.min(au.step || 0, steps.length - 1),
    key = steps[step];
  const goTo = (n) => ((au.step = Math.max(0, Math.min(n, steps.length - 1))), update());
  const choose = (k, v) => {
    x.ans = { ...x.ans, [k]: v };
    if (k === "often" && v === "once") {
      // once: no flow, no wizard; the AI does it now, in this conversation
      au.open = false;
      onOnce((au.req || x.text).trim());
      return;
    }
    if (k === "start") {
      // starts by itself: its schedule, files or flow first (StartDetails)
      x.ans.trigger = v === "manual" ? undefined : x.ans.trigger?.kind === v ? x.ans.trigger : newTrigger(v);
      if (v !== "manual") return update();
    }
    update();
    setTimeout(() => goTo(stepsOf(x).indexOf(k) + 1), 160); // quick: on to the next question
  };
  const missing = key === "start" ? checkStart(a.start, a.trigger) : "";
  const req = au.req ?? "";
  return (
    <div className="fi-qw">
      <ol className="fi-qw-steps" aria-label="Steps">
        {steps.map((k, i) => (
          <li key={k} className={(i === step ? "on " : "") + (i < step ? "done" : "")}>
            <button
              type="button"
              disabled={i > step}
              onClick={() => goTo(i)}
              aria-current={i === step ? "step" : undefined}
            >
              <span className="fi-qw-dot">{i < step ? <Icon.check /> : i + 1}</span>
              {k === "review" ? "Review" : QUESTIONS[k][0]}
            </button>
          </li>
        ))}
      </ol>
      <div className="fi-qw-body" key={key}>
        {key !== "review" ? (
          <>
            <Question
              k={key}
              value={a[key] ?? (key === "often" || key === "start" ? undefined : null)}
              onChoose={(v) => choose(key, v)}
            />
            {key === "start" && a.trigger && <StartDetails x={x} t={a.trigger} missing={missing} />}
          </>
        ) : (
          <div className="fi-qw-review">
            <label className="fi-qw-req">
              <span>What should the flow do?</span>
              <textarea
                rows={3}
                value={req}
                placeholder="e.g. Every Monday at 9, list last week's blocking issues grouped by file"
                onChange={(e) => ((au.req = e.target.value), update())}
              />
              <small className="muted">Say when it runs and where the result goes, if you know.</small>
            </label>
            <ul className="fi-qw-summary">
              <li>
                <Icon.history /> Runs again and again
              </li>
              {a.start && (
                <li>
                  {a.start === "manual" ? <Icon.run /> : <Icon.clock />}{" "}
                  {a.start === "manual"
                    ? "Starts on demand"
                    : "Starts by itself " + describeTrigger({ ...a.trigger, kind: a.start }, flowName)}
                </li>
              )}
              <li>
                {a.noAI ? <Icon.tool /> : <Icon.spark />} {a.noAI ? "Works without AI" : "AI may help"}
              </li>
              <li>
                {a.chat === "dashboard" || a.chat === "both" ? (
                  <Icon.metrics />
                ) : a.chat ? (
                  <Icon.chat />
                ) : (
                  <Icon.check />
                )}{" "}
                {{
                  true: "Also a Chatflow to ask about the results",
                  dashboard: "Also a dashboard that shows the results",
                  both: "Also a dashboard that shows the results, and a Chatflow to ask about them",
                }[a.chat] || "Results only"}
              </li>
              {x.turns.length > 0 && (
                <li>
                  <Icon.history /> The AI designer gets what ran in this conversation: its tools, commands and
                  their outputs
                </li>
              )}
            </ul>
            {usedSources(x).length > 0 && (
              <div className="fi-qw-uses">
                <span className="muted">
                  Built on what this conversation used, with its credentials as they are set:
                </span>
                <div className="fi-srcs">
                  {usedSources(x).map((s) => {
                    const I = SRC_ICON[s.kind] || Icon.file;
                    return (
                      <span key={s.kind + s.value} className="fi-src" title={s.kind + ": " + s.value}>
                        <I /> <span>{srcLabel(s)}</span>
                      </span>
                    );
                  })}
                </div>
              </div>
            )}
          </div>
        )}
      </div>
      <div className="fi-qw-foot">
        <button className="btn secondary" disabled={step === 0} onClick={() => goTo(step - 1)}>
          Back
        </button>
        <span className="fi-qw-count muted">
          {step + 1} of {steps.length}
        </span>
        {key !== "review" ? (
          <button
            className="btn secondary"
            disabled={a[key] === undefined || !!missing}
            title={missing || undefined}
            onClick={() => goTo(step + 1)}
          >
            Next
          </button>
        ) : (
          <button
            className="btn primary"
            disabled={!req.trim()}
            onClick={() =>
              startWizardWith(
                req.trim(),
                {
                  ...intentOf({ ...a, often: "many" }),
                  ...automateContext(x),
                },
                x.model,
              )
            }
          >
            <Icon.flow /> Design the flow
          </button>
        )}
      </div>
    </div>
  );
}

// a new trigger of a kind, with a likely default
const newTrigger = (kind) =>
  ({
    schedule: { kind, schedule: { mode: "daily", time: "09:00" } },
    files: { kind, files: { paths: [] } },
    flow: { kind, after: { flow: "", on: ["done"] } },
  })[kind];

// the flows' names, for "after another flow" (loaded once)
let flowList = null;
const flowName = (id) => flowList?.find((f) => f.id === id)?.name || id;

const MODES = [
  ["daily", "Daily"],
  ["weekly", "Weekly"],
  ["every", "Every…"],
];
const DAYS = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];

// StartDetails: the schedule, the files to watch or the flow it follows
// (more, such as an end date or which changes count, is set later in Flow
// Designer › Inputs › Triggers)
function StartDetails({ x, t, missing }) {
  const [flows, setFlows] = useState(flowList || []);
  const [paths, setPaths] = useState((t.files?.paths || []).join("\n"));
  useEffect(() => {
    if (t.kind === "flow" && !flowList)
      backend
        .Flows?.()
        .then((l) => ((flowList = (l || []).filter((f) => !f.chat)), setFlows(flowList)))
        .catch(() => {});
  }, [t.kind]);
  const set = () => ((x.ans = { ...x.ans, trigger: { ...t } }), update());
  const s = t.schedule;
  return (
    <div className="fi-start" aria-label="When it starts">
      {t.kind === "schedule" && (
        <>
          <div className="seg" role="group" aria-label="How often">
            {MODES.map(([m, l]) => (
              <button
                key={m}
                type="button"
                aria-pressed={s.mode === m}
                onClick={() => {
                  t.schedule =
                    m === "every"
                      ? { mode: m, every: s.every || 1, unit: s.unit || "hours" }
                      : {
                          mode: m,
                          time: s.time || "09:00",
                          ...(m === "weekly" ? { days: s.days?.length ? s.days : ["mon"] } : {}),
                        };
                  set();
                }}
              >
                {l}
              </button>
            ))}
          </div>
          {s.mode === "every" ? (
            <label className="fi-start-row">
              <span>Every</span>
              <input
                type="number"
                min={1}
                value={s.every || ""}
                aria-label="Every how many"
                onChange={(e) => ((s.every = Math.max(1, +e.target.value || 1)), set())}
              />
              <select value={s.unit} aria-label="Unit" onChange={(e) => ((s.unit = e.target.value), set())}>
                <option value="minutes">minutes</option>
                <option value="hours">hours</option>
                <option value="days">days</option>
              </select>
            </label>
          ) : (
            <label className="fi-start-row">
              <span>At</span>
              <input
                type="time"
                value={s.time || ""}
                aria-label="Time of day"
                onChange={(e) => ((s.time = e.target.value), set())}
              />
            </label>
          )}
          {s.mode === "weekly" && (
            <div className="chips" role="group" aria-label="Days of the week">
              {DAYS.map((d) => {
                const on = (s.days || []).includes(d);
                return (
                  <button
                    key={d}
                    type="button"
                    className="chip"
                    aria-pressed={on}
                    onClick={() => (
                      (s.days = on ? s.days.filter((x) => x !== d) : [...(s.days || []), d]), set()
                    )}
                  >
                    {d[0].toUpperCase() + d.slice(1)}
                  </button>
                );
              })}
            </div>
          )}
        </>
      )}
      {t.kind === "files" && (
        <label className="fi-start-col">
          <span>Files to watch (one pattern a line)</span>
          <textarea
            rows={2}
            value={paths}
            placeholder={"inbox/*.csv\n~/Downloads/reports/**"}
            onChange={(e) => {
              setPaths(e.target.value);
              t.files = {
                ...t.files,
                paths: e.target.value
                  .split("\n")
                  .map((l) => l.trim())
                  .filter(Boolean),
              };
              set();
            }}
          />
          <small className="muted">
            Relative to the project, or a full path to watch a folder outside it. The run gets the changed
            files.
          </small>
        </label>
      )}
      {t.kind === "flow" && (
        <label className="fi-start-col">
          <span>Starts after a run of</span>
          <select
            value={t.after.flow}
            aria-label="The flow it starts after"
            onChange={(e) => ((t.after = { ...t.after, flow: e.target.value }), set())}
          >
            <option value="">Choose a flow…</option>
            {flows.map((f) => (
              <option key={f.id} value={f.id}>
                {f.name}
              </option>
            ))}
          </select>
          <small className="muted">It starts when that run completes, and gets its output.</small>
        </label>
      )}
      <p className={"fi-start-say" + (missing ? " is-missing" : "")}>
        {missing ? (
          <>
            <Icon.info /> {missing[0].toUpperCase() + missing.slice(1)}.
          </>
        ) : (
          <>
            <Icon.check /> Starts by itself {describeTrigger(t, flowName)}.
          </>
        )}
      </p>
    </div>
  );
}

function Question({ k, value, onChoose }) {
  const [, label, hint, options] = questionOf(k);
  return (
    <fieldset className="fi-q">
      <legend>{label}</legend>
      {hint && <small className="muted">{hint}</small>}
      <div className="fi-opts" role="radiogroup">
        {options.map(([v, l, d, I]) => (
          <label key={String(v)} className={"fi-opt" + (value === v ? " on" : "")}>
            <input type="radio" name={"fi-" + k} checked={value === v} onChange={() => onChoose(v)} />
            <span className="fi-opt-icon" aria-hidden="true">
              <I />
            </span>
            <b>{l}</b>
            <span className="muted">{d}</span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
