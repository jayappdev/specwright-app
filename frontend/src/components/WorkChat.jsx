// Chatting about a piece of Spec workflow work after the workflow (core
// workrecord.go): Ask AI with the work as a source (its decisions, its code
// map, its people and knowledge, through work_record and code_map), and the
// revisions the AI proposes to its documents (propose_revision), which a
// person applies or declines here: nothing is written before that.
import { useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { lineDiff, diffCount } from "../views/tools/toolHistory.js";
import { openPreview } from "../FileLinks.jsx";

// openWorkChat: a new Ask AI conversation about a work, with the baseline's
// knowledge base when there is one. w: {ref, title, kind}.
export async function openWorkChat(w) {
  const { continueInPlayground } = await import("../views/Playground.jsx");
  const sources = [{ kind: "work", value: w.ref, label: w.title }];
  try {
    const kbs = (await backend.KnowledgeBases?.()) || [];
    const base = kbs.find((k) => k.indexed && /^Baseline\b/.test(k.name));
    if (base) sources.push({ kind: "kb", value: base.id, label: base.name });
  } catch {
    // no knowledge bases: the work's own tools are enough
  }
  if (S.pg) S.pg.parents = [];
  continueInPlayground([], { sources });
}

// ---- revisions ----

export async function loadRevisions() {
  if (!S.ws || !backend.Revisions) return;
  try {
    S.revisions = (await backend.Revisions("")) || [];
  } catch {
    S.revisions = [];
  }
  update();
}

if (typeof window !== "undefined") window.addEventListener("specwright:revisions", () => loadRevisions());

// sameWork: a work's folder as the views name it (from the workspace, or
// from the spec project) and as the revisions keep it (from the workspace)
const sameWork = (a, b) => a === b || a.endsWith("/" + b) || b.endsWith("/" + a);

export const pendingRevisions = (work) =>
  (S.revisions || []).filter((r) => r.state === "pending" && (!work || sameWork(r.work, work)));

async function decide(r, apply) {
  try {
    const done = apply ? await backend.ApplyRevision(r.id) : await backend.DeclineRevision(r.id);
    // the work's views read their documents again (Code map, Change report, Requirements)
    if (apply) S.revisedAt = Date.now();
    toast(
      apply
        ? `Revised ${done.doc.split("/").pop()}` +
            (done.later?.length ? `. Check what was written after it: ${done.later.join(", ")}` : "")
        : "Declined",
      "ok",
    );
  } catch (e) {
    toast(errMsg(e), "error");
  }
  await loadRevisions();
}

// RevisionCard: one proposal, its reason and its change, to apply or
// decline.
export function RevisionCard({ r, open: startOpen }) {
  const [open, setOpen] = useState(!!startOpen);
  const d = lineDiff(r.before, r.after);
  const { add, del } = diffCount(d);
  const keep = d.map((l, i) => d.slice(Math.max(0, i - 2), i + 3).some((x) => x.t !== " "));
  const rows = [];
  d.forEach((l, i) => {
    if (keep[i]) rows.push(l);
    else if (rows.length && rows[rows.length - 1].t !== "…") rows.push({ t: "…", s: "" });
  });
  return (
    <div className={"rev-card rev-" + r.state}>
      <div className="rev-head">
        <Icon.pencil />
        <button
          className="link rev-doc"
          onClick={() => openPreview(r.doc)}
          title="Open the document as it is now"
        >
          {r.doc}
        </button>
        <span className="muted">
          <span className="dl-add">+{add}</span> <span className="dl-del">−{del}</span>
        </span>
        <span className="rev-state">
          {r.state === "pending"
            ? "waits for you"
            : `${r.state} by ${r.by || "?"} · ${new Date(r.when).toLocaleString()}`}
        </span>
      </div>
      <p className="rev-reason">
        <b>Why:</b> {r.reason}
      </p>
      {r.later?.length > 0 && (
        <p className="muted rev-later">
          <Icon.warn /> Written after it, may be out of date: {r.later.join(", ")}
        </p>
      )}
      <button className="link" onClick={() => setOpen(!open)} aria-expanded={open}>
        {open ? "▾ Hide the change" : "▸ Show the change"}
      </button>
      {open && (
        <pre className="dl-diff rev-diff">
          {rows.map((l, i) => (
            <div
              key={i}
              className={l.t === "+" ? "dl-add" : l.t === "-" ? "dl-del" : l.t === "…" ? "muted" : ""}
            >
              {l.t === "…" ? "  …" : l.t + " " + l.s}
            </div>
          ))}
        </pre>
      )}
      {r.state === "pending" && (
        <div className="rev-acts">
          <button className="btn" onClick={() => decide(r, true)}>
            Apply
          </button>
          <button className="btn secondary" onClick={() => decide(r, false)}>
            Decline
          </button>
          <span className="muted">
            Applying records a new version by you; an approved Feature document needs approving again.
          </span>
        </div>
      )}
    </div>
  );
}

// PendingRevisions: the proposals that wait for a decision (of one work,
// or all).
export function PendingRevisions({ work, title = "Proposed revisions" }) {
  const rs = pendingRevisions(work);
  if (!rs.length) return null;
  return (
    <section className="dz-section rev-list" aria-label={title}>
      <h2>
        {title} <span className="badge">{rs.length}</span>
      </h2>
      <p className="muted">Proposed in a chat about this work. Nothing is written until you apply it.</p>
      {rs.map((r) => (
        <RevisionCard key={r.id} r={r} open={rs.length === 1} />
      ))}
    </section>
  );
}

// ChatAboutWork: the button that opens the chat.
export function ChatAboutWork({ w, label = "Chat about this work" }) {
  if (!w?.ref) return null;
  return (
    <button
      className="btn secondary"
      title="Ask AI about its decisions, its code, its people and knowledge; it can propose fixes to its documents"
      onClick={() => openWorkChat(w)}
    >
      <Icon.chat /> {label}
    </button>
  );
}
