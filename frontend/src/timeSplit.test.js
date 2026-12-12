import { describe, expect, it } from "vitest";
import { kindOf, timeSplit } from "./timeSplit.js";

describe("where a step's time went", () => {
  it("tells builds, tests and other commands apart", () => {
    expect(kindOf("Bash", { command: "mvn -B -q -DskipTests package" })).toBe("build");
    expect(kindOf("Bash", { command: "./mvnw -B test -pl orders" })).toBe("test");
    expect(kindOf("run_command", { command: "go test -count=1 ./..." })).toBe("test");
    expect(kindOf("shell", { command: "npm ci" })).toBe("build");
    expect(kindOf("Bash", { command: "git status" })).toBe("cmd");
    expect(kindOf("Read", { file_path: "pom.xml" })).toBe("tools");
  });

  it("splits the work between the AI and its commands, and the wait for a person", () => {
    const evs = [
      { seq: 1, dt: 0, type: "run.start" },
      { seq: 2, dt: 1000, type: "tool.call", tool: "Read", id: "a", args: { file_path: "x" } },
      { seq: 3, dt: 1500, type: "tool.result", tool: "Read", id: "a" },
      { seq: 4, dt: 2000, type: "tool.call", tool: "Bash", id: "b", args: { command: "mvn -B -q package" } },
      { seq: 5, dt: 32000, type: "tool.result", tool: "Bash", id: "b", duration_ms: 30000 },
      { seq: 6, dt: 33000, type: "tool.call", tool: "Bash", id: "c", args: { command: "mvn -B test" } },
      { seq: 7, dt: 93000, type: "tool.result", tool: "Bash", id: "c", duration_ms: 60000 },
      { seq: 8, dt: 100000, type: "gate.wait" },
      { seq: 9, dt: 160000, type: "run.end" },
    ];
    const s = timeSplit(evs);
    expect(s.total).toBe(160000);
    expect(Object.fromEntries(s.parts.map((p) => [p.key, p.ms]))).toEqual({
      ai: 9500,
      build: 30000,
      test: 60000,
      tools: 500,
      wait: 60000,
    });
  });

  it("counts commands the app ran itself, and never more than the work's time", () => {
    const evs = [
      { seq: 1, dt: 0, type: "run.start" },
      {
        seq: 2,
        dt: 0,
        type: "tool.call",
        tool: "run_command",
        id: "x",
        by: "app",
        args: { command: "mvn test" },
      },
      { seq: 3, dt: 0, type: "tool.call", tool: "Bash", id: "y", args: { command: "mvn test" } },
      { seq: 4, dt: 10000, type: "tool.result", tool: "run_command", id: "x", duration_ms: 10000 },
      { seq: 5, dt: 10000, type: "tool.result", tool: "Bash", id: "y", duration_ms: 10000 },
    ];
    const s = timeSplit(evs);
    expect(s.parts).toEqual([{ key: "test", label: "Tests", ms: 10000 }]);
    expect(s.byApp).toBe(5000);
    expect(timeSplit([])).toEqual({ total: 0, parts: [], byApp: 0 });
  });
});
