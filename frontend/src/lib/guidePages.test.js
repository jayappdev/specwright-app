import { describe, expect, it } from "vitest";
import { readFileSync, readdirSync } from "node:fs";
import { PAGES, HELP_FOR, helpFor } from "./guidePages.js";

const md = (name) =>
  readFileSync(new URL(`../../../internal/builtin/guide/${name}.md`, import.meta.url), "utf8");

describe("Help for each screen", () => {
  it("names a page that exists and a section that page has", () => {
    const names = new Set(PAGES.map((p) => p[0]));
    for (const [view, [page, heading]] of Object.entries(HELP_FOR)) {
      expect(names.has(page), `${view}: ${page}`).toBe(true);
      if (heading)
        expect(md(page).split("\n"), `${view}: ${page} › ${heading}`).toContain(
          (/^[A-Z]/.test(heading) && md(page).includes("### " + heading) ? "### " : "## ") + heading,
        );
    }
  });

  it("lists every guide page except the generated step guide (Help shows that one itself)", () => {
    const files = readdirSync(new URL("../../../internal/builtin/guide/", import.meta.url))
      .filter((f) => f.endsWith(".md") && f !== "step-guide.md")
      .map((f) => f.slice(0, -3));
    expect(PAGES.map((p) => p[0]).sort()).toEqual(files.sort());
  });

  it("opens on the overview for a screen it does not know", () => {
    expect(helpFor("nowhere")).toEqual({ page: "overview", heading: "" });
  });
});
