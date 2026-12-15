import { describe, it, expect } from "vitest";
import { humanize, stepOf, summarize, toolBase, answerFiles, savedFiles, shownFiles } from "./activity.js";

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
    expect(stepOf("mcp__agentbridge__save_knowledge", { kb: "Support docs", paths: ["docs"] })).toEqual({
      kind: "edit",
      title: "Saved to the knowledge base “Support docs”",
    });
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
    expect(stepOf("mcp__agentbridge__jsonata", { expression: "$sum(x)", json: "{}" })).toEqual({
      kind: "data",
      title: "Queried the JSON with JSONata",
    });
    expect(stepOf("mcp__agentbridge__jsonata", { path: "data/orders.json" }).title).toBe(
      "Queried orders.json with JSONata",
    );
    expect(
      stepOf("mcp__agentbridge__use_connector", { connector: "sales-db", values: { sql: "x" } }),
    ).toEqual({
      kind: "data",
      title: "Queried sales-db",
    });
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

describe("saved files", async () => {
  const { savedFiles, linkSaved } = await import("./activity.js");
  const calls = [
    {
      call: { tool: "mcp__agentbridge__chart", args: {} },
      res: {
        ok: true,
        output:
          '<svg data-specwright-chart="1"><desc>Saved as out/charts/sales-20261204.svg and out/charts/sales-20261204.png</desc></svg>',
      },
    },
    {
      call: { tool: "mcp__agentbridge__table", args: { path: "out/tables/regions.html" } },
      res: { ok: true, output: "<table/>" },
    },
    { call: { tool: "mcp__agentbridge__read_file", args: { path: "a.md" } }, res: { ok: true, output: "x" } },
  ];
  it("finds what the chart and table tools saved", () => {
    expect(savedFiles(calls)).toEqual([
      "out/charts/sales-20261204.svg",
      "out/charts/sales-20261204.png",
      "out/tables/regions.html",
    ]);
  });
  it("completes a saved file named without its extension", () => {
    expect(linkSaved("See `out/charts/sales-20261204` and out/tables/regions.", savedFiles(calls))).toBe(
      "See `out/charts/sales-20261204.svg` and out/tables/regions.html.",
    );
    expect(linkSaved("Already out/charts/sales-20261204.svg", savedFiles(calls))).toBe(
      "Already out/charts/sales-20261204.svg",
    );
  });
});

describe("toolBase", () => {
  it("shows the tool's name however the agent reached it", () => {
    expect(toolBase("mcp__agentbridge__read_file")).toBe("read_file");
    expect(toolBase("agentbridge-read_file")).toBe("read_file");
    expect(toolBase("specwright_read_file")).toBe("read_file");
    expect(toolBase("specwright_tool")).toBe("extension_managed");
    expect(toolBase("Read")).toBe("Read");
  });
});

describe("charts under an answer", () => {
  it("finds the pictures and pages an answer names", () => {
    const a =
      "Here it is: ![Sales](out/charts/sales.svg)\n[Report](./out/reports/q3.html), also out/charts/x.png. [Site](https://e.com/a.svg)";
    expect(answerFiles(a)).toEqual(["out/charts/sales.svg", "out/reports/q3.html", "out/charts/x.png"]);
  });
  it("counts a chart made through the shell command", () => {
    const calls = [
      {
        call: { tool: "bash", args: { command: `"$CODEGEN_TOOL" tool chart '{"type":"bar"}'` } },
        res: { ok: true, output: "Saved to out/charts/bar.svg" },
      },
      { call: { tool: "bash", args: { command: "ls out" } }, res: { ok: true, output: "out/old.svg" } },
    ];
    expect(savedFiles(calls)).toEqual(["out/charts/bar.svg"]);
    expect(shownFiles("![bar](out/charts/bar.svg)", calls)).toEqual(["out/charts/bar.svg"]);
  });
});
