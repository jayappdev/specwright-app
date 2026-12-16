// Where a step's time went (the run panel's "Where the time went"): the
// AI thinking and writing, the builds, the tests, other commands, flow
// runs, web pages, the agent's reading and editing, and waiting for a person, from the run's
// events. A command's time is its tool call's (duration_ms, else until
// its result); the AI's is the rest of the work. Commands the app ran
// itself, without AI (Next slice's tests, Verify slice's check), are counted as theirs and
// noted.
import { stepOf, toolBase } from "./activity.js";
import { cached, resultsOf } from "./evCache.js";

const TEST =
  /\b(test|tests|pytest|jest|vitest|mocha|surefire|failsafe|verify|ctest|rspec|phpunit|karma|playwright|cypress)\b/i;
const BUILD =
  /\b(mvnw?|gradlew?|go (build|vet|mod)|tsc|javac|kotlinc|dotnet (build|restore)|cargo (build|check)|make|cmake|msbuild|bazel|(npm|yarn|pnpm)( run)? (build|install|ci)|pip install|package|compile)\b/i;

export const PARTS = [
  ["ai", "AI thinking"],
  ["build", "Build"],
  ["test", "Tests"],
  ["cmd", "Other commands"],
  ["flow", "Running flows"],
  ["web", "Web pages"],
  ["tools", "Reading and editing"],
  ["wait", "Waiting for you"],
];

// kindOf: a tool call's part of the time
export function kindOf(tool, args = {}) {
  // A flow the AI runs (directly, or by name through the extension tool)
  // can take minutes: it is its own part, not "reading and editing".
  const t = toolBase(tool),
    inner = /extension_managed$/.test(t) ? args.name || "" : t;
  if (inner === "run_flow") return "flow";
  if (/^(browse_page|fetch_webpage|web_fetch|webfetch|websearch|http_request|http_batch)$/i.test(inner))
    return "web";
  if (stepOf(tool, args).kind !== "command") return "tools";
  const c = String(args.command || args.cmd || "");
  if (TEST.test(c)) return "test";
  if (BUILD.test(c)) return "build";
  return "cmd";
}

// timeSplit: { total, parts: [{ key, label, ms }] (those with time, in
// PARTS order), byApp: ms of commands the app ran itself }
export const timeSplit = cached(split);

function split(evs) {
  const ms = Object.fromEntries(PARTS.map(([k]) => [k, 0]));
  if (!evs?.length) return { total: 0, parts: [], byApp: 0 };
  const total = Math.max(0, ...evs.map((e) => e.dt || 0));
  const gate = evs.find((e) => e.type === "gate.wait");
  const work = gate ? gate.dt || 0 : total; // after that, it waits for a person
  let byApp = 0;
  const tools = { build: 0, test: 0, cmd: 0, flow: 0, web: 0, tools: 0 };
  for (const e of evs) {
    if (e.type !== "tool.call") continue;
    const res = resultsOf(evs).get(e);
    if (!res) continue;
    const d = res.duration_ms ?? Math.max(0, (res.dt || 0) - (e.dt || 0));
    tools[kindOf(e.tool, e.args)] += d;
    if (e.by === "app") byApp += d;
  }
  // agents run tools side by side: never more than the work's time
  const sum = Object.values(tools).reduce((a, b) => a + b, 0);
  const k = sum > work && sum > 0 ? work / sum : 1;
  for (const key of Object.keys(tools)) ms[key] = Math.round(tools[key] * k);
  ms.ai = Math.max(0, work - Math.round(sum * k));
  ms.wait = Math.max(0, total - work);
  return {
    total,
    parts: PARTS.filter(([key]) => ms[key] > 0).map(([key, label]) => ({ key, label, ms: ms[key] })),
    byApp: Math.round(byApp * k),
  };
}
