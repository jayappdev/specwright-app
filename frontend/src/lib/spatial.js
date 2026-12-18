// The Spatial canvas style's colours (see docs/design/spatial-canvas.md).
//
// A style normally changes shape and type only, and the theme gives every
// colour. The Spatial canvas look was designed around one warm palette (stone
// greys and one orange accent), so with that style on, the plain GitHub
// themes take that palette instead. Themes made for a need (high contrast,
// colour-blind) and the Copilot and Android families keep their own colours:
// they get the style's shapes, type and motion only.

/** @typedef {Record<string, string>} ColorVars */

// Themes whose colours the Spatial canvas palette replaces.
export const SPATIAL_RECOLORED = ["light-default", "dark-default", "dark-dimmed"];

/** @type {{ light: ColorVars, dark: ColorVars }} */
export const SPATIAL_PALETTE = {
  light: {
    "--bg": "#F2F2EF",
    "--fg": "#1C1917",
    "--muted": "#57534E",
    "--faint": "#A8A29E",
    "--surface": "#FFFFFF",
    "--sidebar-bg": "#FFFFFF",
    "--sidebar-fg": "#1C1917",
    "--activity-bg": "#FFFFFF",
    "--activity-fg": "#1C1917",
    "--activity-dim": "#57534E",
    "--activity-accent": "#EA580C",
    "--border": "#E7E5E4",
    "--input-bg": "#FFFFFF",
    "--input-border": "#D6D3CD",
    // Buttons use the deeper orange: white text on #EA580C is under 4.5:1.
    "--btn-bg": "#C2410C",
    "--btn-fg": "#FFFFFF",
    "--btn-hover": "#9A3412",
    "--btn2-bg": "#FFFFFF",
    "--btn2-fg": "#1C1917",
    "--focus": "#EA580C",
    "--link": "#C2410C",
    "--hover": "#F5F5F4",
    "--select-bg": "#FFF7ED",
    "--select-fg": "#1C1917",
    "--status-bg": "#FFFFFF",
    "--status-fg": "#57534E",
    "--status-border": "#E7E5E4",
    "--title-bg": "#FFFFFF",
    "--badge-bg": "#F5F5F4",
    "--badge-fg": "#57534E",
    "--error": "#B91C1C",
    "--warn": "#A16207",
    "--info": "#1D4ED8",
    "--ok": "#15803D",
    "--code-bg": "#F5F5F4",
  },
  dark: {
    "--bg": "#131110",
    "--fg": "#F5F5F4",
    "--muted": "#B5AFA8",
    "--faint": "#78716C",
    "--surface": "#1E1B18",
    "--sidebar-bg": "#1E1B18",
    "--sidebar-fg": "#F5F5F4",
    "--activity-bg": "#1E1B18",
    "--activity-fg": "#F5F5F4",
    "--activity-dim": "#B5AFA8",
    "--activity-accent": "#FB923C",
    "--border": "#35302B",
    "--input-bg": "#272320",
    "--input-border": "#48423B",
    "--btn-bg": "#FB923C",
    "--btn-fg": "#1C1917",
    "--btn-hover": "#FDBA74",
    "--btn2-bg": "#272320",
    "--btn2-fg": "#F5F5F4",
    "--focus": "#FB923C",
    "--link": "#FDBA74",
    "--hover": "#272320",
    "--select-bg": "#3B2516",
    "--select-fg": "#F5F5F4",
    "--status-bg": "#1E1B18",
    "--status-fg": "#B5AFA8",
    "--status-border": "#35302B",
    "--title-bg": "#1E1B18",
    "--badge-bg": "#272320",
    "--badge-fg": "#B5AFA8",
    "--error": "#F87171",
    "--warn": "#FACC15",
    "--info": "#93C5FD",
    "--ok": "#4ADE80",
    "--code-bg": "#272320",
  },
};

/**
 * The colour variables to set for a theme under a style: the theme's own,
 * with the Spatial canvas palette laid over them where it applies. Code,
 * diff and terminal colours always stay the theme's.
 * @param {{ id: string, type: string, ui: ColorVars }} theme
 * @param {string} skin
 * @returns {ColorVars}
 */
export function styleColors(theme, skin) {
  if (skin !== "spatial" || !SPATIAL_RECOLORED.includes(theme.id)) return theme.ui;
  return { ...theme.ui, ...SPATIAL_PALETTE[theme.type === "dark" ? "dark" : "light"] };
}
