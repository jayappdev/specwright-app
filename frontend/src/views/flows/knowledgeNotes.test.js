import { describe, expect, it } from "vitest";
import { notesOf, titleOf, descOf, revise, fixPrompt, entryTitles, problemGroups } from "./knowledgeNotes.js";
import { mdRender } from "../../lib/markdown.js";

const md =
  "# Late orders\n\nWhy orders ship late, for the support team.\n\n## How to get it\n\n```sql\nSELECT 1;\n```";

const entries = `---
id: new-1
title: Late order
type: concept
tags: [order]
---

## Summary
A late order is an order shipped after its promised date.

## Sources
Chat

---
id: new-2
title: "How to find late orders"
type: how-to
---

## Summary
Run the late orders query.
`;

describe("knowledge entries", () => {
  it("unwraps a markdown block", () => expect(notesOf("```markdown\n" + md + "\n```")).toBe(md));
  it("keeps plain Markdown", () => expect(notesOf("  " + md + "\n")).toBe(md));
  it("takes the title from the first entry", () => expect(titleOf(entries)).toBe("Late order"));
  it("lists every entry's title", () =>
    expect(entryTitles(entries)).toEqual(["Late order", "How to find late orders"]));
  it("falls back to the first heading", () => expect(titleOf(md)).toBe("Late orders"));
  it("takes the first Summary as the description", () =>
    expect(descOf(entries)).toBe("A late order is an order shipped after its promised date."));
  it("skips headings, lists and code for the description", () =>
    expect(descOf("# T\n\n- a\n- b\n\n```sql\nx\n```\n\nThe text.")).toBe("The text."));
  it("shortens a long description", () =>
    expect(descOf("word ".repeat(100)).length).toBeLessThanOrEqual(240));
  it("revises the entries as they are now, keeping their templates", () => {
    const p = revise(md, " add the region column ");
    expect(p).toContain(md);
    expect(p).toContain("add the region column");
    expect(p).toMatch(/metadata block/);
  });
  it("asks the AI to fix only what blocks the save", () => {
    const p = fixPrompt(entries, [
      { entry: 2, title: "How to find late orders", block: true, text: "It lacks ## Steps." },
      { entry: 1, block: false, text: "No owner." },
    ]);
    expect(p).toContain("Entry 2 (How to find late orders): It lacks ## Steps.");
    expect(p).not.toContain("No owner.");
  });
  it("groups the checks", () => {
    const g = problemGroups([{ block: true }, { block: false }, { block: false }]);
    expect([g.block.length, g.warn.length]).toEqual([1, 2]);
  });
  it("shows every entry's metadata block as a table", () => {
    const h = mdRender(entries);
    expect(h.match(/<table/g)).toHaveLength(2);
    expect(h).toContain("How to find late orders");
    expect(mdRender("Above\n\n---\n\nBelow")).toMatch(/<hr/);
  });
  it("shows an entry's metadata block as a table", () => {
    const h = mdRender(entries.split("\n---\nid: new-2")[0]);
    expect(h).toContain("<table");
    expect(h).toContain("Late order");
    expect(h).not.toMatch(/<hr/);
  });
});
