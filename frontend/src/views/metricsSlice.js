// Slicing Activity › Metrics' rows (core metricsrows.go): filter them,
// bucket them by time, split them by a dimension, total and compare them.
// Pure functions, so the screen and its tests agree.

// cachedOn: fn's answers kept per rows list and arguments. A list of rows
// never changes once loaded (a new load is a new list, and applyFilters
// gives the same list back for the same filters), and the screen redraws
// on every app event: with 20,000 rows each redraw took ~85 ms.
const answers = new WeakMap();
export function cachedOn(fn, name) {
  return (rows, ...args) => {
    if (!Array.isArray(rows)) return fn(rows, ...args);
    let m = answers.get(rows);
    if (!m) answers.set(rows, (m = new Map()));
    const k = name + "\0" + JSON.stringify(args);
    if (!m.has(k)) m.set(k, fn(rows, ...args));
    return m.get(k);
  };
}

// The dimensions a row can be split or filtered by.
export const DIMENSIONS = [
  ["source", "Where"],
  ["model", "Model"],
  ["agent", "Agent"],
  ["project", "Project"],
  ["name", "Flow, chat or workflow"],
  ["state", "Outcome"],
];
export const dimLabel = (d) => DIMENSIONS.find(([k]) => k === d)?.[1] || d;

// where the AI was used, in a fixed order (core ailedger.go)
export const SOURCES = [
  ["workflow", "Spec workflow"],
  ["ask", "Ask AI and Flows › Start"],
  ["flows", "Flow runs"],
  ["chats", "Chats"],
  ["designer", "Flow designer"],
  ["memory", "Chat memory"],
  ["tools", "Tools and scripts"],
];
const SOURCE_NAME = Object.fromEntries(SOURCES);
const STATE_NAME = { done: "Done", failed: "Failed", stopped: "Stopped", rejected: "Rejected" };

// valueOf: a row's value for a dimension, as shown
export function valueOf(row, dim) {
  const v = row[dim];
  if (dim === "source") return SOURCE_NAME[v] || v || "Other";
  if (dim === "state") return STATE_NAME[v] || (v ? v[0].toUpperCase() + v.slice(1) : "Unknown");
  if (dim === "model") return v || "Default model";
  return v || "(none)";
}

// The measures: how a row counts.
export const MEASURES = {
  uses: { label: "AI uses", unit: "uses", get: () => 1, integer: true },
  tokens: { label: "Tokens", unit: "tokens", get: (r) => (r.in || 0) + (r.out || 0), integer: true },
  cost: { label: "Cost", unit: "USD", get: (r) => r.cost || 0, money: true },
  premium: { label: "Premium requests", unit: "requests", get: (r) => r.premium || 0, integer: true },
  calls: { label: "Model calls", unit: "calls", get: (r) => r.calls || 0, integer: true },
  tools: { label: "Tool runs", unit: "runs", get: (r) => r.tools || 0, integer: true },
  hours: { label: "Hours saved", unit: "h", get: (r) => r.hours || 0 },
  minutes: { label: "Time running", unit: "min", get: (r) => (r.ms || 0) / 60000 },
};

// fmtValue: a measure's value, compact
export function fmtValue(measure, v) {
  const m = MEASURES[measure] || {};
  if (m.money) return "$" + (v >= 100 ? Math.round(v).toLocaleString() : v.toFixed(v < 1 && v > 0 ? 3 : 2));
  if (measure === "hours") return (v >= 100 ? Math.round(v).toLocaleString() : v.toFixed(1)) + " h";
  if (measure === "minutes") return (v >= 100 ? Math.round(v).toLocaleString() : v.toFixed(1)) + " min";
  const a = Math.abs(v);
  if (a >= 1e6) return (v / 1e6).toFixed(1).replace(/\.0$/, "") + "M";
  if (a >= 1e4) return Math.round(v / 1e3) + "K";
  return Math.round(v).toLocaleString();
}

// applyFilters: the rows whose values are among the chosen ones, for every
// dimension with a choice (none chosen: all)
function applyFiltersNow(rows, filters = {}) {
  const active = Object.entries(filters).filter(([, vs]) => vs?.length);
  if (!active.length) return rows;
  return rows.filter((r) => active.every(([d, vs]) => vs.includes(valueOf(r, d))));
}

// choices: every value of a dimension in the rows, most used first
function choicesNow(rows, dim) {
  const n = new Map();
  for (const r of rows) {
    const v = valueOf(r, dim);
    n.set(v, (n.get(v) || 0) + 1);
  }
  if (dim === "source") return SOURCES.map(([, l]) => l).filter((l) => n.has(l));
  return [...n.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([v]) => v);
}

// sum: a measure over rows
const sumNow = (rows, measure) => rows.reduce((a, r) => a + MEASURES[measure].get(r), 0);

// unitFor: hours up to 2 days, days up to 62 days, weeks after
export function unitFor(from, to) {
  const span = to - from;
  return span <= 2 * 864e5 ? "hour" : span <= 62 * 864e5 ? "day" : "week";
}

// startOf: the local start of the hour, day or week (Monday) t falls in
export function startOf(t, unit) {
  const d = new Date(t);
  if (unit === "hour") {
    d.setMinutes(0, 0, 0);
    return d.getTime();
  }
  d.setHours(0, 0, 0, 0);
  if (unit === "week") d.setDate(d.getDate() - ((d.getDay() + 6) % 7));
  return d.getTime();
}

const next = (t, unit) => {
  const d = new Date(t);
  if (unit === "hour") d.setHours(d.getHours() + 1);
  else d.setDate(d.getDate() + (unit === "week" ? 7 : 1));
  return d.getTime();
};

// buckets: the periods from..to, empty ones included (at most 400)
export function buckets(from, to, unit) {
  const out = [];
  for (let t = startOf(from, unit); t <= to && out.length < 400; t = next(t, unit)) {
    const d = new Date(t);
    const short =
      unit === "hour"
        ? d.toLocaleTimeString([], { hour: "numeric" })
        : d.toLocaleDateString([], { month: "short", day: "numeric" });
    const label =
      unit === "hour"
        ? d.toLocaleString([], { weekday: "short", hour: "numeric", minute: "2-digit" })
        : unit === "week"
          ? "Week of " + short
          : d.toLocaleDateString([], { weekday: "short", month: "short", day: "numeric" });
    out.push({ key: t, short, label });
  }
  return out;
}

// span: the window the rows cover: the range's ends, else the rows' own
export function span(rows, range, now = Date.now()) {
  const ts = rows.map((r) => Date.parse(r.at));
  const from = range.from ? Date.parse(range.from) : ts.length ? Math.min(...ts) : now - 7 * 864e5;
  const to = range.to ? Math.min(Date.parse(range.to), now) : now;
  return { from, to };
}

// series: the measure per period, split by dim into the top n values (the
// rest as "Other"). keys keep the order of the totals, largest first.
function seriesNow(rows, dim, measure, periods, unit, n = 6) {
  const get = MEASURES[measure].get;
  const tot = new Map();
  for (const r of rows) {
    const k = dim ? valueOf(r, dim) : MEASURES[measure].label;
    tot.set(k, (tot.get(k) || 0) + get(r));
  }
  let keys = [...tot.entries()].sort((a, b) => b[1] - a[1]).map(([k]) => k);
  const other = keys.length > n;
  if (other) keys = [...keys.slice(0, n - 1), "Other"];
  const shown = new Set(keys);
  const idx = new Map(periods.map((p, i) => [p.key, i]));
  const vals = periods.map(() => Object.fromEntries(keys.map((k) => [k, 0])));
  for (const r of rows) {
    const i = idx.get(startOf(Date.parse(r.at), unit));
    if (i === undefined) continue;
    let k = dim ? valueOf(r, dim) : MEASURES[measure].label;
    if (!shown.has(k)) k = "Other";
    vals[i][k] += get(r);
  }
  return { keys, points: periods.map((p, i) => ({ ...p, values: vals[i] })) };
}

// pivot: one line per value of dim, every measure, sorted by measure
function pivotNow(rows, dim, measure) {
  const g = new Map();
  for (const r of rows) {
    const k = valueOf(r, dim);
    if (!g.has(k)) g.set(k, []);
    g.get(k).push(r);
  }
  const total = sum(rows, measure) || 0;
  return [...g.entries()]
    .map(([key, rs]) => {
      const line = { key, rows: rs.length, failed: rs.filter((r) => r.state && r.state !== "done").length };
      for (const m of Object.keys(MEASURES)) line[m] = sum(rs, m);
      line.share = total ? line[measure] / total : 0;
      return line;
    })
    .sort((a, b) => b[measure] - a[measure] || a.key.localeCompare(b.key));
}

// heat: the measure by local weekday (Monday first) and hour
function heatNow(rows, measure) {
  const grid = Array.from({ length: 7 }, () => Array(24).fill(0));
  for (const r of rows) {
    const d = new Date(r.at);
    grid[(d.getDay() + 6) % 7][d.getHours()] += MEASURES[measure].get(r);
  }
  return grid;
}

// delta: the change from prev to cur, as a fraction (null: nothing to compare)
export function delta(cur, prev) {
  if (prev == null || !(prev > 0)) return null;
  return (cur - prev) / prev;
}

// previous: the window of the same length just before the range (none for
// an unbounded start)
export function previous(range, now = Date.now()) {
  if (!range.from) return null;
  const from = Date.parse(range.from),
    to = range.to ? Date.parse(range.to) : now;
  return { from: new Date(from - (to - from)).toISOString(), to: new Date(from).toISOString() };
}

// successRate: done over finished uses (null when none)
function successRateNow(rows) {
  const fin = rows.filter((r) => r.state);
  return fin.length ? fin.filter((r) => r.state === "done").length / fin.length : null;
}

// colorSlots: a stable colour slot per value, by the value's total over all
// rows (unfiltered), so a filter never repaints what is left. Sources keep
// their fixed order.
function colorSlotsNow(allRows, dim, measure, slots = 8) {
  if (dim === "source") return Object.fromEntries(SOURCES.map(([, l], i) => [l, i % slots]));
  const tot = new Map();
  for (const r of allRows) {
    const k = valueOf(r, dim);
    tot.set(k, (tot.get(k) || 0) + MEASURES[measure].get(r));
  }
  const keys = [...tot.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([k]) => k);
  return Object.fromEntries(keys.slice(0, slots - 1).map((k, i) => [k, i]));
}

// unpackRows: the rows from MetricsRowsPacked (core metricsrows.go
// PackedRows) as MetricsRows' objects, less what only the CSV export uses
// (it reads MetricsRows). A text column holds indexes into dict; "at" is
// seconds after the row before (the first after base). 20,000 rows cross
// into the window as ~1 MB rather than ~10 MB.
export function unpackRows(p) {
  if (Array.isArray(p)) return p; // MetricsRows' rows already
  if (!p?.rows) return [];
  const cols = p.cols || [],
    text = new Set(p.text || []),
    dict = p.dict || [];
  const kind = cols.map((c) => (c === "at" ? 2 : text.has(c) ? 1 : 0));
  let at = p.base || 0;
  return p.rows.map((r) => {
    const o = {};
    for (let i = 0; i < cols.length; i++) {
      const v = r[i];
      if (kind[i] === 2) {
        at += v;
        o.at = new Date(at * 1000).toISOString().replace(".000Z", "Z");
      } else o[cols[i]] = kind[i] === 1 ? (dict[v] ?? "") : v;
    }
    return o;
  });
}

// packRows does what core's packRows does (the browser preview's backend)
export const PACKED_COLS = [
  "at",
  "source",
  "name",
  "step",
  "project",
  "agent",
  "model",
  "state",
  "in",
  "out",
  "cached",
  "cost",
  "premium",
  "calls",
  "tools",
  "files",
  "hours",
  "reviewHours",
  "hoursFrom",
  "ms",
];
const PACKED_TEXT = ["source", "name", "step", "project", "agent", "model", "state", "hoursFrom"];
export function packRows(rows, cols = PACKED_COLS) {
  const dict = [],
    idx = new Map();
  const d = (s) => {
    s = s ?? "";
    if (!idx.has(s)) idx.set(s, dict.push(s) - 1);
    return idx.get(s);
  };
  let prev = null,
    base = 0;
  const out = rows.map((r) =>
    cols.map((c) => {
      if (c === "at") {
        const t = Math.floor(Date.parse(r.at) / 1000) || 0;
        if (prev === null) base = prev = t;
        const gap = t - prev;
        prev = t;
        return gap;
      }
      return PACKED_TEXT.includes(c) ? d(r[c]) : (r[c] ?? 0);
    }),
  );
  return { cols, text: PACKED_TEXT, dict, base, rows: out };
}

export const applyFilters = cachedOn(applyFiltersNow, "applyFilters");
export const choices = cachedOn(choicesNow, "choices");
export const series = cachedOn(seriesNow, "series");
export const pivot = cachedOn(pivotNow, "pivot");
export const heat = cachedOn(heatNow, "heat");
export const successRate = cachedOn(successRateNow, "successRate");
export const colorSlots = cachedOn(colorSlotsNow, "colorSlots");
export const sum = cachedOn(sumNow, "sum");
