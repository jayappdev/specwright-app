import { describe, expect, it } from "vitest";
import { COL, layout } from "./RunGraph.jsx";

const step = (id) => ({ id, title: id, type: "transform", status: "pending" });
const run = (...ids) => ({ steps: ids.map(step) });
const flow = (edges, ys = {}) => ({
  nodes: Object.keys(ys).map((id) => ({ id, x: 0, y: ys[id] })),
  edges: edges.map(([from, to]) => ({ from, to })),
});

describe("layout", () => {
  it("puts steps in columns by how far along the flow they are", () => {
    const { pos } = layout(
      run("start", "a", "b", "c"),
      flow([
        ["start", "a"],
        ["start", "b"],
        ["a", "c"],
        ["b", "c"],
      ]),
    );
    expect(pos.a.x).toBe(pos.b.x);
    expect(pos.c.x - pos.a.x).toBe(COL);
    expect(pos.a.x - pos.start.x).toBe(COL);
  });

  it("orders a column top to bottom as the designer has it", () => {
    const { pos } = layout(
      run("start", "a", "b"),
      flow(
        [
          ["start", "a"],
          ["start", "b"],
        ],
        { a: 300, b: 100 },
      ),
    );
    expect(pos.b.y).toBeLessThan(pos.a.y);
  });

  it("wraps a long flow onto bands that run back the other way", () => {
    const ids = ["s", "a", "b", "c", "d"];
    const { pos } = layout(run(...ids), flow(ids.slice(1).map((id, i) => [ids[i], id])), 2 * COL + 300);
    // three columns fit: s a b, then c d come back right to left under them
    expect(pos.c.y).toBeGreaterThan(pos.b.y);
    expect(pos.c.x).toBe(pos.b.x);
    expect(pos.d.x).toBe(pos.a.x);
  });

  it("shows every step of the run, also ones the flow no longer has", () => {
    const { pos, edges } = layout(run("start", "gone"), null);
    expect(Object.keys(pos)).toEqual(["start", "gone"]);
    expect(edges).toEqual([{ from: "start", to: "gone" }]);
  });

  it("is not thrown by a loop's link back", () => {
    const { pos } = layout(
      run("start", "loop", "body"),
      flow([
        ["start", "loop"],
        ["loop", "body"],
        ["body", "loop"],
      ]),
    );
    expect(pos.body.x - pos.loop.x).toBe(COL);
    expect(pos.loop.x - pos.start.x).toBe(COL);
  });
});
