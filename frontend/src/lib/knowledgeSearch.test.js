import { describe, expect, it } from "vitest";
import { matchesQuery, kbTexts, connectorTexts, skillTexts } from "./knowledgeSearch.js";

describe("matchesQuery", () => {
  it("matches everything with no query", () => expect(matchesQuery("  ", ["x"])).toBe(true));
  it("ignores case", () => expect(matchesQuery("WIKI", ["Team wiki"])).toBe(true));
  it("needs every word, in any text", () => {
    expect(matchesQuery("wiki docs", ["Team wiki", ["docs/"]])).toBe(true);
    expect(matchesQuery("wiki sql", ["Team wiki", ["docs/"]])).toBe(false);
  });
});

describe("item texts", () => {
  it("searches a knowledge base's sources", () =>
    expect(
      matchesQuery(
        "confluence",
        kbTexts({ name: "A", sources: [{ kind: "url", value: "https://x/confluence" }] }),
      ),
    ).toBe(true));
  it("searches a connector's tool and parameters", () => {
    const c = { name: "Sales", tool: "postgres", fixed: { dsn: "x" }, dynamic: ["sql"] };
    expect(matchesQuery("postgres sql", connectorTexts(c))).toBe(true);
    expect(matchesQuery("dsn", connectorTexts(c))).toBe(true);
    expect(matchesQuery("x", connectorTexts(c))).toBe(false); // credentials are not searched
  });
  it("searches a skill's scope", () =>
    expect(matchesQuery("organisation", skillTexts({ name: "s", scope: "global" }))).toBe(true));
});
