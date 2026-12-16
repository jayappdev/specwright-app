// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// Dashboard filters in the browser preview: a short copy of
// internal/dashboard/filter.go (narrowing rows, choices, flow inputs).

const numOf = (v) => {
  if (typeof v === "number") return v;
  const f = parseFloat(String(v ?? "").replace(/[$€£¥,%\s]/g, ""));
  return isFinite(f) ? f : null;
};
const text = (v) => (v == null ? "" : typeof v === "boolean" ? (v ? "Yes" : "No") : String(v));
const truth = (v) =>
  !(v == null || v === false || v === 0 || v === "" || /^(false|no|off|0)$/i.test(String(v)));

export const emptyValue = (v) =>
  !v ||
  (!String(v.one || "").trim() &&
    !v.many?.length &&
    v.lo == null &&
    v.hi == null &&
    !v.days &&
    !v.from &&
    !v.to &&
    v.on == null);

const valueOf = (f, scope) => scope?.values?.[f.id] ?? f.default;

function test(f, v) {
  const c = f.column;
  switch (f.kind) {
    case "one":
      return (r) => text(r[c]).toLowerCase() === v.one.trim().toLowerCase();
    case "text":
      return (r) => text(r[c]).toLowerCase().includes(v.one.trim().toLowerCase());
    case "many":
      return (r) => v.many.some((x) => x.toLowerCase() === text(r[c]).toLowerCase());
    case "number":
    case "rating":
      return (r) => {
        const n = numOf(r[c]);
        return n != null && (v.lo == null || n >= v.lo) && (v.hi == null || n <= v.hi);
      };
    case "bool":
      return (r) => truth(r[c]) === v.on;
    case "date": {
      const day = 864e5,
        today = new Date(new Date().toDateString()).getTime();
      const from = v.days ? today - (v.days - 1) * day : v.from ? Date.parse(v.from) : -Infinity,
        to = v.to ? Date.parse(v.to) + day : Infinity;
      return (r) => {
        const t = Date.parse(r[c]);
        return isFinite(t) && t >= from && t < to;
      };
    }
  }
  return null;
}

// the rows the scope lets through
export function narrow(filters, scope, follow, rows, columns) {
  const has = (c) => c && columns.includes(c);
  const tests = [];
  for (const f of filters || []) {
    const v = valueOf(f, scope);
    if (!emptyValue(v) && has(f.column)) tests.push(test(f, v));
  }
  const exact = (m) => {
    for (const [c, want] of Object.entries(m || {}))
      if (has(c)) tests.push((r) => text(r[c]).toLowerCase() === String(want).toLowerCase());
  };
  exact(scope?.match);
  if (follow) exact(scope?.select);
  return tests.length ? rows.filter((r) => tests.every((t) => t && t(r))) : rows;
}

const inputText = (f, v) => {
  if (["one", "text"].includes(f.kind)) return v.one?.trim() || null;
  if (f.kind === "many") return v.many?.length ? v.many.join(",") : null;
  if (["number", "rating"].includes(f.kind)) return v.lo ?? v.hi ?? null;
  if (f.kind === "bool") return v.on == null ? null : String(v.on);
  return v.days || v.from || null;
};

// the flow inputs the scope fills for one flow
export function wants(filters, scope, flow) {
  const out = {};
  for (const f of filters || []) {
    const v = valueOf(f, scope);
    if (emptyValue(v)) continue;
    const x = inputText(f, v);
    if (x == null) continue;
    for (const i of f.inputs || []) if (i.flow === flow) out[i.input] = String(x);
  }
  return out;
}
export const wantsText = (filters, flow, want) =>
  (filters || [])
    .flatMap((f) =>
      (f.inputs || [])
        .filter((i) => i.flow === flow && want[i.input] != null)
        .map((i) => `${f.label || i.input} = ${want[i.input]}`),
    )
    .sort()
    .join(", ");

const suggest = (kind, n) =>
  ({
    one: n && n <= 5 ? "segmented" : n > 30 ? "search" : "dropdown",
    many: n && n <= 8 ? "chips" : "checks",
    text: "search",
    date: "dates",
    number: "range",
    bool: "switch",
    rating: "rating",
  })[kind] || "dropdown";

// each filter's choices and ends from the newest rows
export function choices(filters, scope, sets) {
  return (filters || []).map((f) => {
    const seen = new Set();
    let lo = Infinity,
      hi = -Infinity;
    const parent = (filters || []).filter((x) => x.id === f.dependsOn);
    for (const set of sets) {
      const cols = set.columns || [];
      if (!f.column || !cols.includes(f.column)) continue;
      const rows = narrow(parent, { values: scope?.values }, false, set.records.at(-1)?.rows || [], cols);
      for (const r of rows) {
        const n = numOf(r[f.column]);
        if (n != null) [lo, hi] = [Math.min(lo, n), Math.max(hi, n)];
        if (text(r[f.column])) seen.add(text(r[f.column]));
      }
    }
    const list = f.choices?.length
      ? f.choices
      : [...seen].sort((a, b) =>
          numOf(a) != null && numOf(b) != null ? numOf(a) - numOf(b) : a.localeCompare(b),
        );
    const out = { id: f.id, control: f.control || suggest(f.kind, list.length), choices: list };
    if (f.kind === "number" && isFinite(lo)) Object.assign(out, { min: f.min ?? lo, max: f.max ?? hi });
    return out;
  });
}
