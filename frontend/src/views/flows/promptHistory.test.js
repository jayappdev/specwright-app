import { describe, it, expect } from "vitest";
import { freshNav, remember, step, atEdge } from "./promptHistory.js";

describe("prompt history", () => {
  it("remembers sent prompts, without blanks or repeats", () => {
    const l = [];
    remember(l, "a");
    remember(l, "  ");
    remember(l, "a");
    remember(l, "b ");
    expect(l).toEqual(["a", "b"]);
  });

  it("goes up to older prompts and down back to the draft", () => {
    const l = ["one", "two", "three"],
      n = freshNav();
    expect(step(l, n, "draft", -1)).toBe("three");
    expect(step(l, n, "three", -1)).toBe("two");
    expect(step(l, n, "two", -1)).toBe("one");
    expect(step(l, n, "one", -1)).toBe(null); // the oldest
    expect(step(l, n, "one", 1)).toBe("two");
    expect(step(l, n, "two", 1)).toBe("three");
    expect(step(l, n, "three", 1)).toBe("draft");
    expect(step(l, n, "draft", 1)).toBe(null);
  });

  it("does nothing with no history", () => {
    expect(step([], freshNav(), "x", -1)).toBe(null);
  });

  it("moves through history only from the first or last line", () => {
    expect(atEdge("ab\ncd", 1, 1, -1)).toBe(true);
    expect(atEdge("ab\ncd", 4, 4, -1)).toBe(false);
    expect(atEdge("ab\ncd", 4, 4, 1)).toBe(true);
    expect(atEdge("ab\ncd", 1, 1, 1)).toBe(false);
    expect(atEdge("abc", 0, 2, -1)).toBe(false);
  });
});
