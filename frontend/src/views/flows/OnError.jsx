// "If it fails" for a step that calls something outside the flow (a tool,
// the AI, files for a context pack, an AI decision): try it again a few
// times, then stop the run or go on with a result set for a failure. The
// same limits are checked in internal/flow/retry.go.

export const canRetry = (n) =>
  ["tool", "ai", "context"].includes(n.type) || (n.type === "decision" && n.decide === "ai");

// onErrorSummary is the short line the Advanced section shows while closed.
export function onErrorSummary(n) {
  if (!canRetry(n)) return "";
  const parts = [];
  if (n.retries > 0) parts.push(`tries again ${n.retries}×`);
  if (n.onError === "continue") parts.push("goes on if it fails");
  return parts.join(", ");
}

export function OnErrorEditor({ n, set }) {
  if (!canRetry(n)) return null;
  const retries = n.retries || 0;
  const goesOn = n.onError === "continue";
  return (
    <div className="field fl-field fl-onerror">
      <span className="muted">If it fails</span>
      <span className="fl-trigger-every">
        try again
        <select
          value={retries}
          aria-label="Retries"
          onChange={(e) => set("retries", +e.target.value || undefined)}
        >
          {[0, 1, 2, 3, 4, 5].map((x) => (
            <option key={x} value={x}>
              {x === 0 ? "no" : x}
            </option>
          ))}
        </select>
        {retries > 0 && (
          <>
            time{retries === 1 ? "" : "s"}, first after
            <input
              type="number"
              min={1}
              max={60}
              value={n.retryDelay || 2}
              aria-label="Seconds before the first retry"
              onChange={(e) => set("retryDelay", Math.max(1, Math.min(60, +e.target.value || 2)))}
            />
            seconds
          </>
        )}
      </span>
      {retries > 0 && (
        <small className="muted">Each wait is twice the one before it, at most a minute.</small>
      )}
      <div className="seg" role="group" aria-label="If it still fails">
        {[
          ["", "Stop the steps after it"],
          ["continue", "Go on with a fallback result"],
        ].map(([k, l]) => (
          <button
            key={k || "stop"}
            type="button"
            aria-pressed={(n.onError || "") === k}
            onClick={() => set("onError", k || undefined)}
          >
            {l}
          </button>
        ))}
      </div>
      {goesOn && (
        <>
          <textarea
            rows={2}
            value={n.errorOutput || ""}
            aria-label="Result when it fails"
            placeholder="The result the steps after it get, e.g. No data ({{error}})"
            onChange={(e) => set("errorOutput", e.target.value || undefined)}
          />
          <small className="muted">
            Empty gives them nothing. {"{{error}}"} is what went wrong; other variables work as in any field.
          </small>
        </>
      )}
    </div>
  );
}
