// foldJobs: the runs of one background job (a Condense of a knowledge base,
// dozens of AI requests) become one entry, in the place of its newest run.
// A job entry looks like a run (id, title, state, started, usage, archived,
// group), so filters, search and paging work on it as on any run, and
// carries its runs, newest first. Runs list newest first.
const LIVE = ["running", "paused", "waiting"];
const USAGE = [
  "input_tokens",
  "output_tokens",
  "cached_tokens",
  "tool_calls",
  "files_created",
  "files_modified",
  "cost_usd",
  "premium_requests",
];

// a run's job: its own, or for a Condense recorded before runs named their
// job, the one its title says
const OLD_CONDENSE = "Condense the knowledge base ";
const jobOf = (r) =>
  r.job || (r.title?.startsWith(OLD_CONDENSE) ? "Condense " + r.title.slice(OLD_CONDENSE.length) : "");

export function foldJobs(runs) {
  const out = [],
    jobs = new Map();
  for (const r of runs) {
    const job = jobOf(r);
    if (!job) {
      out.push(r);
      continue;
    }
    const key = job + "\u0000" + ((r.parents && r.parents[0]) || r.id);
    let j = jobs.get(key);
    if (!j) {
      j = { jobKey: key, job, runs: [] };
      jobs.set(key, j);
      out.push(j);
    }
    j.runs.push(r);
  }
  for (const j of jobs.values()) finish(j);
  return out;
}

function finish(j) {
  const rs = j.runs,
    first = rs[0];
  const states = new Set(rs.map((r) => r.state));
  const state = LIVE.find((s) => states.has(s)) || (states.has("failed") ? "failed" : first.state);
  const usage = {};
  for (const k of USAGE) usage[k] = rs.reduce((a, r) => a + (+(r.usage || {})[k] || 0), 0);
  Object.assign(j, {
    id: "job:" + j.jobKey,
    title: j.job,
    kind: first.kind,
    workflow: first.workflow,
    step: first.step,
    agent: first.agent,
    model: first.model,
    state,
    started: first.started,
    usage,
    archived: rs.every((r) => r.archived),
    group: first.group,
    ask: rs.map((r) => r.ask || "").join(" "),
  });
}
