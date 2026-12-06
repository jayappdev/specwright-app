// The Flow designer's start page: "What's on your mind?"
// (docs/design/2026-12-03-flow-intro.md)
//   a question or a one-time ask   answered here at once, in a small chat
//                                  (Ask AI, with your preferences and memory)
//   work that repeats              "Automate this as a flow": a quick wizard
//                                  (how often, without AI, chat afterwards)
//                                  that starts the flow wizard with the
//                                  answers (intro.js routes)
// It is the Flows section's first tab (Start · Library · Runs).
import { openConnectTool } from "../../components/ConnectTool.jsx";
import { Visuals } from "../../components/Visuals.jsx";
import { linkSaved, savedFiles } from "../../activity.js";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { backend } from "../../backend.js";
import { S, update, toast, errMsg, refreshExtensions } from "../../store.js";
import { askText } from "../../Dialog.jsx";
import { attachBlob } from "../../Attachments.jsx";
import { Icon } from "../../ui.jsx";
import { mdRender } from "../../markdown.js";
import { CopyButton } from "../../CopyButton.jsx";
import {
  continueInPlayground,
  openFilePicker,
  toolSteps,
  toolCalls,
  asksUser,
  QUICK_REPLIES,
} from "../Playground.jsx";
import { Activity, AssistantMark, Choices } from "../../components/Activity.jsx";
import { FlowWizard, startWizardWith, wz } from "./FlowWizard.jsx";
import { NeedWorkspace } from "../Wizard.jsx";
import { routeOf, intentOf, answerOf, endOf, sourcesBlock, DATA_FILES } from "./intro.js";
import { groupByCategory } from "../../toolCategories.js";
import { loadToolCats } from "../tools/Finder.jsx";
import { loadKnowledge } from "../Knowledge.jsx";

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
  guide: true, // the FlowWright guide (app_guide)
  web: true, // the AI may fetch web pages
  allTools: false, // every approved project tool, not only the connected ones
});
const fi = () => (S.flIntro ||= blank());

// a new question keeps the sources and the switches
function reset() {
  const { sources, prefs, memory, guide, web, allTools } = fi();
  S.flIntro = { ...blank(), sources, prefs, memory, guide, web, allTools };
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
    // the connectors' connections and credentials, checked (and asked for)
    // before the AI starts: one that is not ready is said so to the AI
    const conns = x.sources.filter((s) => s.kind === "connector");
    if (conns.length) {
      const cks = (await backend.PrepareConnectors?.(conns.map((s) => s.value)).catch(() => null)) || [];
      for (const s of conns) {
        const ck = cks.find((c) => c.id === s.value);
        s.notReady = ck && !ck.ready ? ck.note : "";
      }
      const bad = conns.filter((s) => s.notReady);
      if (bad.length) toast(bad.map((s) => `${s.label || s.value}: ${s.notReady}`).join(" · "), "error");
    }
    const id = await backend.RunPrompt(q + sourcesBlock(x.sources, { guide: x.guide, web: x.web }), {
      tools: task || x.allTools || x.sources.some((s) => s.kind === "tool"),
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
  const busy = x.turns.some((t) => !endOf(S.events[t.id]));
  return (
    <section className={"fi" + (x.stage ? " is-going" : "")} aria-label="What's on your mind">
      <header className="fi-hero">
        <h1>What's on your mind?</h1>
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
            label="What's on your mind"
            placeholder="Ask anything, or describe work: “Every morning, tell me which orders failed overnight”"
          />
          <div className="fi-examples">
            <span className="muted">Try</span>
            {EXAMPLES.map((e) => (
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
      {x.stage && <Automate busy={busy} />}
    </section>
  );
}

// Composer: the message box, with the conversation's sources and Send under it
function Composer({ value, onChange, onSend, label, placeholder, disabled, big }) {
  return (
    <div className={"fi-composer" + (big ? " is-big" : "")}>
      <textarea
        rows={big ? 3 : 1}
        aria-label={label}
        placeholder={placeholder}
        value={value}
        disabled={disabled}
        onChange={(e) => (onChange(e.target.value), update())}
        onPaste={(e) => {
          // pasted files and images are uploaded and connected
          const files = [...(e.clipboardData?.files || [])];
          if (files.length) {
            e.preventDefault();
            uploadFiles(files);
          }
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            if (!disabled && value.trim()) onSend();
          }
        }}
      />
      <div className="fi-composer-bar">
        <Sources />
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
          <button
            className="btn secondary btn-sm"
            disabled={!last}
            title="Continue this conversation on the Ask AI screen (tools, files, history)"
            onClick={() => continueInPlayground([last.id])}
          >
            Continue in Ask AI
          </button>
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
            <b>FlowWright</b>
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
              {state && <Visuals files={savedFiles(toolCalls(evs))} />}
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
            </div>
          )}
          {last && state && answer && asksUser(answer) && (
            <Choices choices={QUICK_REPLIES} disabled={busy} onPick={(r) => ask(r)} />
          )}
        </div>
      </div>
    </div>
  );
}

// --- sources: what the conversation is connected to ---------------------------------------------

const SRC_ICON = {
  file: Icon.file,
  folder: Icon.folder,
  url: Icon.link,
  data: Icon.metrics,
  tool: Icon.tool,
  kb: Icon.book,
  connector: Icon.tool,
  skill: Icon.spark,
};
const srcLabel = (x) =>
  x.label ||
  (x.kind === "url"
    ? x.value.replace(/^https?:\/\//, "").slice(0, 40)
    : x.value.split("/").slice(-2).join("/"));

// extra: more about it for the AI (a connector's desc and dynamic)
function addSource(kind, value, label, args, extra) {
  const x = fi();
  const had = x.sources.find((s) => s.kind === kind && s.value === value);
  if (had) {
    if (args) had.args = args;
  } else x.sources.push({ kind, value, ...(label ? { label } : {}), ...(args ? { args } : {}), ...extra });
  update();
}

// connectTool: a project tool's parameters and credentials (the Connect
// dialog), then the tool as a source — and its data, fetched now
function connectTool(name) {
  const had = fi().sources.find((s) => s.kind === "tool" && s.value === name);
  openConnectTool(name, {
    mode: "chat",
    args: had?.args,
    onDone: ({ args, data }) => {
      addSource("tool", name, null, args);
      if (data) addSource(data.kind, data.path, name + " data");
    },
  });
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

// uploadFiles: files from this computer, saved in the project
// (.codegen/attachments) and connected as files
async function uploadFiles(files) {
  const tmp = [];
  for (const f of [...files]) {
    const a = await attachBlob(tmp, f);
    if (a?.path) addSource("file", a.path, a.name);
  }
}

// the switches: [state key, icon, label, what it does, default]
const SWITCHES = [
  ["guide", Icon.book, "FlowWright guide", "Answer questions about the app from its guide", true],
  ["prefs", Icon.user, "Your preferences", "How you like answers (Settings › Your preferences)", true],
  ["memory", Icon.history, "Memory", "What chats have learned", true],
  ["web", Icon.search, "Web access", "Fetch web pages when it helps", true],
  ["allTools", Icon.pkg, "All project tools", "Let the AI pick any approved tool", false],
];

// Sources: the + menu (add files, web pages, folders, databases and tools;
// switches for the guide, preferences, memory, web and tools) and chips for
// what is connected, or switched away from its default
function Sources() {
  const x = fi();
  const [open, setOpen] = useState(false);
  const [toolsOpen, setToolsOpen] = useState(false);
  const [sub, setSub] = useState(""); // the open list: kb | skill
  const wrap = useRef(null),
    upload = useRef(null);
  useEffect(() => {
    if (S.ws && !S.ws.extensions) refreshExtensions();
    if (S.ws && !S.toolCats) loadToolCats();
  }, [S.ws?.root]);
  // the knowledge bases and skills to connect, when the menu opens
  useEffect(() => {
    if (!open || !S.ws) return;
    loadKnowledge();
    backend
      .Libraries?.()
      .then((l) => ((S.knSkills = (l || []).filter((x) => x.kind === "skill")), update()))
      .catch(() => {});
  }, [open]);
  // closes on a click outside, or Escape
  useEffect(() => {
    if (!open) return;
    const close = (e) => {
      if (e.type === "keydown" ? e.key === "Escape" : !wrap.current?.contains(e.target)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", close);
    };
  }, [open]);
  // open where there is room: right or left, below or above, and no
  // taller than the space it has (it scrolls)
  useLayoutEffect(() => {
    const w = wrap.current,
      m = w?.querySelector(".fi-add-menu");
    if (!open || !m) return;
    w.classList.remove("to-left", "to-top", "to-bottom");
    m.style.maxHeight = "";
    if (m.getBoundingClientRect().right > window.innerWidth - 8) w.classList.add("to-left");
    const b = w.getBoundingClientRect(),
      below = window.innerHeight - b.bottom - 16,
      above = b.top - 16,
      need = m.scrollHeight;
    const up = need > below && above > below;
    w.classList.add(up ? "to-top" : "to-bottom");
    m.style.maxHeight = Math.max(160, Math.min(need, up ? above : below)) + "px";
  }, [open, toolsOpen, sub]);
  const tools = (S.ws?.extensions || []).filter((e) => e.approved || /managed/.test(e.scope || ""));
  const act = (fn) => () => {
    setOpen(false);
    fn();
  };
  const off = SWITCHES.filter(([k, , , , def]) => !!x[k] !== def);
  return (
    <div className="fi-sources" aria-label="Context of this conversation">
      <div className={"fi-add" + (open ? " is-open" : "")} ref={wrap}>
        <button
          className="fi-plus"
          aria-haspopup="menu"
          aria-expanded={open}
          title="Add context: files, web pages, folders, databases, tools"
          onClick={() => setOpen(!open)}
        >
          <Icon.plus />
        </button>
        <input
          ref={upload}
          type="file"
          multiple
          hidden
          onChange={(e) => {
            const f = e.target.files;
            e.target.value = "";
            if (f?.length) uploadFiles(f);
          }}
        />
        {open && (
          <div className="fi-add-menu" role="menu" aria-label="Add context">
            <button role="menuitem" onClick={act(() => upload.current?.click())}>
              <Icon.clip /> Upload files
            </button>
            <button role="menuitem" onClick={act(addWebPage)}>
              <Icon.link /> Web page…
            </button>
            <hr />
            <button
              role="menuitem"
              onClick={act(() =>
                openFilePicker({ onPick: addSource, title: "Connect a project file or folder" }),
              )}
            >
              <Icon.folder /> Project files or folders…
            </button>
            <button
              role="menuitem"
              onClick={act(() =>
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
            <button role="menuitem" aria-expanded={toolsOpen} onClick={() => setToolsOpen(!toolsOpen)}>
              <Icon.tool /> Project tools
              <span className={"fi-menu-chev" + (toolsOpen ? " on" : "")} aria-hidden="true">
                ›
              </span>
            </button>
            {toolsOpen && (
              <div className="fi-menu-sub" role="group" aria-label="Project tools">
                {tools.length ? (
                  groupByCategory(tools, S.toolCats, (t) => t.name).map(([c, list]) => (
                    <div key={c.id} className="fi-menu-cat">
                      <small title={c.desc}>{c.label}</small>
                      {list.slice(0, 12).map((t) => (
                        <button
                          key={t.name}
                          role="menuitemcheckbox"
                          aria-checked={x.sources.some((s) => s.kind === "tool" && s.value === t.name)}
                          title={t.desc}
                          onClick={act(() => connectTool(t.name))}
                        >
                          {t.name}
                        </button>
                      ))}
                    </div>
                  ))
                ) : (
                  <p className="muted">None yet: make one on the Tools screen (an API, a database…).</p>
                )}
              </div>
            )}
            <button
              role="menuitem"
              aria-expanded={sub === "kb"}
              onClick={() => setSub(sub === "kb" ? "" : "kb")}
            >
              <Icon.book /> Knowledge bases
              <span className={"fi-menu-chev" + (sub === "kb" ? " on" : "")} aria-hidden="true">
                ›
              </span>
            </button>
            {sub === "kb" && (
              <div className="fi-menu-sub" role="group" aria-label="Knowledge bases">
                {(S.kn?.list || [])
                  .filter((kb) => kb.indexed)
                  .map((kb) => (
                    <button
                      key={kb.id}
                      role="menuitemcheckbox"
                      aria-checked={x.sources.some((s) => s.kind === "kb" && s.value === kb.id)}
                      title={kb.desc}
                      onClick={act(() => addSource("kb", kb.id, kb.name))}
                    >
                      {kb.name}
                    </button>
                  ))}
                {!(S.kn?.list || []).some((kb) => kb.indexed) && <p className="muted">None indexed yet.</p>}
                <button onClick={act(() => ((S.view = "knowledge"), update()))}>Manage knowledge…</button>
              </div>
            )}
            <button
              role="menuitem"
              aria-expanded={sub === "conn"}
              onClick={() => setSub(sub === "conn" ? "" : "conn")}
            >
              <Icon.tool /> Connectors
              <span className={"fi-menu-chev" + (sub === "conn" ? " on" : "")} aria-hidden="true">
                ›
              </span>
            </button>
            {sub === "conn" && (
              <div className="fi-menu-sub" role="group" aria-label="Connectors">
                {(S.connectors || []).map((c) => (
                  <button
                    key={c.id}
                    role="menuitemcheckbox"
                    aria-checked={x.sources.some((s) => s.kind === "connector" && s.value === c.id)}
                    title={c.desc}
                    onClick={act(() =>
                      addSource("connector", c.id, c.name, null, { desc: c.desc, dynamic: c.dynamic }),
                    )}
                  >
                    {c.name}
                  </button>
                ))}
                {!(S.connectors || []).length && <p className="muted">None yet.</p>}
                <button onClick={act(() => ((S.view = "knowledge"), update()))}>Manage connectors…</button>
              </div>
            )}
            <button
              role="menuitem"
              aria-expanded={sub === "skill"}
              onClick={() => setSub(sub === "skill" ? "" : "skill")}
            >
              <Icon.spark /> Skills
              <span className={"fi-menu-chev" + (sub === "skill" ? " on" : "")} aria-hidden="true">
                ›
              </span>
            </button>
            {sub === "skill" && (
              <div className="fi-menu-sub" role="group" aria-label="Skills">
                {(S.knSkills || []).map((sk) => (
                  <button
                    key={sk.path}
                    role="menuitemcheckbox"
                    aria-checked={x.sources.some((s) => s.kind === "skill" && s.value === sk.path)}
                    title={sk.note || sk.path}
                    onClick={act(() => addSource("skill", sk.path, sk.name))}
                  >
                    {sk.name}
                  </button>
                ))}
                {!(S.knSkills || []).length && <p className="muted">No skills yet.</p>}
              </div>
            )}
            <hr />
            {SWITCHES.map(([k, I, label, hint]) => (
              <label key={k} className="fi-menu-switch" title={hint}>
                <I />
                <span>{label}</span>
                <input
                  type="checkbox"
                  role="switch"
                  checked={!!x[k]}
                  onChange={(e) => ((x[k] = e.target.checked), update())}
                />
                <i className="fi-toggle" aria-hidden="true" />
              </label>
            ))}
          </div>
        )}
      </div>
      {x.sources.map((s, i) => {
        const I = SRC_ICON[s.kind] || Icon.file;
        return (
          <span key={s.kind + s.value} className="fi-src" title={s.value}>
            <I /> <span>{srcLabel(s)}</span>
            <button
              aria-label={"Remove " + srcLabel(s)}
              onClick={() => ((x.sources = x.sources.filter((_, j) => j !== i)), update())}
            >
              <Icon.x />
            </button>
          </span>
        );
      })}
      {off.map(([k, I, label, , def]) => (
        <button
          key={k}
          className="fi-src fi-src-off"
          title={(def ? label + " is off" : label + " is on") + " (click to undo)"}
          onClick={() => ((x[k] = def), update())}
        >
          <I /> {def ? "No " + label.toLowerCase().replace("flowwright ", "") : label}
        </button>
      ))}
    </div>
  );
}

// --- route 2: automate it -------------------------------------------------------------------

// the sources a flow can be built on (the guide is about the app, not data)
const usedSources = (x) => (x.sources || []).filter((s) => s.kind !== "guide");

// automateContext: what the AI flow designer is given from this
// conversation (core flowintent.go): its sources (connectors, tools with
// their arguments, knowledge bases, files, pages, skills) and its runs, from
// which the app takes what ran (tools, commands, their outputs), not the
// conversation's text
function automateContext(x) {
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
              startWizardWith(req.trim(), {
                ...intentOf({ ...a, often: "many" }),
                ...automateContext(x),
              })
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
