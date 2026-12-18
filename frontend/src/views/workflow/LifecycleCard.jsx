import { useEffect, useState } from "react";
import { backend } from "../../api/backend.js";
import { S, isCopilot, fmtK } from "../../store.js";
import { STATE_LABEL, stepState } from "./steps.jsx";
import { Lifecycle, LifecycleStrip } from "./Lifecycle.jsx";
import { NextActions } from "./notes.jsx";
import { WorkflowEstimate } from "./Estimate.jsx";
import { Badge } from "../../ui.jsx";

// the lifecycle card: the diagram (or its one-line strip), totals and what comes next
// Spend: what every run of the workflow spent (reruns, rejected and
// failed runs too: core.WorkflowSpend), not only each step's latest run.
function Spend({ t, version }) {
  const [s, setS] = useState(null);
  useEffect(() => {
    let live = true;
    backend
      .WorkflowSpend()
      .then((x) => live && setS(x))
      .catch(() => live && setS(null));
    return () => (live = false);
  }, [version]);
  const premium = s ? s.premiumRequests : t.premium,
    usd = s ? s.costUSD : t.usd;
  return (
    <Badge title={s ? `All ${s.runs} runs of this workflow` : undefined}>
      {isCopilot() ? premium + " premium req" : "$" + usd.toFixed(3)}
    </Badge>
  );
}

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
            <Badge>{fmtK(t.in + t.out)} tokens</Badge>
            <Spend t={t} version={wf.steps.map((s) => s.status + s.lastRun).join()} />
            <Badge>{t.tools} tool calls</Badge>
            <Badge>{t.files} files</Badge>
          </>
        )}
        <span className="muted lc-where u-ml-auto">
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
              <i className="u-border-ok" />
              approved
            </span>
            <span>
              <i className="u-border-warn" />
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
      {!allDone && (
        <WorkflowEstimate
          version={
            wf.steps.map((s) => s.status).join() +
            (wf.autoModels ? "auto" : wf.model) +
            t.premium +
            (S.wfSaved || 0)
          }
        />
      )}
    </div>
  );
}
