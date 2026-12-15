// UseInSpec: a Library item's switch for the open Spec workflow (Choose
// input): a knowledge base or connector its steps are told to use, a tool
// they are offered, a skill they read. Flows, knowledge bases, tools,
// connectors and skills are Workflow Studio's shared library (~/.flowwright),
// the same with any folder open, so loading one into the Spec workflow
// works wherever the project is.
import { S, update, saveWorkflow, saveProfile } from "../store.js";

// the tools a step can be offered: approved, reviewed, verified
export const runTools = () =>
  (S.ws?.extensions || []).filter(
    (t) => t.approved && t.status !== "in review" && (!t.managed || t.managed.status === "verified"),
  );

const skillKey = (id) => (id.startsWith("global:") ? "global" : "project");

// inSpec: whether the Spec workflow uses it now
export function inSpec(kind, id) {
  const c = S.wf?.context || {};
  switch (kind) {
    case "knowledge":
    case "connectors":
      return (c[kind] || []).includes(id);
    case "tools":
      return id.startsWith("builtin:") ? !!c.tools?.includes(id) : !c.tools || c.tools.includes(id);
    case "skill":
      return (S.ws?.profile?.[skillKey(id)] || []).includes(id);
  }
  return false;
}

// setInSpec: load it into the Spec workflow, or take it out
export function setInSpec(kind, id, on) {
  if (kind === "skill") {
    const p = S.ws?.profile;
    if (!p) return;
    const k = skillKey(id),
      cur = (p[k] || []).filter((x) => x !== id);
    p[k] = on ? [...cur, id] : cur;
    update();
    saveProfile();
    return;
  }
  const wf = S.wf;
  if (!wf) return;
  const c = (wf.context ||= {});
  let cur;
  if (kind === "tools") cur = (c.tools || runTools().map((t) => t.name)).filter((x) => x !== id);
  else cur = (c[kind] || []).filter((x) => x !== id);
  c[kind] = on ? [...cur, id] : cur;
  update();
  saveWorkflow();
}

const WHAT = {
  knowledge: "Its steps search it (search_knowledge)",
  connectors: "Its steps can query it (use_connector)",
  tools: "Its steps are offered this tool",
  skill: "Its steps read this skill",
};

export function UseInSpec({ kind, id }) {
  if (!S.wf || !S.ws) return null;
  const on = inSpec(kind, id);
  return (
    <label
      className={"ctx-pick use-in-spec" + (on ? " on" : "")}
      title={WHAT[kind] + ". Spec workflow › Input lists them all."}
    >
      <input type="checkbox" checked={on} onChange={(e) => setInSpec(kind, id, e.target.checked)} />
      <span>Use in Spec workflow</span>
    </label>
  );
}
