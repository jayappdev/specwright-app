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
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { toast, errMsg } from "../store.js";
import { confirmDialog } from "../Dialog.jsx";
import { mdRender } from "../lib/markdown.js";
import { AiProgress } from "../AiProgress.jsx";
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

// KBSections: kb is the knowledge base's id, name the document's;
// onChanged reloads the page around it (its size, what it may lack)
export function KBSections({ kb, name, markdown, onChanged }) {
  const [secs, setSecs] = useState(null);
  const [err, setErr] = useState("");
  const [open, setOpen] = useState(""); // "<doc>#<index>": the card being edited or redone
  const [mode, setMode] = useState(""); // edit | redo | add
  const [draft, setDraft] = useState(draftOf());
  const [note, setNote] = useState("");
  const [more, setMore] = useState(""); // what else the AI's new version should change
  const [busy, setBusy] = useState(false);
  const [redo, setRedo] = useState(null); // the AI's new version
  const [whole, setWhole] = useState(false); // the page as it is, not as cards
  const [addAt, setAddAt] = useState(-1); // where "add" puts the new section (-1: the end)
  const [pageDoc, setPageDoc] = useState(""); // the page being cut into sections again
  const [proposal, setProposal] = useState(null); // the AI's new sections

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
    setOpen(""), setMode(""), setRedo(null), setNote(""), setPageDoc(""), setProposal(null), setAddAt(-1)
  );
  const done = (list, msg) => {
    setSecs(list || []);
    close();
    toast(msg);
    onChanged?.();
  };

  const edit = (s) => (setOpen(keyOf(s)), setMode("edit"), setDraft(draftOf(s)), setRedo(null));
  const startRedo = (s) => (setOpen(keyOf(s)), setMode("redo"), setNote(""), setMore(""), setRedo(null));
  // add: a new section after s (none: at the end of the last page)
  const add = (s) => {
    const near = s || secs[secs.length - 1];
    setOpen((near?.doc || "") + "#-1");
    setAddAt(s ? s.index + 1 : -1);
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
  // improve, it changes its new version as your next note asks, so you
  // can improve it step by step before using it
  const runRedo = async (s, improve) => {
    setBusy(true);
    if (!improve) setRedo(null);
    try {
      const r = await backend.RedoKBSection(
        kb,
        s.doc,
        s.index,
        s.stamp,
        improve ? more : note,
        improve ? redo?.draft || "" : "",
      );
      setRedo(r);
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
  return (
    <div className="kbs">
      <div className="kbs-bar">
        <b>
          {secs.length} section{secs.length === 1 ? "" : "s"}
        </b>
        <span className="muted">
          Edit, move, remove or write again any section; the page's list and search follow.
        </span>
        <span className="kbs-bar-end">
          <button className="btn secondary btn-sm" onClick={() => setWhole(!whole)} aria-pressed={whole}>
            {whole ? "Show as sections" : "Show the whole page"}
          </button>
          {!whole && (
            <button className="btn secondary btn-sm" onClick={() => add()} disabled={busy || !!mode}>
              + Add a section
            </button>
          )}
        </span>
      </div>
      {!whole && !parts && (
        <PageActions
          doc={secs[0].doc}
          busy={busy || !!mode}
          onEdit={editPage}
          onResection={startResection}
          onVersions={showVersions}
        />
      )}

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
        <>
          <nav className="kbs-toc" aria-label="On this page">
            {secs.map((s) => (
              <a
                key={keyOf(s)}
                href={"#kbs-" + s.anchor}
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

          {secs.map((s, i) => {
            const k = keyOf(s);
            const partHead =
              s.part && s.part !== lastPart ? (
                <div className="kbs-part-head">
                  <h3 className="kbs-part">{(lastPart = s.part)}</h3>
                  {parts && (
                    <PageActions
                      doc={s.doc}
                      busy={busy || !!mode}
                      onEdit={editPage}
                      onResection={startResection}
                      onVersions={showVersions}
                    />
                  )}
                </div>
              ) : null;
            const here = open === k;
            const prev = secs[i - 1],
              next = secs[i + 1];
            const adding = mode === "add" && open === s.doc + "#-1" && addAt === s.index + 1;
            return (
              <div key={k}>
                {partHead}
                <section className={"kbs-card" + (here ? " on" : "")} id={"kbs-" + k}>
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
                      <SectionHead s={s}>
                        <button className="btn secondary btn-sm" onClick={() => edit(s)} disabled={busy}>
                          Edit
                        </button>
                        <button className="btn secondary btn-sm" onClick={() => startRedo(s)} disabled={busy}>
                          Redo with AI
                        </button>
                        <button
                          className="icon-btn"
                          title="Move up"
                          aria-label={`Move ${s.title} up`}
                          disabled={busy || !!mode || prev?.doc !== s.doc}
                          onClick={() => move(s, s.index - 1)}
                        >
                          ↑
                        </button>
                        <button
                          className="icon-btn"
                          title="Move down"
                          aria-label={`Move ${s.title} down`}
                          disabled={busy || !!mode || next?.doc !== s.doc}
                          onClick={() => move(s, s.index + 1)}
                        >
                          ↓
                        </button>
                        <button
                          className="btn secondary btn-sm"
                          onClick={() => add(s)}
                          disabled={busy || !!mode}
                          aria-label={`Add a section below ${s.title}`}
                        >
                          + Below
                        </button>
                        <button
                          className="btn secondary btn-sm danger-text"
                          onClick={() => remove(s)}
                          disabled={busy}
                          aria-label={`Remove ${s.title}`}
                        >
                          Remove
                        </button>
                      </SectionHead>
                      <div
                        className="rich md kbs-body"
                        dangerouslySetInnerHTML={{ __html: mdRender(s.body) }}
                      />
                    </>
                  )}
                  {here && mode === "redo" && (
                    <Redo
                      s={s}
                      note={note}
                      setNote={setNote}
                      busy={busy}
                      redo={redo}
                      more={more}
                      setMore={setMore}
                      onRun={() => runRedo(s)}
                      onImprove={() => runRedo(s, true)}
                      onUse={() => save(s, draftOf(redo.section))}
                      onEdit={() => (setMode("edit"), setDraft(draftOf(redo.section)), setRedo(null))}
                      onCancel={close}
                    />
                  )}
                </section>
                {adding && (
                  <section className="kbs-card on">
                    <SectionForm
                      draft={draft}
                      setDraft={setDraft}
                      busy={busy}
                      ok="Add the section"
                      onSave={() => save({ doc: s.doc, index: -1, stamp: "", at: addAt }, draft)}
                      onCancel={close}
                    />
                  </section>
                )}
              </div>
            );
          })}

          {mode === "add" && addAt === -1 && (
            <section className="kbs-card on">
              <SectionForm
                draft={draft}
                setDraft={setDraft}
                busy={busy}
                ok="Add the section"
                onSave={() => save({ doc: secs[secs.length - 1].doc, index: -1, stamp: "" }, draft)}
                onCancel={close}
              />
            </section>
          )}
        </>
      )}
    </div>
  );
}

// SectionHead: a section's title, kind, summary and keywords, and its actions
function SectionHead({ s, children }) {
  return (
    <header className="kbs-head">
      <div className="kbs-title">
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

// Redo: what to change, then the AI's new version, to use or not
function Redo({ s, note, setNote, more, setMore, busy, redo, onRun, onImprove, onUse, onEdit, onCancel }) {
  if (!redo)
    return (
      <div className="kbs-redo">
        <label className="field">
          <span>What should change? (optional)</span>
          <textarea
            rows={2}
            value={note}
            autoFocus
            disabled={busy}
            placeholder="For example: shorter; add the limits from the original; steps as a numbered list"
            onChange={(e) => setNote(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) onRun();
              if (e.key === "Escape" && !busy) onCancel();
            }}
          />
        </label>
        <p className="muted kbs-redo-note">
          The AI writes “{s.title}” again from the original document, keeping its facts. You see it before
          anything changes.
        </p>
        {busy ? (
          <AiProgress phases={REDO_PHASES} />
        ) : (
          <div className="kbs-f-actions">
            <button className="btn primary btn-sm" onClick={onRun}>
              Write it again
            </button>
            <button className="btn secondary btn-sm" onClick={onCancel}>
              Cancel
            </button>
          </div>
        )}
      </div>
    );
  const n = redo.section;
  return (
    <div className="kbs-redo">
      <div className="kbs-redo-head">
        <b>The AI's new version</b>
        <span className="muted">Not saved yet.</span>
        {redo.run && (
          <button className="link" onClick={() => openConversation(redo.run)}>
            Open in Ask AI
          </button>
        )}
      </div>
      {redo.lost?.length > 0 && (
        <div className="banner warn">
          <b>The current version has these, the new one does not:</b>{" "}
          {redo.lost.map((m) => (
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
        <span>Anything else to improve? (optional)</span>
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
          <button className="btn primary btn-sm" onClick={onUse}>
            Use the new version
          </button>
          <button
            className="btn secondary btn-sm"
            onClick={onImprove}
            disabled={!more.trim()}
            title={
              more.trim() ? "Change this new version as you asked" : "Write what else should change first"
            }
          >
            Improve it
          </button>
          <button className="btn secondary btn-sm" onClick={onEdit}>
            Edit it first
          </button>
          <button className="btn secondary btn-sm" onClick={onRun} title="Write it again from the original">
            Start again
          </button>
          <button className="btn secondary btn-sm" onClick={onCancel}>
            Keep the current one
          </button>
        </div>
      )}
    </div>
  );
}

// PageActions: cut a page into sections again, by hand or with the AI
function PageActions({ doc, busy, onEdit, onResection, onVersions }) {
  return (
    <div className="kbs-page-actions">
      <button className="btn secondary btn-sm" onClick={() => onEdit(doc)} disabled={busy}>
        Edit the whole page
      </button>
      <button className="btn secondary btn-sm" onClick={() => onResection(doc)} disabled={busy}>
        Redo the sections with AI
      </button>
      <button className="btn secondary btn-sm" onClick={() => onVersions(doc)} disabled={busy}>
        Earlier versions
      </button>
    </div>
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
