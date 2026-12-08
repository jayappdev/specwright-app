// Library › Personas: who does each Spec workflow step's work (internal/
// harness persona.go). A persona is a Markdown file with a few settings;
// the built-ins ship with the app, and a project's own file of the same id
// replaces one. Which steps a persona leads is the harness's, shown here,
// not set in the file. Every change needs a higher version, so the record
// tells which wording a step ran with.
import { useEffect, useState } from "react";
import { backend } from "../backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { Editor as KBEditor } from "./Knowledge.jsx";

const ps = () => (S.personas ||= { list: null, sel: "", draft: null, kbs: [], error: "", newFor: "" });

async function load() {
  const p = ps();
  try {
    const [list, kbs] = await Promise.all([backend.Personas(), backend.KnowledgeBases?.() ?? []]);
    p.list = list || [];
    p.kbs = kbs || [];
    p.error = "";
    if (!p.sel || !p.list.some((x) => x.id === p.sel)) p.sel = p.list[0]?.id || "";
  } catch (e) {
    p.error = errMsg(e);
  }
  update();
}

const stepName = (id) => S.wf?.steps?.find((s) => s.id === id)?.title || id;

export function Personas() {
  useEffect(() => {
    if (S.ws) load();
  }, [S.ws?.root]);
  const [busy, setBusy] = useState(false);
  if (!S.ws) return <NeedWorkspace what="personas" />;
  const p = ps();
  if (!p.list) return <p className="muted pad">{p.error || "Loading…"}</p>;
  const cur = p.list.find((x) => x.id === p.sel);
  const text = p.draft ?? cur?.text ?? "";
  const dirty = p.draft != null && p.draft !== cur?.text;
  const save = async () => {
    setBusy(true);
    try {
      p.list = await backend.SavePersona(text);
      p.draft = null;
      toast(`${cur?.name || "Persona"} saved in .codegen/personas/.`);
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
    update();
  };
  const reset = async () => {
    if (
      !(await confirmDialog(`The project's own ${cur.name} is removed; steps use the built-in one again.`, {
        title: "Go back to the built-in persona?",
        ok: "Use the built-in",
        danger: true,
      }))
    )
      return;
    try {
      p.list = await backend.ResetPersona(cur.id);
      p.draft = null;
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <section className="view kn-view pe-view">
      <div className="pe">
        <nav className="pe-list" aria-label="Personas">
          <h1>Personas</h1>
          <p className="muted">
            Who does each Spec workflow step's work. Approvals, the record and OBSOLETE items are the
            workflow's own rules: a persona cannot change them.
          </p>
          {p.list.map((x) => (
            <button
              key={x.id}
              className={"pe-item" + (x.id === p.sel ? " active" : "")}
              onClick={async () => {
                if (
                  dirty &&
                  !(await confirmDialog("Your changes to this persona are not saved.", {
                    title: "Leave without saving?",
                    ok: "Leave",
                    danger: true,
                  }))
                )
                  return;
                p.sel = x.id;
                p.draft = null;
                update();
              }}
            >
              <b>{x.name}</b>
              <span className="muted">
                v{x.version} · {x.source}
                {x.leads.length
                  ? ` · leads ${x.leads.map(stepName).join(", ")}`
                  : x.supports.length
                    ? ` · reviews ${x.supports.map(stepName).join(", ")}`
                    : ""}
              </span>
            </button>
          ))}
          {p.error && (
            <p className="req-f req-f-error">
              <Icon.warn /> {p.error}
            </p>
          )}
        </nav>
        {cur && (
          <div className="pe-edit">
            <div className="pe-head">
              <div>
                <h2>
                  {cur.name} <span className="badge">v{cur.version}</span>{" "}
                  <span className="badge">{cur.source}</span>
                </h2>
                <p className="muted">
                  {cur.leads.length ? `Leads ${cur.leads.map(stepName).join(", ")}` : "Leads no step"}
                  {cur.supports.length ? ` · reviews ${cur.supports.map(stepName).join(", ")}` : ""}
                  {cur.standards?.length ? ` · enforces ${cur.standards.join(", ")}` : ""}
                </p>
              </div>
              <div className="hn-acts">
                {cur.source === "project" && cur.builtin && (
                  <button className="btn secondary" onClick={reset}>
                    Use the built-in
                  </button>
                )}
                <button
                  className="btn secondary"
                  disabled={!dirty}
                  onClick={() => ((p.draft = null), update())}
                >
                  Discard
                </button>
                <button className="btn primary" disabled={!dirty || busy} onClick={save}>
                  Save
                </button>
              </div>
            </div>
            <PersonaKnowledge cur={cur} dirty={dirty} />
            <textarea
              className="pe-text"
              aria-label={`${cur.name} persona`}
              spellCheck
              value={text}
              onChange={(e) => ((p.draft = e.target.value), update())}
            />
            <div className="pe-help muted">
              <p>
                <b>Settings</b> between the <code>---</code> lines: <code>id</code>, <code>name</code>,{" "}
                <code>version</code> (raise it with every change), <code>knowledge: [ids]</code> (searched as
                context) and <code>standards: [ids]</code> (enterprise standards: always searched in
                Constitution and Plan, and Plan cannot be approved without its Standards compliance table).
              </p>
            </div>
          </div>
        )}
      </div>
    </section>
  );
}

const docs = (n) => `${n} document${n === 1 ? "" : "s"}`;

// the two settings that name knowledge bases, as the panel shows them
const KEYS = [
  {
    key: "standards",
    label: "Enterprise standards",
    help: "Always searched in Constitution and Plan, and enforced: Plan needs its Standards compliance table, and a departure needs a waiver.",
  },
  {
    key: "knowledge",
    label: "Knowledge",
    help: "Searched as context in every step this persona leads or reviews.",
  },
];

// PersonaKnowledge: which knowledge bases a persona uses, set with a
// click (each change raises its version), and a new one made here and
// added at once: how an architect brings their own documents to the spec.
function PersonaKnowledge({ cur, dirty }) {
  const p = ps();
  const [busy, setBusy] = useState(false);
  const k = S.kn;
  if (p.newFor && !k?.edit) p.newFor = ""; // the editor was cancelled
  const making = p.newFor && k?.edit && !k.edit.id;
  const set = async (key, ids) => {
    setBusy(true);
    try {
      p.list = await backend.SetPersonaKnowledge(cur.id, key, ids);
      const now = p.list.find((x) => x.id === cur.id);
      toast(
        `${cur.name} is now v${now?.version}: its steps use ${ids.length ? ids.join(", ") : "no " + key}.`,
      );
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
    update();
  };
  const startNew = (key) => {
    p.newFor = key;
    S.kn = { ...(S.kn || { list: null, busy: "", q: "" }), edit: { name: "", desc: "", sources: [] } };
    update();
  };
  const lock = dirty ? "Save or discard your edits to the text first" : "";
  return (
    <div className="pe-kb" aria-label={`${cur.name}'s knowledge bases`} role="group">
      {KEYS.filter(
        // standards only apply where they are enforced (or to take one away)
        ({ key }) =>
          key !== "standards" ||
          cur.standards?.length ||
          cur.leads.some((x) => x === "constitution" || x === "plan"),
      ).map(({ key, label, help }) => (
        <div key={key} className="pe-kb-group">
          <div className="pe-kb-head">
            <b>{label}</b>
            <span className="muted">{help}</span>
          </div>
          <div className="pe-kb-list">
            {p.kbs.map((kb) => {
              const on = (cur[key] || []).includes(kb.id);
              return (
                <label key={kb.id} className={"pe-kb-item" + (on ? " on" : "")} title={kb.desc || kb.name}>
                  <input
                    type="checkbox"
                    checked={on}
                    disabled={busy || !!lock}
                    title={lock}
                    onChange={() =>
                      set(key, on ? cur[key].filter((x) => x !== kb.id) : [...(cur[key] || []), kb.id])
                    }
                  />
                  <span>{kb.name}</span>
                  <span className="muted">
                    {kb.indexed ? docs(kb.stats?.documents ?? 0) : "not indexed: finds nothing yet"}
                  </span>
                </label>
              );
            })}
            {(cur[key] || [])
              .filter((id) => !p.kbs.some((kb) => kb.id === id))
              .map((id) => (
                <span key={id} className="pe-kb-item req-f-error">
                  <Icon.warn /> {id}: no such knowledge base
                  <button
                    className="btn secondary btn-sm"
                    disabled={busy || !!lock}
                    onClick={() =>
                      set(
                        key,
                        cur[key].filter((x) => x !== id),
                      )
                    }
                  >
                    Remove
                  </button>
                </span>
              ))}
            <button
              className="btn secondary btn-sm"
              disabled={busy || !!lock || !!making}
              title={
                lock || `A new knowledge base, added to ${cur.name}'s ${label.toLowerCase()} when it is saved`
              }
              onClick={() => startNew(key)}
            >
              <Icon.plus /> New knowledge base…
            </button>
          </div>
          {making && p.newFor === key && (
            <KBEditor
              onSaved={async (kb) => {
                p.newFor = "";
                p.kbs = (await backend.KnowledgeBases()) || [];
                const now = ps().list.find((x) => x.id === cur.id) || cur;
                await set(key, [...(now[key] || []).filter((x) => x !== kb.id), kb.id]);
              }}
            />
          )}
        </div>
      ))}
      {!p.kbs.length && !making && (
        <p className="muted">
          No knowledge bases yet. Make one here from folders, files, git repositories, web pages or a tool's
          output (such as your Confluence reader); it is indexed and added to {cur.name}.
        </p>
      )}
    </div>
  );
}
