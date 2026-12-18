import { S, update, loadStepEvents } from "../../store.js";
import { Icon, Badge } from "../../ui.jsx";
import { RunSettings } from "../../components/RunSettings.jsx";
import { STATE_LABEL, stepState } from "./steps.jsx";

// the step list beside the step (a rail of numbers once settled)
export function StepList({ allDone, cur, i, keep, mv, rail, wf }) {
  return (
    <nav className="wf-steps" aria-label={wf.name + " steps"}>
      <div className="wf-steps-head">
        <h1>{wf.name}</h1>
        <button
          className="icon-btn wf-rail-btn"
          aria-pressed={!rail}
          title={rail ? "Show the step list in full, and keep it" : "Fold the step list to a narrow rail"}
          aria-label={rail ? "Show the step list in full" : "Fold the step list"}
          onClick={() => keep("wf:steps:full")}
        >
          {rail ? "»" : "«"}
        </button>
      </div>
      {wf.steps.map((s, k) => {
        const ks = stepState(wf, k);
        return (
          <button
            key={s.id}
            className={
              "wf-step" +
              (k === i ? " active" : "") +
              (mv && k === mv.to ? " wf-arrive" : "") +
              (mv && k >= mv.from && k < mv.to ? " wf-approved" : "")
            }
            title={rail ? `${k + 1}. ${s.title}: ${STATE_LABEL[ks]}` : undefined}
            aria-current={k === cur ? "step" : undefined}
            onClick={() => {
              S.sel = k;
              update();
              loadStepEvents(k);
            }}
          >
            <span className={"card-index" + (ks === "done" ? " done" : "")}>
              {ks === "done" ? <Icon.check /> : k + 1}
            </span>
            <span className="grow">
              {s.title}
              {s.optional && <span className="muted"> (optional)</span>}
              {k === cur && !allDone && (
                <>
                  {" "}
                  <Badge tone="info">current</Badge>
                </>
              )}
              <code>{s.cmd}</code>
              {S.appearance.skin === "spatial" && <small className="wf-step-state">{STATE_LABEL[ks]}</small>}
            </span>
          </button>
        );
      })}
      <p className="wf-gate-note">
        After every gated step the run stops for your approval. It moves to the next step only when you
        approve.
      </p>
      <RunSettings wf={wf} />
    </nav>
  );
}
