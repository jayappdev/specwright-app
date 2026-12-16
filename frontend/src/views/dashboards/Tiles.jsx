// A dashboard's tiles, as the backend's tile views describe them
// (internal/dashboard/view.go): a stat, a chart, a paged table, text, the
// flows' status, and under any of them the one-line note that says why
// the data is missing, old or not from the newest run, with one action.
import { AlertBadge } from "./Alerts.jsx";
import { Menu } from "../../ui.jsx";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { HtmlFrame } from "../../Diagrams.jsx";
import { backend } from "../../api/backend.js";
import { errMsg, toast } from "../../store.js";
import { ColumnChart, LineChart, BarList, compact } from "../../components/Charts.jsx";
import { Sparkline } from "../../components/MetricsCharts.jsx";
import { RenderPreview } from "../../ContentView.jsx";
import { openFlowRunner, showFlowRun } from "../flowrun/model.jsx";
import { words, measureWords } from "../../lib/words.js";

const fmtNum = (v) => compact(v);

// the action a note offers
function NoteAction({ t, onEdit, onRun }) {
  if (t.action === "run" && t.flow)
    return (
      <button className="link" onClick={onRun || (() => openFlowRunner(t.flow))}>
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

function Note({ t, onEdit, onRun }) {
  if (!t.note) return null;
  const icon = t.updating ? "↻" : t.tone === "error" ? "✕" : t.tone === "warn" ? "▲" : "○";
  return (
    <div className={"db-note " + (t.tone || "info")} role="status">
      <span aria-hidden="true">{icon}</span>
      <span>
        {t.note} <NoteAction t={t} onEdit={onEdit} onRun={onRun} />
      </span>
    </div>
  );
}

function Change({ c, since }) {
  if (c == null || !isFinite(c)) return null;
  const up = c > 0.0005,
    down = c < -0.0005,
    pct = Math.abs(c * 100);
  return (
    <span className="db-change">
      {up ? "▲ " : down ? "▼ " : ""}
      {pct.toFixed(pct < 10 ? 1 : 0)}% {since || "since the run before"}
    </span>
  );
}

function StatBody({ t }) {
  if (!t.value) return null;
  return (
    <div className="db-stat">
      <span className="db-stat-value">{t.value}</span>
      <StatusBadge s={t.status} />
      <span className="db-stat-foot">
        <Change c={t.change} since={t.since} />
        <Sparkline values={t.spark} />
      </span>
    </div>
  );
}

function ChartBody({ t, tile, onDrill }) {
  if (!t.points?.length) return null;
  // a note about one point: a dashed line there, its words on hover
  const noteOn = new Map((t.notes || []).filter((n) => n.point).map((n) => [n.point, n.text]));
  // in words: "Total open by team", not "sum(open)" and a column's id
  const what = measureWords(tile?.value),
    sub = t.chart === "trend" ? "over the last runs" : tile?.by ? "by " + words(tile.by).toLowerCase() : "";
  const points = t.points.map((p, i) => ({
    key: i + ":" + p.label,
    label: p.label,
    short: p.label,
    value: p.value,
    note: noteOn.get(p.label),
  }));
  // a click on a bar: its row is the column it is by, with the bar's label
  const pick =
    onDrill && tile?.click && t.chart !== "trend"
      ? (p) => onDrill(tile.click, { [tile.click.column || tile.by || "label"]: p.label, label: p.label })
      : undefined;
  if (t.chart === "bar") return <BarList title={what} sub={sub} rows={points} fmt={fmtNum} onPick={pick} />;
  if (t.chart === "column")
    return (
      <ColumnChart
        title={what}
        sub={sub}
        points={points}
        fmt={fmtNum}
        height={Math.max(140, t.h * 56)}
        onPick={pick}
      />
    );
  return <LineChart title={what} sub={sub} points={points} fmt={fmtNum} height={Math.max(140, t.h * 56)} />;
}

// TableBody: the first page comes with the tile; sorting, searching and
// other pages ask the backend for just that page.
function TableBody({ t, dashId, scope, click, onDrill }) {
  const [page, setPage] = useState(t.table),
    [q, setQ] = useState({ page: 1, size: t.table?.size || 10, sort: "", desc: false, search: "" });
  useEffect(() => setPage(t.table), [t.table]);
  const ask = async (next) => {
    setQ(next);
    try {
      setPage(await backend.DashboardRows(dashId, t.id, next, scope || {}));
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
                    {words(c)}
                    {q.sort === c ? (q.desc ? " ▾" : " ▴") : ""}
                  </button>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {page.rows.map((r, i) => (
              <tr
                key={i}
                className={click && onDrill ? "pick" : undefined}
                tabIndex={click && onDrill ? 0 : undefined}
                onClick={
                  click && onDrill
                    ? () => onDrill(click, Object.fromEntries(page.columns.map((c, j) => [c, r[j]])))
                    : undefined
                }
                onKeyDown={
                  click && onDrill
                    ? (e) =>
                        e.key === "Enter" &&
                        onDrill(click, Object.fromEntries(page.columns.map((c, j) => [c, r[j]])))
                    : undefined
                }
              >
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

// a status always shows its icon and word, never colour alone
export const STATUS = {
  good: ["✓", "Good"],
  info: ["ⓘ", "Note"],
  warning: ["▲", "Warning"],
  serious: ["◆", "Serious"],
  critical: ["✕", "Critical"],
};
function StatusBadge({ s }) {
  if (!s || !STATUS[s]) return null;
  return (
    <span className={"db-badge st-" + s}>
      <span aria-hidden="true">{STATUS[s][0]}</span> {STATUS[s][1]}
    </span>
  );
}

// HtmlBody: the tile's own HTML in a sandboxed frame (no scripts), in the
// tile's font and colours, read from the tile so a dashboard's style
// reaches inside the frame too
function HtmlBody({ t }) {
  const ref = useRef(null);
  const [look, setLook] = useState("");
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const cs = getComputedStyle(el),
      v = (n) => cs.getPropertyValue(n).trim();
    const safe = (x) => String(x).replace(/[<>{};]/g, "");
    setLook(
      `<style>:root{color-scheme:${safe(cs.colorScheme || "normal")}}body{margin:0;background:transparent;font:13px/1.5 ${safe(cs.fontFamily)};color:${safe(cs.color)}}` +
        `a{color:${safe(v("--mx-accent") || cs.color)}}ul,ol{margin:0;padding-left:1.2em}h1,h2,h3{margin:0 0 .4em;font-size:1.1em}` +
        `table{border-collapse:collapse}td,th{padding:2px 8px;border-bottom:1px solid ${safe(v("--border") || "#ccc")};text-align:left}</style>`,
    );
  }, []);
  return (
    <div ref={ref} className="db-html-wrap">
      {look && (
        <HtmlFrame html={look + t.html} className="db-html" style={{ height: Math.max(80, t.h * 64 - 56) }} />
      )}
    </div>
  );
}

// PictureBody: the picture, its SVG shapes styled by the data (fill,
// outline, level, rotate, text, show / hide, motion), and marks placed over
// it in % of the picture. In Edit, a click on the picture says where (onPlace).
function PictureBody({ t, onPlace, onMark, canClick }) {
  const p = t.picture,
    box = useRef(null),
    gen = useRef({ p: null, n: 0 });
  // new data: a fresh copy of the SVG, so no style of the last data stays
  if (gen.current.p !== p) gen.current = { p, n: gen.current.n + 1 };
  // one object for each picture: React writes the SVG again whenever this
  // object is new, which would wipe the styles the data gave its shapes
  const svgHTML = useMemo(() => ({ __html: p?.svg || "" }), [p]);
  // the SVG's own shapes: styled after it is in the page
  useLayoutEffect(() => {
    const root = box.current?.querySelector("svg");
    if (!root || !p) return;
    root.removeAttribute("width");
    root.removeAttribute("height");
    let defs = root.querySelector("defs[data-db]");
    if (!defs) {
      defs = document.createElementNS("http://www.w3.org/2000/svg", "defs");
      defs.setAttribute("data-db", "1");
      root.prepend(defs);
    }
    defs.innerHTML = "";
    p.shapes.forEach((s, i) => {
      const el = root.querySelector(`[id="${CSS.escape(s.id)}"]`);
      if (!el) return;
      if (s.hidden) el.style.display = "none";
      if (canClick?.(s.layer)) {
        el.classList.add("db-click");
        el.setAttribute("data-db-shape", String(i));
      }
      if (s.status) el.classList.add("db-shape", "st-" + s.status);
      if (s.amount != null) {
        el.style.fill = "var(--mx-accent)";
        el.style.fillOpacity = String(0.15 + 0.85 * s.amount);
      }
      if (s.stroke != null) {
        el.classList.add("db-outline");
        el.style.strokeWidth = s.stroke + "px";
      }
      if (s.rotate != null) {
        el.style.transformBox = "fill-box";
        el.style.transformOrigin = "center";
        el.style.transform = `rotate(${s.rotate}deg)`;
      }
      if (s.text != null) el.textContent = s.text;
      if (s.motion != null) el.classList.toggle("db-motion", s.motion);
      if (s.level != null) {
        // filled from the bottom: a gradient with a hard stop at the level
        const id = `dbl-${t.id}-${i}`,
          g = document.createElementNS("http://www.w3.org/2000/svg", "linearGradient");
        g.setAttribute("id", id);
        g.setAttribute("x1", "0");
        g.setAttribute("y1", "1");
        g.setAttribute("x2", "0");
        g.setAttribute("y2", "0");
        const pct = (s.level * 100).toFixed(1) + "%";
        g.innerHTML = `<stop offset="${pct}" stop-color="currentColor"/><stop offset="${pct}" stop-color="currentColor" stop-opacity="0.12"/>`;
        defs.append(g);
        el.classList.add("db-level");
        el.style.fill = `url(#${id})`;
      }
      if (s.title) {
        let tt = el.querySelector(":scope > title[data-db]");
        if (!tt) {
          tt = document.createElementNS("http://www.w3.org/2000/svg", "title");
          tt.setAttribute("data-db", "1");
          el.prepend(tt);
        }
        tt.textContent = s.title;
      }
    });
  }, [p]);
  if (!p) return null;
  const place = (e) => {
    // a click on a shape whose layer drills down
    const hit = e.target.closest?.("[data-db-shape]");
    if (hit && onMark && !onPlace) return onMark(p.shapes[+hit.getAttribute("data-db-shape")]);
    if (!onPlace) return;
    const r = e.currentTarget.getBoundingClientRect();
    onPlace(
      Math.round(((e.clientX - r.left) / r.width) * 1000) / 10,
      Math.round(((e.clientY - r.top) / r.height) * 1000) / 10,
    );
  };
  return (
    <div className="db-picture">
      <div className={"db-pic" + (onPlace ? " placing" : "")} ref={box} onClick={place}>
        {p.svg ? (
          <div key={gen.current.n} className="db-svg" dangerouslySetInnerHTML={svgHTML} />
        ) : p.image ? (
          <img src={p.image} alt={t.title || "Picture"} />
        ) : null}
        {p.marks.map((m, i) => (
          <Mark
            key={i}
            m={m}
            onClick={
              onMark && !onPlace && canClick?.(m.layer)
                ? (e) => {
                    e.stopPropagation();
                    onMark(m);
                  }
                : undefined
            }
          />
        ))}
      </div>
      {Object.keys(p.statuses || {}).length > 0 && (
        <div className="db-legend" aria-label="Statuses">
          {Object.keys(STATUS)
            .filter((s) => p.statuses[s])
            .map((s) => (
              <span key={s}>
                <StatusBadge s={s} /> {p.statuses[s]}
              </span>
            ))}
        </div>
      )}
    </div>
  );
}

function Mark({ m, onClick }) {
  const style = { left: m.x + "%", top: m.y + "%" },
    cls = "db-mark db-m-" + m.kind + (m.status ? " st-" + m.status : "") + (onClick ? " clickable" : "");
  const icon = m.status ? STATUS[m.status]?.[0] : "";
  if (m.kind === "bubble" || m.kind === "heat") {
    const d = (m.kind === "heat" ? 40 : 14) + m.size * (m.kind === "heat" ? 80 : 46);
    return (
      <span
        className={cls}
        style={{ ...style, width: d, height: d, opacity: m.kind === "heat" ? 0.25 + m.size * 0.6 : 0.8 }}
        title={m.title}
        onClick={onClick}
      >
        {m.kind === "bubble" && m.text ? <small>{m.text}</small> : null}
      </span>
    );
  }
  if (m.kind === "html")
    return (
      <span className={cls} style={style} dangerouslySetInnerHTML={{ __html: m.html }} onClick={onClick} />
    );
  if (m.kind === "card")
    return (
      <span className={cls} style={style} onClick={onClick}>
        <b>
          {icon} {m.text}
        </b>
        {Object.entries(m.fields || {}).map(([k, v]) => (
          <span key={k}>
            <span className="muted">{k}</span> {v}
          </span>
        ))}
      </span>
    );
  return (
    <span className={cls} style={style} title={m.title} onClick={onClick}>
      {m.kind === "pin" ? (
        <>
          <i aria-hidden="true">{icon || "●"}</i>
          {m.text ? <small>{m.text}</small> : null}
        </>
      ) : (
        <>
          {icon ? <span aria-hidden="true">{icon} </span> : null}
          {m.text}
        </>
      )}
    </span>
  );
}

function CardBody({ t, click, onDrill }) {
  const c = t.card;
  if (!c) return null;
  const go = click && onDrill && c.row ? () => onDrill(click, c.row) : undefined;
  return (
    <div
      className={"db-card" + (go ? " pick" : "")}
      onClick={go}
      role={go ? "button" : undefined}
      tabIndex={go ? 0 : undefined}
      onKeyDown={go ? (e) => e.key === "Enter" && go() : undefined}
    >
      <div className="db-card-title">
        <b>{c.title}</b> <StatusBadge s={c.status} />
      </div>
      <dl>
        {c.fields.map(([k, v]) => (
          <div key={k}>
            <dt>{words(k)}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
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
// TileNotes: the notes people left on a tile, under it.
function TileNotes({ notes, onRemove }) {
  if (!notes?.length) return null;
  const day = (s) => new Date(s).toLocaleDateString([], { month: "short", day: "numeric" });
  return (
    <ul className="db-tile-notes">
      {notes.map((n) => (
        <li key={n.id}>
          {n.point && <b>{n.point}: </b>}
          {n.text}{" "}
          <span className="muted">
            — {n.author || "someone"}, {day(n.at)}
            {n.until ? ", until " + day(n.until + "T00:00") : ""}
          </span>
          {onRemove && (
            <button
              className="icon-btn db-note-x"
              aria-label="Remove this note"
              title="Remove this note"
              onClick={() => onRemove(n)}
            >
              ×
            </button>
          )}
        </li>
      ))}
    </ul>
  );
}

export function Tile({
  t,
  tile,
  dashId,
  scope,
  selected,
  onSelect,
  onEdit,
  onPlace,
  onDrill,
  onRun,
  onAlerts,
  onNote,
  onRemoveNote,
  onPin,
  onRename,
}) {
  if (t.state === "hidden" && !onSelect) return null;
  // a picture's layer that drills down, by the layer's id
  const layerClick = (id) => tile?.layers?.find((l) => l.id === id)?.click;
  const onMark = onDrill
    ? (item) => {
        const c = layerClick(item?.layer);
        if (c) onDrill(c, t.picture?.rows?.[item.row] || {});
      }
    : undefined;
  const body =
    t.state === "waiting" ? (
      <div className="db-placeholder" aria-hidden="true">
        <i />
        <i />
      </div>
    ) : t.type === "stat" ? (
      <StatBody t={t} />
    ) : t.type === "chart" ? (
      <ChartBody t={t} tile={tile} onDrill={onDrill} />
    ) : t.type === "table" ? (
      <TableBody t={t} dashId={dashId} scope={scope} click={tile?.click} onDrill={onDrill} />
    ) : t.type === "text" ? (
      t.text ? (
        <div className="db-text">
          <RenderPreview text={t.text} format="md" />
        </div>
      ) : null
    ) : t.type === "status" ? (
      <StatusBody t={t} />
    ) : t.type === "picture" ? (
      <PictureBody t={t} onPlace={onPlace} onMark={onMark} canClick={onDrill ? layerClick : undefined} />
    ) : t.type === "card" ? (
      <CardBody t={t} click={tile?.click} onDrill={onDrill} />
    ) : t.type === "html" ? (
      t.html ? (
        <HtmlBody t={t} />
      ) : null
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
        <AlertBadge alert={t.alert} onOpen={onAlerts} />
        {(onNote || onPin || onRename) && (
          <Menu
            label={"More for " + (t.title || t.type)}
            className="db-tile-menu"
            items={[
              onRename && ["Rename…", () => onRename(t)],
              onNote && t.state !== "waiting" && ["Add a note…", () => onNote(t)],
              onPin && t.state !== "waiting" && ["Pin to Home", () => onPin(t)],
            ]}
          />
        )}
      </header>
      {body}
      <TileNotes notes={t.notes} onRemove={onRemoveNote} />
      <Note t={t} onEdit={onEdit} onRun={onRun} />
    </section>
  );
}

export const TILE_ICON = {
  stat: "▣",
  table: "☰",
  chart: "▥",
  text: "¶",
  status: "✓",
  picture: "◩",
  html: "‹›",
  card: "▤",
};
