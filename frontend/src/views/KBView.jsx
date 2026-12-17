// KBView: a knowledge base as the AI sees it (Knowledge › View). Its
// documents, one document as indexed (a text's passages under their
// headings, a table's rows), and a search that finds what search_knowledge
// would (core knowledgeview.go).
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, errMsg } from "../store.js";
import { Icon, Tabs } from "../ui.jsx";
import { mdRender } from "../lib/markdown.js";
import { ago } from "../lib/time.js";
import { FileLink } from "../FileLinks.jsx";
import { matchesQuery } from "../lib/knowledgeSearch.js";
import { sectionsOf, kindLabel, stripMarkers, KINDS } from "./kbview.js";
import { CondensedView, toReview, setKnowledgeUse, loadCondense } from "./KnowledgeCondense.jsx";
import { ConfluencePanel, loadConfluence } from "./KnowledgeConfluence.jsx";

const kv = () =>
  (S.knView ||= { id: "", docs: null, doc: null, open: "", q: "", filter: "", hits: null, err: "" });

// review: show only the documents whose condensed version may lack
// something, condensed
export function openKBView(id, { review = false } = {}) {
  S.knView = {
    id,
    docs: null,
    doc: null,
    open: "",
    q: "",
    filter: "",
    hits: null,
    err: "",
    review,
    mode: "",
    kind: "", // business | technical: only those sections ("" all)
    panel: "", // "confluence": Prepare for Confluence
  };
  update();
  backend
    .CondenseStatus?.(id)
    .then((st) => {
      const v = kv();
      if (v.id !== id) return;
      v.cond = st;
      update();
      if (review) {
        const first = toReview(st)[0];
        if (first) openDoc(first.name, "", "condensed");
      }
    })
    .catch(() => {});
  backend
    .KnowledgeDocuments(id)
    .then((docs) => {
      const v = kv();
      if (v.id !== id) return;
      v.docs = docs || [];
      update();
      if (v.review) return;
      // back where you were: the document and tab you had open last
      const last = (S.knLast || {})[id];
      if (last && v.docs.some((d) => d.name === last.open)) openDoc(last.open, "", last.mode);
      else if (v.docs[0]) openDoc(v.docs[0].name);
    })
    .catch((e) => ((kv().err = errMsg(e)), (kv().docs = []), update()));
}

// closeKBView: back to the list, whose card reads the condensing state
// again (what you changed here: its size, what you edited)
export const closeKBView = () => {
  const id = S.knView?.id;
  S.knView = null;
  update();
  if (id) loadCondense([id]);
};

// mode: "" the document as indexed, "condensed" its condensed version
async function openDoc(name, heading, mode = "") {
  const v = kv();
  v.open = name;
  v.doc = null;
  v.at = heading || "";
  v.mode = mode;
  (S.knLast ||= {})[v.id] = { open: name, mode };
  update();
  try {
    const d =
      mode === "condensed"
        ? await backend.CondensedDocument(v.id, name)
        : await backend.KnowledgeDocument(v.id, name);
    if (kv().open === name && kv().mode === mode) kv().doc = d;
  } catch (e) {
    if (kv().open === name) kv().doc = { name, error: errMsg(e) };
  }
  update();
}
// refreshOpen: the open document read again when you come back to it
// from another screen (it may have changed meanwhile: an edit, condensing)
async function refreshOpen() {
  const v = kv(),
    { id, open, mode } = v;
  if (!id) return;
  try {
    const [d, st] = await Promise.all([
      open
        ? mode === "condensed"
          ? backend.CondensedDocument(id, open)
          : backend.KnowledgeDocument(id, open)
        : null,
      backend.CondenseStatus(id),
    ]);
    if (kv().id !== id || kv().open !== open || kv().mode !== mode) return;
    if (d) kv().doc = d;
    kv().cond = st;
    update();
  } catch {
    /* it stays as it was; opening the document reads it again */
  }
}

// refreshCondensed: after a section changed, the condensed copy and the
// condensing state again (its size, what it may lack), the cards kept
async function refreshCondensed() {
  const v = kv(),
    { id, open } = v;
  try {
    const [d, st] = await Promise.all([backend.CondensedDocument(id, open), backend.CondenseStatus(id)]);
    if (kv().id !== id || kv().open !== open) return;
    kv().doc = d;
    kv().cond = st;
    (S.condense ||= {})[id] = st; // the list's card too
    update();
  } catch {
    /* the cards show what they saved; the next open reads it all */
  }
}

const condOf = (v, name) =>
  (v.cond?.docs || []).find((d) => (d.name === name || d.doc === name) && (d.file || d.error));

// condInfo: a document's condensed version, a long one's sections taken
// together: its review ("" to review, approved, rejected, or "mixed")
function condInfo(v, name) {
  const parts = (v.cond?.docs || []).filter(
    (d) => (d.name === name || d.doc === name) && (d.file || d.error),
  );
  if (!parts.length) return null;
  const rs = new Set(parts.map((d) => d.review || ""));
  return { parts: parts.length, review: rs.size === 1 ? [...rs][0] : rs.has("rejected") ? "mixed" : "" };
}

// what the AI reads of a document, by the knowledge base's Search reads
// and the document's review: "original", "condensed", "both" or "mixed"
// (some sections condensed, the rejected ones original)
function aiReads(kb, c) {
  const use = kb?.use || "";
  if (!c || !use) return "original";
  if (c.review === "rejected") return "original";
  if (c.review === "mixed") return "mixed";
  return use === "both" ? "both" : "condensed";
}
const READS = {
  original: "the original",
  condensed: "the condensed copy",
  both: "the original and the condensed copy",
  mixed: "the condensed copy, and the original for rejected sections",
};
const KB_READS = { "": "the originals", condensed: "the condensed copies", both: "both" };
const REVIEW = {
  "": "condensed · to review",
  approved: "condensed · approved",
  rejected: "condensed · rejected",
  mixed: "condensed · partly rejected",
};

async function search() {
  const v = kv(),
    q = v.q.trim();
  if (!q) return (v.hits = null), update();
  v.hits = "busy";
  update();
  try {
    v.hits = await backend.SearchKnowledgeBase(v.id, q, v.kind || "");
  } catch (e) {
    v.hits = { error: errMsg(e) };
  }
  update();
}

// a document's short name: a path's last part
const baseName = (n) =>
  String(n || "")
    .replace(/\/+$/, "")
    .split("/")
    .pop() || n;
// a document's name to show: its own title, or a path's file name
const shortName = (d) => (d.title && d.title !== d.name ? d.title : baseName(d.name));

const isMarkdown = (name) => /\.(md|markdown|mdx|txt)$/i.test(name) || !/\.[a-z0-9]+$/i.test(name);

// back: where the back button goes (Personas opens it too)
export function KBView({ back = "Knowledge" } = {}) {
  const v = kv();
  const kb = [...(S.kn?.list || []), ...(S.personas?.kbs || [])].find((k) => k.id === v.id);
  useEffect(() => {
    if (v.at) document.getElementById("kbv-at")?.scrollIntoView({ block: "start" });
  }, [v.doc]);
  // back from another screen: read what is open again
  useEffect(() => {
    if (v.doc) refreshOpen();
  }, [v.id]);
  const review = new Set(toReview(v.cond).map((d) => d.name));
  const docs = (v.docs || []).filter(
    (d) => matchesQuery(v.filter, [d.name, d.title]) && (!v.review || review.has(d.name)),
  );
  return (
    <section className="view kn-view">
      <div className="kn kbv">
        <header className="kbv-head">
          <button className="btn secondary btn-sm" onClick={closeKBView}>
            ‹ {back}
          </button>
          <div className="kbv-title">
            <h1>
              <Icon.book /> {kb?.name || v.id}
            </h1>
            {kb?.desc && <p className="muted">{kb.desc}</p>}
            {kb?.indexed && (
              <p className="muted kn-stats">
                Indexed {ago(kb.indexed)} · {kb.stats.documents} document{kb.stats.documents === 1 ? "" : "s"}
                {kb.stats.tables
                  ? ` · ${kb.stats.tables} table${kb.stats.tables === 1 ? "" : "s"}`
                  : ""} · {kb.stats.passages} passages
              </p>
            )}
            {kb?.indexed && (
              <button
                className={"btn secondary btn-sm kbv-conf-btn" + (v.panel === "confluence" ? " on" : "")}
                aria-expanded={v.panel === "confluence"}
                onClick={() => {
                  v.panel = v.panel === "confluence" ? "" : "confluence";
                  if (v.panel) loadConfluence(v.id);
                  update();
                }}
              >
                <Icon.file /> Prepare for Confluence
              </button>
            )}
            {kb && v.cond?.docs?.length > 0 && (
              <label className="kbv-reads">
                <span>
                  The AI reads <b>{KB_READS[kb.use || ""]}</b>
                </span>
                <select
                  aria-label="What the AI reads"
                  value={kb.use || ""}
                  onChange={(e) => setKnowledgeUse(kb, e.target.value)}
                >
                  <option value="">Originals</option>
                  <option value="condensed">Condensed copies</option>
                  <option value="both">Both</option>
                </select>
              </label>
            )}
          </div>
        </header>

        {v.panel === "confluence" && kb && <ConfluencePanel kb={kb} />}

        <div className="kbv-search">
          <input
            type="search"
            className="hk-search"
            value={v.q}
            placeholder="Search it the way the AI does, e.g. why do orders fail?"
            aria-label="Search this knowledge base"
            onChange={(e) => ((v.q = e.target.value), e.target.value.trim() || (v.hits = null), update())}
            onKeyDown={(e) => e.key === "Enter" && search()}
          />
          <select
            className="kbv-kind"
            aria-label="Which knowledge"
            title="Business knowledge says what the business does and its rules; technical knowledge says how the systems do it"
            value={v.kind}
            onChange={(e) => {
              v.kind = e.target.value;
              update();
              if (v.q.trim()) search();
            }}
          >
            <option value="">All knowledge</option>
            <option value="business">Business</option>
            <option value="technical">Technical</option>
          </select>
          <button className="btn secondary" disabled={!v.q.trim()} onClick={search}>
            Search
          </button>
        </div>
        {v.hits === "busy" && (
          <p className="muted">
            <span className="spinner" /> Searching…
          </p>
        )}
        {v.hits?.error && <div className="banner error">{v.hits.error}</div>}
        {Array.isArray(v.hits) && (
          <div className="kbv-hits" aria-label="What the AI would find">
            <p className="muted">
              {v.hits.length
                ? `What the AI would find in ${KB_READS[kb?.use || ""]}: the ${v.hits.length} best passage${v.hits.length === 1 ? "" : "s"}, best first.`
                : "Nothing found. The AI would find nothing for this either."}
            </p>
            {v.hits.map((h, i) => (
              <button
                key={i}
                className="kbv-hit"
                onClick={() =>
                  h.version === "condensed"
                    ? openDoc(h.name.split("#")[0], "", "condensed")
                    : openDoc(h.name.split("#")[0], h.heading)
                }
              >
                {v.cond?.docs?.length > 0 && (
                  <span className={"kbv-vtag v-" + (h.version || "original")}>
                    {h.version === "condensed" ? "Condensed" : "Original"}
                  </span>
                )}
                <b>{h.title}</b>
                {h.heading && <span className="muted"> › {h.heading}</span>}
                {KINDS[h.kind] && <span className={"kb-kind k-" + h.kind}>{kindLabel(h.kind, h.type)}</span>}
                <span className="kbv-hit-text">
                  {(() => {
                    const t = stripMarkers(h.text);
                    return t.length > 280 ? t.slice(0, 280) + "…" : t;
                  })()}
                </span>
              </button>
            ))}
          </div>
        )}

        {v.err ? (
          <div className="banner error">{v.err}</div>
        ) : v.docs === null ? (
          <p className="muted">
            <span className="spinner" /> Loading…
          </p>
        ) : !v.docs.length ? (
          <p className="muted">The index holds no documents. Check its sources, then index it again.</p>
        ) : (
          <div className="kbv-body">
            <nav className="kbv-docs" aria-label="Documents">
              {review.size > 0 && (
                <label className="kc-filter">
                  <input
                    type="checkbox"
                    checked={!!v.review}
                    onChange={(e) => ((v.review = e.target.checked), update())}
                  />{" "}
                  Only the {review.size} to review
                </label>
              )}
              {v.docs.length > 8 && (
                <input
                  type="search"
                  className="hk-search"
                  value={v.filter}
                  placeholder={`Filter ${v.docs.length} documents`}
                  aria-label="Filter documents"
                  onChange={(e) => ((v.filter = e.target.value), update())}
                />
              )}
              {docs.map((d) => (
                <button
                  key={d.name}
                  className={"kbv-doc" + (v.open === d.name ? " on" : "")}
                  aria-current={v.open === d.name ? "true" : undefined}
                  title={d.name}
                  onClick={() => openDoc(d.name, "", v.review && condOf(v, d.name) ? "condensed" : "")}
                >
                  {d.kind === "table" ? <Icon.metrics /> : <Icon.file />}
                  <span className="kbv-doc-name">{shortName(d)}</span>
                  <small className="muted">
                    {d.kind === "table"
                      ? `${d.rows} rows`
                      : `${d.passages} passage${d.passages === 1 ? "" : "s"}`}
                  </small>
                  {(() => {
                    const c = condInfo(v, d.name);
                    if (!c) return null;
                    return (
                      <span
                        className={"kbv-ctag r-" + (c.review || "todo") + (review.has(d.name) ? " miss" : "")}
                        title={
                          "Condensed" +
                          (c.parts > 1 ? ` in ${c.parts} sections` : "") +
                          (review.has(d.name) ? "; its condensed copy may lack something" : "") +
                          ". The AI reads " +
                          READS[aiReads(kb, c)] +
                          "."
                        }
                      >
                        {c.review === "approved" ? "✓" : c.review === "rejected" ? "✕" : "●"}
                      </span>
                    );
                  })()}
                </button>
              ))}
              {!docs.length && <p className="muted">No documents match.</p>}
            </nav>
            <article className="kbv-doc-view" aria-live="polite">
              {v.open && v.cond?.docs?.length > 0 && <VersionBar v={v} kb={kb} />}
              {v.mode === "condensed" ? (
                <CondensedView d={v.doc} kb={v.id} onChanged={refreshCondensed} />
              ) : (
                <Doc d={v.doc} at={v.at} kind={v.kind} />
              )}
            </article>
          </div>
        )}
      </div>
    </section>
  );
}

// VersionBar: which version of the document this is, which the AI reads,
// and what changing it does
function VersionBar({ v, kb }) {
  const c = condInfo(v, v.open);
  const reads = aiReads(kb, c);
  const cond = v.mode === "condensed";
  return (
    <div className="kbv-ver">
      <div className="kbv-ver-top">
        <Tabs
          className="seg kc-tabs"
          tabClass=""
          onClass="on"
          label="Which version"
          items={[
            { id: "", label: "Original" },
            {
              id: "condensed",
              label: "Condensed copy",
              disabled: !c,
              title: c ? undefined : "Not condensed yet",
            },
          ]}
          value={v.mode || ""}
          onChange={(m) => openDoc(v.open, "", m)}
        />
        {c && <span className={"kbv-ctag-text r-" + (c.review || "todo")}>{REVIEW[c.review || ""]}</span>}
        <span className={"kbv-reads-tag " + reads}>The AI reads {READS[reads]}</span>
      </div>
      <p className="muted kbv-ver-note">
        {cond
          ? "You are seeing the condensed copy the AI wrote from the original. Your changes to it are what the AI reads; condensing again redoes a copy you have not edited when its original changes or you reject it, and asks before redoing one you edited."
          : c
            ? "You are seeing the original, as indexed from its source. To change it, edit the source file, then Index again and Condense again (only changed parts are redone)."
            : "You are seeing the original, as indexed from its source. It is not condensed."}
      </p>
    </div>
  );
}

function Doc({ d, at, kind }) {
  if (!d)
    return (
      <p className="muted">
        <span className="spinner" /> Loading…
      </p>
    );
  if (d.error) return <div className="banner error">{d.error}</div>;
  return (
    <>
      <div className="kbv-doc-head">
        <b>{shortName(d)}</b>
        {d.file ? <FileLink path={d.file}>{d.file}</FileLink> : <code className="inline-code">{d.name}</code>}
      </div>
      {d.kind === "table" ? (
        <>
          <p className="muted">
            A table the AI queries with SQL: <code className="inline-code">{d.table}</code>
            {d.more ? ` · the first ${d.rowsShown?.length} of ${d.rows} rows` : ` · ${d.rows} rows`}
          </p>
          <div className="kbv-table">
            <table>
              <thead>
                <tr>
                  {(d.head || []).map((c) => (
                    <th key={c}>{c}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {(d.rowsShown || []).map((r, i) => (
                  <tr key={i}>
                    {r.map((c, j) => (
                      <td key={j}>{c}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      ) : (
        <Sections d={d} at={at} kind={kind} />
      )}
    </>
  );
}

// Sections: a text document's sections, each labelled business or
// technical; kind shows only those of one kind
function Sections({ d, at, kind }) {
  const all = sectionsOf(d.passages);
  const shown = kind ? all.filter((s) => s.kind === kind) : all;
  const hidden = all.length - shown.length;
  return (
    <>
      {hidden > 0 && (
        <p className="muted kbv-kind-note">
          Showing its {shown.length} {KINDS[kind].toLowerCase()} section{shown.length === 1 ? "" : "s"};{" "}
          {hidden} other{hidden === 1 ? " is" : "s are"} hidden. Choose All knowledge to see every section.
        </p>
      )}
      {shown.map((s, i) => (
        <section key={i} className="kbv-sec" id={at && s.heading === at ? "kbv-at" : undefined}>
          {(s.heading || KINDS[s.kind]) && (
            <h3 className="kbv-sec-head">
              {s.heading}
              {KINDS[s.kind] && <span className={"kb-kind k-" + s.kind}>{kindLabel(s.kind, s.type)}</span>}
            </h3>
          )}
          {isMarkdown(d.name) ? (
            <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(s.text) }} />
          ) : (
            <pre className="kbv-pre">{s.text}</pre>
          )}
        </section>
      ))}
    </>
  );
}
