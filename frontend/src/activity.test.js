import { describe, it, expect } from "vitest";
import { humanize, stepOf, summarize } from "./activity.js";

describe("activity", () => {
  it("humanizes tool names", () => {
    expect(humanize("bdc_systems_list_calls")).toBe("Bdc systems list calls");
    expect(humanize("orders-db")).toBe("Orders db");
  });
  it("says what each call did", () => {
    expect(
      stepOf("mcp__agentbridge__read_file", { path: ".codegen/skills/project/code-review/SKILL.md" }),
    ).toEqual({
      kind: "skill",
      title: "Loading the code review skill",
    });
    expect(stepOf("mcp__agentbridge__read_file", { path: "specs/001/spec.md" }).title).toBe("Read spec.md");
    expect(stepOf("Bash", { command: "npm test" })).toEqual({ kind: "command", title: "Ran npm test" });
    expect(stepOf("mcp__agentbridge__extension_managed", { name: "bdc_systems_list_calls" })).toEqual({
      kind: "tool",
      title: "Bdc systems list calls",
    });
    expect(stepOf("mcp__agentbridge__fetch_webpage", { url: "https://example.com/a" }).title).toBe(
      "Fetched example.com",
    );
    expect(stepOf("mcp__agentbridge__app_guide", { query: "Chatflow" }).title).toBe(
      "Looked up “Chatflow” in the guide",
    );
    expect(stepOf("mcp__agentbridge__summarize_calls_by_day", {})).toEqual({
      kind: "tool",
      title: "Summarize calls by day",
    });
  });
  it("sums the steps up in one line", () => {
    const s = [{ kind: "skill" }, { kind: "tool" }, { kind: "tool" }, { kind: "tool" }, { kind: "command" }];
    expect(summarize(s)).toBe("Loaded 1 skill, ran 1 command and used 3 tools");
    expect(summarize([{ kind: "read" }])).toBe("Read 1 file");
    expect(summarize([])).toBe("");
  });
});
