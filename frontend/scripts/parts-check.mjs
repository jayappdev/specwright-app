// Keeps screens on the shared parts (src/ui/parts.jsx and src/ui.jsx): a
// hand-made badge, spinner, tab row or dialog looks right in one style and
// wrong in the others, and skips the keyboard and screen-reader work the
// parts do. Part of `npm run lint`.
import fs from "node:fs";
import path from "node:path";

const src = path.resolve(new URL("../src", import.meta.url).pathname);
// The parts themselves, and the command palette, which is part of the shell.
const owners = new Set(["ui.jsx", "ui/parts.jsx", "CommandPalette.jsx"]);
const rules = [
  [/className=\{?"badge[\s"]/, "a hand-made badge: use <Badge> (tone for its colour)"],
  [/className=\{?"spinner\b/, "a hand-made spinner: use <Spinner>"],
  [/role="tablist"/, "a hand-made tab row: use <Tabs>"],
  [
    /className=\S*\b(modal|drawer)-scrim\b|aria-modal=/,
    "a hand-made dialog: use <Modal>, <Window> or <Drawer>",
  ],
];

const problems = [];
(function walk(dir) {
  for (const f of fs.readdirSync(dir)) {
    const p = path.join(dir, f);
    if (fs.statSync(p).isDirectory()) walk(p);
    else if (p.endsWith(".jsx") && !owners.has(path.relative(src, p).split(path.sep).join("/"))) {
      fs.readFileSync(p, "utf8")
        .split("\n")
        .forEach((line, i) => {
          for (const [re, why] of rules)
            if (re.test(line)) problems.push(`src/${path.relative(src, p)}:${i + 1}: ${why}`);
        });
    }
  }
})(src);

if (problems.length) {
  console.error(problems.join("\n"));
  process.exit(1);
}
console.log("Screens use the shared parts.");
