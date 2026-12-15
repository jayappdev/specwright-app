// A one-page report on hours saved for leadership (Metrics › Leadership
// report): the headline figures, where the hours came from, the trend, the
// top flows and how it is worked out. One self-contained HTML file that
// prints to PDF.
import { hoursRange, hoursBySource, valueOf, money, ratioText } from "./metricsValue.js";

// the report's own palette: Metrics' validated categorical colours (light),
// in the fixed order of HOUR_SOURCES; the estimate is hatched grey
const SRC_COLOR = { owner: "#257de0", step: "#f47230", self: "#00b894", estimate: "#a3a9b1" };

const esc = (s) =>
  String(s ?? "").replace(
    /[&<>"']/g,
    (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c],
  );
const h1 = (v) => (v >= 100 ? Math.round(v).toLocaleString() : v.toFixed(1));
const pct = (a, b) => (b > 0 ? Math.round((a / b) * 100) : 0);
const STEP = {
  constitution: "Constitution",
  specify: "Specify",
  clarify: "Clarify",
  plan: "Plan",
  tasks: "Tasks",
  analyze: "Analyze",
  implement: "Implement",
};

// periods: hours per day (up to 31 days) or per week, the last 16
export function hoursByPeriod(rows) {
  const t = rows.map((r) => Date.parse(r.at)).filter((x) => !Number.isNaN(x));
  if (!t.length) return [];
  const span = (Math.max(...t) - Math.min(...t)) / 864e5;
  const week = span > 31;
  const keyOf = (ms) => {
    const d = new Date(ms);
    d.setHours(0, 0, 0, 0);
    if (week) d.setDate(d.getDate() - ((d.getDay() + 6) % 7)); // Monday
    return d.getTime();
  };
  const by = new Map();
  for (const r of rows) {
    const ms = Date.parse(r.at);
    if (Number.isNaN(ms)) continue;
    const k = keyOf(ms);
    by.set(k, (by.get(k) || 0) + (r.hours || 0));
  }
  return [...by.entries()]
    .sort((a, b) => a[0] - b[0])
    .slice(-16)
    .map(([k, v]) => ({
      label:
        (week ? "w/c " : "") + new Date(k).toLocaleDateString(undefined, { day: "numeric", month: "short" }),
      hours: v,
    }));
}

// topFlows: flows by hours saved, with where their minutes come from
export function topFlows(rows, n = 8) {
  const by = {};
  for (const r of rows) {
    if (r.source !== "flows") continue;
    const f = (by[r.name] ||= { name: r.name, runs: 0, done: 0, hours: 0, review: 0, from: "" });
    f.runs++;
    if (r.state === "done") f.done++;
    f.hours += r.hours || 0;
    f.review += r.reviewHours || 0;
    if (r.hoursFrom) f.from = r.hoursFrom;
  }
  return Object.values(by)
    .sort((a, b) => b.hours - a.hours || b.runs - a.runs)
    .slice(0, n);
}

// reportHTML: the report, for rows (Metrics' rows in the range and filter)
export function reportHTML({ rows, prevRows, period, value, rules, filtered, now = new Date() }) {
  const r = hoursRange(rows);
  const before = prevRows ? hoursRange(prevRows).high : null;
  const change = before > 0 ? (r.high - before) / before : null;
  const flows = rows.filter((x) => x.source === "flows");
  const done = flows.filter((x) => x.state === "done").length;
  const v = valueOf(rows, value);
  const src = hoursBySource(rows).filter((x) => x.hours > 0);
  // the range on an axis that spans it (read by position)
  const span = Math.max(r.high - r.low, r.high * 0.05),
    lo = Math.max(0, r.low - span * 0.25),
    hi = r.high + span * 0.25 || 1;
  const at = (x) => (((x - lo) / (hi - lo)) * 100).toFixed(1);
  const trend = hoursByPeriod(rows);
  const tmax = Math.max(...trend.map((p) => p.hours), 0.001);
  const top = topFlows(rows);
  const cost =
    value?.hourlyRate || v.premium ? money(v.cost, value?.currency || "USD") : "$" + v.usd.toFixed(2);

  const tile = (label, val, sub) =>
    `<div class="tile"><div class="tl">${esc(label)}</div><div class="tv">${esc(val)}</div><div class="ts">${esc(sub)}</div></div>`;
  const tiles = [
    tile(
      "Hours saved",
      h1(r.high) + " h",
      (r.low < r.high ? `range ${h1(r.low)}–${h1(r.high)} h` : "") +
        (change != null
          ? `${r.low < r.high ? " · " : ""}${change >= 0 ? "▲" : "▼"} ${Math.abs(Math.round(change * 100))}% on the period before`
          : ""),
    ),
    tile(
      "Net of review time",
      h1(r.net) + " h",
      r.review > 0 ? `${h1(r.review)} h spent checking output` : "no review time set",
    ),
    tile(
      "Flow runs completed",
      String(done),
      flows.length ? `${pct(done, flows.length)}% of ${flows.length} runs succeeded` : "no flow runs",
    ),
    tile(
      "AI cost",
      cost,
      v.perHour != null ? `${money(v.perHour, value?.currency || "USD")} per hour saved` : "",
    ),
  ];
  if (value?.hourlyRate)
    tiles.push(
      tile(
        "Value of time saved",
        money(v.value, value.currency),
        `at ${money(value.hourlyRate, value.currency)} an hour`,
      ),
      tile(
        "Return",
        ratioText(v.ratio),
        v.ratio ? `${money(v.net, value.currency)} net of the AI's cost` : "",
      ),
    );

  const seg = (x) =>
    `background:${SRC_COLOR[x.key]};${x.hatch ? "background-image:repeating-linear-gradient(45deg,rgba(255,255,255,.55) 0 2px,transparent 2px 6px);" : ""}`;
  const rangeChart = r.high
    ? `<div class="range">
  <div class="rtop"><span style="left:${at(r.net)}%"><small>net of review</small><b>${h1(r.net)} h</b></span></div>
  <div class="rtrack"><i></i><em style="left:${at(r.low)}%;width:${(at(r.high) - at(r.low)).toFixed(1)}%"></em>
    <u class="mk lo" style="left:${at(r.low)}%"></u><u class="mk net" style="left:${at(r.net)}%"></u><u class="mk hi" style="left:${at(r.high)}%"></u></div>
  <div class="rlab"><span style="left:${at(r.low)}%"><b>${h1(r.low)} h</b><small>low</small></span><span style="left:${at(r.high)}%"><b>${h1(r.high)} h</b><small>high</small></span></div>
</div>`
    : "";

  const stepRows = (rules?.stepHours || [])
    .map((s) => `<tr><td>${esc(STEP[s.step] || s.step)}</td><td class="n">${s.hours} h</td></tr>`)
    .join("");

  return `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8">
<title>Hours saved with AI: ${esc(period)}</title>
<style>
  :root { --fg:#1a1d21; --muted:#5f6670; --line:#e3e6ea; --accent:#257de0; --soft:#f5f7fa; }
  * { box-sizing:border-box; }
  body { font:14px/1.5 -apple-system, "Segoe UI", Inter, Roboto, sans-serif; color:var(--fg); margin:0; background:#fff; }
  main { max-width:880px; margin:0 auto; padding:40px 36px 56px; }
  header { border-bottom:2px solid var(--fg); padding-bottom:14px; margin-bottom:22px; }
  .kicker { text-transform:uppercase; letter-spacing:.08em; font-size:11px; color:var(--muted); font-weight:600; }
  h1 { font-size:26px; margin:4px 0 2px; letter-spacing:-.01em; }
  h2 { font-size:15px; margin:28px 0 10px; }
  .muted, .ts { color:var(--muted); }
  .tiles { display:grid; grid-template-columns:repeat(3,1fr); gap:10px; }
  .tile { border:1px solid var(--line); border-radius:8px; padding:12px 14px; background:var(--soft); }
  .tl { font-size:12px; color:var(--muted); font-weight:600; }
  .tv { font-size:24px; font-weight:700; margin:2px 0; font-variant-numeric:tabular-nums; }
  .ts { font-size:12px; }
  table { width:100%; border-collapse:collapse; font-variant-numeric:tabular-nums; }
  th, td { text-align:left; padding:6px 8px; border-bottom:1px solid var(--line); }
  th { font-size:12px; color:var(--muted); font-weight:600; }
  .n { text-align:right; }
  .bars { display:grid; gap:4px; }
  .bar { display:grid; grid-template-columns:90px 1fr 64px; align-items:center; gap:8px; font-size:12px; }
  .bar i { display:block; height:14px; background:var(--accent); border-radius:0 4px 4px 0; min-width:2px; }
  .bar span:last-child { text-align:right; font-variant-numeric:tabular-nums; }
  .tag { font-size:11px; padding:1px 6px; border-radius:10px; background:var(--soft); border:1px solid var(--line); }
  .cols { display:grid; grid-template-columns:1fr 1fr; gap:24px; }
  ul { padding-left:18px; margin:6px 0; }
  footer { margin-top:32px; font-size:12px; color:var(--muted); border-top:1px solid var(--line); padding-top:10px; }
  .stack { display:flex; gap:2px; height:18px; }
  .stack span { display:block; height:100%; }
  .stack span:first-child { border-radius:4px 0 0 4px; } .stack span:last-child { border-radius:0 4px 4px 0; } .stack span:only-child { border-radius:4px; }
  .legend { list-style:none; padding:0; margin:10px 0 0; display:grid; gap:5px; font-size:13px; }
  .legend li { display:grid; grid-template-columns:12px 1fr auto 36px; gap:8px; align-items:center; }
  .legend i { width:12px; height:12px; border-radius:3px; display:block; }
  .legend b { font-variant-numeric:tabular-nums; } .legend em { font-style:normal; color:var(--muted); text-align:right; }
  .range { margin-top:4px; }
  .rtop, .rlab { position:relative; height:30px; font-size:12px; color:var(--muted); }
  .rtop span, .rlab span { position:absolute; transform:translateX(-50%); display:flex; flex-direction:column; align-items:center; line-height:1.2; white-space:nowrap; }
  .rtop span { bottom:2px; } .rtop b { color:var(--accent); }
  .rlab b, .rtop b { font-variant-numeric:tabular-nums; } .rlab b { color:var(--fg); }
  .rtrack { position:relative; height:26px; }
  .rtrack i { position:absolute; left:0; right:0; top:11px; height:4px; border-radius:2px; background:#e8ebef; }
  .rtrack em { position:absolute; top:5px; height:16px; border-radius:4px; background:rgba(37,125,224,.22); border:1px solid rgba(37,125,224,.5); }
  .mk { position:absolute; top:1px; width:10px; height:24px; margin-left:-5px; border-radius:5px; border:2px solid #fff; background:var(--fg); }
  .mk.net { background:var(--accent); } .mk.lo { background:var(--muted); }
  @media print { main { padding:0; } .tile { break-inside:avoid; } h2 { break-after:avoid; } }
</style></head>
<body><main>
<header>
  <div class="kicker">Workflow Studio · Hours saved with AI</div>
  <h1>${esc(period)}</h1>
  <div class="muted">Prepared ${esc(now.toLocaleDateString(undefined, { day: "numeric", month: "long", year: "numeric" }))}${filtered ? " · filtered: " + esc(filtered) : ""}</div>
</header>

<section class="tiles">${tiles.join("")}</section>

<div class="cols">
<section>
  <h2>Where the hours came from</h2>
  ${
    src.length
      ? `<div class="stack">${src.map((x) => `<span style="width:${(x.share * 100).toFixed(2)}%;${seg(x)}"></span>`).join("")}</div>
  <ul class="legend">${src.map((x) => `<li><i style="${seg(x)}"></i><span>${esc(x.label)}</span><b>${h1(x.hours)} h</b><em>${Math.round(x.share * 100)}%</em></li>`).join("")}</ul>`
      : `<p class="muted">No hours saved in this period.</p>`
  }
  <p class="muted"><b>${pct(r.high - r.estimated, r.high)}%</b> of the hours come from figures people set; the rest are estimates from flows' steps.</p>
  <h2>Likely range</h2>
  ${rangeChart}
</section>
<section>
  <h2>Hours saved over time</h2>
  ${trend.length ? `<div class="bars">${trend.map((p) => `<div class="bar"><span>${esc(p.label)}</span><i style="width:${((p.hours / tmax) * 100).toFixed(1)}%"></i><span>${h1(p.hours)} h</span></div>`).join("")}</div>` : `<p class="muted">No activity in this period.</p>`}
</section>
</div>

<h2>Top flows by hours saved</h2>
${
  top.length
    ? `<table><thead><tr><th>Flow</th><th class="n">Runs</th><th class="n">Succeeded</th><th class="n">Hours saved</th><th class="n">Net of review</th><th>Minutes from</th></tr></thead><tbody>
${top.map((f) => `<tr><td>${esc(f.name)}</td><td class="n">${f.runs}</td><td class="n">${pct(f.done, f.runs)}%</td><td class="n">${h1(f.hours)}</td><td class="n">${h1(f.hours - f.review)}</td><td><span class="tag">${f.from === "owner" ? "owner-set" : f.from === "estimate" ? "estimated" : "–"}</span></td></tr>`).join("")}
</tbody></table>`
    : `<p class="muted">No flow runs in this period.</p>`
}

<h2>How it is worked out</h2>
<div class="cols">
<div>
  <ul>
    <li><b>Flows:</b> the manual minutes one run replaces × items processed, for runs that completed. The flow's owner sets the minutes; otherwise they are estimated from its steps.</li>
    <li><b>Spec workflow:</b> each step counts once, at its first approval, at the hours in the table.</li>
    <li><b>Ask AI:</b> counted only when the person who asked reports the time an answer saved.</li>
    <li><b>Range:</b> the low end takes off review time and counts estimated flows at half.</li>
    ${value?.hourlyRate ? `<li><b>Value:</b> hours × ${esc(money(value.hourlyRate, value.currency))}; the AI's cost includes Copilot premium requests at ${esc(money(value.premiumPrice || 0, value.currency))} each.</li>` : ""}
    <li>Failed and stopped runs, chats, the designer and tool writing count 0 h.</li>
  </ul>
</div>
<div>
  <table><thead><tr><th>Spec workflow step</th><th class="n">Hours</th></tr></thead><tbody>${stepRows}</tbody></table>
  ${rules?.setBy ? `<p class="muted">Hours set by ${esc(rules.setBy)}${rules.setAt ? " on " + esc(new Date(rules.setAt).toLocaleDateString()) : ""}.</p>` : ""}
</div>
</div>

<footer>Hours saved are an estimate of the manual work the AI replaced, not measured time. Generated by Workflow Studio from its usage ledger.</footer>
</main></body></html>
`;
}
