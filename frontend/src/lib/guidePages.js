// The Workflow Studio guide for Help: the pages in internal/builtin/guide/*.md,
// the same ones the AI's app_guide tool reads, so there is one text to keep.
// Each page is its own chunk, loaded when Help first shows it (build.mjs
// loads .md files as text).

// [name, title, load]: in reading order
/** @type {[string, string, () => Promise<{default: string}>][]} */
export const PAGES = [
  ["overview", "Workflow Studio at a glance", () => import("../../../internal/builtin/guide/overview.md")],
  [
    "spec-and-runs",
    "Spec workflow, Ask AI, runs and history",
    () => import("../../../internal/builtin/guide/spec-and-runs.md"),
  ],
  [
    "start-page",
    "What's on your mind? (Flows › Start)",
    () => import("../../../internal/builtin/guide/start-page.md"),
  ],
  ["flows", "Flows", () => import("../../../internal/builtin/guide/flows.md")],
  ["steps", "Flow steps, in short", () => import("../../../internal/builtin/guide/steps.md")],
  ["chatflows", "Chatflows", () => import("../../../internal/builtin/guide/chatflows.md")],
  ["tools", "Tools", () => import("../../../internal/builtin/guide/tools.md")],
  ["connectors", "Connectors and sources", () => import("../../../internal/builtin/guide/connectors.md")],
  ["knowledge", "Knowledge bases and skills", () => import("../../../internal/builtin/guide/knowledge.md")],
  [
    "memory-preferences",
    "Memory and preferences",
    () => import("../../../internal/builtin/guide/memory-preferences.md"),
  ],
  ["glossary", "Glossary", () => import("../../../internal/builtin/guide/glossary.md")],
];

// what Help opens on, per screen: a page and, optionally, its "## " section.
// Flows › Designer is not here: it opens the step guide at the selected step.
export const HELP_FOR = {
  home: ["overview", "Where to start"],
  wizard: ["spec-and-runs", "Spec workflow"],
  inputs: ["spec-and-runs", "Spec workflow"],
  workflow: ["spec-and-runs", "Spec workflow"],
  requirements: ["spec-and-runs", "Requirements in EARS"],
  report: ["spec-and-runs", "Traceability"],
  codemap: ["spec-and-runs", "Spec workflow"],
  flowstart: ["start-page"],
  flowrun: ["flows", "Running a flow"],
  chats: ["chatflows"],
  playground: ["spec-and-runs", "Ask AI"],
  tools: ["tools"],
  knowledge: ["knowledge"],
  skills: ["knowledge", "Skills"],
  personas: ["overview", "The screens"],
  files: ["overview", "Where things are kept"],
  history: ["spec-and-runs", "Runs, history and results"],
  metrics: ["spec-and-runs", "Runs, history and results"],
  hoursguide: ["spec-and-runs", "Runs, history and results"],
  appearance: ["memory-preferences"],
  admin: ["overview"],
};

// helpFor: { page, heading } for a screen (the overview when it has none)
export function helpFor(view) {
  const [page, heading = ""] = HELP_FOR[view] || ["overview"];
  return { page, heading };
}

const cache = {};
// pageText: a page's Markdown, loaded once
export async function pageText(name) {
  if (cache[name] != null) return cache[name];
  const p = PAGES.find((x) => x[0] === name);
  if (!p) throw new Error(`no guide page "${name}"`);
  const m = await p[2]();
  return (cache[name] = String(m.default ?? m));
}
