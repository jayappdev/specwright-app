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

## Designer and live run (plan 6.4 and 6.8)

- **Designer.** The steps palette starts open, one compact row per step with its icon and name (what it does is the row's tooltip). It starts folded in a window under 1,100 px wide, and once you fold or open it your choice holds. Step cards have no coloured edge, the outgoing port is a dot in the accent and links are quiet grey. "Saved" is a green chip. The inspector's Copy and Delete are quiet until you point at them. `styles/look/spatial-flows.css`.
- **Live run.** `views/flowrun/RunGraph.jsx` draws the run's steps on the canvas, in columns by how far along the flow they are, wrapping onto bands that run back the other way so a long flow fits the width. A finished step gets a green tick that pops in while you watch, the running one a turning ring and the accent border, a step waiting for you a pause badge, a failed one a red cross, and steps still to come are faded. Links turn green once the step before them is done. Beside the graph (under it when there is no room) a card shows the steps done, time, AI calls, tokens and cost. A step waiting for your review shows above the graph. Details is one panel with tabs (Activity, Outputs, Debug) under the run's timeline, one bar per step. Click a step's card to go to it in Details. `styles/look/spatial-run.css`.
- Other styles keep the run page and the designer as they were.

## Windows, Home, Runs setup, Dashboards, inspector tabs and Spec run

- **Windows that ask you (plan 5.8).** Every dialog (`Modal` in `ui.jsx`, `Window` in `ui/parts.jsx`) dims the screen and scales in. Both take `size` ("s", "m" or "l": 440, 520 or 720 px in this style; without it a box keeps its own width). The question, approval and secret windows have an icon tile, the target in a sunken box and a quiet Deny. `styles/look/spatial-windows.css`.
- **Home (plan 5.2).** The header and each group are panels; items are bordered rows with an icon tile, and "Needs you" rows sit on the warning tint. `styles/look/spatial-home.css`.
- **Runs › setup (plan 6.7).** The form is one panel with flat sections, and Run flow sits in a footer that stays in view. `styles/look/spatial-run.css`.
- **Dashboards (plan 6.11).** The header, the page tabs and the filters form one strip over the tiles. `styles/look/spatial-board.css`.
- **Inspector (plans 6.5 and 6.6).** A step's sections sit under Settings, Data and Advanced; the flow's under About, AI, Limits and Interface (`InspTabs` in `views/flows/Inspector.jsx`). The tab you pick is remembered; every section stays mounted under a hidden tab, so nothing typed is lost. Other styles keep the folding sections.
- **Spec › Run (plan 5.7).** The run panel is a drawer along the foot of the step: a bar with the run's state that stays in view as you scroll, raised to show the panel (`RunDrawer` in `views/Workflow.jsx`). It starts raised once the step runs or has run, and remembers a raise or a lower.
- **Library › Files (plan 7.7).** The open file is a panel beside the tree.
- **The rail.** In this style the rail starts narrow, an icon with a short label under each, as in the wireframes; "Show labels" widens it, and your choice holds.

## The rest of the screens

- **Spec › Run.** What waits on you (the gate, open questions) sits in a column beside the step's cards (`Split` in `views/Workflow.jsx`); the column hides when nothing waits and stacks above the cards in a narrow pane. The step list is a panel; opened in full, each step shows its state under its title.
- **Kind of work.** In this style "What are you working on?" opens by itself on Run only, so Setup, Input and what the work made keep their screen; the chip opens it anywhere, and in a narrow window it shows the kind alone.
- **Spec › Requirements.** The header is a strip; the requirements are rows of one panel with their actions quiet until you point at a row; the documents panel sits beside it.
- **Runs › review.** The step waiting for you is a column beside the graph, the run's numbers under it; its tabs are one row of pills.
- **Chats and Ask AI.** The list, the conversation and Context are three floating panels (`styles/look/spatial-chat.css`).
- **Library › Skills.** Skills are cards in a grid; an open one takes the whole row.
- **Activity › History.** The open run is a panel beside the list.
- **The rail.** The narrow rail shows "Spec" for Spec workflow and "Labels" for the button that widens it, so no word is cut off.

## Requirements table, Setup stepper and run tabs

- **Spec › Requirements as a table.** The requirements and success criteria are short rows: id, the text (two lines at most), kind and how many problems. Click a row (or its id, with the keyboard) and the whole item opens in the side panel over the documents, with its problems, Capitalise and Mark obsolete, so nothing the list did is lost. When the panels stack (900 px and under), the item opens under its row. `ReqTable` in `views/Requirements.jsx`. Traceability and Record are unchanged.
- **Spec › Setup as a stepper.** The sections are one numbered row over the content (wireframe `spec-setup`): the steps before the one shown are ticked off in green, the one shown is in the accent. Under 1,500 px only the shown step has its name (the others have it as a tooltip, and screen readers read every name). "Show all sections" sits at the row's end, and the Back and Next buttons are a panel under the section.
- **Spec › Run.** Raised, the run drawer sits in place under the cards instead of over them, and comes into view; lowered, its bar still follows you. In the side column the gate's buttons wrap, the main one across the column.
- **Activity › History.** The open run's tabs (Now, Activity, Files changed, Debug) are a row of pills, as in Runs › review. They show for a run with recorded events.
