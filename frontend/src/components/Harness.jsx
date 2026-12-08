// The Spec workflow's harness in the UI (core harness.go): who is
// responsible for each step and who approves it, the document's version
// and approval, the record, and the superseded/obsolete proposals the AI
// makes for a person to confirm. docs/design/2026-12-08-spec-personas-
// approvals.md §0, 2, 6, 7.
import { useState } from "react";
import { backend } from "../backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { ago } from "../time.js";

export const roleName = (id) => S.harness?.roles?.find((r) => r.id === id)?.name || id || "";

const fmtDate = (t) => (t ? new Date(t).toLocaleDateString() : "");

function PeopleList() {
  return (
    <datalist id="hn-people">
      {(S.harness?.people || []).map((p) => (
        <option key={p.name} value={p.name}>
          {(p.roles || []).map(roleName).join(", ")}
        </option>
      ))}
    </datalist>
  );
}

// DocVersion: a step document's version and where its approval stands
function DocVersion({ step, d }) {
  const [by, setBy] = useState("");
  if (!d) return null;
  const who = by || step.assignment?.approver || S.harness?.me || "";
  const reapprove = async () => {
    try {
      S.harness = await backend.ApproveDoc(step.rule.step, who, "");
      toast(
        `${d.doc} ${S.harness.steps.find((x) => x.rule.step === step.rule.step)?.doc?.version} approved by ${who}.`,
      );
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <div className={"hn-doc" + (d.stale ? " is-stale" : "")}>
      <code className="inline-code" title="Its version in the record">
        {d.doc} v{d.version}
      </code>
      {d.approvedVersion ? (
        <span className="muted">
          v{d.approvedVersion} approved by <b>{d.approvedBy}</b> {ago(d.approvedAt)}
        </span>
      ) : (
        <span className="muted">draft, not approved yet</span>
      )}
      {d.stale && (
        <span className="hn-stale">
          <Icon.warn /> Changed since it was approved: approve v{d.version} again
          <input
            list="hn-people"
            value={who}
            onChange={(e) => setBy(e.target.value)}
            aria-label="Approve as"
            className="hn-name"
          />
          <button className="btn primary btn-sm" disabled={!who.trim()} onClick={reapprove}>
            Approve v{d.version}
          </button>
        </span>
      )}
    </div>
  );
}

// StepPeople: the step's lead persona, who is responsible and who approves
// (asked at the start of each step), and its document's version
export function StepPeople({ stepId, locked }) {
  const h = S.harness;
  const step = h?.steps?.find((x) => x.rule.step === stepId);
  const [edit, setEdit] = useState(null);
  if (!step) return null;
  const a = step.assignment || {};
  const asked = step.rule.responsible || [];
  const named = !!a.approver;
  const draft = edit || {
    responsible: asked.map((_, i) => a.responsible?.[i] || ""),
    approver: a.approver || "",
  };
  const save = async () => {
    try {
      S.harness = await backend.AssignStep(
        stepId,
        draft.responsible.filter((x) => x.trim()),
        draft.approver,
      );
      setEdit(null);
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <div className={"hn-card" + (named ? "" : " is-unnamed")}>
      <PeopleList />
      <div className="hn-head">
        <Icon.user />
        <b>People</b>
        <span className="muted">
          Lead persona: {roleName(step.rule.lead)}
          {step.rule.support?.length ? ` · reviewed by ${step.rule.support.map(roleName).join(", ")}` : ""}
        </span>
        {named && !edit && !locked && (
          <button className="btn secondary btn-sm" onClick={() => setEdit(draft)}>
            Change
          </button>
        )}
      </div>
      {named && !edit ? (
        <p className="hn-who">
          <span>
            Responsible: <b>{a.responsible.join(", ")}</b>
          </span>
          <span>
            Approves: <b>{a.approver}</b>
          </span>
          <span className="muted">
            named by {a.by} {ago(a.at)}
          </span>
        </p>
      ) : (
        <div className="hn-form">
          {!named && (
            <p className="muted">
              Who is responsible for this step, and who approves it? Only the approver can approve it, and
              every approval is recorded with its date and version.
            </p>
          )}
          {asked.map((role, i) => (
            <label key={role} className="field">
              <span>{roleName(role)} (responsible)</span>
              <input
                list="hn-people"
                value={draft.responsible[i]}
                placeholder="Name"
                onChange={(e) => {
                  const r = [...draft.responsible];
                  r[i] = e.target.value;
                  setEdit({ ...draft, responsible: r });
                }}
              />
            </label>
          ))}
          <label className="field">
            <span>Approver</span>
            <input
              list="hn-people"
              value={draft.approver}
              placeholder="Name"
              onChange={(e) => setEdit({ ...draft, approver: e.target.value })}
            />
          </label>
          <div className="hn-acts">
            <button
              className="btn primary btn-sm"
              disabled={!draft.approver.trim() || !draft.responsible.some((x) => x.trim())}
              onClick={save}
            >
              Save
            </button>
            {edit && named && (
              <button className="btn secondary btn-sm" onClick={() => setEdit(null)}>
                Cancel
              </button>
            )}
          </div>
        </div>
      )}
      <DocVersion step={step} d={step.doc} />
    </div>
  );
}

// ApproveAs: the name an approval at the gate is recorded under
export function ApproveAs({ value, onChange, comment, onComment }) {
  return (
    <div className="hn-approve-as">
      <PeopleList />
      <label className="field">
        <span className="muted">Approve as</span>
        <input
          list="hn-people"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          className="hn-name"
        />
      </label>
      <label className="field grow">
        <span className="muted">Comment (recorded)</span>
        <input value={comment} onChange={(e) => onComment(e.target.value)} placeholder="Optional" />
      </label>
    </div>
  );
}

// ---- Requirements › superseded and obsolete ----

const ACTION = {
  assigned: "People named",
  created: "Created",
  changed: "Changed",
  removed: "Removed",
  reviewed: "Reviewed",
  approved: "Approved",
  "changes-requested": "Changes requested",
  rejected: "Rejected",
  published: "Published",
  proposed: "Proposed",
  declined: "Declined",
  superseded: "Superseded",
  obsolete: "Obsolete",
  accepted: "Accepted",
  waived: "Waived",
  verified: "Verified",
};

async function decideProposal(p, confirm, by, onDone) {
  try {
    S.harness = await backend.DecideProposal(S.req?.report?.feature?.name || "", p.id, confirm, by, "");
    toast(
      confirm
        ? `${p.item} marked ${p.supersededBy ? "superseded by " + p.supersededBy : "obsolete"}.`
        : `${p.id} declined.`,
    );
    onDone?.();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// Proposals: items proposed as superseded or obsolete, for a person to
// confirm or decline
export function Proposals({ onDone }) {
  const [by, setBy] = useState("");
  const open = (S.harness?.proposals || []).filter((p) => p.state === "open");
  if (!open.length) return null;
  const who = by || S.harness?.me || "";
  return (
    <div className="banner hn-proposals">
      <PeopleList />
      <div className="hn-head">
        <Icon.warn />
        <b>
          {open.length} item{open.length === 1 ? "" : "s"} proposed as superseded or obsolete
        </b>
        <span className="muted">Nothing changes until a person confirms. Decide as</span>
        <input
          list="hn-people"
          value={who}
          onChange={(e) => setBy(e.target.value)}
          className="hn-name"
          aria-label="Decide as"
        />
      </div>
      <ul>
        {open.map((p) => (
          <li key={p.id}>
            <code className="req-id">{p.item}</code>{" "}
            {p.supersededBy ? (
              <>
                superseded by <code className="req-id">{p.supersededBy}</code>
              </>
            ) : (
              "obsolete"
            )}
            : {p.reason}
            <span className="muted">
              {" "}
              · {p.by} {ago(p.at)} · {p.id}
            </span>
            <span className="hn-acts">
              <button
                className="btn primary btn-sm"
                disabled={!who.trim()}
                onClick={() => decideProposal(p, true, who, onDone)}
              >
                Confirm
              </button>
              <button
                className="btn secondary btn-sm"
                disabled={!who.trim()}
                onClick={() => decideProposal(p, false, who, onDone)}
              >
                Decline
              </button>
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

// MarkObsolete: a person marks a requirement superseded or obsolete
export function MarkObsolete({ it, active, onDone }) {
  const [f, setF] = useState(null);
  if (!f)
    return (
      <button
        className="btn secondary btn-sm"
        onClick={() => setF({ by: "", reason: "", who: S.harness?.me || "" })}
        title="Mark it superseded by another requirement, or obsolete. It stays in the spec, struck through."
      >
        Mark obsolete…
      </button>
    );
  const submit = async () => {
    try {
      S.harness = await backend.MarkObsolete(
        S.req?.report?.feature?.name || "",
        it.id,
        f.by,
        f.reason,
        f.who,
      );
      setF(null);
      onDone?.();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <div className="hn-mark">
      <PeopleList />
      <label className="field">
        <span>Superseded by</span>
        <select value={f.by} onChange={(e) => setF({ ...f, by: e.target.value })}>
          <option value="">Nothing: obsolete</option>
          {active
            .filter((x) => x.id !== it.id)
            .map((x) => (
              <option key={x.id} value={x.id}>
                {x.id}
              </option>
            ))}
        </select>
      </label>
      <label className="field grow">
        <span>Reason</span>
        <input
          value={f.reason}
          placeholder="e.g. CLR-003: partial shipments allowed"
          onChange={(e) => setF({ ...f, reason: e.target.value })}
        />
      </label>
      <label className="field">
        <span>As</span>
        <input
          list="hn-people"
          value={f.who}
          onChange={(e) => setF({ ...f, who: e.target.value })}
          className="hn-name"
        />
      </label>
      <div className="hn-acts">
        <button className="btn primary btn-sm" disabled={!f.reason.trim() || !f.who.trim()} onClick={submit}>
          Mark
        </button>
        <button className="btn secondary btn-sm" onClick={() => setF(null)}>
          Cancel
        </button>
      </div>
    </div>
  );
}

// ItemStatus: a superseded or obsolete item's tag, and its earlier wordings
export function ItemStatus({ it }) {
  return (
    <>
      {it.status && (
        <p className="hn-status">
          <span className="badge badge-warn">
            {it.status === "superseded" ? `Superseded by ${it.supersededBy}` : "Obsolete"}
          </span>{" "}
          <span className="muted">
            {it.reason}
            {it.statusBy ? ` · ${it.statusBy}` : ""}
            {it.statusAt ? ` · ${fmtDate(it.statusAt)}` : ""}
          </span>
        </p>
      )}
      {it.prior?.length > 0 && (
        <details className="hn-prior">
          <summary className="muted">
            v{it.version}: {it.prior.length} earlier wording{it.prior.length === 1 ? "" : "s"}, obsolete
          </summary>
          <ul>
            {it.prior.map((p) => (
              <li key={p.version}>
                <s>{p.text}</s>{" "}
                <span className="muted">
                  v{p.version}, until {fmtDate(p.until)}
                </span>
              </li>
            ))}
          </ul>
        </details>
      )}
    </>
  );
}

// Record: the add-only record of the feature (and the project's
// constitution), newest first
export function Record() {
  const h = S.harness;
  const [q, setQ] = useState("");
  if (!h) return <p className="muted">Loading…</p>;
  const rows = [...(h.record || [])].reverse().filter((e) => {
    if (!q) return true;
    const s = [e.step, e.persona, e.person, e.item, e.action, e.description, e.doc, e.version]
      .join(" ")
      .toLowerCase();
    return s.includes(q.toLowerCase());
  });
  return (
    <div className="hn-record">
      <p className="muted">
        Every step and item, as it happened: add-only, in{" "}
        <code className="inline-code">{h.feature?.dir || "specs/…"}/record.jsonl</code> (the constitution's in{" "}
        <code className="inline-code">.specify/memory/record.jsonl</code>), committed with the spec.
      </p>
      <input
        type="search"
        placeholder="Filter: a name, FR-004, approved…"
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
      {rows.length ? (
        <div className="tr-wrap">
          <table className="tr-table hn-table">
            <thead>
              <tr>
                <th>Date</th>
                <th>Version</th>
                <th>Step</th>
                <th>Persona</th>
                <th>Name</th>
                <th>Item</th>
                <th>What</th>
                <th>Description</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((e, i) => (
                <tr key={i} className={"hn-act-" + e.action}>
                  <td title={new Date(e.at).toLocaleString()}>{fmtDate(e.at)}</td>
                  <td>{e.version ? (e.item ? "v" + e.version : e.version) : "—"}</td>
                  <td>{e.step || "—"}</td>
                  <td>{roleName(e.persona) || "—"}</td>
                  <td>{e.person || (e.responsible?.length ? e.responsible.join(", ") : "—")}</td>
                  <td>{e.item ? <code className="req-id">{e.item}</code> : e.doc || "—"}</td>
                  <td>
                    <span className="badge">{ACTION[e.action] || e.action}</span>
                  </td>
                  <td className="hn-desc">{e.description}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p className="muted">{q ? "None match." : "Nothing recorded yet."}</p>
      )}
    </div>
  );
}
