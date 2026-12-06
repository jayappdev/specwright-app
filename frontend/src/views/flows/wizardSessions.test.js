import { describe, it, expect } from "vitest";
import { filterSessions, phaseStep, phaseCounts } from "./wizardSessions.js";

const list = [
  { id: "a", title: "Daily blocking issues report", phase: "drafts" },
  { id: "b", title: "Jira acceptance criteria", phase: "applied" },
  { id: "c", title: "Weekly issues digest", phase: "clarify" },
];

describe("wizard sessions", () => {
  it("filters by every word of the search, in any order, and by phase", () => {
    expect(filterSessions(list, "issues").map((x) => x.id)).toEqual(["a", "c"]);
    expect(filterSessions(list, "report blocking").map((x) => x.id)).toEqual(["a"]);
    expect(filterSessions(list, "issues", "clarify").map((x) => x.id)).toEqual(["c"]);
    expect(filterSessions(list, "", "")).toHaveLength(3);
  });
  it("knows how far a session got and counts the phases", () => {
    expect(phaseStep("requirements")).toBe(1);
    expect(phaseStep("applied")).toBe(5);
    expect(phaseStep("?")).toBe(0);
    expect(phaseCounts(list).find(([k]) => k === "drafts")[2]).toBe(1);
  });
});
