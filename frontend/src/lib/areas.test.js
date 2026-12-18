import { describe, expect, it } from "vitest";
import { createAreas, sameShallow } from "./areas.js";

describe("update areas", () => {
  it("moves the whole app only for a plain update", () => {
    const a = createAreas();
    a.bump();
    const app = a.version();
    a.bump("canvas");
    a.bump("designer");
    expect(a.version()).toBe(app); // the root does not redraw for a drag or an edit
  });
  it("moves an area for its own updates and for plain ones", () => {
    const a = createAreas();
    const canvas = () => a.version(["designer", "canvas"]),
      designer = () => a.version(["designer"]);
    let c = canvas(),
      d = designer();
    a.bump("canvas"); // a drag: the canvas alone
    expect(canvas()).toBeGreaterThan(c);
    expect(designer()).toBe(d);
    c = canvas();
    a.bump("designer"); // an edit in the inspector: the designer and its canvas
    expect(designer()).toBeGreaterThan(d);
    expect(canvas()).toBeGreaterThan(c);
    d = designer();
    a.bump(); // anything else: everyone
    expect(designer()).toBeGreaterThan(d);
  });
});

describe("sameShallow", () => {
  it("compares one level down", () => {
    expect(sameShallow([1, "a"], [1, "a"])).toBe(true);
    expect(sameShallow({ n: 1, s: "x" }, { n: 1, s: "x" })).toBe(true);
    expect(sameShallow([1], [1, 2])).toBe(false);
    expect(sameShallow([{}], [{}])).toBe(false);
    expect(sameShallow([], {})).toBe(false);
    expect(sameShallow(NaN, NaN)).toBe(true);
    expect(sameShallow(null, 0)).toBe(false);
  });
});
