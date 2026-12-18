import { describe, expect, it } from "vitest";
import { SPATIAL_PALETTE, SPATIAL_RECOLORED, styleColors } from "../lib/spatial.js";
import { THEMES } from "../themes.generated.js";

// WCAG relative luminance and contrast ratio of two #rrggbb colours.
const lum = (hex) => {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
  const [r, g, b] = c.map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const ratio = (a, b) => {
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
};

describe("styleColors", () => {
  const light = THEMES.find((t) => t.id === "light-default");
  const contrast = THEMES.find((t) => t.id === "light-high-contrast");

  it("keeps every theme's own colours under other styles", () => {
    for (const t of THEMES) expect(styleColors(t, "workbench")).toBe(t.ui);
  });

  it("lays the warm palette over the plain themes only", () => {
    const c = styleColors(light, "spatial");
    expect(c["--bg"]).toBe(SPATIAL_PALETTE.light["--bg"]);
    expect(c["--syn-keyword"]).toBe(light.ui["--syn-keyword"]);
    expect(styleColors(contrast, "spatial")).toBe(contrast.ui);
    for (const id of SPATIAL_RECOLORED) expect(THEMES.some((t) => t.id === id)).toBe(true);
  });

  it("covers every colour it changes in both modes", () => {
    expect(Object.keys(SPATIAL_PALETTE.dark).sort()).toEqual(Object.keys(SPATIAL_PALETTE.light).sort());
    for (const k of Object.keys(SPATIAL_PALETTE.light)) expect(light.ui).toHaveProperty(k);
  });

  it("keeps text readable (4.5:1) on every surface", () => {
    for (const [mode, p] of Object.entries(SPATIAL_PALETTE)) {
      const pairs = [
        ["--fg", "--bg"],
        ["--fg", "--surface"],
        ["--muted", "--surface"],
        ["--muted", "--bg"],
        ["--btn-fg", "--btn-bg"],
        ["--link", "--surface"],
        ["--select-fg", "--select-bg"],
        ["--error", "--surface"],
        ["--ok", "--surface"],
        ["--info", "--surface"],
      ];
      for (const [f, b] of pairs)
        expect(ratio(p[f], p[b]), `${mode} ${f} on ${b}`).toBeGreaterThanOrEqual(4.5);
      // the waiting colour is drawn as a dot and a word, and is checked at 3:1 like large text
      expect(ratio(p["--warn"], p["--surface"]), `${mode} warn`).toBeGreaterThanOrEqual(3);
    }
  });
});
