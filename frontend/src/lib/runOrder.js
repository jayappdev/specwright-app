// The latest first: a run's events in the Activity and Debug tabs, and the
// run lists of History and the Playground (by group, the group with the
// latest run first).

import { cached } from "./evCache.js";

const time = (s) => Date.parse(s) || 0;

// newestFirst: a run's events, the latest first (by time, then by order)
export const newestFirst = cached(sortNewest);

function sortNewest(evs) {
  return evs
    .map((e, i) => [e, i])
    .sort(([a, i], [b, j]) => time(b.ts) - time(a.ts) || (b.seq || 0) - (a.seq || 0) || j - i)
    .map(([e]) => e);
}

// latestGroups: [group, runs] pairs, each group's runs the latest first,
// and the group with the latest run first
export function latestGroups(groups) {
  const when = (r) => time(r.started || r.at);
  const out = [...groups].map(([g, rs]) => [g, [...rs].sort((a, b) => when(b) - when(a))]);
  return out.sort(([a, ra], [b, rb]) => when(rb[0]) - when(ra[0]) || a.localeCompare(b));
}
