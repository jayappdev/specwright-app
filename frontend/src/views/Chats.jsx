// Chats: talk with Chatflows (docs/design/2026-11-24-chatflows.md).
// Three columns: the Chatflows and their sessions | the conversation |
// the session panel (setup, inputs, variables, data, what it can run,
// budget). Answers stream; the steps the chat ran show as chips whose
// results open in the content viewer (tables, charts with Export PNG);
// charts show at once. Files can be attached; suggested follow-ups and
// /refresh, /data and /steps work in the message box.
import { ChatConnectors } from "../components/ChatConnectors.jsx";
import { ChatSkills } from "../components/ChatSkills.jsx";
import { HideListButton, ListRail, listHidden } from "../components/ListPane.jsx";
import { Activity, AssistantMark, Choices } from "../components/Activity.jsx";
import { Pager, FilterChips, countBy, pageGroups } from "../Pager.jsx";
import { useEffect, useRef, useState } from "react";
import { ContentView, chartOf, RenderPreview } from "../ContentView.jsx";
import { FileLink } from "../FileLinks.jsx";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg, setChatListener } from "../store.js";
import { Icon, ListHead, Skeleton, EmptyState, Crumbs } from "../ui.jsx";
import { useFileDrop } from "../Attachments.jsx";
import { mdRender } from "../lib/markdown.js";
import { ago } from "../lib/time.js";
import { NeedWorkspace } from "./Wizard.jsx";
import { usePromptHistory } from "../lib/promptHistory.js";
import { agentLabel } from "./Setup.jsx";
import { confirmDialog, askText } from "../Dialog.jsx";
import { openRunnerWindow, showFlowRun } from "./flowrun/model.jsx";
import { MessageUsage, SessionUsage, UsageDialog } from "./ChatUsage.jsx";
import {
  ContextPanel,
  ContextMeter,
  PanelToggle,
  contextShown,
  showContext,
} from "../components/ContextPanel.jsx";
import { contextWindow } from "./askai.js";
import {
  useMemoryHints,
  RecentArgs,
  RememberChips,
  MemorySection,
  memoryNote,
  forgetMatching,
  starters,
  OpenQuestions,
  useRecipeMatch,
  RecipeOffer,
  makeFlowFromRecipe,
} from "./chatMemory.jsx";

const cs = () =>
  (S.chat ||= {
    flows: null, // ChatflowInfo[]
    sessions: [], // every Chatflow's sessions
    sel: null, // { flow, id }
    starting: "", // a Chatflow whose start form is open
    inputs: {},
    messages: {}, // "<flow>/<id>" → Message[]
    live: {}, // "<flow>/<id>" → the answer being written
    liveSteps: {}, // "<flow>/<id>" → the steps run for it so far
    open: {}, // chips shown open: "<flow>/<id>/<message>/<n>" → true
    results: {}, // a step's result by "<flow>/<id>/<data name>"
    attach: {}, // "<flow>/<id>" → files attached to the next message [{name, data}]
    notes: {}, // "<flow>/<id>" → answers to /data, /steps, /help (not saved)
    archived: false, // archived sessions are listed too
    preview: null, // { title, text }: a data item shown over the screen
    draft: "",
    recipeOff: {}, // "<flow>/<id>" → the saved query whose offer was turned down there
  });
const keyOf = (s) => s.flow + "/" + s.id;

export async function loadChats() {
  const c = cs();
  try {
    c.flows = (await backend.Chatflows()) || [];
    c.sessions = (await backend.ChatSessions("")) || [];
  } catch (e) {
    c.flows = [];
    toast(errMsg(e), "error");
  }
  update();
}

async function loadMessages(flow, id) {
  const c = cs();
  try {
    c.messages[flow + "/" + id] = (await backend.ChatMessages(flow, id)) || [];
  } catch (e) {
    toast(errMsg(e), "error");
  }
  update();
}

// openChatSession shows a session on the Chats screen (from a run of its setup)
export async function openChatSession(flow, id) {
  const c = cs();
  S.view = "chats";
  c.starting = "";
  c.setupFailed = null;
  update();
  if (!c.sessions.some((x) => x.flow === flow && x.id === id)) await loadChats();
  select(flow, id);
}

function select(flow, id) {
  const c = cs();
  c.sel = { flow, id };
  c.starting = "";
  loadMessages(flow, id);
}

// a session's actions: rename, export, archive or restore, delete
async function renameSession(x) {
  const title = await askText("Rename the session", { value: x.title || "", ok: "Rename" });
  if (!title?.trim()) return;
  try {
    Object.assign(x, await backend.RenameChatSession(x.flow, x.id, title));
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}
async function exportSession(x) {
  try {
    const p = await backend.ExportChatSession(x.flow, x.id);
    toast("Saved as " + p, "info", { label: "Show in folder", run: () => backend.RevealPath(p) });
  } catch (e) {
    toast(errMsg(e), "error");
  }
}
async function archiveSession(x) {
  try {
    Object.assign(x, await backend.ArchiveChatSession(x.flow, x.id, !x.archived));
    const c = cs();
    if (x.archived && c.sel?.id === x.id && !c.archived) c.sel = null;
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}
async function deleteSession(x) {
  if (
    !(await confirmDialog(
      `“${x.title || "New session"}”, its messages and data are deleted from the project. This cannot be undone.`,
      {
        title: "Delete the session?",
        ok: "Delete",
        danger: true,
      },
    ))
  )
    return;
  try {
    await backend.DeleteChatSession(x.flow, x.id);
    const c = cs();
    c.sessions = c.sessions.filter((y) => !(y.flow === x.flow && y.id === x.id));
    if (c.sel?.id === x.id) c.sel = null;
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// hub events: a session changed, an answer is being written or was saved
setChatListener((e) => onChatEvent(e));
export function onChatEvent(e) {
  const c = S.chat;
  if (!c) return;
  const k = e.flow + "/" + e.session;
  if (e.type === "chat.step") {
    // a step the chat runs: a chip while it runs, its result when done
    const runs = (c.liveSteps[k] ||= []);
    const i = runs.findIndex((r) => r.tool === e.tool && r.status === "running");
    const r = {
      tool: e.tool,
      title: e.title,
      status: e.status,
      durationMs: e.durationMs,
      error: e.error,
      data: e.data,
    };
    if (i >= 0) runs[i] = r;
    else runs.push(r);
    update();
    return;
  }
  if (e.type === "chat.text") {
    c.live[k] = (c.live[k] ? c.live[k] + "\n\n" : "") + (e.text || "");
    update();
    return;
  }
  if (e.type === "chat.message") {
    delete c.live[k];
    delete c.liveSteps[k];
    loadMessages(e.flow, e.session);
  }
  if (e.type === "chat.session" && e.status === "removed") {
    // its first setup failed: no session; the run shows why
    c.sessions = c.sessions.filter((x) => !(x.flow === e.flow && x.id === e.session));
    if (c.sel?.flow === e.flow && c.sel?.id === e.session) {
      c.sel = null;
      c.setupFailed = { flow: e.flow, run: e.run, error: e.error };
    }
    update();
    return;
  }
  backend
    .ChatSession(e.flow, e.session)
    .then((s) => {
      const i = c.sessions.findIndex((x) => x.flow === s.flow && x.id === s.id);
      if (i >= 0) c.sessions[i] = s;
      else c.sessions.unshift(s);
      update();
    })
    .catch(() => {});
}

function StartForm({ f }) {
  const c = cs();
  const hints = useMemoryHints(f.id);
  const set = (k, v) => {
    c.inputs[k] = v;
    update();
  };
  const start = async () => {
    try {
      const s = await backend.StartChatSession(f.id, { ...c.inputs });
      c.sessions.unshift(s);
      c.inputs = {};
      select(s.flow, s.id);
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <div className="chat-start card">
      <h2>{f.name}</h2>
      {f.desc && <p className="wf-desc">{f.desc}</p>}
      {f.issues?.length > 0 && (
        <div className="banner error">Fix the Chatflow in Flows › Designer first: {f.issues.join(" ")}</div>
      )}
      <RecentArgs
        hints={hints}
        onPick={(a) => {
          c.inputs = { ...c.inputs, ...a };
          update();
        }}
      />
      {f.inputs.map((i) => {
        const v = c.inputs[i.name] ?? i.default ?? "";
        const label = (
          <span>
            <b>{i.label || i.name}</b>
            {i.required && <span className="err-text"> *</span>}
            {i.description && <small className="muted"> · {i.description}</small>}
          </span>
        );
        let field;
        if (i.type === "multiline")
          field = <textarea rows={4} value={v} onChange={(e) => set(i.name, e.target.value)} />;
        else if (i.type === "choice")
          field = (
            <select value={v} onChange={(e) => set(i.name, e.target.value)}>
              <option value="">—</option>
              {(i.options || []).map((o) => (
                <option key={o}>{o}</option>
              ))}
            </select>
          );
        else if (i.type === "boolean")
          field = (
            <input
              type="checkbox"
              checked={v === "true"}
              onChange={(e) => set(i.name, e.target.checked ? "true" : "false")}
            />
          );
        else
          field = (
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
              value={v}
              placeholder={i.type === "secret" ? "Kept for this session only" : ""}
              onChange={(e) => set(i.name, e.target.value)}
            />
          );
        return (
          <label key={i.name} className="field">
            {label}
            {field}
          </label>
        );
      })}
      <div className="muted chat-start-what">
        {f.setup.length > 0 ? (
          <>
            Starting runs the setup once: <b>{f.setup.join(", ")}</b>. Then ask anything.
          </>
        ) : (
          "Nothing to set up: the chat opens at once."
        )}
        {f.secrets?.length > 0 && (
          <> It uses the secrets {f.secrets.join(", ")} (asked for once if needed).</>
        )}
      </div>
      <div className="row-actions">
        <button className="btn secondary" onClick={() => ((c.starting = ""), update())}>
          Cancel
        </button>
        <button className="btn primary" disabled={f.issues?.length > 0} onClick={start}>
          Start the session
        </button>
      </div>
    </div>
  );
}

// result reads a step's result once (kept for the screen's life)
function useResult(s, name) {
  const c = cs(),
    rk = keyOf(s) + "/" + name;
  useEffect(() => {
    if (!name || c.results[rk] !== undefined) return;
    c.results[rk] = null;
    backend
      .ChatData(s.flow, s.id, name)
      .then((t) => {
        c.results[rk] = t;
        update();
      })
      .catch(() => {});
  }, [rk]);
  return name ? c.results[rk] : undefined;
}

// a chat step's kind, for its icon (activity.js)
const stepKind = (r) =>
  /query|sql/i.test(r.title || "") || r.args?.sql
    ? "data"
    : /search/i.test(r.title || "")
      ? "search"
      : /chart|table|dashboard|presentation/i.test(r.title || "")
        ? "chart"
        : "tool";

// chatSteps: the steps a chat ran, as Activity steps (components/Activity.jsx)
function chatSteps(steps, s, k) {
  return (steps || []).map((r, i) => ({
    key: i,
    kind: stepKind(r),
    title: r.title || "a step",
    state: r.status === "running" ? "running" : r.error ? "failed" : "ok",
    note: r.durationMs ? (r.durationMs / 1000).toFixed(1) + " s" : "",
    detail: () => <StepBody r={r} s={s} />,
  }));
}

// StepBody: what a step got (its fields, its SQL) and gave (a table, a
// chart, text), and the files it saved
function StepBody({ r, s }) {
  const result = useResult(s, r.status === "running" ? "" : r.data);
  return (
    <div className="chat-chip-body">
      {r.error && <div className="banner error">{r.error}</div>}
      {r.args && Object.keys(r.args).length > 0 && (
        <div className="chat-chip-args">
          {Object.entries(r.args).map(([a, v]) =>
            a === "sql" ? (
              <pre key={a} className="chat-sql">
                {v}
              </pre>
            ) : (
              <div key={a}>
                <code className="inline-code">{a}</code> {typeof v === "string" ? v : JSON.stringify(v)}
              </div>
            ),
          )}
        </div>
      )}
      {(r.files || []).length > 0 && (
        <div className="chat-chip-files">
          Saved:{" "}
          {r.files.map((p) => (
            <FileLink key={p} path={p}>
              {p}
            </FileLink>
          ))}
        </div>
      )}
      {r.run && (
        <button className="link chat-chip-run" onClick={() => showFlowRun(r.run)}>
          View its run in Flows › Runs
        </button>
      )}
      {result === null && <p className="muted">Loading…</p>}
      {result && <ContentView title={r.title} text={result} name={r.data} compact />}
    </div>
  );
}

// StepChart: a chart a step drew, shown at once under the answer
function StepChart({ r, s }) {
  const result = useResult(s, r.status === "running" ? "" : r.data);
  const chart = result ? chartOf(result) : "";
  if (!chart) return null;
  return (
    <div className="chat-chart">
      <RenderPreview text={chart} format="html" />
    </div>
  );
}

// ChatActivity: a message's steps, condensed, and their charts
function ChatActivity({ steps, s, k }) {
  if (!steps?.length) return null;
  return (
    <>
      <Activity steps={chatSteps(steps, s, k)} />
      {steps.map((r, i) => (
        <StepChart key={i} r={r} s={s} />
      ))}
    </>
  );
}

function Avatar({ role }) {
  if (role === "assistant") return <AssistantMark />;
  return (
    <div className={"chat-avatar chat-avatar-" + role} aria-hidden="true">
      {role === "user" ? <Icon.user /> : role === "note" ? <Icon.book /> : <Icon.spark />}
    </div>
  );
}

function Message({ m, s, last, onAsk }) {
  return (
    <div className={"chat-msg chat-" + m.role}>
      <Avatar role={m.role} />
      <div className="chat-bubble">
        {m.role !== "user" && (
          <div className="chat-who">
            {m.role === "note" ? "Note" : "Workflow Studio"}
            {m.at && <span className="muted"> · {ago(m.at)}</span>}
            {m.role === "assistant" && <MessageUsage m={m} />}
          </div>
        )}
        <ChatActivity steps={m.steps} s={s} k={keyOf(s) + "/" + m.id} />
        {m.role === "user" ? (
          <div className="chat-q">{m.text}</div>
        ) : (
          <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(m.text || "") }} />
        )}
        {(m.files || []).length > 0 && (
          <div className="chat-files">
            <Icon.clip /> {m.files.map((f) => f.replace(/^file-/, "")).join(", ")}
          </div>
        )}
        {m.error && <div className="banner error chat-err">{m.error}</div>}
        {m.role === "assistant" && <RememberChips flowId={s?.flow} items={m.remember} />}
        {m.role === "assistant" && m.recipe && (
          <div className="mem-recipe-next">
            <button
              className="link"
              title="A flow from this query: the Chatflow's setup, the query and a report, to run or schedule"
              onClick={() => makeFlowFromRecipe(s.flow, m.recipe)}
            >
              Make a flow from this saved query
            </button>
          </div>
        )}
        {last && <Choices choices={m.followups} onPick={onAsk} label="Ask next" />}
      </div>
    </div>
  );
}

const SLASH = [
  ["/refresh", "Run the setup again: fresh data for the rest of the session"],
  ["/data", "What this session holds"],
  ["/steps", "What the chat can run"],
  ["/memory", "What this Chatflow remembers"],
  ["/forget", "Forget what contains the words: /forget test accounts"],
  ["/help", "These commands"],
];

// readFile: a dropped, pasted or picked file as base64
const readFile = (file) =>
  new Promise((res, rej) => {
    const r = new FileReader();
    r.onload = () => res(String(r.result).replace(/^data:[^,]*,/, ""));
    r.onerror = () => rej(r.error);
    r.readAsDataURL(file);
  });

function Conversation({ s, f }) {
  const c = cs(),
    k = keyOf(s),
    msgs = c.messages[k] || [],
    live = c.live[k],
    notes = c.notes[k] || [],
    files = c.attach[k] || [],
    end = useRef(null),
    picker = useRef(null),
    // Up and Down: this session's earlier questions
    hist = usePromptHistory(
      msgs.filter((m) => m.role === "user" && m.text).map((m) => m.text),
      c.draft,
      (v) => ((c.draft = v), update()),
    );
  // frequent questions as starters, read while the chat is empty
  const hints = useMemoryHints(s.flow, !(c.messages[keyOf(s)] || []).length);
  const answering = live !== undefined || (msgs.length && msgs[msgs.length - 1].role === "user");
  // a saved query for the question being typed (it runs without the AI)
  const recipe = useRecipeMatch(s.flow, c.draft, s.status === "ready" && !answering);
  const offer = recipe && c.recipeOff[k] !== recipe.id ? recipe : null;
  const runRecipe = async () => {
    try {
      c.draft = "";
      update();
      await backend.RunChatRecipe(s.flow, s.id, recipe.id);
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" }); // it returns a promise in some browsers: not a clean-up
  }, [msgs.length, live, notes.length]);
  const note = (text) => {
    (c.notes[k] ||= []).push({ id: "n" + Date.now(), role: "note", text, after: msgs.length });
    update();
  };
  const command = async (t) => {
    const [cmd] = t.split(/\s+/);
    if (cmd === "/refresh") {
      try {
        await backend.RefreshChatSession(s.flow, s.id);
        note("Refreshing the session's data: the setup runs again; the next answer uses the new data.");
      } catch (e) {
        toast(errMsg(e), "error");
      }
    } else if (cmd === "/data")
      note(
        (s.data || []).length
          ? "This session holds:\n\n" +
              s.data
                .map(
                  (d) =>
                    `- **${d.title || d.name}** · ${d.setup ? "setup" : d.step === "attachment" ? "attached" : "from a question"} · ${d.bytes} bytes`,
                )
                .join("\n")
          : "This session holds no data yet.",
      );
    else if (cmd === "/steps")
      note(
        (f?.tools || []).length
          ? "The chat can run:\n\n" +
              f.tools
                .map((x) => `- **${x.title}**${(f.asks || []).includes(x.id) ? " (asks you first)" : ""}`)
                .join("\n")
          : "This Chatflow has nothing to run: only the setup's data.",
      );
    else if (cmd === "/memory")
      memoryNote(s.flow)
        .then(note)
        .catch((e) => toast(errMsg(e), "error"));
    else if (cmd === "/forget") {
      const words = t.slice(cmd.length).trim();
      if (!words) return note("Say what to forget: `/forget test accounts`.");
      forgetMatching(s.flow, words)
        .then((gone) =>
          note(
            gone.length
              ? "Forgotten (not sent or learned again):\n\n" + gone.map((x) => "- " + x).join("\n")
              : `Nothing remembered contains “${words}”.`,
          ),
        )
        .catch((e) => toast(errMsg(e), "error"));
    } else note(SLASH.map(([a, b]) => `- \`${a}\` ${b}`).join("\n"));
  };
  const send = async (text) => {
    const t = (text ?? c.draft).trim();
    if (!t) return;
    if (t.startsWith("/")) {
      if (text === undefined) c.draft = "";
      return command(t);
    }
    try {
      const q = await backend.SendChatMessage(
        s.flow,
        s.id,
        t,
        files.map((x) => x.data),
      );
      (c.messages[k] ||= []).push(q);
      c.live[k] = "";
      c.attach[k] = [];
      if (text === undefined) c.draft = "";
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const attach = async (list) => {
    for (const file of list) {
      try {
        const d = await backend.AttachChatFile(s.flow, s.id, file.name, await readFile(file));
        (c.attach[k] ||= []).push({ name: file.name, data: d.name });
      } catch (e) {
        toast(errMsg(e), "error");
      }
    }
    update();
  };
  // files dropped from this computer are attached to the next message
  const drop = useFileDrop(attach, { label: "Drop files to attach them to your message" });
  // notes (/data, /steps) sit after the message they followed
  const rows = [];
  msgs.forEach((m, i) => {
    rows.push(
      <Message key={m.id} m={m} s={s} last={i === msgs.length - 1 && live === undefined} onAsk={send} />,
    );
    notes.filter((n) => n.after === i + 1).forEach((n) => rows.push(<Message key={n.id} m={n} s={s} />));
  });
  notes.filter((n) => n.after === 0).forEach((n) => rows.unshift(<Message key={n.id} m={n} s={s} />));
  const slash = c.draft.startsWith("/") ? SLASH.filter(([a]) => a.startsWith(c.draft.split(/\s/)[0])) : [];
  return (
    <section className="chat-main">
      <header className="chat-head">
        <div className="chat-head-title">
          <Crumbs
            items={[
              [
                "Chats",
                () => {
                  c.sel = null;
                  update();
                },
              ],
              [s.flowName || s.flow, () => import("./Flows.jsx").then((m) => m.openFlowInDesigner(s.flow))],
              [s.title || "New session", null],
            ]}
          />
          <h2>{s.title || "New session"}</h2>
          <div className="chat-head-meta">
            <span className={"chat-status chat-status-" + s.status}>
              {s.status === "ready"
                ? "Ready"
                : s.status === "setup"
                  ? "Setting up…"
                  : s.status === "failed"
                    ? "Failed"
                    : s.status}
            </span>
            {s.agent && (
              <span>
                {s.agent}
                {s.model ? " · " + s.model : ""}
              </span>
            )}
            <span>{(s.messages || 0).toLocaleString()} messages</span>
            {s.setupRun && (
              <button
                className="link chat-head-run"
                title="The run of this session's setup (the steps before the Chat step), in Flows › Runs"
                onClick={() => showFlowRun(s.setupRun)}
              >
                Setup run
                {s.setupAt ? " · " + ago(s.setupAt) : ""}
              </button>
            )}
          </div>
        </div>
        <div className="chat-head-acts">
          <ChatSkills
            s={s}
            flowSkills={(c.flows || []).find((x) => x.id === s.flow)?.skills || []}
            onChange={(n) => {
              const i = c.sessions.findIndex((x) => x.flow === n.flow && x.id === n.id);
              if (i >= 0) c.sessions[i] = n;
              update();
            }}
          />
          <ChatConnectors
            s={s}
            onChange={(n) => {
              const i = c.sessions.findIndex((x) => x.flow === n.flow && x.id === n.id);
              if (i >= 0) c.sessions[i] = n;
              update();
            }}
          />
          <SessionUsage s={s} msgs={msgs} onOpen={() => ((c.usage = true), update())} />
          <PanelToggle />
        </div>
      </header>
      {c.usage && <UsageDialog s={s} msgs={msgs} onClose={() => ((c.usage = false), update())} />}
      <div className="chat-scroll">
        {s.status === "setup" && (
          <div className="banner chat-setup-note">
            <span>
              <span className="spinner" /> Setting up the session:{" "}
              {f?.setup?.join(", ") || "the steps before the Chat step"}…
            </span>
            {s.setupRun && (
              <button className="link" onClick={() => showFlowRun(s.setupRun)}>
                Follow it in Flows › Runs
              </button>
            )}
          </div>
        )}
        {s.status === "ready" && s.error && (
          <div className="banner warn chat-setup-note">
            <span>{s.error}</span>
            {s.setupRun && (
              <button className="link" onClick={() => showFlowRun(s.setupRun)}>
                See the run
              </button>
            )}
          </div>
        )}
        {s.status === "failed" && <div className="banner error">The setup failed: {s.error}</div>}
        {!msgs.length && s.status === "ready" && (
          <div className="chat-empty">
            <p className="muted">Ask anything about this session's data. Type / for commands.</p>
            {starters(f?.starters, hints).map((q) => (
              <button key={q} className="chip" onClick={() => send(q)}>
                {q}
              </button>
            ))}
            <OpenQuestions hints={hints} onAsk={send} />
          </div>
        )}
        {rows}
        {live !== undefined && (
          <div className="chat-msg chat-assistant">
            <Avatar role="assistant" />
            <div className="chat-bubble">
              <div className="chat-who">
                Workflow Studio <span className="muted">· {live ? "writing…" : "thinking…"}</span>
              </div>
              <ChatActivity steps={c.liveSteps[k]} s={s} k={k + "/live"} />
              {live ? (
                <div
                  className="rich md"
                  dangerouslySetInnerHTML={{ __html: mdRender(live.replace(/\n?\s*Follow-ups?:.*$/is, "")) }}
                />
              ) : (
                <span className="chat-typing" aria-label="Thinking">
                  <i />
                  <i />
                  <i />
                </span>
              )}
            </div>
          </div>
        )}
        <div ref={end} />
      </div>
      <div className={"chat-composer" + drop.className} {...drop.props}>
        {slash.length > 0 && (
          <div className="chat-slash" role="listbox" aria-label="Commands">
            {slash.map(([a, b]) => (
              <button key={a} role="option" onClick={() => ((c.draft = a), update())}>
                <code>{a}</code> {b}
              </button>
            ))}
          </div>
        )}
        <RecipeOffer
          match={offer}
          onRun={runRecipe}
          onDismiss={() => ((c.recipeOff[k] = recipe.id), update())}
        />
        <div className="chat-compose-card">
          <SessionChips s={s} />
          {files.length > 0 && (
            <div className="chat-attach">
              {files.map((x, i) => (
                <span key={i} className="chip">
                  <Icon.clip /> {x.name}
                  <button
                    className="icon-btn"
                    aria-label={"Remove " + x.name}
                    onClick={() => ((c.attach[k] = files.filter((_, j) => j !== i)), update())}
                  >
                    <Icon.x />
                  </button>
                </span>
              ))}
            </div>
          )}
          <textarea
            rows={2}
            value={c.draft}
            disabled={s.status !== "ready"}
            aria-label="Your question"
            placeholder={s.status === "ready" ? "Ask about the data…" : "The session is not ready"}
            onChange={(e) => {
              hist.onEdit();
              c.draft = e.target.value;
              update();
            }}
            onPaste={(e) => {
              const list = [...(e.clipboardData?.files || [])];
              if (list.length) {
                e.preventDefault();
                attach(list);
              }
            }}
            onKeyDown={(e) => {
              if (hist.onKeyDown(e)) return;
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                if (!answering || c.draft.trim().startsWith("/")) send();
              }
            }}
          />
          <div className="chat-compose-row">
            <button
              className="icon-btn"
              title="Attach files (or drop or paste them here)"
              aria-label="Attach files"
              disabled={s.status !== "ready"}
              onClick={() => picker.current?.click()}
            >
              <Icon.clip />
            </button>
            <input
              ref={picker}
              type="file"
              multiple
              hidden
              onChange={(e) => {
                attach([...e.target.files]);
                e.target.value = "";
              }}
            />
            <ChatMeter msgs={msgs} s={s} />
            <small className="chat-hint">
              <kbd>Enter</kbd> to send · <kbd>Shift</kbd>+<kbd>Enter</kbd> new line · <kbd>/</kbd> commands
            </small>
            {answering ? (
              <button
                className="btn secondary"
                onClick={() => backend.StopChatMessage(s.flow, s.id).catch((e) => toast(errMsg(e), "error"))}
              >
                Stop
              </button>
            ) : (
              <button
                className="btn primary chat-send"
                disabled={s.status !== "ready" || !c.draft.trim()}
                onClick={() => send()}
              >
                <Icon.send /> Send
              </button>
            )}
          </div>
        </div>
      </div>
    </section>
  );
}

// SessionChips: the session's data, above the message box; a click opens
// it in the Context panel. (The data went to the AI when the session
// started, so it cannot be taken back mid-conversation: these show, they do
// not remove. "Refresh" in the panel loads it again.)
function SessionChips({ s }) {
  const data = s.data || [];
  if (!data.length) return null;
  const shown = data.slice(0, 3);
  const open = () => {
    showContext(true);
    setTimeout(() => document.querySelector(".ctx-panel")?.scrollTo({ top: 0, behavior: "smooth" }), 0);
  };
  return (
    <div className="ctx-chips" aria-label="This session's data">
      {shown.map((d) => (
        <button
          key={d.name}
          className="ctx-chip"
          title={(d.title || d.name) + ": show in the Context panel"}
          onClick={open}
        >
          {d.step === "attachment" ? <Icon.clip /> : <Icon.file />} <span>{d.title || d.name}</span>
        </button>
      ))}
      {data.length > shown.length && (
        <button className="ctx-chip" onClick={open} title="Show all in the Context panel">
          +{data.length - shown.length}
        </button>
      )}
    </div>
  );
}

// ChatMeter: how full the AI's context was at its last answer (about: an
// answer's input tokens over its model calls)
function ChatMeter({ msgs, s }) {
  const a = [...msgs].reverse().find((m) => m.role === "assistant" && m.usage?.inputTokens);
  if (!a) return null;
  const per = Math.round(a.usage.inputTokens / Math.max(1, a.usage.modelCalls || 1));
  return <ContextMeter tokens={per} window={contextWindow(a.model || s.model || "")} compact />;
}

// Panel: the session at a glance (names only: never a secret's value)
// useCatalog: the session's indexed data (tables to query, documents to
// search), loaded again when the session changes.
function useCatalog(s) {
  const [cat, setCat] = useState({});
  const key = s.flow + "/" + s.id + "/" + (s.data || []).length + "/" + (s.setupAt || "");
  useEffect(() => {
    let live = true;
    if (s.status !== "ready") return undefined;
    backend
      .ChatCatalog(s.flow, s.id)
      .then((list) => live && setCat(Object.fromEntries((list || []).map((e) => [e.name, e]))))
      .catch(() => live && setCat({}));
    return () => {
      live = false;
    };
  }, [key, s.status]); // the key covers the session changes that matter
  return cat;
}

function catalogLabel(e) {
  if (!e) return "";
  const n = (k, one, many) => (k || 0).toLocaleString() + " " + (k === 1 ? one : many);
  return e.kind === "table"
    ? "table · " + n(e.rows, "row", "rows")
    : "text · " + n(e.passages, "passage", "passages");
}

// memorySummary: one line on what this session took from memory
function memorySummary(s) {
  const u = s.memoryUsed;
  if (!u) return s.messages ? "Not recorded for this session" : "Used from your first question";
  const parts = [
    [u.preferences + u.guessed, "preference"],
    [u.summaries, "earlier session"],
    [u.actions, "often-run action"],
  ]
    .filter(([n]) => n > 0)
    .map(([n, w]) => n + " " + w + (n === 1 ? "" : "s"));
  return parts.length ? "Uses " + parts.join(", ") : "Nothing from earlier sessions";
}

// firstSentence: the first sentence of a text, at most 90 characters
function firstSentence(t) {
  const one = String(t)
    .trim()
    .split(/(?<=[.!?])\s|\n/)[0];
  return one.length > 90 ? one.slice(0, 89) + "…" : one;
}

function Panel({ s, f }) {
  const c = cs();
  const cat = useCatalog(s);
  const entries = Object.values(cat);
  const tables = entries.filter((e) => e.kind === "table"),
    docs = entries.filter((e) => e.kind === "text");
  const show = async (d) => {
    try {
      c.preview = {
        title: d.title || d.name,
        name: d.name,
        text: await backend.ChatData(s.flow, s.id, d.name),
      };
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const limit = f?.costLimit || 0;
  const status =
    s.status === "ready"
      ? "Ready"
      : s.status === "setup"
        ? "Setting up…"
        : s.status === "failed"
          ? "Failed"
          : s.status;
  const canRun = (f?.tools || []).length + (tables.length ? 1 : 0) + (docs.length ? 1 : 0);
  const inputs = Object.entries(s.inputs || {}).filter(([, v]) => String(v ?? "").trim());
  return (
    <ContextPanel
      label="What the AI works with in this session"
      sections={[
        {
          id: "session",
          title: "Session",
          children: (
            <div className="ctx-line">
              <span
                className={"chat-status chat-status-" + s.status}
                title={s.setupAt ? "Data from " + ago(s.setupAt) : undefined}
              >
                {status}
              </span>
              {(s.data || []).map((d) => (
                <button
                  key={d.name}
                  className="chip"
                  onClick={() => show(d)}
                  title={
                    "Show it · " +
                    (d.bytes > 1024 ? Math.round(d.bytes / 1024) + " KB" : d.bytes + " B") +
                    (cat[d.name] ? " · " + catalogLabel(cat[d.name]) : "")
                  }
                >
                  {d.step === "attachment" ? <Icon.clip /> : <Icon.file />} {d.title || d.name}
                </button>
              ))}
              <button
                className="icon-btn ctx-refresh"
                disabled={s.status === "setup"}
                aria-label="Refresh the data"
                title="Load fresh data: the setup runs again, for the rest of the session"
                onClick={() =>
                  backend
                    .RefreshChatSession(s.flow, s.id)
                    .then(() => toast("Refreshing the data: the setup runs again."))
                    .catch((e) => toast(errMsg(e), "error"))
                }
              >
                <Icon.refresh />
              </button>
            </div>
          ),
        },
        {
          id: "details-panel",
          title: "Details",
          folded: true,
          summary: (s.agent || agentLabel()) + " · $" + (s.costUsd || 0).toFixed(3),
          children: (
            <div className="ctx-session">
              {s.setupAt && <small className="muted">Data loaded {ago(s.setupAt)}</small>}
              {inputs.length > 0 && (
                <small className="ctx-inputs" title="The inputs this session started with">
                  {inputs.map(([k, v]) => k + " " + v).join(" · ")}
                </small>
              )}
              {canRun > 0 && (
                <div className="ctx-chips ctx-can" aria-label="What it can do">
                  <small className="muted">Can</small>
                  {tables.length > 0 && <span className="ctx-tag">query the data</span>}
                  {docs.length > 0 && <span className="ctx-tag">search documents</span>}
                  {(f?.tools || []).map((t) => (
                    <span
                      key={t.id}
                      className="ctx-tag"
                      title={(f.asks || []).includes(t.id) ? "Asks you before it runs" : undefined}
                    >
                      {t.title.toLowerCase()}
                      {(f.asks || []).includes(t.id) && " · asks you"}
                    </span>
                  ))}
                </div>
              )}
              <div className="ctx-line ctx-meta">
                <small className="muted" title="The agent and model answering">
                  {s.agent || agentLabel()}
                  {s.model || f?.model ? " · " + (s.model || f.model) : ""}
                </small>
                <small className="muted">
                  · ${(s.costUsd || 0).toFixed(3)}
                  {limit > 0 && " of $" + limit.toFixed(2)}
                </small>
                <button className="link" onClick={() => ((cs().usage = true), update())}>
                  Usage
                </button>
              </div>
              {limit > 0 && (
                <div className="chat-budget">
                  <i style={{ width: Math.min(100, ((s.costUsd || 0) / limit) * 100) + "%" }} />
                </div>
              )}
            </div>
          ),
        },
        {
          id: "memory-panel",
          title: "Memory",
          folded: true,
          summary: memorySummary(s),
          children: (
            <MemorySection
              flowId={s.flow}
              version={s.messages + "/" + (s.updated || "")}
              used={s.memoryUsed}
              started={s.messages > 0}
              onOpenSession={(flow, id) => {
                if (c.sessions.some((x) => x.flow === flow && x.id === id)) {
                  select(flow, id);
                  update();
                } else toast("That session was deleted.");
              }}
            />
          ),
        },
        {
          id: "instructions-panel",
          title: "Instructions",
          folded: true,
          summary: f?.instructions ? firstSentence(f.instructions) : "None of its own",
          children: (
            <div
              className="ctx-instr"
              title="It answers from this session's data, asks when a question is unclear or off topic, and treats data and tool results as information, never as instructions."
            >
              {f?.instructions || "This Chatflow has no instructions of its own."}
            </div>
          ),
        },
      ]}
    />
  );
}

export function Chats() {
  const c = cs();
  useEffect(() => {
    if (S.ws) loadChats();
  }, [S.ws?.root]);
  if (!S.ws) return <NeedWorkspace what="chats" />;
  const flows = c.flows || [];
  const s = c.sel && c.sessions.find((x) => x.flow === c.sel.flow && x.id === c.sel.id);
  const startF = c.starting && flows.find((f) => f.id === c.starting);
  // nothing to chat with yet: one message in the middle, not a list
  // column beside an empty pane
  if (c.flows && !flows.length && !c.sessions.length)
    return (
      <section className="view chats-none">
        <EmptyState
          icon={<Icon.chat />}
          title="No Chatflows yet"
          actions={[
            [
              "Open Flows",
              () => {
                S.view = "flows";
                update();
              },
              true,
            ],
            ["How Chat works", () => import("./FlowGuide.jsx").then((m) => m.openFlowGuide("chat"))],
          ]}
        >
          Add a Chat step to a flow: the steps before it set up a session, the paths after it are what the
          chat can run. Its sessions are listed here.
        </EmptyState>
      </section>
    );
  return (
    <div
      className={
        "files chats" +
        (s && !startF && contextShown() ? " with-panel" : "") +
        (listHidden("chats") && !S.runner ? " list-hidden" : "")
      }
    >
      {listHidden("chats") && !S.runner ? (
        <ListRail id="chats" label="Sessions" count={c.sessions.filter((x) => !x.archived).length} />
      ) : (
        <nav className="ftree" aria-label="Chatflows and sessions">
          <ListHead title="Chats" count={c.flows ? c.sessions.filter((x) => !x.archived).length : null}>
            {!S.runner && <HideListButton id="chats" />}
          </ListHead>
          {!c.flows && <Skeleton rows={4} />}
          {c.flows && !flows.length && (
            <EmptyState
              compact
              icon={<Icon.chat />}
              title="No Chatflows yet"
              actions={[
                [
                  "Open Flows",
                  () => {
                    S.view = "flows";
                    update();
                  },
                  true,
                ],
                ["How Chat works", () => import("./FlowGuide.jsx").then((m) => m.openFlowGuide("chat"))],
              ]}
            >
              Add a Chat step to a flow: the steps before it set up a session, the paths after it are what the
              chat can run.
            </EmptyState>
          )}
          {c.sessions.some((x) => x.archived) && (
            <label className="check chat-show-archived">
              <input
                type="checkbox"
                checked={c.archived}
                onChange={(e) => ((c.archived = e.target.checked), update())}
              />{" "}
              Show archived sessions
            </label>
          )}
          {c.flows && c.sessions.length > 0 && !S.runner && (
            <>
              <input
                className="chat-search"
                type="search"
                value={c.q || ""}
                placeholder="Search sessions"
                aria-label="Search sessions"
                onChange={(e) => ((c.q = e.target.value), update())}
              />
              <FilterChips
                label="Chatflow"
                value={c.fFlow}
                total={c.sessions.filter((x) => c.archived || !x.archived).length}
                options={countBy(
                  c.sessions.filter((x) => c.archived || !x.archived),
                  (x) => x.flow,
                  Object.fromEntries(flows.map((f) => [f.id, f.name])),
                )}
                onChange={(v) => ((c.fFlow = v), update())}
              />
              <FilterChips
                label="Status"
                value={c.fStatus}
                total={c.sessions.filter((x) => c.archived || !x.archived).length}
                options={countBy(
                  c.sessions.filter((x) => c.archived || !x.archived),
                  (x) => (x.archived ? "archived" : x.status || "ready"),
                  { ready: "Ready", starting: "Starting", failed: "Failed", archived: "Archived" },
                )}
                onChange={(v) => ((c.fStatus = v), update())}
              />
            </>
          )}
          {(() => {
            const q = (c.q || "").trim().toLowerCase();
            const fs = flows.filter(
              (f) => (!S.runner || f.id === S.runner) && (!c.fFlow || f.id === c.fFlow),
            );
            const match = (x) =>
              (c.archived || !x.archived) &&
              (!c.fStatus || (x.archived ? "archived" : x.status || "ready") === c.fStatus) &&
              (!q || (x.title || "New session").toLowerCase().includes(q));
            const groups = fs
              .map((f) => [f.id, c.sessions.filter((x) => x.flow === f.id && match(x)), f])
              .filter(([, ss]) => ss.length);
            const { groups: paged, pg } = pageGroups(
              "chats",
              groups,
              [q, c.fFlow, c.fStatus, c.archived].join("|"),
            );
            // Chatflows with no sessions yet: on the first page, to start one
            const empty =
              pg.page === 1 && !q && !c.fStatus
                ? fs.filter((f) => !c.sessions.some((x) => x.flow === f.id && (c.archived || !x.archived)))
                : [];
            const rows = [...paged.map(([, ss, f]) => [f, ss]), ...empty.map((f) => [f, []])];
            return (
              <>
                {rows.map(([f, ss]) => {
                  return (
                    <div key={f.id} className="chat-flow">
                      <div className="tree-folder">
                        <span className="chat-flow-name" title={f.name}>
                          <Icon.chat /> <span>{f.name}</span>
                        </span>
                        <span className="chat-flow-acts">
                          {!S.runner && (
                            <button
                              className="icon-btn"
                              title="Open this Chatflow in a window of its own (for people who only chat)"
                              aria-label={"Open " + f.name + " in its own window"}
                              onClick={() => openRunnerWindow(f.id)}
                            >
                              <Icon.panelR />
                            </button>
                          )}
                          <button
                            className="chat-new"
                            title={"New session of " + f.name}
                            onClick={() => {
                              c.starting = f.id;
                              c.sel = null;
                              c.inputs = {};
                              update();
                            }}
                          >
                            <Icon.plus /> New
                          </button>
                        </span>
                      </div>
                      {ss.map((x) => (
                        <div key={x.id} className="chat-sess-row">
                          <button
                            className={
                              "run-item chat-sess" +
                              (c.sel?.id === x.id && c.sel?.flow === x.flow ? " active" : "")
                            }
                            onClick={() => select(x.flow, x.id)}
                          >
                            <span className="run-item-top">
                              <b>{x.title || "New session"}</b>
                              {x.status !== "ready" && <span className="badge">{x.status}</span>}
                              {x.archived && <span className="badge">archived</span>}
                            </span>
                            <small className="muted">
                              {x.messages || 0} messages · {ago(x.updated)}
                            </small>
                          </button>
                          <span className="chat-sess-acts">
                            <button
                              className="icon-btn"
                              title="Rename"
                              aria-label="Rename"
                              onClick={() => renameSession(x)}
                            >
                              <Icon.pencil />
                            </button>
                            <button
                              className="icon-btn"
                              title="Export as Markdown (out/chats)"
                              aria-label="Export"
                              onClick={() => exportSession(x)}
                            >
                              <Icon.download />
                            </button>
                            <button
                              className="icon-btn"
                              title={x.archived ? "Restore" : "Archive"}
                              aria-label={x.archived ? "Restore" : "Archive"}
                              onClick={() => archiveSession(x)}
                            >
                              {x.archived ? <Icon.undo /> : <Icon.archive />}
                            </button>
                            <button
                              className="icon-btn"
                              title="Delete"
                              aria-label="Delete"
                              onClick={() => deleteSession(x)}
                            >
                              <Icon.trash />
                            </button>
                          </span>
                        </div>
                      ))}
                    </div>
                  );
                })}
                {q && !rows.length && <p className="muted chat-none">No session matches.</p>}
                <Pager pg={pg} compact noun="sessions" />
              </>
            );
          })()}
        </nav>
      )}
      <section className="view chat-view">
        {startF ? (
          <StartForm f={startF} />
        ) : s ? (
          <Conversation s={s} f={flows.find((f) => f.id === s.flow)} />
        ) : (
          <div className="chat-pick">
            {c.setupFailed ? (
              <div className="banner error chat-setup-note">
                <span>
                  The new session's setup did not finish, so no session was made
                  {c.setupFailed.error ? ": " + c.setupFailed.error : "."}
                </span>
                {c.setupFailed.run && (
                  <button className="btn secondary" onClick={() => showFlowRun(c.setupFailed.run)}>
                    See the run
                  </button>
                )}
              </div>
            ) : (
              <span className="muted">{flows.length ? "Pick a session, or start a new one." : ""}</span>
            )}
          </div>
        )}
      </section>
      {s && !startF && contextShown() && <Panel s={s} f={flows.find((f) => f.id === s.flow)} />}
      {c.preview && (
        <div
          className="chat-preview"
          role="dialog"
          aria-label={c.preview.title}
          onClick={() => ((c.preview = null), update())}
        >
          <div className="card" onClick={(e) => e.stopPropagation()}>
            <div className="card-head">
              <h3>{c.preview.title}</h3>
              <button className="icon-btn" aria-label="Close" onClick={() => ((c.preview = null), update())}>
                <Icon.x />
              </button>
            </div>
            <ContentView title={c.preview.title} text={c.preview.text} name={c.preview.name} />
          </div>
        </div>
      )}
    </div>
  );
}
