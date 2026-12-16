import { describe, it, expect } from "vitest";
import { words, lowerFirst, measureWords } from "./words.js";

describe("words", () => {
  it("puts ids in words", () => {
    expect(words("category_rows")).toBe("Category rows");
    expect(words("account-restriction-total")).toBe("Account restriction total");
    expect(words("open")).toBe("Open");
    expect(words("Open tickets")).toBe("Open tickets");
    expect(words("")).toBe("");
  });
  it("lowers a first letter unless it starts an acronym", () => {
    expect(lowerFirst("Open tickets")).toBe("open tickets");
    expect(lowerFirst("SLA breaches")).toBe("SLA breaches");
  });
  it("says what a tile measures", () => {
    expect(measureWords("count()")).toBe("Count");
    expect(measureWords("")).toBe("Count");
    expect(measureWords("sum(open)")).toBe("Total open");
    expect(measureWords("avg(age_days)")).toBe("Average age days");
    expect(measureWords("max(SLA_hours)")).toBe("Highest SLA hours");
    expect(measureWords("total_value")).toBe("Total value");
  });
});
