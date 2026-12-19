// KBView: a knowledge base as the AI sees it (Knowledge › Open). Its
// documents, one document as indexed (a text's passages under their
// headings, a table's rows), and a search that finds what search_knowledge
// would (core knowledgeview.go).
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, errMsg, toast } from "../store.js";
import { Icon, Tabs, TabPanel, Spinner } from "../ui.jsx";
import { mdRender } from "../lib/markdown.js";
import { ago } from "../lib/time.js";
import { FileLink } from "../FileLinks.jsx";
import { matchesQuery } from "../lib/knowledgeSearch.js";
import { sectionsOf, kindLabel, stripMarkers, KINDS } from "./kbview.js";
import {
  CondensedView,
  CondenseRow,
  toReview,
  setKnowledgeUse,
  loadCondense,
  startCondense,
} from "./KnowledgeCondense.jsx";
import { CondenseReview, openCondenseReview } from "./CondenseReview.jsx";
import { UseInSpec } from "../components/UseInSpec.jsx";
import { openLibraryExport } from "../components/LibraryZip.jsx";

// Ask AI, at a run's conversation (loaded on use)
const openConversation = (id) => import("./Playground.jsx").then((m) => m.openConversation(id));
import { ConfluencePanel, loadConfluence } from "./KnowledgeConfluence.jsx";
import { BuildPanel, BuildHint } from "./KnowledgeBuild.jsx";

const kv = () =>
  (S.knView ||= { id: "", docs: null, doc: null, open: "", q: "", filter: "", hits: null, err: "" });

// review: show only the documents whose condensed version may lack
// something, condensed
// tab: docs (the default), build, review, confluence or settings
export function openKBView(id, { review = false, tab = "" } = {}) {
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
    tab: tab || (review ? "review" : "docs"),
    searching: false, // the search box is open
  };
  update();
  const status = (backend.CondenseStatus?.(id) || Promise.resolve(null)).catch(() => null);
  status
    .then((st) => {
      const v = kv();
      if (v.id !== id || !st) return;
      v.cond = st;
      (S.condense ||= {})[id] = st;
      update();
      if (v.tab !== "docs") showTab(v.tab);
    })
    .catch(() => {});
  backend
    .KnowledgeDocuments(id)
    // the condensing state first, so the first document opens on its
    // condensed copy when it has one
    .then((docs) => status.then(() => docs))
    .then((docs) => {
      const v = kv();
      if (v.id !== id) return;
      v.docs = docs || [];
      update();
      // back where you were: the document and tab you had open last
      const last = (S.knLast || {})[id];
      if (last && v.docs.some((d) => d.name === last.open)) openDoc(last.open, "", last.mode);
      else if (v.docs[0]) {
        // a condensed document opens on its condensed copy, where you edit it
        const name = v.docs[0].name;
        openDoc(name, "", condInfo(v, name) ? "condensed" : "");
      }
    })
    .catch((e) => ((kv().err = errMsg(e)), (kv().docs = []), update()));
}

// closeKBView: back to the list, whose card reads the condensing state
// again (what you changed here: its size, what you edited)
export const closeKBView = () => {
  const id = S.knView?.id;
  S.knView = null;
  S.knReview = null;
  update();
  if (id) loadCondense([id]);
};

// showTab: one of a knowledge base's tabs; Review and Confluence load
// what they show
export function showTab(tab) {
  const v = kv();
  if (!v) return;
  v.tab = tab;
  const kb = kbOf(v.id);
  if (tab === "review" && kb && S.knReview?.id !== v.id) openCondenseReview(kb);
  if (tab === "confluence") loadConfluence(v.id);
  update();
}
const kbOf = (id) => [...(S.kn?.list || []), ...(S.personas?.kbs || [])].find((k) => k.id === id);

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
    const d = await loadDoc(v.id, name, mode);
    if (kv().open === name && kv().mode === mode) kv().doc = d;
  } catch (e) {
    if (kv().open === name) kv().doc = { name, error: errMsg(e) };
  }
  update();
}
// loadDoc: a document as indexed, its condensed copy, or both ("both":
// [original, condensed], side by side)
function loadDoc(id, name, mode) {
  if (mode === "condensed") return backend.CondensedDocument(id, name);
  if (mode === "both")
    return Promise.all([
      backend.KnowledgeDocument(id, name).catch((e) => ({ name, error: errMsg(e) })),
      backend.CondensedDocument(id, name).catch((e) => ({ name, error: errMsg(e) })),
    ]);
  return backend.KnowledgeDocument(id, name);
}

// refreshOpen: the open document read again when you come back to it
// from another screen (it may have changed meanwhile: an edit, condensing)
async function refreshOpen() {
  const v = kv(),
    { id, open, mode } = v;
  if (!id) return;
  try {
    const [d, st] = await Promise.all([open ? loadDoc(id, open, mode) : null, backend.CondenseStatus(id)]);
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
// what a document read by its knowledge base's choice alone reads
const KB_READS_DOC = { "": "original", condensed: "condensed", both: "both" };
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
  const docs = (v.docs || []).filter((d) => matchesQuery(v.filter, [d.name, d.title]));
  const condensed = (v.cond?.docs || []).filter((d) => d.file);
  const todo = condensed.filter((d) => !d.review).length;
  const tab = v.tab || "docs";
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
                {kb.stats.tables ? ` · ${kb.stats.tables} table${kb.stats.tables === 1 ? "" : "s"}` : ""}
              </p>
            )}
          </div>
          <div className="kbv-head-acts">
            {kb && (
              <button
                className="kc-chip"
                title="What search and the AI read: change it in Settings"
                onClick={() => showTab("settings")}
              >
                The AI reads {KB_READS[kb.use || ""]}
              </button>
            )}
            <button
              className={"btn secondary btn-sm" + (v.searching ? " on" : "")}
              aria-expanded={!!v.searching}
              title="Search it the way the AI does"
              onClick={() => (
                (v.searching = !v.searching), v.searching || ((v.q = ""), (v.hits = null)), update()
              )}
            >
              <Icon.search /> Search
            </button>
          </div>
        </header>

        {v.searching && <SearchBox v={v} kb={kb} />}

        <Tabs
          className="kbv-tabs"
          tabClass="kbv-tab"
          onClass="on"
          label="Knowledge base"
          idBase="kbv"
          items={[
            { id: "docs", label: "Documents" },
            { id: "build", label: "Build", title: "Gather, shape and publish what it holds" },
            condensed.length > 0 && {
              id: "review",
              label: <>Review{todo > 0 && <span className="kbv-tab-n">{todo}</span>}</>,
              title: "Approve or reject each condensed document",
            },
            kb?.indexed && { id: "confluence", label: "Confluence", title: "Pages for Confluence, as a zip" },
            { id: "settings", label: "Settings" },
          ].filter(Boolean)}
          value={tab}
          onChange={showTab}
        />

        <TabPanel idBase="kbv" value={tab} className="kbv-panel">
          {tab === "review" && S.knReview?.id === v.id ? (
            <>
              <BuildHint kb={kb} step="structure" onOpen={() => showTab("build")}>
                To pick passages from every source, edit them and write them in a template's entries, use the
                builder.
              </BuildHint>
              <CondenseReview embedded />
            </>
          ) : tab === "build" && kb ? (
            <BuildPanel kb={kb} />
          ) : tab === "confluence" && kb ? (
            <>
              <BuildHint kb={kb} step="publish" onOpen={() => showTab("build")}>
                To publish straight to your Confluence site, update pages there, or add to them, use the
                builder.
              </BuildHint>
              <ConfluencePanel kb={kb} />
            </>
          ) : tab === "settings" ? (
            <KBSettings kb={kb} id={v.id} />
          ) : v.err ? (
            <div className="banner error">{v.err}</div>
          ) : v.docs === null ? (
            <p className="muted">
              <Spinner /> Loading…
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
                {docs.map((d) => {
                  const c = condInfo(v, d.name);
                  const edited = (v.cond?.docs || []).some(
                    (x) => (x.name === d.name || x.doc === d.name) && x.edited,
                  );
                  const state = !c
                    ? ""
                    : review.has(d.name)
                      ? "miss"
                      : c.review === "rejected"
                        ? "rejected"
                        : edited
                          ? "edited"
                          : c.review === "approved"
                            ? "approved"
                            : "todo";
                  return (
                    <button
                      key={d.name}
                      className={"kbv-doc" + (v.open === d.name ? " on" : "")}
                      aria-current={v.open === d.name ? "true" : undefined}
                      title={
                        d.name +
                        (c
                          ? ` · ${DOC_STATE[state]} · the AI reads ${READS[aiReads(kb, c)]}`
                          : " · not condensed")
                      }
                      onClick={() => openDoc(d.name, "", c ? v.mode || "condensed" : "")}
                    >
                      {state ? (
                        <span className={"kbv-dot s-" + state} aria-label={DOC_STATE[state]} />
                      ) : d.kind === "table" ? (
                        <Icon.metrics />
                      ) : (
                        <Icon.file />
                      )}
                      <span className="kbv-doc-name">{shortName(d)}</span>
                      <small className="muted">
                        {state && state !== "approved" && state !== "todo"
                          ? DOC_STATE[state]
                          : d.kind === "table"
                            ? `${d.rows} rows`
                            : ""}
                      </small>
                    </button>
                  );
                })}
                {!docs.length && <p className="muted">No documents match.</p>}
                {condensed.length > 0 && (
                  <p className="muted kbv-legend">
                    <span className="kbv-dot s-edited" /> edited by you <span className="kbv-dot s-todo" /> to
                    review <span className="kbv-dot s-approved" /> approved{" "}
                    <span className="kbv-dot s-miss" /> may lack something
                  </p>
                )}
              </nav>
              <article className="kbv-doc-view" aria-live="polite">
                {v.open && <VersionBar v={v} kb={kb} />}
                {v.mode === "condensed" ? (
                  <CondensedView d={v.doc} kb={v.id} onChanged={refreshCondensed} />
                ) : v.mode === "both" ? (
                  <SideBySide v={v} />
                ) : (
                  <Doc d={v.doc} at={v.at} kind={v.kind} />
                )}
              </article>
            </div>
          )}
        </TabPanel>
      </div>
    </section>
  );
}

// a document's state in the list, in words
const DOC_STATE = {
  todo: "to review",
  approved: "approved",
  rejected: "rejected: the AI reads the original",
  edited: "edited by you",
  miss: "may lack something",
};

// SearchBox: search the knowledge base the way the AI does
function SearchBox({ v, kb }) {
  return (
    <div className="kbv-searchbox">
      <div className="kbv-search">
        <input
          type="search"
          className="hk-search"
          value={v.q}
          autoFocus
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
          <Spinner /> Searching…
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
              onClick={() => {
                v.tab = "docs";
                if (h.version === "condensed") openDoc(h.name.split("#")[0], "", "condensed");
                else openDoc(h.name.split("#")[0], h.heading);
              }}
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
    </div>
  );
}

// SideBySide: the original and its condensed copy, to compare
function SideBySide({ v }) {
  const [orig, cond] = v.doc || [];
  if (!v.doc)
    return (
      <p className="muted">
        <Spinner /> Loading…
      </p>
    );
  return (
    <div className="kbv-sbs">
      <div>
        <h3 className="kbv-sbs-head">Original</h3>
        {orig?.error ? <div className="banner error">{orig.error}</div> : <Sections d={orig} at="" kind="" />}
      </div>
      <div>
        <h3 className="kbv-sbs-head">Condensed copy</h3>
        {cond?.error ? (
          <div className="banner error">{cond.error}</div>
        ) : (
          <div
            className="rich md"
            dangerouslySetInnerHTML={{ __html: mdRender(stripMarkers(cond?.markdown || "")) }}
          />
        )}
      </div>
    </div>
  );
}

// VersionBar: which version of the document you see (the condensed copy,
// the original, or both side by side), its review, and what the AI reads
function VersionBar({ v, kb }) {
  const c = condInfo(v, v.open);
  const reads = aiReads(kb, c);
  const decide = async (verdict) => {
    const names = (v.cond?.docs || [])
      .filter((d) => (d.name === v.open || d.doc === v.open) && d.file)
      .map((d) => d.name);
    try {
      const st = await backend.ReviewCondensed(v.id, names, verdict);
      v.cond = st;
      (S.condense ||= {})[v.id] = st;
      update();
      toast(
        verdict === "approved"
          ? "Approved."
          : verdict === "rejected"
            ? "Rejected: the AI reads the original instead. Condense again redoes it."
            : "Back to review.",
      );
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <div className="kbv-ver">
      <div className="kbv-ver-top">
        <Tabs
          className="seg kc-tabs"
          tabClass=""
          onClass="on"
          label="Which version"
          items={[
            {
              id: "condensed",
              label: "Condensed",
              disabled: !c,
              title: c ? "The copy the AI wrote, which you can edit" : "Not condensed yet",
            },
            { id: "", label: "Original", title: "As indexed from its source" },
            {
              id: "both",
              label: "Side by side",
              disabled: !c,
              title: c ? "The original and the condensed copy, to compare" : "Not condensed yet",
            },
          ]}
          value={v.mode || ""}
          onChange={(m) => openDoc(v.open, "", m)}
        />
        {/* only when this document differs from the knowledge base's
            choice, shown in the header */}
        {reads !== (KB_READS_DOC[kb?.use || ""] || "original") && (
          <span
            className={"kbv-reads-tag " + reads}
            title={
              v.mode === "condensed"
                ? "Your changes to the condensed copy are what the AI reads. Condensing again keeps a copy you edited unless you choose otherwise."
                : "To change the original, edit its source file, then Index again and Condense again (only changed parts are redone)."
            }
          >
            The AI reads {READS[reads]}
          </span>
        )}
        {c && (
          <span className="kbv-review">
            <span className={"kbv-ctag-text r-" + (c.review || "todo")}>{REVIEW[c.review || ""]}</span>
            {c.review !== "approved" && (
              <button className="link" onClick={() => decide("approved")}>
                Approve
              </button>
            )}
            {c.review !== "rejected" && (
              <button className="link" onClick={() => decide("rejected")}>
                Reject
              </button>
            )}
            {c.review && (
              <button className="link" onClick={() => decide("")}>
                Undo
              </button>
            )}
          </span>
        )}
      </div>
    </div>
  );
}

function Doc({ d, at, kind }) {
  if (!d)
    return (
      <p className="muted">
        <Spinner /> Loading…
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

// KBSettings: what you set once for a knowledge base: its sources, what
// the AI reads, condensing, and the rest
function KBSettings({ kb, id }) {
  const st = S.condense?.[id];
  const condensed = (st?.docs || []).some((d) => d.file);
  const knowledge = () => import("./Knowledge.jsx");
  if (!kb)
    return (
      <p className="muted">
        <Spinner /> Loading…
      </p>
    );
  return (
    <div className="kbv-settings">
      <section className="kbv-set">
        <h3>Sources</h3>
        <ul className="kbv-srcs">
          {kb.sources.map((x, i) => (
            <li key={i}>
              <code className="inline-code">{x.value}</code> <span className="muted">{x.kind}</span>
            </li>
          ))}
        </ul>
        <div className="kbv-set-acts">
          <button
            className="btn secondary btn-sm"
            onClick={() => knowledge().then((m) => (closeKBView(), m.editKB(kb)))}
          >
            Change sources and name…
          </button>
          <button
            className="btn secondary btn-sm"
            disabled={!!S.kn?.busy}
            onClick={() => knowledge().then((m) => m.index(kb.id))}
          >
            {S.kn?.busy === kb.id ? <Spinner /> : null} Index again
          </button>
        </div>
        {kb.indexed && (
          <p className="muted">
            Indexed {ago(kb.indexed)}: {kb.stats.documents} document{kb.stats.documents === 1 ? "" : "s"},{" "}
            {kb.stats.passages} passages
            {S.kn?.changed?.includes(kb.id) ? ". Files changed since: Index again reads only those." : "."}
          </p>
        )}
      </section>
      <section className="kbv-set">
        <h3>What the AI reads</h3>
        <div className="kbv-radios" role="radiogroup" aria-label="What the AI reads">
          {[
            ["", "The originals", "as indexed from the sources"],
            ["condensed", "The condensed copies", "shorter, sorted into business and technical sections"],
            ["both", "Both", "the originals and the condensed copies"],
          ].map(([val, l, sub]) => (
            <label key={val}>
              <input
                type="radio"
                name="kb-use"
                checked={(kb.use || "") === val}
                disabled={val !== "" && !condensed}
                onChange={() => setKnowledgeUse(kb, val)}
              />{" "}
              {l} <span className="muted">· {sub}</span>
            </label>
          ))}
        </div>
        {!condensed && <p className="muted">Condense it first to read the condensed copies.</p>}
      </section>
      <section className="kbv-set">
        <h3>Condensing</h3>
        <CondenseRow kb={kb} />
        {!st?.running && (
          <>
            <div className="kbv-set-acts">
              <button
                className="btn secondary btn-sm"
                disabled={!kb.indexed}
                onClick={() => startCondense(kb)}
              >
                <Icon.spark /> {condensed ? "Condense again…" : "Condense…"}
              </button>
              {(st?.run || st?.conversation) && (
                <button className="link" onClick={() => openConversation(st.run || st.conversation)}>
                  The AI's work, in Ask AI
                </button>
              )}
            </div>
            <p className="muted">
              The AI rewrites the documents into knowledge entries, one page per topic, keeping every number,
              name and link. Condensing again asks before replacing a copy you edited.
            </p>
            <BuildHint kb={kb} step="structure" onOpen={() => showTab("build")}>
              To choose what goes in, correct it first, and write it in a template's entries with earlier
              versions kept, use the builder.
            </BuildHint>
          </>
        )}
      </section>
      <section className="kbv-set">
        <h3>More</h3>
        <UseInSpec kind="knowledge" id={kb.id} />
        <div className="kbv-set-acts">
          <button
            className="btn secondary btn-sm"
            title="Save it as a zip: its files, condensed copies and the tools it uses"
            onClick={() => openLibraryExport({ kbs: [kb.id] })}
          >
            <Icon.upload /> Export…
          </button>
          <button
            className="btn secondary btn-sm danger"
            onClick={() => knowledge().then(async (m) => (await m.deleteKB(kb)) && closeKBView())}
          >
            Delete…
          </button>
        </div>
      </section>
    </div>
  );
}
