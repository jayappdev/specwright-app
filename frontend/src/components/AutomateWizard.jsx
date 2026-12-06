// "Automate this as a flow": the quick wizard (how often, without AI,
// chat afterwards, review) that opens the flow wizard, built on what the
// conversation used (core flowintent.go). Flows › Start and Ask AI show it.
import { update } from "../store.js";
import { Icon } from "../ui.jsx";
import { SRC_ICON, srcLabel } from "./Sources.jsx";
import { startWizardWith } from "../views/flows/FlowWizard.jsx";
import { intentOf } from "../views/flows/intro.js";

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
    "Chat",
    "Will you want to chat about the results afterwards?",
    "",
    [
      [true, "Yes, let me ask about them", "Also make a Chatflow over the results", Icon.chat],
      [false, "No, the results are enough", "A report, a file or a message", Icon.check],
    ],
  ],
};

// stepsOf: the quick wizard's steps ("Once, now" ends it at the first: the
// AI does it in this conversation)
const stepsOf = () => ["often", "noAI", "chat", "review"];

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
            Run it on demand or on a schedule. Three quick questions, then the flow wizard builds it with you.
            Or have the AI do it once, here.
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
    update();
    setTimeout(() => goTo(stepsOf(x).indexOf(k) + 1), 160); // quick: on to the next question
  };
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
          <Question
            k={key}
            value={a[key] ?? (key === "often" ? undefined : null)}
            onChoose={(v) => choose(key, v)}
          />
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
              <li>
                {a.noAI ? <Icon.tool /> : <Icon.spark />} {a.noAI ? "Works without AI" : "AI may help"}
              </li>
              <li>
                {a.chat ? <Icon.chat /> : <Icon.check />}{" "}
                {a.chat ? "Also a Chatflow to ask about the results" : "Results only"}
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
          <button className="btn secondary" disabled={a[key] === undefined} onClick={() => goTo(step + 1)}>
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

function Question({ k, value, onChoose }) {
  const [, label, hint, options] = QUESTIONS[k];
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
