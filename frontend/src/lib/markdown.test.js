import { describe, it, expect } from "vitest";
import { mdRender, localRef } from "./markdown.js";

describe("markdown: nothing in a result can run or send data out", () => {
  it("shows raw HTML as text", () => {
    const h = mdRender('<script>alert(1)</script> <img src=x onerror="alert(1)">');
    expect(h).not.toContain("<script");
    expect(h).not.toContain("<img");
  });
  it("blocks javascript: links", () => {
    expect(mdRender("[x](javascript:alert(1))")).toContain('href="#"');
  });
  it("blocks links that would hand the address to another program", () => {
    for (const u of ["search-ms:query=x", "ms-msdt:/id", "smb://host/share", "//evil.example/x"]) {
      expect(mdRender(`[x](${u})`)).toContain('href="#"');
    }
    expect(mdRender("[x](https://example.com/a)")).toContain('href="https://example.com/a"');
  });
  it("turns images from other sites into links, not loaded", () => {
    const h = mdRender("![chart](https://evil.example/p.png?d=secret) ![x](//evil.example/a.png)");
    expect(h).not.toContain("<img");
    expect(h).toContain('class="md-remote-img"');
    expect(h).toContain("evil.example");
  });
  it("keeps data images, and links project images to the preview", () => {
    // the app serves only its own files, so a project path as <img src>
    // never loads: it opens in the preview instead
    const h = mdRender("![a](data:image/png;base64,AAA) ![b](out/chart.png)");
    expect((h.match(/<img /g) || []).length).toBe(1);
    expect(h).toContain('data-file="out/chart.png"');
  });
});

// A list ending in an empty item ("-" or "2." alone) crashed the renderer
// (the file preview showed "u.lines[0] is undefined").
describe("empty list items", () => {
  it("render as empty items", () => {
    expect(mdRender("- a\n-")).toBe("<ul><li>a</li><li></li></ul>");
    expect(mdRender("1. one\n2.")).toBe("<ol><li>one</li><li></li></ol>");
    expect(mdRender("-")).toBe("<ul><li></li></ul>");
    expect(mdRender("- [ ] a\n-\n\ntext")).toContain("<p>text</p>");
  });
});

describe("workspace files in answers", () => {
  it("links a workspace file to the preview, not as an address", () => {
    const h = mdRender("See [the chart](out/charts/sales.svg) and [the docs](https://example.com/x).");
    expect(h).toContain('data-file="out/charts/sales.svg"');
    expect(h).not.toContain('href="out/charts/sales.svg"');
    expect(h).toContain('href="https://example.com/x"');
  });
  it("turns a workspace image into a preview link, not a broken picture", () => {
    const h = mdRender("![Sales by month](./out/charts/sales.svg)");
    expect(h).not.toContain("<img");
    expect(h).toContain('data-file="out/charts/sales.svg"');
    expect(h).toContain("Sales by month");
  });
  it("reads lines and file addresses", () => {
    expect(localRef("src/a.go#L12")).toEqual({ path: "src/a.go", line: 12 });
    expect(localRef("file:///Users/me/p/a%20b.html")).toEqual({ path: "/Users/me/p/a b.html", line: 0 });
    expect(localRef("#top")).toBe(null);
    expect(localRef("mailto:a@b.c")).toBe(null);
  });
});

describe("comments", () => {
  it("hides HTML comments, a knowledge page's markers among them, but not in code", () => {
    const h = mdRender(
      "## Refunds\n<!-- kb: business rule | summary: x -->\nText\n\n<!-- kb-index -->\n| a | b |\n|---|---|\n| 1 | 2 |\n<!-- /kb-index -->\n\n```html\n<!-- keep -->\n```",
    );
    expect(h).not.toContain("kb: business");
    expect(h).not.toContain("kb-index");
    expect(h).toContain("<table>");
    expect(h).toContain("&lt;!-- keep --&gt;");
  });
});
