// Knowledge: what the AI can know beyond the conversation.
//   Knowledge bases  named sets of sources (project folders and files, web
//                    pages, a connector tool's output: a Confluence or
//                    database export), indexed so the AI searches them
//                    (search_knowledge); core knowledge.go
//   Connectors       a project tool with its configuration and credentials
//                    fixed, and the parameters the AI decides per call (the
//                    SQL, the link); imported in Chats and Flows › Start
//                    (core connectors.go, use_connector)
//   Skills           instructions agents follow (the project's and the
//                    organisation's skill files)
import { openConnectTool } from "../components/ConnectTool.jsx";
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg, refreshExtensions } from "../store.js";
import { Icon, EmptyState, Skeleton, Menu, Badge, Spinner } from "../ui.jsx";
import { askText, confirmDialog } from "../Dialog.jsx";
import { ago } from "../lib/time.js";
import { parseGitHub, GITHUB_HINT } from "../lib/github.js";
import { openGitHubImport } from "../components/GitHubImport.jsx";
import { openLibraryExport, openLibraryImport } from "../components/LibraryZip.jsx";
import { Pager, paginate } from "../Pager.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { openFilePicker } from "../components/filePick.js";
import { categoryOf } from "../lib/toolCategories.js";
import { loadToolCats } from "./tools/Finder.jsx";
import { KBView, openKBView } from "./KBView.jsx";
import { CondenseReview } from "./CondenseReview.jsx";
import { CondenseRow, loadCondense, condensedOf, startCondense } from "./KnowledgeCondense.jsx";
import { FileDrop, saveDropped } from "../Attachments.jsx";
import { matchesQuery, kbTexts, connectorTexts, skillTexts } from "../lib/knowledgeSearch.js";
import { TagRow, TagFilter, loadItemTags, itemTags, tagTexts, kbTagKey, skillTagKey } from "../ItemTags.jsx";
import { UseInSpec, inSpec, setInSpec } from "../components/UseInSpec.jsx";

const kn = () => (S.kn ||= { list: null, edit: null, busy: "", q: "", tag: "" });

// folded sections, remembered on this computer
const FOLD_KEY = "codegen.kn.folded";
const folded = () => {
  try {
    return JSON.parse(localStorage.getItem(FOLD_KEY) || "{}");
  } catch {
    return {};
  }
};
export function useFold(id) {
  const [shut, setShut] = useState(() => !!folded()[id]);
  const toggle = () => {
    const f = folded();
    if (shut) delete f[id];
    else f[id] = true;
    localStorage.setItem(FOLD_KEY, JSON.stringify(f));
    setShut(!shut);
  };
  return [shut, toggle];
}
// FoldTitle: a section's heading that folds and unfolds it
export function FoldTitle({ shut, toggle, children }) {
  return (
    <h2>
      <button
        type="button"
        className="kn-fold"
        aria-expanded={!shut}
        title={shut ? "Show this section" : "Fold this section away"}
        onClick={toggle}
      >
        <span className={"kn-chev" + (shut ? "" : " open")} aria-hidden="true">
          ▸
        </span>
        {children}
      </button>
    </h2>
  );
}

// a card's details (sources, stats, buttons) show only when it is opened;
// closed, it is its name, status and one line of what it holds
const cardOpen = (key) => !!S.knOpen?.[key];
function toggleCard(key) {
  S.knOpen = { ...(S.knOpen || {}), [key]: !cardOpen(key) };
  update();
}
function CardHead({ k, name, children }) {
  const open = cardOpen(k);
  return (
    <button
      type="button"
      className="kn-card-top kn-card-toggle"
      aria-expanded={open}
      title={open ? "Hide the details" : "Show the details and actions"}
      onClick={() => toggleCard(k)}
    >
      <span className={"kn-chev" + (open ? " open" : "")} aria-hidden="true">
        ▸
      </span>
      <b>{name}</b>
      <span className="kn-card-badges">{children}</span>
    </button>
  );
}

// a section's page of cards (10 a page; the pager shows past 10)
const KN_PAGE = 10;
const knPage = (id, items, sig) => paginate(id, items, sig, KN_PAGE);
const KnPager = ({ pg, noun }) => (pg.total > KN_PAGE ? <Pager pg={pg} compact noun={noun} /> : null);

// "Showing 2 of 5", or that nothing matched the search
function NoMatch({ q, what, tag }) {
  return (
    <p className="muted kn-nomatch">
      No {what}
      {tag ? ` tagged #${tag}` : ""}
      {q.trim() ? ` match “${q.trim()}”` : ""}.
    </p>
  );
}
const countOf = (shown, all) =>
  shown < all ? <span className="kn-count">{`${shown} of ${all}`}</span> : null;

export async function loadKnowledge() {
  const k = kn();
  k.list = (await backend.KnowledgeBases?.().catch(() => [])) || [];
  S.connectors = (await backend.Connectors?.().catch(() => [])) || [];
  update();
  loadCondense(k.list.filter((kb) => kb.indexed).map((kb) => kb.id));
  // which have files changed since they were indexed (a walk of their
  // folders: after the list is shown)
  k.changed = (await backend.KnowledgeChanged?.().catch(() => [])) || [];
  update();
}

const SRC = {
  folder: [Icon.folder, "Folder"],
  file: [Icon.file, "File"],
  url: [Icon.link, "Web page"],
  github: [Icon.repo, "GitHub"],
  tool: [Icon.tool, "Tool output"],
  website: [Icon.link, "Website"],
  signedin: [Icon.lock, "Signed-in site"],
  confluence: [Icon.book, "Confluence"],
  connector: [Icon.tool, "Connector"],
};
// a source's short text: a GitHub link as owner/repo/path
// a file or folder from outside the project is kept as a copy in it (args
// "from": the original): shown by its name
const copied = (x) => (x.kind === "file" || x.kind === "folder") && x.args?.from;
const srcText = (x) =>
  (x.kind === "github" && parseGitHub(x.value)?.label) ||
  (copied(x) && x.value.split("/").pop() + " (copy)") ||
  x.value;
// a source's tooltip: what it is, and a tool's parameters
const srcTitle = (l, x) =>
  copied(x)
    ? `${l}: a copy in the project (${x.value}) of ${x.args.from}. Removing or moving the original changes nothing.`
    : l +
      ": " +
      x.value +
      (x.args && Object.keys(x.args).length
        ? " · " +
          Object.entries(x.args)
            .map(([k, v]) => k + "=" + v)
            .join(", ")
        : "");
const fmtBytes = (n) =>
  n > 1 << 20 ? (n / (1 << 20)).toFixed(1) + " MB" : n > 1024 ? Math.round(n / 1024) + " KB" : n + " B";

export async function index(id) {
  const k = kn();
  k.busy = id;
  update();
  try {
    const kb = await backend.IndexKnowledgeBase(id);
    const kept = kb.stats.kept || 0;
    toast(
      `Indexed ${kb.name}: ${kb.stats.documents} documents` +
        (kept ? ` (${kb.stats.documents - kept} read, ${kept} unchanged and kept).` : "."),
    );
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    k.busy = "";
    await loadKnowledge();
  }
}

// dropNew: files dropped on the knowledge bases (no editor open) start a
// new knowledge base of them, saved in the project, named after the first
async function dropNew(files) {
  const saved = await saveDropped(files);
  if (!saved.length) return;
  const name = saved.length === 1 ? saved[0].name.replace(/\.[^.]+$/, "") : "";
  kn().edit = { name, desc: "", sources: saved.map((f) => ({ kind: "file", value: f.path })) };
  update();
  toast(
    `Saved ${saved.length === 1 ? saved[0].name : saved.length + " files"} in the project: name the knowledge base, then save and index it.`,
  );
}

// kbMenu: what a knowledge base's card keeps under ⋯ (KBView › Settings
// has them too)
function kbMenu(kb, busy) {
  return [
    [
      "Build",
      () => openKBView(kb.id, { tab: "build" }),
      { title: "Gather, shape, structure and publish what it holds" },
    ],
    kb.indexed && [
      "Index again",
      () => index(kb.id),
      { disabled: busy, title: "Read the files that changed since" },
    ],
    kb.indexed &&
      condensedDocs(kb.id) && [
        "Condense again…",
        () => startCondense(kb),
        { disabled: busy || condensedOf(kb.id)?.running },
      ],
    ["Change sources and name…", () => editKB(kb), { disabled: busy }],
    S.wf && [
      inSpec("knowledge", kb.id) ? "Stop using in Spec workflow" : "Use in Spec workflow",
      () => setInSpec("knowledge", kb.id, !inSpec("knowledge", kb.id)),
    ],
    [
      "Export…",
      () => openLibraryExport({ kbs: [kb.id] }),
      { title: "Save it as a zip: its files, condensed copies and the tools it uses" },
    ],
    ["Delete…", () => deleteKB(kb), { danger: true, disabled: busy }],
  ];
}

// condensedDocs: whether a knowledge base has condensed copies
const condensedDocs = (id) => (condensedOf(id)?.docs || []).some((d) => d.file);

export const editKB = (kb) => ((kn().edit = JSON.parse(JSON.stringify(kb))), update());

export async function deleteKB(kb) {
  if (
    !(await confirmDialog(`Delete the knowledge base “${kb.name}”? Its index goes to the trash.`, {
      ok: "Delete",
      danger: true,
    }))
  )
    return false;
  try {
    await backend.DeleteKnowledgeBase(kb.id);
    await loadKnowledge();
    return true;
  } catch (e) {
    toast(errMsg(e), "error");
    return false;
  }
}

export function Knowledge() {
  const k = kn();
  const [kbShut, kbToggle] = useFold("kbs"),
    [skShut, skToggle] = useFold("skills");
  useEffect(() => {
    if (S.ws) {
      loadKnowledge();
      loadItemTags(true);
      backend
        .Libraries?.()
        .then((l) => ((S.knSkills = (l || []).filter((x) => x.kind === "skill")), update()))
        .catch(() => {});
    }
  }, [S.ws?.root]);
  if (!S.ws) return <NeedWorkspace what="knowledge" />;
  if (S.knView?.id) return <KBView />;
  if (S.knReview?.id) return <CondenseReview />;
  const tagged = (key) => !k.tag || itemTags(key).includes(k.tag);
  const kbs = (k.list || []).filter(
    (kb) => tagged(kbTagKey(kb.id)) && matchesQuery(k.q, [kbTexts(kb), tagTexts(kbTagKey(kb.id))]),
  );
  const skills = (S.knSkills || []).filter(
    (x) => tagged(skillTagKey(x)) && matchesQuery(k.q, [skillTexts(x), tagTexts(skillTagKey(x))]),
  );
  // a search or a tag shows every section's matches, folded or not
  const finding = !!(k.q.trim() || k.tag);
  const kbOpen = !kbShut || finding || !!k.edit,
    skOpen = !skShut || finding;
  const kbPg = knPage("kn-kbs", kbs, k.q + "|" + (k.tag || ""));
  const skPg = knPage("kn-skills", skills, k.q + "|" + (k.tag || ""));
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
          <span className="kn-head-actions">
            <button
              className="btn secondary"
              title="Bring knowledge bases, connectors and skills in from a zip exported by Flow Studio"
              onClick={() => openLibraryImport(loadKnowledge)}
            >
              <Icon.download /> Import…
            </button>
            <button
              className="btn secondary"
              title="Save knowledge bases, connectors and skills as one zip"
              onClick={() => openLibraryExport()}
            >
              <Icon.upload /> Export…
            </button>
          </span>
          <input
            type="search"
            className="hk-search kn-search"
            value={k.q}
            placeholder="Search knowledge bases, connectors and skills"
            aria-label="Search knowledge bases, connectors and skills"
            onChange={(e) => {
              k.q = e.target.value;
              update();
            }}
          />
        </header>
        <TagFilter
          value={k.tag}
          onChange={(t) => {
            k.tag = t;
            update();
          }}
        />

        <FileDrop
          className="kn-section"
          disabled={!!k.edit}
          label="Drop files to make a knowledge base of them"
          onFiles={dropNew}
        >
          <div className="kn-section-head">
            <FoldTitle shut={!kbOpen} toggle={kbToggle}>
              <Icon.book /> Knowledge bases{" "}
              {k.list &&
                (kbOpen ? (
                  countOf(kbs.length, k.list.length)
                ) : (
                  <span className="kn-count">{k.list.length}</span>
                ))}
            </FoldTitle>
            {/* empty and open: the empty state below has the button */}
            {!k.edit && !(kbOpen && k.list && !k.list.length) && (
              <button
                className="btn primary"
                onClick={() => ((k.edit = { name: "", desc: "", sources: [] }), update())}
              >
                <Icon.plus /> New knowledge base
              </button>
            )}
          </div>
          {/* an empty section is one line: what it is goes in the line's tooltip */}
          {kbOpen && !(k.list && !k.list.length) && (
            <p className="muted kn-section-desc">
              Project folders and files, web pages, or what a connector tool exports (Confluence, SharePoint,
              a database), indexed so the AI can search the documents and query the tables. Shared by every
              folder, in ~/.flowwright/library.
            </p>
          )}
          {k.edit && <Editor />}
          {!kbOpen ? null : k.list === null ? (
            <Skeleton rows={3} />
          ) : k.list.length && !kbs.length ? (
            <NoMatch q={k.q} tag={k.tag} what="knowledge bases" />
          ) : k.list.length ? (
            <>
              <div className="kn-cards">
                {kbPg.items.map((kb) => (
                  <article key={kb.id} className={"kn-card" + (cardOpen("kb:" + kb.id) ? " is-open" : "")}>
                    <CardHead k={"kb:" + kb.id} name={kb.name}>
                      {condensedOf(kb.id)?.running && <Badge>condensing…</Badge>}
                      {kb.indexed && k.changed?.includes(kb.id) ? (
                        <Badge
                          tone="warn"
                          title={`Files changed since it was indexed ${new Date(kb.indexed).toLocaleString()}: the AI does not see the changes yet. Index again reads only the changed files.`}
                        >
                          files changed
                        </Badge>
                      ) : kb.indexed ? (
                        <Badge tone="ok" title={new Date(kb.indexed).toLocaleString()}>
                          indexed {ago(kb.indexed)}
                        </Badge>
                      ) : (
                        <Badge tone="warn">not indexed</Badge>
                      )}
                    </CardHead>
                    {kb.desc && <p className="kn-card-desc">{kb.desc}</p>}
                    {cardOpen("kb:" + kb.id) && (
                      <>
                        <TagRow tagKey={kbTagKey(kb.id)} label={kb.name} />
                        <div className="kn-srcs">
                          {kb.sources.map((x, i) => {
                            const [I, l] = SRC[x.kind] || [Icon.file, x.kind];
                            return (
                              <span key={i} className="fi-src" title={srcTitle(l, x)}>
                                <I /> <span>{srcText(x)}</span>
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
                          </p>
                        )}
                        {kb.indexed && kb.stats.skipped?.length > 0 && (
                          <details
                            className={"kn-skipped" + (kb.stats.documents === 0 ? " is-empty" : "")}
                            open={kb.stats.documents === 0}
                          >
                            <summary>
                              <Icon.warn />{" "}
                              {kb.stats.documents === 0
                                ? "Nothing was indexed: what was left out, and why"
                                : "Left out, and why"}
                            </summary>
                            <ul>
                              {kb.stats.skipped.map((x, i) => (
                                <li key={i}>{x}</li>
                              ))}
                            </ul>
                          </details>
                        )}
                        <CondenseRow kb={kb} />
                        <div className="kn-card-acts">
                          {kb.indexed && !condensedOf(kb.id)?.running && !condensedDocs(kb.id) && (
                            <button
                              className="btn secondary btn-sm"
                              disabled={!!k.busy}
                              title="Have the AI rewrite its documents concisely, losing nothing, each section labelled business or technical"
                              onClick={() => startCondense(kb)}
                            >
                              <Icon.spark /> Condense…
                            </button>
                          )}
                          {kb.indexed ? (
                            <button
                              className="btn primary btn-sm"
                              disabled={!!k.busy}
                              title="Read its documents, edit them, review and publish them"
                              onClick={() => openKBView(kb.id)}
                            >
                              Open
                            </button>
                          ) : (
                            <button
                              className="btn primary btn-sm"
                              disabled={!!k.busy}
                              onClick={() => index(kb.id)}
                            >
                              {k.busy === kb.id ? (
                                <>
                                  <Spinner /> Indexing…
                                </>
                              ) : (
                                "Index now"
                              )}
                            </button>
                          )}
                          {k.busy === kb.id && kb.indexed && (
                            <span className="muted">
                              <Spinner /> Indexing…
                            </span>
                          )}
                          <Menu label={`More for ${kb.name}`} items={kbMenu(kb, !!k.busy)} />
                        </div>
                      </>
                    )}
                  </article>
                ))}
              </div>
              <KnPager pg={kbPg} noun="knowledge bases" />
            </>
          ) : (
            !k.edit && (
              <EmptyState
                compact
                icon={<Icon.book />}
                title="No knowledge bases yet"
                actions={[
                  [
                    "New knowledge base",
                    () => ((k.edit = { name: "", desc: "", sources: [] }), update()),
                    true,
                  ],
                ]}
              >
                Make one from your docs folder, a wiki export or a few web pages, and the AI can answer from
                them.
              </EmptyState>
            )
          )}
        </FileDrop>

        <Connectors q={k.q} finding={finding} />

        <section className="kn-section">
          <div className="kn-section-head">
            <FoldTitle shut={!skOpen} toggle={skToggle}>
              <Icon.spark /> Skills{" "}
              {skOpen ? (
                countOf(skills.length, (S.knSkills || []).length)
              ) : (
                <span className="kn-count">{(S.knSkills || []).length}</span>
              )}
            </FoldTitle>
            <span className="kn-head-actions">
              <button
                className="btn secondary"
                title="Copy skills from a GitHub repository into the project"
                onClick={() => openGitHubImport()}
              >
                <Icon.repo /> Import from GitHub…
              </button>
              <button className="btn secondary" onClick={() => ((S.view = "skills"), update())}>
                Manage skills
              </button>
            </span>
          </div>
          {skOpen && (
            <p className="muted kn-section-desc">
              Instructions agents follow: how to write, which conventions to keep, what to check. The
              project's skills and the ones your organisation publishes. Connect one to a conversation from
              the + menu.
            </p>
          )}
          {!skOpen ? null : (S.knSkills || []).length && !skills.length ? (
            <NoMatch q={k.q} tag={k.tag} what="skills" />
          ) : (S.knSkills || []).length ? (
            <>
              <div className="kn-cards">
                {skPg.items.map((x) => (
                  <article key={x.id || x.path} className="kn-card">
                    <div className="kn-card-top">
                      <b>{x.name}</b>
                      <Badge>{x.scope === "global" ? "organisation" : "project"}</Badge>
                    </div>
                    {x.note && <p className="kn-card-desc">{x.note}</p>}
                    <TagRow tagKey={skillTagKey(x)} label={x.name} />
                    <code className="inline-code" data-file={x.path}>
                      {x.path}
                    </code>
                  </article>
                ))}
              </div>
              <KnPager pg={skPg} noun="skills" />
            </>
          ) : (
            <EmptyState
              compact
              title="No skills yet"
              actions={[
                ["Manage skills", () => ((S.view = "skills"), update()), true],
                ["Import from GitHub…", () => openGitHubImport()],
              ]}
            />
          )}
        </section>
      </div>
    </section>
  );
}

// the approved project tools, connectors first
function projectTools() {
  return (S.ws?.extensions || [])
    .filter((t) => t.approved || /managed/.test(t.scope || ""))
    .sort(
      (a, b) =>
        (categoryOf(S.toolCats, b.name) === "connector") - (categoryOf(S.toolCats, a.name) === "connector"),
    );
}

// a tool to make a connector from, or to index: the Connect dialog next
function ToolPick({ intro, onPick }) {
  const tools = projectTools();
  return (
    <div className="kn-toolpick">
      <small className="muted">{intro}</small>
      {tools.length ? (
        tools.map((t) => (
          <button key={t.name} className="kn-tool" title={t.desc} onClick={() => onPick(t)}>
            <Icon.tool /> <b>{t.name}</b>
            <span className="muted">{t.desc}</span>
          </button>
        ))
      ) : (
        <EmptyState
          compact
          title="No approved tools yet"
          actions={[["Open Tools", () => ((S.view = "tools"), update()), true]]}
        >
          A connector runs one of the project's approved tools.
        </EmptyState>
      )}
    </div>
  );
}

// Connectors: a project tool with its configuration fixed; the AI decides
// only the query or the link each call
function Connectors({ q, finding }) {
  const [pick, setPick] = useState(false);
  const [shut, toggle] = useFold("connectors");
  useEffect(() => {
    if (S.ws && !S.ws.extensions) refreshExtensions();
    if (S.ws && !S.toolCats) loadToolCats();
  }, []);
  const list = S.connectors;
  const shown = (list || []).filter((c) => matchesQuery(q, connectorTexts(c)));
  const edit = (c) => openConnectTool(c.tool, { mode: "connector", connector: c, onDone: loadKnowledge });
  const open = !shut || finding || pick;
  const cnPg = knPage("kn-connectors", shown, q);
  return (
    <section className="kn-section">
      <div className="kn-section-head">
        <FoldTitle shut={!open} toggle={toggle}>
          <Icon.tool /> Connectors{" "}
          {list &&
            (open ? countOf(shown.length, list.length) : <span className="kn-count">{list.length}</span>)}
        </FoldTitle>
        {!(open && list && !list.length && !pick) && (
          <button className="btn primary" onClick={() => setPick(!pick)}>
            <Icon.plus /> New connector
          </button>
        )}
      </div>
      {open && !(list && !list.length) && (
        <p className="muted kn-section-desc">
          A live data source: a database (Postgres, Oracle, DuckDB), a web page, an API. Its configuration and
          credentials are set once; the AI decides only the query, the link or the search each time. Import
          one in Chats or on Flows › Start. Shared by every folder, in ~/.flowwright/library.
        </p>
      )}
      {pick && (
        <ToolPick
          intro="Pick the tool that reaches the data. Next, mark which parameters are configuration and which the AI decides."
          onPick={(t) => {
            setPick(false);
            openConnectTool(t.name, { mode: "connector", onDone: loadKnowledge });
          }}
        />
      )}
      {!open ? null : list === undefined ? (
        <Skeleton rows={2} />
      ) : list.length && !shown.length ? (
        <NoMatch q={q} what="connectors" />
      ) : list.length ? (
        <>
          <div className="kn-cards">
            {cnPg.items.map((c) => (
              <article key={c.id} className={"kn-card" + (cardOpen("cn:" + c.id) ? " is-open" : "")}>
                <CardHead k={"cn:" + c.id} name={c.name}>
                  <Badge title="The project tool it runs">{c.tool}</Badge>
                </CardHead>
                {c.desc && <p className="kn-card-desc">{c.desc}</p>}
                {cardOpen("cn:" + c.id) && (
                  <>
                    <div className="kn-srcs">
                      {Object.keys(c.fixed || {}).map((n) => (
                        <span key={n} className="fi-src" title={"Configuration: " + n + " = " + c.fixed[n]}>
                          <Icon.lock /> <span>{n}</span>
                        </span>
                      ))}
                      {(c.dynamic || []).map((n) => (
                        <span key={n} className="fi-src cn-dyn" title={"The AI decides " + n + " each call"}>
                          <Icon.spark /> <span>{n}</span>
                        </span>
                      ))}
                    </div>
                    <div className="kn-card-acts">
                      <UseInSpec kind="connectors" id={c.id} />
                      <button className="btn secondary btn-sm" onClick={() => edit(c)}>
                        Edit
                      </button>
                      <button
                        className="btn secondary btn-sm"
                        onClick={async () => {
                          if (
                            !(await confirmDialog(
                              `Delete the connector “${c.name}”? Conversations that imported it can no longer run it.`,
                              { ok: "Delete", danger: true },
                            ))
                          )
                            return;
                          try {
                            await backend.DeleteConnector(c.id);
                            await loadKnowledge();
                          } catch (e) {
                            toast(errMsg(e), "error");
                          }
                        }}
                      >
                        Delete
                      </button>
                      <button
                        className="btn secondary btn-sm"
                        title="Save it as a zip with the tool it runs (never its credentials)"
                        onClick={() => openLibraryExport({ connectors: [c.id] })}
                      >
                        <Icon.upload /> Export
                      </button>
                    </div>
                  </>
                )}
              </article>
            ))}
          </div>
          <KnPager pg={cnPg} noun="connectors" />
        </>
      ) : (
        !pick && (
          <EmptyState
            compact
            icon={<Icon.tool />}
            title="No connectors yet"
            actions={[["New connector", () => setPick(true), true]]}
          >
            Make one from a database or web tool, and a conversation can query it live.
          </EmptyState>
        )
      )}
    </section>
  );
}

// Editor: a knowledge base's name, what it holds, and its sources
// Editor: a knowledge base's name, description and sources. onSaved runs
// after it is saved (and indexed): Library › Personas uses it to add the
// new knowledge base to a persona.
export function Editor({ onSaved } = {}) {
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
  const save = async (andIndex) => {
    setSaving(true);
    try {
      const kb = await backend.SaveKnowledgeBase(e);
      k.edit = null;
      await loadKnowledge();
      if (andIndex) await index(kb.id);
      if (onSaved) await onSaved(kb);
    } catch (err) {
      toast(errMsg(err), "error");
    } finally {
      setSaving(false);
    }
  };
  return (
    // Esc cancels, as in the other editors (not while saving, nor when a
    // menu or dialog inside it takes the key first)
    <div
      className="kn-editor"
      onKeyDown={(ev) =>
        ev.key === "Escape" && !ev.defaultPrevented && !saving && ((k.edit = null), update())
      }
    >
      <div className="kn-editor-head">
        <b>{e.id ? "Edit " + e.name : "New knowledge base"}</b>
      </div>
      {e.id && condensedOf(e.id)?.docs?.some((d) => d.file) && (
        <p className="banner kn-edit-note">
          You are editing its name, description and sources: the original files it indexes. The condensed
          copies are made from them, so after changing sources or files, <b>Index</b> it, then{" "}
          <b>Condense again</b> (only changed parts are redone; copies you edited are kept unless you choose
          otherwise). To change a condensed copy itself (its sections, their order, or the whole page), use{" "}
          <b>Open</b> on its card, then the <b>Documents</b> tab.
        </p>
      )}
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
      <FileDrop
        className="field"
        label="Drop files to add them as sources"
        onFiles={async (files) => {
          // saved in the project, then indexed with the knowledge base
          for (const f of await saveDropped(files)) add("file", f.path);
        }}
      >
        <span>Sources</span>
        <div className="kn-srcs">
          {e.sources.map((x, i) => {
            const [I, l] = SRC[x.kind] || [Icon.file, x.kind];
            return (
              <span key={i} className="fi-src" title={srcTitle(l, x)}>
                <I /> <span>{srcText(x)}</span>
                <button aria-label={"Remove " + x.value} onClick={() => (e.sources.splice(i, 1), update())}>
                  <Icon.x />
                </button>
              </span>
            );
          })}
          {!e.sources.length && (
            <span className="muted">
              None yet: add a folder, a file, a web page, a GitHub link or a tool.
            </span>
          )}
        </div>
        <div className="kn-add">
          <button
            className="btn secondary btn-sm"
            onClick={() =>
              openFilePicker({
                onPick: add,
                title: "Add a folder or file",
                message:
                  "Its text files are indexed (docs, data, code, Word, Excel and PowerPoint); larger than 2 MB are left out.",
              })
            }
          >
            <Icon.folder /> From the project…
          </button>
          <button
            className="btn secondary btn-sm"
            title="A file anywhere on this computer: read each time the knowledge base is indexed"
            onClick={async () => {
              try {
                const p = await backend.PickKnowledgeFile();
                if (p) add("file", p);
              } catch (err) {
                toast(errMsg(err), "error");
              }
            }}
          >
            <Icon.file /> File on this computer…
          </button>
          <button
            className="btn secondary btn-sm"
            title="A folder anywhere on this computer: its files are read each time the knowledge base is indexed"
            onClick={async () => {
              try {
                const p = await backend.PickKnowledgeFolder();
                if (p) add("folder", p);
              } catch (err) {
                toast(errMsg(err), "error");
              }
            }}
          >
            <Icon.folder /> Folder on this computer…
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
          <button
            className="btn secondary btn-sm"
            title="A GitHub repository, a folder in it or one file: fetched again each time the knowledge base is indexed (a private one uses your git sign-in)"
            onClick={async () => {
              const u = (
                (await askText("Add from GitHub", {
                  message:
                    "A repository, a folder in it or one file. Its text files are fetched with git each time the knowledge base is indexed; a private repository uses your own git sign-in.",
                  placeholder: "https://github.com/owner/repo/tree/main/docs",
                  ok: "Add",
                })) || ""
              ).trim();
              if (!u) return;
              const g = parseGitHub(u);
              if (!g) return toast(`That is not a GitHub link: use ${GITHUB_HINT}.`, "error");
              add("github", g.link);
            }}
          >
            <Icon.repo /> GitHub…
          </button>
          <button className="btn secondary btn-sm" onClick={() => setToolPick(!toolPick)}>
            <Icon.tool /> Tool output…
          </button>
        </div>
        {toolPick && (
          <ToolPick
            intro="A connector's output is indexed each time the knowledge base is indexed: a Confluence space export, a SharePoint folder, a database query. Arguments use the tool's parameters."
            onPick={(t) => {
              // its parameters and credentials (the Connect dialog), kept with the knowledge base
              setToolPick(false);
              openConnectTool(t.name, { mode: "kb", onDone: ({ args }) => add("tool", t.name, args) });
            }}
          />
        )}
      </FileDrop>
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
