// Library › Personas: who does each step's work (internal/harness
// persona.go): the Spec workflow's by the harness's rules, the
// existing-project tracks' by command (core trackpersonas.go). A persona is a Markdown file with a few settings;
// the built-ins ship with the app, and a project's own file of the same id
// replaces one. Which steps a persona leads is the harness's, shown here,
// not set in the file. Every change needs a higher version, so the record
// tells which wording a step ran with.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon, Tabs, TabPanel, EmptyState, Skeleton } from "../ui.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { Editor as KBEditor } from "./Knowledge.jsx";
import { KBView, openKBView } from "./KBView.jsx";
import { mdRender } from "../lib/markdown.js";

const ps = () =>
  (S.personas ||= { list: null, sel: "", draft: null, kbs: [], error: "", newFor: "", tab: "overview" });

// the command palette: open Personas on one
export async function openPersona(id) {
  const p = ps(),
    cur = (p.list || []).find((x) => x.id === p.sel);
  S.view = "personas";
  update();
  if (p.sel === id) return;
  if (
    p.draft != null &&
    p.draft !== cur?.text &&
    !(await confirmDialog("Your changes to this persona are not saved.", {
      title: "Leave without saving?",
      ok: "Leave",
      danger: true,
    }))
  )
    return;
  Object.assign(p, { sel: id, tab: "overview", draft: null });
  update();
}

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
// a track's short name: "Change existing code" is Change
const trackName = (t) => t.split(" ")[0];
const trackSteps = (p) => p.trackLeads || [];

export function Personas() {
  useEffect(() => {
    if (S.ws) load();
  }, [S.ws?.root]);
  const [busy, setBusy] = useState(false);
  if (!S.ws) return <NeedWorkspace what="personas" />;
  const p = ps();
  if (!p.list) return p.error ? <div className="banner error pad">{p.error}</div> : <Skeleton rows={5} />;
  const cur = p.list.find((x) => x.id === p.sel);
  const text = p.draft ?? cur?.text ?? "";
  const dirty = p.draft != null && p.draft !== cur?.text;
  const tab = TABS.some(([id]) => id === p.tab) ? p.tab : "overview";
  const save = async () => {
    setBusy(true);
    try {
      p.list = await backend.SavePersona(text);
      p.draft = null;
      toast(`${cur?.name || "Persona"} saved.`);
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
            Who does each step's work, in the Spec workflow and the existing-project tracks. Approvals, the
            record and OBSOLETE items are the workflow's own rules: a persona cannot change them.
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
              <span className="pe-item-top">
                <Avatar p={x} />
                <b>{x.name}</b>
              </span>
              <span className="muted">
                v{x.version} · {x.source}
                {x.leads.length
                  ? ` · leads ${x.leads.map(stepName).join(", ")}`
                  : x.supports.length
                    ? ` · reviews ${x.supports.map(stepName).join(", ")}`
                    : ""}
                {trackSteps(x).length
                  ? ` · ${trackSteps(x).length} track step${trackSteps(x).length === 1 ? "" : "s"}`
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
              <div className="pe-title">
                <Avatar p={cur} big />
                <div>
                  <h2>
                    {cur.name} <span className="badge">v{cur.version}</span>{" "}
                    <span className="badge">{cur.source}</span>
                  </h2>
                  <p className="muted">
                    {cur.leads.length ? `Leads ${cur.leads.map(stepName).join(", ")}` : "Leads no step"}
                    {cur.supports.length ? ` · reviews ${cur.supports.map(stepName).join(", ")}` : ""}
                    {trackSteps(cur).length
                      ? ` · in the tracks leads ${trackSteps(cur)
                          .map((s) => s.title)
                          .join(", ")}`
                      : ""}
                    {cur.standards?.length ? ` · enforces ${cur.standards.join(", ")}` : ""}
                  </p>
                </div>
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
            {S.knView?.id ? (
              <div className="pe-kbview">
                <KBView back={cur.name} />
              </div>
            ) : (
              <>
                <Tabs
                  className="pe-tabs"
                  tabClass="pe-tab"
                  onClass="active"
                  label={cur.name}
                  idBase="pe"
                  items={TABS.map(([id, label]) => ({
                    id,
                    label:
                      label +
                      (id === "edit" && dirty ? " •" : "") +
                      (id === "knowledge"
                        ? ` (${(cur.knowledge?.length || 0) + (cur.standards?.length || 0)})`
                        : ""),
                  }))}
                  value={tab}
                  onChange={(id) => ((p.tab = id), update())}
                />
                <TabPanel idBase="pe" value={tab} className="pe-panel">
                  {tab === "overview" && (
                    <PersonaOverview key={cur.name} cur={cur} text={text} dirty={dirty} />
                  )}
                  {tab === "knowledge" && <PersonaKnowledge cur={cur} dirty={dirty} />}
                  {tab === "history" && <PersonaHistory cur={cur} />}
                  {tab === "edit" && (
                    <>
                      <textarea
                        className="pe-text"
                        aria-label={`${cur.name} persona`}
                        spellCheck
                        value={text}
                        onChange={(e) => ((p.draft = e.target.value), update())}
                      />
                      <div className="pe-help muted">
                        <p>
                          <b>Settings</b> between the <code>---</code> lines: <code>id</code>,{" "}
                          <code>name</code>, <code>version</code> (raise it with every change),{" "}
                          <code>knowledge: [ids]</code> (searched as context) and{" "}
                          <code>standards: [ids]</code> (enterprise standards: always searched in Constitution
                          and Plan, and Plan cannot be approved without its Standards compliance table). The
                          rest is Markdown: the Overview tab shows it as the AI reads it.
                        </p>
                      </div>
                    </>
                  )}
                </TabPanel>
              </>
            )}
          </div>
        )}
      </div>
    </section>
  );
}

const TABS = [
  ["overview", "Overview"],
  ["knowledge", "Knowledge"],
  ["edit", "Edit"],
  ["history", "History"],
];

// a persona's colour and initials, the same everywhere (white initials
// read on each colour)
const AV_COLORS = ["#2a6fc4", "#0f7f81", "#6f45c0", "#9a5b0c", "#2b7a4f", "#b23a62", "#4a5d7a", "#b04a14"];
const AV_ORDER = [
  "product-owner",
  "architect",
  "developer",
  "devops",
  "tech-documentor",
  "reviewer",
  "qa-engineer",
];
function Avatar({ p, big }) {
  const i = AV_ORDER.indexOf(p.id);
  const color =
    AV_COLORS[(i >= 0 ? i : [...p.id].reduce((a, c) => a + c.charCodeAt(0), 0)) % AV_COLORS.length];
  const ini = (p.name || p.id)
    .replace(/([a-z])([A-Z])/g, "$1 $2") // DevOps → D O
    .split(/[\s-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0].toUpperCase())
    .join("");
  return (
    <span className={"pe-av" + (big ? " big" : "")} style={{ "--pe-c": color }} aria-hidden="true">
      {ini}
    </span>
  );
}

const docs = (n) => `${n} document${n === 1 ? "" : "s"}`;

// a persona's body split into its intro (before the first heading), the
// "Role:" line and its "## " sections
function parseBody(text) {
  const body = String(text || "")
    .replace(/\r\n?/g, "\n")
    .replace(/^---\n[\s\S]*?\n---\n?/, "");
  const parts = body.split(/^## +/m);
  let intro = parts.shift() || "";
  let role = "";
  intro = intro.replace(/^Role:\s*([\s\S]*?)(?:\n\n|$)/m, (_, r) => ((role = r.trim()), ""));
  const sections = parts.map((x) => {
    const nl = x.indexOf("\n");
    return { title: (nl < 0 ? x : x.slice(0, nl)).trim(), md: nl < 0 ? "" : x.slice(nl + 1).trim() };
  });
  return { intro: intro.trim(), role, sections };
}

// the kind of a section, for its look: what it owns, what it must never
// do, a checklist, or the rest
function sectionKind(title) {
  const t = title.toLowerCase();
  if (/never|avoid|do not|don't/.test(t)) return "never";
  if (/check/.test(t)) return "check";
  if (/responsible|you own/.test(t)) return "owns";
  return "other";
}
const KIND_ICON = { never: "x", check: "check", owns: "user", other: "book" };
const OPEN_KINDS = ["never", "check"];

// PersonaOverview: the persona as the AI reads it, laid out to be read by
// people: who it is, the steps it leads and reviews, its knowledge, and
// each section as a card (checklists as checklists).
function PersonaOverview({ cur, text, dirty }) {
  const { intro, role, sections } = parseBody(text);
  const items = (md) => (md.match(/^\s*[-*] /gm) || []).length;
  const checks = sections
    .filter((s) => sectionKind(s.title) === "check")
    .reduce((n, s) => n + items(s.md), 0);
  const kbIds = [...(cur.standards || []), ...(cur.knowledge || [])];
  const kbs = ps().kbs;
  return (
    <div className="pe-ov">
      {dirty && (
        <p className="pe-ov-note muted">
          <Icon.pencil /> Showing your unsaved edits.
        </p>
      )}
      <div className="pe-hero">
        {intro && (
          <div className="pe-hero-intro rich md" dangerouslySetInnerHTML={{ __html: mdRender(intro) }} />
        )}
        {role && (
          <div className="pe-hero-role">
            <span className="pe-kicker">Role</span>
            <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(role) }} />
          </div>
        )}
        {trackSteps(cur).length > 0 && <span className="pe-kicker">Spec workflow (Feature)</span>}
        <div className="pe-steps">
          {cur.leads.map((s) => (
            <span key={"l" + s} className="pe-step lead" title={`Leads ${stepName(s)}: does the step's work`}>
              <Icon.run /> Leads {stepName(s)}
            </span>
          ))}
          {cur.supports.map((s) => (
            <span key={"r" + s} className="pe-step review" title={`Reviews ${stepName(s)} at its gate`}>
              <Icon.search /> Reviews {stepName(s)}
            </span>
          ))}
          {!cur.leads.length && !cur.supports.length && (
            <span className="muted">
              {trackSteps(cur).length ? "No Feature step" : "Not in any step yet"}
            </span>
          )}
        </div>
        {trackSteps(cur).length > 0 && (
          <>
            <span className="pe-kicker">Existing-project tracks</span>
            <div className="pe-steps">
              {trackSteps(cur).map((s) => (
                <span
                  key={s.cmd}
                  className="pe-step lead"
                  title={`Leads ${s.title} (${s.cmd}) in ${s.tracks.join(", ")}: does the step's work`}
                >
                  <Icon.run /> Leads {s.title}
                  <small className="muted">{s.tracks.map(trackName).join(", ")}</small>
                </span>
              ))}
            </div>
          </>
        )}
        <dl className="pe-stats">
          <div>
            <dt>Version</dt>
            <dd>
              v{cur.version} <small className="muted">{cur.source}</small>
            </dd>
          </div>
          <div>
            <dt>Sections</dt>
            <dd>{sections.length}</dd>
          </div>
          <div>
            <dt>Checks</dt>
            <dd>{checks}</dd>
          </div>
          <div>
            <dt>Knowledge bases</dt>
            <dd>
              <button className="linkish" onClick={() => ((ps().tab = "knowledge"), update())}>
                {kbIds.length}
              </button>
            </dd>
          </div>
          <div className={cur.warnings?.length ? "warn" : ""}>
            <dt>Warnings</dt>
            <dd>{cur.warnings?.length || 0}</dd>
          </div>
        </dl>
        {kbIds.length > 0 && (
          <div className="pe-ov-kbs">
            {kbIds.map((id) => {
              const kb = kbs.find((k) => k.id === id);
              return (
                <button
                  key={id}
                  className={"pe-chip" + (!kb ? " bad" : !kb.indexed ? " warn" : "")}
                  title={kb ? "View it as the AI sees it" : "No such knowledge base"}
                  disabled={!kb}
                  onClick={() => openKBView(id)}
                >
                  <Icon.book /> {kb?.name || id}
                  {cur.standards?.includes(id) && <span className="pe-chip-tag">standards</span>}
                </button>
              );
            })}
          </div>
        )}
      </div>
      <div className="pe-cards">
        {sections.map((s, i) => {
          const k = sectionKind(s.title);
          const I = Icon[KIND_ICON[k]] || Icon.book;
          // what it must never do and what it checks are open; the rest
          // fold to their heading until clicked (remembered per section)
          const fk = cur.name + "\u0000" + s.title;
          const open = (S.peOpen ||= {})[fk] ?? OPEN_KINDS.includes(k);
          return (
            <section key={i} className={"pe-card pe-k-" + k + (open ? "" : " shut")}>
              <h3>
                <button
                  className="pe-card-toggle"
                  aria-expanded={open}
                  onClick={() => {
                    S.peOpen[fk] = !open;
                    update();
                  }}
                >
                  <I /> {s.title}
                  {items(s.md) > 0 && <span className="pe-count">{items(s.md)}</span>}
                  <span className="pe-caret" aria-hidden="true">
                    {open ? "▾" : "▸"}
                  </span>
                </button>
              </h3>
              {open && <div className="rich md" dangerouslySetInnerHTML={{ __html: mdRender(s.md) }} />}
            </section>
          );
        })}
      </div>
    </div>
  );
}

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

// the words a knowledge base is found by
const kbWords = (kb) =>
  [kb.name, kb.id, kb.desc, ...(kb.sources || []).map((x) => x.value)].join(" ").toLowerCase();

// PersonaKnowledge: the knowledge bases a persona searches. Each one is
// added from a search (or made here), indexed at once if it is not, so it
// is searchable before a step uses it, and viewed as the AI sees it. A
// test search runs over all of them. Each change raises its version.
function PersonaKnowledge({ cur, dirty }) {
  const p = ps();
  const [busy, setBusy] = useState("");
  const [find, setFind] = useState({});
  const [q, setQ] = useState("");
  const [hits, setHits] = useState(null);
  const k = S.kn;
  if (p.newFor && !k?.edit) p.newFor = ""; // the editor was cancelled
  const making = p.newFor && k?.edit && !k.edit.id;
  const lock = dirty ? "Save or discard your edits to the text first" : "";
  const reloadKBs = async () => (p.kbs = (await backend.KnowledgeBases()) || []);
  const ensureIndexed = async (kb) => {
    if (kb.indexed) return kb;
    setBusy("index:" + kb.id);
    try {
      const done = await backend.IndexKnowledgeBase(kb.id);
      toast(`Indexed ${done.name}: ${docs(done.stats?.documents ?? 0)}, now searchable.`);
      return done;
    } finally {
      await reloadKBs();
      setBusy("");
      update();
    }
  };
  const set = async (key, ids, note) => {
    setBusy("set");
    try {
      p.list = await backend.SetPersonaKnowledge(cur.id, key, ids);
      const now = p.list.find((x) => x.id === cur.id);
      toast(
        note ||
          `${cur.name} is now v${now?.version}: its steps use ${ids.length ? ids.join(", ") : "no " + key}.`,
      );
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy("");
    update();
  };
  const add = async (key, kb) => {
    try {
      await ensureIndexed(kb);
    } catch (e) {
      return toast(`${kb.name} could not be indexed, so it was not added: ${errMsg(e)}`, "error");
    }
    const now = ps().list.find((x) => x.id === cur.id) || cur;
    await set(key, [...(now[key] || []).filter((x) => x !== kb.id), kb.id]);
    setFind((f) => ({ ...f, [key]: "" }));
  };
  const startNew = (key) => {
    p.newFor = key;
    S.kn = { ...(S.kn || { list: null, busy: "", q: "" }), edit: { name: "", desc: "", sources: [] } };
    update();
  };
  const linked = [...new Set([...(cur.standards || []), ...(cur.knowledge || [])])];
  const trySearch = async (e) => {
    e?.preventDefault();
    const text = q.trim();
    if (!text) return setHits(null);
    setHits("busy");
    const out = [];
    for (const id of linked) {
      const kb = p.kbs.find((x) => x.id === id);
      if (!kb?.indexed) continue;
      try {
        for (const h of (await backend.SearchKnowledgeBase(id, text)) || []) out.push({ ...h, kb });
      } catch (err) {
        out.push({ kb, error: errMsg(err) });
      }
    }
    setHits(out);
  };
  return (
    <div className="pe-kb" aria-label={`${cur.name}'s knowledge bases`} role="group">
      {KEYS.filter(
        // standards only apply where they are enforced (or to take one away)
        ({ key }) =>
          key !== "standards" ||
          cur.standards?.length ||
          cur.leads.some((x) => x === "constitution" || x === "plan"),
      ).map(({ key, label, help }) => {
        const ids = cur[key] || [];
        const f = (find[key] || "").trim().toLowerCase();
        const words = f.split(/\s+/).filter(Boolean);
        const options = p.kbs.filter(
          (kb) => !ids.includes(kb.id) && words.every((w) => kbWords(kb).includes(w)),
        );
        return (
          <div key={key} className="pe-kb-group">
            <div className="pe-kb-head">
              <b>{label}</b>
              <span className="muted">{help}</span>
            </div>
            <ul className="pe-kb-cards">
              {ids.map((id) => {
                const kb = p.kbs.find((x) => x.id === id);
                const indexing = busy === "index:" + id;
                return (
                  <li key={id} className={"pe-kb-card" + (!kb ? " bad" : !kb.indexed ? " warn" : "")}>
                    <Icon.book />
                    <div className="pe-kb-card-main">
                      <b>{kb?.name || id}</b>
                      <span className="muted">
                        {!kb
                          ? "No such knowledge base: steps find nothing in it"
                          : indexing
                            ? "Indexing…"
                            : kb.indexed
                              ? `Searchable · ${docs(kb.stats?.documents ?? 0)}${kb.stats?.passages ? ` · ${kb.stats.passages} passages` : ""}`
                              : "Not indexed: steps find nothing in it yet"}
                      </span>
                    </div>
                    <span className="hn-acts">
                      {kb && !kb.indexed && (
                        <button
                          className="btn primary btn-sm"
                          disabled={!!busy}
                          onClick={() => ensureIndexed(kb).catch((e) => toast(errMsg(e), "error"))}
                        >
                          <Icon.refresh /> Index now
                        </button>
                      )}
                      {kb && (
                        <button
                          className="btn secondary btn-sm"
                          disabled={!kb.indexed}
                          onClick={() => openKBView(id)}
                        >
                          View
                        </button>
                      )}
                      <button
                        className="btn secondary btn-sm"
                        disabled={!!busy || !!lock}
                        title={lock}
                        onClick={() =>
                          set(
                            key,
                            ids.filter((x) => x !== id),
                          )
                        }
                      >
                        Remove
                      </button>
                    </span>
                  </li>
                );
              })}
              {!ids.length && <li className="pe-kb-empty muted">None yet: add one below.</li>}
            </ul>
            <div className="pe-kb-add">
              <div className="pe-kb-find">
                <Icon.search />
                <input
                  type="search"
                  value={find[key] || ""}
                  placeholder={`Find a knowledge base to add to ${label.toLowerCase()}`}
                  aria-label={`Find a knowledge base to add to ${cur.name}'s ${label.toLowerCase()}`}
                  disabled={!!lock}
                  title={lock}
                  onChange={(e) => setFind({ ...find, [key]: e.target.value })}
                />
              </div>
              {(f || options.length <= 6) && (
                <ul className="pe-kb-options" aria-label="Knowledge bases you can add">
                  {options.slice(0, 8).map((kb) => (
                    <li key={kb.id}>
                      <button
                        className="pe-kb-option"
                        disabled={!!busy || !!lock}
                        onClick={() => add(key, kb)}
                        title={kb.indexed ? "Add it" : "It is indexed first, so steps can search it"}
                      >
                        <Icon.plus />
                        <span>
                          <b>{kb.name}</b>
                          <span className="muted">
                            {kb.desc ? kb.desc + " · " : ""}
                            {kb.indexed
                              ? docs(kb.stats?.documents ?? 0)
                              : "not indexed: it is indexed when you add it"}
                          </span>
                        </span>
                      </button>
                    </li>
                  ))}
                  {f && !options.length && (
                    <li className="muted">No knowledge base matches “{find[key]}”.</li>
                  )}
                </ul>
              )}
              <button
                className="btn secondary btn-sm"
                disabled={!!busy || !!lock || !!making}
                title={
                  lock ||
                  `A new knowledge base, indexed and added to ${cur.name}'s ${label.toLowerCase()} when it is saved`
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
                  await reloadKBs();
                  await add(key, p.kbs.find((x) => x.id === kb.id) || kb);
                }}
              />
            )}
          </div>
        );
      })}
      {linked.length > 0 && (
        <form className="pe-kb-try" onSubmit={trySearch}>
          <div className="pe-kb-head">
            <b>Try a search</b>
            <span className="muted">What a step would find in {cur.name}'s knowledge bases.</span>
          </div>
          <div className="pe-kb-find">
            <Icon.search />
            <input
              type="search"
              value={q}
              placeholder="e.g. API versioning"
              aria-label={`Search ${cur.name}'s knowledge bases`}
              onChange={(e) => setQ(e.target.value)}
            />
            <button className="btn primary btn-sm" disabled={!q.trim() || hits === "busy"}>
              Search
            </button>
          </div>
          {hits === "busy" && <p className="muted">Searching…</p>}
          {Array.isArray(hits) && !hits.length && (
            <EmptyState compact title="Nothing found">
              None of the indexed knowledge bases has it.
            </EmptyState>
          )}
          {Array.isArray(hits) &&
            hits.slice(0, 12).map((h, i) =>
              h.error ? (
                <p key={i} className="req-f req-f-error">
                  {h.kb.name}: {h.error}
                </p>
              ) : (
                <article key={i} className="pe-hit">
                  <header>
                    <span className="pe-chip">
                      <Icon.book /> {h.kb.name}
                    </span>
                    <b>{h.title || h.name}</b>
                    {h.heading && <span className="muted">› {h.heading}</span>}
                  </header>
                  <div
                    className="rich md"
                    dangerouslySetInnerHTML={{
                      __html: mdRender(h.text.length > 700 ? h.text.slice(0, 700) + "…" : h.text),
                    }}
                  />
                </article>
              ),
            )}
        </form>
      )}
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
  if (!vs) return <Skeleton rows={2} />;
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
