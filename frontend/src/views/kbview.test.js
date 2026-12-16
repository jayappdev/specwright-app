import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { sectionsOf, kindLabel, stripMarkers, TYPES } from "./kbview.js";

describe("sectionsOf", () => {
  it("joins passages under the same heading, with the first one's kind", () => {
    const s = sectionsOf([
      { heading: "", text: "Intro" },
      { heading: "A", text: "one", kind: "business", type: "rule" },
      { heading: "A", text: "two", kind: "technical", type: "api" },
      { heading: "A › B", text: "three" },
    ]);
    expect(s).toEqual([
      { heading: "", text: "Intro", kind: "", type: "" },
      { heading: "A", text: "one\n\ntwo", kind: "business", type: "rule" },
      { heading: "A › B", text: "three", kind: "", type: "" },
    ]);
  });
  it("copes with none", () => expect(sectionsOf(undefined)).toEqual([]));
});

describe("kinds", () => {
  it("labels a kind and its type", () => {
    expect(kindLabel("business", "rule")).toBe("Business · rule");
    expect(kindLabel("technical", "data-model")).toBe("Technical · data model");
    expect(kindLabel("technical", "")).toBe("Technical");
    expect(kindLabel("", "rule")).toBe("");
  });
  it("drops the markers from a snippet", () => {
    expect(stripMarkers("<!-- kb: business rule | summary: x -->\nText <!-- /kb-index -->")).toBe("Text");
  });
});

// The section editor offers the knowledge skill's types: the same as Go's.
describe("TYPES", () => {
  it("matches kbskill.Types", () => {
    const src = readFileSync(new URL("../../../internal/kbskill/kbskill.go", import.meta.url), "utf8");
    for (const kind of ["business", "technical"]) {
      const cap = kind[0].toUpperCase() + kind.slice(1);
      const m = new RegExp(cap + ":\\s*\\{([^}]*)\\}").exec(src);
      expect(m, kind).toBeTruthy();
      expect(TYPES[kind]).toEqual(JSON.parse("[" + m[1] + "]"));
    }
  });
});
