import { describe, it, expect } from "vitest";
import { valueOf, money, ratioText } from "./metricsValue.js";

const rows = [
  { hours: 10, cost: 2, premium: 0, uses: 1 },
  { hours: 0.5, cost: 1, premium: 25, uses: 1 },
];

describe("valueOf", () => {
  it("prices hours saved and the AI's cost", () => {
    const v = valueOf(rows, { hourlyRate: 80, currency: "USD", premiumPrice: 0.04, usdRate: 1 });
    expect(v.hours).toBe(10.5);
    expect(v.value).toBe(840);
    expect(v.cost).toBeCloseTo(3 + 25 * 0.04); // dollars + premium requests
    expect(v.perHour).toBeCloseTo(4 / 10.5);
    expect(v.ratio).toBeCloseTo(840 / 4);
  });
  it("converts the AI's dollars into the currency", () => {
    const v = valueOf(rows, { hourlyRate: 70, currency: "EUR", premiumPrice: 0, usdRate: 0.9 });
    expect(v.cost).toBeCloseTo(2.7);
  });
  it("shows no return without a rate or a cost", () => {
    expect(valueOf(rows, { hourlyRate: 0, currency: "USD", premiumPrice: 0.04 }).ratio).toBe(null);
    expect(valueOf([{ hours: 1, cost: 0, premium: 0 }], { hourlyRate: 50, currency: "USD" }).ratio).toBe(
      null,
    );
  });
});

describe("formats", () => {
  it("money and ratios", () => {
    expect(money(1234.5, "USD")).toMatch(/1,235/);
    expect(money(null)).toBe("–");
    expect(ratioText(18.2)).toBe("18×");
    expect(ratioText(1.46)).toBe("1.5×");
  });
});

import { hoursRange } from "./metricsValue.js";
describe("hoursRange", () => {
  it("takes off review time and halves estimated flows for the low end", () => {
    const r = hoursRange([
      { hours: 10, reviewHours: 2, hoursFrom: "owner" },
      { hours: 4, hoursFrom: "estimate" },
      { hours: 3, hoursFrom: "step" },
      { hours: 0.5, hoursFrom: "self" },
    ]);
    expect(r.high).toBe(17.5);
    expect(r.net).toBe(15.5);
    expect(r.low).toBe(8 + 2 + 3 + 0.5);
    expect(r.calibrated).toBe(10);
    expect(r.estimated).toBe(4);
  });
});

import { hoursBySource } from "./metricsValue.js";
describe("hoursBySource", () => {
  it("splits hours by where they come from, in a fixed order", () => {
    const s = hoursBySource([
      { hours: 6, hoursFrom: "owner" },
      { hours: 2, hoursFrom: "estimate" },
      { hours: 2, hoursFrom: "" },
      { hours: 0, hoursFrom: "self" },
    ]);
    expect(s.map((x) => x.key)).toEqual(["owner", "step", "self", "estimate"]);
    expect(s[0].share).toBe(0.6);
    expect(s[3].hours).toBe(4);
  });
});
