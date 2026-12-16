// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// Picture, card and HTML tiles in the browser preview: a shortened copy of
// internal/dashboard/picture.go and expr.go, enough to show a floor plan
// coloured by its rooms' data.

const numOf = (v) => {
  if (typeof v === "number") return v;
  if (typeof v === "boolean") return v ? 1 : 0;
  const f = parseFloat(String(v ?? "").replace(/[$€£¥,%\s]/g, ""));
  return isFinite(f) ? f : null;
};
const truth = (v) =>
  !(v == null || v === false || v === 0 || v === "" || /^(false|no|off|0)$/i.test(String(v)));

// a condition such as `temp > limit and status != 'down'`; a name that is
// not a column reads as a word
export function parseExpr(src) {
  const toks = String(src || "").match(/'[^']*'|"[^"]*"|>=|<=|!=|[=<>()+\-*/]|[\w.]+/g) || [];
  let i = 0;
  const peek = () => toks[i],
    next = () => toks[i++];
  const prim = () => {
    const t = next();
    if (t == null) throw new Error("the condition ends too soon");
    if (t === "(") {
      const x = or();
      if (next() !== ")") throw new Error("a ( is not closed");
      return x;
    }
    if (/^not$/i.test(t)) {
      const x = cmp();
      return (r) => !truth(x(r));
    }
    if (t === "-") {
      const x = prim();
      return (r) => -numOf(x(r));
    }
    if (/^['"]/.test(t)) return () => t.slice(1, -1);
    if (/^\d/.test(t)) return () => +t;
    if (/^(true|false)$/i.test(t)) return () => /^true$/i.test(t);
    return (r) => (t in r ? r[t] : t);
  };
  const prod = () => {
    let x = prim();
    while (peek() === "*" || peek() === "/") {
      const op = next(),
        a = x,
        b = prim();
      x = (r) => (op === "*" ? numOf(a(r)) * numOf(b(r)) : numOf(a(r)) / numOf(b(r)));
    }
    return x;
  };
  const sum = () => {
    let x = prod();
    while (peek() === "+" || peek() === "-") {
      const op = next(),
        a = x,
        b = prod();
      x = (r) => (op === "+" ? numOf(a(r)) + numOf(b(r)) : numOf(a(r)) - numOf(b(r)));
    }
    return x;
  };
  const cmp = () => {
    const a = sum(),
      op = peek();
    if (!["=", "!=", ">", ">=", "<", "<=", "contains"].includes(op)) return a;
    next();
    const b = sum();
    return (r) => {
      const x = a(r),
        y = b(r);
      if (op === "contains")
        return String(x ?? "")
          .toLowerCase()
          .includes(String(y ?? "").toLowerCase());
      const nx = numOf(x),
        ny = numOf(y);
      const c = nx != null && ny != null ? nx - ny : String(x ?? "").localeCompare(String(y ?? ""));
      return { "=": c === 0, "!=": c !== 0, ">": c > 0, ">=": c >= 0, "<": c < 0, "<=": c <= 0 }[op];
    };
  };
  const and = () => {
    let x = cmp();
    while (/^and$/i.test(peek() || "")) {
      next();
      const a = x,
        b = cmp();
      x = (r) => truth(a(r)) && truth(b(r));
    }
    return x;
  };
  const or = () => {
    let x = and();
    while (/^or$/i.test(peek() || "")) {
      next();
      const a = x,
        b = and();
      x = (r) => truth(a(r)) || truth(b(r));
    }
    return x;
  };
  if (!toks.length) return { holds: () => true };
  const f = or();
  if (i < toks.length) throw new Error(`"${toks[i]}" is not understood`);
  return { holds: (r) => truth(f(r || {})) };
}

const STATUS = {
  good: ["✓", "Good"],
  info: ["ℹ", "Info"],
  warning: ["▲", "Warning"],
  serious: ["◆", "Serious"],
  critical: ["✕", "Critical"],
};
export const statusOf = (rules, row) =>
  (rules || []).find((r) => {
    try {
      return parseExpr(r.when).holds(row);
    } catch {
      return false;
    }
  })?.status || "";

const fmt = (v) =>
  v == null ? "" : typeof v === "number" ? (Math.round(v * 100) / 100).toLocaleString("en-US") : String(v);
const esc = (s) =>
  String(s).replace(
    /[&<>"']/g,
    (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c],
  );
export function fillRow(tpl, row, st, escape) {
  return String(tpl || "").replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (m, name) => {
    let out;
    if (name === "status.icon") out = STATUS[st]?.[0] || "";
    else if (name === "status.word") out = STATUS[st]?.[1] || "";
    else if (name.startsWith("row.")) out = fmt(row?.[name.slice(4)]);
    else return m;
    return escape ? esc(out) : out;
  });
}
const usesRow = (...t) => t.some((x) => /\{\{\s*(row|status)\./.test(x || ""));
const rowTitle = (row, cols, st) =>
  cols
    .slice(0, 4)
    .map((c) => `${c}: ${fmt(row[c])}`)
    .join(" · ") + (st ? ` · ${STATUS[st][1]}` : "");
const SHAPE_KINDS = ["fill", "outline", "level", "rotate", "text", "show", "motion"];

export function resolvePicture(t, rows, cols, svg) {
  const pv = { asset: t.asset, svg, shapes: [], marks: [], statuses: {} };
  const ids = new Set([...String(svg || "").matchAll(/\sid="([^"]+)"/g)].map((m) => m[1]));
  for (const l of t.layers || []) {
    let when;
    try {
      when = parseExpr(l.when);
    } catch (e) {
      pv.problem = `The layer "${l.name || l.kind}": ${e.message}`;
      continue;
    }
    const perRow = usesRow(l.shape, l.x, l.y, l.text, l.html) || !!l.value || !!l.rules?.length;
    const use = perRow ? rows : rows.length ? rows.slice(0, 1) : [{}];
    const vals = l.value ? rows.map((r) => numOf(r[l.value])).filter((x) => x != null) : [];
    const lo = l.min ?? Math.min(...vals),
      hi = l.max ?? Math.max(...vals);
    const frac = (row) => {
      const f = l.value ? numOf(row[l.value]) : null;
      if (f == null) return undefined;
      return hi > lo ? Math.max(0, Math.min(1, (f - lo) / (hi - lo))) : 1;
    };
    use.forEach((row, i) => {
      const st = statusOf(l.rules, row),
        shown = when.holds(row),
        idx = perRow ? i : 0;
      if (SHAPE_KINDS.includes(l.kind)) {
        const id = fillRow(l.shape, row, st).trim();
        if (!id) return;
        if (!ids.has(id)) {
          if (!pv.missing?.includes(id)) (pv.missing ||= []).push(id);
          return;
        }
        const s = { id, layer: l.id, row: idx, title: rowTitle(row, cols, st) };
        if (l.kind === "show") s.hidden = !shown;
        else if (l.kind === "motion") s.motion = shown && (!l.value || truth(row[l.value]));
        else {
          if (!shown) return;
          if (l.kind === "fill") {
            s.status = st;
            if (!st) s.amount = frac(row);
          } else if (l.kind === "outline") {
            s.status = st;
            const f = frac(row);
            if (f != null) s.stroke = 1 + f * 5;
          } else if (l.kind === "level") Object.assign(s, { level: frac(row), status: st });
          else if (l.kind === "rotate") {
            const f = frac(row);
            if (f != null) s.rotate = (l.from || 0) + ((l.to || 0) - (l.from || 0)) * f;
          } else if (l.kind === "text") s.text = fillRow(l.text, row, st);
        }
        if (s.status) pv.statuses[s.status] = (pv.statuses[s.status] || 0) + 1;
        pv.shapes.push(s);
        return;
      }
      if (!shown) return;
      const x = numOf(fillRow(l.x, row, st)),
        y = numOf(fillRow(l.y, row, st));
      if (x == null || y == null) return;
      const m = { kind: l.kind, x, y, status: st, layer: l.id, row: idx, title: rowTitle(row, cols, st) };
      if (l.kind === "card") {
        m.text = fillRow(l.text || `{{row.${cols[0] || "value"}}}`, row, st);
        m.fields = Object.fromEntries(cols.slice(0, 6).map((c) => [c, fmt(row[c])]));
      } else if (l.kind === "bubble" || l.kind === "heat") {
        m.size = frac(row) ?? 0.5;
        m.text = fillRow(l.text, row, st);
      } else if (l.kind === "html") m.html = fillRow(l.html, row, st, true);
      else m.text = fillRow(l.text, row, st);
      if (st) pv.statuses[st] = (pv.statuses[st] || 0) + 1;
      pv.marks.push(m);
    });
  }
  return pv;
}

export function fillHTML(tpl, rows, rules) {
  const out = String(tpl || "").replace(/\{\{#each\}\}([\s\S]*?)\{\{\/each\}\}/g, (m, inner) =>
    rows
      .slice(0, 200)
      .map((r) => fillRow(inner, r, statusOf(rules, r), true))
      .join(""),
  );
  const first = rows[0] || {};
  return fillRow(out, first, statusOf(rules, first), true)
    .replace(/<(script|style|iframe|object|embed|form)\b[\s\S]*?<\/\1\s*>/gi, "")
    .replace(/\son\w+\s*=\s*("[^"]*"|'[^']*'|\S+)/gi, "");
}

export function makeCard(row, cols, heading, fields, rules) {
  const st = statusOf(rules, row);
  return {
    title: fillRow(heading || `{{row.${cols[0] || "value"}}}`, row, st),
    fields: (fields?.length ? fields : cols).map((c) => [c, fmt(row[c])]),
    status: st,
  };
}

// a floor plan for the sample: rooms with ids the data names
export const SAMPLE_FLOOR = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 340" font-family="sans-serif" font-size="13">
<rect x="2" y="2" width="596" height="336" fill="none" stroke="#8a8f98" stroke-width="3"/>
<rect id="room-201" x="12" y="12" width="180" height="140" fill="currentColor" fill-opacity="0.06" stroke="#8a8f98"/>
<rect id="room-202" x="202" y="12" width="180" height="140" fill="currentColor" fill-opacity="0.06" stroke="#8a8f98"/>
<rect id="room-203" x="392" y="12" width="196" height="140" fill="currentColor" fill-opacity="0.06" stroke="#8a8f98"/>
<rect id="room-204" x="12" y="188" width="270" height="140" fill="currentColor" fill-opacity="0.06" stroke="#8a8f98"/>
<rect id="server-room" x="292" y="188" width="296" height="140" fill="currentColor" fill-opacity="0.06" stroke="#8a8f98"/>
<text x="22" y="34" fill="currentColor">201</text><text x="212" y="34" fill="currentColor">202</text>
<text x="402" y="34" fill="currentColor">203</text><text x="22" y="210" fill="currentColor">204</text>
<text x="302" y="210" fill="currentColor">Server room</text>
<text id="note" x="300" y="176" text-anchor="middle" fill="currentColor" opacity="0.7">Floor 2</text>
</svg>`;

export const SAMPLE_ROOMS = [
  { room: "room-201", name: "201 Design", temp: 21.5, limit: 26, people: 6, x: 16, y: 24 },
  { room: "room-202", name: "202 Sales", temp: 24.8, limit: 26, people: 11, x: 48, y: 24 },
  { room: "room-203", name: "203 Support", temp: 27.1, limit: 26, people: 9, x: 82, y: 24 },
  { room: "room-204", name: "204 Kitchen", temp: 22.4, limit: 28, people: 3, x: 24, y: 76 },
  { room: "server-room", name: "Server room", temp: 31.6, limit: 27, people: 0, x: 74, y: 76 },
];
