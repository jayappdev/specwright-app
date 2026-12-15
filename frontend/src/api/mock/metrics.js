// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// The Metrics view's sums over the mock's ledger (core ailedger.go, simplified).
export function overTime(ledger, r) {
  const dayOf = (t) => {
    const d = new Date(t);
    return new Date(d.getFullYear(), d.getMonth(), d.getDate());
  };
  const key = (d) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  const end = dayOf(r.to && Date.parse(r.to) < Date.now() ? r.to : Date.now());
  let first = r.from
    ? dayOf(r.from)
    : ledger.length
      ? dayOf(Math.min(...ledger.map((e) => Date.parse(e.at))))
      : null;
  if (!first || first > end) return { over: [], overUnit: "day" };
  const week = end - first > 62 * 864e5;
  const monday = (d) => {
    const x = new Date(d);
    while (x.getDay() !== 1) x.setDate(x.getDate() - 1);
    return x;
  };
  if (week) first = monday(first);
  const over = [],
    idx = {};
  for (let d = new Date(first); d <= end; d.setDate(d.getDate() + (week ? 7 : 1))) {
    idx[key(d)] = over.length;
    over.push({
      start: key(d),
      flowRuns: 0,
      flowDone: 0,
      steps: 0,
      costUsd: 0,
      premium: 0,
      tokens: 0,
      hoursSaved: 0,
    });
  }
  for (const e of ledger) {
    let d = dayOf(e.at);
    if (week) d = monday(d);
    const p = over[idx[key(d)]];
    if (!p) continue;
    p.costUsd += e.cost_usd || 0;
    p.premium += e.premium_requests || 0;
    p.tokens += (e.input_tokens || 0) + (e.output_tokens || 0);
    if (String(e.workflow).startsWith("flow:")) {
      p.flowRuns++;
      if (e.state === "done") p.flowDone++;
      p.hoursSaved += (e.minutes_saved || 0) / 60;
    } else {
      p.aiUses = (p.aiUses || 0) + 1;
      if (["workflow", "ask"].includes(sourceOf(e))) p.steps++;
    }
  }
  return { over, overUnit: week ? "week" : "day" };
}

// where a ledger entry's AI was used (core ailedger.go sourceOf)
export const SOURCES = [
  ["workflow", "Spec workflow"],
  ["ask", "Ask AI and Flows › Start"],
  ["flows", "Flow runs"],
  ["chats", "Chats"],
  ["designer", "Flow designer"],
  ["memory", "Chat memory"],
  ["tools", "Tools and scripts"],
];
export const sourceOf = (e) => {
  const w = String(e.workflow || "");
  if (w.startsWith("flow:")) return "flows";
  if (w.startsWith("chat:")) return "chats";
  if (w === "playground") return "ask";
  if (w === "flow-designer") return "designer";
  if (w === "chat-memory") return "memory";
  if (w === "tools" || w === "tool-ai") return "tools";
  return "workflow";
};

export const cap = (s) => String(s || "").replace(/^./, (c) => c.toUpperCase());

// how a flow run's hours were worked out (core.flowHoursHow)
export function mockHoursHow(e) {
  if (e.state !== "done") return `the run did not finish (${e.state}): 0 h`;
  const h = +((e.minutes_saved || 0) / 60).toFixed(2);
  if (!e.minutes_each) return `${e.minutes_saved || 0} min = ${h} h`;
  const src = e.minutes_from === "owner" ? "set by the flow's owner" : "estimated from the flow's steps";
  const how =
    e.units > 1
      ? `${e.minutes_each} min × ${e.units} items = ${e.minutes_saved} min = ${h} h, ${src}`
      : `${e.minutes_saved} min = ${h} h, ${src}`;
  return e.review_minutes
    ? `${how}; less ${e.review_minutes} min of review: ${+((e.minutes_saved - e.review_minutes) / 60).toFixed(2)} h net`
    : how;
}
