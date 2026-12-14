// Auto models: which model each step runs on when the app picks. The same
// commands as internal/workflow/models.go: the steps the rest build on
// run on the agent's most capable model, the others on its everyday one.
import { modelsFor } from "../../ModelPicker.jsx";

const STRONG = new Set([
  "/speckit.specify",
  "/speckit.plan",
  "/flowwright.cause",
  "/flowwright.change",
  "/flowwright.plan-change",
  "/flowwright.inventory",
  "/flowwright.map",
  "/flowwright.slices",
]);

export const stepTier = (cmd) => (STRONG.has(cmd) ? "best" : "balanced");

// the agent's model for a tier, as the app picks it (automodels.go):
// the most capable, a "best" alias first; the everyday, a "balanced"
// alias, then a Sonnet. null when the agent lists none.
export function tierModel(tier, models = modelsFor()) {
  const rank =
    tier === "best" ? (m) => (m.alias ? 1 : 0) : (m) => (m.alias ? 2 : /sonnet/i.test(m.id) ? 1 : 0);
  let pick = null;
  for (const m of models) if (m.tier === tier && (!pick || rank(m) > rank(pick))) pick = m;
  return pick;
}

export const autoModelFor = (cmd, models) => tierModel(stepTier(cmd), models);
