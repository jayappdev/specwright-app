// Work on a run's events, done once per change of the run. While a step
// runs, every event redraws the whole app: in History or the run panel,
// the Activity rows each searched all the events for their result, and
// the usage and the time split read them all again, many times a second
// for a run of thousands of events. The app slowed to a crawl while a
// long Modernize ran. A run's events only ever grow (store.js pushes onto
// the same array, or makes a new one), so a result is kept while the
// array and its length are the same.

// cached(fn): fn(evs), computed again only when evs changed
export function cached(fn) {
  const memo = new WeakMap();
  return (evs, ...rest) => {
    if (!Array.isArray(evs) || rest.length) return fn(evs, ...rest);
    const c = memo.get(evs);
    if (c && c.n === evs.length && c.last === evs[evs.length - 1]) return c.v;
    const v = fn(evs);
    memo.set(evs, { n: evs.length, last: evs[evs.length - 1], v });
    return v;
  };
}

// resultsOf: each tool call's result (Map: call → result), in one pass: a
// call with an id gets the result with its id; one without, the next
// result of its tool
export const resultsOf = cached((evs) => {
  const out = new Map(),
    byId = new Map(),
    byTool = new Map();
  for (const e of evs) {
    if (e.type === "tool.call") {
      if (e.id) byId.set(e.id, e);
      else {
        if (!byTool.has(e.tool)) byTool.set(e.tool, []);
        byTool.get(e.tool).push(e);
      }
    } else if (e.type === "tool.result") {
      const call = (e.id && byId.get(e.id)) || byTool.get(e.tool)?.shift();
      if (!call) continue;
      if (call.id) byId.delete(call.id);
      out.set(call, e);
    }
  }
  return out;
});

// upTo: a run's first n events (History's replay position), the same
// array each time while neither changes; the whole run is the run's own
// array. A new slice on every redraw missed every cache above: History
// redid all the work for the open run on each event of a running step.
const prefixes = new WeakMap();
export function upTo(evs, n) {
  if (!Array.isArray(evs) || n >= evs.length) return evs;
  const c = prefixes.get(evs);
  if (c && c.n === n && c.len === evs.length) return c.arr;
  const arr = evs.slice(0, Math.max(0, n));
  prefixes.set(evs, { n, len: evs.length, arr });
  return arr;
}
