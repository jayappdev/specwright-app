// Closable folds a box to one line and keeps it folded by id; Show opens it.
import { describe, expect, it } from "vitest";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { S } from "../store.js";
import { Closable } from "./Closable.jsx";

const box = (id) =>
  renderToString(
    createElement(
      Closable,
      { id, summary: "Read the pages failed: give requests", error: true },
      createElement("div", { className: "banner error" }, "Read the pages failed: give requests …"),
    ),
  );

describe("Closable", () => {
  it("shows the box with a Close button", () => {
    const html = box("run-1:error");
    expect(html).toContain('class="banner error"');
    expect(html).toContain('aria-label="Close"');
    expect(html).not.toContain("Show");
  });
  it("folded, shows one line with Show, only for that id", () => {
    S.folded = { "run-1:error": true };
    const html = box("run-1:error");
    expect(html).toContain("closable-folded");
    expect(html).toContain("Show");
    expect(html).not.toContain('aria-label="Close"');
    expect(box("run-2:error")).toContain('aria-label="Close"');
    S.folded = {};
  });
});
