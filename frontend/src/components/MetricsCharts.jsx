// Charts for Activity › Metrics' explorer, built to the dataviz rules:
// one axis; categorical colours in a fixed, validated order (--cat-1…8 in
// metrics.css, stepped separately for dark), "Other" in neutral gray; a
// legend for two or more series; 2px surface gaps between stacked
// segments; 4px rounded data-ends; a hover and focus tooltip listing every
// series; a table view for every chart; text in text colours only.
import { useEffect, useRef, useState } from "react";

export function useWidth() {
  const ref = useRef(null),
    [w, setW] = useState(0);
  useEffect(() => {
    if (!ref.current) return undefined;
    const ro = new ResizeObserver(([e]) => setW(Math.floor(e.contentRect.width)));
    ro.observe(ref.current);
    return () => ro.disconnect();
  }, []);
  return [ref, w];
}

// nice axis: 0 and 3-4 round steps up to a round top
export function niceTicks(max, integer) {
  if (!(max > 0)) return [0, 1];
  const raw = max / 4,
    mag = Math.pow(10, Math.floor(Math.log10(raw)));
  let step = [1, 2, 2.5, 5, 10].map((f) => f * mag).find((s) => s >= raw);
  if (integer) step = Math.max(1, Math.ceil(step));
  const out = [];
  for (let v = 0; v <= max + step * 0.001; v += step) out.push(+v.toFixed(10));
  if (out[out.length - 1] < max) out.push(+(out[out.length - 1] + step).toFixed(10));
  return out;
}

// the colour of a series: its slot, else neutral ("Other", the tail)
export const colorOf = (slots, key) =>
  key !== "Other" && slots[key] !== undefined ? `var(--cat-${slots[key] + 1})` : "var(--cat-other)";

// Legend: a swatch and a name per series, in the order drawn
export function Legend({ keys, slots }) {
  if (keys.length < 2) return null;
  return (
    <ul className="mx-legend" aria-label="Legend">
      {keys.map((k) => (
        <li key={k}>
          <i style={{ background: colorOf(slots, k) }} aria-hidden="true" />
          {k}
        </li>
      ))}
    </ul>
  );
}

// Sparkline: a quiet trend for a stat tile (the last point in the accent)
export function Sparkline({ values, width = 96, height = 28 }) {
  if (!values || values.length < 2) return null;
  const max = Math.max(...values, 0) || 1,
    n = values.length;
  const x = (i) => 2 + ((width - 6) * i) / (n - 1),
    y = (v) => height - 3 - (v / max) * (height - 6);
  const d = values.map((v, i) => `${i ? "L" : "M"}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join(" ");
  return (
    <svg className="mx-spark" width={width} height={height} aria-hidden="true">
      <path d={d} />
      <circle cx={x(n - 1)} cy={y(values[n - 1])} r={3} />
    </svg>
  );
}

// Kpi: a stat tile: label, value, change against the period before, trend
export function Kpi({ label, value, change, upIsGood = true, sub, spark, hero }) {
  let cls = "mx-delta",
    txt = "";
  if (change != null && isFinite(change)) {
    const up = change > 0.0005,
      down = change < -0.0005;
    const pct = Math.abs(change * 100);
    const size =
      change >= 2 ? (1 + change).toFixed(1).replace(/\.0$/, "") + "×" : pct.toFixed(pct < 10 ? 1 : 0) + "%";
    txt = (up ? "▲ " : down ? "▼ " : "") + size;
    cls += up === upIsGood && (up || down) ? " good" : up || down ? " bad" : "";
  }
  return (
    <div className={"mx-kpi" + (hero ? " hero" : "")}>
      <span className="mx-kpi-label">{label}</span>
      <span className="mx-kpi-value">{value}</span>
      <span className="mx-kpi-foot">
        {txt ? (
          <span className={cls} title="Against the period of the same length just before">
            {txt}
          </span>
        ) : null}
        {sub && <span className="mx-kpi-sub">{sub}</span>}
      </span>
      <Sparkline values={spark} />
    </div>
  );
}

// Frame: a chart's title, a Chart/Table switch, and the chart or its table
export function Frame({ title, sub, actions, table, children }) {
  const [asTable, setAsTable] = useState(false);
  return (
    <figure className="mx-frame">
      <figcaption className="mx-frame-head">
        <span className="mx-frame-title">
          <b>{title}</b>
          {sub && <small>{sub}</small>}
        </span>
        <span className="mx-frame-acts">
          {actions}
          {table && (
            <span className="seg mx-seg" role="group" aria-label="Show as">
              <button aria-pressed={!asTable} onClick={() => setAsTable(false)}>
                Chart
              </button>
              <button aria-pressed={asTable} onClick={() => setAsTable(true)}>
                Table
              </button>
            </span>
          )}
        </span>
      </figcaption>
      {asTable && table ? <div className="mx-table-wrap">{table}</div> : children}
    </figure>
  );
}

const M = { top: 12, right: 12, bottom: 26, left: 52 };

// StackedColumns: the measure per period, one stacked segment per series.
// points: [{ key, label, short, values: { series: value } }]
export function StackedColumns({ keys, points, slots, fmt, integer, height = 260 }) {
  const [ref, w] = useWidth(),
    [hover, setHover] = useState(-1);
  const pw = Math.max(0, w - M.left - M.right),
    ph = height - M.top - M.bottom;
  const totals = points.map((p) => keys.reduce((a, k) => a + (p.values[k] || 0), 0));
  const ticks = niceTicks(Math.max(0, ...totals), integer),
    top = ticks[ticks.length - 1] || 1;
  const band = points.length ? pw / points.length : 0,
    bw = Math.max(2, Math.min(24, band * 0.62)),
    y = (v) => M.top + ph - (v / top) * ph,
    every = Math.max(1, Math.ceil(points.length / Math.max(2, Math.floor(pw / 72))));
  const GAP = 2;
  return (
    <div className="mx-plot" ref={ref} onMouseLeave={() => setHover(-1)}>
      {w > 0 && (
        <svg width={w} height={height} role="img" aria-label="Stacked columns over time">
          {ticks.map((t) => (
            <g key={t}>
              <line className="mx-grid" x1={M.left} x2={w - M.right} y1={y(t)} y2={y(t)} />
              <text className="mx-tick" x={M.left - 8} y={y(t)} dy="0.32em" textAnchor="end">
                {fmt(t)}
              </text>
            </g>
          ))}
          {points.map((p, i) => {
            const cx = M.left + band * i + band / 2;
            let base = M.top + ph;
            const segs = keys
              .map((k) => [k, p.values[k] || 0])
              .filter(([, v]) => v > 0)
              .map(([k, v], j, arr) => {
                const h = (v / top) * ph,
                  topSeg = j === arr.length - 1;
                const y1 = base - h,
                  gap = j > 0 ? GAP : 0; // the surface gap between segments
                const hh = Math.max(0, h - gap);
                const r = topSeg ? Math.min(4, hh, bw / 2) : 0;
                const yb = base - gap;
                const d = r
                  ? `M${cx - bw / 2},${yb} V${y1 + r} a${r},${r} 0 0 1 ${r},${-r} H${cx + bw / 2 - r} a${r},${r} 0 0 1 ${r},${r} V${yb} Z`
                  : `M${cx - bw / 2},${yb} V${y1} H${cx + bw / 2} V${yb} Z`;
                base = y1;
                return hh > 0 ? <path key={k} d={d} style={{ fill: colorOf(slots, k) }} /> : null;
              });
            return (
              <g key={p.key} className={"mx-col" + (hover === i ? " on" : hover >= 0 ? " off" : "")}>
                {segs}
                {(i % every === 0 || i === points.length - 1) && (
                  <text className="mx-tick" x={cx} y={height - 8} textAnchor="middle">
                    {p.short}
                  </text>
                )}
                <rect
                  className="mx-hit"
                  x={M.left + band * i}
                  y={M.top}
                  width={band}
                  height={ph}
                  tabIndex={0}
                  aria-label={`${p.label}: ${fmt(totals[i])}`}
                  onMouseEnter={() => setHover(i)}
                  onFocus={() => setHover(i)}
                  onBlur={() => setHover(-1)}
                />
              </g>
            );
          })}
          <line className="mx-axis" x1={M.left} x2={w - M.right} y1={M.top + ph} y2={M.top + ph} />
        </svg>
      )}
      {hover >= 0 && points[hover] && (
        <div
          className="mx-tip"
          style={{ left: Math.min(Math.max(M.left + band * hover + band / 2, 90), w - 90) }}
          role="status"
        >
          <span className="mx-tip-head">{points[hover].label}</span>
          <b className="mx-tip-total">{fmt(totals[hover])}</b>
          {keys.length > 1 &&
            keys
              .filter((k) => points[hover].values[k] > 0)
              .map((k) => (
                <span key={k} className="mx-tip-row">
                  <i style={{ background: colorOf(slots, k) }} aria-hidden="true" />
                  <b>{fmt(points[hover].values[k])}</b>
                  <span>{k}</span>
                </span>
              ))}
        </div>
      )}
    </div>
  );
}

// SeriesTable: the stacked chart's table view
export function SeriesTable({ keys, points, fmt }) {
  return (
    <table className="table mx-table">
      <thead>
        <tr>
          <th>Period</th>
          {keys.map((k) => (
            <th key={k} className="num">
              {k}
            </th>
          ))}
          {keys.length > 1 && <th className="num">Total</th>}
        </tr>
      </thead>
      <tbody>
        {points.map((p) => (
          <tr key={p.key}>
            <td>{p.label}</td>
            {keys.map((k) => (
              <td key={k} className="num">
                {fmt(p.values[k] || 0)}
              </td>
            ))}
            {keys.length > 1 && (
              <td className="num">{fmt(keys.reduce((a, k) => a + (p.values[k] || 0), 0))}</td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

const DAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

// Heatmap: the measure by weekday and hour, one blue, more is darker
export function Heatmap({ grid, fmt }) {
  const [ref, w] = useWidth(),
    [hover, setHover] = useState(null);
  const max = Math.max(0, ...grid.flat());
  const left = 36,
    topPad = 4,
    cw = Math.max(8, Math.floor((w - left - 4) / 24)),
    ch = Math.min(26, Math.max(14, cw)),
    height = topPad + ch * 7 + 22;
  const step = (v) => (v <= 0 ? 0 : 1 + Math.min(6, Math.floor((v / (max || 1)) * 6.999)));
  return (
    <div className="mx-plot" ref={ref} onMouseLeave={() => setHover(null)}>
      {w > 0 && (
        <svg width={w} height={height} role="img" aria-label="Activity by weekday and hour">
          {grid.map((row, d) => (
            <g key={d}>
              <text
                className="mx-tick"
                x={left - 8}
                y={topPad + d * ch + ch / 2}
                dy="0.32em"
                textAnchor="end"
              >
                {DAYS[d]}
              </text>
              {row.map((v, h) => (
                <rect
                  key={h}
                  className={"mx-cell s" + step(v) + (hover && hover[0] === d && hover[1] === h ? " on" : "")}
                  x={left + h * cw + 1}
                  y={topPad + d * ch + 1}
                  width={cw - 2}
                  height={ch - 2}
                  rx={3}
                  tabIndex={v > 0 ? 0 : -1}
                  aria-label={`${DAYS[d]} ${h}:00: ${fmt(v)}`}
                  onMouseEnter={() => setHover([d, h])}
                  onFocus={() => setHover([d, h])}
                  onBlur={() => setHover(null)}
                />
              ))}
            </g>
          ))}
          {[0, 6, 12, 18, 23].map((h) => (
            <text key={h} className="mx-tick" x={left + h * cw + cw / 2} y={height - 6} textAnchor="middle">
              {h === 0 ? "12a" : h === 12 ? "12p" : h < 12 ? h + "a" : h - 12 + "p"}
            </text>
          ))}
        </svg>
      )}
      {hover && (
        <div
          className="mx-tip"
          style={{
            left: Math.min(Math.max(left + hover[1] * cw + cw / 2, 80), w - 80),
            top: topPad + hover[0] * ch + ch + 6,
          }}
          role="status"
        >
          <b className="mx-tip-total">{fmt(grid[hover[0]][hover[1]])}</b>
          <span className="mx-tip-head">
            {DAYS[hover[0]]}, {hover[1]}:00–{hover[1] + 1}:00
          </span>
        </div>
      )}
      <div className="mx-heat-key" aria-hidden="true">
        <span>Less</span>
        {[1, 2, 3, 4, 5, 6, 7].map((s) => (
          <i key={s} className={"mx-cell-key s" + s} />
        ))}
        <span>More</span>
      </div>
    </div>
  );
}

// HeatTable: the heatmap's table view (the busy cells, busiest first)
export function HeatTable({ grid, fmt }) {
  const cells = grid
    .flatMap((row, d) => row.map((v, h) => ({ d, h, v })))
    .filter((c) => c.v > 0)
    .sort((a, b) => b.v - a.v);
  return (
    <table className="table mx-table">
      <thead>
        <tr>
          <th>Day</th>
          <th>Hour</th>
          <th className="num">Value</th>
        </tr>
      </thead>
      <tbody>
        {cells.map((c) => (
          <tr key={c.d + "-" + c.h}>
            <td>{DAYS[c.d]}</td>
            <td>
              {c.h}:00–{c.h + 1}:00
            </td>
            <td className="num">{fmt(c.v)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

// MeterList: a ratio per named row (e.g. success rate), bars aligned
export function MeterList({ rows }) {
  return (
    <div className="mx-meters">
      {rows.map((r) => (
        <div key={r.key} className="mx-meter" title={`${r.key}: ${r.text}`}>
          <span className="mx-meter-name">{r.key}</span>
          <span className={"mx-meter-track" + (r.ratio < 0.7 ? " warn" : "")}>
            <span style={{ width: Math.max(1, r.ratio * 100) + "%" }} />
          </span>
          <span className="mx-meter-val">{r.text}</span>
        </div>
      ))}
    </div>
  );
}

// RankBars: a ranked list, one hue, the value at each bar's tip and its share
export function RankBars({ rows, fmt, onPick }) {
  const max = Math.max(0, ...rows.map((r) => r.value)) || 1;
  return (
    <div className="mx-rank">
      {rows.map((r) => (
        <button
          key={r.key}
          type="button"
          className="mx-rank-row"
          title={onPick ? `Show only ${r.key}` : r.key}
          onClick={onPick ? () => onPick(r.key) : undefined}
          disabled={!onPick}
        >
          <span className="mx-rank-name">
            {r.color && <i style={{ background: r.color }} aria-hidden="true" />}
            {r.key}
          </span>
          <span className="mx-rank-track">
            <span className="mx-rank-fill" style={{ width: Math.max(0.5, (r.value / max) * 100) + "%" }} />
          </span>
          <span className="mx-rank-val">
            {fmt(r.value)}
            {r.share != null && <small>{Math.round(r.share * 100)}%</small>}
          </span>
        </button>
      ))}
    </div>
  );
}
