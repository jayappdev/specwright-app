import { describe, it, expect } from "vitest";
import { reportHTML, topFlows, hoursByPeriod } from "./leadershipReport.js";

const rows = [
  {
    at: "2026-12-01T10:00:00Z",
    source: "flows",
    name: "triage",
    state: "done",
    hours: 10,
    reviewHours: 2,
    hoursFrom: "owner",
  },
  { at: "2026-12-02T10:00:00Z", source: "flows", name: "triage", state: "failed", hours: 0 },
  {
    at: "2026-12-02T11:00:00Z",
    source: "flows",
    name: "notes <b>",
    state: "done",
    hours: 1,
    hoursFrom: "estimate",
  },
  {
    at: "2026-12-03T10:00:00Z",
    source: "workflow",
    name: "spec",
    state: "done",
    hours: 3,
    hoursFrom: "step",
    cost: 1.5,
  },
];

describe("leadership report", () => {
  it("ranks flows and buckets the trend", () => {
    expect(topFlows(rows).map((f) => f.name)).toEqual(["triage", "notes <b>"]);
    expect(topFlows(rows)[0]).toMatchObject({ runs: 2, done: 1, hours: 10, review: 2, from: "owner" });
    expect(hoursByPeriod(rows).length).toBe(3);
  });
  it("writes the figures and escapes names", () => {
    const html = reportHTML({
      rows,
      period: "Last 7 days",
      value: { hourlyRate: 100, currency: "USD", premiumPrice: 0.04, usdRate: 1 },
      rules: { stepHours: [{ step: "specify", hours: 3 }], setBy: "Ana" },
    });
    expect(html).toContain("14.0 h"); // 10 + 1 + 3
    expect(html).toContain("range 11.5–14.0 h"); // 8 + 0.5 + 3
    expect(html).toContain("notes &lt;b&gt;");
    expect(html).not.toContain("notes <b>");
    expect(html).toContain("Hours set by Ana");
    expect(html).toMatch(/Return/);
  });
});
