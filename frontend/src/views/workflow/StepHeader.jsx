import { AUTO, ModelPicker } from "../../ModelPicker.jsx";
import { ProjectPicker } from "../../ProjectPicker.jsx";
import { S, update, saveWorkflow } from "../../store.js";
import { statePill } from "./steps.jsx";
import { trackOf } from "./tracks.jsx";
import { AutopilotSwitch } from "./notes.jsx";
import { autoModelFor } from "./models.js";
import { StepEstimate } from "./Estimate.jsx";

const AUTO_NOTE = "The most capable model for specs and plans, an everyday one for the rest";

// the step's heading: where it is in the workflow, its title, command and
// state, then its model, project and Autopilot
export function StepHeader({ i, st, state, wf }) {
  return (
    <header className="view-head rs-head">
      <div className="rs-title">
        <span className="rs-eyebrow">
          Step {i + 1} of {wf.steps.length}
        </span>
        <h1>{st.title}</h1>
        <span className="rs-sub">
          <code className="rs-cmd">{st.cmd}</code>
          {statePill(state)}
        </span>
      </div>
      {trackOf(wf).id !== "feature" && <AutopilotSwitch wf={wf} />}
      {(S.ws.projects || []).length > 0 && (
        <span className="wf-project" title="Each project has its own workflow progress">
          <ProjectPicker
            value={S.ws.speckit?.project || ""}
            disabled={state === "running" || state === "paused"}
            onNew={() => {
              S.sk = { ...(S.sk || {}), newMode: true, name: "", result: null };
              S.view = "inputs";
              update();
              setTimeout(() => document.querySelector(".sk-card")?.scrollIntoView({ block: "start" }), 50);
            }}
          />
        </span>
      )}
      <span className="wf-model">
        <ModelPicker
          compact
          label="Model"
          value={S.wf.autoModels ? AUTO : S.wf.model || ""}
          auto={{ note: AUTO_NOTE, model: autoModelFor(st.cmd) }}
          disabled={state === "running"}
          onChange={(v) => {
            S.wf.autoModels = v === AUTO;
            S.wf.model = v === AUTO ? "" : v;
            update();
            saveWorkflow();
          }}
        />
      </span>
      <StepEstimate
        step={st.id}
        model={(S.wf.autoModels ? "auto" : S.wf.model) + S.setup.provider + (S.wfSaved || 0)}
      />
    </header>
  );
}
