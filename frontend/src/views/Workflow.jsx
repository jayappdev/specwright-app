import { useRef } from "react";
import { Pane } from "../Pane.jsx";
import {
  S,
  update,
  saveWorkflow,
  currentStep,
  wfComplete,
  totals,
  loadStepEvents,
  downloadProjectZip,
} from "../store.js";
import { stepIndex } from "./stepIndex.js";
import { Icon } from "../ui.jsx";
import { StepQueue } from "./StepQueue.jsx";
import { OpenQuestionsCard } from "./OpenQuestions.jsx";
import { BuildCheckCard, NEEDS_BUILD } from "./BuildCheck.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { agentLabel } from "./Setup.jsx";
import { RunPanel } from "../components/RunPanel.jsx";
import { StepPeople, TrackLead } from "../components/Harness.jsx";
import { moving, stepState, trackMove } from "./workflow/steps.jsx";
import { trackOf } from "./workflow/tracks.jsx";
import { CodeMapNote, ImpactNote, SliceCount } from "./workflow/notes.jsx";
import { StepList } from "./workflow/StepList.jsx";
import { LifecycleCard } from "./workflow/LifecycleCard.jsx";
import { StepHeader } from "./workflow/StepHeader.jsx";
import { GateCard } from "./workflow/GateCard.jsx";
import { StepEditor } from "./workflow/StepEditor.jsx";
import { ReadyCard } from "./workflow/ReadyCard.jsx";

export function Workflow() {
  if (!S.ws || !S.wf) return <NeedWorkspace what="the workflow" />;
  const wf = S.wf;
  if (!wf.steps?.length)
    return (
      <section className="view">
        <p className="muted">This workflow has no steps yet. Pick a kind of work above to start one.</p>
      </section>
    );
  const i = stepIndex(S.sel, wf.steps.length),
    st = wf.steps[i],
    state = stepState(wf, i),
    cur = stepIndex(currentStep(wf), wf.steps.length);
  const allDone = wfComplete(wf);
  trackMove(wf, cur);
  const mv = moving(wf);
  // the whole picture while moving to the next step; compact once settled
  const lcFull = !!mv || !!S.layout["wf:lc:full"];
  const rail = !mv && !S.layout["wf:steps:full"];
  const keep = (k) => {
    if (S.layout[k]) delete S.layout[k];
    else S.layout[k] = 1;
    update();
  };
  const editable = !["running", "paused"].includes(state);
  const evs = st.lastRun ? S.events[st.lastRun] || [] : [];
  // a run waiting at its gate (not one that ended: a tracked step waits
  // for its items after its runs, StepQueue.jsx)
  const gate =
    state === "paused" && !evs.some((e) => e.type === "run.end")
      ? [...evs].reverse().find((e) => e.type === "gate.wait")?.gate || "approval"
      : null;
  const blocking = S.harness?.steps?.find((x) => x.rule.step === st.id)?.blocking || [];
  const prov = S.setup.provider;
  const checks = [
    [
      i === 0 || wf.steps[i - 1].status === "done",
      i === 0 ? "No earlier step" : `${wf.steps[i - 1].title} approved`,
    ],
    [!!st.input.trim(), "Inputs collected"],
    [prov && prov !== "skipped", `Agent: ${agentLabel()}${S.setup.source ? " · " + S.setup.source : ""}`],
  ];
  // the backend refuses /speckit.* steps until Spec Kit is set up for the project (hub.go RunStep)
  const needsSpecKit = st.cmd.startsWith("/speckit") && !S.ws.speckit?.initialized;
  if (st.cmd.startsWith("/speckit")) checks.push([!needsSpecKit, "Spec Kit set up for this project"]);
  const canRun = checks.every((c) => c[0]) && editable;
  const t = totals();
  const opts = st.options;
  const edit = (k, v) => {
    st[k] = v;
    update();
    saveWorkflow();
  };
  // In Spatial canvas what asks you to decide (the gate, open questions)
  // sits in a column beside the step's cards (wireframe "Spec · Run").
  const spatial = S.appearance.skin === "spatial";
  const questions = trackOf(wf).id !== "feature" && (
    <OpenQuestionsCard st={st} waiting={!!gate} autopilot={wf.autopilot} />
  );
  const gateCard = gate && <GateCard blocking={blocking} gate={gate} i={i} st={st} wf={wf} evs={evs} />;
  return (
    <div className={"wf" + (rail ? " wf-rail" : "") + (mv ? " wf-moving wf-" + mv.phase : "")}>
      {!rail && (
        <Pane k="wf" v="--pane-l" pane=".wf-steps" min={200} max={420} label="Resize the step list" />
      )}
      <StepList allDone={allDone} cur={cur} i={i} keep={keep} mv={mv} rail={rail} wf={wf} />
      <div className="wf-pane">
        <LifecycleCard allDone={allDone} cur={cur} keep={keep} lcFull={lcFull} t={t} wf={wf} />

        <StepHeader i={i} st={st} state={state} wf={wf} />
        <Split on={spatial} side={[gateCard, questions]}>
          {wf.steps.some((x) => x.id === "implement" && x.status === "done") && (
            <div className="banner ok zip-banner">
              <Icon.check />{" "}
              <span>
                <b>Implementation is done.</b> Download the whole project
                {S.ws.speckit?.project ? (
                  <>
                    {" "}
                    (<code className="inline-code">{S.ws.speckit.project}/</code> with the skills, rules and
                    diagrams it uses)
                  </>
                ) : null}{" "}
                as one zip.
              </span>
              <button className="btn primary" disabled={S.zipBusy} onClick={() => downloadProjectZip(true)}>
                {S.zipBusy ? "Zipping…" : "Download project (.zip)"}
              </button>
            </div>
          )}
          {i !== cur && !allDone && state !== "locked" && (
            <div className="banner">
              You are viewing <b>{st.title}</b>. The workflow is currently at <b>{wf.steps[cur].title}</b>.{" "}
              <button
                className="link"
                onClick={() => {
                  S.sel = cur;
                  update();
                  loadStepEvents(cur);
                }}
              >
                Go to current step
              </button>
            </div>
          )}
          {trackOf(wf).id !== "feature" && <ImpactNote wf={wf} st={st} />}
          {st.id === "discover" && <CodeMapNote wf={wf} />}
          {trackOf(wf).id !== "feature" &&
            (st.id === "discover" || NEEDS_BUILD.has(st.cmd)) &&
            state !== "done" && <BuildCheckCard st={st} />}
          {trackOf(wf).intro && i === 0 && state !== "done" && (
            <div className="banner wf-bug-note">
              <Icon.info />{" "}
              <span>
                <b>{trackOf(wf).name}.</b> {trackOf(wf).intro} Each {trackOf(wf).next} keeps its documents in{" "}
                <code className="inline-code">{trackOf(wf).folder}/NNN-…/</code>.
              </span>
            </div>
          )}
          {wf.id?.startsWith("speckit") && <StepPeople stepId={st.id} locked={!editable} />}
          {!wf.id?.startsWith("speckit") && <TrackLead wf={wf} stepId={st.id} />}
          <StepQueue step={st} />
          {!spatial && questions}
          {trackOf(wf).slices && i >= wf.steps.findIndex((x) => x.id === "slices") && <SliceCount />}
          {!spatial && gateCard}
          {state === "locked" && (
            <div className="banner wf-locked">
              <Icon.lock />
              <span>
                <b>{st.title}</b> is locked until <b>{wf.steps[i - 1].title}</b> is approved. You can prepare
                its inputs and instructions now.
              </span>
              {i !== cur && !allDone && (
                <button
                  className="btn secondary"
                  onClick={() => {
                    S.sel = cur;
                    update();
                    loadStepEvents(cur);
                  }}
                >
                  Go to {wf.steps[cur].title}
                </button>
              )}
            </div>
          )}
          {state === "interrupted" && (
            <div className="banner error">
              The app closed while this step was running. Run it again to continue.
            </div>
          )}

          <StepEditor edit={edit} editable={editable} opts={opts} st={st} />

          <ReadyCard canRun={canRun} checks={checks} editable={editable} opts={opts} st={st} state={state} />
          {S.appearance.skin === "spatial" ? (
            <RunDrawer st={st} evs={evs} running={state === "running"} />
          ) : (
            <RunPanel st={st} evs={evs} running={state === "running"} />
          )}
        </Split>
      </div>
    </div>
  );
}

// Split: the step's cards, and beside them (Spatial canvas) a column for
// what waits on you. The column hides when it has nothing to show, and
// folds under the cards in a narrow pane (spatial-spec.css).
function Split({ on, side, children }) {
  if (!on) return children;
  return (
    <div className="wf-split">
      <div className="wf-main">{children}</div>
      <aside className="wf-side" aria-label="Waiting on you">
        {side}
      </aside>
    </div>
  );
}

// RunDrawer: in Spatial canvas the run panel is a drawer along the bottom
// of the step (plan 5.7): a bar with the run's state that stays in view,
// raised to show the panel. It starts raised while the step runs or has
// run, and remembers a raise or a lower.
const RP_KEY = "spec:rp:open";
function RunDrawer({ st, evs, running }) {
  const open = S.layout[RP_KEY] ?? (running || evs.length > 0);
  const box = useRef(null);
  // raised, the panel opens where the bar is and comes into view; lowered,
  // the bar stays at the foot of the screen (spatial-spec.css)
  const toggle = () => {
    S.layout[RP_KEY] = !open;
    update();
    if (!open)
      requestAnimationFrame(() => box.current?.scrollIntoView({ block: "nearest", behavior: "smooth" }));
  };
  const status = running ? "Running" : evs.length ? "Last run" : "Not run yet";
  return (
    <section ref={box} className={"rp-drawer" + (open ? " open" : "")} aria-label="Run">
      <button type="button" className="rp-drawer-bar" aria-expanded={open} onClick={toggle}>
        <span className={"rp-drawer-dot" + (running ? " live" : "")} aria-hidden="true" />
        <b>Run</b>
        <span className="muted">
          {status} · {st.title}
        </span>
        <span className="rp-drawer-hint muted">{open ? "Lower" : "Raise"}</span>
      </button>
      {open && (
        <div className="rp-drawer-body">
          <RunPanel st={st} evs={evs} running={running} />
        </div>
      )}
    </section>
  );
}
