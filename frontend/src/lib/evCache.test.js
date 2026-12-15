import { describe, expect, it } from "vitest";
import { cached, resultsOf } from "./evCache.js";

describe("a run's events, worked on once per change", () => {
  it("computes again only when the run has new events", () => {
    let calls = 0;
    const count = cached((evs) => (calls++, evs.length));
    const evs = [{ seq: 1 }];
    expect(count(evs)).toBe(1);
    expect(count(evs)).toBe(1);
    expect(calls).toBe(1);
    evs.push({ seq: 2 }); // store.js adds live events to the same array
    expect(count(evs)).toBe(2);
    expect(count([{ seq: 1 }])).toBe(1); // another array
    expect(calls).toBe(3);
  });

  it("finds each tool call's result in one pass", () => {
    const a = { seq: 1, type: "tool.call", tool: "Bash", id: "a" },
      b = { seq: 2, type: "tool.call", tool: "Read" },
      c = { seq: 3, type: "tool.call", tool: "Bash", id: "c" },
      rc = { seq: 4, type: "tool.result", tool: "Bash", id: "c" },
      rb = { seq: 5, type: "tool.result", tool: "Read" },
      ra = { seq: 6, type: "tool.result", tool: "Bash", id: "a" };
    const r = resultsOf([a, b, c, rc, rb, ra]);
    expect(r.get(a)).toBe(ra);
    expect(r.get(b)).toBe(rb);
    expect(r.get(c)).toBe(rc);
    expect(resultsOf([a]).get(a)).toBeUndefined(); // still running
  });

  it("is fast on a long run", () => {
    const evs = [];
    for (let i = 0; i < 5000; i++)
      evs.push(
        { seq: 2 * i, type: "tool.call", tool: "Bash", id: "t" + i },
        { seq: 2 * i + 1, type: "tool.result", tool: "Bash", id: "t" + i },
      );
    const t = performance.now();
    for (let k = 0; k < 50; k++) resultsOf(evs); // 50 redraws: one pass
    expect(resultsOf(evs).size).toBe(5000);
    expect(performance.now() - t).toBeLessThan(200);
  });
});

describe("History's replay position", () => {
  it("gives the same array while neither the run nor the position changes", async () => {
    const { upTo } = await import("./evCache.js");
    const evs = [{ seq: 1 }, { seq: 2 }, { seq: 3 }];
    expect(upTo(evs, 3)).toBe(evs); // the whole run: its own array
    const two = upTo(evs, 2);
    expect(two.map((e) => e.seq)).toEqual([1, 2]);
    expect(upTo(evs, 2)).toBe(two); // a redraw: the same, so the caches hold
    evs.push({ seq: 4 });
    expect(upTo(evs, 4)).toBe(evs);
    expect(upTo(evs, 1)).not.toBe(two);
  });
});
