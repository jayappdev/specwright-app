import { describe, expect, it } from "vitest";
import { inWhen, sinceOf, whenLabel } from "./when.js";

describe("when", () => {
  const now = Date.parse("2026-12-15T12:00:00Z");
  it("reads hours and days", () => {
    expect(sinceOf("1h", now)).toBe(now - 3600e3);
    expect(sinceOf("7d", now)).toBe(now - 7 * 86400e3);
    expect(sinceOf("", now)).toBe(0);
    expect(sinceOf("0d", now)).toBe(0);
  });
  it("keeps runs inside the period", () => {
    expect(inWhen("2026-12-15T11:30:00Z", "1h", now)).toBe(true);
    expect(inWhen("2026-12-15T10:30:00Z", "1h", now)).toBe(false);
    expect(inWhen("2026-12-03T12:00:00Z", "12d", now)).toBe(true);
    expect(inWhen("2020-01-01T00:00:00Z", "", now)).toBe(true);
  });
  it("names the period", () => {
    expect(whenLabel("24h")).toBe("Last 24 hours");
    expect(whenLabel("12d")).toBe("Last 12 days");
    expect(whenLabel("1d")).toBe("Last 1 day");
    expect(whenLabel("")).toBe("Any time");
  });
});
