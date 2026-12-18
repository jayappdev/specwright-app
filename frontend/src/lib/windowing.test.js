import { describe, expect, it } from "vitest";
import { windowOf } from "./windowing.js";

describe("windowOf", () => {
  const base = { viewH: 300, offset: 0, count: 10000, rowH: 30, overscan: 5 };
  it("draws the rows on screen and a few more, at the top", () => {
    expect(windowOf({ ...base, scrollTop: 0 })).toEqual({
      start: 0,
      end: 15,
      padTop: 0,
      padBottom: 9985 * 30,
    });
  });
  it("follows the scroll, keeping the full height", () => {
    const w = windowOf({ ...base, scrollTop: 3000 });
    expect([w.start, w.end]).toEqual([95, 115]);
    expect(w.padTop + (w.end - w.start) * 30 + w.padBottom).toBe(10000 * 30);
  });
  it("counts from where the list starts in the box", () => {
    expect(windowOf({ ...base, scrollTop: 200, offset: 500 }).start).toBe(0);
    expect(windowOf({ ...base, scrollTop: 800, offset: 500 }).start).toBe(5);
  });
  it("stops at the end, and copes with a short list", () => {
    const w = windowOf({ ...base, scrollTop: 10 ** 7 });
    expect([w.start, w.end, w.padBottom]).toEqual([10000, 10000, 0]);
    expect(windowOf({ ...base, count: 3, scrollTop: 0 })).toEqual({
      start: 0,
      end: 3,
      padTop: 0,
      padBottom: 0,
    });
  });
});
