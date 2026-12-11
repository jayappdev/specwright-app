import { ModelPicker } from "../../ModelPicker.jsx";
import { ProjectPicker } from "../../ProjectPicker.jsx";
import { S, update, saveWorkflow } from "../../store.js";
import { statePill } from "./steps.jsx";
import { trackOf } from "./tracks.jsx";
import { AutopilotSwitch } from "./notes.jsx";

// the step's heading: its number, title, command, state, models and Autopilot
export function StepHeader({ i, st, state, wf }) {
  return (
    <header className="view-head">
      <h1>
        {i + 1} · {st.title}{" "}
        <span className="muted" style={{ fontWeight: 400, fontSize: ".7em" }}>
          <code>{st.cmd}</code>
        </span>
      </h1>
      {statePill(state)}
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
          label="Model for workflow steps"
          value={S.wf.model || ""}
          disabled={state === "running"}
          onChange={(v) => {
            S.wf.model = v;
            update();
            saveWorkflow();
          }}
        />
      </span>
      {trackOf(wf).id !== "feature" && (
        <span
          className="wf-model"
          title="Discover, Root cause, Inventory and Map only read the code and write documents: a cheaper model is often enough"
        >
          <span className="muted">Reading steps</span>
          <ModelPicker
            compact
            label="Model for reading steps"
            value={S.wf.readModel || ""}
            disabled={state === "running"}
            onChange={(v) => {
              S.wf.readModel = v;
              update();
              saveWorkflow();
            }}
          />
        </span>
      )}
    </header>
  );
}
