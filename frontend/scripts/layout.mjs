// Keeps frontend/src in the layout docs/architecture.md describes (M10):
//   api/   the backend calls, the generated method list and types, the mock
//   lib/   pure helpers with their tests: no store, no backend, no components
//   views/ and components/ as before, moving to features/<name>/ and ui/
// The files still in the src root are listed below; a new file goes in one
// of the folders instead, and the list only shrinks as files move out.
import fs from "node:fs";
import path from "node:path";

const src = path.resolve(new URL("../src", import.meta.url).pathname);
const rootFiles = new Set([
  "AiProgress.jsx",
  "App.jsx",
  "Attachments.jsx",
  "CommandPalette.jsx",
  "ContentView.jsx",
  "ContentView.test.js",
  "CopyButton.jsx",
  "DateTimeField.jsx",
  "Diagrams.jsx",
  "Dialog.jsx",
  "ErrorBoundary.jsx",
  "EventIcon.jsx",
  "FileLinks.jsx",
  "FilePreview.jsx",
  "FileView.jsx",
  "ItemTags.jsx",
  "KeysSheet.jsx",
  "LinkPanel.jsx",
  "LinkPanel.test.js",
  "Logo.jsx",
  "ModelPicker.jsx",
  "NewMenu.jsx",
  "Notices.jsx",
  "Pager.jsx",
  "Pane.jsx",
  "PermissionPrompt.jsx",
  "ProjectPicker.jsx",
  "QuestionPrompt.jsx",
  "RichEditor.jsx",
  "RunHousekeeping.jsx",
  "RunResults.jsx",
  "SecretPrompt.jsx",
  "Splash.jsx",
  "ToolTile.jsx",
  "a11y.js",
  "attention.js",
  "builtins.generated.js",
  "diagrams.js",
  "diagrams.test.js",
  "flowLists.jsx",
  "fonts.css",
  "hubBatch.test.js",
  "listLayout.jsx",
  "main.jsx",
  "navigation.js",
  "palette.test.js",
  "shortcuts.js",
  "shortcuts.test.js",
  "store.js",
  "styles.css",
  "theme.js",
  "themes.generated.js",
  "toast.test.js",
  "toolStats.js",
  "ui.jsx",
  "windows.js",
]);
const problems = [];

for (const f of fs.readdirSync(src)) {
  if (fs.statSync(path.join(src, f)).isFile() && !rootFiles.has(f))
    problems.push(`src/${f}: put new files in api/, lib/, views/ or components/, not the src root`);
}
for (const f of rootFiles) {
  if (!fs.existsSync(path.join(src, f)))
    problems.push(`src/${f} has moved: take it off the list in scripts/layout.mjs`);
}

// lib/ files are plain helpers: they may import only other lib/ files.
const lib = path.join(src, "lib");
for (const f of fs.readdirSync(lib)) {
  if (/\.jsx$/.test(f)) problems.push(`src/lib/${f}: components do not go in lib/`);
  if (!/\.js$/.test(f)) continue;
  const text = fs.readFileSync(path.join(lib, f), "utf8");
  for (const m of text.matchAll(/(?:from|import)\s*\(?\s*"(\.[^"]+)"/g)) {
    const to = path.resolve(lib, m[1]);
    if (!to.startsWith(lib + path.sep) && !/\.md$/.test(to))
      problems.push(`src/lib/${f} imports ${m[1]}: lib/ helpers may import only other lib/ files`);
  }
}

if (problems.length) {
  console.error(problems.join("\n"));
  process.exit(1);
}
console.log("The src layout is as docs/architecture.md says.");
