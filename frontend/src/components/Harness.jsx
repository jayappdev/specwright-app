// The Spec workflow's harness in the UI (core harness.go): who is
// responsible for each step and who approves it, the document's version
// and approval, the record, and the superseded/obsolete proposals the AI
// makes for a person to confirm. docs/design/2026-12-08-spec-personas-
// approvals.md §0, 2, 6, 7.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { ago } from "../lib/time.js";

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
  const plan = stepId === "plan";
  const draft = edit || {
    responsible: asked.map((_, i) => a.responsible?.[i] || ""),
    approver: a.approver || "",
    waiver: a.waiver || "",
  };
  const save = async () => {
    try {
      S.harness = await backend.AssignStep(
        stepId,
        draft.responsible.filter((x) => x.trim()),
        draft.approver,
        plan ? draft.waiver : "",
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
          Lead persona:{" "}
          {step.persona ? `${step.persona.name} v${step.persona.version}` : roleName(step.rule.lead)}
          {step.rule.support?.length ? ` · reviewed by ${step.rule.support.map(roleName).join(", ")}` : ""}
        </span>
        {named && !edit && !locked && (
          <button className="btn secondary btn-sm" onClick={() => setEdit(draft)}>
            Change
          </button>
        )}
      </div>
      {step.persona && <StepKnowledge step={step} />}
      {named && !edit ? (
        <p className="hn-who">
          <span>
            Responsible: <b>{a.responsible.join(", ")}</b>
          </span>
          <span>
            Approves: <b>{a.approver}</b>
          </span>
          {plan && step.enforced && (
            <span>
              Waivers: <b>{a.waiver || a.approver}</b>
            </span>
          )}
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
          {plan && (
            <label className="field">
              <span>Waivers approved by</span>
              <input
                list="hn-people"
                value={draft.waiver}
                placeholder="The approver"
                title="Who approves a departure from an enterprise standard (e.g. the architecture board); empty: the approver"
                onChange={(e) => setEdit({ ...draft, waiver: e.target.value })}
              />
            </label>
          )}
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
      {plan && step.enforced && <Compliance step={step} />}
      {!locked && step.reviews?.length > 0 && <Reviews step={step} />}
    </div>
  );
}

// Compliance: plan.md's Standards compliance table, and the waivers its
// departures need before Plan can be approved
function Compliance({ step }) {
  const [by, setBy] = useState("");
  const [why, setWhy] = useState({});
  const rows = step.compliance || [];
  const who = by || step.assignment?.waiver || step.assignment?.approver || S.harness?.me || "";
  const decide = async (r, approve) => {
    try {
      S.harness = await backend.DecideWaiver(r.standard, approve, who, why[r.standard] || "");
      toast(`Waiver for ${r.standard} ${approve ? "approved" : "rejected"} by ${who}.`);
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const open = rows.filter((r) => r.status === "departs" && r.waiver?.action !== "waiver-approved");
  return (
    <div className="hn-comp">
      <div className="hn-head">
        <Icon.shield />
        <b>Enterprise standards</b>
        <span className="muted">
          {!step.complianceFound
            ? "plan.md has no Standards compliance table yet: Plan cannot be approved without it"
            : open.length
              ? `${open.length} departure${open.length === 1 ? "" : "s"} waiting for a waiver: Plan cannot be approved until then`
              : `${rows.length} standard${rows.length === 1 ? "" : "s"} checked`}
        </span>
      </div>
      {rows.length > 0 && (
        <div className="tr-wrap">
          <table className="tr-table hn-table">
            <thead>
              <tr>
                <th>Standard</th>
                <th>Status</th>
                <th>Reason</th>
                <th>Design</th>
                <th>Waiver</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.standard} className={"hn-st-" + r.status.replace(" ", "-")}>
                  <td>{r.standard}</td>
                  <td>
                    <span className={"badge" + (r.status === "departs" ? " badge-warn" : "")}>
                      {r.status}
                    </span>
                  </td>
                  <td>{r.reason}</td>
                  <td>{r.design || "—"}</td>
                  <td>
                    {r.status !== "departs" ? (
                      <span className="muted">—</span>
                    ) : r.waiver ? (
                      <span className={r.waiver.action === "waiver-approved" ? "" : "hn-stale"}>
                        {r.waiver.action === "waiver-approved" ? "Approved" : "Rejected"} by{" "}
                        <b>{r.waiver.person}</b> {ago(r.waiver.at)}
                      </span>
                    ) : (
                      <span className="hn-waive">
                        <input
                          value={why[r.standard] || ""}
                          placeholder="Comment (needed to reject)"
                          onChange={(e) => setWhy({ ...why, [r.standard]: e.target.value })}
                        />
                        <button
                          className="btn primary btn-sm"
                          disabled={!who.trim()}
                          onClick={() => decide(r, true)}
                        >
                          Approve waiver
                        </button>
                        <button
                          className="btn secondary btn-sm"
                          disabled={!who.trim()}
                          onClick={() => decide(r, false)}
                        >
                          Reject
                        </button>
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {open.length > 0 && (
        <label className="field hn-as">
          <span className="muted">Decide waivers as</span>
          <input list="hn-people" value={who} onChange={(e) => setBy(e.target.value)} className="hn-name" />
        </label>
      )}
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
  consulted: "Consulted",
  "persona-changed": "Persona changed",
  "finding-dismissed": "Finding dismissed",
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

// StepKnowledge: the knowledge bases the step's persona brings (its
// standards first), and a way to add one: Library › Personas.
function StepKnowledge({ step, enforced = true }) {
  const ks = step.knowledge || [];
  const open = () => {
    (S.personas ||= { list: null, sel: "", draft: null, kbs: [], error: "", newFor: "" }).sel =
      step.persona.id;
    S.view = "personas";
    update();
  };
  return (
    <p className="hn-kb">
      <Icon.book />
      {ks.length ? (
        ks.map((k, i) => (
          <span key={k.key + k.id} className={k.missing || !k.indexed ? "req-f-error" : ""}>
            {i ? " · " : ""}
            <b>{k.name}</b>{" "}
            <span className="muted">
              {k.key === "standards" ? (enforced ? "standards, enforced" : "standards") : "knowledge"}
              {k.missing
                ? ": no such knowledge base"
                : k.indexed
                  ? `, ${k.documents} document${k.documents === 1 ? "" : "s"}`
                  : ": not indexed, finds nothing yet"}
            </span>
          </span>
        ))
      ) : (
        <span className="muted">{step.persona.name} uses no knowledge base.</span>
      )}
      <button className="btn secondary btn-sm" onClick={open}>
        {ks.length ? "Change" : "Add a knowledge base"}
      </button>
    </p>
  );
}

const SEV = { CRITICAL: "hn-sev-crit", HIGH: "hn-sev-high", MEDIUM: "hn-sev-med", LOW: "hn-sev-low" };

// Reviews: the step's supporting personas' own reviews of its work (core
// reviews.go), their ranked findings, and dismissing one as the approver.
export function Reviews({ step, onRequestChanges }) {
  const [why, setWhy] = useState({});
  const [as, setAs] = useState("");
  const rs = step.reviews || [];
  const who = as || step.assignment?.approver || S.harness?.me || "";
  const again = async () => {
    try {
      S.harness = await backend.ReviewStep(step.rule.step);
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const dismiss = async (r, f) => {
    try {
      S.harness = await backend.DismissFinding(step.rule.step, r.id, f.id, who, why[f.id] || "");
      toast(`${f.id} dismissed by ${who}.`);
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const open = rs.flatMap((r) =>
    r.findings.filter((f) => !f.dismissed).map((f) => ({ ...f, by: r.personaName })),
  );
  const running = rs.some((r) => r.state === "running");
  return (
    <div className="hn-reviews">
      <div className="hn-head">
        <Icon.check />
        <b>Reviews</b>
        <span className="muted">
          {running
            ? "running: approval waits for them"
            : `by ${rs.map((r) => r.personaName).join(", ")}, each in a run of its own (read-only)`}
        </span>
        {!running && (
          <button className="btn secondary btn-sm" onClick={again}>
            Review again
          </button>
        )}
      </div>
      {rs.map((r) => (
        <div key={r.id} className={"hn-review is-" + r.state}>
          <p className="hn-review-head">
            <b>{r.personaName}</b>{" "}
            <span className="muted">
              {r.personaVersion?.split(" ")[0]} ·{" "}
              {r.state === "running"
                ? "reviewing…"
                : r.state === "done"
                  ? `${counts(r)} · ${ago(r.ended || r.at)}`
                  : r.state === "interrupted"
                    ? "interrupted: the app stopped while it ran (review again)"
                    : "failed: " + (r.error || "no answer")}
            </span>
          </p>
          {r.summary && <p className="hn-review-sum">{r.summary}</p>}
          {r.findings.map((f) => (
            <div key={f.id} className={"hn-finding" + (f.dismissed ? " is-dismissed" : "")}>
              <span className={"badge " + (SEV[f.severity] || "")}>{f.severity}</span>{" "}
              <code className="req-id">{f.id}</code> <b>{f.finding}</b>
              {f.where && <span className="muted"> · {f.where}</span>}
              {(f.why || f.fix) && (
                <p className="hn-finding-more">
                  {f.why && <>Why: {f.why}. </>}
                  {f.fix && <>Fix: {f.fix}</>}
                  {f.owner && <span className="muted"> ({f.owner})</span>}
                </p>
              )}
              {f.dismissed ? (
                <p className="hn-finding-more muted">
                  Dismissed by <b>{f.dismissed.by}</b> {ago(f.dismissed.at)}: {f.dismissed.reason}
                </p>
              ) : (
                <span className="hn-waive">
                  <input
                    value={why[f.id] || ""}
                    placeholder="Why it can be set aside (recorded)"
                    onChange={(e) => setWhy({ ...why, [f.id]: e.target.value })}
                  />
                  <button
                    className="btn secondary btn-sm"
                    disabled={!who.trim() || !(why[f.id] || "").trim()}
                    title={`Dismiss as ${who}: only the step's approver can`}
                    onClick={() => dismiss(r, f)}
                  >
                    Dismiss
                  </button>
                </span>
              )}
            </div>
          ))}
          {r.state === "done" && !r.findings.length && <p className="muted hn-finding-more">No findings.</p>}
        </div>
      ))}
      <div className="hn-acts">
        {open.length > 0 && onRequestChanges && (
          <button
            className="btn secondary btn-sm"
            onClick={() =>
              onRequestChanges(
                "Fix these review findings:\n" +
                  open
                    .map(
                      (f) =>
                        `- ${f.id} (${f.severity}, ${f.by}): ${f.finding}${f.fix ? ". Fix: " + f.fix : ""}`,
                    )
                    .join("\n"),
              )
            }
          >
            Request changes with the open findings
          </button>
        )}
        {open.length > 0 && (
          <label className="field hn-as">
            <span className="muted">Dismiss as</span>
            <input list="hn-people" value={who} onChange={(e) => setAs(e.target.value)} className="hn-name" />
          </label>
        )}
      </div>
    </div>
  );
}

function counts(r) {
  const n = {};
  for (const f of r.findings) if (!f.dismissed) n[f.severity] = (n[f.severity] || 0) + 1;
  const parts = ["CRITICAL", "HIGH", "MEDIUM", "LOW"].filter((x) => n[x]).map((x) => `${n[x]} ${x}`);
  return parts.length ? parts.join(", ") : "no open findings";
}

// GateEvidence: what the approver approves with, at the gate: the persona
// versions the run used, the reviews, Plan's standards, and what still
// stops the approval.
export function GateEvidence({ stepId, runId, onRequestChanges }) {
  const step = S.harness?.steps?.find((x) => x.rule.step === stepId);
  if (!step) return null;
  const used = (S.harness.record || []).filter((e) => e.run === runId && e.action === "consulted");
  const personas = used.filter((e) => e.personaVersion && !e.item);
  const kbs = used.filter((e) => e.item);
  const rows = step.compliance || [];
  const departs = rows.filter((r) => r.status === "departs");
  const waived = departs.filter((r) => r.waiver?.action === "waiver-approved");
  return (
    <div className="hn-gate">
      {personas.length > 0 && (
        <p className="hn-gate-line">
          <Icon.user />
          <span>
            <b>Personas:</b>{" "}
            {personas.map((e, i) => (
              <span key={i}>
                {i ? " · " : ""}
                {e.description
                  .replace(/^Ran as /, "")
                  .replace(/^Checked against the (.*) persona's review, /, "$1 (in the prompt), ")}
              </span>
            ))}
            {kbs.length > 0 && (
              <span className="muted">
                {" "}
                · {kbs.length} knowledge base{kbs.length === 1 ? "" : "s"} searched
              </span>
            )}
          </span>
        </p>
      )}
      {step.enforced && (
        <p
          className={
            "hn-gate-line" + (!step.complianceFound || waived.length < departs.length ? " req-f-error" : "")
          }
        >
          <Icon.shield />
          <span>
            <b>Enterprise standards:</b>{" "}
            {!step.complianceFound
              ? "plan.md has no Standards compliance table yet"
              : `${rows.length - departs.length} of ${rows.length} comply or do not apply; ${departs.length} depart${departs.length === 1 ? "s" : ""}, ${waived.length} with an approved waiver (decide them above)`}
          </span>
        </p>
      )}
      {step.reviews?.length > 0 && <Reviews step={step} onRequestChanges={onRequestChanges} />}
      {step.blocking?.length > 0 && (
        <p className="hn-gate-line req-f-error">
          <Icon.lock />
          <span>
            <b>Cannot be approved yet:</b> {step.blocking.join("; ")}.
          </span>
        </p>
      )}
    </div>
  );
}

// TrackLead: an existing-project step's lead persona (core
// trackpersonas.go): it shapes how the step works, after the step's own
// instructions, and its knowledge bases are searched with the step's
// input. They are the persona's: added in Library › Personas, as for
// Feature. Feature's steps show their People card instead.
export function TrackLead({ wf, stepId }) {
  const key = wf.id + "|" + wf.steps.map((s) => s.cmd).join();
  // on every visit: the persona's knowledge bases may have changed
  useEffect(() => {
    if (!backend.TrackLeads) return;
    let gone = false;
    backend
      .TrackLeads()
      .then((m) => {
        if (gone) return;
        S.trackLeads = { key, leads: m || {} };
        update();
      })
      .catch(() => {});
    return () => (gone = true);
  }, [key]);
  const p = S.trackLeads?.key === key ? S.trackLeads.leads[stepId] : null;
  if (!p) return null;
  return (
    <div className="hn-card wf-track-lead">
      <div className="hn-head">
        <Icon.user />
        <b>Lead persona</b>
        <span className="muted">
          {p.name} v{p.version} · works within this step's own instructions
        </span>
      </div>
      <StepKnowledge step={{ persona: p, knowledge: p.knowledge }} enforced={false} />
    </div>
  );
}
