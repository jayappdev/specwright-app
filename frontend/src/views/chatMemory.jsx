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
