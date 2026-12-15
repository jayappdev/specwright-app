// When a run happened, as a filter (Flows › Runs): the last hour, day,
// week or month, or the last N days ("12d").

/** @type {[string, string][]} */
export const WHEN = [
  ["1h", "Last hour"],
  ["24h", "Last 24 hours"],
  ["7d", "Last 7 days"],
  ["30d", "Last 30 days"],
];

// sinceOf: the earliest time (ms) that is within `when`; 0 for any time
/** @param {string} when @param {number} [now] */
export function sinceOf(when, now = Date.now()) {
  const m = /^(\d+)([hd])$/.exec(String(when || ""));
  if (!m || +m[1] <= 0) return 0;
  return now - +m[1] * (m[2] === "h" ? 3600e3 : 86400e3);
}

// inWhen: whether a run started at `started` (a date or ISO time) is within `when`
/** @param {string | number | Date} started @param {string} when @param {number} [now] */
export function inWhen(started, when, now = Date.now()) {
  const since = sinceOf(when, now);
  return !since || new Date(started).getTime() >= since;
}

// whenLabel: "Last 12 days" for a custom period, the chip's words otherwise
/** @param {string} when */
export function whenLabel(when) {
  const known = WHEN.find(([v]) => v === when);
  if (known) return known[1];
  const m = /^(\d+)([hd])$/.exec(String(when || ""));
  return m ? `Last ${m[1]} ${m[2] === "h" ? "hours" : +m[1] === 1 ? "day" : "days"}` : "Any time";
}
