// Chatflow memory in the UI (docs/design/2026-12-02-chatflow-memory.md,
// step 1): arguments used before, offered in the start forms (Chats and Run
// flows), and the questions asked most, offered as starters.
import { useEffect, useState } from "react";
import { Skeleton } from "../ui.jsx";
import { backend } from "../api/backend.js";
import { S, update, toast, saveText } from "../store.js";
import { confirmDialog } from "../Dialog.jsx";
import { ago } from "../lib/time.js";

// useMemoryHints: a Chatflow's recent arguments and frequent questions
export function useMemoryHints(flowId, when = true) {
  const [hints, setHints] = useState(null);
  useEffect(() => {
    if (!flowId || !when || !backend.ChatMemoryHints) return;
    let live = true;
    backend
      .ChatMemoryHints(flowId)
      .then((h) => live && setHints(h))
      .catch(() => live && setHints(null));
    return () => {
      live = false;
    };
  }, [flowId, when]);
  return hints;
}

// RecentArgs: "Used before: year 2026 · region EU (5×)", one click fills them
export function RecentArgs({ hints, onPick }) {
  const args = hints?.args || [];
  if (!args.length) return null;
  return (
    <div className="mem-args" role="group" aria-label="Arguments used before">
      <span className="muted">Used before:</span>
      {args.map((a) => (
        <button
          key={a.label}
          type="button"
          className="chip"
          title={`Fill in the arguments of an earlier session (used ${a.uses} time${a.uses === 1 ? "" : "s"})`}
          onClick={() => onPick(a.inputs || {})}
        >
          {a.label}
          {a.uses > 1 && <span className="muted"> · {a.uses}×</span>}
        </button>
      ))}
    </div>
  );
}

// starters: the Chatflow's own starter questions, then the ones people ask
// most (no repeats)
export function starters(own = [], hints) {
  const seen = new Set(own.map((q) => q.trim().toLowerCase()));
  return [...own, ...(hints?.questions || []).filter((q) => !seen.has(q.trim().toLowerCase()))].slice(0, 8);
}

// OpenQuestions: what the latest sessions left open, as questions to ask
// now (an empty chat)
export function OpenQuestions({ hints, onAsk }) {
  const open = hints?.open || [];
  if (!open.length) return null;
  return (
    <div className="mem-open" role="group" aria-label="Left open in earlier sessions">
      <span className="muted">Left open last time:</span>
      {open.map((q) => (
        <button
          key={q.text}
          className="chip"
          title={"Left open " + ago(q.when) + ": ask it now"}
          onClick={() => onAsk(q.text)}
        >
          {q.text}
        </button>
      ))}
    </div>
  );
}

// useRecipeMatch: while a question is typed, a saved query that answered
// a similar one (looked up once typing pauses)
export function useRecipeMatch(flowId, text, on = true) {
  const [match, setMatch] = useState(null);
  const q = (text || "").trim();
  useEffect(() => {
    if (!on || !flowId || q.length < 8 || q.startsWith("/") || !backend.ChatRecipeMatch) {
      setMatch(null);
      return;
    }
    let live = true;
    const t = setTimeout(() => {
      backend
        .ChatRecipeMatch(flowId, q)
        .then((m) => live && setMatch(m || null))
        .catch(() => live && setMatch(null));
    }, 350);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [flowId, q, on]);
  return match;
}

// RecipeOffer: "A saved query answered … before · Run it, no AI"
export function RecipeOffer({ match, onRun, onDismiss }) {
  if (!match) return null;
  return (
    <div className="mem-recipe" role="status">
      <span title={match.sql}>
        A saved query answered <b>“{match.question}”</b>
        {match.uses > 1 ? ` (${match.uses}×)` : ""} before.
      </span>
      <button
        className="btn secondary btn-sm"
        onClick={onRun}
        title="Runs the saved query on this session's data: no AI call"
      >
        Run it, no AI
      </button>
      <button className="icon-btn" aria-label="Not now" title="Not now" onClick={onDismiss}>
        ×
      </button>
    </div>
  );
}

// makeFlowFromRecipe: a new flow from a saved query (the Chatflow's setup,
// the query, a report), opened in the designer
export async function makeFlowFromRecipe(flowId, recipeId) {
  try {
    const id = await backend.FlowFromRecipe(flowId, recipeId);
    toast(
      "Made a flow from the saved query: run it, or give it a trigger in Flow settings to run it on a schedule.",
    );
    (await import("./Flows.jsx")).openFlowInDesigner(id);
  } catch (e) {
    toast(String(e?.message || e), "error");
  }
}

// RememberChips: under an answer, the preferences the chat took from the
// person's words ("Remember: amounts in €"). They are already saved as a
// guess; Keep makes them kept, Not this forgets them (and they are not
// learned again).
const decided = new Map(); // memory id -> "kept" | "forgotten"
const looked = new Map(); // flow + ids -> the lookup of their status (one per answer)
function lookUp(flowId, ids) {
  const k = flowId + "|" + ids;
  if (!looked.has(k))
    looked.set(
      k,
      backend
        .ChatMemory(flowId, "kind:preference")
        .then((ms) => new Map((ms || []).map((m) => [m.id, m.status])))
        .catch(() => null),
    );
  return looked.get(k);
}
export function RememberChips({ flowId, items }) {
  const [, redraw] = useState(0);
  const [err, setErr] = useState("");
  const ids = (items || []).map((it) => it.id).join(",");
  // a reload: what was chosen before (not listed = forgotten)
  useEffect(() => {
    if (!ids || !flowId || !backend.ChatMemory) return;
    let live = true;
    lookUp(flowId, ids).then((st) => {
      if (!st || !live) return;
      for (const id of ids.split(","))
        if (!decided.has(id)) {
          const v = st.get(id);
          if (!v) decided.set(id, "forgotten");
          else if (v === "kept") decided.set(id, "kept");
        }
      redraw((n) => n + 1);
    });
    return () => {
      live = false;
    };
  }, [flowId, ids]);
  if (!items?.length) return null;
  const set = (it, status) => {
    setErr("");
    backend
      .UpdateChatMemory(flowId, it.id, { status })
      .then(() => {
        decided.set(it.id, status);
        memoryChanged();
        redraw((n) => n + 1);
      })
      .catch((e) => setErr(String(e?.message || e)));
  };
  // a clash: this one wins (the earlier one is forgotten), or the earlier one does
  const choose = (it, mine) => {
    setErr("");
    Promise.all([
      backend.UpdateChatMemory(flowId, it.id, { status: mine ? "kept" : "forgotten" }),
      backend.UpdateChatMemory(flowId, it.clashId, { status: mine ? "forgotten" : "kept" }),
    ])
      .then(() => {
        decided.set(it.id, mine ? "kept" : "forgotten");
        decided.set(it.clashId, mine ? "forgotten" : "kept");
        memoryChanged();
        redraw((n) => n + 1);
      })
      .catch((e) => setErr(String(e?.message || e)));
  };
  const shown = items.filter((it) => decided.get(it.id) !== "forgotten");
  if (!shown.length) return null;
  return (
    <div className="mem-remember" role="group" aria-label="Preferences to remember">
      {shown.map((it) => (
        <div key={it.id} className="mem-pref">
          <span className="mem-pref-text">
            <span className="muted">Remember:</span> {it.text}
          </span>
          {decided.get(it.id) === "kept" ? (
            <span className="muted">Kept</span>
          ) : it.clashId && decided.get(it.clashId) !== "forgotten" ? (
            <span className="mem-pref-acts mem-clash">
              <span className="muted" title="Until you choose, the newer one is used">
                differs from “{it.clashText}”
              </span>
              <button type="button" className="btn secondary small" onClick={() => choose(it, true)}>
                Use this one
              </button>
              <button type="button" className="btn secondary small" onClick={() => choose(it, false)}>
                Keep the earlier one
              </button>
            </span>
          ) : (
            <span className="mem-pref-acts">
              <span className="muted" title="Saved as a guess until you choose">
                guessed
              </span>
              <button type="button" className="btn secondary small" onClick={() => set(it, "kept")}>
                Keep
              </button>
              <button type="button" className="btn secondary small" onClick={() => set(it, "forgotten")}>
                Not this
              </button>
            </span>
          )}
        </div>
      ))}
      {err && <span className="err-text">{err}</span>}
    </div>
  );
}

// --- the Memory section of the Context panel (step 4) ------------------------------

// the kinds shown, in this order (arguments show in the start form instead)
export const MEMORY_KINDS = [
  ["preference", "Preferences"],
  ["recipe", "Recipes"],
  ["action", "Often run"],
  ["suggestion", "Follow-ups used"],
  ["question", "Questions asked"],
];

// memoryChanged: memory was changed elsewhere (a chip, a command): the
// Memory section reads it again
const CHANGED = "codegen:chatmemory";
export function memoryChanged() {
  window.dispatchEvent(new Event(CHANGED));
}

// useChatMemory: a Chatflow's memories (or those a search finds) and its
// session summaries, read again when `version` changes
export function useChatMemory(flowId, query, version) {
  const [st, setSt] = useState({ items: null, sums: [], err: "" });
  const [n, setN] = useState(0);
  useEffect(() => {
    const on = () => setN((x) => x + 1);
    window.addEventListener(CHANGED, on);
    return () => window.removeEventListener(CHANGED, on);
  }, []);
  useEffect(() => {
    if (!flowId || !backend.ChatMemory) return;
    let live = true;
    const t = setTimeout(
      () =>
        Promise.all([backend.ChatMemory(flowId, query), query ? [] : backend.ChatSummaries(flowId)])
          .then(([items, sums]) => live && setSt({ items: items || [], sums: sums || [], err: "" }))
          .catch((e) => live && setSt({ items: [], sums: [], err: String(e?.message || e) })),
      query ? 250 : 0,
    );
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [flowId, query, version, n]);
  return { ...st, reload: () => setN((x) => x + 1) };
}

function MemoryItem({ m, flowId, onChange, onOpenSession }) {
  const [edit, setEdit] = useState(null);
  const change = (c) =>
    backend
      .UpdateChatMemory(flowId, m.id, c)
      .then(onChange)
      .catch((e) => toast(String(e?.message || e), "error"));
  if (edit !== null)
    return (
      <form
        className="mem-item mem-edit"
        onSubmit={(e) => {
          e.preventDefault();
          if (edit.trim() && edit.trim() !== m.text) change({ text: edit.trim() });
          setEdit(null);
        }}
      >
        <input
          aria-label="What is remembered"
          value={edit}
          autoFocus
          onFocus={(e) => e.target.select()}
          onChange={(e) => setEdit(e.target.value)}
          onKeyDown={(e) => e.key === "Escape" && (e.preventDefault(), setEdit(null))}
        />
        <button className="link" type="submit">
          Save
        </button>
      </form>
    );
  const forgotten = m.status === "forgotten";
  return (
    <div className={"mem-item" + (forgotten ? " mem-forgotten" : "")}>
      <div className="mem-text" title={m.detail || m.text}>
        {m.pinned && <span className="badge">pinned</span>}{" "}
        {m.family === "*" && (
          <span className="badge" title="Used in every Chatflow of this project">
            all Chatflows
          </span>
        )}{" "}
        {m.text}
      </div>
      <div className="mem-meta">
        <small className="muted">
          {m.status === "guessed" && "guessed · "}
          {m.status === "stale" && (
            <span
              className="badge badge-warn"
              title="The saved query did not run last time: it is not offered until it works again"
            >
              needs a check
            </span>
          )}
          {m.status === "stale" && " · "}
          {m.uses > 1 && m.uses + "× · "}
          {ago(m.lastUsed)}
          {m.session && onOpenSession && (
            <>
              {" · "}
              <button
                className="link"
                title="Open the session it last came from"
                onClick={() => onOpenSession(m.flow || flowId, m.session)}
              >
                from a session
              </button>
            </>
          )}
        </small>
        <span className="mem-acts">
          {forgotten ? (
            <button className="link" onClick={() => change({ status: "kept" })}>
              Restore
            </button>
          ) : (
            <>
              {(m.status === "guessed" || m.status === "stale") && (
                <button
                  className="link"
                  onClick={() => change({ status: "kept" })}
                  title={m.status === "stale" ? "It is fine: offer it again" : "Not a guess: keep it"}
                >
                  Keep
                </button>
              )}
              {m.kind === "recipe" && m.area === "data.query" && (
                <button
                  className="link"
                  title="A flow from this query: the Chatflow's setup, the query and a report, to run or schedule"
                  onClick={() => makeFlowFromRecipe(flowId, m.id)}
                >
                  Make a flow
                </button>
              )}
              <button className="link" onClick={() => change({ pinned: !m.pinned })}>
                {m.pinned ? "Unpin" : "Pin"}
              </button>
              {m.kind === "preference" && (
                <button
                  className="link"
                  title="Add it to Settings › Your preferences: every chat, Ask AI and flow, in every project (it is forgotten here)"
                  onClick={() =>
                    backend
                      .MoveToUserPreferences(flowId, m.id)
                      .then(() => {
                        toast("Moved to Your preferences (Settings).", "info", {
                          label: "Open",
                          run: () => {
                            S.settingsTab = "you";
                            S.view = "appearance";
                            update();
                          },
                        });
                        onChange?.();
                      })
                      .catch((e) => toast(String(e?.message || e), "error"))
                  }
                >
                  Move to Your preferences
                </button>
              )}
              {m.kind === "preference" && (
                <button
                  className="link"
                  title={
                    m.family === "*"
                      ? "Use it in this Chatflow only"
                      : "Every Chatflow of this project gets this preference"
                  }
                  onClick={() => change({ everywhere: m.family !== "*" })}
                >
                  {m.family === "*" ? "Only this Chatflow" : "Use in all Chatflows"}
                </button>
              )}
              <button className="link" onClick={() => setEdit(m.text)}>
                Edit
              </button>
              <button
                className="link"
                onClick={() => change({ status: "forgotten" })}
                title="Forgotten items are not sent or learned again"
              >
                Forget
              </button>
            </>
          )}
        </span>
      </div>
    </div>
  );
}

// memoryUsedText: what a session's first prompt took from memory
// (session.memoryUsed), as one line
export function memoryUsedText(u, started) {
  if (!u && started) return "Not recorded for this session's first prompt.";
  if (!u) return "This session's first question will send what is remembered.";
  const n = (k, one, many) => (k ? `${k} ${k === 1 ? one : many}` : "");
  const parts = [
    n(u.preferences, "preference", "preferences"),
    n(u.guessed, "guessed preference", "guessed preferences"),
    n(u.summaries, "earlier session", "earlier sessions"),
    n(u.actions, "often-run action", "often-run actions"),
  ].filter(Boolean);
  if (!parts.length) return "This session's first prompt included nothing from memory.";
  const list = parts.length > 1 ? parts.slice(0, -1).join(", ") + " and " + parts.at(-1) : parts[0];
  return `This session's first prompt included ${list}.`;
}

// MemorySection: what this Chatflow remembers, grouped by kind, with a
// search ("revenue", "kind:recipe year:2026"), earlier sessions' summaries
// and the AI summaries setting; used: what this session's first prompt took
export function MemorySection({ flowId, version, used, started, onOpenSession }) {
  const [q, setQ] = useState("");
  const [showForgotten, setShowForgotten] = useState(false);
  const [settings, setSettings] = useState(null);
  const [off, setOff] = useState(null); // memory off for this Chatflow
  useEffect(() => {
    backend.ChatMemoryOff?.(flowId).then(setOff, () => setOff(null));
  }, [flowId, version]);
  const turn = (v) =>
    backend
      .SetChatMemoryOff(flowId, v)
      .then(() => setOff(v))
      .catch((x) => toast(String(x?.message || x), "error"));
  const exportIt = () =>
    backend
      .ExportChatMemory(flowId)
      .then((md) => saveText(flowId + "-memory.md", md, "text/markdown"))
      .catch((x) => toast(String(x?.message || x), "error"));
  const clearAll = async () => {
    if (
      !(await confirmDialog(
        "Everything this Chatflow remembers is deleted: preferences, saved queries, what is often run, questions and session summaries. Preferences for all Chatflows stay. This cannot be undone (Export keeps a copy first).",
        { title: "Forget everything?", ok: "Forget everything", danger: true },
      ))
    )
      return;
    backend
      .ClearChatMemory(flowId)
      .then((n) => {
        toast(n ? `Forgot ${n} item${n === 1 ? "" : "s"}.` : "There was nothing to forget.");
        reload();
        memoryChanged();
      })
      .catch((x) => toast(String(x?.message || x), "error"));
  };
  const { items, sums, err, reload } = useChatMemory(flowId, q.trim(), version);
  useEffect(() => {
    backend.ChatMemorySettings?.().then(setSettings, () => {});
  }, []);
  const live = (items || []).filter((m) => m.status !== "forgotten" && m.kind !== "args");
  const gone = (items || []).filter((m) => m.status === "forgotten");
  return (
    <div className="mem-section">
      <small className="muted mem-used" title={used?.at ? "Sent " + ago(used.at) : undefined}>
        {memoryUsedText(used, started)}
      </small>
      <input
        className="mem-search"
        type="search"
        placeholder="Search: words, or kind:recipe year:2026"
        aria-label="Search the memory"
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
      {err && <small className="err-text">{err}</small>}
      {items === null && <Skeleton rows={2} />}
      {items && !live.length && !sums.length && (
        <small className="muted">
          {q ? "Nothing found." : "Nothing yet: it fills as you chat (preferences, recipes, what you run)."}
        </small>
      )}
      {MEMORY_KINDS.map(([kind, title]) => {
        const list = live.filter((m) => m.kind === kind);
        return list.length ? (
          <div key={kind} className="mem-group">
            <div className="ctx-sub">{title}</div>
            {list.map((m) => (
              <MemoryItem key={m.id} m={m} flowId={flowId} onChange={reload} onOpenSession={onOpenSession} />
            ))}
          </div>
        ) : null;
      })}
      {sums.length > 0 && (
        <div className="mem-group">
          <div className="ctx-sub">Earlier sessions</div>
          {sums.slice(0, 5).map((s) => (
            <button
              key={s.session}
              className="mem-sum"
              onClick={() => onOpenSession?.(s.flow, s.session)}
              title="Open that session"
            >
              <small className="muted">
                {ago(s.updated)}
                {s.argsSig ? " · " + s.argsSig.replaceAll(";", " · ").replaceAll("=", " ") : ""}
              </small>
              <span>{s.summary}</span>
              {(s.openQuestions || []).length > 0 && (
                <small className="muted">Left open: {s.openQuestions.join("; ")}</small>
              )}
            </button>
          ))}
        </div>
      )}
      {gone.length > 0 && (
        <div className="mem-group">
          <button className="link" onClick={() => setShowForgotten((x) => !x)}>
            {showForgotten ? "Hide" : "Show"} forgotten ({gone.length})
          </button>
          {showForgotten &&
            gone.map((m) => (
              <MemoryItem key={m.id} m={m} flowId={flowId} onChange={reload} onOpenSession={onOpenSession} />
            ))}
        </div>
      )}
      {off !== null && (
        <label
          className="mem-setting"
          title="Off: nothing is learned from this Chatflow's sessions or sent to its AI; what it holds stays"
        >
          <input type="checkbox" checked={!off} onChange={(e) => turn(!e.target.checked)} /> Remember this
          Chatflow's sessions
        </label>
      )}
      {off && (
        <small className="muted">Memory is off for this Chatflow: nothing new is learned or sent.</small>
      )}
      <div className="mem-tools">
        <button className="link" onClick={exportIt} title="Everything it remembers, as a Markdown file">
          Export
        </button>
        <button className="link danger" onClick={clearAll}>
          Forget everything…
        </button>
      </div>
      {settings && (
        <label className="mem-setting" title="One call with the agent's fastest model when a session ends">
          <input
            type="checkbox"
            checked={settings.aiSummaries}
            onChange={(e) =>
              backend
                .SaveChatMemorySettings({ aiSummaries: e.target.checked })
                .then(setSettings)
                .catch((x) => toast(String(x?.message || x), "error"))
            }
          />{" "}
          Sum up ended sessions with AI (all Chatflows)
        </label>
      )}
    </div>
  );
}

// memoryNote: /memory, as a note in the chat
export async function memoryNote(flowId) {
  const items = ((await backend.ChatMemory(flowId, "")) || []).filter(
    (m) => m.status !== "forgotten" && m.kind !== "args",
  );
  if (!items.length) return "Nothing remembered yet for this Chatflow.";
  const parts = [];
  for (const [kind, title] of MEMORY_KINDS) {
    const list = items.filter((m) => m.kind === kind);
    if (list.length)
      parts.push(
        `**${title}**\n\n` +
          list
            .slice(0, 10)
            .map(
              (m) =>
                `- ${m.text}${m.family === "*" ? " _(all Chatflows)_" : ""}${m.status === "guessed" ? " _(guessed)_" : ""}${m.status === "stale" ? " _(needs a check)_" : ""}${m.pinned ? " _(pinned)_" : ""}`,
            )
            .join("\n"),
      );
  }
  return (
    parts.join("\n\n") + "\n\nChange it in the Memory section of the Context panel, or `/forget <words>`."
  );
}

// forgetMatching: /forget <words>: forgets the items that contain the words
export async function forgetMatching(flowId, words) {
  const w = words.trim().toLowerCase();
  if (!w) return [];
  const found = ((await backend.ChatMemory(flowId, words)) || []).filter(
    (m) => m.status !== "forgotten" && m.kind !== "args" && m.text.toLowerCase().includes(w),
  );
  for (const m of found) await backend.UpdateChatMemory(flowId, m.id, { status: "forgotten" });
  if (found.length) memoryChanged();
  return found.map((m) => m.text);
}
