# Spatial canvas style

The new look for Flow Studio. You turn it on in Settings › Appearance › Style › Spatial canvas. The other styles do not change.

The full plan, with every screen's wireframe, is the "Flow Studio: Spatial Canvas migration plan" doc. This page records what is in the code and why.

## What it changes

- **Canvas.** A dotted background behind everything. The rail, the top bar and the cards float on it as panels with soft shadows.
- **Rail.** A floating panel on the left. With labels hidden it shows each icon with a short label underneath.
- **Top bar.** A floating bar at the top of every screen. It holds the section's tabs as pills, a "Search or do" box (⌘K or Ctrl+K) and the open folder. Screens without tabs show their name there instead. The Flow designer keeps its own toolbar.
- **Type.** Manrope for the interface and JetBrains Mono for code. Headings are heavier.
- **Shapes.** 12 px cards, 14 px panels and windows, 8 px buttons and inputs, round chips and badges.
- **Motion.** Windows scale in, scrims fade and notices rise from the bottom centre. With reduced motion turned on in your system, all of it is switched off.

## Colours

The style's warm palette (stone greys and one orange accent) replaces the colours of three themes only: GitHub Light Default, GitHub Dark Default and GitHub Dark Dimmed. `frontend/src/lib/spatial.js` holds the palette and the list.

Every other theme keeps its own colours and gets only the shapes, type and motion. The high-contrast, colour-blind, Copilot and Android themes were chosen for their colours, so the style must not override them.

Code, diff and terminal colours always come from the theme.

Buttons in light mode use #C2410C, not the brighter #EA580C, because white text on #EA580C is only about 3.6:1. `views/Appearance.spatial.test.js` checks that the main text, button and status colour pairs reach WCAG AA.

## Where the code is

- `frontend/src/styles/look/spatial.css`: every rule is scoped to `:root[data-skin="spatial"]` and sits in the `look` cascade layer, which wins over the shell.
- `frontend/src/lib/spatial.js`: the palette and `styleColors`, which `applyAppearance` in `theme.js` uses.
- `frontend/src/App.jsx`: `TopBar` and `TopTools`, shown only with this style.
