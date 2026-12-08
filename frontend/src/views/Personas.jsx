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

const ps = () =>
  (S.personas ||= { list: null, sel: "", draft: null, kbs: [], error: "", newFor: "", tab: "text" });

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
              {x.warnings?.length > 0 && (
                <span className="pe-warn-n" title={x.warnings.join("\n")}>
                  <Icon.warn /> {x.warnings.length} warning{x.warnings.length === 1 ? "" : "s"}
                </span>
              )}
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
            {cur.warnings?.length > 0 && (
              <div className="pe-warns" role="note" aria-label={`Warnings on ${cur.name}`}>
                <b>
                  <Icon.warn /> {cur.warnings.length === 1 ? "1 warning" : `${cur.warnings.length} warnings`}
                </b>
                <ul>
                  {cur.warnings.map((w) => (
                    <li key={w}>{w}</li>
                  ))}
                </ul>
              </div>
            )}
            <div className="pe-tabs" role="tablist">
              {[
                ["text", "Text"],
                ["history", "History"],
              ].map(([id, label]) => (
                <button
                  key={id}
                  role="tab"
                  aria-selected={(p.tab || "text") === id}
                  className={"pe-tab" + ((p.tab || "text") === id ? " active" : "")}
                  onClick={() => ((p.tab = id), update())}
                >
                  {label}
                </button>
              ))}
            </div>
            {p.tab === "history" ? (
              <PersonaHistory cur={cur} />
            ) : (
              <>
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
                    <code>version</code> (raise it with every change), <code>knowledge: [ids]</code> (searched
                    as context) and <code>standards: [ids]</code> (enterprise standards: always searched in
                    Constitution and Plan, and Plan cannot be approved without its Standards compliance
                    table).
                  </p>
                </div>
              </>
            )}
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

const when = (at) => (at ? new Date(at).toLocaleString() : "");
const vlabel = (v) => `v${v.version} · ${v.source === "?" ? "text not kept" : v.source}`;

// rows for a side-by-side diff: unchanged lines on both sides, a run of
// removed and added lines paired up, and long unchanged stretches folded
function sideBySide(diff, context = 2) {
  const rows = [];
  for (let i = 0; i < diff.length; ) {
    if (diff[i].op === " ") {
      rows.push({ l: diff[i].text, r: diff[i].text, same: true });
      i++;
      continue;
    }
    const del = [],
      add = [];
    while (i < diff.length && diff[i].op !== " ") (diff[i].op === "-" ? del : add).push(diff[i++].text);
    for (let k = 0; k < Math.max(del.length, add.length); k++) rows.push({ l: del[k], r: add[k] });
  }
  const keep = rows.map(
    (r, i) => !r.same || rows.slice(Math.max(0, i - context), i + context + 1).some((x) => !x.same),
  );
  const out = [];
  for (let i = 0; i < rows.length; i++) {
    if (keep[i]) out.push(rows[i]);
    else {
      let n = 0;
      while (i < rows.length && !keep[i]) n++, i++;
      i--;
      out.push({ fold: n });
    }
  }
  return out;
}

// PersonaHistory: each version (newest first), who changed it and what,
// the runs that used it, and its text beside the version before it.
function PersonaHistory({ cur }) {
  const [vs, setVs] = useState(null);
  const [sel, setSel] = useState(0);
  const [err, setErr] = useState("");
  useEffect(() => {
    let live = true;
    setVs(null);
    setErr("");
    backend
      .PersonaHistory(cur.id)
      .then((x) => live && (setVs(x || []), setSel(0)))
      .catch((e) => live && setErr(errMsg(e)));
    return () => (live = false);
  }, [cur.id, cur.version, cur.source]);
  if (err) return <p className="req-f req-f-error">{err}</p>;
  if (!vs) return <p className="muted">Loading…</p>;
  const v = vs[sel];
  const prev = vs[sel + 1];
  const rows = v?.diff?.length ? sideBySide(v.diff) : [];
  return (
    <div className="pe-hist">
      <ol className="pe-hist-list" aria-label={`${cur.name}'s versions`}>
        {vs.map((x, i) => (
          <li key={x.version + x.source + i}>
            <button className={"pe-item" + (i === sel ? " active" : "")} onClick={() => setSel(i)}>
              <b>
                {vlabel(x)}
                {x.current && <span className="badge">in use</span>}
              </b>
              <span className="muted">
                {x.runs.length ? `${x.runs.length} run${x.runs.length === 1 ? "" : "s"}` : "no runs"}
                {x.changed ? ` · ${x.changed.person}, ${when(x.changed.at)}` : ""}
              </span>
            </button>
          </li>
        ))}
      </ol>
      {v && (
        <div className="pe-hist-detail">
          <h3>{vlabel(v)}</h3>
          {v.changed ? (
            <p>
              Saved by <b>{v.changed.person}</b> on {when(v.changed.at)}: {v.changed.description}
            </p>
          ) : (
            <p className="muted">
              {v.source === "built-in" ? "Ships with the app." : "Who saved it is not in the record."}
            </p>
          )}
          <h4>Runs that used it</h4>
          {v.runs.length ? (
            <table className="pe-runs">
              <thead>
                <tr>
                  <th>When</th>
                  <th>Feature</th>
                  <th>Step</th>
                  <th>How</th>
                  <th>Run</th>
                </tr>
              </thead>
              <tbody>
                {v.runs.map((r, i) => (
                  <tr key={i}>
                    <td>{when(r.at)}</td>
                    <td>{r.feature || "the project"}</td>
                    <td>{stepName(r.step)}</td>
                    <td>{r.how}</td>
                    <td className="mono">{r.run || ""}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <p className="muted">No step has run with this version yet.</p>
          )}
          <h4>{prev ? `What changed from ${vlabel(prev)}` : "Text"}</h4>
          {!v.kept ? (
            <p className="muted">
              This version's text was not kept: it was used before the app kept persona versions.
            </p>
          ) : prev && !prev.kept ? (
            <p className="muted">The version before it was not kept, so there is nothing to compare.</p>
          ) : prev ? (
            rows.length ? (
              <div className="pe-diff" role="table" aria-label={`${vlabel(prev)} beside ${vlabel(v)}`}>
                <div className="pe-diff-row pe-diff-head" role="row">
                  <span role="columnheader">{vlabel(prev)}</span>
                  <span role="columnheader">{vlabel(v)}</span>
                </div>
                {rows.map((r, i) =>
                  r.fold ? (
                    <div key={i} className="pe-diff-fold muted" role="row">
                      … {r.fold} unchanged line{r.fold === 1 ? "" : "s"}
                    </div>
                  ) : (
                    <div key={i} className="pe-diff-row" role="row">
                      <span role="cell" className={r.same ? "" : r.l != null ? "del" : "none"}>
                        {r.l ?? ""}
                      </span>
                      <span role="cell" className={r.same ? "" : r.r != null ? "add" : "none"}>
                        {r.r ?? ""}
                      </span>
                    </div>
                  ),
                )}
              </div>
            ) : (
              <p className="muted">The text is the same.</p>
            )
          ) : (
            <pre className="pe-diff-text">{v.text}</pre>
          )}
        </div>
      )}
    </div>
  );
}
