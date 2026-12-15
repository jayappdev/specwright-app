// How hours saved are worked out: the help page behind Metrics' hours saved.
// Its tables come from the backend (HoursSavedRules), the very ones the
// totals use; the story animates one flow run adding to the total.
import { useEffect, useRef, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";

export function openHoursGuide() {
  S.view = "hoursguide";
  update();
}

const backToMetrics = () => {
  S.view = "metrics";
  update();
};

// the names of a flow's step kinds, and of the spec workflow's steps
const KIND = {
  ai: "AI step",
  improve: "Improve",
  context: "Gather context",
  tool: "Tool or command",
  merge: "Merge",
  transform: "Transform",
  loop: "Loop",
  gather: "Gather",
  output: "Output (file or report)",
};
const STEP = {
  constitution: ["Constitution", "the project's principles"],
  specify: ["Specify", "write the specification"],
  clarify: ["Clarify", "resolve open questions"],
  plan: ["Plan", "the technical plan"],
  tasks: ["Tasks", "break the plan into tasks"],
  analyze: ["Analyze", "check it all fits together"],
  implement: ["Implement", "build and test it"],
};

// what a backend without the method (an older one) answers
const FALLBACK = {
  stepHours: Object.entries({
    constitution: 0.5,
    specify: 3,
    clarify: 1.5,
    plan: 4,
    tasks: 2,
    analyze: 1,
    implement: 14,
  }).map(([step, hours]) => ({ step, hours })),
  flowStepMinutes: {
    ai: 20,
    improve: 20,
    context: 15,
    tool: 10,
    merge: 5,
    transform: 5,
    loop: 5,
    gather: 5,
    output: 5,
  },
};

const fmtH = (h) => (Number.isInteger(h) ? String(h) : h.toFixed(1));
const reduced = () => window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;

export function HoursGuide() {
  const [rules, setRules] = useState(null);
  useEffect(() => {
    backend
      .HoursSavedRules()
      .then((r) => setRules(r?.stepHours?.length ? r : FALLBACK))
      .catch(() => setRules(FALLBACK));
  }, []);
  const r = rules || FALLBACK;
  const min = r.flowStepMinutes;
  // the flow step kinds, grouped by their minutes (most first)
  const byMinutes = Object.entries(
    Object.entries(min).reduce((acc, [k, m]) => ((acc[m] ||= []).push(KIND[k] || k), acc), {}),
  ).sort((a, b) => b[0] - a[0]);
  const featureHours = r.stepHours.reduce((s, x) => s + x.hours, 0);
  const [edit, setEdit] = useState(null); // step → hours, while editing
  const def = Object.fromEntries((r.defaults || r.stepHours).map((x) => [x.step, x.hours]));
  const custom = r.stepHours.some((x) => def[x.step] !== x.hours);
  const saveSteps = async (hours) => {
    try {
      setRules(await backend.SaveStepHours(hours));
      setEdit(null);
      toast(hours ? "Saved. Metrics uses your team's hours from now on." : "Back to the default hours.");
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };

  return (
    <section className="view mx-view hg">
      <nav className="hg-crumbs" aria-label="Breadcrumb">
        <button className="link" onClick={backToMetrics}>
          ← Back to Metrics
        </button>
      </nav>

      <header className="hg-hero">
        <span className="hg-eyebrow">Metrics · Methodology</span>
        <h1>How hours saved are worked out</h1>
        <p className="hg-lede">
          Hours saved is an <b>estimate of the manual work Workflow Studio replaced</b>. Each kind of task
          carries an agreed amount of manual effort; each time Workflow Studio <b>finishes</b> that task, the
          effort is added to the total.
        </p>
        <ul className="hg-principles">
          <li>
            <Icon.info /> <span>An estimate, not a stopwatch</span>
          </li>
          <li>
            <Icon.check /> <span>Only finished work counts</span>
          </li>
          <li>
            <Icon.metrics /> <span>Read it beside the AI's cost</span>
          </li>
        </ul>
      </header>

      <Story min={min} />

      <div className="hg-grid">
        <article className="card hg-card">
          <span className="hg-num">1</span>
          <h2>Flows</h2>
          <p className="muted">Automations you run on demand, on a schedule or when files change.</p>
          <div className="hg-formula" aria-label="Minutes per run times passes times items">
            <span>Minutes per run</span>
            <i>×</i>
            <span>passes</span>
            <i>×</i>
            <span>items</span>
          </div>
          <p>
            <b>Minutes per run</b> is the flow owner&apos;s figure (<i>Manual work one run replaces</i>, in
            the flow&apos;s settings). Left empty, Workflow Studio estimates it from the flow&apos;s steps:
          </p>
          <table className="table mx-table hg-table">
            <thead>
              <tr>
                <th>Step in the flow</th>
                <th className="num">Manual minutes</th>
              </tr>
            </thead>
            <tbody>
              {byMinutes.map(([m, kinds]) => (
                <tr key={m}>
                  <td>{kinds.join(", ")}</td>
                  <td className="num">{m}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="muted hg-small">
            Inputs, notes and other steps add nothing. <b>Passes</b>: how many times the run repeats.{" "}
            <b>Items</b>: what a “for each” run goes through (tickets, files, rows); 1 otherwise.
          </p>
        </article>

        <article className="card hg-card">
          <span className="hg-num">2</span>
          <h2>The spec workflow</h2>
          <p className="muted">From a specification to working code, step by step.</p>
          <p>
            Each step adds a fixed number of hours <b>the first time it is approved</b>. Running a step again,
            or approving it again, adds nothing.
          </p>
          <table className="table mx-table hg-table">
            <thead>
              <tr>
                <th>Step</th>
                <th className="num">Hours</th>
              </tr>
            </thead>
            <tbody>
              {r.stepHours.map((s) => (
                <tr key={s.step}>
                  <td>
                    <b>{STEP[s.step]?.[0] || s.step}</b>{" "}
                    <span className="muted">{STEP[s.step]?.[1] || ""}</span>
                  </td>
                  <td className="num">
                    {edit ? (
                      <input
                        className="hg-hours-input"
                        type="number"
                        min="0"
                        step="0.5"
                        aria-label={`Hours for ${STEP[s.step]?.[0] || s.step}`}
                        value={edit[s.step]}
                        onChange={(e) => setEdit({ ...edit, [s.step]: e.target.value })}
                      />
                    ) : (
                      <>
                        {fmtH(s.hours)}
                        {def[s.step] !== s.hours && (
                          <span className="muted hg-default"> (default {fmtH(def[s.step])})</span>
                        )}
                      </>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
            <tfoot>
              <tr>
                <td>One feature, end to end</td>
                <td className="num">
                  {fmtH(edit ? Object.values(edit).reduce((a, v) => a + (+v || 0), 0) : featureHours)}
                </td>
              </tr>
            </tfoot>
          </table>
          <div className="hg-steps-foot">
            {edit ? (
              <>
                <button
                  className="btn primary btn-sm"
                  onClick={() =>
                    saveSteps(Object.fromEntries(Object.entries(edit).map(([k, v]) => [k, +v || 0])))
                  }
                >
                  Save
                </button>
                <button className="btn secondary btn-sm" onClick={() => setEdit(null)}>
                  Cancel
                </button>
                <span className="muted">Applies to every approval, past ones included.</span>
              </>
            ) : (
              <>
                <span className="muted">
                  {custom
                    ? `Your team's figures${r.setBy ? ", set by " + r.setBy : ""}${
                        r.setAt ? " on " + new Date(r.setAt).toLocaleDateString() : ""
                      }.`
                    : "The product's default figures."}
                </span>
                <button
                  className="btn secondary btn-sm"
                  onClick={() => setEdit(Object.fromEntries(r.stepHours.map((x) => [x.step, x.hours])))}
                >
                  Set your team&apos;s hours
                </button>
                {custom && (
                  <button className="link" onClick={() => saveSteps(null)}>
                    Back to the defaults
                  </button>
                )}
              </>
            )}
          </div>
        </article>
      </div>

      <div className="hg-grid">
        <article className="card hg-card">
          <h2>What counts as zero</h2>
          <ul className="hg-list">
            <li>
              <b>Ask AI answers</b>, unless the person who asked says one saved time (5, 15, 30 or 60 min).
              Those count, marked as self-reported.
            </li>
            <li>
              <b>Failed or stopped runs.</b> Only work that finished is counted.
            </li>
            <li>
              <b>Repeats.</b> A spec workflow step counts on its first approval only.
            </li>
          </ul>
        </article>
        <article className="card hg-card">
          <h2>Where it appears in Metrics</h2>
          <ul className="hg-list">
            <li>
              <b>Hours saved</b>: flows and spec workflow steps together, all projects.
            </li>
            <li>
              <b>Hours saved by flows</b>: flows only, with this project&apos;s share.
            </li>
            <li>
              <b>Hours saved by flow</b>: which automations deliver the most. Each flow is marked{" "}
              <i>owner-set</i> or <i>estimated</i>, and the tile shows the share that comes from owners&apos;
              figures.
            </li>
            <li>
              <b>Each run</b>: Activity › History shows what a run added and how, for example{" "}
              <i>50 min × 12 items = 600 min = 10 h, estimated from the flow&apos;s steps</i>. The Metrics
              export carries the same explanation.
            </li>
            <li>
              <b>Return on investment</b>: once an hourly rate is set, hours saved are valued at it and set
              beside the AI&apos;s cost: API spend, and Copilot premium requests at their price. It shows the
              cost of one hour saved and the return per unit of cost.
            </li>
            <li>
              <b>The time range and filters</b> apply to every figure, and the trend shows hours over time.
            </li>
          </ul>
        </article>
      </div>

      <article className="card hg-card hg-wide">
        <h2>Reading it responsibly</h2>
        <div className="hg-cols">
          <div>
            <h3>What the figure is</h3>
            <ul className="hg-list">
              <li>
                Assumed manual effort per task, applied to the work Workflow Studio <b>finished</b>.
              </li>
              <li>
                The spec workflow&apos;s hours are the product&apos;s defaults until your team sets its own
                (above); a flow&apos;s minutes are estimated from its steps until its owner sets them.
              </li>
              <li>
                Review time is taken off only where a flow sets <i>Time to review one run&apos;s output</i>;
                Metrics then shows the figure net of review as well.
              </li>
              <li>
                The headline shows a <b>likely range</b>: the high end counts every hour; the low end takes
                off review time and counts hours from estimated flows at half.
              </li>
            </ul>
          </div>
          <div>
            <h3>Making it more accurate</h3>
            <ul className="hg-list">
              <li>
                For the flows you run most, ask their owners how long the task took by hand, and enter it as
                the flow&apos;s <i>Manual work one run replaces</i>. Metrics&apos; <i>Set</i> link beside an
                estimated flow opens it.
              </li>
              <li>
                Set the review time on the flows people check by hand, so the net figure and the low end of
                the range reflect it.
              </li>
              <li>Agree the spec workflow&apos;s hours with your team and enter them above.</li>
              <li>
                For leadership, use Metrics&apos; <i>Leadership report</i>: the range, the counts that are not
                estimates (runs completed, the success rate, the AI&apos;s cost) and this method on one page.
              </li>
            </ul>
          </div>
        </div>
      </article>

      <footer className="hg-foot">
        <button className="btn secondary" onClick={backToMetrics}>
          ← Back to Metrics
        </button>
      </footer>
    </section>
  );
}

// ---- the story: one flow run, step by step ------------------------------
const ITEMS = 12;

function Story({ min }) {
  const steps = [
    { kind: "context", label: "Read the ticket and its history" },
    { kind: "ai", label: "Draft the triage and reply" },
    { kind: "tool", label: "Update the ticket system" },
    { kind: "output", label: "Write the daily summary" },
  ].map((s) => ({ ...s, min: min[s.kind] || 0 }));
  const perRun = steps.reduce((s, x) => s + x.min, 0);
  const total = perRun * ITEMS;
  const last = steps.length + 2; // the steps, then × items, then the total
  // phase: -1 not started; 0..steps-1 a step; steps: × items; steps+1: total
  const [phase, setPhase] = useState(-1);
  const timer = useRef(0);
  const play = () => {
    clearTimeout(timer.current);
    if (reduced()) return setPhase(last - 1);
    setPhase(0);
  };
  useEffect(() => {
    if (phase < 0 || phase >= last - 1) return undefined;
    timer.current = setTimeout(() => setPhase((p) => p + 1), phase === steps.length ? 1700 : 1100);
    return () => clearTimeout(timer.current);
  }, [phase]);
  // start once, when it scrolls into view
  const box = useRef(null);
  useEffect(() => {
    const el = box.current;
    if (!el || !("IntersectionObserver" in window)) return play();
    const io = new IntersectionObserver(
      (es) => {
        if (es.some((e) => e.isIntersecting)) {
          io.disconnect();
          play();
        }
      },
      { threshold: 0.4 },
    );
    io.observe(el);
    return () => io.disconnect();
  }, []);

  const done = Math.min(phase + 1, steps.length);
  const minutesSoFar = steps.slice(0, done).reduce((s, x) => s + x.min, 0);
  const multiplied = phase >= steps.length;
  const finished = phase >= steps.length + 1;
  const caption = [
    ...steps.map((s) => `${s.label}: about ${s.min} minutes by hand.`),
    `The flow runs for each of the ${ITEMS} tickets in the morning queue.`,
    `${total} minutes is ${fmtH(total / 60)} hours, added to Hours saved because the run finished.`,
  ];

  return (
    <article className="card hg-story" ref={box} aria-labelledby="hg-story-h">
      <div className="hg-story-head">
        <div>
          <span className="hg-eyebrow">An example</span>
          <h2 id="hg-story-h">One morning&apos;s support triage</h2>
          <p className="muted">
            A flow with no minutes set by its owner, run over the {ITEMS} new tickets in the queue.
          </p>
        </div>
        <button className="btn secondary" onClick={play} aria-label="Play the example again">
          <Icon.refresh /> Replay
        </button>
      </div>

      <ol className="hg-flow">
        {steps.map((s, i) => (
          <li
            key={s.kind}
            className={"hg-node" + (i < done ? " is-done" : "") + (i === phase ? " is-now" : "")}
          >
            <span className="hg-node-kind">{KIND[s.kind]}</span>
            <span className="hg-node-label">{s.label}</span>
            <span className="hg-node-min">+{s.min} min</span>
          </li>
        ))}
      </ol>

      <div className="hg-calc" aria-hidden={phase < 0}>
        <div className={"hg-pill" + (done ? " is-on" : "")}>
          <small>One ticket</small>
          <b>{minutesSoFar} min</b>
        </div>
        <i className={multiplied ? "is-on" : ""}>×</i>
        <div className={"hg-pill hg-items" + (multiplied ? " is-on" : "")}>
          <small>Tickets</small>
          <span className="hg-tickets" aria-hidden="true">
            {Array.from({ length: ITEMS }, (_, i) => (
              <span key={i} style={{ transitionDelay: multiplied ? i * 90 + "ms" : "0ms" }} />
            ))}
          </span>
          <b>{ITEMS}</b>
        </div>
        <i className={finished ? "is-on" : ""}>=</i>
        <div className={"hg-pill hg-result" + (finished ? " is-on" : "")}>
          <small>Added to Hours saved</small>
          <b>{finished ? fmtH(total / 60) + " h" : "…"}</b>
          <small className="muted">{total} min</small>
        </div>
      </div>

      <p className="hg-caption" role="status" aria-live="polite">
        {phase < 0 ? "Press Replay to watch the example." : caption[Math.min(phase, caption.length - 1)]}
      </p>
      <p className="muted hg-small">
        Had the run failed or been stopped, it would add 0. Had its owner set the flow&apos;s manual work to
        30 minutes, it would add 30 × {ITEMS} = {fmtH((30 * ITEMS) / 60)} hours instead.
      </p>
    </article>
  );
}
