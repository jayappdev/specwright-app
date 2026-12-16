import { describe, it, expect } from "vitest";
import { routeOf, intentOf, answerOf, endOf, sourceDirs, CLARIFY_RULE } from "./intro.js";

describe("routeOf", () => {
  it("answers questions at once", () => {
    expect(routeOf("What is a Chatflow?")).toBe("answer");
    expect(routeOf("explain the difference between merge and gather")).toBe("answer");
  });
  it("builds work that repeats or runs on its own", () => {
    expect(routeOf("Every morning, list the blocking issues")).toBe("build");
    expect(routeOf("Notify me when a new ticket is assigned to me")).toBe("build");
    expect(routeOf("How do I get a weekly sales report?")).toBe("build");
  });
  it("asks when unsure, and is empty for nothing", () => {
    expect(routeOf("Rename the screenshots in Downloads by date")).toBe("ask");
    expect(routeOf("  ")).toBe("");
  });
});

describe("checkStart", async () => {
  const { checkStart } = await import("./intro.js");
  it("says what a start still needs", () => {
    expect(checkStart("")).toBe("choose what starts it");
    expect(checkStart("manual")).toBe("");
    expect(checkStart("schedule", { schedule: { mode: "daily", time: "09:00" } })).toBe("");
    expect(checkStart("schedule", { schedule: { mode: "weekly", time: "09:00" } })).toContain("days");
    expect(checkStart("files", { files: { paths: [] } })).toContain("which files");
    expect(checkStart("flow", { after: { flow: "" } })).toContain("choose the flow");
  });
  it("is sent with the intent only when it starts by itself", () => {
    const t = { schedule: { mode: "daily", time: "09:00" } };
    expect(intentOf({ start: "manual", trigger: t })).toEqual({
      often: "many",
      noAI: false,
      chat: false,
      start: "manual",
    });
    expect(intentOf({ start: "schedule", trigger: t }).trigger).toEqual({ ...t, kind: "schedule" });
    expect(intentOf({ start: "hourly" }).start).toBeUndefined();
  });
});

describe("intentOf", () => {
  it("maps the answers, many times by default", () => {
    expect(intentOf({})).toEqual({ often: "many", noAI: false, chat: false });
    // the results question: a chat, a dashboard, or both
    expect(intentOf({ chat: "dashboard" })).toEqual({
      often: "many",
      noAI: false,
      chat: false,
      dashboard: true,
    });
    expect(intentOf({ chat: "both" })).toEqual({ often: "many", noAI: false, chat: true, dashboard: true });
    expect(intentOf({ often: "once", noAI: true, chat: true })).toEqual({
      often: "once",
      noAI: true,
      chat: true,
    });
  });
});

describe("answers", () => {
  it("joins the model's text and reads the end", () => {
    const evs = [{ type: "model.text", text: "a" }, { type: "tool.call" }, { type: "model.text", text: "b" }];
    expect(answerOf(evs)).toBe("a\n\nb");
    expect(endOf(evs)).toBe("");
    expect(endOf([...evs, { type: "run.end", state: "done" }])).toBe("done");
  });
});

describe("sourcesBlock", async () => {
  const { sourcesBlock } = await import("./intro.js");
  it("is empty without sources", () => expect(sourcesBlock([])).toBe(""));
  it("keeps the AI off the web when web access is off", () => {
    expect(sourcesBlock([], { web: false })).toContain("Do not fetch web pages or search the web.");
    expect(sourcesBlock([{ kind: "url", value: "https://x.test" }], { web: false })).toContain(
      "except the web pages above",
    );
    expect(sourcesBlock([])).toBe("");
  });
  it("tells the AI a skill's folder, its other files and how to run its scripts", () => {
    const dir = ".codegen/skills/project/pdf-tools";
    const b = sourcesBlock([
      {
        kind: "skill",
        value: dir + "/SKILL.md",
        dir,
        files: ["reference.md", "scripts/extract.py", "tools/fill.sh"],
      },
    ]);
    expect(b).toContain(`Its folder is ${dir}/`);
    expect(b).toContain("Other files: reference.md (");
    expect(b).toContain("Scripts: scripts/extract.py, tools/fill.sh.");
    expect(b).toContain(
      `run_command (or your shell tool) from the workspace root, e.g. ${dir}/scripts/extract.py`,
    );
    // a skill that is only SKILL.md, or one connected before folders were known
    expect(sourcesBlock([{ kind: "skill", value: "a/SKILL.md" }])).toMatch(/and follow it\)\.$/);
  });
  it("names the Flow Studio guide when it is on", () => {
    expect(sourcesBlock([], { guide: true })).toContain(
      "Flow Studio guide: this app's own documentation (app_guide)",
    );
  });
  it("tells the AI a connector's per-call values, and that its configuration is fixed", () => {
    const b = sourcesBlock([
      { kind: "connector", value: "sales-db", label: "Sales DB", desc: "orders", dynamic: ["sql"] },
    ]);
    expect(b).toContain('use_connector with connector "sales-db" and values for only sql');
    expect(b).toContain("configuration and credentials are set and cannot change");
  });
  it("tells the AI a connector that is not ready, so it says so instead of running it", () => {
    const b = sourcesBlock([
      {
        kind: "connector",
        value: "sales-db",
        label: "Sales DB",
        notReady: "its tool pg-query is not approved",
      },
    ]);
    expect(b).toContain("NOT READY NOW (its tool pg-query is not approved): do not run it");
  });
  it("names each source and the tool that reads it", () => {
    const b = sourcesBlock([
      { kind: "data", value: "data/shop.db" },
      { kind: "folder", value: "docs" },
      { kind: "tool", value: "jira-search" },
    ]);
    expect(b).toContain("Database: data/shop.db (query_data");
    expect(b).toContain("Folder: docs/");
    expect(b).toContain("Project tool: jira-search");
    expect(sourcesBlock([{ kind: "tool", value: "jira-search", args: { project: "ABC" } }])).toContain(
      'with these arguments unless the question needs others: {"project":"ABC"}',
    );
    const k = sourcesBlock([
      { kind: "kb", value: "support-docs", label: "Support docs" },
      { kind: "skill", value: ".codegen/skills/project/tone/SKILL.md" },
    ]);
    expect(k).toContain('Knowledge base: Support docs (search_knowledge with kb "support-docs"');
    expect(k).toContain("Skill: .codegen/skills/project/tone/SKILL.md (read it with read_file");
    expect(k).toContain("synonyms too");
    expect(k).not.toContain("kbs");
    const two = sourcesBlock([
      { kind: "kb", value: "support-docs", label: "Support docs" },
      { kind: "kb", value: "orders", label: "Orders" },
    ]);
    expect(two).toContain('search_knowledge with kbs ["support-docs","orders"]');
    expect(b).toContain("Use them quietly");
  });
});

describe("CLARIFY_RULE", () => {
  it("has the AI ask multiple-choice questions with ask_user when unclear", () => {
    expect(CLARIFY_RULE).toContain("ask_user");
    expect(CLARIFY_RULE).toMatch(/knowledge base/);
    expect(CLARIFY_RULE).toMatch(/answer\s+directly/);
  });
});

describe("sourceDirs", () => {
  it("lists the folders the sources are read from, once each", () => {
    expect(
      sourceDirs([
        { kind: "folder", value: "/srv/docs" },
        { kind: "file", value: "/srv/docs/a.md" },
        { kind: "file", value: "C:\\Users\\ana\\notes.txt" },
        { kind: "skill", value: "/lib/skills/pdf/SKILL.md", dir: "/lib/skills/pdf" },
        { kind: "skill", value: "/lib/skills/csv/SKILL.md" },
        { kind: "kb", value: "handbook" },
        { kind: "url", value: "https://example.com/a" },
      ]),
    ).toEqual(["/srv/docs", "C:\\Users\\ana", "/lib/skills/pdf", "/lib/skills/csv"]);
  });
});

describe("askOf", async () => {
  const { askOf, sourcesBlock, CLARIFY_RULE } = await import("./intro.js");
  it("keeps the question, without what the app adds", () => {
    const q = "How do I deploy?\nOn staging.";
    expect(askOf(q + sourcesBlock([], { guide: true }))).toBe(q);
    expect(askOf(q + sourcesBlock([], { web: false }))).toBe(q);
    expect(askOf(q + CLARIFY_RULE)).toBe(q);
    expect(askOf("a\n\n---\nmy own rule")).toBe("a\n\n---\nmy own rule");
  });
});

describe("signedInBlock", async () => {
  const { signedInBlock, askOf } = await import("./intro.js");
  it("is empty without signed-in sites", () => expect(signedInBlock([])).toBe(""));
  it("names the sites and browse_page, and is not part of the question", () => {
    const b = signedInBlock(["confluence.example.com"]);
    expect(b).toContain("confluence.example.com");
    expect(b).toContain("browse_page");
    expect(b).toContain("specwright_tool");
    expect(askOf("Summarize the page" + b)).toBe("Summarize the page");
  });
});

describe("knowledgeBrief", async () => {
  const { knowledgeBrief, sourcesBlock } = await import("./intro.js");
  it("asks the app to search the connected knowledge bases with the question", async () => {
    const calls = [];
    const be = { KnowledgeBrief: async (ids, q) => (calls.push([ids, q]), "\n\nBRIEF") };
    const out = await knowledgeBrief(
      be,
      [
        { kind: "file", value: "a.md" },
        { kind: "kb", value: "docs" },
      ],
      "refunds?",
    );
    expect(out).toBe("\n\nBRIEF");
    expect(calls).toEqual([[["docs"], "refunds?"]]);
  });
  it("sends nothing without knowledge bases, and never fails the question", async () => {
    const be = {
      KnowledgeBrief: async () => {
        throw new Error("down");
      },
    };
    expect(await knowledgeBrief(be, [{ kind: "file", value: "a.md" }], "q")).toBe("");
    expect(await knowledgeBrief(be, [{ kind: "kb", value: "docs" }], "q")).toBe("");
  });
  it("puts the knowledge base before links and the web", () => {
    expect(sourcesBlock([{ kind: "kb", value: "docs" }])).toContain(
      "before links, web pages or other sources",
    );
  });
});
