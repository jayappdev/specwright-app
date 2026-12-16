// Condense a knowledge base (core kbcondense.go): the AI rewrites each
// document concisely, one section per topic, each labelled business or
// technical (the app's knowledge skill), keeping every number, ID, code
// and link; what it may have dropped is listed for
// review. A summary (topics, key terms, the questions it answers) helps the
// AI pick what to search. The person chooses what search reads: the
// originals, the condensed versions, or both.
//   CondenseRow     on a knowledge base's card: start, progress, stop; once
//                   condensed, one line: its review, what search reads,
//                   Review (CondenseReview.jsx), more
//   startCondense   asks, then condenses (new, changed and rejected ones)
//   CondensedView   one document's condensed version, in Knowledge › View,
//                   section by section (KBSections.jsx)
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { askFields, confirmDialog } from "../Dialog.jsx";
import { mdRender } from "../lib/markdown.js";
import { FileLink } from "../FileLinks.jsx";
import { ago } from "../lib/time.js";
import { KBSections } from "./KBSections.jsx";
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

export const startCondense = (kb) => start(kb);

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
      `The AI rewrites ${plan.toDo} of its ${plan.parts || plan.documents} ${plan.split ? "documents and sections" : "documents"} concisely, one section per topic, each labelled business or technical, keeping every number, name, ID, code and link, and writes a summary of the whole.` +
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
  // documents you edited by hand: kept, unless you choose to lose the edits
  let redoEdited = false;
  if (plan.edited) {
    const KEEP = "Keep my edits",
      REDO = "Condense them again (my edits are lost)";
    const got = await askFields("Documents you edited", {
      message: `You edited ${plan.edited === 1 ? "one document" : plan.edited + " documents"} by hand that would be condensed again (${plan.edited === 1 ? "its original changed, or you rejected it" : "their originals changed, or you rejected them"}).`,
      ok: "Condense",
      fields: [
        {
          name: "edited",
          label: "Your edited documents",
          options: [KEEP, REDO],
          value: KEEP,
          required: true,
        },
      ],
    });
    if (!got) return;
    redoEdited = got.edited === REDO;
  }
  try {
    cs()[kb.id] = await backend.CondenseKnowledgeBase(kb.id, redoEdited);
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

export const setKnowledgeUse = (kb, use) => setUse(kb, use);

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
// shorter: "62% shorter", or "12% longer" once you added to it
const shorter = (a, b) => (b > a ? `${Math.round((b / a - 1) * 100)}% longer` : `${pct(a, b)}% shorter`);

// CondenseRow: a knowledge base's condensing, on its card
export function CondenseRow({ kb, busy }) {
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
          title="Have the AI rewrite its documents concisely, losing nothing, each section labelled business or technical"
          onClick={() => start(kb)}
        >
          <Icon.spark /> Condense…
        </button>
        {st?.error && <span className="muted">{st.error}</span>}
      </div>
    );
  const nDocs = new Set(docs.map((d) => d.doc || d.name)).size;
  const before = docs.reduce((n, d) => n + (d.bytes || 0), 0),
    after = docs.reduce((n, d) => n + (d.size || 0), 0);
  const todo = docs.filter((d) => !d.review).length,
    rejected = docs.filter((d) => d.review === "rejected").length;
  const review = () => import("./CondenseReview.jsx").then((m) => m.openCondenseReview(kb));
  return (
    <div className="kc-strip">
      <span className={"kc-state " + (todo || rejected ? "warn" : "ok")} aria-hidden="true">
        <Icon.check />
      </span>
      <span className="kc-strip-main">
        <b>Condensed</b>
        <span className="muted">
          {" "}
          {nDocs} doc{nDocs === 1 ? "" : "s"}
          {docs.length > nDocs ? ` · ${docs.length} parts` : ""}
          {before > 0 ? ` · ${shorter(before, after)}` : ""}
          {st.finished ? ` · ${ago(st.finished)}` : ""}
        </span>
      </span>
      <button
        className={"kc-chip " + (rejected ? "bad" : todo ? "warn" : "ok")}
        onClick={review}
        title="Review each condensed document and section: approve or reject"
      >
        {todo ? `${todo} to review` : rejected ? `${rejected} rejected` : "All approved"}
      </button>
      <select
        className="kc-use-sel"
        aria-label="Search reads"
        title="What search and the AI read"
        value={kb.use || ""}
        onChange={(e) => setUse(kb, e.target.value)}
        disabled={busy}
      >
        <option value="">AI reads originals</option>
        <option value="condensed">AI reads condensed</option>
        <option value="both">AI reads both</option>
      </select>
      <button className="btn secondary btn-sm" onClick={review}>
        Review
      </button>
      <details className="kc-more">
        <summary className="btn secondary btn-sm" aria-label="More condensing actions" title="More">
          ⋯
        </summary>
        <div className="kc-menu" role="menu">
          <button role="menuitem" disabled={busy} onClick={() => start(kb)}>
            Condense again <span className="muted">new, changed, rejected and old-format</span>
          </button>
          {st.conversation && (
            <button role="menuitem" onClick={() => openConversation(st.run || st.conversation)}>
              The AI's work, in Ask AI
            </button>
          )}
        </div>
      </details>
      {st.oldFormat > 0 && (
        <p className="muted kc-note kc-strip-note">
          {st.oldFormat} condensed {st.oldFormat === 1 ? "copy is" : "copies are"} in the old format (What to
          do, How to do). Condense again to move {st.oldFormat === 1 ? "it" : "them"} to the new one, with
          each section labelled business or technical.
        </p>
      )}
      {st.error && <p className="muted kc-note kc-strip-note">{st.error}</p>}
    </div>
  );
}

// CondensedView: one document's condensed version and what it may lack
export function CondensedView({ d, kb, onChanged }) {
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
        <b>Condensed copy</b>
        {d.file && (
          <span title="The AI-written copy: editing it changes what the AI reads">
            <FileLink path={d.file}>Edit the condensed file</FileLink>
          </span>
        )}
        {d.bytes > 0 && (
          <span className="muted">
            {d.bytes.toLocaleString()} → {d.size.toLocaleString()} characters ({shorter(d.bytes, d.size)})
          </span>
        )}
      </div>
      {d.changed ? (
        <div className="banner warn">
          The original changed since this copy was condensed. It was kept because you edited it. To pick up
          the change, use ⋯ › Condense again and choose to condense your edited documents again, or edit the
          sections here.
        </div>
      ) : d.edited ? (
        <p className="muted">You edited this copy. Condensing again keeps it unless you choose otherwise.</p>
      ) : null}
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
      {kb && !d.error ? (
        <KBSections kb={kb} name={d.name} markdown={d.markdown} onChanged={onChanged} />
      ) : (
        <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(d.markdown || "") }} />
      )}
    </>
  );
}
