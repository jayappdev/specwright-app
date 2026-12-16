// A dashboard's tiles, as the backend's tile views describe them
// (internal/dashboard/view.go): a stat, a chart, a paged table, text, the
// flows' status, and under any of them the one-line note that says why
// the data is missing, old or not from the newest run, with one action.
import { useEffect, useState } from "react";
import { backend } from "../../api/backend.js";
import { errMsg, toast } from "../../store.js";
import { ColumnChart, LineChart, BarList, compact } from "../../components/Charts.jsx";
import { Sparkline } from "../../components/MetricsCharts.jsx";
import { RenderPreview } from "../../ContentView.jsx";
import { openFlowRunner, showFlowRun } from "../flowrun/model.jsx";

const fmtNum = (v) => compact(v);

// the action a note offers
function NoteAction({ t, onEdit }) {
  if (t.action === "run" && t.flow)
    return (
      <button className="link" onClick={() => openFlowRunner(t.flow)}>
        Run it
      </button>
    );
  if (t.action === "open-run" && t.actionRun)
    return (
      <button className="link" onClick={() => showFlowRun(t.actionRun)}>
        {t.note?.startsWith("Waiting for your review") ? "Review" : "Open the run"}
      </button>
    );
  if (t.action === "edit" && onEdit)
    return (
      <button className="link" onClick={onEdit}>
        Edit the tile
      </button>
    );
  return null;
}

function Note({ t, onEdit }) {
  if (!t.note) return null;
  const icon = t.updating ? "↻" : t.tone === "error" ? "✕" : t.tone === "warn" ? "▲" : "○";
  return (
    <div className={"db-note " + (t.tone || "info")} role="status">
      <span aria-hidden="true">{icon}</span>
      <span>
        {t.note} <NoteAction t={t} onEdit={onEdit} />
      </span>
    </div>
  );
}

function Change({ c }) {
  if (c == null || !isFinite(c)) return null;
  const up = c > 0.0005,
    down = c < -0.0005,
    pct = Math.abs(c * 100);
  return (
    <span className="db-change" title="Against the run before">
      {up ? "▲ " : down ? "▼ " : ""}
      {pct.toFixed(pct < 10 ? 1 : 0)}% since the run before
    </span>
  );
}

function StatBody({ t }) {
  if (!t.value) return null;
  return (
    <div className="db-stat">
      <span className="db-stat-value">{t.value}</span>
      <span className="db-stat-foot">
        <Change c={t.change} />
        <Sparkline values={t.spark} />
      </span>
    </div>
  );
}

function ChartBody({ t, tile }) {
  if (!t.points?.length) return null;
  const what = tile?.value || "count()",
    sub = t.chart === "trend" ? "over the last runs" : tile?.by ? "by " + tile.by : "";
  const points = t.points.map((p, i) => ({
    key: i + ":" + p.label,
    label: p.label,
    short: p.label,
    value: p.value,
  }));
  if (t.chart === "bar") return <BarList title={what} sub={sub} rows={points} fmt={fmtNum} />;
  if (t.chart === "column")
    return (
      <ColumnChart title={what} sub={sub} points={points} fmt={fmtNum} height={Math.max(140, t.h * 56)} />
    );
  return <LineChart title={what} sub={sub} points={points} fmt={fmtNum} height={Math.max(140, t.h * 56)} />;
}

// TableBody: the first page comes with the tile; sorting, searching and
// other pages ask the backend for just that page.
function TableBody({ t, dashId }) {
  const [page, setPage] = useState(t.table),
    [q, setQ] = useState({ page: 1, size: t.table?.size || 10, sort: "", desc: false, search: "" });
  useEffect(() => setPage(t.table), [t.table]);
  const ask = async (next) => {
    setQ(next);
    try {
      setPage(await backend.DashboardRows(dashId, t.id, next));
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  if (!page) return null;
  const pages = Math.max(1, Math.ceil(page.total / page.size)),
    from = page.total ? (page.page - 1) * page.size + 1 : 0,
    to = Math.min(page.total, page.page * page.size);
  return (
    <div className="db-table">
      <div className="db-table-wrap">
        <table className="table">
          <thead>
            <tr>
              {page.columns.map((c) => (
                <th key={c} aria-sort={q.sort === c ? (q.desc ? "descending" : "ascending") : "none"}>
                  <button
                    className="link db-sort"
                    onClick={() => ask({ ...q, page: 1, sort: c, desc: q.sort === c ? !q.desc : false })}
                  >
                    {c}
                    {q.sort === c ? (q.desc ? " ▾" : " ▴") : ""}
                  </button>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {page.rows.map((r, i) => (
              <tr key={i}>
                {r.map((c, j) => (
                  <td key={j} className={/^-?[\d,.]+%?$/.test(c) ? "num" : ""}>
                    {c}
                  </td>
                ))}
              </tr>
            ))}
            {page.rows.length === 0 && (
              <tr>
                <td colSpan={page.columns.length} className="muted">
                  No rows match.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      <div className="db-table-foot">
        <input
          type="search"
          placeholder="Search"
          aria-label={"Search " + (t.title || "the table")}
          value={q.search}
          onChange={(e) => ask({ ...q, page: 1, search: e.target.value })}
        />
        <span className="muted">
          {from}–{to} of {page.total.toLocaleString()}
        </span>
        <button
          className="link"
          disabled={page.page <= 1}
          aria-label="Previous page"
          onClick={() => ask({ ...q, page: page.page - 1 })}
        >
          ‹
        </button>
        <button
          className="link"
          disabled={page.page >= pages}
          aria-label="Next page"
          onClick={() => ask({ ...q, page: page.page + 1 })}
        >
          ›
        </button>
      </div>
    </div>
  );
}

const STATE_WORD = { done: "✓ Done", failed: "✕ Failed", stopped: "■ Stopped", interrupted: "■ Interrupted" };
const LIVE_WORD = { running: "↻ Running", review: "⏸ Waiting for your review", scheduled: "◷ Set to run" };

function StatusBody({ t }) {
  if (!t.flows?.length) return null;
  return (
    <ul className="db-status">
      {t.flows.map((f) => (
        <li key={f.id}>
          <b>{f.name}</b>
          <span className={"db-status-state " + (f.live ? "live" : f.lastState || "never")}>
            {f.live
              ? LIVE_WORD[f.live.status] || f.live.status
              : f.lastState
                ? STATE_WORD[f.lastState] || f.lastState
                : "○ Never run"}
          </span>
          <span className="muted">
            {f.lastAt && !f.live
              ? new Date(f.lastAt).toLocaleString([], { dateStyle: "medium", timeStyle: "short" })
              : ""}
          </span>
          {!f.exists ? (
            <span className="muted">gone</span>
          ) : f.live ? (
            <button className="link" onClick={() => showFlowRun(f.live.run)}>
              Open
            </button>
          ) : (
            <button className="link" onClick={() => openFlowRunner(f.id)}>
              Run
            </button>
          )}
        </li>
      ))}
    </ul>
  );
}

// Tile: one box on the page. tile is its design (for a chart's labels),
// t its view now.
export function Tile({ t, tile, dashId, selected, onSelect, onEdit }) {
  if (t.state === "hidden" && !onSelect) return null;
  const body =
    t.state === "waiting" ? (
      <div className="db-placeholder" aria-hidden="true">
        <i />
        <i />
      </div>
    ) : t.type === "stat" ? (
      <StatBody t={t} />
    ) : t.type === "chart" ? (
      <ChartBody t={t} tile={tile} />
    ) : t.type === "table" ? (
      <TableBody t={t} dashId={dashId} />
    ) : t.type === "text" ? (
      t.text ? (
        <div className="db-text">
          <RenderPreview text={t.text} format="md" />
        </div>
      ) : null
    ) : t.type === "status" ? (
      <StatusBody t={t} />
    ) : null;
  return (
    <section
      className={
        "db-tile db-t-" +
        t.type +
        (t.state === "waiting" ? " waiting" : "") +
        (t.state === "hidden" ? " hidden" : "") +
        (selected ? " sel" : "")
      }
      style={{ "--w": t.w, "--h": t.h }}
      data-tile={t.id}
      aria-label={t.title || t.type}
      onClick={onSelect ? () => onSelect(t.id) : undefined}
    >
      {t.updating && <div className="db-progress" aria-hidden="true" />}
      <header className="db-tile-head">
        <h3>{t.title || (t.type === "status" ? "Flows" : t.flowName || "Untitled")}</h3>
        {t.flowName && t.ago && (
          <span className="muted db-src" title={t.at ? new Date(t.at).toLocaleString() : ""}>
            {t.flowName} · {t.ago}
          </span>
        )}
        {t.state === "hidden" && <span className="muted db-src">hidden now</span>}
      </header>
      {body}
      <Note t={t} onEdit={onEdit} />
    </section>
  );
}

export const TILE_ICON = { stat: "▣", table: "☰", chart: "▥", text: "¶", status: "✓" };
