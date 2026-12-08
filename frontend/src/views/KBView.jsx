// KBView: a knowledge base as the AI sees it (Knowledge › View). Its
// documents, one document as indexed (a text's passages under their
// headings, a table's rows), and a search that finds what search_knowledge
// would (core knowledgeview.go).
import { useEffect } from "react";
import { backend } from "../backend.js";
import { S, update, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { mdRender } from "../markdown.js";
import { ago } from "../time.js";
import { FileLink } from "../FileLinks.jsx";
import { matchesQuery } from "../knowledgeSearch.js";
import { sectionsOf } from "./kbview.js";

const kv = () =>
  (S.knView ||= { id: "", docs: null, doc: null, open: "", q: "", filter: "", hits: null, err: "" });

export function openKBView(id) {
  S.knView = { id, docs: null, doc: null, open: "", q: "", filter: "", hits: null, err: "" };
  update();
  backend
    .KnowledgeDocuments(id)
    .then((docs) => {
      const v = kv();
      if (v.id !== id) return;
      v.docs = docs || [];
      update();
      if (v.docs[0]) openDoc(v.docs[0].name);
    })
    .catch((e) => ((kv().err = errMsg(e)), (kv().docs = []), update()));
}

export const closeKBView = () => ((S.knView = null), update());

async function openDoc(name, heading) {
  const v = kv();
  v.open = name;
  v.doc = null;
  v.at = heading || "";
  update();
  try {
    const d = await backend.KnowledgeDocument(v.id, name);
    if (kv().open === name) kv().doc = d;
  } catch (e) {
    if (kv().open === name) kv().doc = { name, error: errMsg(e) };
  }
  update();
}

async function search() {
  const v = kv(),
    q = v.q.trim();
  if (!q) return (v.hits = null), update();
  v.hits = "busy";
  update();
  try {
    v.hits = await backend.SearchKnowledgeBase(v.id, q);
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
  const docs = (v.docs || []).filter((d) => matchesQuery(v.filter, [d.name, d.title]));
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
          </div>
        </header>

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
                ? `What the AI would find: the ${v.hits.length} best passage${v.hits.length === 1 ? "" : "s"}, best first.`
                : "Nothing found. The AI would find nothing for this either."}
            </p>
            {v.hits.map((h, i) => (
              <button key={i} className="kbv-hit" onClick={() => openDoc(h.name, h.heading)}>
                <b>{h.title}</b>
                {h.heading && <span className="muted"> › {h.heading}</span>}
                <span className="kbv-hit-text">
                  {h.text.length > 280 ? h.text.slice(0, 280) + "…" : h.text}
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
                  onClick={() => openDoc(d.name)}
                >
                  {d.kind === "table" ? <Icon.metrics /> : <Icon.file />}
                  <span className="kbv-doc-name">{shortName(d)}</span>
                  <small className="muted">
                    {d.kind === "table"
                      ? `${d.rows} rows`
                      : `${d.passages} passage${d.passages === 1 ? "" : "s"}`}
                  </small>
                </button>
              ))}
              {!docs.length && <p className="muted">No documents match.</p>}
            </nav>
            <article className="kbv-doc-view" aria-live="polite">
              <Doc d={v.doc} at={v.at} />
            </article>
          </div>
        )}
      </div>
    </section>
  );
}

function Doc({ d, at }) {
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
        sectionsOf(d.passages).map((s, i) => (
          <section key={i} className="kbv-sec" id={at && s.heading === at ? "kbv-at" : undefined}>
            {s.heading && <h3 className="kbv-sec-head">{s.heading}</h3>}
            {isMarkdown(d.name) ? (
              <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(s.text) }} />
            ) : (
              <pre className="kbv-pre">{s.text}</pre>
            )}
          </section>
        ))
      )}
    </>
  );
}
