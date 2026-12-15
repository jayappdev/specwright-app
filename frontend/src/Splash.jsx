// The launch animation: for 5 seconds while the app loads behind it, the
// app icon (build/appicon.svg) is drawn stroke by stroke — the start, the
// line to the AI step, its spark, the line to the chat, the chat's dots —
// then the name appears and it all fades into the app. A click or a key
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
      aria-label="Workflow Studio is starting"
      onClick={() => setPhase("out")}
    >
      <div className="sp-stage">
        <svg className="sp-mark" viewBox="100 100 824 824" aria-hidden="true">
          <defs>
            <linearGradient id="sp-tile" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" stopColor="#11131c" />
              <stop offset="1" stopColor="#08090e" />
            </linearGradient>
            <linearGradient id="sp-neon" gradientUnits="userSpaceOnUse" x1="230" y1="740" x2="840" y2="250">
              <stop offset="0" stopColor="#22d3ee" />
              <stop offset=".55" stopColor="#a78bfa" />
              <stop offset="1" stopColor="#f472b6" />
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
              strokeOpacity=".07"
              strokeWidth="3"
            />
          </g>
          <g
            className="sp-lines"
            filter="url(#sp-glow)"
            fill="none"
            stroke="url(#sp-neon)"
            strokeWidth="16"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <circle cx="262" cy="700" r="56" {...draw(0.35)} />
            <path d="M318 700 C392 700 384 512 424 512" {...draw(0.75, 0.4)} />
            <rect x="424" y="424" width="176" height="176" rx="44" {...draw(1.1, 0.5)} />
            <path
              className="sp-draw sp-spark"
              pathLength={1}
              strokeWidth="12"
              style={{ animationDelay: "1.45s", animationDuration: ".4s" }}
              d="M512 460 C520 498 526 504 564 512 C526 520 520 526 512 564 C504 526 498 520 460 512 C498 504 504 498 512 460 Z"
            />
            <path d="M600 512 C640 512 648 470 676 470" {...draw(1.7, 0.3)} />
            <path
              d="M700 244 H812 a54 54 0 0 1 54 54 V380 a54 54 0 0 1 -54 54 H726 L676 470 L682 430 a54 54 0 0 1 -36 -50 V298 a54 54 0 0 1 54 -54 Z"
              {...draw(1.9, 0.5)}
            />
          </g>
          {/* a spark of light running along the flow, start → AI → chat */}
          <circle className="sp-packet" r="10" fill="#fff" filter="url(#sp-glow)">
            <animateMotion
              dur="1.5s"
              begin="0.75s"
              fill="freeze"
              keyPoints="0;1"
              keyTimes="0;1"
              calcMode="spline"
              keySplines=".4 0 .2 1"
              path="M318 700 C392 700 384 512 424 512 L600 512 C640 512 648 470 676 470"
            />
          </circle>
          <g fill="#f9a8d4" filter="url(#sp-glow)">
            <circle cx="710" cy="339" r="11" {...pop(2.3)} />
            <circle cx="756" cy="339" r="11" {...pop(2.4)} />
            <circle cx="802" cy="339" r="11" {...pop(2.5)} />
          </g>
          <circle cx="262" cy="700" r="14" fill="#67e8f9" filter="url(#sp-glow)" {...pop(0.55)} />
        </svg>
        <div className="sp-name">
          {"Workflow\u00a0Studio".split("").map((c, i) => (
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
