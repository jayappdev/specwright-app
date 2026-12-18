import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";

// The Content-Security-Policy is what keeps text from an AI, a file or a
// web page from ever running as script in the app's window, where it could
// call every backend method. A change that loosens it must fail here.
const html = readFileSync(new URL("../../index.html", import.meta.url), "utf8");
const csp = /http-equiv="Content-Security-Policy"\s+content="([^"]+)"/.exec(html)?.[1] || "";
const directive = (name) =>
  csp
    .split(";")
    .map((d) => d.trim())
    .find((d) => d.startsWith(name + " ")) || "";

describe("the page's Content-Security-Policy", () => {
  it("is there", () => {
    expect(csp).not.toBe("");
  });
  it("runs only the app's own scripts", () => {
    expect(directive("script-src")).toBe("script-src 'self'");
  });
  it("locks plugins, the base address and forms", () => {
    expect(directive("object-src")).toBe("object-src 'none'");
    expect(directive("base-uri")).toBe("base-uri 'none'");
    expect(directive("form-action")).toBe("form-action 'none'");
  });
  it("loads nothing from other sites", () => {
    for (const d of ["default-src", "img-src", "font-src", "style-src", "frame-src"]) {
      expect(directive(d)).not.toMatch(/https?:|\*(?!:)/);
    }
  });
});
