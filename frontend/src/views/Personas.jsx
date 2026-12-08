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

const ps = () => (S.personas ||= { list: null, sel: "", draft: null, kbs: [], error: "" });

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
                {x.leads.length ? ` · leads ${x.leads.map(stepName).join(", ")}` : ""}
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
              {p.kbs.length > 0 ? (
                <p>
                  Knowledge bases:{" "}
                  {p.kbs.map((k, i) => (
                    <span key={k.id}>
                      {i ? ", " : ""}
                      <code title={k.desc || k.name}>{k.id}</code> ({k.name})
                    </span>
                  ))}
                  . A knowledge base can index folders, files, git repos, and the output of your tools (e.g.
                  the one that reads Confluence): Library › Knowledge.
                </p>
              ) : (
                <p>No knowledge bases yet: add one in Library › Knowledge to use it here.</p>
              )}
            </div>
          </div>
        )}
      </div>
    </section>
  );
}
