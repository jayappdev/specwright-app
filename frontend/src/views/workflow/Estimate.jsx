// What a step, or the rest of the workflow, will cost: Copilot premium
// requests (or dollars for Claude, from the history), as a range when a
// step can run more than once (core/estimate.go).
import { useEffect, useState } from "react";
import { backend } from "../../api/backend.js";

export function fmtCost(e) {
  if (!e || !e.unit) return "";
  const n = (v) => (e.unit === "usd" ? "$" + v.toFixed(2) : String(Math.round(v)));
  const r = e.low === e.high ? n(e.low) : n(e.low) + "–" + n(e.high);
  return e.unit === "usd" ? "≈ " + r : "≈ " + r + " premium " + (e.high === 1 ? "request" : "requests");
}

function title(e) {
  return [(e.runs || []).join(", "), e.basis && "Each run: " + e.basis].filter(Boolean).join(". ");
}

// StepEstimate: the pill in a step's header. key re-reads it when the
// model changes.
export function StepEstimate({ step, model }) {
  const [e, setE] = useState(null);
  useEffect(() => {
    let live = true;
    backend
      .StepEstimate(step)
      .then((x) => live && setE(x))
      .catch(() => live && setE(null));
    return () => (live = false);
  }, [step, model]);
  if (!e?.unit) return null;
  return (
    <span className="est-pill" title={title(e)}>
      {fmtCost(e)}
    </span>
  );
}

// WorkflowEstimate: the rest of the workflow, on the Run tab.
export function WorkflowEstimate({ version }) {
  const [w, setW] = useState(null);
  useEffect(() => {
    let live = true;
    backend
      .EstimateWorkflow()
      .then((x) => live && setW(x))
      .catch(() => live && setW(null));
    return () => (live = false);
  }, [version]);
  if (!w?.unit || !w.steps?.length) return null;
  return (
    <details className="est-total">
      <summary>
        Steps left: <strong>{fmtCost(w)}</strong>
      </summary>
      <table className="est-table">
        <tbody>
          {w.steps.map((s) => (
            <tr key={s.step} title={title(s)}>
              <td>{s.title}</td>
              <td className="muted">{s.model}</td>
              <td className="est-n">{s.unit ? fmtCost(s).replace(/ premium requests?/, "") : "—"}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {w.basis && <p className="muted est-note">{w.basis}</p>}
    </details>
  );
}
