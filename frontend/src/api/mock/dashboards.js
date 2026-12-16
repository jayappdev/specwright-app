// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// Dashboards in the browser preview: sample datasets (as if flows had
// published them) and the same tile views the Go backend makes
// (internal/dashboard/view.go), with their notes for missing, old or
// failed data.
import { clone, now } from "./util.js";
import { DECK_STYLES } from "../../builtins.generated.js";
import { resolvePicture, fillHTML, makeCard, statusOf, SAMPLE_FLOOR, SAMPLE_ROOMS } from "./picture.js";
import { narrow, wants, wantsText, choices } from "./filters.js";

// words and lowerFirst: textutil.Words and LowerFirst (an id in words; a
// title's first letter lowered unless it starts an acronym)
const words = (s) => {
  s = String(s || "").trim();
  if (!/\s/.test(s))
    s = s
      .split(/[-_.]+/)
      .filter(Boolean)
      .join(" ");
  return s.charAt(0).toUpperCase() + s.slice(1);
};
const lowerFirst = (s) => (/^.[A-Z]/.test(s) ? s : s.charAt(0).toLowerCase() + s.slice(1));

// a presentation style as a dashboard wears it (builtin.DashboardLook):
// the paper tone in the light theme, the deep tone in the dark one
const mix = (a, b, t) => {
  const p = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
  const [x, y] = [p(a), p(b)];
  return (
    "#" +
    x
      .map((v, i) =>
        Math.round(v + (y[i] - v) * t)
          .toString(16)
          .padStart(2, "0"),
      )
      .join("")
  );
};
const lum = (h) => {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(h.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
function lookCSS(d, custom) {
  const scope = `.db-styled[data-dash="${d.id}"]`,
    s = DECK_STYLES.find((x) => x.name === d.style);
  let css = "";
  if (d.style && !s) return { style: d.style, css: "", problem: `unknown style "${d.style}"` };
  if (s) {
    const c = s.colors,
      vars = (bg, surface, fg, muted, line, accent) =>
        `--db-bg:${bg};--surface:${surface};--fg:${fg};--muted:${muted};--border:${line};--mx-accent:${accent};--viz-1:${accent};--hover:${mix(surface, fg, 0.06)};--db-display:${s.display};--db-body:${s.body};` +
        (lum(bg) < 0.4
          ? "--warn:#d29922;--error:#f85149;--ok:#3fb950;"
          : "--warn:#9a6700;--error:#cf222e;--ok:#1a7f37;");
    css += `${scope}{${vars(c.paper, c.card, c.ink, c.soft, c.line, c.accent)}}`;
    css += `html[data-mode="dark"] ${scope}{${vars(c.deep, mix(c.deep, c["on-deep"], 0.07), c["on-deep"], c["on-deep-soft"], mix(c.deep, c["on-deep"], 0.18), c["accent-on-deep"])}}`;
  }
  if (custom)
    css += custom.replace(
      /(^|})\s*([^{}@]+)\{/g,
      (m, end, sel) =>
        end +
        sel
          .split(",")
          .map((x) => (/^\s*(body|html|:root)\s*$/.test(x) ? scope : scope + " " + x.trim()))
          .join(",") +
        "{",
    );
  return { style: d.style || "", css };
}
const cleanCSS = (css) => {
  const removed = [];
  const out = css
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(
      /@import[^;]*;?/gi,
      () => (removed.push("@import (the dashboard loads nothing from elsewhere)"), ""),
    )
    .replace(
      /url\(\s*['"]?(https?:|\/\/)[^)]*\)/gi,
      () => (removed.push("links to files outside the dashboard"), "none"),
    )
    .replace(
      /position\s*:\s*fixed/gi,
      () => (removed.push("position: fixed (made absolute, inside the dashboard)"), "position: absolute"),
    )
    .trim();
  return { css: out, removed: [...new Set(removed)] };
};
const CLASSES = [
  [".db-tile", "every tile"],
  [
    ".db-t-stat, .db-t-table, .db-t-chart, .db-t-text, .db-t-picture, .db-t-html, .db-t-card, .db-t-status",
    "tiles of one kind",
  ],
  ['[data-tile="t1"]', "one tile, by its id"],
  [".db-tile-head h3", "a tile's title"],
  [".db-stat-value", "a stat's number"],
  [".db-change", "a stat's change since the run before"],
  [".db-table th, .db-table td", "table headings and cells"],
  [".db-text", "a text tile's words"],
  [".db-note", "the line that says why data is missing or old"],
  [".db-pages", "the page tabs"],
];

const H = 3600e3;
const ago = (ms) => new Date(Date.now() - ms).toISOString();
const TEAMS = ["Payments", "Search", "Mobile", "Platform", "Data"];
const WORDS = [
  "Refund stuck",
  "Slow search on EU",
  "Crash on launch",
  "Wrong currency",
  "Export timeout",
  "Push not delivered",
];

function sampleData() {
  const rows = Array.from({ length: 58 }, (_, i) => ({
    id: "OPS-" + (400 + i * 3),
    title: WORDS[i % WORDS.length],
    team: TEAMS[(i * 7) % 5],
    age: ((i * 13) % 31) + 1,
    cost: ((i * 397) % 2400) + 50,
  }));
  const hist = (vals, hoursApart, base) =>
    vals.map((v, i) => ({
      value: v,
      at: ago((vals.length - 1 - i) * hoursApart * H + base),
      run: "run-" + i,
    }));
  return {
    flows: {
      "weekly-tickets": {
        name: "Weekly tickets",
        last: { state: "done", at: ago(2 * 60e3) },
        inputs: [{ name: "since", label: "Since", type: "text", value: "this week" }],
      },
      "ci-health": { name: "CI health", last: { state: "done", at: ago(40 * 60e3) } },
      "usage-rollup": {
        name: "Usage roll-up",
        last: { state: "failed", at: ago(30 * 60e3), error: "Fetch usage timed out" },
      },
      "sla-check": { name: "SLA check" },
      "office-sensors": { name: "Office sensors", last: { state: "done", at: ago(5 * 60e3) } },
    },
    sets: {
      "weekly-tickets/open-tickets": {
        step: "Open tickets",
        format: "rows",
        columns: ["id", "title", "team", "age", "cost"],
        records: hist([41, 44, 43, 47, 49, 52, 58], 24, 2 * 60e3).map((h, i, all) => ({
          ...h,
          rows: i === all.length - 1 ? rows : rows.slice(0, h.value),
        })),
      },
      "ci-health/pass-rate": {
        step: "Pass rate",
        format: "value",
        records: hist([97, 96, 98, 97, 95, 96], 24, 40 * 60e3),
      },
      "usage-rollup/spend": {
        step: "Spend",
        format: "value",
        records: hist([9.8, 11.2, 12.9, 14.2], 24, 26 * H),
        attempt: {
          run: "run-usage-9",
          at: ago(30 * 60e3),
          status: "failed",
          error: "Fetch usage timed out",
          stepTitle: "Fetch usage",
        },
      },
      "sla-check/breaches": { step: "Breaches", format: "rows", columns: ["ticket", "hours"], records: [] },
      "office-sensors/rooms": {
        step: "Read the sensors",
        format: "rows",
        columns: ["room", "name", "temp", "limit", "people", "x", "y"],
        records: [{ rows: SAMPLE_ROOMS, at: ago(5 * 60e3), run: "run-rooms-1", value: SAMPLE_ROOMS.length }],
      },
    },
  };
}

function sampleDashboard() {
  const b = (flow, dataset) => ({ flow, dataset });
  return {
    version: 1,
    id: "ops-this-week",
    name: "Ops this week",
    updated: now(),
    filters: [
      { id: "team", label: "Team", column: "team", kind: "many" },
      { id: "age", label: "Waiting at least (days)", column: "age", kind: "number", control: "slider" },
    ],
    alerts: [
      {
        id: "a1",
        name: "Too many open tickets",
        tile: "t1",
        when: "above",
        value: 50,
        severity: "warning",
        notify: true,
      },
      {
        id: "a2",
        tile: "t3",
        when: "above",
        value: 400,
        severity: "critical",
        notify: true,
        flow: "weekly-tickets",
      },
    ],
    quietHours: { from: "22:00", to: "07:00" },
    pages: [
      {
        id: "p1",
        title: "Overview",
        tiles: [
          {
            id: "t1",
            type: "stat",
            title: "Open tickets",
            w: 3,
            h: 2,
            data: b("weekly-tickets", "open-tickets"),
            rules: [{ when: "value > 50", status: "warning" }],
          },
          {
            id: "t2",
            type: "stat",
            title: "Builds passing (%)",
            w: 3,
            h: 2,
            data: b("ci-health", "pass-rate"),
          },
          {
            id: "t3",
            type: "stat",
            title: "AI spend this week ($)",
            w: 3,
            h: 2,
            data: b("usage-rollup", "spend"),
          },
          { id: "t4", type: "stat", title: "SLA breaches", w: 3, h: 2, data: b("sla-check", "breaches") },
          {
            id: "t5",
            type: "chart",
            chart: "bar",
            title: "Open tickets by team",
            w: 6,
            h: 4,
            by: "team",
            data: b("weekly-tickets", "open-tickets"),
            click: { do: "select", column: "team" },
          },
          {
            id: "t6",
            type: "table",
            title: "Open tickets",
            w: 6,
            h: 4,
            columns: ["id", "title", "team", "age"],
            data: b("weekly-tickets", "open-tickets"),
            follow: true,
            click: { do: "page", page: "p4", values: { id: "{{row.id}}" } },
          },
          {
            id: "t7",
            type: "chart",
            chart: "trend",
            title: "Open tickets over the last runs",
            w: 8,
            h: 3,
            data: b("weekly-tickets", "open-tickets"),
          },
          { id: "t8", type: "status", title: "Flows behind this page", w: 4, h: 3 },
        ],
      },
      {
        id: "p2",
        title: "Notes",
        tiles: [
          {
            id: "t9",
            type: "text",
            title: "This week",
            w: 12,
            h: 2,
            text: "**{{count}}** tickets are open; the oldest has waited **{{max.age}} days**.\n\nFirst in the list: {{row.id}} ({{row.title}}).",
            data: b("weekly-tickets", "open-tickets"),
          },
        ],
      },
      {
        id: "p3",
        title: "Floor 2",
        tiles: [
          {
            id: "t10",
            type: "picture",
            title: "Rooms on floor 2",
            w: 8,
            h: 6,
            asset: "floor-2.svg",
            data: b("office-sensors", "rooms"),
            layers: [
              {
                id: "l1",
                kind: "fill",
                name: "Room heat",
                shape: "{{row.room}}",
                click: { do: "card" },
                rules: [
                  { when: "temp > limit + 3", status: "critical" },
                  { when: "temp > limit", status: "warning" },
                  { when: "", status: "good" },
                ],
              },
              {
                id: "l2",
                kind: "label",
                name: "Temperature",
                x: "{{row.x}}",
                y: "{{row.y}}",
                text: "{{row.temp}} °C",
              },
            ],
          },
          {
            id: "t11",
            type: "card",
            title: "Room 201",
            w: 4,
            h: 3,
            heading: "{{row.name}}",
            fields: ["temp", "limit", "people"],
            data: b("office-sensors", "rooms"),
            rules: [{ when: "temp > limit", status: "warning" }],
          },
          {
            id: "t12",
            type: "html",
            title: "All rooms",
            w: 4,
            h: 3,
            html: "<ul>{{#each}}<li><b>{{row.name}}</b>: {{row.temp}} °C (limit {{row.limit}})</li>{{/each}}</ul>",
            data: b("office-sensors", "rooms"),
          },
        ],
      },
      {
        id: "p4",
        title: "Ticket",
        hidden: true,
        tiles: [
          {
            id: "t13",
            type: "card",
            title: "The ticket",
            w: 6,
            h: 3,
            heading: "{{row.id}}: {{row.title}}",
            data: b("weekly-tickets", "open-tickets"),
            rules: [{ when: "age > 20", status: "warning" }],
          },
          {
            id: "t14",
            type: "text",
            title: "What to do",
            w: 6,
            h: 3,
            text: "Waiting **{{row.age}} days** with {{row.team}}. Costs so far: ${{row.cost}}.",
            data: b("weekly-tickets", "open-tickets"),
          },
        ],
      },
    ],
  };
}

const MEASURE = /^(count|sum|avg|min|max)\(\s*([^()]*?)\s*\)$/;
const num = (v) => {
  if (typeof v === "number") return v;
  if (typeof v === "boolean") return v ? 1 : 0;
  const f = parseFloat(String(v ?? "").replace(/[$€£¥,%\s]/g, ""));
  return isFinite(f) ? f : null;
};
function measureRows(rows, expr) {
  const m = String(expr || "").match(MEASURE);
  if (!expr || m?.[1] === "count") return rows.length;
  if (!m) return rows[0]?.[expr];
  const vals = rows.map((r) => num(r[m[2]])).filter((x) => x != null);
  if (!vals.length) return m[1] === "sum" ? 0 : null;
  if (m[1] === "sum") return vals.reduce((a, b) => a + b, 0);
  if (m[1] === "avg") return vals.reduce((a, b) => a + b, 0) / vals.length;
  return m[1] === "min" ? Math.min(...vals) : Math.max(...vals);
}
const measure = (set, rec, expr) =>
  set.format === "value" && !expr ? rec.value : measureRows(rec.rows || [], expr);
export const fmtValue = (v) =>
  v == null ? "" : typeof v === "number" ? (Math.round(v * 100) / 100).toLocaleString("en-US") : String(v);
const agoText = (iso) => {
  const d = Date.now() - Date.parse(iso);
  if (d < 60e3) return "just now";
  if (d < H) return Math.floor(d / 60e3) + " min ago";
  if (d < 24 * H) return Math.floor(d / H) === 1 ? "an hour ago" : Math.floor(d / H) + " hours ago";
  if (d < 48 * H) return "yesterday";
  return Math.floor(d / 24 / H) + " days ago";
};
const whenText = (iso) => {
  const t = new Date(iso),
    d = Math.floor((new Date().setHours(0, 0, 0, 0) - new Date(iso).setHours(0, 0, 0, 0)) / 24 / H);
  const hm = t.toTimeString().slice(0, 5);
  return d === 0 ? "today " + hm : d === 1 ? "yesterday " + hm : t.toDateString().slice(0, 10);
};

function rowsPage(set, rec, cols, q) {
  const size = q.size > 0 && q.size <= 500 ? q.size : 25,
    columns = cols?.length ? cols : set.columns || [];
  let hits = rec?.rows || [];
  const words = String(q.search || "")
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean);
  if (words.length) {
    hits = hits.filter((r) => {
      const all = columns.map((c) => String(r[c] ?? "").toLowerCase()).join("\t");
      return words.every((w) => all.includes(w));
    });
  }
  if (q.sort) {
    hits = [...hits].sort((a, b) => {
      const x = num(a[q.sort]),
        y = num(b[q.sort]);
      const c = x != null && y != null ? x - y : String(a[q.sort]).localeCompare(String(b[q.sort]));
      return q.desc ? -c : c;
    });
  }
  const pages = Math.max(1, Math.ceil(hits.length / size)),
    page = Math.min(Math.max(q.page || 1, 1), pages);
  return {
    columns,
    rows: hits.slice((page - 1) * size, page * size).map((r) => columns.map((c) => fmtCell(r[c]))),
    total: hits.length,
    page,
    size,
  };
}
const fmtCell = (v) => (v == null ? "" : String(v));

const scheduleText = (s) =>
  s.mode === "weekly"
    ? `Every ${(s.days || []).join(", ")} at ${s.time}`
    : s.mode === "daily"
      ? `Every day at ${s.time}`
      : s.mode === "every"
        ? `Every ${s.every} ${s.unit}`
        : `Once at ${s.at}`;

function sampleAlertStates() {
  const ago = (h) => new Date(Date.now() - h * H).toISOString();
  return {
    a1: {
      firing: true,
      since: ago(5),
      checked: ago(1),
      value: "58",
      text: "Open tickets is 58, above 50.",
      history: [
        { at: ago(5), kind: "fired", text: "Open tickets is 58, above 50." },
        { at: ago(30), kind: "cleared", text: "Back to normal." },
        { at: ago(52), kind: "fired", text: "Open tickets is 61, above 50." },
      ],
    },
    a2: { firing: false, checked: ago(1), value: "312", history: [] },
  };
}

// alertName is what an alert is called: its name, or what it watches.
const alertName = (a, t) => {
  if (a.name) return a.name;
  const what = t?.title || "The tile";
  return {
    above: `${what} above ${a.value}`,
    below: `${what} below ${a.value}`,
    changes: `${what} changes by ${a.value}%`,
    matches: `${what}: rows where ${a.match}`,
    older: `${what} older than ${a.value} hours`,
  }[a.when];
};

export function dashboardMethods(db, persist) {
  db.dash ||= {
    data: sampleData(),
    boards: { "ops-this-week": sampleDashboard() },
    files: { "ops-this-week": { "floor-2.svg": "picture" } },
  };
  db.dash.alerts ||= { "ops-this-week": sampleAlertStates() };
  db.dash.notes ||= {
    "ops-this-week": [
      {
        id: "n1",
        tile: "t5",
        point: "Payments",
        text: "The card reader outage on Monday: most of these are duplicates.",
        author: "Sam Lee",
        at: new Date(Date.now() - 20 * H).toISOString(),
      },
    ],
  };
  db.dash.versions ||= {};
  // one earlier run of the sample dashboard, for its Runs list
  db.dash.runs ||= {
    "ops-this-week": [
      {
        id: "dr-20261215-090002-4c1e",
        at: new Date(Date.now() - 26 * H).toISOString(),
        why: "its schedule",
        status: "failed",
        flows: [
          { flow: "weekly-tickets", name: "Weekly tickets", run: "run-weekly-tickets-1", status: "done" },
          {
            flow: "usage-rollup",
            name: "Usage roll-up",
            run: "run-usage-rollup-1",
            status: "failed",
            error: "Fetch usage: the server answered 503",
          },
        ],
      },
    ],
  };
  db.dash.pins ||= [
    { dashboard: "ops-this-week", page: "p1", tile: "t1" },
    { dashboard: "ops-this-week", page: "p3" },
  ];
  const D = () => db.dash;
  // a line about what a save changed (dashboard.Changes, shorter)
  const changes = (a, b) => {
    if (!a) return "Made the dashboard.";
    const out = [];
    if (a.name !== b.name) out.push("Renamed to " + b.name);
    const pa = new Map(a.pages.map((p) => [p.id, p]));
    for (const p of b.pages)
      if (!pa.has(p.id)) out.push("New page " + p.title);
      else if (pa.get(p.id).title !== p.title) out.push(`Page ${pa.get(p.id).title} renamed to ${p.title}`);
    for (const p of a.pages) if (!b.pages.some((x) => x.id === p.id)) out.push("Removed the page " + p.title);
    const ta = new Map(a.pages.flatMap((p) => p.tiles).map((t) => [t.id, t])),
      tb = b.pages.flatMap((p) => p.tiles);
    for (const t of tb) {
      const o = ta.get(t.id);
      if (!o) out.push(`New ${t.type} tile ${t.title || ""}`.trim());
      else if (o.chart !== t.chart)
        out.push(`${t.title || "Chart"}: ${o.chart || "bar"} → ${t.chart || "bar"}`);
      else if (JSON.stringify(o) !== JSON.stringify(t)) out.push("Changed " + (t.title || t.type + " tile"));
    }
    for (const t of ta.values())
      if (!tb.some((x) => x.id === t.id)) out.push("Removed the tile " + (t.title || t.type));
    return out.length ? out.slice(0, 4).join("; ") + "." : "Saved with no changes.";
  };
  const keepVersion = (before, d, change) => {
    const list = ((D().versions ||= {})[d.id] ||= []);
    list.unshift({
      id: new Date().toISOString().replace(/[-:]/g, "").replace("T", "-").slice(0, 19) + "." + list.length,
      at: now(),
      change: change || changes(before, d),
      author: "You",
      dashboard: clone(d),
    });
    list.length = Math.min(list.length, 20);
  };
  const alertState = (id, alertID) => {
    const d = board(id);
    if (!(d.alerts || []).some((a) => a.id === alertID)) throw new Error("no such alert on this dashboard");
    D().alerts ||= {};
    D().alerts[id] ||= {};
    return (D().alerts[id][alertID] ||= { firing: false, history: [] });
  };
  const flowInfo = (id) => {
    // a flow of the project that has not published anything yet (made in
    // the Designer) still exists
    const f = D().data.flows[id] || (db.flows?.[id] && { name: db.flows[id].name });
    if (!f) return { id, name: id, exists: false };
    return {
      id,
      name: f.name,
      exists: true,
      lastRun: f.last ? "run-" + id : "",
      lastState: f.last?.state || "",
      lastAt: f.last?.at || "",
      lastError: f.last?.error || "",
    };
  };
  const view = (t, d = {}, scope = {}) => {
    const v = {
      id: t.id,
      type: t.type,
      title: t.title || "",
      w: t.w || 6,
      h: t.h || 2,
      state: "ok",
      chart: t.chart,
    };
    if (t.type === "status") {
      return v;
    }
    if (!t.data && t.type === "picture") {
      v.picture = resolvePicture(t, [], [], /\.svg$/i.test(t.asset || "") ? SAMPLE_FLOOR : "");
      return v;
    }
    if (!t.data && t.type === "html") return { ...v, html: fillHTML(t.html, [], t.rules) };
    if (!t.data)
      return { ...v, state: "waiting", note: "Pick a dataset for this tile.", tone: "info", action: "edit" };
    const fi = flowInfo(t.data.flow),
      set = D().data.sets[t.data.flow + "/" + t.data.dataset];
    Object.assign(v, { flow: fi.id, flowName: fi.name });
    if (!fi.exists)
      return {
        ...v,
        state: "waiting",
        tone: "error",
        action: "edit",
        note: `The flow "${t.data.flow}" is gone, so this tile has no data. Pick another dataset.`,
      };
    if (!set)
      return {
        ...v,
        state: "waiting",
        tone: "info",
        action: "run",
        note: `No data yet: ${fi.name} has not run.`,
      };
    // the results the filters' flow inputs ask for, each narrowed to the scope
    const want = wants(d.filters, scope, t.data.flow);
    const hist = [...set.records]
        .reverse()
        .filter((r) =>
          Object.entries(want).every(
            ([k, x]) => String(r.inputs?.[k] ?? "").toLowerCase() === x.toLowerCase(),
          ),
        )
        .map((r) =>
          r.rows ? { ...r, rows: narrow(d.filters, scope, t.follow, r.rows, set.columns || []) } : r,
        ),
      rec = hist[0],
      a = set.attempt;
    if (!rec && Object.keys(want).length)
      return {
        ...v,
        state: "waiting",
        tone: "info",
        action: "run",
        note: `No data for ${wantsText(d.filters, t.data.flow, want)} yet: ${fi.name} has not run for it.`,
      };
    if (!rec) {
      v.state = t.missing === "hide" ? "hidden" : "waiting";
      return a
        ? {
            ...v,
            note: "No data yet: the last run of " + fi.name + " failed.",
            tone: "warn",
            action: "open-run",
            actionRun: a.run,
          }
        : { ...v, note: `No data yet: ${fi.name} has not run.`, tone: "info", action: "run" };
    }
    Object.assign(v, { run: rec.run, at: rec.at, ago: agoText(rec.at) });
    const wrong = (need) =>
      Object.assign(v, {
        state: "waiting",
        tone: "error",
        action: "edit",
        note: `This dataset is ${{ rows: "a table", value: "one value", text: "text" }[set.format]}; ${need}.`,
      });
    if (t.type === "stat") {
      const val = measure(set, rec, t.value);
      v.value = fmtValue(val);
      v.status = statusOf(t.rules, { value: val });
      if (typeof num(val) === "number") {
        v.number = num(val);
        const prev = hist[1] && num(measure(set, hist[1], t.value));
        if (prev) v.change = (v.number - prev) / Math.abs(prev);
        if (prev) v.since = "since the run before";
        v.spark = hist
          .slice(0, 12)
          .reverse()
          .map((r) => num(measure(set, r, t.value)))
          .filter((x) => x != null);
      }
    } else if (t.type === "chart") {
      if (t.chart === "trend") {
        v.points = [...hist].reverse().map((r) => ({
          label: new Date(r.at).toDateString().slice(4, 10),
          value: num(measure(set, r, t.value)) ?? 0,
        }));
      } else if (set.format !== "rows") wrong("a bar, column or line chart needs a table (or choose Trend)");
      else {
        const by = t.by || set.columns[0],
          groups = new Map();
        for (const r of rec.rows)
          groups.set(String(r[by] ?? ""), [...(groups.get(String(r[by] ?? "")) || []), r]);
        v.points = [...groups].map(([label, rs]) => ({ label, value: num(measureRows(rs, t.value)) ?? 0 }));
      }
      if (v.state === "ok" && !v.points?.length)
        Object.assign(v, { state: "empty", note: t.empty || "Nothing to chart." });
    } else if (t.type === "table") {
      if (set.format !== "rows") wrong("a table tile needs rows");
      else {
        v.table = rowsPage(set, rec, t.columns, { page: 1, size: Math.max(5, Math.min((t.h || 2) * 4, 50)) });
        if (!v.table.total) Object.assign(v, { state: "empty", note: t.empty || "No rows." });
      }
    } else if (t.type === "picture" || t.type === "card" || t.type === "html") {
      const rows = rec.rows || (set.format === "value" ? [{ value: rec.value }] : []),
        cols = set.columns || ["value"];
      if (t.type === "picture") {
        v.picture = resolvePicture(t, rows, cols, /\.svg$/i.test(t.asset || "") ? SAMPLE_FLOOR : "");
        if (t.layers?.some((l) => l.click))
          v.picture.rows = rows.map((r) => Object.fromEntries(cols.map((c) => [c, String(r[c] ?? "")])));
        if (v.picture.missing?.length)
          Object.assign(v, {
            note: `${v.picture.missing.length} rows have no shape in the picture: ${v.picture.missing.join(", ")}`,
            tone: "warn",
          });
      } else if (t.type === "html") v.html = fillHTML(t.html, rows, t.rules);
      else if (!rows.length) Object.assign(v, { state: "empty", note: t.empty || "No rows." });
      else {
        v.card = makeCard(rows[0], cols, t.heading, t.fields, t.rules);
        if (t.click) v.card.row = Object.fromEntries(cols.map((c) => [c, String(rows[0][c] ?? "")]));
        v.status = v.card.status;
      }
    } else if (t.type === "text") {
      const rows = rec.rows || [];
      v.text = (t.text || (set.format === "value" ? fmtValue(rec.value) : rec.text || "")).replace(
        /\{\{\s*([\w.\- ]+?)\s*\}\}/g,
        (m, name) => {
          if (name === "count") return String(rows.length);
          if (name === "value") return fmtValue(measure(set, rec, ""));
          if (name === "at") return new Date(rec.at).toLocaleString();
          if (name.startsWith("row.")) return fmtCell(rows[0]?.[name.slice(4)]);
          const [fn, col] = name.split(".");
          if (["sum", "avg", "min", "max"].includes(fn)) return fmtValue(measureRows(rows, `${fn}(${col})`));
          return m;
        },
      );
    }
    if (a && a.run !== rec.run && Date.parse(a.at) > Date.parse(rec.at) && a.status !== "done") {
      Object.assign(v, {
        note: `From ${whenText(rec.at)}. The last run of ${fi.name} failed at ${a.stepTitle}: ${a.error}`,
        tone: "warn",
        action: "open-run",
        actionRun: a.run,
      });
      if (t.missing === "hide") v.state = "hidden";
      if (t.missing === "message")
        return { ...v, state: "waiting", value: "", points: undefined, table: undefined, text: "" };
    } else if (t.freshHours > 0 && Date.now() - Date.parse(rec.at) > t.freshHours * H) {
      Object.assign(v, {
        note: `${agoText(rec.at).replace(" ago", "")} old: ${fi.name} has not run since.`,
        tone: "warn",
        action: "run",
      });
    }
    return v;
  };
  const board = (id) => {
    const d = D().boards[id];
    if (!d) throw new Error(`no dashboard "${id}"`);
    return d;
  };
  // keepRun: a dashboard run for the flow runs it started (core recordRun),
  // newest first, the last 50; its id ("" when nothing started)
  const keepRun = (id, why, runs, page = "", tile = "") => {
    if (!runs.length) return "";
    const t = new Date(),
      rid =
        "dr-" +
        t.toISOString().slice(0, 19).replace(/[-:]/g, "").replace("T", "-") +
        "-" +
        Math.random().toString(16).slice(2, 6).padEnd(4, "0");
    const flows = runs.map((run) => {
      const f = Object.keys(D().data.flows).find((k) => run.startsWith("run-" + k + "-")) || "";
      return { flow: f, name: D().data.flows[f]?.name || f, run, status: "done" };
    });
    const list = ((D().runs ||= {})[id] ||= []);
    list.unshift({ id: rid, at: t.toISOString(), why, page, tile, status: "done", flows });
    list.splice(50);
    persist();
    return rid;
  };
  const normalize = (d) => {
    d.pages = d.pages?.length ? d.pages : [{ id: "p1", title: "Overview", tiles: [] }];
    let n = 0;
    const used = new Set(d.pages.flatMap((p) => p.tiles.map((t) => t.id)));
    for (const p of d.pages)
      for (const t of p.tiles) {
        if (!t.id) {
          while (used.has("t" + ++n));
          t.id = "t" + n;
          used.add(t.id);
        }
        if (![3, 4, 6, 8, 12].includes(t.w)) t.w = t.type === "stat" ? 3 : t.type === "status" ? 4 : 6;
        t.h = Math.min(Math.max(t.h || 1, 1), 8);
        if (t.type === "chart" && !t.chart) t.chart = "bar";
      }
    return d;
  };
  function pageView(d, page, scope = {}) {
    const id = d.id,
      p = d.pages.find((x) => x.id === page) || d.pages.find((x) => !x.hidden) || d.pages[0];
    const tiles = p.tiles.map((t) => {
      const v = view(t, d, scope);
      if (t.type === "status") {
        const ids = t.flows?.length
          ? t.flows
          : [...new Set(p.tiles.filter((x) => x.data).map((x) => x.data.flow))];
        v.flows = ids.map(flowInfo);
      }
      return v;
    });
    const states = D().alerts?.[id] || {},
      rank = { note: 1, warning: 2, critical: 3 };
    for (const a of d.alerts || []) {
      const st = states[a.id],
        v = tiles.find((t) => t.id === a.tile);
      if (!st?.firing || !v || (v.alert && rank[v.alert.severity] >= rank[a.severity])) continue;
      v.alert = {
        severity: a.severity,
        text: st.text,
        acked: !!st.acked,
        snoozed: !!st.snoozed && new Date(st.snoozed) > new Date(),
      };
    }
    const today = new Date().toISOString().slice(0, 10);
    for (const n of D().notes?.[id] || [])
      if (!n.until || n.until >= today) {
        const v = tiles.find((t) => t.id === n.tile);
        if (v) (v.notes ||= []).push(clone(n));
      }
    const behind = tiles.filter((t) => t.tone === "warn").length;
    return {
      dashboard: clone(d),
      page: { id: p.id, title: p.title, tiles },
      read: now(),
      summary: behind
        ? (behind === 1 ? "1 tile is" : behind + " tiles are") + " not from the newest run"
        : "",
      look: lookCSS(d, D().css?.[id] || ""),
      filters: choices(
        d.filters,
        scope,
        [
          ...new Set(
            d.pages
              .flatMap((x) => x.tiles)
              .filter((x) => x.data)
              .map((x) => x.data.flow + "/" + x.data.dataset),
          ),
        ]
          .map((k) => D().data.sets[k])
          .filter(Boolean),
      ),
      schedule: d.schedule
        ? {
            describe: (d.schedule.enabled ? "" : "Off: ") + scheduleText(d.schedule.schedule),
            nextRun: d.schedule.enabled ? new Date(Date.now() + 20 * H).toISOString() : "",
            runs: 0,
            missed: 0,
            upcoming: [],
          }
        : undefined,
    };
  }
  return {
    async Dashboards() {
      return Object.values(D().boards)
        .map((d) => ({
          id: d.id,
          name: d.name,
          pages: d.pages.length,
          tiles: d.pages.reduce((a, p) => a + p.tiles.length, 0),
          updated: d.updated,
        }))
        .sort((a, b) => a.name.localeCompare(b.name));
    },
    async LoadDashboard(id) {
      return clone(board(id));
    },
    async NewDashboard(name) {
      name = String(name || "").trim();
      if (!name) throw new Error("a dashboard needs a name");
      const base =
        name
          .toLowerCase()
          .replace(/[^a-z0-9]+/g, "-")
          .replace(/^-|-$/g, "") || "dashboard";
      let id = base;
      for (let i = 2; D().boards[id]; i++) id = base + "-" + i;
      D().boards[id] = {
        version: 1,
        id,
        name,
        pages: [{ id: "p1", title: "Overview", tiles: [] }],
        updated: now(),
      };
      keepVersion(null, D().boards[id]);
      persist();
      return clone(D().boards[id]);
    },
    async SaveDashboard(d) {
      if (!String(d.name || "").trim()) throw new Error("A dashboard needs a name.");
      for (const p of d.pages || [])
        for (const t of p.tiles || [])
          if (t.value && /\(/.test(t.value) && !MEASURE.test(t.value))
            throw new Error(
              `The tile "${t.title || t.type}": "${t.value}" is not a measure: use count(), sum(column), avg(column), min(column), max(column) or a column.`,
            );
      const saved = normalize({ ...clone(d), updated: now() });
      const before = D().boards[saved.id];
      D().boards[saved.id] = saved;
      keepVersion(before, saved);
      persist();
      return clone(saved);
    },
    async DeleteDashboard(id) {
      delete D().boards[id];
      delete D().notes?.[id];
      delete D().versions?.[id];
      D().pins = (D().pins || []).filter((p) => p.dashboard !== id);
      persist();
    },
    async DashboardView(id, page, scope) {
      return pageView(board(id), page, scope || {});
    },
    async DashboardPreview(d, page, scope) {
      return pageView(normalize(clone(d)), page, scope || {});
    },
    async DashboardRows(id, tile, q, scope) {
      const d = board(id),
        t = d.pages.flatMap((p) => p.tiles).find((x) => x.id === tile);
      if (!t?.data) throw new Error("no such table on this dashboard");
      const set = D().data.sets[t.data.flow + "/" + t.data.dataset],
        rec = set?.records.at(-1);
      const rows = narrow(d.filters, scope || {}, t.follow, rec?.rows || [], set?.columns || []);
      return rowsPage(set || {}, rec && { ...rec, rows }, t.columns, q || {});
    },
    async DashboardSnapshot(id, o = {}) {
      const d = board(id),
        format = o.format || "html";
      if (!["html", "pdf", "png"].includes(format))
        throw new Error(`a snapshot is html, pdf or png, not "${format}"`);
      const pages = d.pages.filter((p) => (o.pages?.length ? o.pages.includes(p.id) : !p.hidden));
      if (!pages.length) throw new Error("the snapshot has no pages");
      const rel = `.codegen/dashboards/snapshots/${id}-${new Date().toISOString().slice(0, 19).replace(/[T:]/g, "-")}.${format}`;
      const tiles = pages.flatMap((p) => p.tiles.map((t) => view(t, d, o.scope || {})));
      const esc = (s) =>
        String(s ?? "").replace(
          /[&<>"]/g,
          (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c],
        );
      db.files[rel] =
        `<!doctype html><meta charset="utf-8"><title>${esc(d.name)}</title><h1>${esc(d.name)}</h1>` +
        tiles
          .map((t) => `<section><h3>${esc(t.title)}</h3><p>${esc(t.value || t.note || "")}</p></section>`)
          .join("");
      persist();
      return rel;
    },
    async DraftSendFlow(id, plan = {}) {
      const d = board(id),
        format = plan.format || "pdf",
        channel = plan.channel || "desktop";
      if (!["desktop", "slack", "teams", "webhook"].includes(channel))
        throw new Error(`a message goes to desktop, slack, teams or webhook, not "${channel}"`);
      db.flows ||= {};
      const base = "send-" + id;
      let fid = base;
      for (let i = 2; db.flows[fid]; i++) fid = base + "-" + i;
      const args = { dashboard: id, format, output: "json" };
      if (plan.pages?.length) args.pages = plan.pages.join(", ");
      if (plan.filters) args.filters = plan.filters;
      const path = "{{snapshot.buffer_output.json.path}}";
      db.flows[fid] = {
        version: 1,
        id: fid,
        name: "Send " + d.name,
        description: "Sends a snapshot of the " + d.name + " dashboard.",
        inputs: [],
        context: { text: "", files: [] },
        skills: [],
        nodes: [
          { id: "start", type: "start", title: "Inputs", x: 40, y: 120 },
          {
            id: "snapshot",
            type: "tool",
            tool: "builtin:dashboard_snapshot",
            title: "Snapshot of " + d.name,
            x: 300,
            y: 120,
            args,
          },
          {
            id: "send",
            type: "tool",
            tool: "builtin:notify",
            title: "Send it",
            x: 560,
            y: 120,
            args: { channel, title: d.name, message: d.name + " as of today: " + path, link: path },
          },
        ],
        edges: [
          { from: "start", to: "snapshot" },
          { from: "snapshot", to: "send" },
        ],
        triggers: [
          {
            id: "weekly",
            kind: "schedule",
            name: "Every week",
            enabled: false,
            schedule: {
              mode: "weekly",
              days: plan.days?.length ? plan.days : ["mon"],
              time: plan.time || "08:00",
            },
          },
        ],
        updated: now(),
      };
      persist();
      return fid;
    },
    async DashboardVersions(id) {
      board(id);
      return (D().versions?.[id] || []).map(({ dashboard, ...v }) => v);
    },
    async RestoreDashboardVersion(id, version) {
      const before = board(id),
        v = (D().versions?.[id] || []).find((x) => x.id === version);
      if (!v) throw new Error(`no version "${version}"`);
      const d = { ...clone(v.dashboard), id, updated: now() };
      D().boards[id] = d;
      keepVersion(before, d, "Restored the version of " + new Date(v.at).toLocaleString() + ".");
      persist();
      return clone(d);
    },
    async DashboardNotes(id) {
      board(id);
      return clone(D().notes?.[id] || []);
    },
    async AddDashboardNote(id, n) {
      const d = board(id);
      const text = String(n.text || "").trim();
      if (!text) throw new Error("a note needs some words");
      if (!d.pages.some((p) => p.tiles.some((t) => t.id === n.tile)))
        throw new Error("the note is on a tile that is not there");
      const list = ((D().notes ||= {})[id] ||= []);
      let i = 1;
      while (list.some((x) => x.id === "n" + i)) i++;
      const note = { ...n, id: "n" + i, text, author: "You", at: now() };
      list.push(note);
      persist();
      return clone(note);
    },
    async RemoveDashboardNote(id, noteID) {
      const list = D().notes?.[id] || [];
      const i = list.findIndex((x) => x.id === noteID);
      if (i < 0) throw new Error("no such note");
      list.splice(i, 1);
      persist();
    },
    async DashboardPins() {
      return (D().pins || []).map((pin) => {
        const d = D().boards[pin.dashboard],
          p = d?.pages.find((x) => x.id === pin.page);
        const v = { pin, dashboardName: d?.name || pin.dashboard, pageTitle: p?.title || "" };
        if (!p) return { ...v, missing: true };
        const pv = pageView(d, p.id, {});
        if (!pin.tile)
          return {
            ...v,
            tiles: pv.page.tiles.length,
            summary: pv.summary,
            alerts: pv.page.tiles.filter((t) => t.alert && !t.alert.acked && !t.alert.snoozed).length,
          };
        const t = pv.page.tiles.find((x) => x.id === pin.tile);
        return t ? { ...v, tile: t } : { ...v, missing: true };
      });
    },
    async PinDashboard(pin) {
      const d = board(pin.dashboard);
      const p = d.pages.find((x) => x.id === pin.page);
      if (!p) throw new Error("the dashboard has no such page");
      if (pin.tile && !p.tiles.some((t) => t.id === pin.tile)) throw new Error("the page has no such tile");
      const pins = (D().pins ||= []);
      const same = (x) =>
        x.dashboard === pin.dashboard && x.page === pin.page && (x.tile || "") === (pin.tile || "");
      if (pins.some(same)) return;
      if (pins.length >= 24) throw new Error("Home holds at most 24 pins; unpin one first");
      pins.push({ dashboard: pin.dashboard, page: pin.page, ...(pin.tile ? { tile: pin.tile } : {}) });
      persist();
    },
    async UnpinDashboard(pin) {
      D().pins = (D().pins || []).filter(
        (x) => !(x.dashboard === pin.dashboard && x.page === pin.page && (x.tile || "") === (pin.tile || "")),
      );
      persist();
    },
    async DashboardFromFlow(flowID) {
      const f = db.flows?.[flowID];
      if (!f) throw new Error(`no flow "${flowID}"`);
      const pub = f.nodes.filter((n) => n.publish?.name);
      if (!pub.length)
        throw new Error(
          "no step of this flow publishes a dataset yet: in a step's Advanced settings, choose Publish as a dataset",
        );
      const d = await this.NewDashboard(f.name);
      const stats = [],
        rest = [];
      for (const n of pub) {
        // in words, as core/dashfromflow.go (textutil.Words)
        const title = words(n.publish.label || n.title || n.publish.name),
          data = { flow: flowID, dataset: n.publish.name },
          set = D().data.sets[flowID + "/" + n.publish.name];
        if (n.publish.format === "value") stats.push({ type: "stat", title, data, w: 3, h: 2 });
        else if (n.publish.format === "text") rest.push({ type: "text", title, data, w: 12, h: 3 });
        else {
          stats.push({
            type: "stat",
            title: "Number of " + lowerFirst(title),
            data,
            value: "count()",
            w: 3,
            h: 2,
          });
          const rows = set?.records?.at(-1)?.rows || [];
          const by = (set?.columns || []).find((c) => {
            const vals = new Set(rows.map((r) => r[c]));
            return (
              rows.every((r) => typeof r[c] === "string" && r[c]) &&
              vals.size >= 2 &&
              vals.size <= 12 &&
              vals.size < rows.length
            );
          });
          if (by)
            rest.push({
              type: "chart",
              chart: "bar",
              title: title + " by " + words(by).toLowerCase(),
              data,
              by,
              w: 6,
              h: 4,
            });
          rest.push({ type: "table", title, data, w: 12, h: 4 });
        }
      }
      d.description = "Made from the flow " + f.name + ".";
      d.pages[0].tiles = [...stats, { type: "status", title: "How the runs went", w: 3, h: 2 }, ...rest].map(
        (t, i) => ({ ...t, id: "t" + (i + 1) }),
      );
      return this.SaveDashboard(d);
    },
    async DashboardChatflow(id) {
      const d = board(id);
      const binds = [
        ...new Set(
          d.pages
            .flatMap((p) => p.tiles)
            .filter((t) => t.data)
            .map((t) => t.data.flow + "/" + t.data.dataset),
        ),
      ];
      if (!binds.length) throw new Error("the dashboard reads no data yet: add a tile with data first");
      db.flows ||= {};
      const fid = "ask-" + id;
      db.flows[fid] = {
        version: 1,
        id: fid,
        name: "Ask about " + d.name,
        description: "Answers questions from the data of the " + d.name + " dashboard.",
        tags: ["dashboard"],
        inputs: [
          {
            name: "filters",
            label: "Filters",
            type: "multiline",
            description: (d.filters || []).length
              ? "One a line, such as " +
                (d.filters[0].label || d.filters[0].id) +
                ": a value (several: a value, another). Empty: all the data. This dashboard's filters: " +
                d.filters.map((f) => f.label || f.id).join(", ")
              : "The dashboard has no filters: leave this empty",
          },
        ],
        context: { text: "", files: [] },
        skills: [],
        nodes: [
          { id: "start", type: "start", title: "Inputs", x: 40, y: 120 },
          ...binds.map((b, i) => ({
            id: "data_" + (i + 1),
            type: "tool",
            tool: "builtin:dashboard_data",
            title: b.split("/")[1],
            x: 300,
            y: 40 + 110 * i,
            args: { dashboard: id, dataset: b, filters: "{{inputs.filters}}" },
          })),
          {
            id: "chat",
            type: "chat",
            title: "Ask about " + d.name,
            x: 560,
            y: 120,
            instructions: "You answer questions about the " + d.name + " dashboard from its data only.",
            starters: ["What stands out this week?", "Which numbers changed the most since the run before?"],
          },
        ],
        edges: binds.flatMap((_, i) => [
          { from: "start", to: "data_" + (i + 1) },
          { from: "data_" + (i + 1), to: "chat" },
        ]),
        updated: now(),
      };
      persist();
      return fid;
    },
    // Describe it, scripted: a page from the datasets whose words the
    // description uses (the app asks the AI)
    async DescribeDashboard(prompt) {
      const ask = String(prompt || "")
        .toLowerCase()
        .trim();
      if (!ask) throw new Error("describe what the dashboard should show");
      await new Promise((r) => setTimeout(r, 900));
      const sets = Object.entries(D().data.sets);
      const words = ask.split(/[^a-z0-9]+/).filter((w) => w.length > 3);
      const hit = sets.filter(([k, s]) =>
        words.some((w) =>
          (k + " " + s.step + " " + (s.columns || []).join(" ")).toLowerCase().includes(w.replace(/s$/, "")),
        ),
      );
      const tiles = [];
      for (const [k, s] of hit.length ? hit : sets.slice(0, 2)) {
        const [flow, dataset] = k.split("/"),
          data = { flow, dataset };
        if (s.format === "value") tiles.push({ type: "stat", title: s.step, data, w: 3, h: 2 });
        else {
          tiles.push({ type: "stat", title: s.step, data, value: "count()", w: 3, h: 2 });
          const by = (s.columns || []).find((c) => /team|room|name|kind/.test(c));
          if (by)
            tiles.push({ type: "chart", chart: "bar", title: s.step + " by " + by, data, by, w: 6, h: 4 });
          tiles.push({ type: "table", title: s.step, data, w: 12, h: 4 });
        }
      }
      const notes =
        /build/.test(ask) && !hit.some(([k]) => k.startsWith("ci-"))
          ? ["Build status: no dataset gives it; the CI flow's last step could publish one."]
          : [];
      const d = await this.NewDashboard(ask.replace(/^./, (c) => c.toUpperCase()).slice(0, 40));
      d.pages[0].title = "Overview";
      d.pages[0].tiles = tiles.map((t, i) => ({ ...t, id: "t" + (i + 1) }));
      const saved = await this.SaveDashboard(d);
      return { dashboard: saved, notes, usage: { premiumRequests: 1 } };
    },
    async DashboardAlerts(id) {
      const d = board(id),
        states = D().alerts?.[id] || {};
      return (d.alerts || []).map((a) => {
        const t = d.pages.flatMap((p) => p.tiles).find((x) => x.id === a.tile),
          st = states[a.id] || { firing: false };
        return {
          alert: { ...a, name: alertName(a, t) },
          tileTitle: t?.title || a.tile,
          state: clone(st),
          snoozed: !!st.snoozed && new Date(st.snoozed) > new Date(),
        };
      });
    },
    async SnoozeDashboardAlert(id, alertID, minutes) {
      const st = alertState(id, alertID),
        at = now();
      if (minutes > 0) {
        st.snoozed = new Date(Date.now() + Math.min(minutes, 7 * 24 * 60) * 60000).toISOString();
        st.history = [
          { at, kind: "snoozed", text: "Snoozed until " + new Date(st.snoozed).toLocaleString() + "." },
          ...(st.history || []),
        ];
      } else {
        st.snoozed = "";
        st.history = [{ at, kind: "snoozed", text: "Snooze ended." }, ...(st.history || [])];
      }
      persist();
    },
    async AckDashboardAlert(id, alertID) {
      const st = alertState(id, alertID);
      if (st.firing && !st.acked) {
        st.acked = true;
        st.history = [{ at: now(), kind: "acknowledged", text: "Acknowledged." }, ...(st.history || [])];
        persist();
      }
    },
    async FlowAlertTriggers(flowID) {
      return Object.values(D().boards).flatMap((d) =>
        (d.alerts || [])
          .filter((a) => a.flow === flowID)
          .map((a) => ({
            dashboard: d.id,
            dashboardName: d.name,
            alert: a.id,
            name: alertName(
              a,
              d.pages.flatMap((p) => p.tiles).find((x) => x.id === a.tile),
            ),
            severity: a.severity,
          })),
      );
    },
    async DashboardRunPlan(id, page, tile, scope) {
      const d = board(id),
        ids = [
          ...new Set(
            d.pages
              .filter((p) => !page || p.id === page)
              .flatMap((p) => p.tiles)
              .filter((t) => t.data && (!tile || t.id === tile))
              .map((t) => t.data.flow),
          ),
        ];
      const flows = ids.map((f) => {
        const info = D().data.flows[f];
        if (!info) return { id: f, name: f, aiSteps: 0, skip: "the flow is gone" };
        const want = wants(d.filters, scope || {}, f);
        return {
          id: f,
          name: info.name,
          aiSteps: f === "usage-rollup" ? 0 : 1,
          inputs: (info.inputs || []).map((i) =>
            want[i.name] != null ? { ...i, value: want[i.name], locked: true } : { ...i },
          ),
        };
      });
      const go = flows.filter((f) => !f.skip),
        steps = go.reduce((a, f) => a + f.aiSteps, 0);
      return {
        flows,
        unit: steps ? "premium" : "",
        low: steps,
        high: steps,
        say: !go.length
          ? "No flow can start now."
          : `Runs ${go.length === 1 ? "1 flow" : go.length + " flows"}` +
            (steps
              ? ` with ${steps} AI step${steps === 1 ? "" : "s"}: about ${steps} premium request${steps === 1 ? "" : "s"}.`
              : " with no AI steps: no AI cost."),
      };
    },
    async DashboardRunAgain(id, page, tile, inputs) {
      const plan = await this.DashboardRunPlan(id, page, tile, {});
      const runs = plan.flows
        .filter((f) => !f.skip)
        .map((f) => {
          const set = Object.entries(D().data.sets).find(([k]) => k.startsWith(f.id + "/"))?.[1];
          const last = set?.records.at(-1);
          // the run's result, kept with the inputs it ran with
          if (last)
            set.records.push({ ...clone(last), at: now(), run: "run-" + Date.now(), inputs: inputs?.[f.id] });
          D().data.flows[f.id].last = { state: "done", at: now() };
          persist();
          return "run-" + f.id + "-" + Date.now();
        });
      return { id: keepRun(id, "Run again", runs, page, tile), runs };
    },
    // a dashboard's runs, newest first (core DashboardRuns)
    async DashboardRuns(id) {
      board(id);
      return clone((D().runs || {})[id] || []);
    },
    async DashboardRunFlow(id, flow, inputs) {
      const d = board(id);
      const named = d.pages
        .flatMap((p) => p.tiles)
        .some((t) => t.click?.flow === flow || t.layers?.some((l) => l.click?.flow === flow));
      if (!named) throw new Error(`no click on this dashboard runs "${flow}"`);
      if (D().data.flows[flow]) D().data.flows[flow].last = { state: "done", at: now() };
      const run = "run-" + flow + "-" + Date.now() + (inputs ? "" : "");
      keepRun(id, "a click", [run]);
      return run;
    },
    async LoadDashboardCSS(id) {
      board(id);
      return { css: D().css?.[id] || "", files: Object.keys(D().files?.[id] || {}), classes: CLASSES };
    },
    async SaveDashboardCSS(id, css) {
      board(id);
      const c = cleanCSS(css || "");
      (D().css ||= {})[id] = c.css;
      persist();
      return { ...c, files: Object.keys(D().files?.[id] || {}), classes: CLASSES };
    },
    async PickDashboardFile(id, kind) {
      board(id);
      // the browser preview has no file dialog: it takes in a sample file
      const files = (D().files ||= {})[id] || (D().files[id] = {});
      if (kind === "css") {
        const r = await this.SaveDashboardCSS(
          id,
          (D().css?.[id] || "") +
            "\n.db-tile { border-radius: 4px }\n.db-stat-value { letter-spacing: -0.02em }",
        );
        return { name: "custom.css", kind, removed: r.removed };
      }
      const name = kind === "font" ? "brand.woff2" : "floor-2.svg";
      files[name] = kind;
      persist();
      return kind === "picture"
        ? { name, kind, ids: ["room-201", "room-202", "room-203", "room-204", "server-room"] }
        : { name, kind };
    },
    async DashboardRunStale() {
      return [];
    },
    async Datasets() {
      return Object.entries(D().data.sets).map(([key, s]) => {
        const [flow, name] = key.split("/"),
          last = s.records.at(-1);
        return {
          flow,
          flowName: D().data.flows[flow]?.name || flow,
          name,
          step: name,
          stepTitle: s.step,
          format: s.format,
          at: last?.at || "",
          rows: last?.rows?.length || 0,
          columns: s.columns || [],
          numbers: (s.columns || []).filter(
            (c) =>
              last?.rows?.length && last.rows.every((r) => r[c] == null || r[c] === "" || num(r[c]) != null),
          ),
          value: s.format === "value" && last ? fmtValue(last.value) : "",
        };
      });
    },
  };
}
