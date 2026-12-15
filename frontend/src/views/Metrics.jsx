import { DateTimeField } from "../DateTimeField.jsx";
import { useEffect, useMemo, useRef } from "react";
import { useLayer } from "../shortcuts.js";
import { backend } from "../api/backend.js";
import {
  Frame,
  Heatmap,
  HeatTable,
  Kpi,
  Legend,
  MeterList,
  RankBars,
  SeriesTable,
  StackedColumns,
  colorOf,
} from "../components/MetricsCharts.jsx";
import {
  DIMENSIONS,
  MEASURES,
  applyFilters,
  buckets,
  choices,
  colorSlots,
  delta,
  dimLabel,
  fmtValue,
  heat,
  pivot,
  previous,
  series,
  span,
  successRate,
  sum,
  unitFor,
  unpackRows,
} from "./metricsSlice.js";
import { DEFAULT_VALUE, valueOf, money, ratioText, hoursRange } from "./metricsValue.js";
import { reportHTML, topFlows } from "./leadershipReport.js";
import { HoursBreakdown, FlowHours, ValueBars } from "../components/HoursCharts.jsx";
import { openFlowInDesigner } from "./flows/model.jsx";
import { EmptyState, Skeleton } from "../ui.jsx";
import { S, update, toast, errMsg, saveText, fmtK, isCopilot } from "../store.js";
import { Pill, Stat, Icon } from "../ui.jsx";
import { openHoursGuide } from "./HoursGuide.jsx";

const TITLE = {
  constitution: "Constitution",
  specify: "Specify",
  clarify: "Clarify",
  plan: "Plan",
  tasks: "Tasks",
  analyze: "Analyze",
  implement: "Implement",
};

// Every list and number present, even on a brand-new machine with no runs.
function normalizeMetrics(m = {}) {
  const usage = (u) => ({
    input_tokens: 0,
    output_tokens: 0,
    cached_tokens: 0,
    cost_usd: 0,
    premium_requests: 0,
    model_calls: 0,
    tool_calls: 0,
    ...(u || {}),
  });
  return {
    ...m,
    project: {
      filesCreated: 0,
      files: 0,
      rules: 0,
      hoursSaved: 0,
      ...(m.project || {}),
      usage: usage(m.project?.usage),
    },
    allTime: { timesUsed: 0, hoursSaved: 0, ...(m.allTime || {}), usage: usage(m.allTime?.usage) },
    perStep: m.perStep || [],
    over: m.over || [],
    overUnit: m.overUnit || "day",
    recent: m.recent || [],
    bySource: (m.bySource || []).map((x) => ({ ...x, usage: usage(x.usage), project: usage(x.project) })),
    flows: {
      executed: 0,
      completed: 0,
      failed: 0,
      stopped: 0,
      toolExecutions: 0,
      aiCalls: 0,
      hoursSaved: 0,
      projectRuns: 0,
      projectHours: 0,
      ...(m.flows || {}),
      usage: usage(m.flows?.usage),
      top: m.flows?.top || [],
    },
  };
}

// The time window: a preset, the last N hours/days, or a start and end.
const PRESETS = [
  ["24h", "Last 24 hours"],
  ["7d", "Last 7 days"],
  ["30d", "Last 30 days"],
  ["all", "All time"],
  ["last", "Last…"],
  ["custom", "Custom"],
];
const HOUR = 3600e3,
  DAY = 24 * HOUR;
const mr = () => (S.metricsRange ||= { preset: "all", n: 12, unit: "hours", from: "", to: "" });
const pad = (n) => String(n).padStart(2, "0");
const localInput = (d) =>
  `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;

// rangeOf: the {from, to} (RFC 3339) of the chosen window; "" is unbounded
export function rangeOf(r, now = Date.now()) {
  const since = (ms) => ({ from: new Date(now - ms).toISOString(), to: "" });
  switch (r.preset) {
    case "24h":
      return since(DAY);
    case "7d":
      return since(7 * DAY);
    case "30d":
      return since(30 * DAY);
    case "last":
      return since(Math.max(1, +r.n || 1) * (r.unit === "days" ? DAY : HOUR));
    case "custom": {
      const t = (v) => (v ? new Date(v).toISOString() : "");
      return { from: t(r.from), to: t(r.to) };
    }
    default:
      return { from: "", to: "" };
  }
}

function rangeLabel(r) {
  const p = PRESETS.find(([k]) => k === r.preset);
  if (r.preset === "last") return `Last ${Math.max(1, +r.n || 1)} ${r.unit}`;
  if (r.preset !== "custom") return p?.[1] || "All time";
  const f = (v) => (v ? new Date(v).toLocaleString() : "");
  return r.from && r.to
    ? `${f(r.from)} – ${f(r.to)}`
    : r.from
      ? `Since ${f(r.from)}`
      : r.to
        ? `Until ${f(r.to)}`
        : "All time";
}

// the rows of a range, packed on the way (a large history is ~10 MB as
// objects, enough to stall the desktop window)
const rowsIn = async (q) =>
  backend.MetricsRowsPacked
    ? unpackRows(await backend.MetricsRowsPacked(q))
    : (backend.MetricsRows && (await backend.MetricsRows(q))) || [];

async function loadMetrics() {
  const r = mr(),
    q = rangeOf(r);
  if (q.from && q.to && q.from >= q.to) {
    toast("The start time must be before the end time.");
    return;
  }
  S.metricsLoading = true;
  update();
  try {
    const prev = previous(q);
    const [m, rows, before] = await Promise.all([
      backend.MetricsIn(q),
      rowsIn(q),
      prev ? rowsIn(prev).catch(() => null) : null,
    ]);
    S.metrics = normalizeMetrics(m);
    S.mRows = rows || [];
    // this project's flows: an estimated one can be opened to set its minutes
    S.mFlowIds = new Set(((await backend.Flows?.().catch(() => [])) || []).map((f) => f.id));
    if (!S.mValue) S.mValue = (await backend.MetricsValue?.().catch(() => null)) || { ...DEFAULT_VALUE };
    S.mPrev = before;
    S.mRange = q;
    S.metricsShown = rangeLabel(r);
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    S.metricsLoading = false;
    update();
  }
}

function RangeBar() {
  const r = mr(),
    set = (patch, reload = true) => {
      Object.assign(r, patch);
      update();
      if (reload) loadMetrics();
    };
  return (
    <div className="card metrics-range">
      <div className="seg" role="group" aria-label="Time range">
        {PRESETS.map(([k, l]) => (
          <button
            key={k}
            type="button"
            aria-pressed={r.preset === k}
            onClick={() => {
              const patch = { preset: k };
              if (k === "custom" && !r.from) {
                patch.from = localInput(new Date(Date.now() - 7 * DAY));
                patch.to = localInput(new Date());
              }
              set(patch);
            }}
          >
            {l}
          </button>
        ))}
      </div>
      {r.preset === "last" && (
        <div className="metrics-range-row">
          <label className="muted" htmlFor="mr-n">
            Last
          </label>
          <input
            id="mr-n"
            type="number"
            min="1"
            max="10000"
            value={r.n}
            onChange={(e) => set({ n: e.target.value }, false)}
            onKeyDown={(e) => e.key === "Enter" && loadMetrics()}
          />
          <select aria-label="Unit" value={r.unit} onChange={(e) => set({ unit: e.target.value })}>
            <option value="hours">hours</option>
            <option value="days">days</option>
          </select>
          <button className="btn secondary small" onClick={loadMetrics}>
            Apply
          </button>
        </div>
      )}
      {r.preset === "custom" && (
        <div className="metrics-range-row">
          <label className="muted" htmlFor="mr-from">
            From
          </label>
          <DateTimeField
            id="mr-from"
            label="From"
            value={r.from}
            max={r.to || undefined}
            onChange={(v) => set({ from: v }, false)}
          />
          <label className="muted" htmlFor="mr-to">
            To
          </label>
          <DateTimeField
            id="mr-to"
            label="To"
            value={r.to}
            min={r.from || undefined}
            onChange={(v) => set({ to: v }, false)}
          />
          <button className="btn secondary small" onClick={loadMetrics}>
            Apply
          </button>
          <button className="link" onClick={() => set({ to: localInput(new Date()) })}>
            To now
          </button>
        </div>
      )}
      <small className="muted">
        {S.metricsLoading
          ? "Loading…"
          : `Showing ${S.metricsShown || "All time"} · ${(S.mRows || []).length.toLocaleString()} recorded use${(S.mRows || []).length === 1 ? "" : "s"} of the AI`}
        . Files and rules are the project's current counts.
      </small>
    </div>
  );
}

// --- the explorer: what to measure, how to split it, which rows ---------------------------------
const NO_ROWS = [];
const mx = () => (S.mx ||= { measure: "uses", split: "source", filters: {}, open: "", sort: "", desc: true });

const csvCell = (v) => (/[",\n]/.test(String(v)) ? `"${String(v).replace(/"/g, '""')}"` : v);

// FilterBar: one control per dimension (a checklist of its values) and
// the chosen values as chips; every chart and table below follows it
function FilterBar({ rows }) {
  const x = mx(),
    box = useRef(null);
  useEffect(() => {
    if (!x.open) return undefined;
    const close = (e) => {
      if (box.current && !box.current.contains(e.target)) {
        x.open = "";
        update();
      }
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [x.open]);
  // Esc closes an open checklist
  useLayer(x.open, () => {
    x.open = "";
    update();
  });
  const toggle = (d, v) => {
    const cur = x.filters[d] || [];
    x.filters = { ...x.filters, [d]: cur.includes(v) ? cur.filter((y) => y !== v) : [...cur, v] };
    update();
  };
  const chosen = Object.entries(x.filters).flatMap(([d, vs]) => (vs || []).map((v) => [d, v]));
  return (
    <div className="mx-filters" ref={box}>
      <span className="mx-filters-label">Filter</span>
      {DIMENSIONS.map(([d, l]) => {
        const n = (x.filters[d] || []).length;
        const opts = choices(rows, d);
        return (
          <span key={d} className="mx-filter">
            <button
              type="button"
              className={"mx-filter-btn" + (n ? " on" : "")}
              aria-expanded={x.open === d}
              disabled={!opts.length}
              onClick={() => ((x.open = x.open === d ? "" : d), update())}
            >
              {l}
              {n > 0 && <span className="mx-filter-n">{n}</span>}
              <span aria-hidden="true">▾</span>
            </button>
            {x.open === d && (
              <div className="mx-pop" role="group" aria-label={l}>
                {opts.slice(0, 60).map((v) => (
                  <label key={v}>
                    <input
                      type="checkbox"
                      checked={(x.filters[d] || []).includes(v)}
                      onChange={() => toggle(d, v)}
                    />
                    <span>{v}</span>
                  </label>
                ))}
                {n > 0 && (
                  <button
                    className="link"
                    onClick={() => ((x.filters = { ...x.filters, [d]: [] }), update())}
                  >
                    Clear {l.toLowerCase()}
                  </button>
                )}
              </div>
            )}
          </span>
        );
      })}
      {chosen.length > 0 && (
        <>
          <span className="mx-chips">
            {chosen.map(([d, v]) => (
              <button
                key={d + v}
                className="mx-chip"
                title={`Remove ${dimLabel(d)}: ${v}`}
                onClick={() => toggle(d, v)}
              >
                <small>{dimLabel(d)}</small> {v} <span aria-hidden="true">×</span>
              </button>
            ))}
          </span>
          <button className="link" onClick={() => ((x.filters = {}), update())}>
            Clear all
          </button>
        </>
      )}
    </div>
  );
}

// the measures to offer: premium requests with Copilot, cost otherwise
const measureList = () => [
  "uses",
  "tokens",
  isCopilot() ? "premium" : "cost",
  isCopilot() ? "cost" : "premium",
  "calls",
  "tools",
  "hours",
  "minutes",
];

function Explorer({ all, rows, prevRows }) {
  const x = mx();
  // pivots, series and heatmaps are worked out once per set of rows, not on
  // every render (P8): `once` keeps each result until the rows change
  const memo = useMemo(() => new Map(), [all, rows, prevRows, S.mRange]);
  const once = (k, f) => {
    if (!memo.has(k)) memo.set(k, f());
    return memo.get(k);
  };
  const f = (v) => fmtValue(x.measure, v);
  const range = S.mRange || {};
  const { from, to } = span(all, range);
  const unit = unitFor(from, to);
  const periods = buckets(from, to, unit);
  const slots = colorSlots(all, x.split, x.measure);
  const s = once(`s|${x.split}|${x.measure}`, () => series(rows, x.split, x.measure, periods, unit));
  const per = { hour: "per hour", day: "per day", week: "per week" }[unit];
  const pv = once(`p|${x.split}|${x.measure}`, () => pivot(rows, x.split, x.measure));
  const pick = (v) => {
    x.filters = { ...x.filters, [x.split]: [v] };
    update();
  };
  // KPIs and their trend, from the same rows
  const trend = (m) =>
    once(`t|${m}`, () =>
      series(rows, "", m, periods, unit, 1).points.map((p) => Object.values(p.values)[0] || 0),
    );
  const cmp = (m) => (prevRows ? delta(sum(rows, m), sum(prevRows, m)) : null);
  const money = isCopilot() ? "premium" : "cost";
  const ok = successRate(rows),
    okBefore = prevRows ? successRate(prevRows) : null;
  const flowRows = rows.filter((r) => r.source === "flows");
  return (
    <>
      <div className="mx-kpis">
        <Kpi
          hero
          label="AI uses"
          value={fmtValue("uses", sum(rows, "uses"))}
          change={cmp("uses")}
          sub={`${fmtValue("calls", sum(rows, "calls"))} model calls`}
          spark={trend("uses")}
        />
        <Kpi
          label="Tokens"
          value={fmtValue("tokens", sum(rows, "tokens"))}
          change={cmp("tokens")}
          upIsGood={false}
          sub={`${fmtValue(
            "tokens",
            rows.reduce((a, r) => a + (r.cached || 0), 0),
          )} from cache`}
          spark={trend("tokens")}
        />
        <Kpi
          label={MEASURES[money].label}
          value={fmtValue(money, sum(rows, money))}
          change={cmp(money)}
          upIsGood={false}
          sub={rows.length ? `${fmtValue(money, sum(rows, money) / rows.length)} per use` : ""}
          spark={trend(money)}
        />
        <Kpi
          label="Hours saved"
          value={fmtValue("hours", sum(rows, "hours"))}
          change={cmp("hours")}
          sub={rangeText(rows)}
          spark={trend("hours")}
        />
        <Kpi
          label="Success rate"
          value={ok == null ? "–" : Math.round(ok * 100) + "%"}
          change={ok != null && okBefore != null && okBefore > 0 ? (ok - okBefore) / okBefore : null}
          sub={`${flowRows.length} flow run${flowRows.length === 1 ? "" : "s"}, ${flowRows.filter((r) => r.state === "done").length} done`}
        />
      </div>

      <HoursBreakdown rows={rows} onHow={openHoursGuide} />

      <ValueCard rows={rows} prevRows={prevRows} />

      <div className="card mx-card">
        <Frame
          title={`${MEASURES[x.measure].label} over time`}
          sub={`${per}${x.split ? ", by " + dimLabel(x.split).toLowerCase() : ""}`}
          actions={
            <span className="mx-pickers">
              <label>
                <span>Measure</span>
                <select value={x.measure} onChange={(e) => ((x.measure = e.target.value), update())}>
                  {measureList().map((m) => (
                    <option key={m} value={m}>
                      {MEASURES[m].label}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                <span>Split by</span>
                <select value={x.split} onChange={(e) => ((x.split = e.target.value), update())}>
                  <option value="">Nothing</option>
                  {DIMENSIONS.map(([d, l]) => (
                    <option key={d} value={d}>
                      {l}
                    </option>
                  ))}
                </select>
              </label>
            </span>
          }
          table={<SeriesTable keys={s.keys} points={s.points} fmt={f} />}
        >
          <Legend keys={s.keys} slots={slots} />
          <StackedColumns
            keys={s.keys}
            points={s.points}
            slots={slots}
            fmt={f}
            integer={MEASURES[x.measure].integer}
          />
        </Frame>
      </div>

      <div className="mx-grid2">
        <div className="card mx-card">
          <Frame
            title={x.split ? `By ${dimLabel(x.split).toLowerCase()}` : "Total"}
            sub={`${MEASURES[x.measure].label.toLowerCase()} and share · click one to filter`}
            table={<PivotTable rows={pv} measure={x.measure} />}
          >
            {x.split ? (
              <RankBars
                rows={pv.slice(0, 10).map((p) => ({
                  key: p.key,
                  value: p[x.measure],
                  share: p.share,
                  color: colorOf(slots, p.key),
                }))}
                fmt={f}
                onPick={pick}
              />
            ) : (
              <p className="mx-big">{f(sum(rows, x.measure))}</p>
            )}
          </Frame>
        </div>
        <div className="card mx-card">
          <Frame
            title="When the AI is used"
            sub={`${MEASURES[x.measure].label.toLowerCase()} by weekday and hour, your local time`}
            table={<HeatTable grid={once(`h|${x.measure}`, () => heat(rows, x.measure))} fmt={f} />}
          >
            <Heatmap grid={once(`h|${x.measure}`, () => heat(rows, x.measure))} fmt={f} />
          </Frame>
        </div>
      </div>

      <div className="mx-grid2">
        <div className="card mx-card">
          <Frame
            title="Success rate"
            sub="done of finished, by where the AI was used"
            table={
              <PivotTable rows={once("p|source|uses", () => pivot(rows, "source", "uses"))} measure="uses" />
            }
          >
            <MeterList
              rows={once("p|source|uses", () => pivot(rows, "source", "uses")).map((p) => ({
                key: p.key,
                ratio: p.rows ? (p.rows - p.failed) / p.rows : 0,
                text: `${Math.round(p.rows ? ((p.rows - p.failed) / p.rows) * 100 : 0)}% of ${p.rows}`,
              }))}
            />
          </Frame>
        </div>
        <div className="card mx-card">
          <Frame
            title="Models"
            sub={`${MEASURES[x.measure].label.toLowerCase()} by model · click one to filter`}
            table={
              <PivotTable
                rows={once(`p|model|${x.measure}`, () => pivot(rows, "model", x.measure))}
                measure={x.measure}
              />
            }
          >
            <RankBars
              rows={once(`p|model|${x.measure}`, () => pivot(rows, "model", x.measure))
                .slice(0, 8)
                .map((p) => ({ key: p.key, value: p[x.measure], share: p.share }))}
              fmt={f}
              onPick={(v) => ((x.filters = { ...x.filters, model: [v] }), update())}
            />
          </Frame>
        </div>
      </div>

      {x.split && (
        <div className="card mx-card">
          <Frame
            title={`Breakdown by ${dimLabel(x.split).toLowerCase()}`}
            sub="every measure; click a heading to sort"
          >
            <PivotTable rows={pv} measure={x.measure} sortable />
          </Frame>
        </div>
      )}
    </>
  );
}

// PivotTable: one line per value, every measure, sortable
function PivotTable({ rows, measure, sortable }) {
  const x = mx();
  const cols = ["uses", "tokens", isCopilot() ? "premium" : "cost", "calls", "tools", "hours", "minutes"];
  const key = sortable && x.sort ? x.sort : measure;
  const sorted = [...rows].sort((a, b) =>
    key === "key" ? a.key.localeCompare(b.key) * (x.desc ? -1 : 1) : (b[key] - a[key]) * (x.desc ? 1 : -1),
  );
  const head = (k, l, num = true) => (
    <th key={k} className={num ? "num" : ""}>
      {sortable ? (
        <button
          className={"mx-sort" + (key === k ? " on" : "")}
          onClick={() => {
            x.desc = key === k ? !x.desc : true;
            x.sort = k;
            update();
          }}
        >
          {l} {key === k ? (x.desc ? "↓" : "↑") : ""}
        </button>
      ) : (
        l
      )}
    </th>
  );
  return (
    <div className="mx-scroll">
      <table className="table mx-table">
        <thead>
          <tr>
            {head("key", "Value", false)}
            {cols.map((c) => head(c, MEASURES[c].label))}
            <th className="num">Not done</th>
            <th className="num">Share</th>
          </tr>
        </thead>
        <tbody>
          {sorted.map((r) => (
            <tr key={r.key}>
              <td>
                <b>{r.key}</b>
              </td>
              {cols.map((c) => (
                <td key={c} className="num">
                  {fmtValue(c, r[c])}
                </td>
              ))}
              <td className="num">{r.failed || ""}</td>
              <td className="num">
                <span className="mx-share">
                  <span style={{ width: Math.round(r.share * 100) + "%" }} />
                </span>
                {Math.round(r.share * 100)}%
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function Metrics() {
  useEffect(() => {
    loadMetrics();
  }, []);
  const m = S.metrics;
  const x = mx();
  const all = S.mRows || NO_ROWS;
  // the app renders on every backend event: filter again only when the
  // rows or the filters change (filters are replaced, never changed in place)
  const rows = useMemo(() => applyFilters(all, x.filters), [all, x.filters]);
  const prevRows = useMemo(() => (S.mPrev ? applyFilters(S.mPrev, x.filters) : null), [S.mPrev, x.filters]);
  if (!m)
    return (
      <section className="view mx-view">
        <h1>Metrics</h1>
        <Skeleton rows={4} kind="card" />
      </section>
    );
  const max = Math.max(...m.perStep.map((p) => p.hours), 1);
  const csv = async () => {
    const cols = [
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
      "hoursHow",
      "ms",
    ];
    // the full rows, with how each one's hours were worked out (hoursHow),
    // which the packed rows leave out
    const full = backend.MetricsRows
      ? applyFilters((await backend.MetricsRows(S.mRange || {}).catch(() => null)) || rows, x.filters)
      : rows;
    const lines = [cols.join(","), ...full.map((r) => cols.map((c) => csvCell(r[c] ?? "")).join(","))];
    saveText("flowwright-ai-usage.csv", lines.join("\n") + "\n", "text/csv");
  };
  const S2 = (p) => <Stat cls="stat card" {...p} />;
  return (
    <section className={"view mx-view" + (S.metricsLoading ? " is-loading" : "")}>
      <header className="mx-head">
        <div>
          <h1>Metrics</h1>
          <p className="muted">
            Every use of the AI across the spec workflow, Ask AI, flows, chats, the designer and tools. Filter
            it, split it, and compare it with the period before.
          </p>
          <button className="link mx-howlink" onClick={openHoursGuide}>
            <Icon.info /> How are hours saved worked out?
          </button>
        </div>
        <div className="head-controls">
          <button
            className="btn secondary"
            onClick={() => leadershipReport(rows, prevRows)}
            disabled={!rows.length}
            title="A one-page report for leadership: headline figures, trend, top flows and how it is worked out. Opens in a browser; print it to PDF."
          >
            Leadership report
          </button>
          <button
            className="btn secondary"
            onClick={csv}
            disabled={!rows.length}
            title="Every use in this range and filter, one row each"
          >
            Download CSV
          </button>
        </div>
      </header>
      <RangeBar />
      <FilterBar rows={all} />
      {rows.length ? (
        <Explorer all={all} rows={rows} prevRows={prevRows} />
      ) : (
        <div className="card">
          <EmptyState
            compact
            title={all.length ? "Nothing matches these filters" : "No use of the AI in this range"}
          >
            {all.length
              ? "Clear a filter above to see more."
              : "Metrics fill in as you use the AI: workflow steps, Ask AI, flows and chats. Try a longer range above."}
          </EmptyState>
        </div>
      )}

      <h2 className="mx-section">Flows</h2>
      <div className="stats">
        {S2({
          v: m.flows?.executed || 0,
          l: "Flow runs",
          sub: `${m.flows?.completed || 0} completed · ${m.flows?.failed || 0} failed · ${m.flows?.stopped || 0} stopped`,
        })}
        {S2({
          v: (m.flows?.hoursSaved || 0).toFixed(1) + " h",
          l: "Hours saved by flows",
          sub:
            `${(m.flows?.projectHours || 0).toFixed(1)} h in this project` +
            (m.flows?.hoursSaved > 0
              ? ` · ${Math.round(((m.flows.hoursOwnerSet || 0) / m.flows.hoursSaved) * 100)}% from owners' figures`
              : "") +
            (m.flows?.hoursReview > 0
              ? ` · ${(m.flows.hoursSaved - m.flows.hoursReview).toFixed(1)} h net of review`
              : ""),
        })}
        {S2({ v: m.flows?.toolExecutions || 0, l: "Tool runs", sub: `${m.flows?.aiCalls || 0} AI calls` })}
        {S2({
          v: isCopilot()
            ? m.flows?.usage?.premium_requests || 0
            : "$" + (m.flows?.usage?.cost_usd || 0).toFixed(2),
          l: isCopilot() ? "Premium requests" : "Cost of flow runs",
          sub: fmtK((m.flows?.usage?.input_tokens || 0) + (m.flows?.usage?.output_tokens || 0)) + " tokens",
        })}
      </div>
      {m.flows?.top?.length > 0 && (
        <div className="mx-grid2">
          <div className="card mx-card">
            <h3>Hours saved by flow</h3>
            <p className="wf-desc">
              The manual work each flow replaced, net of review time, in this range and filter.
            </p>
            <FlowHours flows={topFlows(rows)} />
          </div>
          <div className="card mx-card">
            <h3>Flows by runs</h3>
            <div className="mx-scroll">
              <table className="table mx-table">
                <thead>
                  <tr>
                    <th>Flow</th>
                    <th className="num">Runs</th>
                    <th className="num">Done</th>
                    <th className="num">{isCopilot() ? "Premium" : "Cost"}</th>
                    <th>Last run</th>
                    <th title="The manual work one run replaces, and where the figure comes from">Per run</th>
                  </tr>
                </thead>
                <tbody>
                  {m.flows.top.map((t) => (
                    <tr key={t.flow}>
                      <td>
                        <b>{t.flow}</b>
                      </td>
                      <td className="num">{t.runs}</td>
                      <td className="num">{Math.round((t.completed / t.runs) * 100)}%</td>
                      <td className="num">{isCopilot() ? t.premium : "$" + t.costUsd.toFixed(2)}</td>
                      <td className="muted">{new Date(t.last).toLocaleDateString()}</td>
                      <td>
                        <MinutesCell t={t} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      <h2 className="mx-section">Spec workflow</h2>
      <div className="stats">
        {S2({ v: m.allTime.timesUsed, l: "Workflows completed", sub: "implemented to the end" })}
        {S2({
          v: m.allTime.hoursSaved.toFixed(1) + " h",
          l: "Hours saved",
          sub: "all projects, flows included",
        })}
        {S2({ v: m.project.filesCreated, l: "Files created", sub: "by the agent, this project" })}
        {S2({
          v: m.project.rules,
          l: "Functionality rules",
          sub: `${m.project.files} files in the project`,
        })}
      </div>
      <div className="mx-grid2">
        <div className="card mx-card">
          <h3>Hours saved by step</h3>
          <p className="wf-desc">
            Team estimate of manual effort for each step, credited once per approved step.{" "}
            <button className="link" onClick={openHoursGuide}>
              How it is worked out
            </button>
          </p>
          {m.perStep.map((p) => (
            <div className="bar-row" key={p.step}>
              <span className="bar-label">{TITLE[p.step] || p.step}</span>
              <span className="bar-track">
                <span className="bar-fill" style={{ width: (p.hours / max) * 100 + "%" }} />
              </span>
              <span className="bar-value">{p.hours} h</span>
            </div>
          ))}
        </div>
        <div className="card mx-card">
          <h3>Recent workflow runs</h3>
          {m.recent.length ? (
            <div className="mx-scroll">
              <table className="table mx-table">
                <thead>
                  <tr>
                    <th>Project</th>
                    <th>Last activity</th>
                    <th className="num">Steps</th>
                    <th className="num">Files</th>
                    <th className="num">Hours</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {m.recent.map((r) => (
                    <tr key={r.name + r.at}>
                      <td>{r.name}</td>
                      <td className="muted">{new Date(r.at).toLocaleDateString()}</td>
                      <td className="num">
                        {r.approved}/{r.steps}
                      </td>
                      <td className="num">{r.files}</td>
                      <td className="num">{r.hours.toFixed(1)}</td>
                      <td>
                        <Pill
                          s={r.status === "done" ? "done" : r.status === "failed" ? "failed" : "paused"}
                        />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <EmptyState
              compact
              title="No workflow runs in this range"
              actions={[["Run a workflow step", () => ((S.view = "workflow"), update())]]}
            >
              Steps appear here as you run the spec workflow.
            </EmptyState>
          )}
        </div>
      </div>
    </section>
  );
}

// ValueCard: hours saved as money, beside the AI's cost (Return on
// investment). The rates are set here, kept on this computer.
function ValueCard({ rows, prevRows }) {
  const v = S.mValue || DEFAULT_VALUE;
  const f = valueOf(rows, v);
  const before = prevRows ? valueOf(prevRows, v) : null;
  const ch = (a, b) => (before && b > 0 ? (a - b) / b : null);
  const editing = S.mValueEdit;
  const edit = () => {
    S.mValueEdit = { ...v };
    update();
  };
  return (
    <div className="card mx-card mx-value">
      <div className="mx-value-head">
        <div>
          <h3>Return on investment</h3>
          <p className="wf-desc">
            Hours saved valued at{" "}
            {v.hourlyRate ? money(v.hourlyRate, v.currency) + " an hour" : "your hourly rate"}, beside what
            the AI cost in this range and filter.{" "}
            <button
              className="link"
              onClick={() => import("./HoursGuide.jsx").then((m) => m.openHoursGuide())}
            >
              How it is worked out
            </button>
          </p>
        </div>
        {!editing && (
          <button className="btn secondary btn-sm" onClick={edit}>
            {v.hourlyRate ? "Edit rates" : "Set an hourly rate"}
          </button>
        )}
      </div>
      {editing ? (
        <ValueForm />
      ) : v.hourlyRate ? (
        <div className="mx-kpis mx-value-kpis">
          <Kpi
            label="Value of time saved"
            value={money(f.value, v.currency)}
            change={ch(f.value, before?.value)}
            sub={`${f.hours.toFixed(1)} h × ${money(v.hourlyRate, v.currency)}`}
          />
          <Kpi
            label="AI cost"
            value={money(f.cost, v.currency)}
            change={ch(f.cost, before?.cost)}
            upIsGood={false}
            sub={[
              f.usd ? "$" + f.usd.toFixed(2) + " in API usage" : "",
              f.premium ? `${f.premium} premium requests × ${money(v.premiumPrice, v.currency)}` : "",
            ]
              .filter(Boolean)
              .join(" · ")}
          />
          <Kpi
            label="AI cost per hour saved"
            value={money(f.perHour, v.currency)}
            upIsGood={false}
            sub="what one hour of saved work cost"
          />
          <Kpi
            hero
            label="Return"
            value={ratioText(f.ratio)}
            sub={
              f.ratio
                ? `${money(f.net, v.currency)} net · value per unit of AI cost`
                : "needs hours saved and a cost"
            }
          />
        </div>
      ) : null}
      {!editing &&
        (v.hourlyRate ? (
          <ValueBars value={f.value} cost={f.cost} currency={v.currency} ratio={f.ratio} />
        ) : (
          <p className="muted mx-value-empty">
            Set what an hour of your people&apos;s work costs to see the value of the {f.hours.toFixed(1)}{" "}
            hours saved in this range, the AI&apos;s cost beside it, and the return.
          </p>
        ))}
    </div>
  );
}

function ValueForm() {
  const e = S.mValueEdit;
  const set = (k) => (ev) => {
    e[k] = ev.target.type === "number" ? +ev.target.value : ev.target.value;
    update();
  };
  const save = async () => {
    try {
      S.mValue = await backend.SaveMetricsValue({
        hourlyRate: +e.hourlyRate || 0,
        currency: (e.currency || "USD").trim().toUpperCase(),
        premiumPrice: +e.premiumPrice || 0,
        usdRate: +e.usdRate || 1,
      });
      S.mValueEdit = null;
      update();
    } catch (err) {
      toast(errMsg(err), "error");
    }
  };
  const cur = (e.currency || "USD").toUpperCase();
  return (
    <div className="mx-value-form">
      <label>
        <span>Hourly rate</span>
        <input
          type="number"
          min="0"
          step="1"
          value={e.hourlyRate || ""}
          placeholder="e.g. 85"
          onChange={set("hourlyRate")}
        />
        <small>the loaded cost of an hour of your people&apos;s work</small>
      </label>
      <label>
        <span>Currency</span>
        <input value={e.currency} maxLength={3} onChange={set("currency")} placeholder="USD" />
        <small>a three-letter code: USD, EUR, GBP, INR…</small>
      </label>
      {cur !== "USD" && (
        <label>
          <span>1 USD in {cur}</span>
          <input type="number" min="0" step="0.0001" value={e.usdRate || ""} onChange={set("usdRate")} />
          <small>the AI&apos;s cost is recorded in US dollars</small>
        </label>
      )}
      <label>
        <span>Premium request price ({cur})</span>
        <input
          type="number"
          min="0"
          step="0.01"
          value={e.premiumPrice ?? ""}
          onChange={set("premiumPrice")}
        />
        <small>for GitHub Copilot, which counts requests, not money</small>
      </label>
      <div className="mx-value-acts">
        <button className="btn primary btn-sm" onClick={save}>
          Save
        </button>
        <button
          className="btn secondary btn-sm"
          onClick={() => {
            S.mValueEdit = null;
            update();
          }}
        >
          Cancel
        </button>
      </div>
    </div>
  );
}

// MinutesCell: a flow's manual minutes per run and where they come from;
// an estimate can be replaced by the owner's figure in the flow
function MinutesCell({ t }) {
  if (!t.minutesFrom) return <span className="muted">–</span>;
  const owner = t.minutesFrom === "owner";
  return (
    <span className="mx-minutes">
      {t.minutesEach} min{" "}
      <span
        className={"badge " + (owner ? "mx-badge-owner" : "mx-badge-est")}
        title={
          owner
            ? "Set by the flow's owner: Manual work one run replaces"
            : "Estimated from the flow's steps: the owner has not set it"
        }
      >
        {owner ? "owner-set" : "estimated"}
      </span>
      {!owner && S.mFlowIds?.has(t.flow) && (
        <button
          className="link"
          title="Open the flow to set the manual work one run replaces"
          onClick={() => {
            openFlowInDesigner(t.flow, "", { settings: true });
            toast("Set “Manual work one run replaces” in Flow settings.");
          }}
        >
          Set
        </button>
      )}
    </span>
  );
}

// rangeText: the headline's range (metricsValue.hoursRange)
function rangeText(rows) {
  const r = hoursRange(rows);
  if (!r.high) return "flows, approved steps and reported answers";
  const f = (v) => (v >= 100 ? Math.round(v).toLocaleString() : v.toFixed(1));
  return r.low < r.high - 0.05
    ? `likely ${f(r.low)}–${f(r.high)} h`
    : "flows, approved steps and reported answers";
}

// leadershipReport: the one-page report for the rows in view, saved as HTML
async function leadershipReport(rows, prevRows) {
  const rules = await backend.HoursSavedRules?.().catch(() => null);
  const f = mx().filters || {};
  const filtered = Object.entries(f)
    .filter(([, v]) => v?.length)
    .map(([k, v]) => `${dimLabel(k)}: ${v.join(", ")}`)
    .join("; ");
  const period = S.metricsShown || "All time";
  const html = reportHTML({ rows, prevRows, period, value: S.mValue || DEFAULT_VALUE, rules, filtered });
  const day = new Date().toISOString().slice(0, 10);
  await saveText(`flowwright-hours-saved-${day}.html`, html, "text/html");
}
