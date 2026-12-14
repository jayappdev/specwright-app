import { describe, expect, it } from "vitest";
import { fileCommands } from "./CommandPalette.jsx";

const files = ["src/main/App.java", "src/main/Order.java", "README.md", "specs/001/spec.md"];

describe("project files in the command palette", () => {
  it("are offered only once two letters are typed", () => {
    expect(fileCommands(files, "")).toEqual([]);
    expect(fileCommands(files, "o")).toEqual([]);
    expect(fileCommands(files, "or").map((c) => c.id)).toEqual(["file:src/main/Order.java"]);
  });

  it("match every word anywhere in the path, and name the file with its path", () => {
    const [c] = fileCommands(files, "spec 001");
    expect(c.label).toBe("Open file: spec.md");
    expect(c.hint).toBe("Library › Files · specs/001/spec.md");
  });

  it("stop at 20", () => {
    const many = Array.from({ length: 50 }, (_, i) => `src/f${i}.js`);
    expect(fileCommands(many, "src")).toHaveLength(20);
  });
});
