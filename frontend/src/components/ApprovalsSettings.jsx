// Settings › Approvals: what the AI may do without asking.
// - The permission modes of conversations (Ask AI, Flows › Start), chosen
//   beside the model in each conversation (components/PermMode.jsx).
// - The project's "always allow" rules (.codegen/permissions.json), saved
//   from a permission prompt; removed here.
import { useEffect, useState } from "react";
import { Skeleton, EmptyState } from "../ui.jsx";
import { backend } from "../api/backend.js";
import { toast, errMsg } from "../store.js";
import { PERM_MODES } from "./PermMode.jsx";

export function ApprovalsSettings() {
  const [rules, setRules] = useState(null);
  const load = () =>
    backend
      .ProjectPermissions()
      .then((r) => setRules(r || []))
      .catch((e) => (setRules([]), toast(errMsg(e), "error")));
  useEffect(() => {
    load();
  }, []);
  const remove = async (r) => {
    try {
      await backend.RemoveProjectPermission(r.tool, r.match || "");
      load();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <>
      <div className="card">
        <h3>Always allowed in this project</h3>
        <p className="muted">
          Saved from a permission prompt with <b>Always allow in this project</b>. Every AI run in the project
          (conversations, flows, workflow steps) uses these without asking. Kept in{" "}
          <code>.codegen/permissions.json</code>.
        </p>
        {rules === null ? (
          <Skeleton rows={2} />
        ) : !rules.length ? (
          <EmptyState compact title="No standing permissions yet">
            The AI asks before using a tool that has none.
          </EmptyState>
        ) : (
          <ul className="appr-rules">
            {rules.map((r) => (
              <li key={r.tool + "|" + (r.match || "")}>
                <code>{r.tool}</code>
                <span>
                  {!r.match
                    ? "any use"
                    : r.kind === "host"
                      ? "only " + r.match
                      : "only starting “" + r.match + "”"}
                </span>
                {r.added && <small className="muted">since {new Date(r.added).toLocaleDateString()}</small>}
                <button
                  className="btn ghost btn-sm"
                  onClick={() => remove(r)}
                  aria-label={"Remove " + r.tool}
                >
                  Remove
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="card">
        <h3>In conversations</h3>
        <p className="muted">
          Ask AI and Flows › Start choose a permission mode beside the model, per conversation.{" "}
          <b>Allow in this conversation</b> in a prompt lasts for all its later messages. Web access off means
          web tools are refused without asking.
        </p>
        <ul className="appr-modes">
          {PERM_MODES.map(([k, label, hint]) => (
            <li key={k}>
              <b>{label}</b> <span className="muted">{hint}</span>
            </li>
          ))}
        </ul>
        <p className="muted">
          Never without asking: a tool's changed version that is not approved yet (approve it on the Tools
          screen), and, in every mode, changes to files outside the project.
        </p>
      </div>
    </>
  );
}
