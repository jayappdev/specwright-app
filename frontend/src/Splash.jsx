// The launch animation: for 5 seconds while the app loads behind it, the
// app icon (build/appicon.svg) is drawn stroke by stroke — the knowledge
// graph's links and nodes, then the flow's path through it and the AI
// spark at its end — then the name appears and it all fades into the app. A click or a key
// skips it; with reduced motion it is a short fade. Not in a runner window.
import { useEffect, useState } from "react";

const TOTAL = 5000;
const K = TOTAL / 3000; // the strokes were timed for 3 seconds: stretch them to TOTAL
const reduced = () => {
  try {
    return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  } catch {
    return false;
  }
};
const runner = () => {
  try {
    return !!new URLSearchParams(location.search).get("runner");
  } catch {
    return false;
  }
};

// stroke: one line of the mark, drawn from start to end after `at` seconds
const draw = (at, dur = 0.45) => ({
  pathLength: 1,
  className: "sp-draw",
  style: { animationDelay: at * K + "s", animationDuration: dur * K + "s" },
});
const pop = (at) => ({ className: "sp-pop", style: { animationDelay: at * K + "s" } });

export function Splash() {
  const [phase, setPhase] = useState(() => (runner() ? "gone" : "on")); // on | out | gone
  useEffect(() => {
    if (phase === "gone") return;
    const short = reduced();
    const out = setTimeout(() => setPhase("out"), short ? 500 : TOTAL - 450);
    const gone = setTimeout(() => setPhase("gone"), short ? 800 : TOTAL);
    const skip = () => setPhase((p) => (p === "on" ? "out" : p));
    window.addEventListener("keydown", skip);
    return () => {
      clearTimeout(out);
      clearTimeout(gone);
      window.removeEventListener("keydown", skip);
    };
  }, []);
  useEffect(() => {
    if (phase !== "out") return;
    const t = setTimeout(() => setPhase("gone"), 450);
    return () => clearTimeout(t);
  }, [phase]);
  if (phase === "gone") return null;
  return (
    <div
      className={"splash" + (phase === "out" ? " is-out" : "") + (reduced() ? " is-still" : "")}
      role="status"
      aria-label="Flow Studio is starting"
      onClick={() => setPhase("out")}
    >
      <div className="sp-stage">
        <svg className="sp-mark" viewBox="100 100 824 824" aria-hidden="true">
          <defs>
            <linearGradient id="sp-tile" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" stopColor="#1d1520" />
              <stop offset="1" stopColor="#0c0a10" />
            </linearGradient>
            <linearGradient id="sp-flow" gradientUnits="userSpaceOnUse" x1="300" y1="690" x2="700" y2="420">
              <stop offset="0" stopColor="#ffb020" />
              <stop offset=".55" stopColor="#ff4d4d" />
              <stop offset="1" stopColor="#c13cff" />
            </linearGradient>
            <filter id="sp-glow" x="-30%" y="-30%" width="160%" height="160%">
              <feGaussianBlur in="SourceGraphic" stdDeviation="12" result="soft" />
              <feColorMatrix
                in="soft"
                type="matrix"
                values="1 0 0 0 0  0 1 0 0 0  0 0 1 0 0  0 0 0 .7 0"
                result="halo"
              />
              <feMerge>
                <feMergeNode in="halo" />
                <feMergeNode in="SourceGraphic" />
              </feMerge>
            </filter>
          </defs>
          <g className="sp-tile">
            <rect x="100" y="100" width="824" height="824" rx="190" fill="url(#sp-tile)" />
            <rect
              x="102"
              y="102"
              width="820"
              height="820"
              rx="188"
              fill="none"
              stroke="#fff"
              strokeOpacity=".08"
              strokeWidth="3"
            />
          </g>
          {/* the knowledge: the graph's links, then its nodes */}
          <g
            fill="none"
            stroke="#fff"
            strokeOpacity=".26"
            strokeWidth="14"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <path d="M300 690 L420 420 L560 300" {...draw(0.35, 0.5)} />
            <path d="M420 420 L300 330 L560 300" {...draw(0.55, 0.5)} />
            <path d="M560 300 L700 420 L760 560 L700 700 L560 560" {...draw(0.75, 0.6)} />
          </g>
          <g fill="#fff" fillOpacity=".45">
            <circle cx="420" cy="420" r="32" {...pop(0.7)} />
            <circle cx="300" cy="330" r="28" {...pop(0.8)} />
            <circle cx="560" cy="300" r="30" {...pop(0.9)} />
            <circle cx="760" cy="560" r="28" {...pop(1.1)} />
            <circle cx="700" cy="700" r="32" {...pop(1.2)} />
          </g>
          {/* the flow: one bright path through it */}
          <g
            filter="url(#sp-glow)"
            fill="none"
            stroke="url(#sp-flow)"
            strokeWidth="56"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <path d="M300 690 L560 560 L700 420" {...draw(1.35, 0.6)} />
          </g>
          <circle cx="300" cy="690" r="62" fill="#ffb020" {...pop(1.3)} />
          <circle cx="560" cy="560" r="52" fill="#ff4d4d" {...pop(1.6)} />
          {/* a spark of light running along the flow, to the AI spark */}
          <circle
            className="sp-packet"
            r="14"
            fill="#fff"
            filter="url(#sp-glow)"
            style={{ animationDelay: "2.2s", animationDuration: "1.3s" }}
          >
            <animateMotion
              dur="1.2s"
              begin="2.2s"
              fill="freeze"
              keyPoints="0;1"
              keyTimes="0;1"
              calcMode="spline"
              keySplines=".4 0 .2 1"
              path="M300 690 L560 560 L700 420"
            />
          </circle>
          <path
            d="M700 324 C709 390 720 401 796 420 C720 439 709 450 700 516 C691 450 680 439 604 420 C680 401 691 390 700 324 Z"
            fill="#fff"
            filter="url(#sp-glow)"
            {...pop(2.05)}
          />
        </svg>
        <div className="sp-name">
          {"Flow\u00a0Studio".split("").map((c, i) => (
            <span key={i} style={{ animationDelay: 1.9 * K + i * 0.04 + "s", "--i": i }}>
              {c}
            </span>
          ))}
        </div>
        <div className="sp-tag">Flows, chats and AI — getting your project ready</div>
        <div className="sp-bar" aria-hidden="true">
          <i />
        </div>
      </div>
    </div>
  );
}
