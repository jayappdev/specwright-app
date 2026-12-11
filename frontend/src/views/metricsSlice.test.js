import { describe, expect, it } from "vitest";
import { unpackRows, packRows, PACKED_COLS } from "./metricsSlice.js";
import {
  applyFilters,
  buckets,
  choices,
  colorSlots,
  delta,
  heat,
  pivot,
  previous,
  series,
  startOf,
  successRate,
  sum,
  unitFor,
  valueOf,
  fmtValue,
} from "./metricsSlice.js";

const at = (d, h = 10) => new Date(2026, 10, d, h, 30).toISOString();
const rows = [
  {
    at: at(2),
    source: "flows",
    model: "sonnet",
    project: "a",
    state: "done",
    in: 100,
    out: 10,
    cost: 0.5,
    hours: 1,
  },
  { at: at(2, 15), source: "chats", model: "sonnet", project: "a", state: "done", in: 50, out: 5, cost: 0.2 },
  { at: at(3), source: "flows", model: "gpt", project: "b", state: "failed", in: 10, out: 1, cost: 0.1 },
  {
    at: at(4),
    source: "workflow",
    model: "",
    project: "a",
    state: "done",
    in: 1000,
    out: 100,
    cost: 2,
    hours: 4,
  },
];

describe("metrics slicing", () => {
  it("names values", () => {
    expect(valueOf(rows[0], "source")).toBe("Flow runs");
    expect(valueOf(rows[3], "model")).toBe("Default model");
    expect(valueOf(rows[2], "state")).toBe("Failed");
  });
  it("filters by every chosen dimension", () => {
    expect(applyFilters(rows, { model: ["sonnet"] })).toHaveLength(2);
    expect(applyFilters(rows, { model: ["sonnet"], source: ["Chats"] })).toHaveLength(1);
    expect(applyFilters(rows, { model: [] })).toHaveLength(4);
  });
  it("lists choices, sources in their order", () => {
    expect(choices(rows, "source")).toEqual(["Spec workflow", "Flow runs", "Chats"]);
    expect(choices(rows, "project")).toEqual(["a", "b"]);
  });
  it("sums measures", () => {
    expect(sum(rows, "uses")).toBe(4);
    expect(sum(rows, "tokens")).toBe(1276);
    expect(sum(rows, "hours")).toBe(5);
  });
  it("buckets days with the empty ones", () => {
    const from = new Date(2026, 10, 2).getTime(),
      to = new Date(2026, 10, 5).getTime();
    expect(unitFor(from, to)).toBe("day");
    const ps = buckets(from, to, "day");
    expect(ps).toHaveLength(4);
    const s = series(rows, "source", "tokens", ps, "day");
    expect(s.keys[0]).toBe("Spec workflow");
    expect(s.points[0].values["Flow runs"]).toBe(110);
    expect(s.points[0].values.Chats).toBe(55);
    expect(s.points[3].values["Spec workflow"]).toBe(0);
  });
  it("folds the tail into Other", () => {
    const ps = buckets(new Date(2026, 10, 2).getTime(), new Date(2026, 10, 4).getTime(), "day");
    const s = series(rows, "source", "uses", ps, "day", 2);
    expect(s.keys).toEqual(["Flow runs", "Other"]);
    expect(s.points.reduce((a, p) => a + p.values.Other, 0)).toBe(2);
  });
  it("starts weeks on Monday", () =>
    expect(new Date(startOf(new Date(2026, 10, 8).getTime(), "week")).getDay()).toBe(1));
  it("pivots with shares", () => {
    const p = pivot(rows, "project", "cost");
    expect(p[0]).toMatchObject({ key: "a", rows: 3, failed: 0 });
    expect(p[0].share).toBeCloseTo(2.7 / 2.8);
    expect(p[1]).toMatchObject({ key: "b", failed: 1 });
  });
  it("maps weekday and hour", () => {
    const g = heat(rows, "uses");
    const d = (new Date(rows[1].at).getDay() + 6) % 7;
    expect(g[d][15]).toBe(1);
  });
  it("compares periods", () => {
    expect(delta(12, 10)).toBeCloseTo(0.2);
    expect(delta(5, 0)).toBeNull();
    const p = previous({ from: "2026-11-08T00:00:00.000Z", to: "2026-11-15T00:00:00.000Z" });
    expect(p).toEqual({ from: "2026-11-01T00:00:00.000Z", to: "2026-11-08T00:00:00.000Z" });
    expect(previous({ from: "" })).toBeNull();
  });
  it("rates success", () => {
    expect(successRate(rows)).toBe(0.75);
    expect(successRate([])).toBeNull();
  });
  it("keeps colours when filtered", () => {
    const all = colorSlots(rows, "project", "uses");
    const some = colorSlots(rows, "project", "uses");
    expect(all.b).toBe(some.b);
    expect(colorSlots(rows, "source", "uses")["Chats"]).toBe(3);
  });
  it("formats values", () => {
    expect(fmtValue("cost", 0.125)).toBe("$0.125");
    expect(fmtValue("tokens", 12500)).toBe("13K");
    expect(fmtValue("hours", 3)).toBe("3.0 h");
  });
});

describe("packed rows", () => {
  const rows = [
    {
      at: "2026-12-01T10:00:00Z",
      runId: "a",
      source: "knowledge",
      name: "Condense KB",
      step: "KB",
      project: "shop",
      workspace: "/w/shop",
      agent: "claude",
      model: "sonnet",
      state: "done",
      in: 18000,
      out: 3000,
      cached: 0,
      cost: 0.07,
      premium: 0,
      calls: 1,
      tools: 0,
      files: 0,
      hours: 0,
      reviewHours: 0,
      hoursFrom: "",
      ms: 40000,
    },
    {
      at: "2026-12-01T10:04:00Z",
      runId: "b",
      source: "flows",
      name: "Report",
      step: "answer",
      project: "shop",
      workspace: "/w/shop",
      agent: "claude",
      model: "sonnet",
      state: "failed",
      in: 1,
      out: 2,
      cached: 3,
      cost: 0,
      premium: 1,
      calls: 2,
      tools: 4,
      files: 1,
      hours: 1.5,
      reviewHours: 0.25,
      hoursFrom: "owner",
      ms: 9000,
    },
  ];
  it("round-trips what the screen uses, sending each repeated text once", () => {
    const p = packRows(rows, PACKED_COLS);
    expect(p.dict.filter((x) => x === "shop")).toHaveLength(1);
    expect(p.rows.map((r) => r[0])).toEqual([0, 240]); // seconds after the row before
    const csvOnly = new Set(["runId", "workspace"]);
    const want = rows.map((r) => Object.fromEntries(Object.entries(r).filter(([k]) => !csvOnly.has(k))));
    expect(unpackRows(p)).toEqual(want);
  });
  it("takes rows as they are, and nothing as none", () => {
    expect(unpackRows(rows)).toBe(rows);
    expect(unpackRows(null)).toEqual([]);
  });
});
