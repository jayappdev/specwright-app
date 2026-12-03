// The Flow designer's start page: "What's on your mind?"
// (docs/design/2026-12-03-flow-intro.md)
//   a question or a one-time ask   answered here at once, in a small chat
//                                  (Ask AI, with your preferences and memory)
//   work that repeats              three questions — how often, without AI,
//                                  chat afterwards — then the flow wizard
//                                  starts with the answers (intro.js routes)
import { useEffect, useRef } from "react";
import { backend } from "../../backend.js";
import { S, update, toast, errMsg } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { mdRender } from "../../markdown.js";
import { CopyButton } from "../../CopyButton.jsx";
import { continueInPlayground } from "../Playground.jsx";
import { startWizardWith } from "./FlowWizard.jsx";
import { routeOf, intentOf, answerOf, endOf } from "./intro.js";

const EXAMPLES = [
  "What is the difference between a flow and a Chatflow?",
  "Every Monday, list last week's blocking issues by file",
  "Summarise new support tickets as they come in, and let me ask about them",
];

// the page's state survives switching screens
const fi = () => (S.flIntro ||= { text: "", stage: "", turns: [], ans: {}, follow: "", tools: false });

function reset() {
  Object.assign(fi(), { text: "", stage: "", turns: [], ans: {}, follow: "", tools: false });
  update();
}

// ask: one turn of the quick chat, continuing the turns before it
async function ask(q, tools) {
  const x = fi();
  const parents = x.turns.length ? [x.turns[x.turns.length - 1].id] : [];
  try {
    const id = await backend.RunPrompt(q, { tools, interactive: tools, memory: true, parents });
    S.loaded[id] = true;
    S.events[id] ||= [];
    x.turns.push({ q, id });
    x.stage = "answer";
    x.tools = tools;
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
  x.stage = "questions";
  update();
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
        <div className={"fi-asked" + (x.stage === "questions" ? "" : " is-chat")}>
          <span className="fi-asked-text">{x.stage === "questions" ? x.text : ""}</span>
          <button className="link" disabled={busy} onClick={reset}>
            {x.stage === "questions" ? "Start over" : "New question"}
          </button>
        </div>
      )}
      {x.stage === "answer" && <QuickChat busy={busy} />}
      {x.stage === "questions" && <Questions />}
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
    ask(q, x.tools);
  };
  return (
    <div className="fi-chat">
      {x.turns.map((t, i) => (
        <Turn key={t.id} t={t} first={i === 0} />
      ))}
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
          className="btn secondary"
          disabled={busy}
          title="Turn this into a flow that runs again: a few questions first"
          onClick={() => {
            x.text = x.turns[0]?.q || x.text;
            x.ans = { often: "many" };
            x.stage = "questions";
            update();
          }}
        >
          <Icon.workflow /> Make it repeatable
        </button>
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

// --- route 2: work that repeats ----------------------------------------------------------------

function Choice({ name, label, hint, value, options, onChange }) {
  return (
    <fieldset className="fi-q">
      <legend>{label}</legend>
      {hint && <small className="muted">{hint}</small>}
      <div className="fi-opts" role="radiogroup">
        {options.map(([v, l, d]) => (
          <label key={String(v)} className={"fi-opt" + (value === v ? " on" : "")}>
            <input type="radio" name={name} checked={value === v} onChange={() => onChange(v)} />
            <b>{l}</b>
            <span className="muted">{d}</span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}

function Questions() {
  const x = fi(),
    a = x.ans;
  const set = (k, v) => ((x.ans = { ...a, [k]: v }), update());
  const once = a.often === "once";
  const design = () => {
    const req = x.text.trim();
    startWizardWith(req, intentOf(a));
  };
  return (
    <div className="fi-questions">
      <Choice
        name="fi-often"
        label="How often will this run?"
        value={a.often}
        onChange={(v) => set("often", v)}
        options={[
          ["once", "Once, now", "The AI does it now, here"],
          ["many", "Many times", "On demand or on a schedule: it becomes a flow"],
        ]}
      />
      {a.often === "many" && (
        <>
          <Choice
            name="fi-noai"
            label="Should it work when AI is unavailable?"
            hint="Without AI it runs on tools and rules only: offline, the same result every time, no AI cost."
            value={a.noAI ?? false}
            onChange={(v) => set("noAI", v)}
            options={[
              [true, "Yes", "Tools and rules only"],
              [false, "No", "AI can help where it is useful"],
            ]}
          />
          <Choice
            name="fi-chat"
            label="Will you want to chat about the results afterwards?"
            value={a.chat ?? false}
            onChange={(v) => set("chat", v)}
            options={[
              [true, "Yes", "Also make a Chatflow to ask about the results"],
              [false, "No", "The results are enough"],
            ]}
          />
        </>
      )}
      <div className="row-actions">
        {once ? (
          <button className="btn primary" onClick={() => ask(x.text.trim(), true)}>
            <Icon.spark /> Do it now
          </button>
        ) : (
          <button className="btn primary" disabled={!a.often} onClick={design}>
            <Icon.workflow /> Design the flow
          </button>
        )}
        <small className="muted">
          {once
            ? "It may use the project's tools; it asks before it changes anything."
            : a.often
              ? "The flow wizard works out the details with you, then builds drafts to try before anything is saved."
              : "Pick one to go on."}
        </small>
      </div>
    </div>
  );
}
