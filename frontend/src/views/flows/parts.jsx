// Flow designer: small pieces the inspector and its sections share (a
// labelled field, a step's preview), so they need not import each other.
import { HtmlFrame } from "../../Diagrams.jsx";
import { backend } from "../../api/backend.js";
import { update, errMsg } from "../../store.js";
import { ancestors, fl, nodeOf, parentsOf, refreshShapes } from "./model.jsx";

export const Field = ({ label, hint, children }) => (
  <label className="field fl-field">
    <span className="muted">{label}</span>
    {children}
    {hint && <small className="muted">{hint}</small>}
  </label>
);

export function Preview({ node }) {
  const f = fl(),
    flow = f.flow;
  const parents = parentsOf(flow, node.id).filter((p) => p !== "start");
  const key = flow.id,
    sm = (f.samples[key] ||= { inputs: {}, steps: {} });
  const res = f.preview[node.id];
  const run = async () => {
    f.preview[node.id] = { busy: true };
    update();
    const steps = { ...sm.steps };
    for (const id of ancestors(flow, node.id)) if (!(id in steps)) steps[id] = "";
    const r = await backend
      .PreviewFlowStep(flow, node.id, {
        inputs: sm.inputs,
        steps,
        context: flow.context.text || "",
        skills: flow.skills.map((s) => s.path).join("\n"),
      })
      .catch((e) => ({ error: errMsg(e) }));
    f.preview[node.id] = r;
    await refreshShapes(); // sample data teaches the shapes of steps that do not declare one
    update();
  };
  const usesInputs = flow.inputs.filter((i) => JSON.stringify(node).includes("inputs." + i.name));
  return (
    <details className="fl-preview" open={!!res}>
      <summary>
        <b>Try it with sample data</b>
      </summary>
      {parents.map((p) => (
        <Field key={p} label={"Sample output of " + (nodeOf(p)?.title || p)}>
          <textarea
            rows={3}
            value={sm.steps[p] || ""}
            placeholder={'e.g. {"summary": "Place order"}'}
            onChange={(e) => {
              sm.steps[p] = e.target.value;
              update();
            }}
          />
        </Field>
      ))}
      {usesInputs.map((i) => (
        <Field key={i.name} label={"Sample " + (i.label || i.name)}>
          <input
            value={sm.inputs[i.name] || ""}
            onChange={(e) => {
              sm.inputs[i.name] = e.target.value;
              update();
            }}
          />
        </Field>
      ))}
      <button className="btn secondary" onClick={run} disabled={res?.busy}>
        {res?.busy ? "Running…" : "Preview"}
      </button>
      {res && !res.busy && (
        <>
          {res.error && <div className="banner error">{res.error}</div>}
          {res.output != null &&
            res.output !== "" &&
            (node.type === "output" && node.format === "html" ? (
              <HtmlFrame className="fl-html" html={res.output} />
            ) : (
              <pre className="code fl-out">{res.output}</pre>
            ))}
        </>
      )}
    </details>
  );
}
