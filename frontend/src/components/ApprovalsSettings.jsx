// Settings › Approvals: what the AI may do without asking.
// - The permission modes of conversations (Ask AI, Flows › Start), chosen
//   beside the model in each conversation (components/PermMode.jsx).
// - The project's "always allow" rules (.codegen/permissions.json), saved
//   from a permission prompt; removed here.
// - The record of approvals and admin actions (core/audit.go), with the
//   Spec records' approvals beside it, filtered and exported as CSV or
//   JSON lines.
import { useEffect, useState } from "react";
import { Skeleton, EmptyState } from "../ui.jsx";
import { backend } from "../api/backend.js";
import { toast, errMsg } from "../store.js";
import { PERM_MODES } from "./PermMode.jsx";

// the record's actions in words (core/audit_actions.go)
const AUDIT_WORDS = {
  "permission.answered": "Answered a permission request",
  "permission.rule-added": "Always allowed",
  "permission.rule-removed": "Removed an always-allow rule",
  "tool.approved": "Approved a tool",
  "tool.deleted": "Deleted a tool",
  "tool.archived": "Archived a tool",
  "tool.mcp-imported": "Imported an MCP server",
  "tool.mcp-removed": "Removed an MCP server",
  "flow.review": "Reviewed a flow step",
  "flow.ai-actions": "Set what a flow's AI may do",
  "flow.commands-approved": "Approved a flow's commands",
  "spec.queue-approved": "Approved a Spec queue",
  "secret.trigger": "Saved a trigger's secrets",
  "secret.project-saved": "Saved a project secret",
  "secret.project-removed": "Removed a project secret",
  "secret.keychain-saved": "Saved a secret in the keychain",
  "secret.keychain-removed": "Removed a secret from the keychain",
  "secret.key-protected": "Protected the secrets key",
  "admin.key-created": "Created an admin key",
  "admin.unlock": "Unlocked the admin key",
  "admin.lock": "Locked the admin key",
  "admin.key-trusted": "Trusted an admin key",
  "admin.key-untrusted": "Stopped trusting an admin key",
  "admin.managed-tool-saved": "Saved a managed tool",
  "admin.managed-tool-deleted": "Deleted a managed tool",
  "admin.packages": "Changed package settings",
  "admin.browser-sites": "Changed the sites the browser reads",
  "admin.browser-sign-in": "Changed the sites the browser signs in to",
  "audit.exported": "Exported this record",
};
const auditWords = (a) =>
  AUDIT_WORDS[a] || (a.startsWith("spec.") ? "Spec: " + a.slice(5).replace(/-/g, " ") : a);

const AUDIT_KINDS = [
  ["", "Everything"],
  ["permission", "Permissions"],
  ["tool", "Tools"],
  ["flow", "Flow reviews and approvals"],
  ["spec", "Spec approvals"],
  ["secret", "Secrets (names only)"],
  ["admin", "Admin"],
];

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
          <code>.codegen/permissions.json</code>. A rule counts only on the computer where you allowed it, so
          one that comes with a cloned project is not used.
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
                {r.off && (
                  <small
                    className="muted"
                    title="It came with the project, or another program wrote it. Choose Always allow in this project in a prompt to use it on this computer."
                  >
                    Not used on this computer
                  </small>
                )}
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
      <AuditCard />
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

// the record of approvals and admin actions
function AuditCard() {
  const [q, setQ] = useState({ kind: "", text: "", since: "", allProjects: false });
  const [v, setV] = useState(null);
  const load = (x = q) =>
    backend
      .AuditRecord({ ...x, limit: 200 })
      .then(setV)
      .catch((e) => (setV({ entries: [], total: 0, intact: true }), toast(errMsg(e), "error")));
  useEffect(() => {
    const t = setTimeout(() => load(q), 250);
    return () => clearTimeout(t);
  }, [q.kind, q.text, q.since, q.allProjects]);
  const set = (k, x) => setQ({ ...q, [k]: x });
  const exportAs = async (format) => {
    try {
      const p = await backend.ExportAudit(q, format);
      if (p) toast("Saved to " + p);
      load();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <div className="card">
      <h3>Record of approvals and admin actions</h3>
      <p className="muted">
        Who allowed or denied a tool, answered a flow&apos;s review, approved a tool, changed a standing
        permission, saved a secret (its name, never its value) or used the admin key, and when. Spec approvals
        from this project&apos;s features are shown beside them. Entries are never changed or removed: each
        carries a check of the one before it, so a changed record shows here.
      </p>
      {v && !v.intact && (
        <div className="ai-trial-err">The record was changed outside the app: {v.problem}</div>
      )}
      <div className="audit-filters">
        <select value={q.kind} aria-label="Kind of action" onChange={(e) => set("kind", e.target.value)}>
          {AUDIT_KINDS.map(([k, l]) => (
            <option key={k} value={k}>
              {l}
            </option>
          ))}
        </select>
        <input
          type="search"
          value={q.text}
          placeholder="Search: a tool, a flow, a person"
          aria-label="Search the record"
          onChange={(e) => set("text", e.target.value)}
        />
        <label className="audit-since">
          <span className="muted">Since</span>
          <input
            type="date"
            value={q.since}
            aria-label="Since"
            onChange={(e) => set("since", e.target.value)}
          />
        </label>
        <label className="check">
          <input
            type="checkbox"
            checked={q.allProjects}
            onChange={(e) => set("allProjects", e.target.checked)}
          />{" "}
          All projects
        </label>
      </div>
      {v === null ? (
        <Skeleton rows={3} />
      ) : !v.entries.length ? (
        <EmptyState compact title="Nothing recorded yet">
          Approvals and admin actions show here as they happen.
        </EmptyState>
      ) : (
        <div className="audit-table-wrap">
          <table className="audit-table">
            <thead>
              <tr>
                <th>When</th>
                <th>Who</th>
                <th>What</th>
                <th>About</th>
                <th>Decision</th>
              </tr>
            </thead>
            <tbody>
              {v.entries.map((e, i) => (
                <tr
                  key={(e.hash || e.at) + i}
                  title={[e.detail, e.run && "run " + e.run].filter(Boolean).join(" · ")}
                >
                  <td className="audit-when">{new Date(e.at).toLocaleString()}</td>
                  <td>{e.actor || "—"}</td>
                  <td title={e.action}>{auditWords(e.action)}</td>
                  <td>
                    {e.subject}
                    {e.detail && <div className="muted audit-detail">{e.detail}</div>}
                  </td>
                  <td>{e.decision}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className="row-actions">
        {v && v.total > v.entries.length && (
          <span className="muted">
            Showing the newest {v.entries.length} of {v.total}; the export has all of them.
          </span>
        )}
        <button className="btn secondary" disabled={!v?.total} onClick={() => exportAs("csv")}>
          Export as CSV
        </button>
        <button className="btn secondary" disabled={!v?.total} onClick={() => exportAs("jsonl")}>
          Export as JSON lines
        </button>
      </div>
    </div>
  );
}
