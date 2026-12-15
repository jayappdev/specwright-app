import { describe, expect, it } from "vitest";
import { canRetry, onErrorSummary } from "./OnError.jsx";

describe("onError", () => {
  it("only offers retries where a step calls something outside the flow", () => {
    expect(canRetry({ type: "tool" })).toBe(true);
    expect(canRetry({ type: "decision", decide: "ai" })).toBe(true);
    expect(canRetry({ type: "decision" })).toBe(false);
    expect(canRetry({ type: "transform" })).toBe(false);
  });
  it("sums up the settings", () => {
    expect(onErrorSummary({ type: "ai", retries: 2, onError: "continue" })).toBe(
      "tries again 2×, goes on if it fails",
    );
    expect(onErrorSummary({ type: "merge", retries: 2 })).toBe("");
  });
});
