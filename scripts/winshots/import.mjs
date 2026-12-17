// Imports a flow and a tool file in the real Windows app the way a person
// does: the Import button opens WebView2's own file dialog, filedlg.ps1
// types the file's path into it, and the app must still be running after.
// Temporary: .github/workflows/windows-app.yml only.
import { chromium } from "playwright";
import fs from "node:fs";
import { execFileSync } from "node:child_process";

const [, , out, ws] = process.argv;
fs.mkdirSync(out, { recursive: true });
const log = [];
const say = (s) => (console.log(s), log.push(s), fs.writeFileSync(`${out}/log.txt`, log.join("\n") + "\n"));

const b = await chromium.connectOverCDP("http://127.0.0.1:9222");
const ctx = b.contexts()[0];
let p = ctx.pages()[0];
for (let i = 0; !p && i < 30; i++) await new Promise((r) => setTimeout(r, 1000)), (p = ctx.pages()[0]);
p.on("console", (m) => (m.type() === "error" || m.type() === "warning") && say(`console.${m.type()}: ${m.text()}`));
p.on("pageerror", (e) => say("pageerror: " + e));
p.on("crash", () => say("PAGE CRASHED (the WebView2 renderer)"));
p.on("close", () => say("PAGE CLOSED"));
await p.waitForFunction(() => window.go?.main?.App, null, { timeout: 60000 });

let n = 0;
const shot = async (name) => {
  await p.waitForTimeout(500);
  await p.screenshot({ path: `${out}/${String(++n).padStart(2, "0")}-${name}.png` }).catch((e) => say("no screenshot: " + e.message));
  say("shot " + name);
};
const call = (m, ...a) => p.evaluate(([m, a]) => window.go.main.App[m](...a), [m, a]);
const nav = async (group, item) => {
  await p.evaluate((g) => [...document.querySelectorAll("nav.activity button")].find((b) => b.getAttribute("aria-label") === g)?.click(), group);
  await p.waitForTimeout(600);
  await p.evaluate((t) => [...document.querySelectorAll("button,a,[role=tab],[role=menuitem]")].find((b) => b.getAttribute("aria-label") === t || b.textContent.trim() === t)?.click(), item);
  await p.waitForTimeout(1200);
};
const alive = () => {
  try {
    return execFileSync("pwsh", ["-NoProfile", "-Command", "(Get-Process WorkflowStudio -ErrorAction SilentlyContinue | Measure-Object).Count"], { encoding: "utf8" }).trim() !== "0";
  } catch {
    return false;
  }
};
const dlg = (file) => {
  try {
    const o = execFileSync("pwsh", ["-NoProfile", "-File", "scripts/winshots/filedlg.ps1", file], { encoding: "utf8", timeout: 90000 });
    o.split(/\r?\n/).filter(Boolean).forEach((l) => say("  dialog: " + l));
  } catch (e) {
    say("  dialog FAILED: " + String(e.stdout || e.message).split("\n").slice(0, 6).join(" | "));
  }
};

await p.getByText("Skip for now", { exact: true }).click({ timeout: 3000 }).catch(() => {});

// the project, opened through the page as a person does
await nav("Flows", "Designer");
if (await p.getByText("Open a workspace folder first", { exact: false }).count()) {
  await p.locator(".view .card input").first().fill(ws);
  await p.getByText("Open", { exact: true }).first().click();
  await p.waitForTimeout(1500);
  await nav("Flows", "Designer");
}
await shot("designer");

// the files to import, made by the app itself
fs.mkdirSync(`${ws}/in`, { recursive: true });
try {
  await call("SaveExtension", { name: "say-hi", desc: "Says hi", lang: "Bash", scope: "project", command: "bash say-hi.sh", script: "echo hi\n", params: [], secrets: [], perms: [] });
  const f = await call("NewFlow", "Import check");
  fs.writeFileSync(`${ws}/in/import-check.flow.json`, await call("ExportFlow", f.id));
  const t = await call("ExportTools", ["say-hi"], []);
  fs.writeFileSync(`${ws}/in/say-hi.tools.json`, t.file);
  await call("DeleteExtension", "say-hi"); // so the import adds it again
  say("files written: " + fs.readdirSync(`${ws}/in`).join(", "));
} catch (e) {
  say("FAILED making the files: " + e.message);
}
const flowFile = `${ws}/in/import-check.flow.json`.replaceAll("/", "\\");
const toolFile = `${ws}/in/say-hi.tools.json`.replaceAll("/", "\\");

// 1. a flow, through the dialog
await nav("Flows", "Designer");
await p.evaluate(() => [...document.querySelectorAll("button")].find((b) => b.textContent.trim() === "Import…")?.click());
dlg(flowFile);
await p.waitForTimeout(3000);
say(`app running after the flow import: ${alive()}`);
say("flows now: " + JSON.stringify((await call("Flows").catch((e) => [e.message])).map?.((f) => f.name)));
say("toasts: " + (await p.locator(".toast, [role=status]").allTextContents().catch((e) => ["(page gone) " + e.message])).join(" | "));
await shot("after-flow-import");

// 2. tools, through the ⋯ menu and the dialog
if (alive()) {
  await nav("Library", "Tools");
  await p.locator('button[aria-label="Export or import tools"]').click({ timeout: 5000 }).catch((e) => say("menu: " + e.message));
  await p.waitForTimeout(400);
  await p.getByText("Import tools…", { exact: true }).click({ timeout: 5000 }).catch((e) => say("menu item: " + e.message));
  dlg(toolFile);
  await p.waitForTimeout(3000);
  say(`app running after the tool file pick: ${alive()}`);
  await shot("tool-import-review");
  await p.locator("[role=dialog]").getByRole("button", { name: /^Import/ }).last().click({ timeout: 5000 }).catch((e) => say("import button: " + e.message));
  await p.waitForTimeout(2000);
  say(`app running after the tool import: ${alive()}`);
  say("say-hi is a tool again: " + JSON.stringify((await call("Extensions").catch(() => [])).filter((e) => e.name === "say-hi").map((e) => e.status)));
  say("toasts: " + (await p.locator(".toast, [role=status]").allTextContents().catch(() => [])).join(" | "));
  await shot("after-tool-import");
}
// 3. a cancelled dialog
if (alive()) {
  await nav("Flows", "Designer");
  await p.evaluate(() => [...document.querySelectorAll("button")].find((b) => b.textContent.trim() === "Import…")?.click());
  dlg("cancel");
  await p.waitForTimeout(1500);
  say(`app running after a cancelled pick: ${alive()}`);
}
process.exit(0);
