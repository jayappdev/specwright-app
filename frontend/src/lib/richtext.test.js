import { describe, expect, it } from "vitest";
import { mdToRules, nextRuleId, parseFilePatterns, rulesToMd } from "./richtext.js";

describe("rules as Markdown", () => {
  const rules = [
    { id: "R-001", text: "Use **UTC** for times." },
    { id: "R-002", text: "No secrets in logs.\n\n- not even tokens" },
    { id: "R-003", text: "Migrations are append-only.", files: ["db/**", "*.sql"] },
  ];
  it("round-trips", () => expect(mdToRules(rulesToMd(rules))).toEqual(rules));
  it("writes a rule's files first in its body", () =>
    expect(rulesToMd(rules)).toContain("## R-003\n\nFiles: `db/**`, `*.sql`\n\nMigrations are append-only."));
  it("reads typed patterns", () =>
    expect(parseFilePatterns(" `db/**`, *.sql ,, ")).toEqual(["db/**", "*.sql"]));
  it("numbers the next rule", () => expect(nextRuleId(rules)).toBe("R-004"));
});
