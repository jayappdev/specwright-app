import { S, update } from "../../store.js";
import { trackOf } from "./tracks.jsx";

export const STATE_LABEL = {
  locked: "Locked",
  collecting: "Collecting inputs",
  ready: "Ready to run",
  running: "Running…",
  paused: "Awaiting approval",
  done: "Approved",
  failed: "Rejected",
  error: "Failed",
  cancelled: "Cancelled",
  interrupted: "Interrupted",
};
const STATE_PILL = {
  locked: "pending",
  collecting: "pending",
  ready: "running",
  running: "running",
  paused: "paused",
  done: "done",
  failed: "failed",
  error: "failed",
  cancelled: "cancelled",
  interrupted: "interrupted",
};
export const PHASES = [
  ["Govern", 0, 0],
  ["Define", 1, 2],
  ["Design", 3, 4],
  ["Build", 5, 5],
];

export function stepState(wf, k) {
  const raw = wf.steps[k].status;
  // failed: rejected by a person; error: its run failed (the agent, the model)
  if (raw === "failed" && !wf.steps[k].rejected) return "error";
  if (raw !== "pending") return raw;
  if (k > 0 && wf.steps[k - 1].status !== "done") return "locked";
  return wf.steps[k].input.trim() ? "ready" : "collecting";
}
export const statePill = (st) => <span className={`pill pill-${STATE_PILL[st]}`}>{STATE_LABEL[st]}</span>;

// Moving to the next step: for a moment the whole picture shows (the full
// lifecycle and step list), the approved step's tick pops, the arrow draws
// in and "You are here" travels to the next step. Then it settles: the
// lifecycle folds to a one-line strip and the step list to a rail, to
// leave the screen to the step. Each can be kept open (S.layout).
const MOVE_MS = 2300,
  SETTLE_MS = 380;
const lastCur = {};
export function trackMove(wf, cur) {
  const key = wf.id + ":" + trackOf(wf).id;
  const prev = lastCur[key];
  lastCur[key] = cur;
  if (prev === undefined || cur <= prev || S.wfMove?.key === key) return;
  const m = { key, from: prev, to: cur, phase: "move" };
  S.wfMove = m;
  setTimeout(() => {
    if (S.wfMove !== m) return;
    m.phase = "settle";
    update();
    setTimeout(() => S.wfMove === m && ((S.wfMove = null), update()), SETTLE_MS);
  }, MOVE_MS);
}
export const moving = (wf) => (S.wfMove?.key === wf.id + ":" + trackOf(wf).id ? S.wfMove : null);
