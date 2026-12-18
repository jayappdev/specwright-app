// Charts that explain hours saved (Metrics): what is behind the figure (its
// likely range and where the hours come from), each flow's hours net of
// review, and the value of the time beside the AI's cost. Colours come from
// Metrics' validated categorical palette; estimates are hatched grey so they
// read as less solid. Bars grow in once, unless reduced motion is asked for.
import { useState } from "react";
import { hoursBySource, hoursRange, money, ratioText } from "../views/metricsValue.js";
import { Badge } from "../ui.jsx";

const fmtH = (v) => (v >= 100 ? Math.round(v).toLocaleString() : v.toFixed(1)) + " h";
const pct = (v) => Math.round(v * 100) + "%";

// Tip: a hover tooltip over a chart (its parent is position: relative)
function Tip({ tip }) {
  if (!tip) return null;
  return (
    <div className="viz-tip hc-tip" style={{ left: tip.x + "%" }} role="status">
      <b>{tip.title}</b>
      {tip.lines.map((l) => (
        <span key={l}>{l}</span>
      ))}
    </div>
  );
}

// HoursBreakdown: the headline as a range, and where its hours come from
export function HoursBreakdown({ rows, onHow }) {
  const [tip, setTip] = useState(null),
    [stip, setStip] = useState(null);
  const r = hoursRange(rows);
  const src = hoursBySource(rows).filter((s) => s.hours > 0);
  if (!r.high) return null;
  // the axis spans the range with room either side (a range is read by
  // position, not length, so it need not start at zero)
  const span = Math.max(r.high - r.low, r.high * 0.05),
    lo = Math.max(0, r.low - span * 0.25),
    hi = r.high + span * 0.25;
  const at = (v) => ((v - lo) / (hi - lo)) * 100;
  const set = Math.max(0, 1 - r.estimated / r.high);
  let left = 0;
  return (
    <div className="card mx-card hc-card">
      <div className="hc-head">
        <div>
          <h3>What is behind the hours saved</h3>
          <p className="wf-desc">
            A likely range rather than one number, and how much of it rests on figures people set.{" "}
            {onHow && (
              <button className="link" onClick={onHow}>
                How it is worked out
              </button>
            )}
          </p>
        </div>
        <div className="hc-solid" title="Share of the hours from figures people set">
          <span className="hc-solid-num">{pct(set)}</span>
          <span className="muted">from figures people set</span>
        </div>
      </div>

      <div className="hc-grid">
        <section aria-label="Likely range of hours saved">
          <div className="hc-label">Likely range</div>
          <div className="hc-range-labels hc-range-top">
            {r.review > 0 && r.net < r.high - 0.05 && (
              <span className="hc-range-net" style={{ left: at(r.net) + "%" }}>
                <b>{fmtH(r.net)}</b>
                <small>net of review</small>
              </span>
            )}
          </div>
          <div className="hc-range" onMouseLeave={() => setTip(null)}>
            <div className="hc-track" />
            <div
              className="hc-band hc-grow"
              style={{ left: at(r.low) + "%", width: Math.max(0.6, at(r.high) - at(r.low)) + "%" }}
              onMouseEnter={() =>
                setTip({
                  x: at((r.low + r.high) / 2),
                  title: `${fmtH(r.low)} – ${fmtH(r.high)}`,
                  lines: ["low: review time off, estimates at half", "high: every hour counted"],
                })
              }
            />
            {[
              ["low", r.low, "Low", "review time taken off, estimated flows at half"],
              ["net", r.net, "Net of review", "every hour, less the time spent checking output"],
              ["high", r.high, "High", "every hour counted: the headline"],
            ].map(([k, v, l, d]) => (
              <button
                key={k}
                className={"hc-mark hc-mark-" + k}
                style={{ left: at(v) + "%" }}
                aria-label={`${l}: ${fmtH(v)}`}
                onMouseEnter={() => setTip({ x: at(v), title: `${l}: ${fmtH(v)}`, lines: [d] })}
                onFocus={() => setTip({ x: at(v), title: `${l}: ${fmtH(v)}`, lines: [d] })}
                onBlur={() => setTip(null)}
              />
            ))}
            <Tip tip={tip} />
          </div>
          <div className="hc-range-labels">
            <span style={{ left: at(r.low) + "%" }}>
              <b>{fmtH(r.low)}</b>
              <small>low</small>
            </span>
            <span style={{ left: at(r.high) + "%" }}>
              <b>{fmtH(r.high)}</b>
              <small>high</small>
            </span>
          </div>
        </section>

        <section aria-label="Where the hours come from">
          <div className="hc-label">Where the hours come from</div>
          <div className="hc-stack" onMouseLeave={() => setStip(null)}>
            {src.map((s, i) => {
              const x = left;
              left += s.share * 100;
              return (
                <span
                  key={s.key}
                  className={"hc-seg hc-grow" + (s.hatch ? " hc-hatch" : "")}
                  style={{ width: s.share * 100 + "%", background: s.color, animationDelay: i * 80 + "ms" }}
                  onMouseEnter={() =>
                    setStip({
                      x: x + (s.share * 100) / 2,
                      title: s.label,
                      lines: [`${fmtH(s.hours)} · ${pct(s.share)}`],
                    })
                  }
                />
              );
            })}
            <Tip tip={stip} />
          </div>
          <ul className="hc-legend">
            {src.map((s) => (
              <li key={s.key}>
                <i className={s.hatch ? "hc-hatch" : ""} style={{ background: s.color }} aria-hidden="true" />
                <span className="hc-legend-l">{s.label}</span>
                <b>{fmtH(s.hours)}</b>
                <span className="muted">{pct(s.share)}</span>
              </li>
            ))}
          </ul>
        </section>
      </div>
    </div>
  );
}

// FlowHours: each flow's hours saved, net of review (solid) and the review
// time (light), and whether its minutes are owner-set or estimated
export function FlowHours({ flows }) {
  const [tip, setTip] = useState(null);
  const max = Math.max(0.001, ...flows.map((f) => f.hours));
  return (
    <div className="hc-flows" onMouseLeave={() => setTip(null)}>
      {flows.map((f, i) => {
        const net = Math.max(0, f.hours - f.review);
        const est = f.from === "estimate";
        return (
          <div
            key={f.name}
            className="hc-flow"
            onMouseEnter={() =>
              setTip({
                x: Math.min(80, Math.max(20, (f.hours / max) * 50 + 25)),
                y: i,
                title: f.name,
                lines: [
                  `${fmtH(f.hours)} saved${f.review ? ` · ${fmtH(net)} net of ${fmtH(f.review)} review` : ""}`,
                  `${f.done} of ${f.runs} runs completed`,
                  est
                    ? "minutes estimated from its steps"
                    : f.from === "owner"
                      ? "minutes set by its owner"
                      : "",
                ].filter(Boolean),
              })
            }
          >
            <div className="hc-flow-name">
              <span title={f.name}>{f.name}</span>
              {f.from && (
                <Badge className={est ? "mx-badge-est" : "mx-badge-owner"}>
                  {est ? "estimated" : "owner-set"}
                </Badge>
              )}
            </div>
            <div className="hc-flow-track">
              <span
                className={"hc-flow-net hc-grow" + (est ? " hc-hatch" : "")}
                style={{ width: (net / max) * 100 + "%", animationDelay: i * 60 + "ms" }}
              />
              {f.review > 0 && (
                <span
                  className="hc-flow-review hc-grow"
                  style={{ width: (f.review / max) * 100 + "%", animationDelay: i * 60 + 120 + "ms" }}
                />
              )}
            </div>
            <span className="hc-flow-val">{fmtH(f.hours)}</span>
          </div>
        );
      })}
      {tip && (
        <div
          className="viz-tip hc-tip"
          style={{ left: tip.x + "%", top: tip.y * 34 + 30 + "px" }}
          role="status"
        >
          <b>{tip.title}</b>
          {tip.lines.map((l) => (
            <span key={l}>{l}</span>
          ))}
        </div>
      )}
      <ul className="hc-legend hc-legend-inline">
        <li>
          <i style={{ background: "var(--cat-1)" }} aria-hidden="true" />
          net hours, owner-set
        </li>
        <li>
          <i className="hc-hatch" style={{ background: "var(--cat-other)" }} aria-hidden="true" />
          net hours, estimated
        </li>
        <li>
          <i className="hc-review-swatch" aria-hidden="true" />
          review time
        </li>
      </ul>
    </div>
  );
}

// ValueBars: the value of the time saved beside the AI's cost, on one scale
export function ValueBars({ value, cost, currency, ratio }) {
  if (!(value > 0)) return null;
  const max = Math.max(value, cost, 0.0001);
  return (
    <div className="hc-value" aria-label="Value of time saved against the AI's cost">
      <p className="hc-value-line">
        {ratio ? (
          <>
            Every <b>{money(1, currency)}</b> spent on the AI saved about{" "}
            <b className="hc-value-big">{money(ratio >= 10 ? Math.round(ratio) : ratio, currency)}</b> of
            people&apos;s time ({ratioText(ratio)}
            ).
          </>
        ) : (
          <>No AI cost recorded in this range.</>
        )}
      </p>
      {[
        ["Value of time saved", value, "hc-value-v"],
        ["AI cost", cost, "hc-value-c"],
      ].map(([l, v, cls], i) => (
        <div className="hc-value-row" key={l}>
          <span>{l}</span>
          <span className="hc-value-track">
            <span
              className={"hc-grow " + cls}
              style={{ width: Math.max(0.4, (v / max) * 100) + "%", animationDelay: i * 120 + "ms" }}
            />
          </span>
          <b>{money(v, currency)}</b>
        </div>
      ))}
    </div>
  );
}
