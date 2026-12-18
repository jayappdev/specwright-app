// Flows › Dashboards: pages of tiles that show what flows found (the
// datasets their steps publish). The data is read again whenever a flow's
// run starts or ends (the "dashboard.data", "run.start" and "run.end"
// events bump S.dashTick), so an open dashboard follows its flows without
// polling. Edit works on a draft (dashboards/Editor.jsx).
import { useEffect } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg, featureOn } from "../store.js";
import { EmptyState, Icon, Menu, Tabs } from "../ui.jsx";
import { askText, askFields, confirmDialog } from "../Dialog.jsx";
import { openPreview } from "../FileLinks.jsx";
import { Modal } from "../ui.jsx";
import { Tile } from "./dashboards/Tiles.jsx";
import { Editor } from "./dashboards/Editor.jsx";
import { FilterBar, ActiveChips, emptyValue } from "./dashboards/Filters.jsx";
import { showFlowRun } from "./flowrun/model.jsx";
import { AlertsList, SnapshotDialog } from "./dashboards/Alerts.jsx";
import { VersionsDialog } from "./dashboards/Versions.jsx";
import { RunsDialog, askAIAbout } from "./dashboards/Runs.jsx";
import { openFlowInDesigner } from "./flows/model.jsx";
import { filterText } from "../lib/filterText.js";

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
    // what the dashboard is narrowed to (internal/dashboard Scope): the
    // filters' values (kept per dashboard, for you), the page's selection,
    // and the values a drill-down opened the page with
    scope: { values: {}, select: {}, match: {} },
    // values changed but not applied yet (a dashboard with an Apply button)
    waiting: null,
    // the pages a drill-down came from, for the way back
    trail: [],
    card: null,
  });

const filterKey = (id) => "fw.dashFilters." + id;
function loadScope(id) {
  let values = {};
  try {
    values = JSON.parse(localStorage.getItem(filterKey(id)) || "{}") || {};
  } catch {
    /* unreadable: start with no filters */
  }
  return { values, select: {}, match: {} };
}
function saveValues(id, values) {
  try {
    localStorage.setItem(filterKey(id), JSON.stringify(values));
  } catch {
    /* private mode: kept for this session only */
  }
}

export async function loadDashboards() {
  const d = st();
  try {
    d.list = await backend.Dashboards();
    if (!d.id && d.list.length) d.id = localStorage.getItem("fw.dashboard") || d.list[0].id;
    if (d.id && !d.list.some((x) => x.id === d.id)) d.id = d.list[0]?.id || "";
    if (d.id && d.scopeFor !== d.id) {
      d.scope = loadScope(d.id);
      d.scopeFor = d.id;
    }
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
    const v = await backend.DashboardView(d.id, d.page, d.scope);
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
  d.scope = loadScope(id);
  d.scopeFor = id;
  d.trail = [];
  d.waiting = null;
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
      const v = await backend.DashboardPreview(d.ed.draft, d.page, d.scope);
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

// Run again: starts the flows behind the dashboard (or one tile) in the
// background, once the person has seen what they are, what their AI steps
// may cost, and the inputs they run with (those the filters give are
// fixed; the others can be changed).
async function runAgain(tile = "") {
  const d = st();
  try {
    const plan = await backend.DashboardRunPlan(d.id, tile ? d.page : "", tile, d.scope);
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
    const fields = starting.flatMap((f) =>
      (f.inputs || []).map((i) => ({
        name: f.id + "::" + i.name,
        label: (starting.length > 1 ? f.name + " › " : "") + i.label,
        value: i.value,
        options: i.options,
        required: i.required,
        locked: i.locked,
        hint: i.locked ? "From the filter" : "",
      })),
    );
    const ok = starting.length === 1 ? "Run it" : "Run them";
    let inputs = null;
    if (fields.length) {
      const got = await askFields("Run the flows again?", { message: msg, ok, fields });
      if (!got) return;
      inputs = {};
      for (const [k, v] of Object.entries(got)) {
        const [flow, name] = k.split("::");
        (inputs[flow] ||= {})[name] = v;
      }
    } else if (!(await confirmDialog(msg, { title: "Run the flows again?", ok }))) return;
    const started = await backend.DashboardRunAgain(d.id, tile ? d.page : "", tile, inputs);
    const n = started.runs.length,
      dash = { id: d.id, name: d.view?.dashboard.name || d.id };
    toast(
      `Run ${started.id}: ${n === 1 ? "1 flow is" : n + " flows are"} running. Its runs are under ⋯ › Runs.`,
      "ok",
      started.id && featureOn("askai")
        ? { label: "Ask AI about it", run: () => askAIAbout(dash, started.id) }
        : null,
    );
    loadView();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// filters: applied as they change, or kept until Apply
function setFilter(id, v) {
  const d = st(),
    byButton = d.view?.dashboard.applyByButton && !d.ed;
  const values = { ...(byButton ? d.waiting || d.scope.values : d.scope.values) };
  if (v === undefined || emptyValue(v)) delete values[id];
  else values[id] = v;
  if (byButton) {
    d.waiting = values;
    return update();
  }
  applyValues(values);
}
function applyValues(values) {
  const d = st();
  d.scope = { ...d.scope, values };
  d.waiting = null;
  saveValues(d.id, values);
  if (d.ed) previewSoon();
  else loadView();
}

// fill a click's template ({{row.col}}) from the clicked row
const fillRow = (tpl, row) =>
  String(tpl || "").replace(/\{\{\s*row\.([^{}]+?)\s*\}\}/g, (m, c) => row?.[c.trim()] ?? "");

// a drill-down: what a click on a bar, a row, a card or a picture's layer
// does
async function drill(click, row, from) {
  const d = st();
  if (!click || d.ed) return;
  const col = click.column || Object.keys(row || {})[0];
  switch (click.do) {
    case "select": {
      const same = d.scope.select?.[col] === row?.[col];
      d.scope = { ...d.scope, select: same ? {} : { [col]: row?.[col] ?? "" } };
      return loadView();
    }
    case "filter": {
      const f = d.view?.dashboard.filters?.find((x) => x.id === click.filter);
      if (!f) return;
      const val = row?.[col] ?? "";
      return applyValues({ ...d.scope.values, [f.id]: f.kind === "many" ? { many: [val] } : { one: val } });
    }
    case "page": {
      const match = {};
      for (const [k, tpl] of Object.entries(click.values || {})) match[k] = fillRow(tpl, row);
      const pages = d.view?.dashboard.pages || [],
        here = pages.find((p) => p.id === d.page);
      d.trail = [...d.trail, { page: d.page, title: here?.title || "", scope: d.scope, from }];
      d.page = click.page;
      d.scope = { ...d.scope, select: {}, match };
      return loadView();
    }
    case "run": {
      const fields = Object.entries(click.values || {}).map(([k, tpl]) => ({
        name: k,
        label: k,
        value: fillRow(tpl, row),
      }));
      const got = fields.length
        ? await askFields(`Run ${click.flow}?`, {
            message: "It runs in the background with these inputs; the tiles update when it ends.",
            ok: "Run it",
            fields,
          })
        : (await confirmDialog(`Run ${click.flow} in the background?`, { ok: "Run it" })) && {};
      if (!got) return;
      try {
        const run = await backend.DashboardRunFlow(d.id, click.flow, got);
        toast("The flow is running.", "ok", { label: "Open the run", run: () => showFlowRun(run) });
      } catch (e) {
        toast(errMsg(e), "error");
      }
      return;
    }
    case "link": {
      const url = fillRow(click.url, row).trim();
      if (/^(flowrun|run):/i.test(url)) return showFlowRun(url.replace(/^[a-z]+:/i, ""));
      if (/^https?:\/\//i.test(url)) return backend.OpenURL(url).catch((e) => toast(errMsg(e), "error"));
      if (url) return openPreview(url);
      return;
    }
    case "card":
      d.card = { title: from || "", row };
      return update();
  }
}

function back(i) {
  const d = st(),
    to = d.trail[i];
  d.trail = d.trail.slice(0, i);
  d.page = to.page;
  d.scope = to.scope;
  loadView();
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

// makeDashboardFromFlow drafts a dashboard, without AI, from the datasets
// a flow's steps publish, and opens it (the AI Designer and a step's
// Publish setting offer it).
export async function makeDashboardFromFlow(flowID) {
  try {
    const d = await backend.DashboardFromFlow(flowID);
    st().id = "";
    await loadDashboards();
    showDashboard(d.id);
    toast(
      "Made the dashboard " +
        d.name +
        ". Its tiles fill in when the flow has run; choose Edit to change them.",
      "ok",
    );
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// showDashboard opens a dashboard (at a page) on the Dashboards screen: a
// notification of one of its alerts, and Home's pins, link here.
export function showDashboard(id, page = "") {
  S.view = "dashboards";
  if (st().id !== id || !st().view) open(id);
  if (page && st().page !== page) {
    st().page = page;
    st().trail = [];
    loadView();
  }
  update();
}

// renameTile: a tile's title is what you see first, so it can be changed
// where you read it, without opening Edit. Saved as a new version of the
// dashboard, as any edit is.
async function renameTile(t) {
  const title = await askText("Rename the tile", { value: t.title || "", label: "Title", ok: "Rename" });
  if (title == null || !title.trim() || title.trim() === t.title) return;
  try {
    const design = await backend.LoadDashboard(st().id);
    const tile = design.pages.flatMap((p) => p.tiles).find((x) => x.id === t.id);
    if (!tile) throw new Error("this tile is no longer on the dashboard");
    tile.title = title.trim();
    await backend.SaveDashboard(design);
    await loadView();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// Notes: a few words on a tile, or on one of a chart's points.
async function addNote(t) {
  const points = (t.points || []).map((p) => p.label);
  const vals = await askFields("A note on " + (t.title || "this tile"), {
    ok: "Add the note",
    fields: [
      { name: "text", label: "Note", multiline: true, required: true, placeholder: "The outage on Monday" },
      points.length && t.chart !== "trend"
        ? { name: "point", label: "About", options: points, empty: "The whole tile" }
        : null,
      { name: "until", label: "Show until (empty: until you remove it)", type: "date" },
    ].filter(Boolean),
  });
  if (!vals) return;
  try {
    await backend.AddDashboardNote(st().id, {
      tile: t.id,
      text: vals.text,
      point: vals.point || "",
      until: vals.until || "",
    });
    loadView();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function removeNote(n) {
  if (!(await confirmDialog(`Remove the note “${n.text.slice(0, 60)}”?`, { ok: "Remove", danger: true })))
    return;
  try {
    await backend.RemoveDashboardNote(st().id, n.id);
    loadView();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// Home pins: a tile, or the whole page.
async function pin(page, tile = "") {
  try {
    await backend.PinDashboard({ dashboard: st().id, page, tile });
    toast((tile ? "The tile" : "The page") + " is pinned to Home.", "ok");
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// Ask about it: a chat over the dashboard's data, with the filters on now.
async function askAboutIt() {
  const d = st();
  if (
    !(await confirmDialog(
      "Ask about it opens a chat that answers from this dashboard’s data, with the filters you have on now. It reads only. Each question uses AI and costs like any chat message.",
      { title: "Ask about " + (d.view?.dashboard.name || "it"), ok: "Open the chat" },
    ))
  )
    return;
  try {
    const fid = await backend.DashboardChatflow(d.id);
    const s = await backend.StartChatSession(fid, {
      filters: filterText(d.scope.values, d.view?.dashboard.filters),
    });
    const m = await import("./Chats.jsx");
    await m.openChatSession(s.flow, s.id);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// Describe it: the AI drafts a dashboard from the datasets that exist.
async function describeIt() {
  const vals = await askFields("Describe a dashboard", {
    message:
      "Say what it should show. The AI drafts it from the data your flows publish and says what is missing. It costs about one AI request.",
    ok: "Draft it",
    fields: [
      {
        name: "ask",
        label: "What it shows",
        multiline: true,
        required: true,
        placeholder: "This week’s tickets by team, the oldest five, and the build status",
      },
    ],
  });
  if (!vals) return;
  const d = st();
  d.drafting = true;
  update();
  try {
    const res = await backend.DescribeDashboard(vals.ask);
    await loadDashboards();
    open(res.dashboard.id);
    if (res.notes?.length) toast("Drafted. " + res.notes.join(" "), "info");
    else toast("Drafted. Check it, then change what you like in Edit.", "ok");
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    d.drafting = false;
    update();
  }
}

// Page tabs, with ‹ › to step through them (PgUp / PgDn too)
function Pages({ pages: all, page, onPick, editing }) {
  // a hidden page is opened by a click (it needs values); Edit shows it
  const pages = editing ? all : all.filter((p) => !p.hidden || p.id === page);
  if (pages.length < 2) return null;
  const i = Math.max(
    0,
    pages.findIndex((p) => p.id === page),
  );
  return (
    <nav className="db-pages" aria-label="Dashboard pages">
      <Tabs
        label="Dashboard pages"
        className="db-tabs"
        tabClass=""
        onClass="on"
        value={page}
        onChange={onPick}
        items={pages.map((p) => ({
          id: p.id,
          label: (
            <>
              {p.title}
              {p.hidden && editing ? <span className="muted"> (hidden)</span> : null}
            </>
          ),
        }))}
      />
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
    d.trail = [];
    d.scope = { ...d.scope, select: {}, match: {} };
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
          actions={[
            ["New dashboard…", newDashboard, true],
            ["Describe one…", describeIt],
          ]}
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

  const firing = tiles.filter((t) => t.alert && !t.alert.acked && !t.alert.snoozed).length;
  const side = dash?.filterBar === "left" && dash?.filters?.length > 0;
  const bar = (
    <FilterBar
      filters={dash?.filters}
      views={v?.filters}
      values={(!ed && d.waiting) || d.scope.values}
      onSet={setFilter}
      byButton={dash?.applyByButton && !ed}
      waiting={!!d.waiting}
      onApply={() => applyValues(d.waiting)}
      side={dash?.filterBar === "left"}
    />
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
                onClick={() => runAgain()}
                title="Run the flows behind the tiles, in the background (shows the cost first)"
              >
                <Icon.run /> Run again
              </button>
              {v?.dashboard.alerts?.length > 0 && (
                <button
                  className={"btn secondary" + (firing ? " db-alerts-btn firing" : "")}
                  onClick={() => ((d.alertsOpen = true), update())}
                  title="The dashboard’s alerts, what they found and when"
                >
                  Alerts{firing ? ` (${firing} on this page)` : ""}
                </button>
              )}
              {featureOn("chats") && (
                <button
                  className="btn secondary"
                  onClick={askAboutIt}
                  title="A chat that answers from this dashboard’s data (uses AI)"
                >
                  Ask about it
                </button>
              )}
              <button className="btn secondary" onClick={startEdit}>
                Edit
              </button>
              <Menu
                label="More for this dashboard"
                items={[
                  ["Snapshot or send…", () => ((d.snapOpen = true), update())],
                  ["Runs…", () => ((d.runsOpen = true), update())],
                  ["Versions…", () => ((d.versionsOpen = true), update())],
                  featureOn("askai") && [
                    "Ask AI to change it…",
                    () => askAIAbout({ id: d.id, name: v?.dashboard.name || d.id }),
                  ],
                  ["Pin this page to Home", () => pin(pageDesign?.id)],
                  ["New dashboard…", newDashboard],
                  ["Describe a new one…", describeIt, { disabled: !!d.drafting }],
                  ["Delete this dashboard", removeDashboard, { danger: true }],
                ].filter(Boolean)}
              />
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
      <Pages pages={pages} page={pageDesign?.id} onPick={pick} editing={!!ed} />
      {d.trail.length > 0 && !ed && (
        <nav className="db-trail" aria-label="Where you came from">
          {d.trail.map((x, i) => (
            <span key={i}>
              <button className="link" onClick={() => back(i)}>
                {x.title}
                {x.from ? ` (${x.from})` : ""}
              </button>{" "}
              ›{" "}
            </span>
          ))}
          <b>
            {pageDesign?.title}
            {Object.values(d.scope.match || {}).length ? " " + Object.values(d.scope.match).join(", ") : ""}
          </b>
        </nav>
      )}
      {!side && bar}
      <ActiveChips
        filters={dash?.filters}
        values={d.scope.values}
        select={d.scope.select}
        onClear={(id) => {
          const values = { ...d.scope.values };
          delete values[id];
          applyValues(values);
        }}
        onClearSelect={() => {
          d.scope = { ...d.scope, select: {} };
          loadView();
        }}
        onClearAll={() => {
          d.scope = { ...d.scope, select: {} };
          applyValues({});
        }}
      />
      {d.alertsOpen && v && (
        <AlertsList
          id={d.id}
          onClose={() => ((d.alertsOpen = false), loadView())}
          onEdit={() => {
            d.alertsOpen = false;
            startEdit();
          }}
        />
      )}
      {d.versionsOpen && v && (
        <VersionsDialog
          id={d.id}
          onClose={() => ((d.versionsOpen = false), update())}
          onRestored={() => {
            d.versionsOpen = false;
            loadDashboards().then(() => loadView());
          }}
        />
      )}
      {d.runsOpen && v && (
        <RunsDialog
          dash={{ id: d.id, name: v.dashboard.name }}
          onClose={() => ((d.runsOpen = false), update())}
        />
      )}
      {d.drafting && <p className="db-note">The AI is drafting your dashboard…</p>}
      {d.snapOpen && v && (
        <SnapshotDialog
          dash={v.dashboard}
          page={pageDesign?.id}
          scope={d.scope}
          onClose={() => ((d.snapOpen = false), update())}
          onSaved={(rel) => {
            d.snapOpen = false;
            update();
            toast("Snapshot saved: " + rel, "ok");
            openPreview(rel);
          }}
          onDrafted={(fid) => {
            d.snapOpen = false;
            toast("A flow that sends it is ready to check. Its schedule is off until you turn it on.", "ok");
            openFlowInDesigner(fid);
          }}
        />
      )}
      {d.card && (
        <Modal title={d.card.title || "Details"} onClose={() => ((d.card = null), update())}>
          <dl className="db-card-pop">
            {Object.entries(d.card.row || {}).map(([k, x]) => (
              <div key={k}>
                <dt>{k}</dt>
                <dd>{x}</dd>
              </div>
            ))}
          </dl>
        </Modal>
      )}
      <div className={"db-body" + (side ? " with-side" : "")}>
        {side && bar}
        <div className="db-grid">
          {tiles.map((t) => (
            <Tile
              key={t.id}
              t={t}
              tile={pageDesign.tiles.find((x) => x.id === t.id)}
              dashId={d.id}
              scope={d.scope}
              onDrill={ed ? undefined : (click, row) => drill(click, row, t.title)}
              onRun={ed ? undefined : () => runAgain(t.id)}
              onAlerts={ed ? undefined : () => ((d.alertsOpen = true), update())}
              onNote={ed || !t.id ? undefined : addNote}
              onRemoveNote={ed ? undefined : removeNote}
              onPin={ed ? undefined : (x) => pin(pageDesign.id, x.id)}
              onRename={ed || !t.id ? undefined : renameTile}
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
