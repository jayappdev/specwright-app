// The Flow designer's start page: "What's on your mind?"
// (docs/design/2026-12-03-flow-intro.md)
//   a question or a one-time ask   answered here at once, in a small chat
//                                  (Ask AI, with your preferences and memory)
//   work that repeats              "Automate this as a flow": a quick wizard
//                                  (how often, without AI, chat afterwards)
//                                  that starts the flow wizard with the
//                                  answers (intro.js routes)
// It is the Flows section's first tab (Start · Designer · Runs).
import {
  Sources as SourcesMenu,
  uploadFiles as uploadFilesTo,
  prepareConnectors,
} from "../../components/Sources.jsx";
import { Visuals } from "../../components/Visuals.jsx";
import { linkSaved, savedFiles, shownFiles } from "../../lib/activity.js";
import { useEffect, useRef, useState } from "react";
import { backend } from "../../api/backend.js";
import { ModelPicker } from "../../ModelPicker.jsx";
import { PermMode } from "../../components/PermMode.jsx";
import { S, update, toast, errMsg, featureOn } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { useFileDrop } from "../../Attachments.jsx";
import { mdRender } from "../../lib/markdown.js";
import { CopyButton } from "../../CopyButton.jsx";
import { continueInPlayground, toolSteps, toolCalls, asksUser, QUICK_REPLIES } from "../Playground.jsx";
import { Activity, AssistantMark, Choices } from "../../components/Activity.jsx";
import { FlowWizard, wz } from "./FlowWizard.jsx";
import { Automate, openAuto as openAutoOf } from "../../components/AutomateWizard.jsx";
import { SaveKnowledge } from "./SaveKnowledge.jsx";
import { BuildFromChat } from "./BuildFromChat.jsx";
import { FeedbackButtons, FeedbackPanel } from "../../components/AnswerFeedback.jsx";
import { NeedWorkspace } from "../Wizard.jsx";
import { remember, usePromptHistory } from "../../lib/promptHistory.js";
import {
  routeOf,
  answerOf,
  endOf,
  sourcesBlock,
  sourceDirs,
  CLARIFY_RULE,
  signedInBlock,
  signedInDomains,
  knowledgeBrief,
  workOf,
  hasDashboard,
} from "./intro.js";

// the suggestions under the box: the chat ones only in builds with Chats
const examples = () =>
  featureOn("chats")
    ? [
        "What is the difference between a flow and a Chatflow?",
        "Every Monday, list last week's blocking issues by file",
        "Summarise new support tickets as they come in, and let me ask about them",
      ]
    : ["What can a flow do?", "Every Monday, list last week's blocking issues by file"];

// the page's state survives switching screens
const blank = () => ({
  text: "",
  stage: "",
  turns: [],
  ans: {},
  follow: "",
  sent: [], // this conversation's prompts, for Up and Down in the composer
  task: false,
  auto: { open: false, step: 0, req: "" },
  // what the conversation is connected to, kept for every turn
  sources: [],
  prefs: true,
  memory: true,
  guide: true, // the Flow Studio guide (app_guide)
  web: true, // the AI may fetch web pages
  allTools: false, // every approved project tool, not only the connected ones
  model: "", // "" = the app's model
  perm: "reads", // what the AI may do without asking (components/PermMode.jsx)
});
const fi = () => (S.flIntro ||= blank());

// a new question keeps the sources and the switches
function reset() {
  const { sources, prefs, memory, guide, web, allTools, model, perm } = fi();
  S.flIntro = { ...blank(), sources, prefs, memory, guide, web, allTools, model, perm };
  update();
}

const openAuto = (open = true) => openAutoOf(fi(), open);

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
    await prepareConnectors(x.sources);
    // what is not clear is asked as multiple-choice questions (ask_user)
    const id = await backend.RunPrompt(
      q +
        sourcesBlock(x.sources, { guide: x.guide, web: x.web }) +
        (await knowledgeBrief(backend, x.sources, q)) +
        signedInBlock(await signedInDomains(backend)) +
        CLARIFY_RULE,
      {
        tools: task || x.allTools || x.sources.some((s) => s.kind === "tool"),
        interactive: task,
        readDirs: sourceDirs(x.sources),
        model: x.model,
        permissions: x.perm, // core/approvals.go
        web: x.web,
        memory: x.memory,
        noPreferences: !x.prefs,
        work: workOf(x.sources), // core/workrecord.go
        dashboard: hasDashboard(x.sources), // core/dashaiedit.go
        parents,
        ask: q,
        title: q.split("\n")[0].slice(0, 100),
      },
    );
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
  remember(x.sent, t);
  const r = routeOf(t);
  // a build without "Automate this as a flow" answers every request here
  if (r === "answer" || !featureOn("automate")) return ask(t, false);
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
  const busy = x.turns.some((t) => !endOf(S.events[t.id]));
  return (
    <section className={"fi" + (x.stage ? " is-going" : "")} aria-label="What's on your mind">
      <header className="fi-hero">
        <h1
          title={
            S.ghUser?.login
              ? `Signed in to GitHub as ${S.ghUser.login}` +
                (S.ghUser.host && S.ghUser.host !== "github.com" ? ` (${S.ghUser.host})` : "")
              : S.ghUser?.first
                ? "Your name in git's settings"
                : S.ghUser?.why || undefined
          }
        >
          What's on your mind{S.ghUser?.first ? ", " + S.ghUser.first : ""}?
        </h1>
        {!x.stage && (
          <p className="muted">
            Ask something, or describe work you want done. A question gets an answer here; work that repeats
            becomes a flow.
          </p>
        )}
      </header>
      {!x.stage && (
        <>
          <Composer
            big
            value={x.text}
            onChange={(v) => (x.text = v)}
            onSend={go}
            history={x.sent}
            label="What's on your mind"
            placeholder="Ask anything, or describe work: “Every morning, tell me which orders failed overnight”"
          />
          <div className="fi-examples">
            <span className="muted">Try</span>
            {examples().map((e) => (
              <button
                key={e}
                className="fi-chip"
                onClick={() => {
                  x.text = e;
                  update();
                  document.querySelector(".fi-composer textarea")?.focus();
                }}
              >
                {e}
              </button>
            ))}
          </div>
          <nav className="fi-links" aria-label="More in Flows">
            <button className="fi-link-card" onClick={() => ((S.view = "flows"), update())}>
              <Icon.flow />
              <span>
                <b>Your flows</b>
                <small className="muted">The project's flows and samples</small>
              </span>
            </button>
            <button className="fi-link-card" onClick={() => ((S.view = "flowrun"), update())}>
              <Icon.history />
              <span>
                <b>Runs and history</b>
                <small className="muted">Run a flow, see what ran</small>
              </span>
            </button>
          </nav>
        </>
      )}
      {x.stage === "build" && (
        <div className="fi-card fi-request">
          <div className="fi-card-head">
            <span className="fi-card-title">
              <Icon.spark /> Your request
            </span>
            <button className="btn secondary btn-sm" onClick={reset}>
              Start over
            </button>
          </div>
          <p className="fi-request-text">{x.text}</p>
        </div>
      )}
      {x.stage === "answer" && <QuickChat busy={busy} />}
      {x.stage && featureOn("automate") && (
        <Automate
          x={x}
          busy={busy}
          onOnce={(req) => ask(x.turns.length ? "Do it now, here: " + req : req, true)}
        />
      )}
      {x.stage === "answer" && x.turns.length > 0 && featureOn("knowledge") && (
        <>
          <SaveKnowledge x={x} busy={busy} />
          <BuildFromChat x={x} busy={busy} />
        </>
      )}
    </section>
  );
}

// Composer: the message box, with the conversation's sources and Send under it
function Composer({ value, onChange, onSend, label, placeholder, disabled, big, history = [] }) {
  const box = useRef(null),
    [tall, setTall] = useState(false),
    hist = usePromptHistory(history, value, (v) => (onChange(v), update()), box),
    // files dropped from this computer are saved in the project and connected
    drop = useFileDrop(uploadFiles, { disabled, label: "Drop files to connect them to the conversation" });
  // grows with what is typed, up to the CSS max-height, then scrolls. It
  // never shrinks below a height the user dragged it to (the corner
  // handle); an empty box goes back to its own size.
  useEffect(() => {
    const t = box.current;
    if (!t) return;
    if (!value) t.style.height = "";
    else if (t.scrollHeight > t.clientHeight) t.style.height = t.scrollHeight + 2 + "px";
  }, [value]);
  const toggleTall = () => {
    setTall(!tall);
    if (box.current) {
      box.current.style.height = "";
      box.current.focus();
    }
  };
  return (
    <div
      className={"fi-composer" + (big ? " is-big" : "") + (tall ? " is-tall" : "") + drop.className}
      {...drop.props}
    >
      <button
        type="button"
        className="fi-expand"
        onClick={toggleTall}
        aria-pressed={tall}
        aria-label={tall ? "Make the box smaller" : "Make the box larger"}
        title={tall ? "Make the box smaller (Esc)" : "Make the box larger — or drag the bottom-right corner"}
      >
        {tall ? <Icon.collapse /> : <Icon.expand />}
      </button>
      <textarea
        ref={box}
        rows={big ? 4 : 2}
        aria-label={label}
        placeholder={placeholder}
        value={value}
        disabled={disabled}
        onChange={(e) => (hist.onEdit(), onChange(e.target.value), update())}
        onPaste={(e) => {
          // pasted files and images are uploaded and connected
          const files = [...(e.clipboardData?.files || [])];
          if (files.length) {
            e.preventDefault();
            uploadFiles(files);
          }
        }}
        onKeyDown={(e) => {
          if (e.key === "Escape" && tall) {
            e.preventDefault();
            toggleTall();
            return;
          }
          // Up and Down: this conversation's earlier prompts
          if (hist.onKeyDown(e)) return;
          if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            if (!disabled && value.trim()) onSend();
          }
        }}
      />
      <div className="fi-composer-bar">
        <Sources />
        <StartModel />
        <PermMode
          value={fi().perm}
          onChange={(v) => {
            fi().perm = v;
            update();
          }}
        />
        <button
          className="btn primary fi-send"
          disabled={disabled || !value.trim()}
          onClick={onSend}
          aria-label="Send"
          title="Send (Enter; Shift+Enter for a new line)"
        >
          <Icon.send />
        </button>
      </div>
    </div>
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
    remember(x.sent, q);
    ask(q);
  };
  return (
    <div className="fi-card fi-convo">
      <div className="fi-card-head">
        <span className="fi-card-title">
          <Icon.chat /> Conversation
          <small className="muted">
            {x.turns.length} question{x.turns.length === 1 ? "" : "s"}
          </small>
        </span>
        <span className="fi-card-acts">
          {featureOn("askai") && (
            <button
              className="btn secondary btn-sm"
              disabled={!last}
              title="Continue on the Ask AI screen, with this conversation's sources (connectors, knowledge bases, tools…) and what ran: the tools, their inputs and outputs"
              onClick={() =>
                // its sources and switches, and what ran (the tools, their
                // inputs and outputs) go along
                continueInPlayground([last.id], {
                  sources: x.sources,
                  guide: x.guide,
                  web: x.web,
                  model: x.model,
                  perm: x.perm,
                  tools: x.allTools || x.sources.some((s) => s.kind === "tool") || undefined,
                  carry: x.turns.map((t) => t.id),
                  from: "Flows › Start",
                })
              }
            >
              Continue in Ask AI
            </button>
          )}
          <button className="btn secondary btn-sm" disabled={busy} onClick={reset}>
            New question
          </button>
        </span>
      </div>
      <div className="fi-thread">
        {x.turns.map((t, i) => (
          <Turn key={t.id} t={t} last={i === x.turns.length - 1} busy={busy} />
        ))}
      </div>
      <div className="fi-card-foot" ref={end}>
        <Composer
          value={x.follow}
          onChange={(v) => (x.follow = v)}
          onSend={follow}
          history={x.sent}
          disabled={busy}
          label="Ask a follow-up"
          placeholder={busy ? "Answering…" : "Ask a follow-up"}
        />
      </div>
    </div>
  );
}

function Turn({ t, last, busy }) {
  const evs = S.events[t.id] || [];
  const answer = answerOf(evs),
    state = endOf(evs);
  const problem = evs.find((e) => ["error", "budget.exceeded"].includes(e.type));
  return (
    <div className="fi-turn">
      <div className="fi-msg fi-msg-user">
        <div className="fi-msg-bubble">{t.q}</div>
      </div>
      <div className="fi-msg fi-msg-ai">
        <AssistantMark />
        <div className="fi-msg-body" aria-live="polite">
          <div className="fi-msg-meta">
            <b>Flow Studio</b>
            {!state && <span className="muted">{answer ? "writing…" : "working…"}</span>}
          </div>
          <Activity steps={toolSteps(evs, t.id)} />
          {problem && (
            <div className="banner error">{problem.summary || problem.message || "It failed."}</div>
          )}
          {answer ? (
            <>
              <div
                className="rich md"
                dangerouslySetInnerHTML={{ __html: mdRender(linkSaved(answer, savedFiles(toolCalls(evs)))) }}
              />
              {state && <Visuals files={shownFiles(answer, toolCalls(evs))} />}
            </>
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
              <FeedbackButtons runId={t.id} />
            </div>
          )}
          {state && answer && (
            <FeedbackPanel
              runId={t.id}
              question={t.q}
              answer={answer}
              sources={fi().sources}
              from="Flows › Start"
            />
          )}
          {last && state && answer && asksUser(answer) && (
            <Choices choices={QUICK_REPLIES} disabled={busy} onPick={(r) => ask(r)} />
          )}
        </div>
      </div>
    </div>
  );
}

// --- sources: what the conversation is connected to (components/Sources.jsx) ---------------------
const uploadFiles = (files) => uploadFilesTo(fi(), files);
const Sources = () => <SourcesMenu x={fi()} />;

// StartModel: the model this conversation runs on, and the flow wizard
// started from it ("" = the app's model)
const StartModel = () => (
  <ModelPicker
    compact
    label="Model"
    value={fi().model}
    onChange={(v) => {
      fi().model = v;
      update();
    }}
  />
);

// --- route 2: automate it -------------------------------------------------------------------
