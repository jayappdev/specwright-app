import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import { contentFormat } from "./lib/content.js";

// The Go and JS content detectors give the same format for the same text:
// both check testdata/content-formats.json (the Go side in
// internal/core/content_format_test.go).
const { cases } = JSON.parse(readFileSync(new URL("../../testdata/content-formats.json", import.meta.url)));

describe("contentFormat (content.js)", () => {
  it.each(cases)("$want: %j", ({ text, want }) => {
    expect(contentFormat(text)).toBe(want);
  });
  it("trusts a file name's extension first", () => {
    expect(contentFormat("a,b\n1,2", "notes.md")).toBe("md");
    expect(contentFormat("graph TD", "flow.mmd")).toBe("mermaid");
  });
});
