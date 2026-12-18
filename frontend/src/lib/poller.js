// One timer for every repeating job in the UI: lists that reload, clocks
// that count a run's time, wall-screen dashboards. Separate setIntervals
// wake the app at scattered moments and redraw it once for each; here jobs
// that fall due together run together, so the screen redraws once. Due
// times are whole multiples of a job's period, so every one-second clock
// ticks at the same moment.
//
// While the window is in the background no job runs (unless it asks to);
// when it comes back, jobs that asked to `wake` run at once, so a list
// shows what happened meanwhile without waiting for its next turn.

/**
 * @typedef {{ whileHidden?: boolean, wake?: boolean }} JobOptions
 * @typedef {{ ms: number, fn: () => unknown, due: number, busy: boolean } & JobOptions} Job
 */

/**
 * @param {{
 *   now?: () => number,
 *   hidden?: () => boolean,
 *   setTimer?: (fn: () => void, ms: number) => unknown,
 *   clearTimer?: (id: unknown) => void,
 * }} [env]
 */
export function createPoller(env = {}) {
  const now = env.now || Date.now;
  const hidden = env.hidden || (() => false);
  const setTimer = env.setTimer || ((fn, ms) => setTimeout(fn, ms));
  const clearTimer = env.clearTimer || ((id) => clearTimeout(/** @type {any} */ (id)));
  /** @type {Set<Job>} */
  const jobs = new Set();
  /** @type {unknown} */
  let timer = null;

  const next = (/** @type {number} */ t, /** @type {number} */ ms) => (Math.floor(t / ms) + 1) * ms;

  /** @param {Job} j */
  function run(j) {
    if (j.busy) return; // the last load is still out: skip this turn
    let r;
    try {
      r = j.fn();
    } catch {
      return; // the next turn tries again
    }
    if (r && typeof (/** @type {any} */ (r).then) === "function") {
      j.busy = true;
      /** @type {Promise<unknown>} */ (r).then(
        () => (j.busy = false),
        () => (j.busy = false),
      );
    }
  }

  function schedule() {
    if (timer !== null) clearTimer(timer);
    timer = null;
    if (!jobs.size) return;
    let due = Infinity;
    for (const j of jobs) due = Math.min(due, j.due);
    timer = setTimer(tick, Math.max(0, due - now()));
  }

  function tick() {
    timer = null;
    const t = now(),
      back = hidden();
    for (const j of jobs) {
      if (j.due > t) continue;
      j.due = next(t, j.ms);
      if (!back || j.whileHidden) run(j);
    }
    schedule();
  }

  return {
    /**
     * Runs fn every ms milliseconds until the returned stop is called.
     * @param {number} ms
     * @param {() => unknown} fn
     * @param {JobOptions} [opts]
     */
    every(ms, fn, opts = {}) {
      /** @type {Job} */
      const j = { ms, fn, due: next(now(), ms), busy: false, ...opts };
      jobs.add(j);
      schedule();
      return () => {
        jobs.delete(j);
        schedule();
      };
    },
    /** The window is in front again: run the jobs that asked to wake. */
    wake() {
      for (const j of jobs) if (j.wake) run(j);
    },
    /** How many jobs are waiting (for tests and the profiler). */
    size: () => jobs.size,
  };
}

const doc = typeof document === "undefined" ? null : document;

// The app's one poller.
export const poller = createPoller({ hidden: () => !!doc?.hidden });
doc?.addEventListener("visibilitychange", () => !doc.hidden && poller.wake());
