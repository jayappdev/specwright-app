import { describe, expect, it } from "vitest";
import { autoModelFor, stepTier } from "./models.js";

const models = [
  { id: "opus", tier: "best", alias: true },
  { id: "claude-opus-5-5", tier: "best" },
  { id: "claude-sonnet-5-5", tier: "balanced" },
  { id: "sonnet", tier: "balanced", alias: true },
  { id: "haiku", tier: "fast", alias: true },
];

describe("Auto models", () => {
  it("runs requirements, design and the steps the rest build on on the most capable model", () => {
    for (const c of [
      "/speckit.specify",
      "/speckit.plan",
      "/flowwright.cause",
      "/flowwright.map",
      "/flowwright.slices",
    ])
      expect(stepTier(c)).toBe("best");
    expect(autoModelFor("/speckit.plan", models).id).toBe("opus");
  });
  it("runs the others on the everyday model", () => {
    for (const c of ["/speckit.implement", "/speckit.tasks", "/flowwright.discover", "/flowwright.slice"])
      expect(stepTier(c)).toBe("balanced");
    expect(autoModelFor("/speckit.implement", models).id).toBe("sonnet");
  });
  it("is null for an agent that lists no such model", () => {
    expect(autoModelFor("/speckit.implement", [{ id: "mock-best", tier: "best" }])).toBeNull();
  });
});
