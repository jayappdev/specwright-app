import { describe, it, expect } from "vitest";
import { outsideLink } from "./lib/links.js";

describe("outsideLink", () => {
  const here = "http://wails.localhost/#/flows";
  it("catches links to other sites", () => {
    expect(outsideLink("https://confluence.example.com/x", here)).toBe("https://confluence.example.com/x");
    expect(outsideLink("mailto:a@example.com", here)).toBe("mailto:a@example.com");
  });
  it("leaves the app's own addresses alone", () => {
    expect(outsideLink("#/settings", here)).toBe("");
    expect(outsideLink("/assets/x.png", here)).toBe("");
    expect(outsideLink("javascript:void(0)", here)).toBe("");
    expect(outsideLink("blob:http://wails.localhost/123", here)).toBe("");
  });
});
