// Tools › Review: the generated tool in tabs (overview, script, output shape,
// dependencies, secrets), refined by hand or by asking the AI.
import { DecisionLog } from "./DecisionLog.jsx";
import { ModelPicker } from "../../ModelPicker.jsx";
import { HeadingPicker } from "../../listLayout.jsx";
import { S, update } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { StatusBadge } from "../Wizard.jsx";
import { AiProgress } from "../../AiProgress.jsx";
import { DepsCard, SecretsCard, entryFile } from "./Cards.jsx";
import { JSON_TYPES, OutputShapeCard, ShapeEditor } from "./Shapes.jsx";
import { generate, PARAM_KINDS, renameTool, archiveTool } from "./model.jsx";

export function ReviewStage({ tb, d, set, setD }) {
  const npm = d.kind === "npm";
  // the Review step in tabs, so the script is not 1,700 px down the page
  const RT = [
    ["overview", "Overview", npm ? null : d.params.length],
    ["script", npm ? "Command" : "Script"],
    ["data", "Output shape"],
    ...(npm
      ? []
      : [
          ["deps", "Dependencies", (d.deps || []).length],
          ["secrets", "Secrets", (d.secrets || []).length],
        ]),
  ];
  const rt = RT.some(([k]) => k === tb.rtab) ? tb.rtab : "overview";
  return (
    <>
      <fieldset className="ro-fieldset" disabled={!!tb.ro}>
        <div className="tabs tl-rtabs" role="tablist" aria-label="Review the tool">
          {RT.map(([k, l, n]) => (
            <button
              key={k}
              type="button"
              role="tab"
              className="tab"
              aria-selected={rt === k}
              onClick={() => set("rtab", k)}
            >
              {l}
              {n ? <span className="badge">{n}</span> : null}
            </button>
          ))}
        </div>
        {rt === "overview" && (
          <>
            <div className="card">
              <div className="card-head">
                <h3>{npm ? "npm script" : "Generated tool"}</h3>
                <span className="badge">revision {d.revision || 1}</span>
                <span className="badge badge-info">{d.lang || "Bash"}</span>
                {npm && <StatusBadge s={d.status} />}
              </div>
              <div className="two-col">
                <label className="field">
                  <span className="muted">Name</span>
                  <input
                    value={d.name}
                    disabled={npm}
                    style={{ fontFamily: "var(--font-mono)" }}
                    onChange={(e) => setD("name", e.target.value)}
                  />
                </label>
                <label className="field">
                  <span className="muted">Description (what the agent sees)</span>
                  <input value={d.desc} onChange={(e) => setD("desc", e.target.value)} />
                </label>
              </div>
              {npm && (
                <p className="muted" style={{ marginTop: 8 }}>
                  From <code className="inline-code">package.json</code> →{" "}
                  <code className="inline-code">scripts["ext:{d.name}"]</code>. Agents can run it only after
                  you approve it; editing the script in package.json withdraws the approval. Needs Node.js
                  {S.info?.node ? "" : " (not found on PATH)"}.
                </p>
              )}
            </div>
            {!npm && (
              <div className="card">
                <h3>Parameters</h3>
                <p className="wf-desc">
                  The agent fills these when it calls the tool. Use{" "}
                  <code className="inline-code">{"{{name}}"}</code> in the command.
                </p>
                <table className="table">
                  <thead>
                    <tr>
                      <th>Name</th>
                      <th>Type</th>
                      <th>Required</th>
                      <th>Description</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {d.params
                      .map((p, k) => (
                        <tr key={k}>
                          <td>
                            <input
                              aria-label="Parameter name"
                              value={p.name}
                              style={{ width: "100%", fontFamily: "var(--font-mono)" }}
                              onChange={(e) => {
                                p.name = e.target.value;
                                update();
                              }}
                            />
                          </td>
                          <td>
                            <select
                              aria-label="Type"
                              value={(p.type || "string") + "|" + (p.format || "")}
                              style={{ width: "100%" }}
                              onChange={(e) => {
                                const [t, f] = e.target.value.split("|");
                                p.type = t;
                                if (f) p.format = f;
                                else delete p.format;
                                update();
                              }}
                            >
                              {!PARAM_KINDS.some(
                                ([v]) => v === (p.type || "string") + "|" + (p.format || ""),
                              ) && (
                                <option value={(p.type || "string") + "|" + (p.format || "")}>
                                  {p.type}
                                  {p.format ? " · " + p.format : ""}
                                </option>
                              )}
                              {PARAM_KINDS.map(([v, l]) => (
                                <option key={v} value={v}>
                                  {l}
                                </option>
                              ))}
                            </select>
                          </td>
                          <td>
                            <input
                              type="checkbox"
                              aria-label="Required"
                              checked={!!p.required}
                              onChange={(e) => {
                                p.required = e.target.checked;
                                update();
                              }}
                            />
                          </td>
                          <td>
                            <input
                              aria-label="Description"
                              value={p.desc}
                              style={{ width: "100%" }}
                              onChange={(e) => {
                                p.desc = e.target.value;
                                update();
                              }}
                            />
                          </td>
                          <td>
                            <button
                              className="link"
                              onClick={() => {
                                d.params.splice(k, 1);
                                update();
                              }}
                            >
                              Remove
                            </button>
                          </td>
                        </tr>
                      ))
                      .flatMap((row, k) => [
                        row,
                        ...(JSON_TYPES.test(d.params[k].type || "")
                          ? [
                              <tr key={"s" + k} className="param-shape">
                                <td colSpan={5}>
                                  <ShapeEditor
                                    label={`Shape of ${d.params[k].name || "this parameter"}`}
                                    hint="Example JSON or a JSON Schema. The agent is given its fields, compactly, when it fills this parameter in."
                                    value={d.params[k].schema}
                                    onChange={(v) => {
                                      d.params[k].schema = v;
                                      update();
                                    }}
                                  />
                                </td>
                              </tr>,
                            ]
                          : []),
                      ])}
                  </tbody>
                </table>
                <div className="row-actions">
                  <button
                    className="btn secondary"
                    onClick={() => {
                      d.params.push({ name: "", type: "string", required: false, desc: "" });
                      update();
                    }}
                  >
                    + Add parameter
                  </button>
                </div>
              </div>
            )}
          </>
        )}
        {rt === "data" && <OutputShapeCard d={d} test={tb.test} />}
        {rt === "deps" && !npm && <DepsCard d={d} scope={tb.scope} />}
        {rt === "secrets" && !npm && <SecretsCard d={d} />}
        {rt === "script" && (
          <div className="card">
            <div className="card-head">
              <h3>{npm ? "Command" : "Script"}</h3>
              <code className="inline-code">{d.command}</code>
            </div>
            {!npm &&
              (d.deps?.length ? (
                <p className="muted" style={{ marginBottom: 8 }}>
                  The app writes the command for tools with dependencies: it runs{" "}
                  <code className="inline-code">{entryFile(d.lang)}</code> from the tool's folder, with the
                  parameters in order.
                </p>
              ) : (
                <label className="field" style={{ marginBottom: 8 }}>
                  <span className="muted">Command template</span>
                  <input
                    value={d.command}
                    style={{ fontFamily: "var(--font-mono)" }}
                    onChange={(e) => setD("command", e.target.value)}
                  />
                </label>
              ))}
            <textarea
              className="editor"
              rows={12}
              spellCheck="false"
              style={{ minHeight: npm ? 60 : 200 }}
              value={d.script || ""}
              disabled={npm}
              onChange={(e) => setD("script", e.target.value)}
            />
            {!npm && (
              <label className="field" style={{ marginTop: 10 }}>
                <span className="muted">Ask AI to change something</span>
                <div className="setup-input">
                  <input
                    value={tb.refine}
                    placeholder="e.g. add a 30 second timeout, also scan .kt files"
                    onChange={(e) => set("refine", e.target.value)}
                  />
                  <button className="btn secondary" disabled={!!tb.gen} onClick={() => generate(true)}>
                    {tb.gen ? "Updating…" : "Update"}
                  </button>
                  <ModelPicker
                    value={tb.genModel || ""}
                    onChange={(v) => set("genModel", v)}
                    label="Model for changing the tool"
                    disabled={!!tb.gen}
                  />
                </div>
              </label>
            )}
            {tb.gen && (
              <AiProgress
                phases={[
                  "Reading the change",
                  "Updating the script",
                  "Checking the parameters",
                  "Finishing up",
                ]}
              />
            )}
          </div>
        )}
        <div className="row-actions tl-review-actions">
          <button className="btn secondary" onClick={() => set("stage", "describe")}>
            Back
          </button>
          <button className="btn primary" onClick={() => set("stage", npm ? "save" : "test")}>
            {npm ? "Next: approve" : "Next: test"}
          </button>
          {!npm && d.status === "needs approval" && (
            <button
              className="btn secondary"
              title="An imported tool: once you have read its script and command, you can approve it without an AI test"
              onClick={() => set("stage", "save")}
            >
              Skip the test
            </button>
          )}
          {tb.editing && !tb.ro && !tb.admin && (
            <>
              <span className="status-spacer" />
              <HeadingPicker list="tools" id={tb.editing} />
              {d?.kind === "script" && d?.scope === "project" && d?.approved && (
                <button className="btn secondary" onClick={() => renameTool(tb.editing)}>
                  Rename…
                </button>
              )}
              {d?.kind !== "npm" && d?.scope !== "global" && (
                <button className="btn danger" onClick={() => archiveTool(d)}>
                  <Icon.x /> Delete tool
                </button>
              )}
            </>
          )}
        </div>
      </fieldset>
      <DecisionLog tb={tb} />
    </>
  );
}
