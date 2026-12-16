// Flows › Dashboards: pages of tiles that show what flows found (the
// datasets their steps publish). The data is read again whenever a flow's
// run starts or ends (the "dashboard.data", "run.start" and "run.end"
// events bump S.dashTick), so an open dashboard follows its flows without
// polling. Edit works on a draft (dashboards/Editor.jsx).
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { EmptyState, Icon } from "../ui.jsx";
import { askText, confirmDialog } from "../Dialog.jsx";
import { openPreview } from "../FileLinks.jsx";
import { Tile } from "./dashboards/Tiles.jsx";
import { Editor } from "./dashboards/Editor.jsx";

const st = () =>
  (S.dash ||= {
    list: null,
    id: "",
    page: "",
    view: null,
    ed: null,
    datasets: [],
    loading: false,
    error: "",
  });

export async function loadDashboards() {
  const d = st();
  try {
    d.list = await backend.Dashboards();
    if (!d.id && d.list.length) d.id = localStorage.getItem("fw.dashboard") || d.list[0].id;
    if (d.id && !d.list.some((x) => x.id === d.id)) d.id = d.list[0]?.id || "";
  } catch (e) {
    d.list = [];
    d.error = errMsg(e);
  }
  update();
  if (d.id) loadView();
}

let seq = 0;
async function loadView() {
  const d = st(),
    my = ++seq;
  if (!d.id) return;
  d.loading = true;
  update();
  try {
    const v = await backend.DashboardView(d.id, d.page);
    if (my !== seq) return;
    d.view = v;
    d.page = v.page.id;
    d.error = "";
    runStaleOnce(d.id);
  } catch (e) {
    if (my === seq) d.error = errMsg(e);
  } finally {
    if (my === seq) d.loading = false;
    update();
  }
}

function open(id) {
  const d = st();
  d.id = id;
  d.page = "";
  d.view = null;
  d.ed = null;
  try {
    localStorage.setItem("fw.dashboard", id);
  } catch {
    /* private mode: it is only remembered for this session */
  }
  loadView();
}

async function newDashboard() {
  const name = await askText("New dashboard", { label: "Name", placeholder: "Ops this week", ok: "Create" });
  if (!name) return;
  try {
    const made = await backend.NewDashboard(name);
    await loadDashboards();
    open(made.id);
    startEdit();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// the editor's draft with its data now, a moment after each change
let previewTimer = 0,
  previewSeq = 0;
function previewSoon() {
  clearTimeout(previewTimer);
  previewTimer = setTimeout(async () => {
    const d = st(),
      my = ++previewSeq;
    if (!d.ed) return;
    try {
      const v = await backend.DashboardPreview(d.ed.draft, d.page);
      if (my !== previewSeq || !d.ed) return;
      d.view = { ...v, dashboard: d.view?.dashboard || v.dashboard };
      d.ed.error = "";
    } catch (e) {
      if (d.ed) d.ed.error = errMsg(e);
    }
    update();
  }, 250);
}

async function startEdit() {
  const d = st();
  try {
    const [draft, datasets, css, styles] = await Promise.all([
      backend.LoadDashboard(d.id),
      backend.Datasets(),
      backend.LoadDashboardCSS(d.id).catch(() => null),
      backend.PresentationStyles().catch(() => null),
    ]);
    d.datasets = datasets;
    d.ed = {
      draft,
      sel: "",
      dirty: false,
      saving: false,
      error: "",
      css: css ? { text: css.css, files: css.files, classes: css.classes, dirty: false } : null,
      styles: styles?.styles || [],
    };
    previewSoon();
  } catch (e) {
    toast(errMsg(e), "error");
  }
  update();
}

async function saveEdit() {
  const d = st(),
    ed = d.ed;
  ed.saving = true;
  ed.error = "";
  update();
  try {
    ed.draft = await backend.SaveDashboard(ed.draft);
    let removed = [];
    if (ed.css && ed.css.dirty) {
      const r = await backend.SaveDashboardCSS(ed.draft.id, ed.css.text);
      ed.css = { ...ed.css, text: r.css, dirty: false, files: r.files };
      removed = r.removed || [];
    }
    ed.dirty = false;
    toast(
      removed.length ? "Dashboard saved. Taken out of your CSS: " + removed.join("; ") : "Dashboard saved",
      removed.length ? "info" : "ok",
    );
    loadDashboards(); // the name in the list, and the tiles as saved
  } catch (e) {
    ed.error = errMsg(e);
  } finally {
    ed.saving = false;
    update();
  }
}

async function stopEdit() {
  const d = st();
  if (
    d.ed?.dirty &&
    !(await confirmDialog("Discard your changes to this dashboard?", { ok: "Discard", danger: true }))
  )
    return;
  d.ed = null;
  update();
  loadView();
}

async function removeDashboard() {
  const d = st(),
    name = d.view?.dashboard.name || d.id;
  if (
    !(await confirmDialog(`Delete the dashboard “${name}”? Its flows and their data stay.`, {
      ok: "Delete",
      danger: true,
    }))
  )
    return;
  try {
    await backend.DeleteDashboard(d.id);
    d.id = "";
    d.view = null;
    await loadDashboards();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// Run again: starts the flows behind the dashboard in the background, once
// the person has seen what they are and what their AI steps may cost.
async function runAgain() {
  const d = st();
  try {
    const plan = await backend.DashboardRunPlan(d.id, "", "");
    const skipped = plan.flows.filter((f) => f.skip).map((f) => `${f.name}: not run, ${f.skip}.`);
    const starting = plan.flows.filter((f) => !f.skip);
    if (!starting.length) return toast([plan.say, ...skipped].join(" "), "info");
    const msg = [
      plan.say,
      "",
      ...starting.map(
        (f) => `• ${f.name}${f.aiSteps ? ` (${f.aiSteps} AI step${f.aiSteps === 1 ? "" : "s"})` : ""}`,
      ),
      ...(skipped.length ? ["", ...skipped] : []),
      "",
      "They run in the background; the tiles update as each one ends.",
    ].join("\n");
    if (
      !(await confirmDialog(msg, {
        title: "Run the flows again?",
        ok: starting.length === 1 ? "Run it" : "Run them",
      }))
    )
      return;
    const runs = await backend.DashboardRunAgain(d.id, "", "");
    toast(runs.length === 1 ? "1 flow is running." : `${runs.length} flows are running.`, "ok");
    loadView();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// as a dashboard opens: the flows of old tiles run, if it says so
const staleChecked = new Set();
function runStaleOnce(id) {
  if (staleChecked.has(id)) return;
  staleChecked.add(id);
  backend
    .DashboardRunStale(id)
    .then((runs) => {
      if (runs?.length)
        toast(
          `Some tiles were old: ${runs.length === 1 ? "1 flow is" : runs.length + " flows are"} running to update them.`,
          "info",
        );
    })
    .catch(() => {});
}

const timeText = (t) =>
  t ? new Date(t).toLocaleString([], { weekday: "short", hour: "2-digit", minute: "2-digit" }) : "";

async function snapshot() {
  try {
    const rel = await backend.DashboardSnapshot(st().id);
    toast("Snapshot saved: " + rel, "ok");
    openPreview(rel);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// Page tabs, with ‹ › to step through them (PgUp / PgDn too)
function Pages({ pages, page, onPick }) {
  if (pages.length < 2) return null;
  const i = Math.max(
    0,
    pages.findIndex((p) => p.id === page),
  );
  return (
    <nav className="db-pages" aria-label="Dashboard pages">
      <div role="tablist">
        {pages.map((p) => (
          <button
            key={p.id}
            role="tab"
            aria-selected={p.id === page}
            className={p.id === page ? "on" : ""}
            onClick={() => onPick(p.id)}
          >
            {p.title}
          </button>
        ))}
      </div>
      <span className="db-pager">
        <button
          className="link"
          aria-label="Previous page"
          disabled={i === 0}
          onClick={() => onPick(pages[i - 1].id)}
        >
          ‹
        </button>
        {i + 1} of {pages.length}
        <button
          className="link"
          aria-label="Next page"
          disabled={i === pages.length - 1}
          onClick={() => onPick(pages[i + 1].id)}
        >
          ›
        </button>
      </span>
    </nav>
  );
}

export function Dashboards() {
  const d = st();
  useEffect(() => {
    if (d.list == null) loadDashboards();
  }, []);
  // a flow's run started or ended, or published data: read again
  useEffect(() => {
    if (S.dashTick && d.id && !d.ed) loadView();
  }, [S.dashTick]);
  // a wall screen: read again every few minutes
  const every = d.view?.dashboard.refresh?.every || 0;
  useEffect(() => {
    if (!every) return;
    const h = setInterval(() => {
      if (!st().ed) loadView();
    }, every * 60e3);
    return () => clearInterval(h);
  }, [every, d.id]);
  useEffect(() => {
    const onKey = (e) => {
      const pages = d.ed ? d.ed.draft.pages : d.view?.dashboard.pages;
      if (
        !pages ||
        pages.length < 2 ||
        !/^Page(Up|Down)$/.test(e.key) ||
        /INPUT|TEXTAREA|SELECT/.test(e.target.tagName)
      )
        return;
      const i = pages.findIndex((p) => p.id === d.page),
        j = Math.min(pages.length - 1, Math.max(0, i + (e.key === "PageDown" ? 1 : -1)));
      if (j !== i) pick(pages[j].id);
      e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
  const pick = (page) => {
    d.page = page;
    if (d.ed) {
      d.ed.sel = "";
      previewSoon();
    } else loadView();
    update();
  };

  if (d.list == null) return <section className="view mx-view db-view" aria-busy="true" />;
  if (!d.list.length)
    return (
      <section className="view mx-view db-view">
        <EmptyState
          icon={<Icon.metrics />}
          title="No dashboards yet"
          actions={[["New dashboard…", newDashboard, true]]}
        >
          A dashboard shows what your flows found: numbers, tables, charts and notes, on pages. First let a
          flow step publish its result as a dataset (in the step’s Advanced settings), then make a dashboard
          and add tiles for it.
        </EmptyState>
      </section>
    );

  const v = d.view,
    ed = d.ed,
    dash = ed ? ed.draft : v?.dashboard,
    pages = dash?.pages || [],
    pageDesign = pages.find((p) => p.id === d.page) || pages[0],
    views = new Map((v?.page.tiles || []).map((t) => [t.id, t]));
  // the tiles in the order of the design; in Edit, tiles not saved yet show
  // as placeholders until Save
  const tiles = (pageDesign?.tiles || []).map((t) =>
    views.get(t.id)
      ? { ...views.get(t.id), title: t.title, w: t.w, h: t.h }
      : {
          id: t.id,
          type: t.type,
          title: t.title,
          w: t.w || 6,
          h: t.h || 2,
          state: "waiting",
          note: "Reading its data…",
          tone: "info",
        },
  );

  return (
    <section
      className={"view mx-view db-view db-styled" + (ed ? " editing" : "")}
      data-dash={d.id}
      data-style={v?.look?.style || undefined}
    >
      {v?.look?.css ? <style>{v.look.css}</style> : null}
      <header className="db-head">
        <select aria-label="Dashboard" value={d.id} onChange={(e) => open(e.target.value)} disabled={!!ed}>
          {d.list.map((x) => (
            <option key={x.id} value={x.id}>
              {x.name}
            </option>
          ))}
        </select>
        <span className="muted db-read" role="status">
          {d.loading
            ? "Reading…"
            : v
              ? "Read " + new Date(v.read).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })
              : ""}
          {v?.summary && !ed ? <b className="db-behind"> · {v.summary}</b> : null}
          {v?.schedule && !ed ? (
            <span title={v.schedule.lastError || ""}>
              {" "}
              · Runs its flows {v.schedule.describe.replace(/^./, (c) => c.toLowerCase())}
              {v.schedule.nextRun ? ", next " + timeText(v.schedule.nextRun) : ""}
              {v.schedule.lastError ? " ▲" : ""}
            </span>
          ) : null}
        </span>
        <span className="db-head-acts">
          {!ed && (
            <>
              <button
                className="btn secondary"
                onClick={loadView}
                title="Read the newest data again (free: no flow runs)"
              >
                <Icon.refresh /> Read again
              </button>
              <button
                className="btn secondary"
                onClick={runAgain}
                title="Run the flows behind the tiles, in the background (shows the cost first)"
              >
                <Icon.run /> Run again
              </button>
              <button
                className="btn secondary"
                onClick={snapshot}
                title="Save the whole dashboard as one HTML file, to keep or send"
              >
                Snapshot
              </button>
              <button className="btn secondary" onClick={startEdit}>
                Edit
              </button>
              <button className="btn secondary" onClick={newDashboard}>
                <Icon.plus /> New
              </button>
              <button className="link danger" onClick={removeDashboard}>
                Delete
              </button>
            </>
          )}
        </span>
      </header>
      {d.error && <p className="db-note error">{d.error}</p>}
      {v?.look?.problem && !d.error && (
        <p className="db-note warn">
          The style could not be used ({v.look.problem}); the dashboard follows the app’s theme.
        </p>
      )}
      <Pages pages={pages} page={pageDesign?.id} onPick={pick} />
      <div className="db-body">
        <div className="db-grid">
          {tiles.map((t) => (
            <Tile
              key={t.id}
              t={t}
              tile={pageDesign.tiles.find((x) => x.id === t.id)}
              dashId={d.id}
              selected={ed?.sel === t.id}
              onSelect={
                ed
                  ? (id) => {
                      ed.sel = id;
                      update();
                    }
                  : undefined
              }
              onPlace={
                ed && ed.sel === t.id && t.type === "picture"
                  ? (x, y) => {
                      const design = pageDesign.tiles.find((x2) => x2.id === t.id);
                      design.layers ||= [];
                      design.layers.push({ kind: "pin", x: String(x), y: String(y), text: "" });
                      ed.dirty = true;
                      ed.layerOpen = design.layers.length - 1;
                      update();
                      previewSoon();
                    }
                  : undefined
              }
              onEdit={
                ed
                  ? undefined
                  : () =>
                      startEdit().then(() => {
                        if (st().ed) st().ed.sel = t.id;
                        update();
                      })
              }
            />
          ))}
          {!tiles.length && (
            <div className="db-empty-page muted">
              {ed
                ? "Add a tile from the panel on the right."
                : "This page has no tiles yet. Choose Edit to add some."}
            </div>
          )}
        </div>
        {ed && (
          <Editor
            ed={ed}
            page={pageDesign?.id}
            datasets={d.datasets}
            view={views.get(ed.sel)}
            onSave={saveEdit}
            onCancel={stopEdit}
            onChange={previewSoon}
          />
        )}
      </div>
    </section>
  );
}
