import { describe, expect, it } from "vitest";
import { nowOf, progressOf } from "./RunNow.jsx";

const call = (seq, tool, args) => ({ seq, type: "tool.call", tool, args, dt: seq * 1000 });
const result = (seq) => ({ seq, type: "tool.result", ok: true, dt: seq * 1000 });

describe("the Now tab", () => {
  it("says what a running step is doing, with Copilot's intent", () => {
    const evs = [
      { seq: 1, type: "run.start", dt: 0 },
      call(2, "report_intent", { intent: "Exploring codebase" }),
      result(3),
      call(4, "view", { path: "src/main/java/OrderService.java" }),
    ];
    const n = nowOf(evs, true);
    expect(n.headline).toMatch(/^Exploring codebase: reading OrderService\.java\. Running for /);
    expect(n.progress).toBe("So far: 1 file read.");
    expect(nowOf([...evs, result(5)], true).headline).toMatch(
      /^Exploring codebase: thinking, after reading OrderService\.java\./,
    );
  });

  it("counts reads, searches, commands and files", () => {
    const evs = [
      call(1, "Read", { file_path: "a.go" }),
      call(2, "Read", { file_path: "b.go" }),
      call(3, "Grep", { pattern: "javax" }),
      call(4, "Bash", { command: "mvn test" }),
      { seq: 5, type: "fs.write", path: "changes/001/inventory.md" },
      { seq: 6, type: "fs.edit", path: "pom.xml" },
      { seq: 7, type: "fs.edit", path: ".codegen/state.json" },
    ];
    expect(progressOf(evs)).toEqual([
      "2 files read",
      "1 search",
      "1 command run",
      "1 file created",
      "1 file changed",
    ]);
  });

  it("gives its latest note and an instruction it has not answered yet", () => {
    const evs = [
      { seq: 1, type: "model.text", text: "The inventory is ready to record. More detail follows here." },
      { seq: 2, type: "run.steer", instructions: ["Focus on payments"] },
    ];
    const n = nowOf(evs, true);
    expect(n.note).toBe("The inventory is ready to record.");
    expect(n.steer).toBe("Focus on payments");
    expect(nowOf([...evs, { seq: 3, type: "model.text", text: "On payments now." }], true).steer).toBe("");
  });

  it("says when it waits for approval, stopped as a loop, or ended", () => {
    expect(nowOf([{ seq: 1, type: "gate.wait", gate: "approval" }], false).headline).toBe(
      "Finished: waiting for your approval.",
    );
    expect(nowOf([{ seq: 1, type: "gate.wait", gate: "loop" }], false).headline).toMatch(/stuck in a loop/);
    expect(
      nowOf([{ seq: 1, type: "run.end", state: "failed", reason: "rejected", dt: 5000 }], false).headline,
    ).toBe("Ended failed: rejected.");
  });
});
