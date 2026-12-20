// Diagrams and pictures in the Knowledge Builder's Sources step (core
// kbdiagram.go): a picture is added (picked, dropped or pasted), the AI
// reads it into words (what it shows, a Mermaid version) and asks what it
// could not tell; you answer, edit the words, or have it read again. The
// words are a source of the knowledge base, so they go through Gather,
// Shape and Structure as any document does.
//   DiagramsCard   the card: the pictures, each with its words and questions
import { useEffect, useRef, useState } from "react";
import { backend } from "../api/backend.js";
import { update, toast, errMsg } from "../store.js";
import { Spinner } from "../ui.jsx";
import { Badge } from "../ui/parts.jsx";
import { confirmDialog, askText } from "../Dialog.jsx";
import { MdView } from "../Diagrams.jsx";
import { ago } from "../lib/time.js";

const openConversation = (id) => import("./Playground.jsx").then((m) => m.openConversation(id));
// the knowledge base's sources change as pictures are read or taken out
const reloadList = () => import("./Knowledge.jsx").then((m) => m.loadKnowledge());

// the kinds the AI tells apart (kbbuild.DiagramKinds)
export const DIAGRAM_KINDS = [
  ["sequence", "Sequence diagram"],
  ["activity", "Activity diagram or flowchart"],
  ["process", "Business process"],
  ["architecture", "Architecture or components"],
  ["data", "Data model"],
  ["state", "State diagram"],
  ["org", "Organisation or roles"],
  ["screen", "Screen or form"],
  ["other", "Another picture"],
];
const kindName = (k) => DIAGRAM_KINDS.find(([x]) => x === k)?.[1] || "";
const TYPES = ["image/png", "image/jpeg", "image/gif", "image/webp"];
const MAX = 20 << 20;

const readDataURL = (blob) =>
  new Promise((res, rej) => {
    const r = new FileReader();
    r.onload = () => res(r.result);
    r.onerror = () => rej(r.error);
    r.readAsDataURL(blob);
  });

// the pictures shown, by project path, so a card opened again is instant
const shown = new Map();
function Picture({ d }) {
  const [src, setSrc] = useState(() => shown.get(d.image) || "");
  const [gone, setGone] = useState(false);
  useEffect(() => {
    if (shown.has(d.image)) return setSrc(shown.get(d.image));
    let live = true;
    backend
      .PreviewFile(d.image)
      .then((p) => {
        if (!p?.data) throw new Error("no picture");
        const url = `data:${p.mime || "image/png"};base64,${p.data}`;
        shown.set(d.image, url);
        if (live) setSrc(url);
      })
      .catch(() => live && setGone(true));
    return () => {
      live = false;
    };
  }, [d.image]);
  if (gone) return <div className="kbdg-pic kbdg-gone">The picture could not be shown</div>;
  if (!src)
    return (
      <div className="kbdg-pic">
        <Spinner />
      </div>
    );
  return (
    <a className="kbdg-pic" href={src} target="_blank" rel="noreferrer" title="Open the picture full size">
      <img src={src} alt={d.title} />
    </a>
  );
}

export function DiagramsCard({ kb, b }) {
  const ds = b.st.workspace.diagrams || [];
  const [busy, setBusy] = useState({}); // diagram id → what runs ("read", "save"…); "" adding
  const [over, setOver] = useState(false);
  const pick = useRef(null);
  const run = async (key, what, fn) => {
    setBusy((x) => ({ ...x, [key]: what }));
    try {
      const r = await fn();
      if (r?.workspace) {
        b.st = r;
        update();
        if (what !== "add") reloadList();
      }
      return r;
    } catch (e) {
      toast(errMsg(e), "error");
    } finally {
      setBusy((x) => {
        const y = { ...x };
        delete y[key];
        return y;
      });
    }
  };
  // add each picture, then have the AI read it at once
  const add = async (files) => {
    for (const f of files) {
      if (!TYPES.includes(f.type)) {
        toast(`${f.name || "That file"} is not a PNG, JPEG, GIF or WebP picture.`, "error");
        continue;
      }
      if (f.size > MAX) {
        toast(`${f.name} is over 20 MB.`, "error");
        continue;
      }
      const before = new Set(ds.map((d) => d.id));
      const r = await run("", "add", async () =>
        backend.AddKnowledgeDiagram(kb.id, f.name || "", await readDataURL(f)),
      );
      const d = r?.workspace?.diagrams?.find((x) => !before.has(x.id));
      if (d) await run(d.id, "read", () => backend.AnalyzeKnowledgeDiagram(kb.id, d.id, ""));
    }
  };
  const fromEvent = (items) =>
    [...(items || [])].map((x) => (x.getAsFile ? x.getAsFile() : x)).filter(Boolean);
  return (
    <section
      className={"kbv-set kbb-wide kbdg" + (over ? " kbdg-over" : "")}
      aria-label="Diagrams and pictures"
      onDragOver={(e) => {
        if ([...(e.dataTransfer?.items || [])].some((x) => x.kind === "file"))
          e.preventDefault(), setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => {
        e.preventDefault();
        setOver(false);
        add(fromEvent(e.dataTransfer.files));
      }}
      onPaste={(e) => {
        const fs = fromEvent(e.clipboardData?.items).filter((f) => f.type.startsWith("image/"));
        if (fs.length) e.preventDefault(), add(fs);
      }}
    >
      <h3>Diagrams and pictures</h3>
      <p className="muted">
        Sequence and activity diagrams, business processes, architecture drawings, a photo of a whiteboard.
        The AI reads each into words: what it shows step by step, and a Mermaid version where one fits. It
        lists what it could not tell from the picture; your answers and edits go into the knowledge base with
        it.
      </p>
      <div className="kbv-set-acts">
        <button
          className="btn secondary btn-sm"
          disabled={busy[""] === "add"}
          onClick={() => pick.current?.click()}
        >
          {busy[""] === "add" ? <Spinner /> : null} Add a picture…
        </button>
        <span className="muted">or drop or paste one here · PNG, JPEG, GIF or WebP</span>
        <input
          ref={pick}
          type="file"
          accept={TYPES.join(",")}
          multiple
          hidden
          onChange={(e) => {
            add([...e.target.files]);
            e.target.value = "";
          }}
        />
      </div>
      {ds.length > 0 && (
        <ul className="kbdg-list">
          {ds.map((d) => (
            <Diagram
              key={d.id}
              kb={kb}
              d={d}
              busy={busy[d.id] || ""}
              run={(what, fn) => run(d.id, what, fn)}
            />
          ))}
        </ul>
      )}
    </section>
  );
}

function Diagram({ kb, d, busy, run }) {
  const [edit, setEdit] = useState(null); // { title, kind, text } while editing
  const [answers, setAnswers] = useState(() => (d.questions || []).map((q) => q.a || ""));
  const qs = d.questions || [];
  useEffect(() => setAnswers((d.questions || []).map((q) => q.a || "")), [d.questions]);
  const open = qs.filter((q) => !q.a).length;
  const changed = qs.some((q, i) => (answers[i] || "") !== (q.a || ""));
  const save = (e) =>
    run("save", () =>
      backend.SaveKnowledgeDiagram(kb.id, d.id, {
        title: e.title,
        kind: e.kind,
        text: e.text,
        questions: qs.map((q, i) => ({ q: q.q, a: answers[i] || "" })),
      }),
    );
  const mine = { title: d.title, kind: d.kind || "", text: d.text || "" };
  return (
    <li className="kbdg-item">
      <Picture d={d} />
      <div className="kbdg-body">
        <h4 className="kbv-sec-head">
          {d.title} {d.kind && <Badge tone="info">{kindName(d.kind)}</Badge>}
          {open > 0 && <Badge tone="warn">{open} to answer</Badge>}
        </h4>
        <p className="muted">
          {busy === "read"
            ? "The AI is reading it…"
            : !d.text
              ? "Not read yet: the knowledge base does not read it until it is."
              : `${d.by === "you" ? "Edited by you" : "Read with AI"} · ${ago(d.at)}`}
          {d.run && busy !== "read" && (
            <>
              {" · "}
              <button className="link" onClick={() => openConversation(d.run)}>
                The AI's reading, in Ask AI
              </button>
            </>
          )}
        </p>
        {!edit && (
          <div className="kbv-set-acts">
            <button
              className={"btn btn-sm " + (d.text ? "secondary" : "primary")}
              disabled={!!busy}
              onClick={async () => {
                let note = "";
                if (d.text) {
                  note = await askText("Read it again with AI", {
                    label: "Anything it should know? Your answers below go with it.",
                    placeholder: "For example: the lanes are teams; PSP is the payment service provider",
                    ok: "Read it again",
                  });
                  if (note === null) return;
                }
                if (changed) await save(mine);
                run("read", () => backend.AnalyzeKnowledgeDiagram(kb.id, d.id, note));
              }}
            >
              {busy === "read" ? <Spinner /> : null} {d.text ? "Read again…" : "Read with AI"}
            </button>
            <button className="btn secondary btn-sm" disabled={!!busy} onClick={() => setEdit(mine)}>
              {d.text ? "Edit" : "Describe it yourself"}
            </button>
            <button
              className="btn secondary btn-sm danger"
              disabled={!!busy}
              onClick={async () => {
                if (
                  await confirmDialog(`Take out "${d.title}"? The picture and its words are removed.`, {
                    ok: "Take it out",
                    danger: true,
                  })
                )
                  run("remove", () => backend.RemoveKnowledgeDiagram(kb.id, d.id));
              }}
            >
              Take out
            </button>
          </div>
        )}

        {qs.length > 0 && !edit && (
          <fieldset className="kbdg-qs" disabled={!!busy}>
            <legend>What the AI could not tell</legend>
            {qs.map((q, i) => (
              <label key={i}>
                <span>{q.q}</span>
                <input
                  value={answers[i] || ""}
                  placeholder="Your answer (leave it empty if you do not know)"
                  onChange={(e) => setAnswers((a) => Object.assign([...a], { [i]: e.target.value }))}
                />
              </label>
            ))}
            {changed && (
              <div className="kbv-set-acts">
                <button className="btn primary btn-sm" onClick={() => save(mine)}>
                  {busy === "save" ? <Spinner /> : null} Save the answers
                </button>
                <span className="muted">They go into the knowledge base under Clarified.</span>
              </div>
            )}
          </fieldset>
        )}

        {edit ? (
          <div className="kbb-form kbdg-form">
            <label>
              Title
              <input value={edit.title} onChange={(e) => setEdit({ ...edit, title: e.target.value })} />
            </label>
            <label>
              Kind
              <select value={edit.kind} onChange={(e) => setEdit({ ...edit, kind: e.target.value })}>
                <option value="">Not said</option>
                {DIAGRAM_KINDS.map(([k, l]) => (
                  <option key={k} value={k}>
                    {l}
                  </option>
                ))}
              </select>
            </label>
            <label>
              What it shows (Markdown; a Mermaid block is drawn)
              <textarea
                className="kbb-md"
                rows={Math.min(28, Math.max(10, edit.text.split("\n").length + 1))}
                value={edit.text}
                onChange={(e) => setEdit({ ...edit, text: e.target.value })}
              />
            </label>
            <div className="kbv-set-acts">
              <button
                className="btn primary btn-sm"
                disabled={!!busy || !edit.text.trim()}
                onClick={async () => (await save(edit)) && setEdit(null)}
              >
                {busy === "save" ? <Spinner /> : null} Save
              </button>
              <button className="btn secondary btn-sm" onClick={() => setEdit(null)}>
                Cancel
              </button>
            </div>
          </div>
        ) : (
          d.text && (
            <details className="kconf-what" open={!qs.length}>
              <summary>What it shows</summary>
              <MdView text={d.text} className="kbdg-text" />
            </details>
          )
        )}

        {(d.versions || []).length > 0 && !edit && (
          <details className="kconf-what">
            <summary>Earlier versions · {d.versions.length}</summary>
            <ul className="kbb-versions">
              {[...d.versions].reverse().map((v, j) => {
                const i = d.versions.length - 1 - j;
                return (
                  <li key={i}>
                    <span className="muted">
                      {v.by === "you" ? "Edited by you" : "Read with AI"} · {ago(v.at)}
                    </span>
                    <pre className="kbb-text kbb-md">{v.text}</pre>
                    <button
                      className="btn secondary btn-sm"
                      disabled={!!busy}
                      onClick={() => run("save", () => backend.RestoreKnowledgeDiagram(kb.id, d.id, i))}
                    >
                      Use this version
                    </button>
                  </li>
                );
              })}
            </ul>
          </details>
        )}
      </div>
    </li>
  );
}
