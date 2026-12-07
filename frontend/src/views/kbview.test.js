import { describe, expect, it } from "vitest";
import { sectionsOf } from "./kbview.js";

describe("sectionsOf", () => {
  it("joins passages under the same heading", () => {
    const s = sectionsOf([
      { heading: "", text: "Intro" },
      { heading: "A", text: "one" },
      { heading: "A", text: "two" },
      { heading: "A › B", text: "three" },
    ]);
    expect(s).toEqual([
      { heading: "", text: "Intro" },
      { heading: "A", text: "one\n\ntwo" },
      { heading: "A › B", text: "three" },
    ]);
  });
  it("copes with none", () => expect(sectionsOf(undefined)).toEqual([]));
});
