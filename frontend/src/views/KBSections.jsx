// KBSections: a condensed copy section by section (Knowledge › View ›
// Condensed copy; core kbsections.go). Each section is a card: its title,
// kind and type, summary and keywords, and its text. You edit one (its
// classification as fields, its text as Markdown), remove one, add one,
// or have the AI write one again from the original, with a note on what
// to change: its new version is shown next to the old, and saved only
// when you use it. Every change rewrites the page's "On this page" list,
// the knowledge base's contents and its search, on the backend.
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
  const [busy, setBusy] = useState(false);
  const [redo, setRedo] = useState(null); // the AI's new version
  const [whole, setWhole] = useState(false); // the page as it is, not as cards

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
  const close = () => (setOpen(""), setMode(""), setRedo(null), setNote(""));
  const done = (list, msg) => {
    setSecs(list || []);
    close();
    toast(msg);
    onChanged?.();
  };

  const edit = (s) => (setOpen(keyOf(s)), setMode("edit"), setDraft(draftOf(s)), setRedo(null));
  const startRedo = (s) => (setOpen(keyOf(s)), setMode("redo"), setNote(""), setRedo(null));
  const add = () => {
    const last = secs[secs.length - 1];
    setOpen((last?.doc || "") + "#-1");
    setMode("add");
    setDraft(draftOf({ kind: last?.kind, type: last?.type }));
  };

  const save = async (s, d) => {
    setBusy(true);
    try {
      const list = await backend.SaveKBSection({
        kb,
        doc: s.doc,
        index: s.index,
        stamp: s.stamp || "",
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

  const runRedo = async (s) => {
    setBusy(true);
    setRedo(null);
    try {
      setRedo(await backend.RedoKBSection(kb, s.doc, s.index, s.stamp, note));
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
  return (
    <div className="kbs">
      <div className="kbs-bar">
        <b>
          {secs.length} section{secs.length === 1 ? "" : "s"}
        </b>
        <span className="muted">
          Edit, remove or write again any section; the page's list and search follow.
        </span>
        <span className="kbs-bar-end">
          <button className="btn secondary btn-sm" onClick={() => setWhole(!whole)} aria-pressed={whole}>
            {whole ? "Show as sections" : "Show the whole page"}
          </button>
          {!whole && (
            <button className="btn secondary btn-sm" onClick={add} disabled={busy || !!mode}>
              + Add a section
            </button>
          )}
        </span>
      </div>

      {whole ? (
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

          {secs.map((s) => {
            const k = keyOf(s);
            const partHead =
              s.part && s.part !== lastPart ? <h3 className="kbs-part">{(lastPart = s.part)}</h3> : null;
            const here = open === k;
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
                      onRun={() => runRedo(s)}
                      onUse={() => save(s, draftOf(redo.section))}
                      onEdit={() => (setMode("edit"), setDraft(draftOf(redo.section)), setRedo(null))}
                      onCancel={close}
                    />
                  )}
                </section>
              </div>
            );
          })}

          {mode === "add" && (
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
function Redo({ s, note, setNote, busy, redo, onRun, onUse, onEdit, onCancel }) {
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
      <div className="kbs-f-actions">
        <button className="btn primary btn-sm" onClick={onUse} disabled={busy}>
          {busy ? <span className="spinner" /> : null} Use the new version
        </button>
        <button className="btn secondary btn-sm" onClick={onEdit} disabled={busy}>
          Edit it first
        </button>
        <button className="btn secondary btn-sm" onClick={onRun} disabled={busy}>
          Try again
        </button>
        <button className="btn secondary btn-sm" onClick={onCancel} disabled={busy}>
          Keep the current one
        </button>
      </div>
    </div>
  );
}
