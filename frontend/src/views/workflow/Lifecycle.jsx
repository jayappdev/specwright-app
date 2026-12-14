import { useEffect } from "react";
import { S, update, currentStep, wfComplete, loadStepEvents } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { PHASES, STATE_LABEL, moving, stepState } from "./steps.jsx";
import { trackOf } from "./tracks.jsx";

// the lifecycle as one line: each step a chip, the current one marked
export function LifecycleStrip({ wf, cur, allDone }) {
  return (
    <ol className="lc-strip" aria-label="Steps">
      {wf.steps.map((s, k) => {
        const st = stepState(wf, k),
          here = k === cur && !allDone;
        return (
          <li key={s.id}>
            {k > 0 && (
              <span className="lc-strip-arrow" aria-hidden="true">
                ›
              </span>
            )}
            <button
              className={"lc-chip lc-chip-" + st + (here ? " here" : "") + (S.sel === k ? " sel" : "")}
              aria-current={here ? "step" : undefined}
              title={`${s.title}: ${STATE_LABEL[st]}`}
              onClick={() => {
                S.sel = k;
                update();
                loadStepEvents(k);
              }}
            >
              <span className="lc-chip-n">{st === "done" ? <Icon.check /> : k + 1}</span>
              {s.title}
            </button>
          </li>
        );
      })}
    </ol>
  );
}

export function Lifecycle({ wf }) {
  const n = wf.steps.length,
    W = 132,
    G = 52,
    X0 = 14,
    Y = 72,
    H = 62,
    cur = currentStep(wf),
    allDone = wfComplete(wf),
    mv = moving(wf);
  const x = (k) => X0 + k * (W + G),
    total = x(n - 1) + W + X0;
  const tone = {
    done: "--ok",
    running: "--info",
    paused: "--warn",
    failed: "--error",
    error: "--error",
    cancelled: "--muted",
    interrupted: "--error",
    ready: "--focus",
    collecting: "--muted",
    locked: "--border",
  };
  const by = Y + H + 52,
    sx = x(Math.min(1, n - 1)) + 16,
    ex = x(n - 1) + W - 16;
  const marker = (id, v) => (
    <marker
      id={"lc-arrow-" + id}
      viewBox="0 0 10 10"
      refX="9"
      refY="5"
      markerWidth="7"
      markerHeight="7"
      orient="auto-start-reverse"
    >
      <path d="M0 0 L10 5 L0 10z" style={{ fill: `var(${v})` }} />
    </marker>
  );
  // keep the step being arrived at in view while the diagram scrolls
  useEffect(() => {
    if (!mv) return;
    const box = document.querySelector(".lc-scroll"),
      svg = box?.querySelector("svg");
    if (!box || !svg || box.scrollWidth <= box.clientWidth) return;
    const scale = svg.getBoundingClientRect().width / total;
    box.scrollTo({ left: Math.max(0, (x(mv.to) + W / 2) * scale - box.clientWidth / 2), behavior: "smooth" });
  }, [mv?.to]);
  const phases = n === 6 && trackOf(wf).id === "feature" ? PHASES : []; // the Spec workflow's phases only
  return (
    <svg
      className="lc-svg"
      viewBox={`0 0 ${total} ${by + 26}`}
      style={{ minWidth: Math.round(total * 0.78) }}
      role="group"
      aria-label="Spec workflow lifecycle"
    >
      <defs>
        {marker("ok", "--ok")}
        {marker("dim", "--faint")}
        {marker("warn", "--warn")}
      </defs>
      {phases.map(([name, a, b]) => {
        const x1 = x(a) - 6,
          x2 = x(b) + W + 6;
        return (
          <g key={name}>
            <path d={`M${x1} 26 V20 H${x2} V26`} style={{ fill: "none", stroke: "var(--border)" }} />
            <text x={(x1 + x2) / 2} y="14" textAnchor="middle" className="lc-phase">
              {name.toUpperCase()}
            </text>
          </g>
        );
      })}
      {wf.steps.slice(0, -1).map((s, k) => {
        const ax = x(k) + W,
          bx = x(k + 1),
          my = Y + H / 2,
          cx = (ax + bx) / 2,
          col = s.status === "done" ? "--ok" : s.status === "paused" ? "--warn" : "--faint";
        return (
          <g key={"c" + k}>
            <path
              className={mv && k === mv.to - 1 ? "lc-draw" : undefined}
              d={`M${ax} ${my} H${bx - 2}`}
              style={{ fill: "none", stroke: `var(${col})`, strokeWidth: 1.5 }}
              markerEnd={`url(#lc-arrow-${s.status === "done" ? "ok" : "dim"})`}
            />
            {s.gate && (
              <g>
                <title>Human approval gate</title>
                <rect
                  x={cx - 7}
                  y={my - 7}
                  width="14"
                  height="14"
                  transform={`rotate(45 ${cx} ${my})`}
                  style={{ fill: "var(--bg)", stroke: `var(${col})`, strokeWidth: 1.5 }}
                />
                {s.status === "done" && (
                  <path
                    d={`M${cx - 3.5} ${my} l2.5 2.5 l4.5 -5`}
                    style={{ fill: "none", stroke: "var(--ok)", strokeWidth: 1.6 }}
                  />
                )}
              </g>
            )}
          </g>
        );
      })}
      {wf.steps.map((s, k) => {
        const st = stepState(wf, k),
          col = tone[st],
          sel = S.sel === k,
          here = k === cur && !allDone,
          dim = st === "locked" || st === "collecting";
        const pick = () => {
          S.sel = k;
          update();
          loadStepEvents(k);
        };
        return (
          <g key={s.id}>
            <g
              className={
                "lc-node" +
                (mv && k >= mv.from && k < mv.to ? " lc-approved" : "") +
                (mv && k === mv.to ? " lc-arrive" : "")
              }
              role="button"
              tabIndex={0}
              aria-label={`${s.title}: ${STATE_LABEL[st]}${here ? ", current step" : ""}`}
              onClick={pick}
              onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && (e.preventDefault(), pick())}
            >
              <rect
                x={x(k)}
                y={Y}
                width={W}
                height={H}
                rx="8"
                style={{
                  fill: `var(${sel ? "--select-bg" : "--surface"})`,
                  stroke: `var(${here ? "--focus" : col})`,
                  strokeWidth: here ? 2.5 : 1.3,
                  strokeDasharray: st === "locked" ? "4 3" : undefined,
                }}
              />
              <circle cx={x(k) + 18} cy={Y + 21} r="9" style={{ fill: `var(${dim ? "--code-bg" : col})` }} />
              <text
                x={x(k) + 18}
                y={Y + 25}
                textAnchor="middle"
                className="lc-num"
                style={{ fill: `var(${dim ? "--muted" : "--bg"})` }}
              >
                {st === "done" ? "✓" : k + 1}
              </text>
              <text x={x(k) + 34} y={Y + 25} className="lc-title">
                {s.title}
              </text>
              <text
                x={x(k) + 12}
                y={Y + 47}
                className="lc-state"
                style={{ fill: `var(${st === "locked" ? "--faint" : col === "--border" ? "--muted" : col})` }}
              >
                {STATE_LABEL[st]}
              </text>
            </g>
            {here && (
              <g
                aria-hidden="true"
                className={mv ? "lc-here-move" : undefined}
                style={mv ? { "--lc-dx": `${x(mv.from) - x(k)}px` } : undefined}
              >
                <path d={`M${x(k) + W / 2 - 6} ${Y - 9} h12 l-6 7z`} className="u-fill-focus" />
                <rect
                  x={x(k) + W / 2 - 40}
                  y={Y - 27}
                  width="80"
                  height="17"
                  rx="8.5"
                  className="u-fill-focus"
                />
                <text x={x(k) + W / 2} y={Y - 15} textAnchor="middle" className="lc-here">
                  YOU ARE HERE
                </text>
              </g>
            )}
          </g>
        );
      })}
      {!allDone &&
        (() => {
          const a = x(cur) + W * 0.72,
            b = x(cur) + W * 0.28;
          return (
            <>
              <path
                d={`M${a} ${Y + H} C ${a} ${Y + H + 24}, ${b} ${Y + H + 24}, ${b} ${Y + H + 3}`}
                style={{ fill: "none", stroke: "var(--warn)", strokeWidth: 1.3, strokeDasharray: "3 3" }}
                markerEnd="url(#lc-arrow-warn)"
              />
              <text
                x={x(cur) + W / 2}
                y={Y + H + 34}
                textAnchor="middle"
                className="lc-note"
                style={{ fill: "var(--warn)" }}
              >
                request changes ↺ rerun
              </text>
            </>
          );
        })()}
      <path
        d={`M${ex} ${Y + H} V${by} H${sx} V${Y + H + 4}`}
        style={{
          fill: "none",
          stroke: `var(${allDone ? "--ok" : "--faint"})`,
          strokeWidth: 1.3,
          strokeDasharray: "5 4",
        }}
        markerEnd={`url(#lc-arrow-${allDone ? "ok" : "dim"})`}
      />
      <text x={(sx + ex) / 2} y={by + 16} textAnchor="middle" className="lc-note">
        {trackOf(wf).id === "feature"
          ? "next feature or iteration: back to Specify (constitution stays)"
          : trackOf(wf).slices
            ? "next slice: back to Next slice; next change: back to the start (the baseline stays)"
            : `next ${trackOf(wf).next}: back to the start (${trackOf(wf).folder === "bugs" ? "each bug keeps its own folder" : "the baseline stays"})`}
      </text>
    </svg>
  );
}
