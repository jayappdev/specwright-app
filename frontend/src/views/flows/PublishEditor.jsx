// A step's "Publish as a dataset" setting (flow.Publish): its result,
// each run, becomes a named dataset that dashboards show. The name is what
// dashboards refer to, so renaming the step does not break them.
import { Field } from "./parts.jsx";
import { fl, save } from "./model.jsx";

// Make a dashboard from this flow: saved first, so its newest Publish
// settings count.
async function makeDashboard() {
  const f = fl();
  if (f.dirty) await save();
  if (f.dirty) return; // the save failed and said why
  const m = await import("../Dashboards.jsx");
  await m.makeDashboardFromFlow(f.flow.id);
}

const FORMATS = [
  ["rows", "A table (a JSON list or CSV)"],
  ["value", "One value (a number or a word)"],
  ["text", "Text (markdown)"],
];

// a dataset name from the step's title: lowercase words joined by dashes
export const datasetName = (s) =>
  String(s || "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60) || "data";

export const publishSummary = (n) => (n.publish ? "publishes " + n.publish.name : "");

export function PublishEditor({ n, set }) {
  if (["start", "output", "chat"].includes(n.type)) return null;
  const p = n.publish;
  const put = (k, v) => set("publish", { ...p, [k]: v });
  return (
    <div className="fl-publish">
      <label className="check">
        <input
          type="checkbox"
          checked={!!p}
          onChange={(e) =>
            set(
              "publish",
              e.target.checked
                ? { name: datasetName(n.title || n.id), format: n.type === "ai" ? "text" : "rows" }
                : undefined,
            )
          }
        />{" "}
        Publish as a dataset <span className="muted">(dashboards show its result from each run)</span>
      </label>
      {p && (
        <>
          <Field
            label="Dataset name"
            hint="Lowercase letters, digits and dashes. Dashboards find it by this name."
          >
            <input
              value={p.name || ""}
              onChange={(e) => put("name", e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, "-"))}
            />
          </Field>
          <Field label="It is">
            <select value={p.format || "rows"} onChange={(e) => put("format", e.target.value)}>
              {FORMATS.map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Results to keep, for trends" hint="Each run adds one; the oldest go. Default 30.">
            <input
              type="number"
              min="1"
              max="365"
              value={p.keep || ""}
              placeholder="30"
              onChange={(e) => put("keep", Math.max(0, Math.min(365, +e.target.value || 0)) || undefined)}
            />
          </Field>
          <button className="link" onClick={makeDashboard}>
            Make a dashboard from this flow
          </button>
        </>
      )}
    </div>
  );
}
