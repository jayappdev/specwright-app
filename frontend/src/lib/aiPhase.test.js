import { describe, it, expect } from "vitest";
import { phaseOf } from "./aiPhase.js";

describe("phaseOf", () => {
  const call = { type: "tool.call", tool: "run_flow", args: { flow_id: "weekly-v2" } };
  const ask = { type: "permission.request", id: "p1", tool: "run_flow" };

  it("waits for you while a request is open", () => {
    expect(phaseOf([call, ask])).toBe("Waiting for you");
  });

  // Once you allow it, the tool runs (a flow can take minutes): the phrase
  // follows the tool, not the answered request.
  it("follows the tool once you answered", () => {
    expect(phaseOf([call, ask, { type: "permission.resolved", id: "p1" }])).toBe("Running the flow");
    const sec = { type: "secret.request", id: "s1" };
    expect(phaseOf([call, sec, { type: "secret.resolved", id: "s1" }])).toBe("Running the flow");
  });

  it("names a flow run reached through the extension tool", () => {
    const viaExt = { type: "tool.call", tool: "specwright_tool", args: { name: "run_flow" } };
    expect(phaseOf([viaExt])).toBe("Running the flow");
  });

  it("still waits for a second, open request", () => {
    const evs = [call, ask, { type: "permission.resolved", id: "p1" }, { type: "secret.request", id: "s2" }];
    expect(phaseOf(evs)).toBe("Waiting for you");
  });
});
