import { describe, it, expect } from "vitest";
import { filterText } from "./filterText.js";

describe("filterText", () => {
  const filters = [
    { id: "team", label: "Team" },
    { id: "region", label: "Region" },
  ];

  it("writes plain lines named by the filters' labels", () => {
    expect(filterText({ team: { one: "Ops" }, region: { many: ["EU", "US"] } }, filters)).toBe(
      "Team: Ops\nRegion: EU, US",
    );
  });

  it("leaves out empty values and keeps what plain text cannot hold as JSON", () => {
    expect(filterText({ team: { one: "" }, region: { many: [] } }, filters)).toBe("");
    expect(filterText({ team: { one: "Smith, Jo" } }, filters)).toBe('Team: "Smith, Jo"');
    expect(filterText({ created: { days: 7 } }, filters)).toBe('created: {"days":7}');
    expect(filterText({ region: { many: ["a,b", "c"] } }, filters)).toBe('Region: ["a,b","c"]');
  });
});
