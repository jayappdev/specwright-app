// Tools › Save: save a tool to the project, publish a managed one (admin),
// or approve a Copilot extension's tool.
import { S } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { approveCopilotTool } from "../CopilotExts.jsx";
import { saveTool } from "./model.jsx";

export function CopilotSaveStage({ d, set }) {
  return (
    <div className="card">
      <h3>{d.status === "needs approval" ? "Approve this Copilot extension tool?" : "Nothing to save"}</h3>
      <p className="wf-desc">
        {d.status === "needs approval" ? (
          "Approving reads the extension's tools again from its current files and lets agents and flows use them."
        ) : (
          <>
            Copilot extension tools are saved by their files in <code className="inline-code">{d.dir}</code>;
            it is approved and available to agents and flows.
          </>
        )}
      </p>
      <div className="row-actions">
        <button className="btn secondary" onClick={() => set("stage", "test")}>
          Back
        </button>
        {d.status === "needs approval" && (
          <button className="btn primary" onClick={() => approveCopilotTool(d)}>
            Approve for agents
          </button>
        )}
      </div>
    </div>
  );
}

export function PublishStage({ tb, d, set }) {
  const passed = tb.test?.pass,
    v = d.managed?.version;
  return (
    <div className="card admin-card">
      <div className="card-head">
        <Icon.lock />
        <h3>Publish as a managed tool</h3>
        <span className="badge badge-warn">admin</span>
      </div>
      <p className="wf-desc">
        Managed tools are global: every project in this app can use them, and regular users can run and test
        them but never change, replace or remove them. The tool is signed with your admin key; any edit made
        outside admin mode breaks the signature and the app stops running it.
      </p>
      <dl className="kv" style={{ marginTop: 12 }}>
        <dt>Name</dt>
        <dd>
          <code>{d.name}</code>
        </dd>
        <dt>Version</dt>
        <dd>{v ? `v${v} → v${v + 1}` : "v1 (new)"}</dd>
        <dt>Runtime</dt>
        <dd>{d.lang || "Bash"}</dd>
        <dt>Secrets</dt>
        <dd>
          {(d.secrets || []).map((x) => x.name).join(", ") || "none"}{" "}
          <span className="muted">(each user supplies values from their environment or when asked)</span>
        </dd>
        <dt>Test</dt>
        <dd>
          {passed ? (
            <>
              <span className="badge badge-ok">passed</span> {tb.testPrompt}
            </>
          ) : (
            <span className="badge badge-warn">not passed</span>
          )}
        </dd>
        <dt>Signed by</dt>
        <dd>
          {S.admin?.name} <code className="inline-code">{S.admin?.keyId}</code>
        </dd>
      </dl>
      {!passed && (
        <div className="banner" style={{ marginTop: 10, borderColor: "var(--warn)" }}>
          Managed tools must pass a test before they are published.
        </div>
      )}
      {!S.admin?.unlocked && (
        <div className="banner error" style={{ marginTop: 10 }}>
          Admin mode is locked. Unlock it on the Admin screen to publish.
        </div>
      )}
      <div className="row-actions">
        <button className="btn secondary" onClick={() => set("stage", "test")}>
          Back
        </button>
        <button className="btn primary" disabled={!passed || !S.admin?.unlocked} onClick={saveTool}>
          {v ? "Publish new version" : "Publish to all projects"}
        </button>
      </div>
    </div>
  );
}

export function SaveStage({ tb, d, set }) {
  const passed = tb.test?.pass,
    npm = d.kind === "npm";
  return (
    <div className="card">
      <h3>{npm ? "Approve this npm script?" : "Where should this tool live?"}</h3>
      {!npm && (
        <div className="setup-choices" role="radiogroup" aria-label="Scope" style={{ marginTop: 8 }}>
          <button
            type="button"
            role="radio"
            aria-checked={tb.scope === "project"}
            className={"setup-choice" + (tb.scope === "project" ? " active" : "")}
            onClick={() => set("scope", "project")}
          >
            <strong>Project-specific</strong>
            <span className="muted">
              Only this project. Saved to <code>.codegen/tools/project/</code> and listed in{" "}
              <code>.codegen/extensions.json</code>.
            </span>
          </button>
          <button
            type="button"
            role="radio"
            aria-checked={tb.scope === "global"}
            className={"setup-choice" + (tb.scope === "global" ? " active" : "")}
            onClick={() => set("scope", "global")}
          >
            <strong>Global (corporate)</strong>
            <span className="muted">
              Every project can use it once a library owner reviews it in the corporate catalog.
            </span>
          </button>
        </div>
      )}
      <dl className="kv" style={{ marginTop: 12 }}>
        <dt>Name</dt>
        <dd>
          <code>{d.name}</code>
        </dd>
        <dt>Runtime</dt>
        <dd>{d.lang || "Bash"}</dd>
        <dt>Parameters</dt>
        <dd>{(d.params || []).map((p) => p.name + (p.required ? "" : "?")).join(", ") || "none"}</dd>
        <dt>Secrets</dt>
        <dd>
          {(d.secrets || []).map((s) => s.name).join(", ") || "none"}{" "}
          <span className="muted">(names only; values stay on this computer)</span>
        </dd>
        <dt>Test</dt>
        <dd>
          {passed ? (
            <>
              <span className="badge badge-ok">passed</span> {tb.testPrompt}
            </>
          ) : (
            <span className="badge badge-warn">not passed</span>
          )}
        </dd>
        <dt>Approval</dt>
        <dd>
          Saving approves this exact {npm ? "command" : "script"} for agents. Any later change needs a new
          approval.
        </dd>
      </dl>
      {!passed && !npm && (
        <div className="banner" style={{ marginTop: 10, borderColor: "var(--warn)" }}>
          The tool has not passed a test.{" "}
          {tb.scope === "global"
            ? "Global tools must pass a test before they can be submitted."
            : "You can still save it to this project, marked untested."}
        </div>
      )}
      <div className="row-actions">
        <button className="btn secondary" onClick={() => set("stage", npm ? "review" : "test")}>
          Back
        </button>
        <button
          className="btn primary"
          disabled={!npm && !passed && tb.scope === "global"}
          onClick={saveTool}
        >
          {npm
            ? "Approve for agents"
            : tb.scope === "global"
              ? "Submit to global catalog"
              : d.status === "needs approval"
                ? "Approve and save"
                : tb.editing
                  ? "Update project tool"
                  : "Save to project"}
        </button>
      </div>
    </div>
  );
}
