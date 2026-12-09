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
