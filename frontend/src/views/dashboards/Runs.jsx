// A dashboard's runs (internal/dashboard runs.go): each time it ran its
// flows (Run again, its schedule, old data, a click), with its own id and
// how each flow run went. Ask AI about one brings the dashboard, as that
// run left it, into a new Ask AI conversation.
import { useEffect, useState } from "react";
import { backend } from "../../api/backend.js";
import { toast, errMsg, featureOn } from "../../store.js";
import { Modal } from "../../ui.jsx";
import { showFlowRun } from "../flowrun/model.jsx";

export const runWhen = (t) =>
  new Date(t).toLocaleString([], {
    weekday: "short",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });

const STATUS = { done: "Done", failed: "Failed", running: "Running", gone: "No longer kept" };

// askAIAbout: a new Ask AI conversation about dashboard dash ({id, name}),
// as run (a run's id) left it, or as it is now ("")
export function askAIAbout(dash, run = "", at = "") {
  import("../Playground.jsx").then((m) => m.askAboutDashboard(dash, run, at));
}

export function RunsDialog({ dash, onClose }) {
  const [list, setList] = useState(null);
  useEffect(() => {
    backend
      .DashboardRuns(dash.id)
      .then((l) => setList(l || []))
      .catch((e) => (toast(errMsg(e), "error"), setList([])));
  }, [dash.id]);
  return (
    <Modal
      title="Runs"
      sub="Each time this dashboard ran its flows, the last 50. Ask AI about a run to talk about its data, or to have the AI change the dashboard."
      onClose={onClose}
      closeButton
      className="db-runs-dlg"
    >
      {featureOn("askai") && (
        <p>
          <button className="btn secondary" onClick={() => (onClose(), askAIAbout(dash))}>
            Ask AI about it as it is now
          </button>
        </p>
      )}
      {list == null ? (
        <p className="muted">Reading…</p>
      ) : !list.length ? (
        <p className="muted">
          No runs yet. Run again, the dashboard’s schedule and its clicks each make one.
        </p>
      ) : (
        <ol className="db-runs">
          {list.map((r) => (
            <li key={r.id}>
              <div className="db-run-head">
                <b>{runWhen(r.at)}</b>
                <span className="muted"> · {r.why}</span>
                <span className={"db-run-status " + r.status}>{STATUS[r.status] || r.status}</span>
              </div>
              <code className="db-run-id">{r.id}</code>
              <ul className="db-run-flows">
                {r.flows.map((f) => (
                  <li key={f.run}>
                    {f.status === "gone" ? (
                      f.name
                    ) : (
                      <button
                        className="link"
                        title="Open this flow run"
                        onClick={() => (onClose(), showFlowRun(f.run))}
                      >
                        {f.name}
                      </button>
                    )}
                    <span className="muted"> · {STATUS[f.status] || f.status}</span>
                    {f.error && <span className="db-run-error">: {f.error}</span>}
                  </li>
                ))}
              </ul>
              {featureOn("askai") && (
                <button className="btn secondary" onClick={() => (onClose(), askAIAbout(dash, r.id, r.at))}>
                  Ask AI about this run
                </button>
              )}
            </li>
          ))}
        </ol>
      )}
    </Modal>
  );
}
