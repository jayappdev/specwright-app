import { describe, it, expect } from "vitest";
import { slice, regroup, pageList, countBy } from "./pager.js";

describe("pages", () => {
  const items = Array.from({ length: 53 }, (_, i) => i + 1);
  it("slices a page, clamped", () => {
    expect(slice(items, 2, 25)).toMatchObject({ page: 2, pages: 3, start: 25, total: 53 });
    expect(slice(items, 2, 25).items[0]).toBe(26);
    expect(slice(items, 9, 25).page).toBe(3);
    expect(slice([], 1, 25)).toMatchObject({ page: 1, pages: 1, total: 0 });
  });
  it("shows the first, last and neighbouring page numbers", () => {
    expect(pageList(1, 1)).toEqual([1]);
    expect(pageList(5, 12)).toEqual([1, "…", 4, 5, 6, "…", 12]);
    expect(pageList(2, 4)).toEqual([1, 2, 3, 4]);
  });
  it("regroups a page in the groups' order", () => {
    const groups = [
      ["a", [1, 2, 3], "x"],
      ["b", [4, 5]],
    ];
    const pairs = groups.flatMap((g, gi) => g[1].map((v) => [gi, v]));
    expect(regroup(groups, pairs.slice(2, 4))).toEqual([
      ["a", [3], "x"],
      ["b", [4]],
    ]);
  });
  it("counts values with their labels, known ones first", () => {
    const rs = [{ s: "done" }, { s: "failed" }, { s: "done" }, { s: "odd" }];
    expect(countBy(rs, (r) => r.s, { running: "Running", done: "Done", failed: "Failed" })).toEqual([
      ["running", "Running", 0],
      ["done", "Done", 2],
      ["failed", "Failed", 1],
      ["odd", "odd", 1],
    ]);
  });
});
