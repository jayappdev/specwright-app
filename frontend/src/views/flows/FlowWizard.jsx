// The flow wizard: an AI designer you can follow. Five phases —
//   1 Requirements  your request in your own words
//   2 Clarify       the requirements the AI understood, NOT-CLEAR ones
//                   flagged, its questions about them and about the flow's
//                   inputs, outputs, constraints and secrets
//   3 Plan          the plan document (tools in context, requirements,
//                   inputs/outputs, secrets), editable or revised by the AI
//   4 Drafts        temporary flows: tried with sample data, run for real,
//                   revised with feedback, compared
//   5 Apply         the approved draft becomes a flow in the Flow designer
// Sessions are saved in the project (.codegen/flow-wizard) and can be
// resumed. The Activity panel shows every AI call: what was asked, what came
// back, how long it took and what it used.
import { newTool } from "../tools/model.jsx";
import { DateTimeField } from "../../DateTimeField.jsx";
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { backend } from "../../api/backend.js";
import { S, update, toast, errMsg, fmtMs, featureOn } from "../../store.js";
import { Icon, Pill } from "../../ui.jsx";
import { ModelPicker } from "../../ModelPicker.jsx";
import { WizardSessions } from "./WizardSessions.jsx";
import { AiProgress } from "../../AiProgress.jsx";
import { ContentView } from "../../ContentView.jsx";
import {
  QuestionsHead,
  QuestionCard as Card,
  AnswerTiles,
  TextAnswer,
} from "../../components/QuestionCards.jsx";
import { toolRef } from "../../lib/flowNames.js";
import { fl, loadList, openFlow, save, StepIcon, tools } from "./model.jsx";
import { PathChips, TrialReport, openDesigner } from "./AIDesigner.jsx";
import { pill, openFlowRunner } from "../flowrun/model.jsx";

const PHASES = [
  ["requirements", "Requirements"],
  ["clarify", "Clarify"],
  ["plan", "Plan"],
  ["drafts", "Drafts"],
  ["applied", "Apply"],
];
const EXAMPLES = [
  "Every morning, tell me which blocking issues the quality gate found, grouped by file",
  "Read a Jira ticket and write acceptance criteria for it",
  "Check the API spec for problems and summarise what to fix first",
];
const BUSY_PHASES = {
  start: [
    "Reading your request",
    "Looking at the project's tools",
    "Listing the requirements",
    "Finding what is not clear",
  ],
  clarify: ["Reading your answers", "Updating the requirements", "Checking what is still unclear"],
  plan: [
    "Reading the tools and their contracts",
    "Choosing tools",
    "Deciding how secrets are handled",
    "Writing the plan",
  ],
  drafts: [
    "Building flows from the plan",
    "Wiring the steps",
    "Trying each draft with sample data",
    "Fixing what did not work",
  ],
  revise: ["Reading your feedback", "Changing the draft", "Trying it with sample data"],
};
const SECRET_SOURCES = [
  ["keychain", "Keychain"],
  ["env", "Environment variable"],
  ["auto", "Keychain, then environment, then ask"],
  ["ask", "Asked when the run starts"],
  ["prompt", "Asked when the step is reached"],
];
const LIVE = ["running", "review", "scheduled"];

export const wz = () => (S.wiz ||= { open: false, id: "", sess: null, list: null, busy: "", error: "" });

// openWizard opens the flow wizard: a session to resume, or a new one.
export async function openWizard(id = "") {
  const w = wz();
  Object.assign(w, { open: true, error: "", busy: "" });
  if (!id) Object.assign(w, { id: "", sess: null });
  update();
  w.list = (await backend.WizardList().catch(() => [])) || [];
  if (id) await loadSession(id);
  update();
}

// startWizardWith opens the wizard on a new session started with the Flow
// designer's start page answers (FlowIntro.jsx): how often, without AI,
// chat afterwards.
// model: the model the conversation ran on ("" = the app's).
export async function startWizardWith(request, intent, model = "") {
  await openWizard();
  await call("start", () => backend.WizardStartWith(request, model || "", intent));
}

async function loadSession(id) {
  const w = wz();
  try {
    w.sess = await backend.WizardLoad(id);
    w.id = id;
    w.view = w.sess.phase;
  } catch (e) {
    toast(errMsg(e), "error");
  }
  update();
}

// call runs one wizard call that may take a while (the AI), showing progress.
async function call(kind, fn) {
  const w = wz();
  Object.assign(w, { busy: kind, error: "" });
  S.wizProgress = null;
  update();
  try {
    const s = await fn();
    if (s?.id) {
      w.sess = s;
      w.id = s.id;
      w.view = s.phase;
    }
    return s;
  } catch (e) {
    w.error = errMsg(e);
    if (w.id) w.sess = await backend.WizardLoad(w.id).catch(() => w.sess); // the log has the failed call
  } finally {
    w.busy = "";
    update();
  }
}

const tokens = (u) => (u?.input_tokens || 0) + (u?.output_tokens || 0);
function usageText(u) {
  if (!u) return "";
  const parts = [];
  if (tokens(u)) parts.push(`${tokens(u).toLocaleString()} tokens`);
  if (u.premium_requests)
    parts.push(`${u.premium_requests} premium request${u.premium_requests === 1 ? "" : "s"}`);
  if (u.cost_usd) parts.push(`$${u.cost_usd.toFixed(3)}`);
  return parts.join(" · ");
}

// --- the dialog ----------------------------------------------------------------------

export function FlowWizard() {
  const w = wz(),
    s = w.sess;
  const close = () => {
    w.open = false;
    update();
  };
  const view = s ? w.view || s.phase : "requirements";
  const reached = (p) => {
    if (!s) return p === "requirements";
    const order = PHASES.map(([k]) => k);
    return order.indexOf(p) <= order.indexOf(s.phase) || (p === "drafts" && s.drafts.length > 0);
  };
  // on the page itself, above the designer's panes (they stack over the canvas)
  return createPortal(
    <div className="modal-scrim fwz-scrim" role="presentation">
      <div
        className="fwz"
        role="dialog"
        aria-modal="true"
        aria-label="Flow wizard"
        onKeyDown={(e) => {
          if (e.key === "Escape" && !w.busy) {
            e.preventDefault();
            e.stopPropagation();
            close();
          }
        }}
      >
        <div className="fwz-head">
          <Icon.spark />
          <h3>{s ? s.title : "New flow with AI"}</h3>
          {s?.intent && <IntentChips i={s.intent} />}
          {s && (
            <button
              className="link"
              onClick={() => {
                Object.assign(w, { id: "", sess: null, error: "" });
                update();
              }}
            >
              Sessions
            </button>
          )}
          <button className="link u-ml-auto" aria-label="Close" onClick={close}>
            <Icon.x />
          </button>
        </div>
        <ol className="fwz-steps" aria-label="Phases">
          {PHASES.map(([k, l], i) => (
            <li key={k} className={(view === k ? "on " : "") + (reached(k) ? "reached" : "")}>
              <button
                type="button"
                disabled={!reached(k) || !!w.busy}
                aria-current={view === k ? "step" : undefined}
                onClick={() => {
                  w.view = k;
                  update();
                }}
              >
                <span className="fwz-num">{i + 1}</span> {l}
              </button>
            </li>
          ))}
        </ol>
        <div className="fwz-body">
          <div className="fwz-main">
            {w.error && <div className="banner error">{w.error}</div>}
            {w.busy && (
              <div className="fwz-busy">
                <AiProgress phases={BUSY_PHASES[w.busy] || BUSY_PHASES.start} />
                {S.wizProgress?.msg && <span className="muted">{S.wizProgress.msg}</span>}
              </div>
            )}
            {!s && <Start />}
            {s && view === "requirements" && <Requirements s={s} />}
            {s && view === "clarify" && <Clarify s={s} />}
            {s && view === "plan" && <Plan s={s} />}
            {s && view === "drafts" && <Drafts s={s} />}
            {s && view === "applied" && <Applied s={s} />}
          </div>
          {s && <Activity s={s} />}
        </div>
      </div>
    </div>,
    document.body,
  );
}

// --- 1 requirements: a new session, or one to resume ---------------------------------

function Start() {
  const w = wz();
  const [req, setReq] = useState(w.draftReq || "");
  const [model, setModel] = useState("");
  const start = () =>
    call("start", () => {
      w.draftReq = "";
      return backend.WizardStart(req, model);
    });
  return (
    <>
      <QuestionsHead
        title="What should the flow do?"
        sub="Describe it in your own words. The AI lists the requirements it understood and asks only about what is not clear; then it writes a plan and builds draft flows you can try before anything is added to your flows."
      />
      <section className="qa-card fwz-request" aria-label="Your request">
        <textarea
          rows={4}
          value={req}
          aria-label="What should the flow do?"
          placeholder={"e.g. " + EXAMPLES[0]}
          onChange={(e) => {
            setReq(e.target.value);
            w.draftReq = e.target.value;
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && req.trim()) start();
          }}
        />
        {!req && (
          <div className="fwz-examples">
            <span className="muted">Or start from an example</span>
            <div className="qa-opts fwz-example-tiles">
              {EXAMPLES.map((x) => (
                <button key={x} type="button" className="qa-opt" onClick={() => setReq(x)}>
                  <Icon.spark />
                  <span className="qa-opt-text">{x}</span>
                </button>
              ))}
            </div>
          </div>
        )}
        <div className="ai-model fwz-model">
          <span className="muted">Model</span>
          <ModelPicker value={model} onChange={setModel} label="Model for the flow wizard" />
          <small className="muted">Default: the app's model.</small>
        </div>
      </section>
      <div className="row-actions fwz-actions">
        <button className="btn primary" disabled={!req.trim() || !!w.busy} onClick={start}>
          <Icon.spark /> Work out the requirements
        </button>
        {featureOn("aidesigner") && (
          <button
            className="link"
            title="The one-step AI designer: flow options straight from your words, no questions"
            onClick={() => {
              w.open = false;
              openDesigner("new");
              if (req.trim()) fl().ai.prompt = req;
              update();
            }}
          >
            Quick design, no questions
          </button>
        )}
      </div>
      <WizardSessions
        list={w.list}
        onOpen={loadSession}
        onDelete={async (id) => {
          await backend.WizardDelete(id).catch((e) => toast(errMsg(e), "error"));
          w.list = (await backend.WizardList().catch(() => [])) || [];
          update();
        }}
      />
    </>
  );
}

function Requirements({ s }) {
  const w = wz();
  const [req, setReq] = useState(s.request);
  const changed = req.trim() !== (s.request || "").trim();
  return (
    <>
      <QuestionsHead
        title="What you asked for"
        sub="Change it and the AI works the requirements out from it again."
      />
      <section className="qa-card fwz-request" aria-label="Your request">
        <textarea rows={4} value={req} aria-label="Your request" onChange={(e) => setReq(e.target.value)} />
        <div className="fwz-sum-head">
          <span className="muted">
            {s.requirements.length} requirement{s.requirements.length === 1 ? "" : "s"} worked out from it
          </span>
        </div>
      </section>
      <div className="row-actions fwz-actions">
        <button
          className="btn primary"
          disabled={!req.trim() || !changed || !!w.busy}
          onClick={() =>
            call("start", () =>
              backend.WizardClarify(s.id, { request: req, requirements: [] }).then((x) => x),
            )
          }
        >
          <Icon.spark /> Work the requirements out again
        </button>
        <button
          className="btn secondary"
          onClick={() => {
            w.view = "clarify";
            update();
          }}
        >
          Back to the requirements
        </button>
      </div>
    </>
  );
}

// --- 2 clarify: the questions that still need you, then everything in one place -------

const TOPICS = {
  requirement: ["Requirement", Icon.info],
  input: ["Input", Icon.inputs],
  output: ["Result", Icon.upload],
  constraint: ["Rule or limit", Icon.clock],
  secret: ["Secret", Icon.lock],
};

function Clarify({ s }) {
  const w = wz();
  const [answers, setAnswers] = useState({});
  const [reqs, setReqs] = useState(null); // edited requirements
  const [reopened, setReopened] = useState(() => new Set()); // answered questions being changed
  useEffect(() => {
    setAnswers(Object.fromEntries(s.questions.map((q) => [q.id, q.answer || ""])));
    setReqs(null);
    setReopened(new Set());
  }, [s.updated]);
  const list = reqs || s.requirements;
  const byId = Object.fromEntries(list.map((r) => [r.id, r]));
  // Only what still needs clarifying: a question about a requirement that is
  // clear now (the AI's or your own edit) needs no answer.
  const needed = (q) => !(q.req && byId[q.req] && byId[q.req].status !== "not-clear");
  const open = s.questions.filter((q) => reopened.has(q.id) || (!q.answer && needed(q)));
  const answered = s.questions.filter((q) => q.answer && !reopened.has(q.id));
  const val = (q) => answers[q.id] || "";
  const filled = open.filter((q) => val(q).trim()).length;
  const canSuggest = open.filter((q) => q.suggested && !val(q).trim());
  const changed = reqs !== null || s.questions.some((q) => val(q) !== (q.answer || ""));
  const edit = () => ({ answers, ...(reqs ? { requirements: reqs } : {}) });
  const unclear = list.filter((r) => r.status === "not-clear").length;
  const setAnswer = (id, v) => setAnswers({ ...answers, [id]: v });
  return (
    <>
      {open.length > 0 ? (
        <section className="qa-asks" aria-label="Questions to clarify">
          <QuestionsHead
            title={`${open.length === 1 ? "One thing to settle" : `${open.length} things to settle`} before the plan`}
            sub="Only what the AI cannot decide on its own. Skip any: it then goes with its suggestion."
            filled={filled}
            total={open.length}
            suggest={
              canSuggest.length > 0
                ? () =>
                    setAnswers({
                      ...answers,
                      ...Object.fromEntries(canSuggest.map((q) => [q.id, q.suggested])),
                    })
                : null
            }
          />
          {open.map((q, i) => (
            <QuestionCard
              key={q.id}
              n={i + 1}
              q={q}
              req={byId[q.req]}
              v={val(q)}
              set={(v) => setAnswer(q.id, v)}
            />
          ))}
        </section>
      ) : (
        <div className="qa-allclear">
          <Icon.check />
          <div>
            <b>Nothing left to clarify.</b>{" "}
            <span className="muted">Check the summary below, then continue to the plan.</span>
          </div>
        </div>
      )}

      <section className="fwz-summary" aria-label="Everything so far">
        <h3>Everything so far</h3>
        <div className="fwz-sum-block">
          <h4>
            Requirements{" "}
            <span className="muted u-fw-normal">
              · {list.length - unclear} clear{unclear ? `, ${unclear} to clarify` : ""}
            </span>
          </h4>
          <ul className="fwz-reqs">
            {list.map((r, i) => (
              <ReqRow
                key={r.id + i}
                r={r}
                set={(patch) => setReqs(list.map((x, k) => (k === i ? { ...x, ...patch } : x)))}
                remove={() => setReqs(list.filter((_, k) => k !== i))}
              />
            ))}
          </ul>
          <button
            className="link"
            onClick={() =>
              setReqs([...list, { id: "R" + (list.length + 1), text: "", status: "clear", fresh: true }])
            }
          >
            + Add a requirement
          </button>
        </div>
        {answered.length > 0 && (
          <div className="fwz-sum-block">
            <h4>Your answers</h4>
            <dl className="fwz-answers">
              {answered.map((q) => (
                <div key={q.id}>
                  <dt>{q.text}</dt>
                  <dd>
                    {q.answer.split("\n").join(", ")}
                    <button
                      className="link"
                      onClick={() => setReopened(new Set([...reopened, q.id]))}
                      aria-label={`Change the answer to: ${q.text}`}
                    >
                      Change
                    </button>
                  </dd>
                </div>
              ))}
            </dl>
          </div>
        )}
        <Spec s={s} />
      </section>

      <div className="row-actions fwz-actions">
        <button
          className="btn primary"
          disabled={!!w.busy}
          onClick={() => call("clarify", () => backend.WizardClarify(s.id, edit()))}
          title="The AI updates the requirements with your answers, and asks only about what is still unclear"
        >
          <Icon.spark /> {open.length ? "Send the answers" : "Check the requirements again"}
        </button>
        <button
          className={"btn " + (unclear || open.length ? "secondary" : "primary")}
          disabled={!!w.busy}
          title={
            unclear || open.length
              ? "The AI goes with its suggestions for what is unanswered and says so in the plan"
              : "Write the plan"
          }
          onClick={() =>
            call("plan", async () => {
              if (changed) await backend.WizardUpdate(s.id, edit());
              return backend.WizardPlan(s.id, "");
            })
          }
        >
          Continue to the plan{unclear || open.length ? " anyway" : ""} →
        </button>
        <button
          className="link"
          disabled={!!w.busy}
          title="Build draft flows from the requirements now, without a plan"
          onClick={() =>
            call("drafts", async () => {
              if (changed) await backend.WizardUpdate(s.id, edit());
              return backend.WizardDraft(s.id, 3, "");
            })
          }
        >
          Skip to drafts
        </button>
        {changed && (
          <button className="link" onClick={() => call("", () => backend.WizardUpdate(s.id, edit()))}>
            Save without asking the AI
          </button>
        )}
      </div>
    </>
  );
}

// ReqRow: a requirement as a line of text; the pencil edits it.
function ReqRow({ r, set, remove }) {
  const [editing, setEditing] = useState(!!r.fresh);
  const unclear = r.status === "not-clear";
  return (
    <li className={unclear ? "unclear" : ""}>
      <span
        className={"fwz-dot " + (unclear ? "warn" : "ok")}
        title={unclear ? "To clarify" : "Clear"}
        aria-label={unclear ? "To clarify" : "Clear"}
      >
        {unclear ? "?" : <Icon.check />}
      </span>
      <span className="fwz-req-id">{r.id}</span>
      <div className="fwz-req-body">
        {editing ? (
          <input
            className="fwz-req-text"
            value={r.text}
            autoFocus
            aria-label={`Requirement ${r.id}`}
            onChange={(e) => set({ text: e.target.value })}
            onBlur={() => r.text.trim() && setEditing(false)}
            onKeyDown={(e) => e.key === "Enter" && r.text.trim() && setEditing(false)}
          />
        ) : (
          <span className="fwz-req-text-view">{r.text}</span>
        )}
        {unclear && r.unclear && <div className="fwz-req-note">To clarify: {r.unclear}</div>}
      </div>
      <span className="fwz-req-tools">
        <button
          className="icon-btn"
          title="Edit"
          aria-label={`Edit ${r.id}`}
          onClick={() => setEditing(true)}
        >
          <Icon.pencil />
        </button>
        <button
          className="link"
          onClick={() => set(unclear ? { status: "clear", unclear: "" } : { status: "not-clear" })}
        >
          {unclear ? "Mark clear" : "Not clear"}
        </button>
        <button className="icon-btn" title="Remove" aria-label={`Remove ${r.id}`} onClick={remove}>
          <Icon.x />
        </button>
      </span>
    </li>
  );
}

// QuestionCard: one question, its reason, and the answers as tiles.
function QuestionCard({ n, q, req, v, set }) {
  const opts = q.options || [];
  const [label, TopicIcon] = TOPICS[q.topic] || TOPICS.requirement;
  const why = q.why || (req?.status === "not-clear" ? req.unclear : "");
  const tags = { tag: (o) => o === q.suggested, tagLabel: "Suggested" };
  let field;
  if ((q.kind === "choice" || q.kind === "yesno") && opts.length) {
    const other = !!v && !opts.includes(v);
    field = (
      <AnswerTiles
        label={q.text}
        options={opts}
        picked={[v]}
        pick={(o) => set(v === o ? "" : o)}
        yesno={q.kind === "yesno"}
        {...tags}
        other={q.kind === "choice" ? { value: other ? v : "", on: other, set } : null}
      />
    );
  } else if (q.kind === "multichoice" && opts.length) {
    const picked = v.split("\n").filter(Boolean);
    field = (
      <AnswerTiles
        label={q.text}
        options={opts}
        picked={picked}
        multiple
        pick={(o) => {
          const next = picked.includes(o) ? picked.filter((x) => x !== o) : [...picked, o];
          set(opts.filter((x) => next.includes(x)).join("\n"));
        }}
        {...tags}
      />
    );
  } else {
    field = <TextAnswer label={q.text} value={v} set={set} suggestion={q.suggested} />;
  }
  return (
    <Card
      n={n}
      text={q.text}
      done={!!v.trim()}
      why={why}
      meta={
        <>
          <span className="qa-topic">
            <TopicIcon /> {label}
          </span>
          {req && (
            <span className="qa-about" title={req.text}>
              About {req.id}: {req.text}
            </span>
          )}
        </>
      }
      assume={
        q.suggested && (
          <>
            Skip it and the AI goes with <b>{q.suggested}</b>.
          </>
        )
      }
    >
      {field}
    </Card>
  );
}

// the flow's inputs, outputs, constraints and secrets as understood so far
function Spec({ s, editSecrets }) {
  const sp = s.spec;
  const [secrets, setSecrets] = useState(null);
  useEffect(() => setSecrets(null), [s.updated]);
  const list = secrets || sp.secrets;
  return (
    <div className="fwz-spec">
      <div>
        <h4>Inputs</h4>
        {sp.inputs.length ? (
          <ul>
            {sp.inputs.map((i) => (
              <li key={i.name}>
                <code className="inline-code" data-nofile>
                  {i.name}
                </code>{" "}
                <span className="muted">
                  {i.type}
                  {i.required ? ", required" : ""}
                  {i.description ? " · " + i.description : ""}
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted">None yet</p>
        )}
      </div>
      <div>
        <h4>Outputs</h4>
        {sp.outputs.length ? (
          <ul>
            {sp.outputs.map((o) => (
              <li key={o.name}>
                <b>{o.name}</b>{" "}
                <span className="muted">
                  {o.type}
                  {o.destination ? " → " + o.destination : ""}
                  {o.description ? " · " + o.description : ""}
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted">None yet</p>
        )}
      </div>
      <div>
        <h4>Constraints</h4>
        {sp.constraints.length ? (
          <ul>
            {sp.constraints.map((c, i) => (
              <li key={i}>{c}</li>
            ))}
          </ul>
        ) : (
          <p className="muted">None yet</p>
        )}
      </div>
      <div>
        <h4>Secrets</h4>
        {list.length ? (
          <ul>
            {list.map((x, i) => (
              <li key={x.name}>
                <code className="inline-code" data-nofile>
                  {x.name}
                </code>{" "}
                <span className="muted">{x.usedBy ? "for " + x.usedBy : ""}</span>
                {editSecrets ? (
                  <select
                    value={x.source || "auto"}
                    aria-label={`Where ${x.name} comes from`}
                    onChange={(e) =>
                      setSecrets(list.map((y, k) => (k === i ? { ...y, source: e.target.value } : y)))
                    }
                  >
                    {SECRET_SOURCES.map(([v, l]) => (
                      <option key={v} value={v}>
                        {l}
                      </option>
                    ))}
                  </select>
                ) : (
                  x.source && (
                    <span className="badge">
                      {SECRET_SOURCES.find(([v]) => v === x.source)?.[1] || x.source}
                    </span>
                  )
                )}
                {x.why && <div className="muted">{x.why}</div>}
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted">None</p>
        )}
        {secrets && (
          <button
            className="btn secondary"
            onClick={() => call("", () => backend.WizardUpdate(s.id, { spec: { ...sp, secrets } }))}
          >
            Save where the secrets come from
          </button>
        )}
        <p className="muted fl-help">
          Secrets are flow inputs of type secret: given to tools only, never to AI steps, and never saved in
          the flow file.
        </p>
      </div>
    </div>
  );
}

// --- 3 plan --------------------------------------------------------------------------

function Plan({ s }) {
  const w = wz();
  const [edit, setEdit] = useState(false);
  const [text, setText] = useState(s.plan || "");
  const [fb, setFb] = useState("");
  const [n, setN] = useState(3);
  useEffect(() => setText(s.plan || ""), [s.updated]);
  if (!s.plan)
    return (
      <>
        <p className="wf-desc">No plan yet.</p>
        <button
          className="btn primary"
          disabled={!!w.busy}
          onClick={() => call("plan", () => backend.WizardPlan(s.id, ""))}
        >
          <Icon.spark /> Write the plan
        </button>
      </>
    );
  const info = s.planInfo || {};
  // The flow's parts: the components when the AI gave them, else its steps.
  const parts = info.components?.length
    ? info.components
    : (info.steps || []).map((x) => ({ name: x, kind: "" }));
  const used = info.tools || [];
  const news = info.newTools || [];
  const risks = info.risks || [];
  return (
    <>
      <header className="qa-head">
        <div>
          <h3>How the flow will work</h3>
          <p className="muted">
            {parts.length ? `${parts.length} part${parts.length === 1 ? "" : "s"}` : "The plan"}
            {used.length ? `, using ${used.length} of your tool${used.length === 1 ? "" : "s"}` : ""}
            {news.length ? `, and ${news.length} tool${news.length === 1 ? "" : "s"} to create first` : ""}.
            Read it, change what you like, then build drafts to try.
          </p>
        </div>
      </header>
      {s.notes?.length > 0 && (
        <div className="fwz-note">
          <Icon.info /> <span>{s.notes.join(" ")}</span>
        </div>
      )}

      {parts.length > 0 && (
        <ol className="fwz-parts" aria-label="The flow's parts">
          {parts.map((c, i) => (
            <li key={i} className="qa-card fwz-part">
              <span className="qa-num" aria-hidden="true">
                {i + 1}
              </span>
              <span className="fwz-part-icon" aria-hidden="true">
                <StepIcon n={partNode(c)} tools={tools()} size={22} />
              </span>
              <div className="qa-card-title">
                <div className="qa-q">{c.name}</div>
                <div className="qa-meta">
                  {c.kind && <span className="qa-topic">{KINDS[c.kind] || c.kind}</span>}
                  {c.tool && <span>{toolRef(c.tool)}</span>}
                  {c.inputs?.length > 0 && <span>Driven by {c.inputs.join(", ")}</span>}
                </div>
                {c.why && <p className="fwz-part-why">{c.why}</p>}
              </div>
            </li>
          ))}
        </ol>
      )}

      {used.length > 0 && (
        <section className="fwz-sum-block">
          <h4>Your tools it uses</h4>
          <div className="fwz-tool-tiles">
            {used.map((t) => (
              <div key={t.name} className="fwz-tool-tile">
                <StepIcon n={{ type: "tool", tool: t.name }} tools={tools()} size={22} />
                <div>
                  <b>{toolRef(t.name)}</b>
                  {t.why && <div className="muted">{t.why}</div>}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {news.length > 0 && (
        <section className="fwz-sum-block">
          <h4>Tools to create first</h4>
          <p className="muted fl-help">
            The project has no tool for these yet. Each is planned for general use, driven by its parameters
            (the request's values are only their defaults). Create them, then build the drafts.
          </p>
          {news.map((t) => (
            <article key={t.name} className="qa-card fwz-newtool">
              <div className="qa-card-head">
                <span className="fwz-part-icon" aria-hidden="true">
                  <Icon.tool />
                </span>
                <div className="qa-card-title">
                  <div className="qa-q">{t.name}</div>
                  <div>{t.desc}</div>
                  {t.params?.length > 0 && (
                    <div className="fwz-params">
                      {t.params.map((p) => (
                        <span key={p.name} className="fwz-param" title={p.desc || ""}>
                          <b>{p.name}</b>
                          {p.required ? "" : "?"} <span className="muted">{p.type || "string"}</span>
                          {p.default ? <span className="muted"> = {p.default}</span> : null}
                        </span>
                      ))}
                    </div>
                  )}
                  {t.output && <div className="muted">Prints: {t.output}</div>}
                </div>
                <button className="btn secondary small" onClick={() => createTool(t)}>
                  <Icon.spark /> Create this tool
                </button>
              </div>
            </article>
          ))}
        </section>
      )}

      {risks.length > 0 && (
        <section className="fwz-risks" aria-label="Watch out for">
          <h4>
            <Icon.warn /> Watch out for
          </h4>
          <ul>
            {risks.map((r, i) => (
              <li key={i}>{r}</li>
            ))}
          </ul>
        </section>
      )}

      <section className="fwz-summary" aria-label="The plan in full">
        <div className="fwz-sum-head">
          <h3>The plan in full</h3>
          {!edit && (
            <button className="btn secondary small" onClick={() => setEdit(true)}>
              <Icon.pencil /> Edit the plan
            </button>
          )}
        </div>
        {edit ? (
          <>
            <textarea
              rows={18}
              className="fwz-plan-edit"
              value={text}
              aria-label="The plan"
              onChange={(e) => setText(e.target.value)}
            />
            <div className="row-actions">
              <button
                className="btn primary"
                disabled={text === s.plan}
                onClick={async () => {
                  await call("", () => backend.WizardUpdate(s.id, { plan: text }));
                  setEdit(false);
                }}
              >
                Save the plan
              </button>
              <button
                className="link"
                onClick={() => {
                  setText(s.plan || "");
                  setEdit(false);
                }}
              >
                Cancel
              </button>
            </div>
          </>
        ) : (
          <ContentView title="Plan" text={s.plan} format="md" />
        )}
        <Spec s={s} editSecrets />
      </section>

      <section className="qa-card fwz-revise" aria-label="Changes to the plan">
        <div className="qa-q">Want changes?</div>
        <textarea
          rows={2}
          value={fb}
          placeholder="e.g. read the token from an environment variable in CI; send the report to the team channel"
          aria-label="Changes to the plan"
          onChange={(e) => setFb(e.target.value)}
        />
        <div>
          <button
            className="btn secondary"
            disabled={!fb.trim() || !!w.busy}
            onClick={() => call("plan", () => backend.WizardPlan(s.id, fb)).then(() => setFb(""))}
          >
            <Icon.spark /> Revise the plan
          </button>
        </div>
      </section>

      <div className="row-actions fwz-actions">
        <button
          className="btn primary"
          disabled={!!w.busy}
          onClick={() => call("drafts", () => backend.WizardDraft(s.id, n, ""))}
        >
          Build draft flows from the plan →
        </button>
        <label className="muted">
          Drafts{" "}
          <select value={n} onChange={(e) => setN(+e.target.value)} aria-label="How many drafts">
            {[1, 2, 3, 4].map((k) => (
              <option key={k}>{k}</option>
            ))}
          </select>
        </label>
      </div>
    </>
  );
}

// the kinds of a plan's parts, in plain words
const KINDS = { tool: "Your tool", "new tool": "Tool to create", step: "Data step", ai: "AI step" };

// partNode: a plan part as a step, for its icon
function partNode(c) {
  if (c.kind === "tool" || c.kind === "new tool" || c.tool) return { type: "tool", tool: c.tool || c.name };
  if (c.kind === "ai") return { type: "ai" };
  return { type: "transform" };
}

// createTool opens Tools › New with the planned tool described, for the AI
// to write (the wizard session stays; come back to it from New flow with AI).
function createTool(t) {
  const ps = (t.params || [])
    .map(
      (p) =>
        `- ${p.name} (${p.type || "string"}${p.required ? ", required" : ", optional"}${p.default ? `, default ${p.default}` : ""}${p.enum?.length ? ", one of " + p.enum.join("/") : ""}): ${p.desc || ""}`,
    )
    .join("\n");
  const prompt =
    `Create the tool "${t.name}": ${t.desc}\n\nMake it general and reusable, driven by these parameters (the defaults are only defaults):\n${ps}` +
    (t.output ? `\n\nIt prints: ${t.output}` : "");
  wz().open = false;
  newTool(false);
  S.tb.prompt = prompt;
  update();
  toast("Describe step filled in from the plan: check it, then Generate tool with AI.");
}

// --- 4 drafts: temporary flows --------------------------------------------------------

function Drafts({ s }) {
  const w = wz();
  const [fb, setFb] = useState("");
  const [showGone, setShowGone] = useState(false);
  const live = s.drafts.filter((d) => !d.discarded);
  const gone = s.drafts.length - live.length;
  const tried = live.filter((d) => d.trial?.ok).length;
  return (
    <>
      <QuestionsHead
        title={
          live.length ? `${live.length} draft${live.length === 1 ? "" : "s"} to try` : "No drafts to try"
        }
        sub={
          <>
            Temporary flows: not in your flows until you apply one.{" "}
            {tried ? `${tried === live.length ? "Each" : tried} was` : "They are"} checked and tried with
            sample data (tools and AI mocked, every other step run for real). Run one for real with your
            inputs, ask for a revision, then apply the one you want.
          </>
        }
      />
      {s.notes?.length > 0 && (
        <div className="fwz-note">
          <Icon.info /> <span>{s.notes.join(" ")}</span>
        </div>
      )}
      {!live.length && gone > 0 && <p className="muted">All the drafts were discarded.</p>}
      {(showGone ? s.drafts : live).length > 0 && (
        <ol className="fwz-drafts" aria-label="Draft flows">
          {lineage(showGone ? s.drafts : live).map((d, i) => (
            <DraftCard key={d.id} n={i + 1} s={s} d={d} />
          ))}
        </ol>
      )}
      {gone > 0 && (
        <div>
          <button className="link" onClick={() => setShowGone(!showGone)}>
            {showGone ? "Hide" : "Show"} discarded drafts ({gone})
          </button>
        </div>
      )}
      <section className="qa-card fwz-revise" aria-label="More drafts">
        <div className="qa-q">Want other drafts?</div>
        <textarea
          rows={2}
          value={fb}
          placeholder="Anything to do differently? e.g. without AI steps; save the report as HTML"
          aria-label="What the new drafts should do differently"
          onChange={(e) => setFb(e.target.value)}
        />
        <div>
          <button
            className="btn secondary"
            disabled={!!w.busy}
            onClick={() => call("drafts", () => backend.WizardDraft(s.id, 2, fb)).then(() => setFb(""))}
          >
            <Icon.spark /> More drafts
          </button>
        </div>
      </section>
    </>
  );
}

// lineage orders drafts as they were made, each with its revisions just
// before it (newest version first), so a draft and its versions stay together
function lineage(drafts) {
  const by = Object.fromEntries(drafts.map((d) => [d.id, d]));
  const root = (d) => {
    let r = d;
    for (let k = 0; r.parent && by[r.parent] && k < 50; k++) r = by[r.parent];
    return r.id;
  };
  const groups = {};
  const order = [];
  for (const d of drafts) {
    const r = root(d);
    if (!groups[r]) {
      groups[r] = [];
      order.push(r);
    }
    groups[r].push(d);
  }
  return order.flatMap((r) => groups[r].slice().sort((a, b) => b.version - a.version));
}

function DraftCard({ n, s, d }) {
  const w = wz();
  const [mode, setMode] = useState(""); // run | revise | apply
  const [fb, setFb] = useState("");
  const [name, setName] = useState(d.flow.name || d.title);
  const errs = (d.issues || []).filter((i) => i.level === "error");
  const parent = d.parent && s.drafts.find((x) => x.id === d.parent);
  const secrets = (d.flow.inputs || []).filter((i) => i.type === "secret");
  return (
    <li
      className={
        "qa-card fwz-draft" +
        (d.applied ? " done applied" : "") +
        (d.discarded ? " discarded" : "") +
        (errs.length || d.trial?.ok === false ? " trouble" : "")
      }
    >
      <div className="qa-card-head">
        <span className="qa-num" aria-hidden="true">
          {d.applied ? <Icon.check /> : n}
        </span>
        <div className="qa-card-title">
          <div className="qa-q">
            {d.title} <span className="muted u-fw-normal">v{d.version}</span>
          </div>
          <div className="qa-meta">
            {d.recommended && d.version === 1 && <span className="qa-tag">Recommended</span>}
            <span className="qa-topic">
              {d.aiSteps ? (
                <>
                  <Icon.spark /> AI in {d.aiSteps} step{d.aiSteps === 1 ? "" : "s"}
                </>
              ) : (
                "No AI"
              )}
            </span>
            {d.trial && (
              <span className={"fwz-state " + (d.trial.ok ? "ok" : "warn")}>
                {d.trial.ok ? "Tried with sample data" : "The trial failed"}
              </span>
            )}
            {errs.length > 0 && (
              <span className="fwz-state warn" title={errs.map((i) => i.message).join("\n")}>
                {errs.length} problem{errs.length === 1 ? "" : "s"}
              </span>
            )}
            {d.applied && <span className="fwz-state ok">Applied</span>}
            {d.discarded && <span>Discarded</span>}
            {parent && (
              <span>
                Revision of {parent.title} v{parent.version}
              </span>
            )}
          </div>
        </div>
      </div>
      <div className="fwz-draft-body">
        <p className="fwz-draft-sum">{d.summary}</p>
        {d.why && <p className="muted">{d.why}</p>}
        {parent && d.feedback && <p className="muted">You asked: “{d.feedback}”</p>}
        <PathChips flow={d.flow} />
        {(d.tools?.length > 0 || secrets.length > 0) && (
          <dl className="fwz-draft-facts">
            {d.tools?.length > 0 && (
              <>
                <dt>Uses</dt>
                <dd className="fwz-params">
                  {d.tools.map((t) => (
                    <code key={t} className="fwz-param" data-nofile>
                      {toolRef(t)}
                    </code>
                  ))}
                </dd>
              </>
            )}
            {secrets.length > 0 && (
              <>
                <dt>Secrets</dt>
                <dd>
                  {secrets
                    .map(
                      (i) =>
                        `${i.label || i.name} (${SECRET_SOURCES.find(([v]) => v === (i.source || "ask"))?.[1]})`,
                    )
                    .join(", ")}
                </dd>
              </>
            )}
          </dl>
        )}
        {d.changes?.length > 0 && d.parent && (
          <ul className="ai-changes">
            {d.changes.map((c, i) => (
              <li key={i}>{c}</li>
            ))}
          </ul>
        )}
        {errs.length > 0 && <div className="banner error">{errs.map((i) => i.message).join(" ")}</div>}
        {d.trial && <TrialReport t={d.trial} />}
        {(d.runs || []).length > 0 && <RunStatus id={d.runs[d.runs.length - 1]} count={d.runs.length} />}
        {!d.discarded && !d.applied && (
          <div className="row-actions">
            <button
              className="btn secondary"
              disabled={!!w.busy || errs.length > 0}
              onClick={() => setMode(mode === "run" ? "" : "run")}
            >
              ▶ Run for real
            </button>
            <button
              className="btn secondary"
              disabled={!!w.busy}
              onClick={() => setMode(mode === "revise" ? "" : "revise")}
            >
              <Icon.spark /> Revise
            </button>
            <button
              className="btn primary"
              disabled={!!w.busy}
              onClick={() => setMode(mode === "apply" ? "" : "apply")}
            >
              Apply…
            </button>
            <button className="link" onClick={() => call("", () => backend.WizardDiscard(s.id, d.id, true))}>
              Discard
            </button>
          </div>
        )}
        {d.discarded && (
          <button className="link" onClick={() => call("", () => backend.WizardDiscard(s.id, d.id, false))}>
            Restore
          </button>
        )}
        {mode === "run" && <RunForm s={s} d={d} done={() => setMode("")} />}
        {mode === "revise" && (
          <div className="fwz-iter fwz-inset">
            <textarea
              rows={2}
              value={fb}
              placeholder="What should change? e.g. it found nothing: the filter is too strict; also save the report"
              aria-label={`What to change in ${d.title}`}
              onChange={(e) => setFb(e.target.value)}
            />
            <small className="muted">
              The AI also gets how its last real run went. The revision is a new draft; this one stays.
            </small>
            <div className="row-actions">
              <button
                className="btn primary"
                disabled={!!w.busy}
                onClick={() =>
                  call("revise", () => backend.WizardRevise(s.id, d.id, fb)).then(() => setMode(""))
                }
              >
                <Icon.spark /> Revise this draft
              </button>
            </div>
          </div>
        )}
        {mode === "apply" && (
          <div className="fwz-iter fwz-inset">
            <label className="field">
              <span className="muted">Name of the flow</span>
              <input value={name} onChange={(e) => setName(e.target.value)} />
            </label>
            {errs.length > 0 && (
              <div className="banner">
                This draft still has {errs.length} problem{errs.length === 1 ? "" : "s"}: it opens in the
                designer, where you can fix {errs.length === 1 ? "it" : "them"} (or revise it here first).
              </div>
            )}
            <small className="muted">
              It is added to your flows and opens in Flows › Designer; the clarified requirements become its
              custom context. The wizard session stays, so you can come back and apply another draft.
            </small>
            <div className="row-actions">
              <button
                className="btn primary"
                disabled={!name.trim()}
                onClick={async () => {
                  try {
                    const st = await backend.WizardApply(s.id, d.id, name);
                    toast(`Added the flow ${st.flow.name}. Check the steps, then Run it.`);
                    wz().open = false;
                    if (fl().dirty) await save();
                    await loadList();
                    await openFlow(st.flow.id);
                  } catch (e) {
                    toast(errMsg(e), "error");
                  }
                }}
              >
                Apply as a new flow
              </button>
            </div>
          </div>
        )}
      </div>
    </li>
  );
}

// RunForm asks for a draft's inputs and runs it for real.
function RunForm({ s, d, done }) {
  const ins = d.flow.inputs || [];
  const [vals, setVals] = useState(() =>
    Object.fromEntries(ins.map((i) => [i.name, d.test?.inputs?.[i.name] ?? i.default ?? ""])),
  );
  const [busy, setBusy] = useState(false);
  return (
    <div className="fwz-iter fwz-inset">
      <small className="muted">
        Runs the draft with your project's tools and the AI (no reviews; you see the steps below). Nothing is
        saved as a flow.
      </small>
      {ins.map((i) => (
        <label key={i.name} className="field">
          <span className="muted">
            {i.label || i.name}
            {i.required ? " *" : ""} <span className="badge">{i.type}</span>
          </span>
          {i.type === "secret" && (i.source || "ask") !== "ask" ? (
            <small className="muted">
              From {SECRET_SOURCES.find(([v]) => v === i.source)?.[1] || i.source}
              {i.env ? ` ($${i.env})` : ""}
            </small>
          ) : i.type === "multiline" ? (
            <textarea
              rows={3}
              value={vals[i.name]}
              onChange={(e) => setVals({ ...vals, [i.name]: e.target.value })}
            />
          ) : i.type === "datetime" ? (
            <DateTimeField
              value={vals[i.name]}
              label={i.label || i.name}
              onChange={(v) => setVals({ ...vals, [i.name]: v })}
            />
          ) : (
            <input
              type={
                i.type === "secret"
                  ? "password"
                  : i.type === "number"
                    ? "number"
                    : i.type === "date"
                      ? "date"
                      : "text"
              }
              value={vals[i.name]}
              onChange={(e) => setVals({ ...vals, [i.name]: e.target.value })}
            />
          )}
        </label>
      ))}
      <div className="row-actions">
        <button
          className="btn primary"
          disabled={busy}
          onClick={async () => {
            setBusy(true);
            try {
              await backend.WizardRunDraft(s.id, d.id, { inputs: vals });
              wz().sess = await backend.WizardLoad(s.id);
              done();
            } catch (e) {
              toast(errMsg(e), "error");
            }
            setBusy(false);
            update();
          }}
        >
          ▶ Run
        </button>
      </div>
    </div>
  );
}

// RunStatus follows a draft's real run: its steps and outputs.
function RunStatus({ id, count }) {
  const [st, setSt] = useState(S.flowRuns?.[id] || null);
  useEffect(() => {
    let stop = false,
      t;
    const tick = async () => {
      const x = await backend.FlowRun(id).catch(() => null);
      if (stop) return;
      if (x) setSt(x);
      if (!x || LIVE.includes(x.status)) t = setTimeout(tick, 900);
    };
    tick();
    return () => {
      stop = true;
      clearTimeout(t);
    };
  }, [id]);
  if (!st) return <p className="muted">Loading the run…</p>;
  return (
    <details className="fwz-run" open={LIVE.includes(st.status) || st.status === "failed"}>
      <summary>
        Real run{count > 1 ? ` (latest of ${count})` : ""}: <Pill s={pill(st.status)} label={st.status} />{" "}
        {st.usage?.durationMs ? <span className="muted">{fmtMs(st.usage.durationMs)}</span> : null}
      </summary>
      {st.error && <div className="banner error">{st.error}</div>}
      <ol className="ai-trial-steps">
        {st.steps
          .filter((x) => x.type !== "start")
          .map((x) => (
            <li key={x.id} className={x.status}>
              <b>{x.title}</b> <span className="muted">{x.status}</span>
              {x.error && <div className="ai-trial-err">{x.error}</div>}
            </li>
          ))}
      </ol>
      {(st.outputs || []).map((o, i) => (
        <ContentView key={i} title={o.title} text={o.content} format={o.format} compact />
      ))}
    </details>
  );
}

// --- 5 apply --------------------------------------------------------------------------

function Applied({ s }) {
  const list = s.applied || [];
  const go = (fn) => () => {
    wz().open = false;
    fn();
  };
  return (
    <>
      <QuestionsHead
        title={
          list.length
            ? `${list.length === 1 ? "One flow" : `${list.length} flows`} added to your flows`
            : "Nothing applied yet"
        }
        sub={
          list.length
            ? "Open one to check its steps, then run it. This session stays, so you can come back and apply another draft."
            : "Choose a draft and apply it: it is added to your flows and opens in the designer."
        }
      />
      {list.length > 0 && (
        <ol className="fwz-drafts" aria-label="Applied flows">
          {list.map((a, i) => {
            const d = s.drafts.find((x) => x.id === a.draft);
            return (
              <li key={i} className="qa-card done">
                <div className="qa-card-head">
                  <span className="qa-num" aria-hidden="true">
                    <Icon.check />
                  </span>
                  <div className="qa-card-title">
                    <div className="qa-q">
                      {(fl().list || []).find((x) => x.id === a.flow)?.name || a.flow}
                    </div>
                    <div className="qa-meta">
                      <span>From the draft {d ? `${d.title} v${d.version}` : a.draft}</span>
                      <time dateTime={a.at}>{new Date(a.at).toLocaleString()}</time>
                    </div>
                  </div>
                </div>
                <div className="fwz-draft-body">
                  {d?.summary && <p>{d.summary}</p>}
                  <div className="row-actions">
                    <button
                      className="btn primary"
                      onClick={go(async () => {
                        await loadList();
                        await openFlow(a.flow);
                      })}
                    >
                      Open the flow
                    </button>
                    {a.chat && (
                      <button
                        className="btn secondary"
                        title={`The Chatflow ${a.chat}: a chat about its results (Flows › Runs)`}
                        onClick={go(() => openFlowRunner(a.chat))}
                      >
                        Chat about its results
                      </button>
                    )}
                    {a.dashboard && (
                      <button
                        className="btn secondary"
                        title={`The dashboard ${a.dashboard} (Flows › Dashboards)`}
                        onClick={go(() =>
                          import("../Dashboards.jsx").then((m) => m.showDashboard(a.dashboard)),
                        )}
                      >
                        Open the dashboard
                      </button>
                    )}
                  </div>
                </div>
              </li>
            );
          })}
        </ol>
      )}
      <div className="row-actions fwz-actions">
        <button
          className="btn secondary"
          onClick={() => {
            wz().view = "drafts";
            update();
          }}
        >
          Back to the drafts
        </button>
      </div>
    </>
  );
}

const SOURCE_KIND = {
  connector: "Connector",
  tool: "Tool",
  kb: "Knowledge",
  file: "File",
  folder: "Folder",
  url: "Page",
  data: "Data",
  skill: "Skill",
};

// IntentChips: how the person wants it to run (the start page's answers),
// and what the conversation it came from used (its sources)
function IntentChips({ i }) {
  const chips = [
    i.often === "many" && ["Runs many times", "Values that change between runs become inputs"],
    i.noAI && ["Works without AI", "Drafts may not use AI steps"],
    i.chat &&
      featureOn("chats") && ["Chat afterwards", "Applying also makes a Chatflow to ask about the results"],
    i.dashboard &&
      featureOn("dashboards") && [
        "On a dashboard",
        "The flow publishes its results, and applying it also makes a dashboard of them",
      ],
    (i.executed || i.conversation) && [
      "What ran in your conversation",
      i.executed
        ? "The AI designer builds on the tools and commands the Start page conversation ran, and what they gave:\n" +
          i.executed
        : "The AI designer read the Start page conversation this came from",
    ],
    ...(i.sources || []).map((x) => [
      SOURCE_KIND[x.kind] + ": " + (x.label || x.value.split("/").pop()),
      x.detail ? "The flow is built on it: " + x.detail : x.value,
    ]),
  ].filter(Boolean);
  return (
    <span className="fwz-intent">
      {chips.map(([l, t]) => (
        <span key={l} className="badge" title={t}>
          {l}
        </span>
      ))}
    </span>
  );
}

// --- what happened behind ----------------------------------------------------------------

function Activity({ s }) {
  const [open, setOpen] = useState({});
  return (
    <aside className="fwz-activity" aria-label="Activity">
      <h4>
        Activity <span className="muted u-fw-normal">{usageText(s.usage)}</span>
      </h4>
      <ol>
        {s.log
          .slice()
          .reverse()
          .map((e, i) => {
            const k = s.log.length - 1 - i;
            return (
              <li key={k} className={e.error ? "bad" : ""}>
                <div>
                  <span className="badge">{e.phase}</span> {e.summary}
                </div>
                <small className="muted">
                  {new Date(e.at).toLocaleTimeString()}
                  {e.durationMs ? " · " + fmtMs(e.durationMs) : ""}
                  {usageText(e.usage) ? " · " + usageText(e.usage) : ""}
                </small>
                {e.error && <div className="ai-trial-err">{e.error}</div>}
                {(e.prompt || e.answer) && (
                  <button className="link" onClick={() => setOpen({ ...open, [k]: !open[k] })}>
                    {open[k] ? "Hide" : "Show"} what was asked and answered
                  </button>
                )}
                {open[k] && (
                  <>
                    {e.prompt && (
                      <details>
                        <summary className="muted">Sent to the AI</summary>
                        <pre className="code guide-pre">{e.prompt}</pre>
                      </details>
                    )}
                    {e.answer && (
                      <details open>
                        <summary className="muted">Its answer</summary>
                        <pre className="code guide-pre">{e.answer}</pre>
                      </details>
                    )}
                  </>
                )}
              </li>
            );
          })}
      </ol>
    </aside>
  );
}
