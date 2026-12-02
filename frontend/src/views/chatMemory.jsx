// Chatflow memory in the UI (docs/design/2026-12-02-chatflow-memory.md,
// step 1): arguments used before, offered in the start forms (Chats and Run
// flows), and the questions asked most, offered as starters.
import { useEffect, useState } from "react";
import { backend } from "../backend.js";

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
