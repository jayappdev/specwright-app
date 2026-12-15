// Writes the Flow step guide (src/views/flowGuide.js: what Help › Flow step
// guide shows) as a page of the Workflow Studio guide that chats search with
// app_guide: internal/builtin/guide/step-guide.md. One section per step,
// and one per example, so a search returns just what was asked.
//   node scripts/gen-guide.mjs          write it
//   node scripts/gen-guide.mjs --check  fail when it is out of date (npm run lint)
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { GUIDE } from "../src/views/flowGuide.js";

const OUT = fileURLToPath(new URL("../../internal/builtin/guide/step-guide.md", import.meta.url));
const clip = (s, n) => {
  s = String(s ?? "").trim();
  return s.length > n ? s.slice(0, n) + "…" : s;
};
const list = (xs) => (xs || []).map((x) => "- " + x).join("\n");
// the step an example is about, without layout and ids that say nothing
const settingsOf = (n) => {
  if (!n) return "";
  const { id: _id, x: _x, y: _y, sample: _s, ...rest } = n;
  return clip(JSON.stringify(rest), 700);
};

let md = `# Flow step guide

How to use each kind of flow step, with examples (the same guide as Help ›
Flow step guide in the app). Generated from frontend/src/views/flowGuide.js
by frontend/scripts/gen-guide.mjs: do not edit by hand.
`;
for (const g of GUIDE) {
  md += `\n## ${g.name} (step type ${g.type})\n\n${g.summary}\n`;
  if (g.when?.length) md += `\nWhen to use it:\n${list(g.when)}\n`;
  if (g.how?.length) md += `\nHow to use it:\n${list(g.how)}\n`;
  if (g.settings?.length) md += `\nSettings:\n${list(g.settings.map(([k, v]) => `**${k}**: ${v}`))}\n`;
  if (g.examples?.length) md += `\nExamples: ${g.examples.map((e) => e.title).join("; ")}.\n`;
  for (const e of g.examples || []) {
    const focus = (e.nodes || []).find((n) => n.id === e.focus);
    md += `\n## ${g.name} example: ${e.title}\n\n${e.text || ""}\n`;
    if (e.flowInputs?.length)
      md += `\nInputs: ${e.flowInputs.map((i) => `${i.name} (${i.type || "text"})`).join(", ")}\n`;
    const steps = (e.nodes || []).map((n) => n.title || n.id).join(" → ");
    if (steps) md += `\nSteps: ${steps}\n`;
    if (focus) md += `\nThe step's settings: \`${settingsOf(focus)}\`\n`;
    if (e.result) md += `\nResult:\n\n${clip(e.result, 900)}\n`;
  }
}
md = md.replace(/\n{3,}/g, "\n\n");

if (process.argv.includes("--check")) {
  let cur = "";
  try {
    cur = readFileSync(OUT, "utf8");
  } catch {
    /* missing: out of date */
  }
  if (cur !== md) {
    console.error(
      "internal/builtin/guide/step-guide.md is out of date: run node scripts/gen-guide.mjs (in frontend)",
    );
    process.exit(1);
  }
  console.log("The step guide page is up to date.");
} else {
  writeFileSync(OUT, md);
  console.log(`wrote ${OUT} (${GUIDE.length} steps)`);
}
