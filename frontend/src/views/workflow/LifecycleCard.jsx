import { isCopilot, fmtK } from "../../store.js";
import { STATE_LABEL, stepState } from "./steps.jsx";
import { Lifecycle, LifecycleStrip } from "./Lifecycle.jsx";
import { NextActions } from "./notes.jsx";

// the lifecycle card: the diagram (or its one-line strip), totals and what comes next
export function LifecycleCard({ allDone, cur, keep, lcFull, t, wf }) {
  return (
    <div className={"card lc-card" + (lcFull ? "" : " is-collapsed")}>
      <div className="card-head">
        <h3>
          <button
            className="lc-toggle"
            aria-expanded={lcFull}
            aria-controls="lc-body"
            title={
              lcFull ? "Fold the lifecycle to one line" : "Show the lifecycle diagram in full, and keep it"
            }
            onClick={() => keep("wf:lc:full")}
          >
            <span className="lc-caret" aria-hidden="true">
              {lcFull ? "▾" : "▸"}
            </span>{" "}
            Lifecycle
          </button>
        </h3>
        {!lcFull && <LifecycleStrip wf={wf} cur={cur} allDone={allDone} />}
        {t.in > 0 && (
          <>
            <span className="badge">{fmtK(t.in + t.out)} tokens</span>
            <span className="badge">{isCopilot() ? t.premium + " premium req" : "$" + t.usd.toFixed(3)}</span>
            <span className="badge">{t.tools} tool calls</span>
            <span className="badge">{t.files} files</span>
          </>
        )}
        <span className="muted lc-where" style={{ marginLeft: "auto" }}>
          Step {cur + 1} of {wf.steps.length} · {wf.steps[cur].title} · {STATE_LABEL[stepState(wf, cur)]}
        </span>
      </div>
      {lcFull && (
        <div id="lc-body" className="lc-body">
          <div className="lc-scroll">
            <Lifecycle wf={wf} />
          </div>
          <div className="lc-legend">
            <span>
              <i style={{ borderColor: "var(--focus)" }} />
              current
            </span>
            <span>
              <i style={{ borderColor: "var(--ok)" }} />
              approved
            </span>
            <span>
              <i style={{ borderColor: "var(--warn)" }} />
              awaiting approval
            </span>
            <span>
              <i className="dash" />
              locked
            </span>
            <span>
              <b className="gate" />
              approval gate
            </span>
            {allDone && <NextActions wf={wf} link />}
          </div>
        </div>
      )}
      {!lcFull && allDone && (
        <div className="row-actions">
          <NextActions wf={wf} />
        </div>
      )}
    </div>
  );
}
