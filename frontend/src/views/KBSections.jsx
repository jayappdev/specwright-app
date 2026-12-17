// KBSections: a condensed copy section by section (Knowledge › View ›
// Condensed copy; core kbsections.go, kbpage.go). Each section is a card:
// its title, kind and type, summary and keywords, and its text. You edit
// one (its classification as fields, its text as Markdown), move it up or
// down, add one where you want it, remove one, or have the AI write one
// again from the original, with a note on what to change: its new version
// is shown next to the old, and saved only when you use it.
//
// The whole page can be cut into sections again: by hand, as one text
// whose ## headings start the sections (their kind and type stay with
// their titles), or by the AI, whose new sections you see before using
// them. Every change rewrites the page's "On this page" list, the
// knowledge base's contents and its search, on the backend.
import { useEffect, useRef, useState } from "react";
import { backend } from "../api/backend.js";
import { toast, errMsg } from "../store.js";
import { confirmDialog } from "../Dialog.jsx";
import { mdRender } from "../lib/markdown.js";
import { AiProgress } from "../AiProgress.jsx";
import { Menu } from "../ui.jsx";
import { openPreview } from "../FileLinks.jsx";
import { KINDS, TYPES, kindLabel } from "./kbview.js";

// Ask AI, at the run that wrote a new version (loaded on use)
const openConversation = (id) => import("./Playground.jsx").then((m) => m.openConversation(id));

const REDO_PHASES = ["Reading the original", "Writing the section again", "Checking what it kept"];
const RESECTION_PHASES = ["Reading the page", "Choosing the sections", "Checking what it kept"];

// a section as the editor holds it
const draftOf = (s) => ({
  title: s?.title || "",
  kind: s?.kind || "business",
  type: s?.type || "concept",
  summary: s?.summary || "",
  keywords: (s?.keywords || []).join(", "),
  body: s?.body || "",
});

// KBSections: kb is the knowledge base's id, name the document's, file
// its condensed file; onChanged reloads the page around it (its size, what it may lack)
export function KBSections({ kb, name, file, markdown, onChanged }) {
  const [secs, setSecs] = useState(null);
  const [err, setErr] = useState("");
  const [open, setOpen] = useState(""); // "<doc>#<index>": the card being edited or redone
  const [mode, setMode] = useState(""); // edit | redo | add
  const [draft, setDraft] = useState(draftOf());
  const [note, setNote] = useState("");
  const [more, setMore] = useState(""); // what else the AI's new version should change
  const [busy, setBusy] = useState(false);
  const [redos, setRedos] = useState([]); // the AI's new versions, the latest last
  const [redoAt, setRedoAt] = useState(0); // the one you are looking at
  const [whole, setWhole] = useState(false); // the page as it is, not as cards
  const [addAt, setAddAt] = useState(-1); // where "add" puts the new section (-1: the end)
  const [pageDoc, setPageDoc] = useState(""); // the page being cut into sections again
  const [proposal, setProposal] = useState(null); // the AI's new sections
  const [drag, setDrag] = useState(""); // the card being dragged, for its look
  const dragged = useRef(""); // the same, read by drop before a render
  const [over, setOver] = useState(""); // the card it would go to

  useEffect(() => {
    let live = true;
    setSecs(null);
    setErr("");
    setOpen("");
    setMode("");
    backend
      .KBSections(kb, name)
      .then((s) => live && setSecs(s || []))
      .catch((e) => live && (setErr(errMsg(e)), setSecs([])));
    return () => {
      live = false;
    };
  }, [kb, name]);

  const keyOf = (s) => s.doc + "#" + s.index;
  const close = () => (
    setOpen(""), setMode(""), setRedos([]), setNote(""), setPageDoc(""), setProposal(null), setAddAt(-1)
  );
  const done = (list, msg) => {
    setSecs(list || []);
    close();
    toast(msg);
    onChanged?.();
  };

  const edit = (s) => (setOpen(keyOf(s)), setMode("edit"), setDraft(draftOf(s)), setRedos([]));
  const startRedo = (s) => (setOpen(keyOf(s)), setMode("redo"), setNote(""), setMore(""), setRedos([]));
  // add: a new section after s (none: at the end of the last page, or
  // at "at" of doc, from the gap between two cards)
  const add = (s, doc, at) => {
    const near = s || (doc ? secs.find((x) => x.doc === doc) : secs[secs.length - 1]);
    setOpen((doc || near?.doc || "") + "#-1");
    setAddAt(at ?? (s ? s.index + 1 : -1));
    setMode("add");
    setDraft(draftOf({ kind: near?.kind, type: near?.type }));
  };
  const editPage = (doc) => (close(), setPageDoc(doc), setMode("page"));
  const startResection = (doc) => (close(), setPageDoc(doc), setMode("resection"));
  const showVersions = (doc) => (close(), setPageDoc(doc), setMode("versions"));

  const save = async (s, d) => {
    setBusy(true);
    try {
      const list = await backend.SaveKBSection({
        kb,
        doc: s.doc,
        index: s.index,
        stamp: s.stamp || "",
        ...(s.index === -1 && s.at >= 0 ? { at: s.at } : {}),
        title: d.title,
        kind: d.kind,
        type: d.type,
        summary: d.summary,
        keywords: String(d.keywords || "")
          .split(/[,;]/)
          .map((w) => w.trim())
          .filter(Boolean),
        body: d.body,
      });
      done(list, s.index === -1 ? `Added “${d.title}”.` : `Saved “${d.title}”.`);
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };

  const remove = async (s) => {
    const ok = await confirmDialog(
      `“${s.title}” goes from the condensed copy, its “On this page” list, the knowledge base's contents and search. The original document keeps it.`,
      { title: "Remove this section?", ok: "Remove", danger: true },
    );
    if (!ok) return;
    try {
      done(await backend.RemoveKBSection(kb, s.doc, s.index, s.stamp), `Removed “${s.title}”.`);
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };

  const move = async (s, to) => {
    setBusy(true);
    try {
      setSecs((await backend.MoveKBSection(kb, s.doc, s.index, s.stamp, to)) || []);
      onChanged?.();
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };

  // runRedo: the AI writes the section again from the original; with
  // improve, it changes the new version you are looking at as your next
  // note asks. Every version it wrote stays, to go back to with ‹ ›.
  const runRedo = async (s, improve) => {
    setBusy(true);
    try {
      const r = await backend.RedoKBSection(
        kb,
        s.doc,
        s.index,
        s.stamp,
        improve ? more : note,
        improve ? redos[redoAt]?.draft || "" : "",
      );
      const all = [...redos, { ...r, note: improve ? more : note }];
      setRedos(all);
      setRedoAt(all.length - 1);
      if (improve) setMore("");
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };

  if (err) return <div className="banner error">{err}</div>;
  if (!secs)
    return (
      <p className="muted">
        <span className="spinner" /> Loading the sections…
      </p>
    );
  const page = <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(markdown || "") }} />;
  if (!secs.length) return page; // a page without sections: as it is

  let lastPart = null;
  const parts = new Set(secs.map((x) => x.doc)).size > 1; // a long document's parts: each its own page
  const idle = !busy && !mode;
  const redoing = mode === "redo" ? secs.find((x) => keyOf(x) === open) : null;
  // drop: a dragged card goes where the one it is dropped on is (same page only)
  const drop = (s) => (e) => {
    e.preventDefault();
    setOver("");
    const from = secs.find((x) => keyOf(x) === dragged.current);
    dragged.current = "";
    setDrag("");
    if (from && from.doc === s.doc && from.index !== s.index) move(from, s.index);
  };
  // the form for a new section, where it goes
  const addForm = (at, doc) =>
    mode === "add" && addAt === at && open === doc + "#-1" ? (
      <section className="kbs-card on">
        <SectionForm
          draft={draft}
          setDraft={setDraft}
          busy={busy}
          ok="Add the section"
          onSave={() => save({ doc, index: -1, stamp: "", at }, draft)}
          onCancel={close}
        />
      </section>
    ) : null;
  // a thin gap between cards: hovering it offers a new section there
  const gap = (doc, at, after) =>
    idle && !whole ? (
      <button
        type="button"
        className="kbs-gap"
        onClick={() => add(after, doc, at)}
        aria-label={after ? `Add a section after ${after.title}` : "Add a section at the top"}
      >
        <span>+ Add a section here</span>
      </button>
    ) : null;

  return (
    <div className="kbs">
      <div className="kbs-bar">
        <b
          className="kbs-count"
          title="Each section is one topic: what the AI finds when it searches. Changes rewrite the page's list and search."
        >
          {secs.length} section{secs.length === 1 ? "" : "s"}
        </b>
        {!parts && (
          <PageActions
            doc={secs[0].doc}
            busy={!idle}
            onEdit={editPage}
            onResection={startResection}
            onVersions={showVersions}
          />
        )}
        <span className="kbs-bar-end">
          <Menu
            label="More for this page"
            items={[
              [whole ? "Show as sections" : "Show the whole page", () => setWhole(!whole)],
              !whole && ["Add a section at the end", () => add(null), { disabled: !idle }],
              file && ["Open the file", () => openPreview(file)],
            ]}
          />
        </span>
      </div>

      {mode === "page" || mode === "resection" || mode === "versions" ? (
        <section className="kbs-card on kbs-page">
          {mode === "page" ? (
            <PageEditor
              kb={kb}
              doc={pageDoc}
              part={secs.find((x) => x.doc === pageDoc)?.part}
              proposal={proposal}
              onSaved={(list) => done(list, "Saved the page's sections.")}
              onCancel={close}
            />
          ) : mode === "versions" ? (
            <Versions
              kb={kb}
              doc={pageDoc}
              part={secs.find((x) => x.doc === pageDoc)?.part}
              onRestored={(list, when) => done(list, `Put back the version from ${when}.`)}
              onCancel={close}
            />
          ) : (
            <Resection
              kb={kb}
              doc={pageDoc}
              part={secs.find((x) => x.doc === pageDoc)?.part}
              current={secs.filter((x) => x.doc === pageDoc)}
              onUsed={(list) => done(list, "Saved the new sections.")}
              onEdit={(p) => (setProposal(p), setMode("page"))}
              onCancel={close}
            />
          )}
        </section>
      ) : whole ? (
        page
      ) : (
        <div className="kbs-layout">
          <nav className="kbs-toc" aria-label="On this page">
            {secs.map((s) => (
              <a
                key={keyOf(s)}
                href={"#kbs-" + s.anchor}
                title={s.summary || s.title}
                onClick={(e) => {
                  e.preventDefault();
                  document
                    .getElementById("kbs-" + keyOf(s))
                    ?.scrollIntoView({ block: "start", behavior: "smooth" });
                }}
              >
                <span className={"kbs-dot k-" + s.kind} aria-hidden="true" />
                {s.title}
              </a>
            ))}
          </nav>

          <div className="kbs-cards">
            {secs.map((s, i) => {
              const k = keyOf(s);
              const prev = secs[i - 1],
                next = secs[i + 1];
              const first = !prev || prev.doc !== s.doc;
              const partHead =
                s.part && s.part !== lastPart ? (
                  <div className="kbs-part-head">
                    <h3 className="kbs-part">{(lastPart = s.part)}</h3>
                    {parts && (
                      <PageActions
                        doc={s.doc}
                        busy={!idle}
                        onEdit={editPage}
                        onResection={startResection}
                        onVersions={showVersions}
                      />
                    )}
                  </div>
                ) : null;
              const here = open === k;
              return (
                <div key={k}>
                  {partHead}
                  {first && gap(s.doc, 0, null)}
                  {first && addForm(0, s.doc)}
                  <section
                    className={
                      "kbs-card" +
                      (here ? " on" : "") +
                      (drag === k ? " dragging" : "") +
                      (over === k ? " over" : "")
                    }
                    id={"kbs-" + k}
                    onDragOver={(e) => {
                      const from = secs.find((x) => keyOf(x) === dragged.current);
                      if (from && from.doc === s.doc && dragged.current !== k) {
                        e.preventDefault();
                        setOver(k);
                      }
                    }}
                    onDragLeave={() => over === k && setOver("")}
                    onDrop={drop(s)}
                  >
                    {here && mode === "edit" ? (
                      <SectionForm
                        draft={draft}
                        setDraft={setDraft}
                        busy={busy}
                        ok="Save"
                        onSave={() => save(s, draft)}
                        onCancel={close}
                      />
                    ) : (
                      <>
                        <SectionHead
                          s={s}
                          grip={
                            idle && secs.filter((x) => x.doc === s.doc).length > 1 ? (
                              <span
                                className="kbs-grip"
                                draggable
                                title="Drag to move"
                                aria-hidden="true"
                                onDragStart={(e) => {
                                  e.dataTransfer.effectAllowed = "move";
                                  e.dataTransfer.setData("text/plain", s.title);
                                  dragged.current = k;
                                  setDrag(k);
                                }}
                                onDragEnd={() => ((dragged.current = ""), setDrag(""), setOver(""))}
                              >
                                ⠿
                              </span>
                            ) : null
                          }
                        >
                          <button className="btn secondary btn-sm" onClick={() => edit(s)} disabled={!idle}>
                            Edit
                          </button>
                          <Menu
                            label={`More for ${s.title}`}
                            items={[
                              ["Redo with AI…", () => startRedo(s), { disabled: !idle }],
                              [
                                "Move up",
                                () => move(s, s.index - 1),
                                { disabled: !idle || prev?.doc !== s.doc },
                              ],
                              [
                                "Move down",
                                () => move(s, s.index + 1),
                                { disabled: !idle || next?.doc !== s.doc },
                              ],
                              ["Add a section below", () => add(s), { disabled: !idle }],
                              ["Remove…", () => remove(s), { danger: true, disabled: !idle }],
                            ]}
                          />
                        </SectionHead>
                        <div
                          className="rich md kbs-body"
                          dangerouslySetInnerHTML={{ __html: mdRender(s.body) }}
                        />
                      </>
                    )}
                  </section>
                  {gap(s.doc, s.index + 1, s)}
                  {addForm(s.index + 1, s.doc)}
                </div>
              );
            })}
            {addForm(-1, secs[secs.length - 1].doc)}
          </div>
        </div>
      )}

      {redoing && (
        <Redo
          s={redoing}
          note={note}
          setNote={setNote}
          busy={busy}
          redos={redos}
          at={redoAt}
          setAt={setRedoAt}
          more={more}
          setMore={setMore}
          onRun={() => runRedo(redoing)}
          onImprove={() => runRedo(redoing, true)}
          onUse={() => save(redoing, draftOf(redos[redoAt].section))}
          onEdit={() => (setMode("edit"), setDraft(draftOf(redos[redoAt].section)), setRedos([]))}
          onCancel={close}
        />
      )}
    </div>
  );
}

// SectionHead: a section's title, kind, summary and keywords, and its actions
function SectionHead({ s, grip, children }) {
  return (
    <header className="kbs-head">
      <div className="kbs-title">
        {grip}
        <h3>{s.title}</h3>
        {KINDS[s.kind] && (
          <span
            className={"kb-kind k-" + s.kind}
            title={s.guessed ? "Guessed from its words: edit it to say for sure" : undefined}
          >
            {kindLabel(s.kind, s.type)}
            {s.guessed ? " (guessed)" : ""}
          </span>
        )}
      </div>
      <div className="kbs-actions">{children}</div>
      {(s.summary || s.keywords?.length > 0) && (
        <p className="kbs-meta">
          {s.summary && <span>{s.summary}</span>}
          {s.keywords?.length > 0 && (
            <span className="kbs-kw">
              {s.keywords.map((w) => (
                <span key={w} className="badge">
                  {w}
                </span>
              ))}
            </span>
          )}
        </p>
      )}
    </header>
  );
}

// SectionForm: a section's fields and text, to save
function SectionForm({ draft, setDraft, busy, ok, onSave, onCancel }) {
  const set = (k) => (e) => setDraft({ ...draft, [k]: e.target.value });
  const types = TYPES[draft.kind] || [];
  return (
    <form
      className="kbs-form"
      onSubmit={(e) => (e.preventDefault(), onSave())}
      onKeyDown={(e) => e.key === "Escape" && !busy && onCancel()}
    >
      <label className="field kbs-f-title">
        <span>Title</span>
        <input
          value={draft.title}
          onChange={set("title")}
          required
          autoFocus
          placeholder="What a reader would search for"
        />
      </label>
      <div className="kbs-f-row">
        <label className="field">
          <span>Kind</span>
          <select
            value={draft.kind}
            onChange={(e) => {
              const kind = e.target.value;
              setDraft({
                ...draft,
                kind,
                type: TYPES[kind].includes(draft.type) ? draft.type : TYPES[kind][0],
              });
            }}
          >
            {Object.entries(KINDS).map(([k, l]) => (
              <option key={k} value={k}>
                {l}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Type</span>
          <select value={draft.type} onChange={set("type")}>
            {types.map((t) => (
              <option key={t} value={t}>
                {t.replace(/-/g, " ")}
              </option>
            ))}
          </select>
        </label>
      </div>
      <label className="field">
        <span>Summary</span>
        <input
          value={draft.summary}
          onChange={set("summary")}
          placeholder="One sentence: what this section answers"
        />
      </label>
      <label className="field">
        <span>Keywords</span>
        <input
          value={draft.keywords}
          onChange={set("keywords")}
          placeholder="Words and synonyms people search with, separated by commas"
        />
      </label>
      <label className="field">
        <span>Text</span>
        <textarea
          className="kbs-f-body"
          value={draft.body}
          onChange={set("body")}
          rows={Math.min(24, Math.max(8, draft.body.split("\n").length + 2))}
          spellCheck
        />
        <small className="muted">Markdown. Use ### headings for its parts.</small>
      </label>
      <div className="kbs-f-actions">
        <button type="submit" className="btn primary btn-sm" disabled={busy || !draft.title.trim()}>
          {busy ? <span className="spinner" /> : null} {ok}
        </button>
        <button type="button" className="btn secondary btn-sm" onClick={onCancel} disabled={busy}>
          Cancel
        </button>
      </div>
    </form>
  );
}

// Redo: a side panel, in steps: what should change, the AI's new version
// (‹ › through every version it wrote this time), then use it or not
function Redo({
  s,
  note,
  setNote,
  more,
  setMore,
  busy,
  redos,
  at,
  setAt,
  onRun,
  onImprove,
  onUse,
  onEdit,
  onCancel,
}) {
  const r = redos[at];
  const n = r?.section;
  useEffect(() => {
    const esc = (e) => e.key === "Escape" && !busy && onCancel();
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, [busy, onCancel]);
  return (
    <aside className="kbs-side" role="dialog" aria-label={`Redo “${s.title}” with AI`}>
      <header className="kbs-side-head">
        <h2>Redo with AI</h2>
        <span className="muted kbs-side-of">{s.title}</span>
        <button className="icon-btn" onClick={onCancel} disabled={busy} aria-label="Close" title="Close">
          ✕
        </button>
      </header>
      <ol className="kbs-steps">
        <li className={"kbs-step" + (r ? " done" : "")}>
          <b>What should change?</b>
          {r ? (
            <p className="muted kbs-side-note">
              {redos[0].note || "Nothing in particular: written again from the original."}
            </p>
          ) : (
            <>
              <textarea
                rows={3}
                value={note}
                autoFocus
                disabled={busy}
                aria-label="What should change"
                placeholder="Optional. For example: shorter; add the limits from the original; steps as a numbered list"
                onChange={(e) => setNote(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && (e.metaKey || e.ctrlKey) && onRun()}
              />
              {busy ? (
                <AiProgress phases={REDO_PHASES} />
              ) : (
                <div className="kbs-f-actions">
                  <button
                    className="btn primary btn-sm"
                    onClick={onRun}
                    title="The AI writes it again from the original document, keeping its facts. Nothing changes until you use it."
                  >
                    Write it again
                  </button>
                </div>
              )}
            </>
          )}
        </li>
        <li className={"kbs-step" + (r ? "" : " later")}>
          <div className="kbs-redo-head">
            <b>The AI's new version</b>
            {redos.length > 1 && (
              <span className="kbs-pager">
                <button
                  className="icon-btn"
                  aria-label="The version before"
                  title="The version before"
                  disabled={busy || at === 0}
                  onClick={() => setAt(at - 1)}
                >
                  ‹
                </button>
                <span className="muted">
                  {at + 1} of {redos.length}
                </span>
                <button
                  className="icon-btn"
                  aria-label="The version after"
                  title="The version after"
                  disabled={busy || at === redos.length - 1}
                  onClick={() => setAt(at + 1)}
                >
                  ›
                </button>
              </span>
            )}
            {r?.run && (
              <button
                className="link"
                onClick={() => openConversation(r.run)}
                title="The AI's work, in Ask AI"
              >
                Ask AI
              </button>
            )}
          </div>
          {r && (
            <>
              {at > 0 && r.note && <p className="muted kbs-side-note">You asked: {r.note}</p>}
              {r.lost?.length > 0 && (
                <div className="banner warn">
                  <b>The current version has these, the new one does not:</b>{" "}
                  {r.lost.map((m) => (
                    <code key={m} className="inline-code">
                      {m}
                    </code>
                  ))}
                  <span className="muted"> Check that dropping them is right, or edit before using it.</span>
                </div>
              )}
              <div className="kbs-new">
                <SectionHead s={n} />
                <div className="rich md kbs-body" dangerouslySetInnerHTML={{ __html: mdRender(n.body) }} />
              </div>
              <label className="field kbs-more">
                <span>Improve it (optional)</span>
                <textarea
                  rows={2}
                  value={more}
                  disabled={busy}
                  placeholder="For example: add an example; make the steps shorter"
                  onChange={(e) => setMore(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && more.trim()) onImprove();
                  }}
                />
              </label>
              {busy ? (
                <AiProgress phases={REDO_PHASES} />
              ) : (
                <div className="kbs-f-actions">
                  <button
                    className="btn secondary btn-sm"
                    onClick={onImprove}
                    disabled={!more.trim()}
                    title={
                      more.trim() ? "Change this version as you asked" : "Write what else should change first"
                    }
                  >
                    Improve it
                  </button>
                  <button
                    className="btn secondary btn-sm"
                    onClick={onRun}
                    title="Write it again from the original"
                  >
                    Start again
                  </button>
                </div>
              )}
            </>
          )}
        </li>
        <li className={"kbs-step" + (r ? "" : " later")}>
          <b>Use it</b>
          {r && !busy && (
            <div className="kbs-f-actions">
              <button className="btn primary btn-sm" onClick={onUse}>
                Use this version
              </button>
              <button className="btn secondary btn-sm" onClick={onEdit}>
                Edit it first
              </button>
              <button className="btn secondary btn-sm" onClick={onCancel}>
                Keep the current one
              </button>
            </div>
          )}
        </li>
      </ol>
    </aside>
  );
}

// PageActions: change the page as one text, cut it into sections again
// with the AI, or put back an earlier version
function PageActions({ doc, busy, onEdit, onResection, onVersions }) {
  return (
    <span className="kbs-page-actions">
      <button
        className="btn secondary btn-sm"
        onClick={() => onEdit(doc)}
        disabled={busy}
        title="The whole page as one text: its ## headings start the sections"
      >
        Edit page
      </button>
      <button
        className="btn secondary btn-sm"
        onClick={() => onResection(doc)}
        disabled={busy}
        title="The AI cuts the page into sections again; you see them before anything changes"
      >
        ✦ Redo sections
      </button>
      <button
        className="btn secondary btn-sm"
        onClick={() => onVersions(doc)}
        disabled={busy}
        title="The page as it was before each change, to put back"
      >
        History
      </button>
    </span>
  );
}

// why a version was kept, in words (core kbversions.go)
const VERSION_WHY = {
  edit: "Before you changed it",
  condense: "Before it was condensed again",
  remove: "Before it was removed",
  restore: "Before you put back an earlier version",
};
const whenOf = (at) => new Date(at).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });

// Versions: the page as it was before each change, to look at and put back
function Versions({ kb, doc, part, onRestored, onCancel }) {
  const [list, setList] = useState(null);
  const [err, setErr] = useState("");
  const [shown, setShown] = useState(null); // the version being looked at, with its text
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let live = true;
    backend
      .KBPageVersions(kb, doc)
      .then((x) => live && setList(x || []))
      .catch((e) => live && setErr(errMsg(e)));
    return () => {
      live = false;
    };
  }, [kb, doc]);
  const look = async (v) => {
    if (shown?.id === v.id) return setShown(null);
    try {
      setShown(await backend.KBPageVersionText(kb, doc, v.id));
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const restore = async (v) => {
    const when = whenOf(v.at);
    const ok = await confirmDialog(
      `The page goes back to how it was on ${when}. The page as it is now is kept too, so you can come back to it here.`,
      { title: "Put this version back?", ok: "Put it back" },
    );
    if (!ok) return;
    setBusy(true);
    try {
      onRestored(await backend.RestoreKBPage(kb, doc, v.id), when);
    } catch (e) {
      toast(errMsg(e), "error");
      setBusy(false);
    }
  };
  return (
    <div className="kbs-redo">
      <div className="kbs-redo-head">
        <b>Earlier versions{part ? ` of ${part}` : ""}</b>
        <span className="muted">The page is kept as it was before each change.</span>
      </div>
      {err ? (
        <div className="banner error">{err}</div>
      ) : !list ? (
        <p className="muted">
          <span className="spinner" /> Loading…
        </p>
      ) : !list.length ? (
        <p className="muted">
          No earlier versions yet. From now on, the page is kept each time you change it or condense it again.
        </p>
      ) : (
        <ul className="kbs-versions">
          {list.map((v) => (
            <li key={v.id} className={shown?.id === v.id ? "on" : ""}>
              <div className="kbs-version-row">
                <span>
                  <b>{whenOf(v.at)}</b>{" "}
                  <span className="muted">· {VERSION_WHY[v.why] || "Before a change"}</span>
                  <span className="muted kbs-version-secs">
                    {v.sections?.length || 0} section{v.sections?.length === 1 ? "" : "s"}
                    {v.sections?.length ? ": " + v.sections.join(", ") : ""}
                  </span>
                </span>
                <span className="kbs-version-actions">
                  <button className="btn secondary btn-sm" onClick={() => look(v)} disabled={busy}>
                    {shown?.id === v.id ? "Hide" : "Look at it"}
                  </button>
                  <button className="btn secondary btn-sm" onClick={() => restore(v)} disabled={busy}>
                    Put it back
                  </button>
                </span>
              </div>
              {shown?.id === v.id && (
                <div
                  className="rich md kbs-version-text"
                  dangerouslySetInnerHTML={{ __html: mdRender(shown.text) }}
                />
              )}
            </li>
          ))}
        </ul>
      )}
      <div className="kbs-f-actions">
        <button className="btn secondary btn-sm" onClick={onCancel} disabled={busy}>
          Close
        </button>
      </div>
    </div>
  );
}

// PageEditor: the page as one text, its ## headings the sections; or the
// AI's new sections (proposal), to change before saving them
function PageEditor({ kb, doc, part, proposal, onSaved, onCancel }) {
  const [p, setP] = useState(proposal ? { text: proposal.text, stamp: proposal.stamp } : null);
  const [text, setText] = useState(proposal?.text || "");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  useEffect(() => {
    if (proposal) return;
    let live = true;
    backend
      .KBPage(kb, doc)
      .then((x) => live && (setP(x), setText(x.text)))
      .catch((e) => live && setErr(errMsg(e)));
    return () => {
      live = false;
    };
  }, [kb, doc, proposal]);
  if (err) return <div className="banner error">{err}</div>;
  if (!p)
    return (
      <p className="muted">
        <span className="spinner" /> Loading the page…
      </p>
    );
  const count = (text.match(/^##\s/gm) || []).length;
  const save = async () => {
    setBusy(true);
    try {
      onSaved(await backend.SaveKBPage({ kb, doc, stamp: p.stamp, text, from: proposal?.from || "" }));
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };
  return (
    <form
      className="kbs-form"
      onSubmit={(e) => (e.preventDefault(), save())}
      onKeyDown={(e) => e.key === "Escape" && !busy && onCancel()}
    >
      <div className="kbs-redo-head">
        <b>{proposal ? "The AI's new sections" : "The whole page"}</b>
        {part && <span className="muted">{part}</span>}
        <span className="muted">Not saved yet.</span>
      </div>
      <p className="muted kbs-redo-note">
        Each <code className="inline-code">##</code> heading starts a section and{" "}
        <code className="inline-code">###</code> a part of it. Split, merge, move or rename sections here. A
        section keeps its kind and type by its title; a new or renamed one gets a guess, which you can correct
        on its card.
      </p>
      <label className="field">
        <span>
          Text <span className="muted">· {count === 1 ? "1 section" : count + " sections"}</span>
        </span>
        <textarea
          className="kbs-f-body kbs-page-text"
          value={text}
          onChange={(e) => setText(e.target.value)}
          rows={Math.min(30, Math.max(12, text.split("\n").length + 2))}
          spellCheck
          autoFocus
        />
      </label>
      <div className="kbs-f-actions">
        <button type="submit" className="btn primary btn-sm" disabled={busy || !count}>
          {busy ? <span className="spinner" /> : null} Save the page
        </button>
        <button type="button" className="btn secondary btn-sm" onClick={onCancel} disabled={busy}>
          Cancel
        </button>
        {!count && <span className="muted">Start each section with a ## heading.</span>}
      </div>
    </form>
  );
}

// Resection: how to organize the page, then the AI's new sections, to use,
// edit first, or leave
function Resection({ kb, doc, part, current, onUsed, onEdit, onCancel }) {
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [r, setR] = useState(null);
  const run = async () => {
    setBusy(true);
    setR(null);
    try {
      setR(await backend.ResectionKBPage(kb, doc, note));
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };
  const use = async () => {
    setBusy(true);
    try {
      onUsed(await backend.SaveKBPage({ kb, doc, stamp: r.stamp, text: r.text, from: r.from }));
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };
  if (!r)
    return (
      <div className="kbs-redo">
        <div className="kbs-redo-head">
          <b>Redo the sections with AI</b>
          {part && <span className="muted">{part}</span>}
        </div>
        <label className="field">
          <span>How should the page be organized? (optional)</span>
          <textarea
            rows={2}
            value={note}
            autoFocus
            disabled={busy}
            placeholder="For example: one section per product; rules first, then how-tos; split the long ones"
            onChange={(e) => setNote(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) run();
              if (e.key === "Escape" && !busy) onCancel();
            }}
          />
        </label>
        <p className="muted kbs-redo-note">
          The AI reorganizes the page's {current.length} sections, keeping its facts: it can split, merge,
          rename and reorder them. Your edits are its starting point. You see the new sections before anything
          changes.
        </p>
        {busy ? (
          <AiProgress phases={RESECTION_PHASES} />
        ) : (
          <div className="kbs-f-actions">
            <button className="btn primary btn-sm" onClick={run}>
              Redo the sections
            </button>
            <button className="btn secondary btn-sm" onClick={onCancel}>
              Cancel
            </button>
          </div>
        )}
      </div>
    );
  const before = current.map((s) => s.title);
  return (
    <div className="kbs-redo">
      <div className="kbs-redo-head">
        <b>The AI's new sections</b>
        <span className="muted">
          {before.length} → {r.sections.length} sections. Not saved yet.
        </span>
        {r.run && (
          <button className="link" onClick={() => openConversation(r.run)}>
            Open in Ask AI
          </button>
        )}
      </div>
      {r.lost?.length > 0 && (
        <div className="banner warn">
          <b>The page has these now, the new sections do not:</b>{" "}
          {r.lost.map((m) => (
            <code key={m} className="inline-code">
              {m}
            </code>
          ))}
          <span className="muted"> Check that dropping them is right, or edit before using it.</span>
        </div>
      )}
      <ol className="kbs-resect">
        {r.sections.map((n) => (
          <li key={n.index}>
            <details>
              <summary>
                <span className={"kbs-dot k-" + n.kind} aria-hidden="true" />
                <b>{n.title}</b>
                {KINDS[n.kind] && <span className={"kb-kind k-" + n.kind}>{kindLabel(n.kind, n.type)}</span>}
                {!before.includes(n.title) && <span className="badge">new</span>}
                {n.summary && <span className="muted kbs-resect-sum">{n.summary}</span>}
              </summary>
              <div className="rich md kbs-body" dangerouslySetInnerHTML={{ __html: mdRender(n.body) }} />
            </details>
          </li>
        ))}
      </ol>
      <div className="kbs-f-actions">
        <button className="btn primary btn-sm" onClick={use} disabled={busy}>
          {busy ? <span className="spinner" /> : null} Use the new sections
        </button>
        <button className="btn secondary btn-sm" onClick={() => onEdit(r)} disabled={busy}>
          Edit it first
        </button>
        <button className="btn secondary btn-sm" onClick={run} disabled={busy}>
          Try again
        </button>
        <button className="btn secondary btn-sm" onClick={onCancel} disabled={busy}>
          Keep the current ones
        </button>
      </div>
    </div>
  );
}
