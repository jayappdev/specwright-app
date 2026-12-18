import { describe, expect, it } from "vitest";
import { appearanceOf } from "../store.js";

describe("appearanceOf", () => {
  it("starts on Spatial canvas", () => {
    expect(appearanceOf(undefined).skin).toBe("spatial");
  });
  it("moves a saved style you never picked to Spatial canvas", () => {
    expect(appearanceOf({ theme: "dark-default", skin: "workbench" })).toMatchObject({
      theme: "dark-default",
      skin: "spatial",
    });
  });
  it("keeps a style you picked", () => {
    expect(appearanceOf({ skin: "workbench", skinChosen: true }).skin).toBe("workbench");
  });
});
