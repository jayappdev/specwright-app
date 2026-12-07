import { describe, expect, it } from "vitest";
import { notesOf, titleOf, descOf, revise, CONDENSE } from "./knowledgeNotes.js";

const md =
  "# Late orders\n\nWhy orders ship late, for the support team.\n\n## How to get it\n\n```sql\nSELECT 1;\n```";

describe("knowledge notes", () => {
  it("unwraps a markdown block", () => expect(notesOf("```markdown\n" + md + "\n```")).toBe(md));
  it("keeps plain Markdown", () => expect(notesOf("  " + md + "\n")).toBe(md));
  it("takes the title", () => expect(titleOf(md)).toBe("Late orders"));
  it("takes the first paragraph as the description", () =>
    expect(descOf(md)).toBe("Why orders ship late, for the support team."));
  it("skips headings, lists and code for the description", () =>
    expect(descOf("# T\n\n- a\n- b\n\n```sql\nx\n```\n\nThe text.")).toBe("The text."));
  it("shortens a long description", () =>
    expect(descOf("word ".repeat(100)).length).toBeLessThanOrEqual(240));
  it("revises the notes as they are now", () => {
    const p = revise(md, " add the region column ");
    expect(p).toContain(md);
    expect(p).toContain("add the region column");
  });
  it("asks for the SQL and the business context", () => {
    expect(CONDENSE).toMatch(/```sql/);
    expect(CONDENSE).toMatch(/Business context/);
  });
});
