// The live run in the Spatial canvas style (docs/design/spatial-canvas.md,
// plan 6.8): the flow's steps on the canvas, lit up as the run gets to them.
// A finished step gets a green tick that pops in, the one running a turning
// ring, a failed one a red cross; steps still to come stay faded. Beside it,
// a card with the run's numbers (time, AI calls, tokens, cost), and below
// the run's timeline: one bar per step, as long as the step took.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { backend } from "../../api/backend.js";
import { S, update, fmtMs } from "../../store.js";
import { Icon, useClock } from "../../ui.jsx";
import { NODE_W, PORT_Y, StepIcon } from "../flows/model.jsx";
import { LIVE, frs } from "./model.jsx";

const NODE_H = 64,
  PAD = 24;

// the flows the graph was drawn from, by id: a run of a flow that is not the
// one open on the Runs screen loads it once
const flows = new Map();

// runFlow: the flow a run is of, once loaded; null until then (or when it
// can't be loaded: it was deleted, say)
export function useRunFlow(st) {
  const open = frs().flow;
  const [, redraw] = useState(0);
  const id = st.flowId;
  const have = open?.id === id ? open : flows.get(id);
  useEffect(() => {
    if (have || !id || flows.has(id)) return;
    flows.set(id, null);
    backend
      .LoadFlow(id)
      .then((f) => {
        flows.set(id, f);
        redraw((n) => n + 1);
      })
      .catch(() => {});
  }, [id, have]);
  return have || null;
}

// layout: where each of the run's steps sits. The steps go in columns by
// how far along the flow they are (the longest chain of links before them),
// and within a column in the order the designer has them top to bottom, so
// the graph reads left to right like the flow, compactly, however spread
// out the flow is in the designer. With no flow (deleted since), the steps
// go in one row, in the order they ran.
export const COL = NODE_W + 56,
  ROW = NODE_H + 28;
export function layout(st, flow, room = Infinity) {
  const ids = st.steps.map((s) => s.id),
    have = new Set(ids);
  const edges = flow
    ? flow.edges.filter((e) => have.has(e.from) && have.has(e.to) && e.from !== e.to)
    : ids.slice(1).map((id, i) => ({ from: ids[i], to: id }));
  const y = new Map((flow?.nodes || []).map((n) => [n.id, n.y]));
  // rank: the longest chain of links before a step. A loop's link back (to
  // a step already on the way to it) is left out, so it pushes nothing on.
  const out = new Map(ids.map((id) => [id, []]));
  for (const e of edges) out.get(e.from).push(e);
  const back = new Set(),
    state = new Map();
  const walk = (id) => {
    state.set(id, 1);
    for (const e of out.get(id)) {
      if (state.get(e.to) === 1) back.add(e);
      else if (!state.has(e.to)) walk(e.to);
    }
    state.set(id, 2);
  };
  ids.forEach((id) => state.has(id) || walk(id));
  const fwd = edges.filter((e) => !back.has(e));
  const rank = new Map(ids.map((id) => [id, 0]));
  for (let pass = 0; pass < ids.length; pass++) {
    let moved = false;
    for (const e of fwd) {
      const r = rank.get(e.from) + 1;
      if (r > rank.get(e.to)) {
        rank.set(e.to, r);
        moved = true;
      }
    }
    if (!moved) break;
  }
  const cols = [];
  ids.forEach((id, i) => (cols[rank.get(id)] ||= []).push([id, y.has(id) ? y.get(id) : i]));
  const pos = {};
  let rows = 1;
  cols.forEach((c, x) => {
    (c || []).sort((a, b) => a[1] - b[1]);
    rows = Math.max(rows, c?.length || 0);
  });
  // as many columns to a band as fit the room; the next band runs back the
  // other way under it (as in the wireframe), so a long flow wraps rather
  // than running off the side
  const per = Math.max(1, Math.min(cols.length, Math.floor((room - PAD * 2 - NODE_W) / COL) + 1));
  const bandH = (rows - 1) * ROW + NODE_H + 44;
  cols.forEach((c, x) => {
    const band = Math.floor(x / per),
      i = x % per,
      col = band % 2 ? per - 1 - i : i;
    (c || []).forEach(([id], k) => {
      // a column with fewer steps than the tallest sits in its middle
      const off = ((rows - c.length) * ROW) / 2;
      pos[id] = { x: PAD + col * COL, y: PAD + band * bandH + off + k * ROW };
    });
  });
  const bands = Math.ceil(cols.length / per);
  const w = PAD * 2 + (per - 1) * COL + NODE_W,
    h = PAD * 2 + bands * bandH - 44;
  return { pos, w, h, edges };
}

const DONE = ["done"];
const STATUS_WORD = {
  pending: "not started",
  running: "running",
  review: "waiting for you",
  done: "done",
  failed: "failed",
  skipped: "skipped",
};

// sub: the second line of a step's card
function sub(s) {
  if (s.type === "tool") return String(s.tool || "").replace(/^builtin:/, "");
  if (s.status === "running" && s.iterations > 1) return `item ${s.iteration || 0} of ${s.iterations}`;
  if (s.status === "done" && s.durationMs) return fmtMs(s.durationMs);
  return { start: "Inputs", ai: "AI prompt", improve: "Improve until done" }[s.type] || s.type;
}

function Badge({ s }) {
  if (s.status === "done")
    return (
      <span className="rg-badge ok" aria-hidden="true">
        <Icon.check />
      </span>
    );
  if (s.status === "failed")
    return (
      <span className="rg-badge bad" aria-hidden="true">
        <Icon.x />
      </span>
    );
  if (s.status === "running") return <span className="rg-badge ring" aria-hidden="true" />;
  if (s.status === "review")
    return (
      <span className="rg-badge wait" aria-hidden="true">
        ❚❚
      </span>
    );
  return null;
}

// RunGraph: the steps on the canvas, scaled down to fit the width
export function RunGraph({ st, onPick }) {
  const flow = useRunFlow(st);
  const box = useRef(null);
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setWidth(el.clientWidth));
    ro.observe(el);
    setWidth(el.clientWidth);
    return () => ro.disconnect();
  }, []);
  if (!st.steps?.length) return null;
  // full size when there is room for three columns, else a little smaller;
  // the steps then wrap onto bands to fit the width
  const z = width && width < PAD * 2 + 2 * COL + NODE_W ? 0.85 : 1;
  const { pos, w, h, edges } = layout(st, flow, width ? width / z : Infinity);
  const by = Object.fromEntries(st.steps.map((s) => [s.id, s]));
  const live = LIVE.includes(st.status);
  return (
    <div className={"rg" + (live ? " live" : "")} ref={box} style={{ height: h * z + 12 }}>
      <div className="rg-plane" style={{ width: w, height: h, transform: `scale(${z})` }}>
        <svg className="rg-links" width={w} height={h} aria-hidden="true">
          {edges.map((e, i) => {
            const a = pos[e.from],
              b = pos[e.to];
            // to a band below: from the card's bottom to the next one's top;
            // along a band: side to side, either way
            let d;
            if (b.y >= a.y + NODE_H + 30) {
              const x1 = a.x + NODE_W / 2,
                y1 = a.y + NODE_H,
                x2 = b.x + NODE_W / 2,
                y2 = b.y,
                m = (y1 + y2) / 2;
              d = `M${x1},${y1} C${x1},${m} ${x2},${m} ${x2},${y2}`;
            } else {
              const fwd = b.x >= a.x,
                x1 = fwd ? a.x + NODE_W : a.x,
                x2 = fwd ? b.x : b.x + NODE_W,
                y1 = a.y + PORT_Y,
                y2 = b.y + PORT_Y,
                m = (x1 + x2) / 2;
              d = `M${x1},${y1} C${m},${y1} ${m},${y2} ${x2},${y2}`;
            }
            const lit = DONE.includes(by[e.from]?.status);
            return <path key={i} d={d} className={lit ? "lit" : ""} />;
          })}
        </svg>
        <ol className="rg-steps" aria-label="Steps of this run">
          {st.steps.map((s) => {
            const n = flow?.nodes.find((x) => x.id === s.id) || { type: s.type, tool: s.tool };
            const p = pos[s.id];
            return (
              <li
                key={s.id}
                className={"rg-node s-" + s.status}
                style={{ left: p.x, top: p.y, width: NODE_W }}
              >
                <button
                  type="button"
                  className="rg-card"
                  onClick={() => onPick?.(s.id)}
                  title={`${s.title}: ${STATUS_WORD[s.status] || s.status}${s.error ? ". " + s.error : ""}`}
                >
                  <StepIcon n={n} tools={S.ws?.extensions || []} size={30} />
                  <span className="rg-title">
                    <b>{s.title}</b>
                    <small>{sub(s)}</small>
                  </span>
                  <span className="rg-sr">, {STATUS_WORD[s.status] || s.status}</span>
                </button>
                <Badge s={s} />
              </li>
            );
          })}
        </ol>
      </div>
    </div>
  );
}

// RunStats: the run's numbers, on a floating card beside the graph
const BY = {
  schedule: "the schedule",
  agent: "an agent",
  step: "another flow",
  alert: "an alert",
  dashboard: "a dashboard",
};
export function RunStats({ st }) {
  const flow = useRunFlow(st);
  const live = LIVE.includes(st.status);
  const now = useClock(live);
  const u = st.usage || {};
  const ms = st.started ? (st.ended ? new Date(st.ended) : now) - new Date(st.started) : 0;
  const tokens = (u.input_tokens || 0) + (u.output_tokens || 0);
  const work = st.steps.filter((s) => s.type !== "start");
  const done = work.filter((s) => ["done", "skipped", "failed"].includes(s.status)).length;
  const max = flow?.costLimit?.maxUsd || 0;
  const t = st.options?.trigger;
  const by = t ? BY[t.kind] || t.name || "a trigger" : "you";
  return (
    <aside className="rg-stats" aria-label="This run">
      <h3>Run of {new Date(st.started).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })}</h3>
      <p className="muted">Started by {by}</p>
      <dl>
        <dt>Steps</dt>
        <dd>
          {done} of {work.length}
        </dd>
        <dt>Time</dt>
        <dd>{ms > 0 ? fmtMs(Math.round(ms / 100) * 100) : "—"}</dd>
        <dt>AI calls</dt>
        <dd>{u.model_calls || 0}</dd>
        <dt>Tokens</dt>
        <dd>{tokens.toLocaleString()}</dd>
        <dt>Cost</dt>
        <dd>
          {u.cost_usd > 0 && u.cost_usd < 0.005 ? "under $0.01" : "$" + (u.cost_usd || 0).toFixed(2)}
          {max ? ` of $${max.toFixed(2)}` : ""}
        </dd>
      </dl>
      {max > 0 && (
        <>
          <div className="rg-meter" role="presentation">
            <span style={{ width: Math.min(100, ((u.cost_usd || 0) / max) * 100) + "%" }} />
          </div>
          <p className="muted small">Cost so far, of your limit</p>
        </>
      )}
    </aside>
  );
}

// RunTimeline: one bar per step, as long as it took (a running step grows
// with the clock), coloured by how it went
export function RunTimeline({ st }) {
  const live = LIVE.includes(st.status);
  const now = useClock(live);
  const work = st.steps.filter((s) => s.type !== "start");
  const len = (s) =>
    s.durationMs ||
    (s.status === "running" && s.started ? Math.max(0, now - new Date(s.started)) : 0) ||
    (s.status === "pending" ? 0 : 1);
  const total = work.reduce((n, s) => n + len(s), 0);
  if (!total) return null;
  return (
    <div className="rg-timeline" role="img" aria-label="How long each step took">
      {work.map((s) =>
        len(s) ? (
          <span
            key={s.id}
            className={"s-" + s.status}
            style={{ flexGrow: len(s) }}
            title={`${s.title}: ${s.durationMs ? fmtMs(s.durationMs) : STATUS_WORD[s.status] || s.status}`}
          />
        ) : null,
      )}
      {st.status !== "done" && <span className="rest" style={{ flexGrow: Math.max(total * 0.15, 1) }} />}
    </div>
  );
}

// spatial: whether the run page uses the canvas layout
export const spatialRun = () => S.appearance.skin === "spatial";

// pickStep: a click on a step's card opens it in Details
export function pickStep(id, setDetails) {
  setDetails(true);
  update();
  requestAnimationFrame(() =>
    document.querySelector(`[data-step="${CSS.escape(id)}"]`)?.scrollIntoView({ block: "center" }),
  );
}
