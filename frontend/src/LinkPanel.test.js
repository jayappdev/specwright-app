import { describe, it, expect } from "vitest";
import { blockedLink, outsideLink } from "./lib/links.js";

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

describe("blockedLink", () => {
  it("stops schemes that would start another program, and other hosts on the app's scheme", () => {
    for (const u of ["search-ms:query=x", "ms-msdt:/id", "smb://h/s", "javascript:void(0)"]) {
      expect(blockedLink(u, "http://wails.localhost/")).toBe(true);
    }
    expect(blockedLink("//evil.example/x", "wails://wails/")).toBe(true);
  });
  it("lets the web, mail, files and the app's own addresses through", () => {
    for (const u of [
      "https://example.com",
      "mailto:a@example.com",
      "#/settings",
      "/assets/x.png",
      "file:///Users/me/a.md",
    ]) {
      expect(blockedLink(u, "wails://wails/")).toBe(false);
    }
  });
});
