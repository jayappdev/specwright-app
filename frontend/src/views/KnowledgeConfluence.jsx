// Prepare a knowledge base for Confluence (core kbconfluence.go), in
// Knowledge › Open: the AI arranges its sections, each classified business
// or technical, into a page tree (a master index; business capabilities
// with their sub-capabilities and business entities under them; technical
// systems with their components), then writes each page. The person
// previews the pages, as people and as Confluence will see them, and saves
// them as a zip with a script that publishes them to Confluence Cloud.
//   ConfluencePanel     the panel: what it reads, the kinds, progress, the
//                       pages and their preview, Save as zip
//   onConfluenceEvent   a "kb.confluence" event: progress, or done
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon, Tabs } from "../ui.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { mdRender } from "../lib/markdown.js";
import { ago } from "../lib/time.js";
import { kindLabel, KINDS } from "./kbview.js";

const openConversation = (id) => import("./Playground.jsx").then((m) => m.openConversation(id));

// knowledge base id → { st, plan, kinds, page, doc, tab }
const cf = (id) =>
  ((S.confluence ||= {})[id] ||= { kinds: { business: true, technical: true }, tab: "page" });

export async function loadConfluence(id) {
  const c = cf(id);
  try {
    const [st, plan] = await Promise.all([backend.ConfluenceStatus(id), backend.PlanConfluence(id)]);
    Object.assign(c, { st, plan, err: "" });
    if (st?.kinds?.length)
      c.kinds = { business: st.kinds.includes("business"), technical: st.kinds.includes("technical") };
    if (!c.page && st?.tree?.pages?.length) openPage(id, "index");
  } catch (e) {
    c.err = errMsg(e);
  }
  update();
}

export function onConfluenceEvent(e) {
  if (!e.kb) return;
  const c = cf(e.kb);
  c.st = Object.assign(c.st || { kb: e.kb, tree: { pages: [] } }, {
    done: e.done,
    total: e.total,
    running: !!e.running,
    doing: e.summary || "",
    calls: e.calls ?? c.st?.calls,
    callsPlan: e.callsPlan ?? c.st?.callsPlan,
    conversation: e.conversation || c.st?.conversation,
    run: e.run || c.st?.run,
  });
  update();
  if (!e.running)
    backend
      .ConfluenceStatus(e.kb)
      .then((st) => {
        c.st = st;
        update();
        if (st?.tree?.pages?.length) openPage(e.kb, c.page || "index");
      })
      .catch(() => {});
}

async function openPage(id, page) {
  const c = cf(id);
  c.page = page;
  c.doc = null;
  update();
  try {
    const d = await backend.ConfluencePage(id, page);
    if (cf(id).page === page) c.doc = d;
  } catch (e) {
    if (cf(id).page === page) c.doc = { error: errMsg(e) };
  }
  update();
}

const kindsOf = (c) => Object.keys(KINDS).filter((k) => c.kinds[k]);

async function prepare(kb) {
  const c = cf(kb.id);
  const kinds = kindsOf(c);
  const p = c.plan || {};
  const n =
    (kinds.includes("business") ? p.business || 0 : 0) + (kinds.includes("technical") ? p.technical || 0 : 0);
  const ok = await confirmDialog(
    `The AI arranges its ${n} ${kinds.map((k) => KINDS[k].toLowerCase()).join(" and ")} section${n === 1 ? "" : "s"} into pages (one request), then writes each page from its sections (about one request a page), 3 at a time, with ` +
      (p.model ? `the agent's fast model (${p.model})` : "the agent and model in Settings") +
      ". Each page is checked against its sections, so no number, name, code or link is lost. " +
      (c.st?.tree?.pages?.length ? "Pages whose sections did not change are kept. " : "") +
      "Nothing is sent to Confluence: you save the pages as a zip and publish them yourself.",
    { title: `Prepare ${kb.name} for Confluence?`, ok: "Prepare pages" },
  );
  if (!ok) return;
  try {
    c.st = await backend.PrepareConfluence(kb.id, kinds);
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function saveZip(kb) {
  const c = cf(kb.id);
  if (c.st?.stale > 0) {
    const ok = await confirmDialog(
      `${staleText(c.st)} The zip would have them as they were. Prepare them again first to include your changes.`,
      { title: "Save the pages as they were?", ok: "Save them anyway" },
    );
    if (!ok) return;
  }
  try {
    const path = await backend.ExportConfluence(kb.id);
    if (path) {
      toast(`Saved ${path}. Its README says how to publish the pages to Confluence.`);
      c.st = await backend.ConfluenceStatus(kb.id);
      update();
    }
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// staleText: which prepared pages are older than their sections
const staleText = (st) =>
  st.replan
    ? "Sections were added, removed or renamed since these pages were prepared, so the pages are older than your knowledge base."
    : `${st.stale} of the pages ${st.stale === 1 ? "is" : "are"} older than the sections ${st.stale === 1 ? "it is" : "they are"} written from: you changed them since.`;

// the tree: the master index, then each top page with the pages under it
function treeRows(pages) {
  const rows = [];
  const walk = (p, depth) => {
    rows.push({ p, depth });
    pages.filter((q) => q.parent === p.id).forEach((q) => walk(q, depth + 1));
  };
  for (const k of Object.keys(KINDS))
    pages.filter((p) => !p.parent && p.kind === k).forEach((p) => walk(p, 1));
  return rows;
}

// the commands that publish the unzipped pages (the zip's README says the
// same); the token stays in your terminal
const PUBLISH = `export CONFLUENCE_EMAIL=you@your-company.com
export CONFLUENCE_API_TOKEN=<your API token>
node publish-to-confluence.mjs --site https://your-company.atlassian.net --space KEY --dry-run`;

function PublishSteps() {
  return (
    <div className="kconf-publish">
      <ol className="muted">
        <li>Create an API token: id.atlassian.com › Security › API tokens.</li>
        <li>
          Run these, with your email, token, site and space key.{" "}
          <code className="inline-code">--dry-run</code> shows what it would do; run it again without it to
          publish. Add <code className="inline-code">--parent "Knowledge"</code> to put the pages under a
          page. On Windows, set the two values with{" "}
          <code className="inline-code">$env:CONFLUENCE_EMAIL="…"</code>.
        </li>
      </ol>
      <pre className="kconf-cmd">{PUBLISH}</pre>
      <button
        className="btn secondary btn-sm"
        onClick={() =>
          navigator.clipboard
            ?.writeText(PUBLISH)
            .then(() => toast("Copied the commands."))
            .catch(() => toast("Could not copy: select the commands and copy them.", "error"))
        }
      >
        Copy the commands
      </button>
      <p className="muted">
        Publishing again updates the pages it made (labelled kb-managed) and never changes another page.
      </p>
    </div>
  );
}

export function ConfluencePanel({ kb }) {
  const c = cf(kb.id);
  const st = c.st;
  const pages = st?.tree?.pages || [];
  const running = !!st?.running;
  const kinds = kindsOf(c);
  const p = c.plan;
  return (
    <section className="kconf" aria-label="Prepare for Confluence">
      {c.err && <div className="banner error">{c.err}</div>}
      {st?.error && <div className="banner warn">{st.error}</div>}
      {!running && st?.stale > 0 && (
        <div className="banner warn">
          {staleText(st)} Prepare them again to write them from your latest sections; pages that did not
          change are kept.
        </div>
      )}
      <ol className="kconf-steps">
        <li className="kconf-step">
          <b>Choose what to publish</b>
          <fieldset className="kconf-kinds" disabled={running}>
            <legend className="sr-only">Pages to make</legend>
            {Object.entries(KINDS).map(([k, label]) => (
              <label key={k}>
                <input
                  type="checkbox"
                  checked={!!c.kinds[k]}
                  onChange={(e) => ((c.kinds[k] = e.target.checked), update())}
                />{" "}
                {label} pages
              </label>
            ))}
          </fieldset>
          {p && (
            <p className="muted">
              From {p.source === "condensed" ? "the condensed copies" : "the originals"}: {p.business}{" "}
              business and {p.technical} technical section{p.business + p.technical === 1 ? "" : "s"}.
              {p.source !== "condensed" &&
                " Condense it first for sections the AI has tidied and classified; the originals are classified by their words."}
              {p.oldFormat > 0 &&
                ` ${p.oldFormat} condensed document${p.oldFormat === 1 ? " is" : "s are"} in the old format: condense again to move ${p.oldFormat === 1 ? "it" : "them"} to the new one.`}
            </p>
          )}
          <details className="kconf-what">
            <summary>What pages it makes</summary>
            <p className="muted">
              A master index of every business capability and technical system; a page for each capability,
              with pages under it for its sub-capabilities and business entities and their rules as sections;
              a page for each system, with its components under it. Every page starts with its properties and
              an index of its sections, for people and for the AI.
            </p>
          </details>
        </li>
        <li className="kconf-step">
          <b>Prepare the pages</b>
          {running ? (
            <span className="kconf-run" aria-live="polite">
              <span className="spinner" />{" "}
              {st.total ? `Writing pages: ${st.done || 0} of ${st.total} done` : "Planning the pages"}
              {st.callsPlan > 0 && (
                <span className="muted">
                  {" "}
                  · AI request {Math.min((st.calls || 0) + 1, st.callsPlan)} of {st.callsPlan}
                </span>
              )}
              {(st.run || st.conversation) && (
                <button
                  className="btn secondary btn-sm"
                  title="Each page is one AI run in Ask AI: watch what the AI writes"
                  onClick={() => openConversation(st.run || st.conversation)}
                >
                  Watch in Ask AI
                </button>
              )}
              <button
                className="btn secondary btn-sm"
                onClick={() => backend.StopConfluence(kb.id).catch(() => {})}
              >
                Stop
              </button>
            </span>
          ) : (
            <div className="kconf-row">
              <button
                className={"btn btn-sm " + (pages.length && !st?.stale ? "secondary" : "primary")}
                disabled={!kinds.length || !p}
                onClick={() => prepare(kb)}
              >
                <Icon.spark /> {pages.length ? "Prepare again…" : "Prepare pages…"}
              </button>
              {pages.length > 0 && (
                <span className="muted">
                  {pages.length + 1} pages{st.finished ? `, prepared ${ago(st.finished)}` : ""}
                  {st.unplaced > 0
                    ? `. ${st.unplaced} section${st.unplaced === 1 ? "" : "s"} fit no page and went on an “Other” page`
                    : ""}
                  . Only changed pages are written again.
                </span>
              )}
            </div>
          )}
        </li>
        <li className="kconf-step">
          <b>Save them as a zip</b>
          <div className="kconf-row">
            <button
              className={
                "btn btn-sm " + (pages.length && !st?.stale && !st?.exported ? "primary" : "secondary")
              }
              disabled={!pages.length || running}
              onClick={() => saveZip(kb)}
            >
              <Icon.download /> Save as zip…
            </button>
            {st?.exported ? (
              <span className="muted">
                Last saved {ago(st.exportedAt)}: <code className="inline-code">{st.exported}</code>
                {st.finished && new Date(st.exportedAt) < new Date(st.finished)
                  ? ". The pages were prepared again after that: save it again to include them."
                  : ""}
              </span>
            ) : (
              <span className="muted">The pages, a manifest and a script that publishes them.</span>
            )}
          </div>
        </li>
        <li className="kconf-step">
          <b>Publish them to Confluence</b>{" "}
          <span className="muted">in a terminal, in the unzipped folder (Node.js 18 or later)</span>
          <PublishSteps />
        </li>
      </ol>
      {pages.length > 0 && (
        <>
          <div className="kconf-body">
            <nav className="kconf-tree" aria-label="Pages">
              <button
                className={"kconf-page" + (c.page === "index" ? " on" : "")}
                aria-current={c.page === "index" ? "true" : undefined}
                onClick={() => openPage(kb.id, "index")}
              >
                <Icon.book /> <span className="kconf-page-name">Knowledge index</span>
              </button>
              {treeRows(pages).map(({ p: pg, depth }) => (
                <button
                  key={pg.id}
                  className={"kconf-page" + (c.page === pg.id ? " on" : "")}
                  style={{ paddingLeft: 8 + depth * 14 }}
                  aria-current={c.page === pg.id ? "true" : undefined}
                  title={pg.purpose || pg.title}
                  onClick={() => openPage(kb.id, pg.id)}
                >
                  <span className="kconf-page-name">{pg.title}</span>
                  <span className={"kb-kind k-" + pg.kind}>{kindLabel(pg.kind, pg.type)}</span>
                  {(pg.missing?.length > 0 || pg.error) && (
                    <span
                      className="kconf-warn"
                      title={pg.error || "It may lack something from its sections"}
                    >
                      !
                    </span>
                  )}
                </button>
              ))}
            </nav>
            <article
              className="kconf-view"
              aria-live="polite"
              onClick={(e) => follow(e, kb.id)}
              onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && follow(e, kb.id)}
            >
              <PagePreview c={c} ids={new Set(pages.map((q) => q.id).concat("index"))} />
            </article>
          </div>
        </>
      )}
    </section>
  );
}

// pageLinks: links to other pages of the tree ("refunds.md") open that
// page here, not a file preview; links to a section ("#refund-rules") go
// to its heading
export const pageLinks = (html, ids) =>
  html
    .replace(/data-file="([^"]+)\.md"(?: title="[^"]*")?/g, (m, id) =>
      ids.has(id) ? `data-kbpage="${id}" title="Open this page"` : m,
    )
    .replace(
      /<a href="#([^"]+)">/g,
      (m, a) =>
        `<a class="file-link" role="link" tabindex="0" data-kbanchor="${a}" title="Go to this section">`,
    );

// anchor: a heading's link target, as the app writes them (kbskill.Anchor)
export const anchorOf = (t) =>
  String(t || "")
    .trim()
    .toLowerCase()
    .replace(/[ -]/g, "-")
    .replace(/[^\p{L}\p{N}_-]/gu, "");

function goToSection(root, a) {
  const h = [...root.querySelectorAll("h2, h3, h4")].find((x) => anchorOf(x.textContent) === a);
  h?.scrollIntoView({ block: "start" });
}

// follow: a link in a page, to another page or to one of its sections
function follow(e, id) {
  const pg = e.target.closest?.("[data-kbpage]"),
    a = e.target.closest?.("[data-kbanchor]");
  if (!pg && !a) return;
  e.preventDefault();
  if (pg) openPage(id, pg.dataset.kbpage);
  else goToSection(e.currentTarget, a.dataset.kbanchor);
}

function PagePreview({ c, ids }) {
  const d = c.doc;
  if (!c.page) return null;
  if (!d)
    return (
      <p className="muted">
        <span className="spinner" /> Loading…
      </p>
    );
  if (d.error) return <div className="banner error">{d.error}</div>;
  return (
    <>
      <div className="kconf-view-top">
        <Tabs
          className="seg kc-tabs"
          tabClass=""
          onClass="on"
          label="How to see the page"
          items={[
            { id: "page", label: "Page" },
            { id: "storage", label: "Confluence format" },
          ]}
          value={c.tab}
          onChange={(t) => ((c.tab = t), update())}
        />
        {d.kind && <span className={"kb-kind k-" + d.kind}>{kindLabel(d.kind, d.type)}</span>}
      </div>
      {d.missing?.length > 0 && (
        <div className="banner warn kc-missing">
          <b>In its sections but not found on the page:</b>
          <ul>
            {d.missing.map((m) => (
              <li key={m}>
                <code className="inline-code">{m}</code>
              </li>
            ))}
          </ul>
          <span className="muted">
            Check whether each matters, and prepare again or edit the page's file.
          </span>
        </div>
      )}
      {c.tab === "storage" ? (
        <>
          <p className="muted">What the publish script sends: Confluence's storage format.</p>
          <pre className="kconf-xml">{d.storage}</pre>
        </>
      ) : (
        <div
          className="rich md"
          dangerouslySetInnerHTML={{ __html: pageLinks(mdRender(d.markdown || ""), ids) }}
        />
      )}
    </>
  );
}
