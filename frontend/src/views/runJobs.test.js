import { describe, it, expect } from "vitest";
import { foldJobs } from "./runJobs.js";

describe("foldJobs", () => {
  const run = (id, more = {}) => ({
    id,
    state: "done",
    started: id,
    usage: { input_tokens: 10, output_tokens: 5 },
    ...more,
  });
  it("folds a job's runs into one entry where its newest run was", () => {
    const runs = [
      run("9", { job: "Condense Docs", parents: ["5"], state: "running", ask: "Condense b.md" }),
      run("8"),
      run("7", { job: "Condense Docs", parents: ["5"], state: "failed" }),
      run("6", { job: "Condense Docs", parents: ["1"] }), // an earlier Condense: its own entry
      run("5", { job: "Condense Docs", ask: "Condense a.md" }),
      run("1", { job: "Condense Docs" }),
    ];
    const out = foldJobs(runs);
    expect(out.map((x) => x.id)).toEqual(["job:Condense Docs\u00005", "8", "job:Condense Docs\u00001"]);
    const j = out[0];
    expect(j.runs.map((r) => r.id)).toEqual(["9", "7", "5"]);
    expect(j.title).toBe("Condense Docs");
    expect(j.state).toBe("running"); // live while any request is
    expect(j.usage.input_tokens).toBe(30);
    expect(j.ask).toContain("a.md");
    expect(out[2].runs.length).toBe(2);
  });
  it("a finished job with a failed request shows failed", () => {
    const out = foldJobs([run("2", { job: "J", parents: ["1"], state: "failed" }), run("1", { job: "J" })]);
    expect(out[0].state).toBe("failed");
  });
  it("folds a Condense recorded before runs named their job, by its title", () => {
    const t = "Condense the knowledge base Docs";
    const out = foldJobs([run("2", { title: t, parents: ["1"] }), run("1", { title: t })]);
    expect(out.length).toBe(1);
    expect(out[0].title).toBe("Condense Docs");
  });
  it("leaves other runs as they are", () => {
    const rs = [run("2"), run("1")];
    expect(foldJobs(rs)).toEqual(rs);
  });
});
