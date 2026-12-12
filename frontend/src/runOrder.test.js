import { describe, expect, it } from "vitest";
import { latestGroups, newestFirst } from "./runOrder.js";

describe("the latest first", () => {
  it("orders a run's events by time, the latest first", () => {
    const evs = [
      { seq: 1, ts: "2026-12-12T10:00:00.5Z", type: "run.start" },
      { seq: 2, ts: "2026-12-12T10:00:01.25Z", type: "tool.call" },
      { seq: 3, ts: "2026-12-12T10:00:01.3Z", type: "tool.result" },
    ];
    expect(newestFirst(evs).map((e) => e.seq)).toEqual([3, 2, 1]);
    // the same time: the later one in order first
    expect(newestFirst([{ seq: 4 }, { seq: 5 }]).map((e) => e.seq)).toEqual([5, 4]);
    expect(evs.map((e) => e.seq)).toEqual([1, 2, 3]); // not changed in place
  });

  it("puts the group with the latest run first, each group's latest run first", () => {
    const groups = new Map([
      [
        "Alpha",
        [
          { id: "a1", started: "2026-12-10T09:00:00Z" },
          { id: "a2", started: "2026-12-11T09:00:00Z" },
        ],
      ],
      ["", [{ id: "u1", started: "2026-12-12T09:00:00Z" }]],
      ["Beta", [{ id: "b1", at: "2026-12-09T09:00:00Z" }]],
    ]);
    const out = latestGroups(groups.entries());
    expect(out.map(([g]) => g)).toEqual(["", "Alpha", "Beta"]);
    expect(out[1][1].map((r) => r.id)).toEqual(["a2", "a1"]);
  });
});
