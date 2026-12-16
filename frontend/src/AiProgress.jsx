// A small "the AI is working" indicator: an animated ring, a short phrase
// for what is happening now ("Thinking", "Reading OrderStatus.java",
// "Running mvn"), the elapsed time, and a dot per tool call. It stays
// quiet on purpose: one line, a few words.
//
//   <AiProgress evs={events} />           live runs: the phrase follows the events
//   <AiProgress phases={["…", "…"]} />    calls without events: phrases rotate
import { useEffect, useRef, useState } from "react";
import { phaseOf } from "./lib/aiPhase.js";

const fmt = (s) => (s < 60 ? s + "s" : Math.floor(s / 60) + "m " + String(s % 60).padStart(2, "0") + "s");

export function AiProgress({ evs, phases, compact, className = "" }) {
  const start = useRef(Date.now()),
    [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  // count from the run's first event when there is one (survives switching screens)
  const t0 = evs?.length && evs[0].ts ? Date.parse(evs[0].ts) || start.current : start.current;
  const secs = Math.max(0, Math.round((now - t0) / 1000));
  const phase = evs
    ? phaseOf(evs)
    : phases?.length
      ? phases[Math.min(phases.length - 1, Math.floor(secs / 4))]
      : "Thinking";
  const tools = evs ? evs.filter((e) => e.type === "tool.call").length : 0;
  return (
    <div
      className={"ai-progress" + (compact ? " compact" : "") + " " + className}
      role="status"
      aria-live="polite"
      aria-label={phase}
    >
      <span className="ai-orb" aria-hidden="true">
        <i />
      </span>
      <span key={phase} className="ai-phase">
        {phase}
      </span>
      <span className="ai-dots" aria-hidden="true">
        <b />
        <b />
        <b />
      </span>
      {!compact && tools > 0 && (
        <span className="ai-tools" title={`${tools} tool call${tools === 1 ? "" : "s"}`} aria-hidden="true">
          {Array.from({ length: Math.min(tools, 12) }, (_, k) => (
            <i key={k} />
          ))}
          {tools > 12 && <em>+{tools - 12}</em>}
        </span>
      )}
      <span className="ai-time">{fmt(secs)}</span>
    </div>
  );
}
