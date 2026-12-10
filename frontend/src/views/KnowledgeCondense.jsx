// Condense a knowledge base (core kbcondense.go): the AI rewrites each
// document concisely, as "What to do" and "How to do", keeping every
// number, ID, code and link; what it may have dropped is listed for
// review. A summary (topics, key terms, the questions it answers) helps the
// AI pick what to search. The person chooses what search reads: the
// originals, the condensed versions, or both.
//   CondenseRow     on a knowledge base's card: start, progress, stop, use
//   CondensedView   one document's condensed version, in Knowledge › View
import { backend } from "../backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { mdRender } from "../markdown.js";
import { FileLink } from "../FileLinks.jsx";
import { ago } from "../time.js";
// Ask AI, at a run's conversation (loaded on use: Playground imports
// Knowledge through its sources menu)
const openConversation = (id) => import("./Playground.jsx").then((m) => m.openConversation(id));

const cs = () => (S.condense ||= {}); // knowledge base id → its condensing

export async function loadCondense(ids) {
  await Promise.all(
    ids.map((id) =>
      backend
        .CondenseStatus?.(id)
        .then((st) => (cs()[id] = st))
        .catch(() => {}),
    ),
  );
  update();
}

// onCondenseEvent: a "kb.condense" event (progress, or done)
export function onCondenseEvent(e) {
  if (!e.kb) return;
  const st = (cs()[e.kb] ||= { kb: e.kb, docs: [] });
  Object.assign(st, {
    done: e.done,
    total: e.total,
    running: !!e.running,
    doing: e.summary || "",
    run: e.run || st.run,
    conversation: e.conversation || st.conversation,
    calls: e.calls ?? st.calls,
    callsPlan: e.callsPlan ?? st.callsPlan,
  });
  update();
  if (!e.running)
    backend
      .CondenseStatus(e.kb)
      .then((s) => {
        cs()[e.kb] = s;
        if (S.knView?.id === e.kb) S.knView.cond = s;
        update();
      })
      .catch(() => {});
}

export const condensedOf = (id) => cs()[id];
export const toReview = (st) => (st?.docs || []).filter((d) => d.missing?.length || d.error);

async function start(kb) {
  let plan;
  try {
    plan = await backend.PlanCondense(kb.id);
  } catch (e) {
    return toast(errMsg(e), "error");
  }
  if (!plan.toDo && cs()[kb.id]?.summary)
    return toast(`${kb.name}: every document is condensed and unchanged.`);
  const ok = await confirmDialog(
    (plan.split
      ? `${plan.split === 1 ? "One long document is" : plan.split + " long documents are"} condensed in sections cut at ${plan.split === 1 ? "its" : "their"} headings, side by side, so ${plan.split === 1 ? "it" : "they"} can be read part by part and only changed sections are done again. `
      : "") +
      `The AI rewrites ${plan.toDo} of its ${plan.parts || plan.documents} ${plan.split ? "documents and sections" : "documents"} concisely, as “What to do” and “How to do”, keeping every number, name, ID, code and link, and writes a summary of the whole.` +
      ` That is about ${plan.calls} AI request${plan.calls === 1 ? "" : "s"} (short documents go several to a request), ${plan.parallel || 1} at a time, with ` +
      (plan.model ? `the agent's fast model (${plan.model})` : "the agent and model in Settings") +
      (plan.toDo < (plan.parts || plan.documents)
        ? `; the ${(plan.parts || plan.documents) - plan.toDo} unchanged ones are kept`
        : "") +
      (plan.tables
        ? `. Its ${plan.tables} table${plan.tables === 1 ? " is" : "s are"} searched as they are`
        : "") +
      ". The originals stay as they are, and search keeps reading them until you choose otherwise.",
    { title: `Condense ${kb.name}?`, ok: "Condense" },
  );
  if (!ok) return;
  try {
    cs()[kb.id] = await backend.CondenseKnowledgeBase(kb.id);
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function setUse(kb, use) {
  try {
    const saved = await backend.SetKnowledgeUse(kb.id, use);
    Object.assign(kb, { use: saved.use || "" });
    update();
    toast(
      use === "condensed"
        ? `${kb.name}: search reads the condensed versions.`
        : use === "both"
          ? `${kb.name}: search reads the originals and the condensed versions.`
          : `${kb.name}: search reads the originals.`,
    );
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

const pct = (a, b) => (a > 0 ? Math.round((1 - b / a) * 100) : 0);

// CondenseRow: a knowledge base's condensing, on its card
export function CondenseRow({ kb, busy, onReview }) {
  const st = cs()[kb.id];
  if (!kb.indexed) return null;
  if (st?.running)
    return (
      <div className="kc-row" aria-live="polite">
        <span className="spinner" />
        <span>
          Condensing: {st.done || 0} of {st.total || "…"} document{st.total === 1 ? "" : "s"} done
          {st.callsPlan > 0 && (
            <span className="muted">
              {" "}
              · AI request {Math.min((st.calls || 0) + 1, st.callsPlan)} of {st.callsPlan}
            </span>
          )}
          {st.doing ? <span className="muted"> · {st.doing.replace(/^condens(e|ed|ing) /i, "")}</span> : null}
        </span>
        {(st.run || st.conversation) && (
          <button
            className="btn secondary btn-sm"
            title="Each document is one AI run in Ask AI: watch what the AI writes as it goes"
            onClick={() => openConversation(st.run || st.conversation)}
          >
            Watch in Ask AI
          </button>
        )}
        <button className="btn secondary btn-sm" onClick={() => backend.StopCondense(kb.id).catch(() => {})}>
          Stop
        </button>
      </div>
    );
  const docs = (st?.docs || []).filter((d) => d.file);
  if (!docs.length)
    return (
      <div className="kc-row">
        <button
          className="btn secondary btn-sm"
          disabled={busy}
          title="Have the AI rewrite its documents concisely, losing nothing, as What to do and How to do"
          onClick={() => start(kb)}
        >
          <Icon.spark /> Condense…
        </button>
        {st?.error && <span className="muted">{st.error}</span>}
      </div>
    );
  const nDocs = new Set(docs.map((d) => d.doc || d.name)).size;
  const before = docs.reduce((n, d) => n + (d.bytes || 0), 0),
    after = docs.reduce((n, d) => n + (d.size || 0), 0),
    review = toReview(st);
  return (
    <div className="kc-box">
      <div className="kc-row">
        <span>
          <b>Condensed</b> {nDocs} document{nDocs === 1 ? "" : "s"}
          {nDocs < docs.length && <span className="muted"> ({docs.length} parts)</span>}
          {before > 0 && <span className="muted"> · {pct(before, after)}% shorter</span>}
          {st.finished && <span className="muted"> · {ago(st.finished)}</span>}
        </span>
        {review.length > 0 ? (
          <button className="badge badge-warn kc-review" onClick={onReview} title="See what may be missing">
            {review.length} to review
          </button>
        ) : (
          <span
            className="badge badge-ok"
            title="Every number, ID, code and link of the originals is in them"
          >
            nothing missing
          </span>
        )}
      </div>
      {st.error && <p className="muted kc-note">{st.error}</p>}
      <label className="kc-use">
        <span>Search reads</span>
        <select value={kb.use || ""} onChange={(e) => setUse(kb, e.target.value)} disabled={busy}>
          <option value="">the originals</option>
          <option value="condensed">the condensed versions</option>
          <option value="both">both</option>
        </select>
      </label>
      {st.summary && (
        <details className="kc-summary">
          <summary>Summary: topics, key terms, questions it answers</summary>
          <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(st.summary) }} />
        </details>
      )}
      <div className="kc-row">
        <button className="btn secondary btn-sm" disabled={busy} onClick={() => start(kb)}>
          Condense again
        </button>
        <span className="muted kc-note">Only new and changed documents.</span>
        {st.conversation && (
          <button className="link kc-note" onClick={() => openConversation(st.run || st.conversation)}>
            The AI's work, in Ask AI
          </button>
        )}
      </div>
    </div>
  );
}

// CondensedView: one document's condensed version and what it may lack
export function CondensedView({ d }) {
  if (!d)
    return (
      <p className="muted">
        <span className="spinner" /> Loading…
      </p>
    );
  if (d.error && !d.markdown) return <div className="banner error">{d.error}</div>;
  return (
    <>
      <div className="kbv-doc-head">
        <b>Condensed</b>
        {d.file && <FileLink path={d.file}>{d.file}</FileLink>}
        {d.bytes > 0 && (
          <span className="muted">
            {d.bytes.toLocaleString()} → {d.size.toLocaleString()} characters ({pct(d.bytes, d.size)}%
            shorter)
          </span>
        )}
      </div>
      {d.missing?.length > 0 ? (
        <div className="banner warn kc-missing">
          <b>In the original but not found in the condensed version:</b>
          <ul>
            {d.missing.map((m) => (
              <li key={m}>
                <code className="inline-code">{m}</code>
              </li>
            ))}
          </ul>
          <span className="muted">
            Check whether each matters: edit the condensed file to add it, or keep search on the originals for
            this knowledge base.
          </span>
        </div>
      ) : (
        <p className="muted">Every number, ID, code, link and name of the original is in it.</p>
      )}
      <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(d.markdown || "") }} />
    </>
  );
}
