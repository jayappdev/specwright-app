// The Flow designer's start page: "What's on your mind?"
// (docs/design/2026-12-03-flow-intro.md)
//   a question or a one-time ask   answered here at once, in a small chat
//                                  (Ask AI, with your preferences and memory)
//   work that repeats              "Automate this as a flow": a quick wizard
//                                  (how often, without AI, chat afterwards)
//                                  that starts the flow wizard with the
//                                  answers (intro.js routes)
// It is the Flows section's first tab (Start · Library · Runs).
import { useEffect, useRef } from "react";
import { backend } from "../../backend.js";
import { S, update, toast, errMsg, refreshExtensions } from "../../store.js";
import { askText } from "../../Dialog.jsx";
import { Icon } from "../../ui.jsx";
import { mdRender } from "../../markdown.js";
import { CopyButton } from "../../CopyButton.jsx";
import { continueInPlayground, openFilePicker } from "../Playground.jsx";
import { FlowWizard, startWizardWith, wz } from "./FlowWizard.jsx";
import { NeedWorkspace } from "../Wizard.jsx";
import { routeOf, intentOf, answerOf, endOf, sourcesBlock, DATA_FILES } from "./intro.js";

const EXAMPLES = [
  "What is the difference between a flow and a Chatflow?",
  "Every Monday, list last week's blocking issues by file",
  "Summarise new support tickets as they come in, and let me ask about them",
];

// the page's state survives switching screens
const blank = () => ({
  text: "",
  stage: "",
  turns: [],
  ans: {},
  follow: "",
  task: false,
  auto: { open: false, step: 0, req: "" },
  // what the conversation is connected to, kept for every turn
  sources: [],
  prefs: true,
  memory: true,
});
const fi = () => (S.flIntro ||= blank());

// a new question keeps the sources and the switches
function reset() {
  const { sources, prefs, memory } = fi();
  S.flIntro = { ...blank(), sources, prefs, memory };
  update();
}

// openAuto: show the quick wizard (from its first question)
function openAuto(open = true) {
  const x = fi();
  x.auto = { open, step: 0, req: x.auto?.req || x.turns[0]?.q || x.text };
  update();
  if (open)
    setTimeout(() => {
      document.querySelector(".fi-auto")?.scrollIntoView({ behavior: "smooth", block: "nearest" });
    }, 60);
}

// ask: one turn of the quick chat, continuing the turns before it. Every
// turn carries the conversation's sources (intro.js sourcesBlock), the
// memory and the preferences, so they stay in context throughout; the AI
// uses its read tools quietly. A task ("Once, now") may also change things
// and asks first.
async function ask(q, task = false) {
  const x = fi();
  task = task || x.task;
  const parents = x.turns.length ? [x.turns[x.turns.length - 1].id] : [];
  try {
    const id = await backend.RunPrompt(q + sourcesBlock(x.sources), {
      tools: task || x.sources.some((s) => s.kind === "tool"),
      interactive: task,
      memory: x.memory,
      noPreferences: !x.prefs,
      parents,
      ask: q,
      title: q.split("\n")[0].slice(0, 100),
    });
    S.loaded[id] = true;
    S.events[id] ||= [];
    x.turns.push({ q, id });
    x.stage = "answer";
    x.task = task;
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

function go() {
  const x = fi(),
    t = x.text.trim();
  if (!t) return;
  const r = routeOf(t);
  if (r === "answer") return ask(t, false);
  x.ans = r === "build" ? { often: "many" } : {};
  x.stage = "build";
  openAuto();
}

// FlowStart: the Start tab
export function FlowStart() {
  if (!S.ws) return <NeedWorkspace what="flows" />;
  return (
    <section className="view fl-lib-view fi-view">
      <FlowIntro />
      {wz().open && <FlowWizard />}
    </section>
  );
}

export function FlowIntro() {
  const x = fi();
  const box = useRef(null);
  const busy = x.turns.some((t) => !endOf(S.events[t.id]));
  return (
    <section className="fi" aria-label="What's on your mind">
      <h1>What's on your mind?</h1>
      <p className="muted">
        Ask something, or describe work you want done. A question gets an answer here; work that repeats
        becomes a flow.
      </p>
      {!x.stage ? (
        <>
          <div className="fi-box">
            <textarea
              ref={box}
              rows={3}
              aria-label="What's on your mind"
              placeholder="e.g. Every morning, tell me which orders failed overnight"
              value={x.text}
              onChange={(e) => ((x.text = e.target.value), update())}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  go();
                }
              }}
            />
            <button className="btn primary" disabled={!x.text.trim()} onClick={go} aria-label="Go">
              <Icon.send />
            </button>
          </div>
          <Sources />
          <div className="fi-examples">
            {EXAMPLES.map((e) => (
              <button
                key={e}
                className="chip"
                onClick={() => {
                  x.text = e;
                  update();
                  box.current?.focus();
                }}
              >
                {e}
              </button>
            ))}
          </div>
        </>
      ) : (
        <div className={"fi-asked" + (x.stage === "build" ? "" : " is-chat")}>
          <span className="fi-asked-text">{x.stage === "build" ? x.text : ""}</span>
          <button className="link" disabled={busy} onClick={reset}>
            {x.stage === "build" ? "Start over" : "New question"}
          </button>
        </div>
      )}
      {x.stage === "answer" && <QuickChat busy={busy} />}
      {x.stage && <Automate busy={busy} />}
      {!x.stage && (
        <nav className="fi-links" aria-label="More in Flows">
          <button className="link" onClick={() => ((S.view = "flows"), update())}>
            <Icon.flow /> Your flows and samples
          </button>
          <button className="link" onClick={() => ((S.view = "flowrun"), update())}>
            <Icon.history /> Runs and history
          </button>
        </nav>
      )}
    </section>
  );
}

// --- route 1: answered at once --------------------------------------------------------------

function QuickChat({ busy }) {
  const x = fi();
  const end = useRef(null);
  const last = x.turns[x.turns.length - 1];
  const n = (S.events[last?.id] || []).length;
  useEffect(() => {
    end.current?.scrollIntoView({ block: "nearest" }); // may return a Promise: not the effect's clean-up
  }, [x.turns.length, n]);
  const follow = () => {
    const q = x.follow.trim();
    if (!q || busy) return;
    x.follow = "";
    ask(q);
  };
  return (
    <div className="fi-chat">
      {x.turns.map((t, i) => (
        <Turn key={t.id} t={t} first={i === 0} />
      ))}
      <Sources />
      <div className="fi-follow">
        <input
          aria-label="Ask a follow-up"
          placeholder={busy ? "Answering…" : "Ask a follow-up"}
          value={x.follow}
          disabled={busy}
          onChange={(e) => ((x.follow = e.target.value), update())}
          onKeyDown={(e) => e.key === "Enter" && !e.nativeEvent.isComposing && follow()}
        />
        <button className="btn secondary" disabled={busy || !x.follow.trim()} onClick={follow}>
          Ask
        </button>
      </div>
      <div className="fi-acts" ref={end}>
        <button
          className="link"
          disabled={!last}
          title="Continue this conversation on the Ask AI screen (tools, files, history)"
          onClick={() => continueInPlayground([last.id])}
        >
          Continue in Ask AI
        </button>
      </div>
    </div>
  );
}

function Turn({ t }) {
  const evs = S.events[t.id] || [];
  const answer = answerOf(evs),
    state = endOf(evs);
  const problem = evs.find((e) => ["error", "budget.exceeded"].includes(e.type));
  const used = toolsUsed(evs);
  return (
    <>
      <div className="chat-msg chat-user">
        <div className="chat-avatar chat-avatar-user" aria-hidden="true">
          <Icon.user />
        </div>
        <div className="chat-bubble">
          <div className="chat-q">{t.q}</div>
        </div>
      </div>
      <div className="chat-msg chat-assistant">
        <div className="chat-avatar chat-avatar-assistant" aria-hidden="true">
          <Icon.spark />
        </div>
        <div className="chat-bubble" aria-live="polite">
          {used && (
            <div className="fi-used muted" title="Tools the AI used for this answer">
              <Icon.tool /> {used}
            </div>
          )}
          {problem && (
            <div className="banner error">{problem.summary || problem.message || "It failed."}</div>
          )}
          {answer ? (
            <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(answer) }} />
          ) : !state ? (
            <span className="chat-typing" aria-label="Thinking">
              <i />
              <i />
              <i />
            </span>
          ) : (
            !problem && <p className="muted">No text answer.</p>
          )}
          {state && answer && (
            <div className="fi-turn-acts">
              <CopyButton text={answer} format="md" />
            </div>
          )}
        </div>
      </div>
    </>
  );
}

// toolsUsed: "query_data ×2 · read_file" for a turn, or ""
function toolsUsed(evs) {
  const n = new Map();
  for (const e of evs)
    if (e.type === "tool.call") {
      const name = String(e.tool || "tool")
        .split("__")
        .pop();
      n.set(name, (n.get(name) || 0) + 1);
    }
  return [...n].map(([k, c]) => (c > 1 ? `${k} ×${c}` : k)).join(" · ");
}

// --- sources: what the conversation is connected to ---------------------------------------------

const SRC_ICON = {
  file: Icon.file,
  folder: Icon.folder,
  url: Icon.link,
  data: Icon.metrics,
  tool: Icon.tool,
};
const srcLabel = (x) =>
  x.kind === "url"
    ? x.value.replace(/^https?:\/\//, "").slice(0, 40)
    : x.value.split("/").slice(-2).join("/");

function addSource(kind, value) {
  const x = fi();
  if (!x.sources.some((s) => s.kind === kind && s.value === value)) x.sources.push({ kind, value });
  update();
}

async function addWebPage() {
  const u = await askText("Connect a web page", {
    message: "The AI fetches it when it helps, for the rest of this conversation.",
    placeholder: "https://…",
    ok: "Connect",
  });
  const v = (u || "").trim();
  if (!v) return;
  if (!/^https?:\/\/\S+$/i.test(v)) return toast("That is not a web address (http:// or https://).", "error");
  addSource("url", v);
}

// Sources: the conversation's sources, kept for every turn: your
// preferences and memory (switches), and the files, folders, databases,
// web pages and project tools connected to it
function Sources() {
  const x = fi();
  useEffect(() => {
    if (S.ws && !S.ws.extensions) refreshExtensions();
  }, [S.ws?.root]);
  const tools = (S.ws?.extensions || []).filter((e) => e.approved || /managed/.test(e.scope || ""));
  const menu = (fn) => (e) => {
    e.currentTarget.closest("details").open = false;
    fn();
  };
  return (
    <div className="fi-sources" aria-label="Sources in this conversation">
      <span className="fi-sources-label" title="Kept in context for the whole conversation">
        Sources
      </span>
      <button
        className={"ctx-chip fi-src-toggle" + (x.prefs ? " on" : "")}
        aria-pressed={x.prefs}
        title={
          x.prefs
            ? "Your preferences are included (click to leave them out)"
            : "Your preferences are left out"
        }
        onClick={() => ((x.prefs = !x.prefs), update())}
      >
        <Icon.user /> Your preferences
      </button>
      <button
        className={"ctx-chip fi-src-toggle" + (x.memory ? " on" : "")}
        aria-pressed={x.memory}
        title={
          x.memory ? "What memory learned in chats is included (click to leave it out)" : "Memory is left out"
        }
        onClick={() => ((x.memory = !x.memory), update())}
      >
        <Icon.book /> Memory
      </button>
      {x.sources.map((s, i) => {
        const I = SRC_ICON[s.kind] || Icon.file;
        return (
          <span key={s.kind + s.value} className="ctx-chip" title={s.value}>
            <I /> <span>{srcLabel(s)}</span>
            <button
              aria-label={"Disconnect " + s.value}
              onClick={() => ((x.sources = x.sources.filter((_, j) => j !== i)), update())}
            >
              <Icon.x />
            </button>
          </span>
        );
      })}
      <details className="pg-add fi-add">
        <summary
          className="link"
          title="Connect files, a database, a web page or a project tool to this conversation"
        >
          <Icon.plus /> Connect
        </summary>
        <div className="pg-add-menu" role="menu">
          <button
            role="menuitem"
            onClick={menu(() => openFilePicker({ onPick: addSource, title: "Connect a file or folder" }))}
          >
            <Icon.folder /> File or folder…
          </button>
          <button
            role="menuitem"
            onClick={menu(() =>
              openFilePicker({
                onPick: (_, f) => addSource("data", f),
                only: DATA_FILES,
                title: "Connect a database",
                message:
                  "An SQLite file, or CSV, TSV or JSON files (a folder for several). The AI queries them read-only.",
              }),
            )}
          >
            <Icon.metrics /> Database or data files…
          </button>
          <button role="menuitem" onClick={menu(addWebPage)}>
            <Icon.link /> Web page…
          </button>
          <div className="fi-add-group muted">Project tools</div>
          {tools.length ? (
            tools.slice(0, 12).map((t) => (
              <button
                key={t.name}
                role="menuitem"
                title={t.desc}
                onClick={menu(() => addSource("tool", t.name))}
              >
                <Icon.tool /> {t.name}
              </button>
            ))
          ) : (
            <div className="fi-add-group muted">
              None yet: make one on the Tools screen (an API, a database…)
            </div>
          )}
        </div>
      </details>
    </div>
  );
}

// --- route 2: automate it -------------------------------------------------------------------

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

function Automate({ busy }) {
  const x = fi(),
    au = x.auto || {};
  const open = !!au.open;
  return (
    <section className={"fi-auto" + (open ? " is-open" : "")} aria-label="Automate this as a flow">
      <button
        className="fi-auto-head"
        aria-expanded={open}
        disabled={busy && !open}
        onClick={() => openAuto(!open)}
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
      {open && <QuickWizard />}
    </section>
  );
}

function QuickWizard() {
  const x = fi(),
    au = x.auto,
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
      const req = (au.req || x.text).trim();
      ask(x.turns.length ? "Do it now, here: " + req : req, true);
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
            </ul>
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
            onClick={() => startWizardWith(req.trim(), intentOf({ ...a, often: "many" }))}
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
