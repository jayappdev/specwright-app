import { describe, expect, it } from "vitest";
import { parseExpr, resolvePicture, fillHTML, SAMPLE_FLOOR, SAMPLE_ROOMS } from "./picture.js";

// The browser preview's copy of the picture rules should agree with
// internal/dashboard/picture_test.go on the sample floor plan.
describe("the preview's picture tiles", () => {
  it("reads conditions", () => {
    const row = { temp: 27, limit: 26, status: "down" };
    expect(parseExpr("temp > limit").holds(row)).toBe(true);
    expect(parseExpr("temp > limit + 3").holds(row)).toBe(false);
    expect(parseExpr("status = 'down' and not temp < 20").holds(row)).toBe(true);
    expect(parseExpr("").holds(row)).toBe(true);
    expect(() => parseExpr("temp >")).toThrow();
  });
  it("colours each room by its rules and says which rows have no shape", () => {
    const t = {
      asset: "floor-2.svg",
      layers: [
        {
          id: "l1",
          kind: "fill",
          shape: "{{row.room}}",
          rules: [
            { when: "temp > limit", status: "critical" },
            { when: "", status: "good" },
          ],
        },
      ],
    };
    const p = resolvePicture(
      t,
      [...SAMPLE_ROOMS, { room: "room-999", temp: 1, limit: 2 }],
      ["room"],
      SAMPLE_FLOOR,
    );
    expect(p.shapes.map((s) => s.id + ":" + s.status)).toEqual([
      "room-201:good",
      "room-202:good",
      "room-203:critical",
      "room-204:good",
      "server-room:critical",
    ]);
    expect(p.missing).toEqual(["room-999"]);
    expect(p.statuses).toEqual({ good: 3, critical: 2 });
  });
  it("escapes values in HTML and takes out scripts", () => {
    const out = fillHTML("<ul>{{#each}}<li>{{row.name}}</li>{{/each}}</ul><script>x()</script>", [
      { name: "<b>A</b>" },
      { name: "B" },
    ]);
    expect(out).toBe("<ul><li>&lt;b&gt;A&lt;/b&gt;</li><li>B</li></ul>");
  });
});
