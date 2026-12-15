// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// demoUsage: a month of made-up AI use for the browser preview's Metrics
// (seeded, so it is the same every time)
let demoCache = null;
export function demoUsage() {
  if (demoCache) return demoCache;
  let seed = 7;
  const rnd = () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;
  const pick = (xs) => xs[Math.floor(rnd() * xs.length)];
  const kinds = [
    [0.22, "flow:nightly-orders", "flow", 30],
    [0.12, "flow:ticket-summary", "flow", 15],
    [0.2, "chat:orders-chat", "answer", 0],
    [0.2, "playground", "playground", 0],
    [0.08, "flow-designer", "design", 0],
    [0.06, "tools", "generate", 0],
    [0.04, "chat-memory", "compact", 0],
    [0.08, "default", "plan", 0],
  ];
  const models = ["claude-sonnet-5-5", "claude-sonnet-5-5", "claude-opus-5-5", "claude-haiku-5-5"];
  const projects = [
    "~/src/orders-service",
    "~/src/orders-service",
    "~/src/billing-api",
    "~/src/inventory-sync",
  ];
  const now = Date.now(),
    out = [];
  for (let d = 30; d >= 0; d--) {
    const day = new Date(now - d * 864e5);
    const weekend = [0, 6].includes(day.getDay());
    const n = Math.round((weekend ? 3 : 14) * (0.6 + rnd() * 0.8) * (1 + (30 - d) / 60));
    for (let i = 0; i < n; i++) {
      let u = rnd(),
        k = kinds[0];
      for (const x of kinds) {
        if ((u -= x[0]) <= 0) {
          k = x;
          break;
        }
      }
      const t = new Date(day);
      t.setHours(
        weekend ? 10 + Math.floor(rnd() * 8) : 8 + Math.floor(rnd() * 11),
        Math.floor(rnd() * 60),
        0,
        0,
      );
      if (t.getTime() > now) continue;
      const model = pick(models),
        big = model.includes("opus") ? 3 : model.includes("haiku") ? 0.3 : 1;
      const inTok = Math.round((8000 + rnd() * 40000) * (k[2] === "flow" ? 1.6 : 1));
      const failed = rnd() < (k[2] === "flow" ? 0.09 : 0.03);
      out.push({
        at: t.toISOString(),
        workspace: pick(projects),
        workflow: k[1],
        step: k[2],
        agent: "claude",
        model,
        state: failed ? "failed" : "done",
        input_tokens: inTok,
        output_tokens: Math.round(inTok * (0.04 + rnd() * 0.06)),
        cached_tokens: Math.round(inTok * rnd() * 0.5),
        cost_usd: +((inTok / 1e6) * 3 * big + 0.002).toFixed(4),
        model_calls: 1 + Math.floor(rnd() * 6),
        tool_calls: Math.floor(rnd() * 8),
        minutes_saved: failed ? 0 : k[3],
        ...(k[2] === "flow"
          ? {
              minutes_each: k[3],
              units: 1,
              minutes_from: k[1].includes("ticket") ? "owner" : "estimate",
              review_minutes: failed || k[1].includes("ticket") ? 0 : 5,
            }
          : {}),
        duration_ms: Math.round(4000 + rnd() * 90000),
      });
    }
  }
  return (demoCache = out);
}
