import { describe, it, expect } from "vitest";
import { stepIndex } from "./stepIndex.js";

describe("stepIndex", () => {
  it("keeps a selection inside the steps", () => {
    expect(stepIndex(2, 4)).toBe(2);
    expect(stepIndex(7, 4)).toBe(3); // fewer steps after switching kind of work
    expect(stepIndex(-1, 4)).toBe(0); // currentStep of an empty workflow, kept after steps arrive
  });
  it("treats an unset selection as the first step", () => {
    expect(stepIndex(undefined, 4)).toBe(0);
    expect(stepIndex(NaN, 4)).toBe(0);
    expect(stepIndex(null, 4)).toBe(0);
  });
  it("has no step to show when there are none", () => {
    expect(stepIndex(0, 0)).toBe(-1);
    expect(stepIndex(undefined, 0)).toBe(-1);
  });
});
