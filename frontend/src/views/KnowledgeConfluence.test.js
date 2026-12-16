import { describe, it, expect } from "vitest";
import { pageLinks, anchorOf } from "./KnowledgeConfluence.jsx";
import { mdRender } from "../lib/markdown.js";

describe("Prepare for Confluence: the page preview's links", () => {
  it("opens pages of the tree here, and goes to a page's sections", () => {
    const html = pageLinks(
      mdRender("See [Refunds](refunds.md), [a file](docs/x.md) and [the rule](#refund-within-30-days)."),
      new Set(["refunds", "index"]),
    );
    expect(html).toContain('data-kbpage="refunds" title="Open this page"');
    expect(html).toContain('data-file="docs/x.md"'); // not a page: a file link still
    expect(html).toContain('data-kbanchor="refund-within-30-days"');
    expect(html).not.toContain('href="#');
  });
  it("makes a heading's anchor as the app does", () => {
    expect(anchorOf("Refund within 30 days")).toBe("refund-within-30-days");
    expect(anchorOf(" Data model: fields & types ")).toBe("data-model-fields--types");
  });
});
