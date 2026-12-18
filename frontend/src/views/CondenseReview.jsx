// CondenseReview: review a knowledge base's condensed versions (Knowledge ›
// Review condensed). A list of its documents, a long one's sections under
// it, each with its size before and after, what it may lack and its
// review; the one picked, condensed beside its original; approve or reject
// it, or several at once (core kbcondense.go ReviewCondensed). A rejected
// one is read from its original, and condensing again redoes it.
import { useEffect } from "react";
import { register } from "../shortcuts.js";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon, Tabs, Spinner } from "../ui.jsx";
import { mdRender } from "../lib/markdown.js";
import { FileLink } from "../FileLinks.jsx";
import { ago } from "../lib/time.js";
import { condensedOf, shorter, startCondense } from "./KnowledgeCondense.jsx";

const rv = () => S.knReview;
const STATUS = { "": "To review", approved: "Approved", rejected: "Rejected" };
const FILTERS = [
  ["todo", "To review"],
  ["missing", "May lack something"],
  ["approved", "Approved"],
  ["rejected", "Rejected"],
  ["", "All"],
];
const k = (n) => (n >= 1000 ? (n / 1000).toFixed(1) + "k" : String(n || 0));
const headOf = (d) => (d.doc ? d.title.split(" › ").slice(1).join(" › ") || d.title : d.title || d.name);

export function openCondenseReview(kb) {
  S.knReview = { id: kb.id, name: kb.name, filter: "todo", sel: "", picked: [], doc: null, view: "side" };
  update();
  const st = condensedOf(kb.id);
  const first = (st?.docs || []).find((d) => d.file && !d.review) || (st?.docs || []).find((d) => d.file);
  if (first) pick(first.name);
  else rv().filter = "";
}
export const closeCondenseReview = () => ((S.knReview = null), update());

async function pick(name) {
  const r = rv();
  r.sel = name;
  r.doc = null;
  update();
  try {
    const d = await backend.CondensedDocument(r.id, name);
    if (rv()?.sel === name) rv().doc = d;
  } catch (e) {
    if (rv()?.sel === name) rv().doc = { error: errMsg(e) };
  }
  update();
}

function matches(d, f) {
  if (f === "todo") return !d.review;
  if (f === "missing") return d.missing?.length > 0 || !!d.error;
  if (f) return d.review === f;
  return true;
}

async function decide(names, verdict) {
  const r = rv();
  if (!names.length) return;
  try {
    const st = await backend.ReviewCondensed(r.id, names, verdict);
    S.condense[r.id] = st;
    r.picked = [];
    const word =
      verdict === "approved" ? "Approved" : verdict === "rejected" ? "Rejected" : "Back to review:";
    toast(
      `${word} ${names.length === 1 ? "1" : names.length}${verdict === "rejected" ? " — search reads the original instead; Condense again redoes it" : ""}.`,
    );
    // on to the next one to review
    if (verdict && names.includes(r.sel)) {
      const docs = st.docs.filter((d) => d.file);
      const i = docs.findIndex((d) => d.name === r.sel);
      const next = [...docs.slice(i + 1), ...docs.slice(0, i)].find((d) => !d.review);
      if (next) return pick(next.name);
    }
    if (r.sel) pick(r.sel);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// embedded: inside a knowledge base's Review tab (KBView), without its
// own way back and title
export function CondenseReview({ embedded = false } = {}) {
  const r = rv();
  const st = condensedOf(r.id);
  // keyboard: A approves, R rejects, ↑ ↓ move (not while typing)
  useEffect(() => {
    const on = (e) => {
      const r = rv();
      if (!r?.sel) return false;
      const list = (condensedOf(r.id)?.docs || []).filter((d) => d.file && matches(d, r.filter));
      const i = list.findIndex((d) => d.name === r.sel);
      if (e.key === "a") decide([r.sel], "approved");
      else if (e.key === "r") decide([r.sel], "rejected");
      else if (e.key === "ArrowDown" && list[i + 1]) pick(list[i + 1].name);
      else if (e.key === "ArrowUp" && i > 0) pick(list[i - 1].name);
      else return false;
      e.preventDefault();
    };
    return register({
      id: "condense-review",
      scope: "knowledge",
      keys: ["a", "r", "arrowdown", "arrowup"],
      help: [
        ["a", "Approve the condensed version"],
        ["r", "Reject it (search reads the original)"],
        ["arrowdown", "Next or previous document (↑ ↓)"],
      ],
      run: on,
    });
  }, []);
  const all = (st?.docs || []).filter((d) => d.file || d.error);
  const count = (f) => all.filter((d) => matches(d, f)).length;
  const shown = all.filter((d) => matches(d, r.filter));
  const before = all.reduce((n, d) => n + (d.bytes || 0), 0),
    after = all.reduce((n, d) => n + (d.size || 0), 0);
  const docsN = new Set(all.map((d) => d.doc || d.name)).size;
  const clean = all.filter((d) => !d.review && d.file && !d.missing?.length && !d.error).map((d) => d.name);
  const picked = r.picked;
  const togglePick = (n) => {
    const now = rv().picked; // not the render's copy: two quick ticks both count
    rv().picked = now.includes(n) ? now.filter((x) => x !== n) : [...now, n];
    update();
  };
  // group a long document's sections under it
  const rows = [];
  let lastDoc = "";
  for (const d of shown) {
    if (d.doc && d.doc !== lastDoc) rows.push({ group: d.doc });
    lastDoc = d.doc || "";
    rows.push(d);
  }
  const d = r.doc;
  const sel = all.find((x) => x.name === r.sel);
  return (
    <section className={embedded ? "cr-view cr-embedded" : "view cr-view"}>
      <header className="cr-head">
        {!embedded && (
          <button className="btn secondary btn-sm" onClick={closeCondenseReview}>
            <Icon.back /> Knowledge
          </button>
        )}
        <div className="cr-title">
          {!embedded && <h1>Review condensed: {r.name}</h1>}
          <p className="muted">
            {docsN} document{docsN === 1 ? "" : "s"}
            {all.length > docsN
              ? ` in ${all.length} ${all.some((d) => d.entry) ? "entries" : "parts"}`
              : ""}{" "}
            · {k(before)} → {k(after)} characters ({shorter(before, after)})
            {st?.finished ? ` · condensed ${ago(st.finished)}` : ""}
          </p>
        </div>
        <div className="cr-head-acts">
          {clean.length > 0 && (
            <button
              className="btn secondary btn-sm"
              title="Approve every one still to review that lacks nothing of its original"
              onClick={() => decide(clean, "approved")}
            >
              <Icon.check /> Approve {clean.length} with nothing missing
            </button>
          )}
          {count("rejected") > 0 && (
            <button
              className="btn primary btn-sm"
              disabled={st?.running}
              title="Condense the rejected ones again"
              onClick={() => startCondense({ id: r.id, name: r.name })}
            >
              Redo {count("rejected")} rejected
            </button>
          )}
        </div>
      </header>
      {st?.summary && (
        <details className="cr-summary">
          <summary>Summary of the knowledge base: topics, key terms, questions it answers</summary>
          <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(st.summary) }} />
        </details>
      )}
      <Tabs
        className="cr-stats"
        tabClass="cr-stat"
        onClass="on"
        label="Show"
        items={FILTERS.map(([f, l]) => ({
          id: f,
          className: f ? "s-" + f : "",
          label: (
            <>
              <b>{count(f)}</b> {l}
            </>
          ),
        }))}
        value={r.filter}
        onChange={(f) => ((r.filter = f), (r.picked = []), update())}
      />
      <div className="cr-body">
        <nav className="cr-list" aria-label="Condensed documents and sections">
          {picked.length > 0 && (
            <div className="cr-bulk">
              <span>{picked.length} selected</span>
              <button className="btn primary btn-sm" onClick={() => decide(picked, "approved")}>
                Approve
              </button>
              <button className="btn secondary btn-sm" onClick={() => decide(picked, "rejected")}>
                Reject
              </button>
              <button className="link" onClick={() => ((r.picked = []), update())}>
                Clear
              </button>
            </div>
          )}
          {!rows.length && <p className="muted cr-empty">Nothing here.</p>}
          {rows.map((x) =>
            x.group ? (
              <div key={"g" + x.group} className="cr-group">
                <Icon.file /> {x.group}
              </div>
            ) : (
              <div
                key={x.name}
                className={"cr-row" + (x.name === r.sel ? " on" : "") + (x.doc ? " sub" : "")}
                onClick={() => pick(x.name)}
              >
                <input
                  type="checkbox"
                  aria-label={"Select " + headOf(x)}
                  checked={picked.includes(x.name)}
                  onClick={(e) => e.stopPropagation()}
                  onChange={() => togglePick(x.name)}
                />
                <span className="cr-row-main">
                  <span className="cr-row-title">{headOf(x)}</span>
                  <span className="cr-row-meta">
                    {/* a document's later entries carry no size of the original:
                        its first entry has it */}
                    {x.bytes
                      ? `${k(x.bytes)} → ${k(x.size)} · ${shorter(x.bytes, x.size)}`
                      : `${k(x.size)} characters`}
                    {x.missing?.length > 0 && (
                      <span className="cr-miss"> · {x.missing.length} may be missing</span>
                    )}
                    {x.error && <span className="cr-miss"> · failed</span>}
                  </span>
                </span>
                <span className={"cr-pill r-" + (x.review || "todo")}>{STATUS[x.review || ""]}</span>
              </div>
            ),
          )}
        </nav>
        <div className="cr-detail">
          {!r.sel && <p className="muted cr-empty">Pick one on the left to review it.</p>}
          {r.sel && (
            <>
              <div className="cr-detail-head">
                <div>
                  <h2>{sel ? headOf(sel) : r.sel}</h2>
                  <p className="muted">
                    {sel?.doc ? sel.doc + " · " : ""}
                    {sel &&
                      (sel.bytes
                        ? `${k(sel.bytes)} → ${k(sel.size)} characters`
                        : `${k(sel.size)} characters`)}
                    {d?.file && (
                      <>
                        {" · "}
                        <FileLink path={d.file}>edit the condensed file</FileLink>
                      </>
                    )}
                  </p>
                </div>
                <div className="cr-decide">
                  <span className={"cr-pill r-" + (sel?.review || "todo")}>{STATUS[sel?.review || ""]}</span>
                  {sel?.review ? (
                    <button className="btn secondary btn-sm" onClick={() => decide([r.sel], "")}>
                      Undo
                    </button>
                  ) : null}
                  <button
                    className="btn secondary btn-sm cr-reject"
                    title="Search reads the original instead; Condense again redoes it (R)"
                    disabled={sel?.review === "rejected"}
                    onClick={() => decide([r.sel], "rejected")}
                  >
                    <Icon.x /> Reject
                  </button>
                  <button
                    className="btn primary btn-sm"
                    title="It keeps what matters (A)"
                    disabled={sel?.review === "approved" || !sel?.file}
                    onClick={() => decide([r.sel], "approved")}
                  >
                    <Icon.check /> Approve
                  </button>
                </div>
              </div>
              {sel?.missing?.length > 0 && (
                <div className="banner warn cr-missing">
                  <b>In the original, not found in the condensed version:</b>{" "}
                  {sel.missing.map((m) => (
                    <code key={m} className="inline-code">
                      {m}
                    </code>
                  ))}
                  <span className="muted"> Check each: reject it, or approve it if it does not matter.</span>
                </div>
              )}
              <div className="cr-views">
                <Tabs
                  className="cr-views-tabs"
                  tabClass=""
                  onClass="on"
                  label="Show"
                  items={[
                    { id: "side", label: "Side by side" },
                    { id: "condensed", label: "Condensed" },
                    { id: "original", label: "Original" },
                  ]}
                  value={r.view}
                  onChange={(v) => ((r.view = v), update())}
                />
                <span className="muted cr-keys">A approve · R reject · ↑ ↓ move</span>
              </div>
              {!d && (
                <p className="muted">
                  <Spinner /> Loading…
                </p>
              )}
              {d?.error && <div className="banner error">{d.error}</div>}
              {d && !d.error && (
                <div className={"cr-panes v-" + r.view}>
                  {r.view !== "original" && (
                    <div className="cr-pane">
                      <div className="cr-pane-head">Condensed</div>
                      <div
                        className="rich md"
                        dangerouslySetInnerHTML={{ __html: mdRender(d.markdown || "") }}
                      />
                    </div>
                  )}
                  {r.view !== "condensed" && (
                    <div className="cr-pane">
                      <div className="cr-pane-head">Original</div>
                      <div
                        className="rich md"
                        dangerouslySetInnerHTML={{ __html: mdRender(d.original || "") }}
                      />
                    </div>
                  )}
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </section>
  );
}
