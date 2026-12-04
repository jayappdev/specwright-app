// Knowledge: what the AI can know beyond the conversation.
//   Knowledge bases  named sets of sources (project folders and files, web
//                    pages, a connector tool's output: a Confluence or
//                    database export), indexed so the AI searches them
//                    (search_knowledge); core knowledge.go
//   Skills           instructions agents follow (the project's and the
//                    organisation's skill files)
import { useEffect, useState } from "react";
import { backend } from "../backend.js";
import { S, update, toast, errMsg, refreshExtensions } from "../store.js";
import { Icon } from "../ui.jsx";
import { askText, confirmDialog } from "../Dialog.jsx";
import { ago } from "../time.js";
import { NeedWorkspace } from "./Wizard.jsx";
import { openFilePicker } from "./Playground.jsx";
import { categoryOf } from "../toolCategories.js";
import { loadToolCats } from "./tools/Finder.jsx";

const kn = () => (S.kn ||= { list: null, edit: null, busy: "" });

export async function loadKnowledge() {
  const k = kn();
  k.list = (await backend.KnowledgeBases?.().catch(() => [])) || [];
  update();
}

const SRC = {
  folder: [Icon.folder, "Folder"],
  file: [Icon.file, "File"],
  url: [Icon.link, "Web page"],
  tool: [Icon.tool, "Tool output"],
};
const fmtBytes = (n) =>
  n > 1 << 20 ? (n / (1 << 20)).toFixed(1) + " MB" : n > 1024 ? Math.round(n / 1024) + " KB" : n + " B";

async function index(id) {
  const k = kn();
  k.busy = id;
  update();
  try {
    const kb = await backend.IndexKnowledgeBase(id);
    toast(`Indexed ${kb.name}: ${kb.stats.documents} documents.`);
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    k.busy = "";
    await loadKnowledge();
  }
}

export function Knowledge() {
  const k = kn();
  useEffect(() => {
    if (S.ws) {
      loadKnowledge();
      backend
        .Libraries?.()
        .then((l) => ((S.knSkills = (l || []).filter((x) => x.kind === "skill")), update()))
        .catch(() => {});
    }
  }, [S.ws?.root]);
  if (!S.ws) return <NeedWorkspace what="knowledge" />;
  return (
    <section className="view kn-view">
      <div className="kn">
        <header className="kn-head">
          <div>
            <h1>Knowledge</h1>
            <p className="muted">
              What the AI can know beyond the conversation: knowledge bases it searches, and skills it
              follows. Connect them to a conversation with the + button on Flows › Start.
            </p>
          </div>
        </header>

        <section className="kn-section">
          <div className="kn-section-head">
            <h2>
              <Icon.book /> Knowledge bases
            </h2>
            {!k.edit && (
              <button
                className="btn primary"
                onClick={() => ((k.edit = { name: "", desc: "", sources: [] }), update())}
              >
                <Icon.plus /> New knowledge base
              </button>
            )}
          </div>
          <p className="muted kn-section-desc">
            Project folders and files, web pages, or what a connector tool exports (Confluence, SharePoint, a
            database), indexed so the AI can search the documents and query the tables. Kept in the project
            (.codegen/knowledge).
          </p>
          {k.edit && <Editor />}
          {k.list === null ? (
            <p className="muted">Loading…</p>
          ) : k.list.length ? (
            <div className="kn-cards">
              {k.list.map((kb) => (
                <article key={kb.id} className="kn-card">
                  <div className="kn-card-top">
                    <b>{kb.name}</b>
                    {kb.indexed ? (
                      <span className="badge badge-ok" title={new Date(kb.indexed).toLocaleString()}>
                        indexed {ago(kb.indexed)}
                      </span>
                    ) : (
                      <span className="badge badge-warn">not indexed</span>
                    )}
                  </div>
                  {kb.desc && <p className="kn-card-desc">{kb.desc}</p>}
                  <div className="kn-srcs">
                    {kb.sources.map((x, i) => {
                      const [I, l] = SRC[x.kind] || [Icon.file, x.kind];
                      return (
                        <span key={i} className="fi-src" title={l + ": " + x.value}>
                          <I /> <span>{x.value}</span>
                        </span>
                      );
                    })}
                  </div>
                  {kb.indexed && (
                    <p className="muted kn-stats">
                      {kb.stats.documents} document{kb.stats.documents === 1 ? "" : "s"}
                      {kb.stats.tables
                        ? ` · ${kb.stats.tables} table${kb.stats.tables === 1 ? "" : "s"}`
                        : ""}
                      {` · ${kb.stats.passages} passages · ${fmtBytes(kb.stats.bytes)}`}
                      {kb.stats.skipped?.length ? (
                        <span title={kb.stats.skipped.join("\n")}> · {kb.stats.skipped.length} skipped</span>
                      ) : null}
                    </p>
                  )}
                  <div className="kn-card-acts">
                    <button className="btn primary btn-sm" disabled={!!k.busy} onClick={() => index(kb.id)}>
                      {k.busy === kb.id ? (
                        <>
                          <span className="spinner" /> Indexing…
                        </>
                      ) : kb.indexed ? (
                        "Index again"
                      ) : (
                        "Index now"
                      )}
                    </button>
                    <button
                      className="btn secondary btn-sm"
                      disabled={!!k.busy}
                      onClick={() => ((k.edit = JSON.parse(JSON.stringify(kb))), update())}
                    >
                      Edit
                    </button>
                    <button
                      className="btn secondary btn-sm"
                      disabled={!!k.busy}
                      onClick={async () => {
                        if (
                          !(await confirmDialog(
                            `Delete the knowledge base “${kb.name}”? Its index goes to the trash.`,
                            {
                              ok: "Delete",
                              danger: true,
                            },
                          ))
                        )
                          return;
                        try {
                          await backend.DeleteKnowledgeBase(kb.id);
                          await loadKnowledge();
                        } catch (e) {
                          toast(errMsg(e), "error");
                        }
                      }}
                    >
                      Delete
                    </button>
                  </div>
                </article>
              ))}
            </div>
          ) : (
            !k.edit && (
              <div className="kn-empty">
                <Icon.book />
                <p>
                  No knowledge bases yet. Make one from your docs folder, a wiki export or a few web pages,
                  and the AI can answer from them.
                </p>
              </div>
            )
          )}
        </section>

        <section className="kn-section">
          <div className="kn-section-head">
            <h2>
              <Icon.spark /> Skills
            </h2>
            <button className="btn secondary" onClick={() => ((S.view = "wizard"), update())}>
              Manage skills
            </button>
          </div>
          <p className="muted kn-section-desc">
            Instructions agents follow: how to write, which conventions to keep, what to check. The project's
            skills and the ones your organisation publishes. Connect one to a conversation from the + menu.
          </p>
          {(S.knSkills || []).length ? (
            <div className="kn-cards">
              {S.knSkills.map((x) => (
                <article key={x.id || x.path} className="kn-card">
                  <div className="kn-card-top">
                    <b>{x.name}</b>
                    <span className="badge">{x.scope === "global" ? "organisation" : "project"}</span>
                  </div>
                  {x.note && <p className="kn-card-desc">{x.note}</p>}
                  <code className="inline-code" data-file={x.path}>
                    {x.path}
                  </code>
                </article>
              ))}
            </div>
          ) : (
            <p className="muted">No skills yet. Add one under Manage skills.</p>
          )}
        </section>
      </div>
    </section>
  );
}

// Editor: a knowledge base's name, what it holds, and its sources
function Editor() {
  const k = kn(),
    e = k.edit;
  const [saving, setSaving] = useState(false);
  const [toolPick, setToolPick] = useState(false);
  useEffect(() => {
    if (S.ws && !S.ws.extensions) refreshExtensions();
    if (S.ws && !S.toolCats) loadToolCats();
  }, []);
  const add = (kind, value, args) => {
    if (!e.sources.some((x) => x.kind === kind && x.value === value))
      e.sources.push({ kind, value, ...(args ? { args } : {}) });
    update();
  };
  const tools = (S.ws?.extensions || [])
    .filter((t) => t.approved || /managed/.test(t.scope || ""))
    .sort(
      (a, b) =>
        (categoryOf(S.toolCats, b.name) === "connector") - (categoryOf(S.toolCats, a.name) === "connector"),
    );
  const save = async (andIndex) => {
    setSaving(true);
    try {
      const kb = await backend.SaveKnowledgeBase(e);
      k.edit = null;
      await loadKnowledge();
      if (andIndex) await index(kb.id);
    } catch (err) {
      toast(errMsg(err), "error");
    } finally {
      setSaving(false);
    }
  };
  return (
    <div className="kn-editor">
      <div className="kn-editor-head">
        <b>{e.id ? "Edit " + e.name : "New knowledge base"}</b>
      </div>
      <label className="field">
        <span>Name</span>
        <input
          value={e.name}
          placeholder="Support docs"
          onChange={(x) => ((e.name = x.target.value), update())}
        />
      </label>
      <label className="field">
        <span>What it holds</span>
        <input
          value={e.desc}
          placeholder="Refund, shipping and warranty policies; the price list"
          onChange={(x) => ((e.desc = x.target.value), update())}
        />
        <small className="muted">The AI reads this to decide when to search it.</small>
      </label>
      <div className="field">
        <span>Sources</span>
        <div className="kn-srcs">
          {e.sources.map((x, i) => {
            const [I, l] = SRC[x.kind] || [Icon.file, x.kind];
            return (
              <span key={i} className="fi-src" title={l + ": " + x.value}>
                <I /> <span>{x.value}</span>
                <button aria-label={"Remove " + x.value} onClick={() => (e.sources.splice(i, 1), update())}>
                  <Icon.x />
                </button>
              </span>
            );
          })}
          {!e.sources.length && (
            <span className="muted">None yet: add a folder, a file, a web page or a tool.</span>
          )}
        </div>
        <div className="kn-add">
          <button
            className="btn secondary btn-sm"
            onClick={() =>
              openFilePicker({
                onPick: add,
                title: "Add a folder or file",
                message: "Its text files are indexed (docs, data, code); larger than 2 MB are skipped.",
              })
            }
          >
            <Icon.folder /> Folder or file…
          </button>
          <button
            className="btn secondary btn-sm"
            onClick={async () => {
              const u = (
                (await askText("Add a web page", { placeholder: "https://…", ok: "Add" })) || ""
              ).trim();
              if (!u) return;
              if (!/^https?:\/\/\S+$/i.test(u)) return toast("That is not a web address.", "error");
              add("url", u);
            }}
          >
            <Icon.link /> Web page…
          </button>
          <button className="btn secondary btn-sm" onClick={() => setToolPick(!toolPick)}>
            <Icon.tool /> Tool output…
          </button>
        </div>
        {toolPick && (
          <div className="kn-toolpick">
            <small className="muted">
              A connector's output is indexed each time the knowledge base is indexed: a Confluence space
              export, a SharePoint folder, a database query. Arguments use the tool's parameters.
            </small>
            {tools.length ? (
              tools.map((t) => (
                <button
                  key={t.name}
                  className="kn-tool"
                  title={t.desc}
                  onClick={async () => {
                    let args;
                    if ((t.params || []).length) {
                      const v = await askText("Arguments for " + t.name, {
                        message:
                          "name=value, separated by ; — parameters: " +
                          t.params.map((p) => p.name).join(", "),
                        placeholder: t.params[0].name + "=…",
                        ok: "Add",
                      });
                      if (v == null) return;
                      args = Object.fromEntries(
                        v
                          .split(";")
                          .map((l) => l.split("="))
                          .filter((p) => p.length > 1 && p[0].trim())
                          .map(([n, ...rest]) => [n.trim(), rest.join("=").trim()]),
                      );
                    }
                    add("tool", t.name, args);
                    setToolPick(false);
                  }}
                >
                  <Icon.tool /> <b>{t.name}</b>
                  <span className="muted">{t.desc}</span>
                </button>
              ))
            ) : (
              <p className="muted">No approved tools yet: make a connector on the Tools screen.</p>
            )}
          </div>
        )}
      </div>
      <div className="row-actions">
        <button
          className="btn primary"
          disabled={saving || !e.name.trim() || !e.sources.length}
          onClick={() => save(true)}
        >
          {e.id ? "Save and index again" : "Create and index"}
        </button>
        <button className="btn secondary" disabled={saving} onClick={() => save(false)}>
          Save
        </button>
        <button className="btn secondary" disabled={saving} onClick={() => ((k.edit = null), update())}>
          Cancel
        </button>
      </div>
    </div>
  );
}
