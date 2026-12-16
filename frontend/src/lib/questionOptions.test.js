import { describe, it, expect } from "vitest";
import { splitOptions } from "./questionOptions.js";

describe("splitOptions", () => {
  it("takes the offered answers off the question", () => {
    expect(splitOptions("Can credit pay part of the order? Options: yes; no")).toEqual({
      text: "Can credit pay part of the order?",
      options: ["yes", "no"],
    });
    expect(splitOptions("Keep a column for it, or drop it? Options: keep as legacy_rowid; drop.")).toEqual({
      text: "Keep a column for it, or drop it?",
      options: ["keep as legacy_rowid", "drop"],
    });
  });
  it("leaves a question without options whole", () => {
    expect(splitOptions("Which discount code shows the error?")).toEqual({
      text: "Which discount code shows the error?",
      options: [],
    });
    // one option is no choice: the question stays as written
    expect(splitOptions("Which one? Options: only this")).toEqual({
      text: "Which one? Options: only this",
      options: [],
    });
    expect(splitOptions("")).toEqual({ text: "", options: [] });
  });
});
