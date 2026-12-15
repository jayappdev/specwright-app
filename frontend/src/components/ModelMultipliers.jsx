// Settings › Agent and model: the premium-request multiplier of each
// Copilot model, for the step estimates (core/estimate.go). Only needed
// for a model with too few runs in the history: after 3, the estimate
// uses what its runs cost.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { loadModels, modelsFor } from "../ModelPicker.jsx";
import { toast, errMsg, update } from "../store.js";

export function ModelMultipliers() {
  const [m, setM] = useState(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    backend.ModelMultipliers().then((x) => setM(x || {}));
    loadModels().then(() => update());
  }, []);
  if (!m) return null;
  const models = modelsFor("copilot").filter((x) => x.id && x.tier !== "auto");
  const save = async () => {
    setBusy(true);
    try {
      await backend.SaveModelMultipliers(m);
      toast("Multipliers saved");
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="card">
      <h3>Premium request multipliers</h3>
      <p className="muted">
        Each step shows the premium requests it is likely to use. Once a model has 3 runs, the estimate uses
        what they cost. Before that it uses the multiplier set here, or 1×. GitHub changes these values, so
        check them on GitHub's Copilot plans page.
      </p>
      <table className="est-table mm-table">
        <tbody>
          {models.map((x) => (
            <tr key={x.id}>
              <td>{x.label || x.id}</td>
              <td>
                <input
                  type="number"
                  min="0"
                  step="0.25"
                  placeholder="1"
                  aria-label={"Multiplier of " + (x.label || x.id)}
                  value={m[x.id] ?? ""}
                  onInput={(e) => {
                    const v = parseFloat(e.target.value);
                    const n = { ...m };
                    if (v > 0) n[x.id] = v;
                    else delete n[x.id];
                    setM(n);
                  }}
                />
                ×
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="row-actions">
        <button className="btn" disabled={busy} onClick={save}>
          Save
        </button>
      </div>
    </div>
  );
}
