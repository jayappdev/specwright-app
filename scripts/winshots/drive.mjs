// Drives the real Windows app through WebView2's DevTools port: makes a
// knowledge base, condenses it with the fake agent, then walks the
// knowledge screens and saves a screenshot of each, with every error the
// page logs. Used by .github/workflows/windows-app.yml only.
import { chromium } from "playwright";
import fs from "node:fs";

const [, , out, ws] = process.argv;
fs.mkdirSync(out, { recursive: true });
const log = [];
const say = (s) => (console.log(s), log.push(s));

const b = await chromium.connectOverCDP("http://127.0.0.1:9222");
const ctx = b.contexts()[0];
let p = ctx.pages()[0];
for (let i = 0; !p && i < 30; i++) await new Promise((r) => setTimeout(r, 1000)), (p = ctx.pages()[0]);
p.on("console", (m) => (m.type() === "error" || m.type() === "warning") && say(`console.${m.type()}: ${m.text()}`));
p.on("pageerror", (e) => say("pageerror: " + e));
await p.waitForFunction(() => window.go?.main?.App, null, { timeout: 60000 });
say("viewport " + JSON.stringify(await p.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])));

let n = 0;
const shot = async (name) => {
  await p.waitForTimeout(500);
  await p.screenshot({ path: `${out}/${String(++n).padStart(2, "0")}-${name}.png` });
  say("shot " + name);
};
const step = async (name, fn) => {
  try {
    await fn();
  } catch (e) {
    say(`FAILED ${name}: ${String(e.message || e).split("\n")[0]}`);
    await shot("failed-" + name).catch(() => {});
  }
};
const click = (text, o = {}) => p.getByText(text, { exact: o.exact ?? true }).nth(o.nth || 0).click({ timeout: 8000 });
const call = (m, ...a) => p.evaluate(([m, a]) => window.go.main.App[m](...a), [m, a]);

await shot("start");
await step("skip", () => click("Skip for now"));

// the project, and a knowledge base condensed by the fake agent
let id = "";
await step("setup", async () => {
  await call("OpenWorkspace", ws);
  const kb = await call("SaveKnowledgeBase", {
    id: "",
    name: "Refund policy",
    desc: "Refund and shipping policies",
    sources: [{ kind: "folder", value: "docs/policy" }],
    stats: {},
  });
  id = kb.id;
  await call("IndexKnowledgeBase", id);
  await call("CondenseKnowledgeBase", id, false);
  let st;
  for (let i = 0; i < 120; i++) {
    st = await call("CondenseStatus", id);
    if (!st.running && st.finished) break;
    await p.waitForTimeout(1000);
  }
  say("condensed: " + JSON.stringify({ err: st.error, docs: st.docs?.map((d) => [d.name, d.file, d.missing, d.error]) }));
  await call("SetKnowledgeUse", id, "condensed");
});
await p.reload();
await p.waitForFunction(() => window.go?.main?.App, null, { timeout: 60000 });
await p.waitForTimeout(1500);
await step("skip2", () => click("Skip for now"));

await step("library", async () => {
  await p.evaluate(() =>
    [...document.querySelectorAll("button,a")]
      .find((b) => b.getAttribute("aria-label") === "Library" || b.title === "Library")
      ?.click(),
  );
  await p.waitForTimeout(800);
  await p.evaluate(() =>
    [...document.querySelectorAll("button,a,[role=tab]")].find((b) => b.textContent.trim() === "Knowledge")?.click(),
  );
  await p.waitForTimeout(1000);
});
await step("card", () => click("Refund policy"));
await shot("list-card");
await step("card-menu", async () => {
  await p.locator(".kn-card .menu-btn").first().click();
  await shot("card-menu");
  await p.keyboard.press("Escape");
});
await step("open", async () => {
  await click("Open");
  await p.waitForTimeout(1500);
  await shot("documents");
});
await step("side-by-side", async () => {
  await p.getByRole("tab", { name: "Side by side" }).click();
  await shot("side-by-side");
  await p.getByRole("tab", { name: "Condensed" }).click();
  await p.waitForTimeout(800);
});
await step("section-menu", async () => {
  await p.locator(".kbs-card .menu-btn").first().click();
  await shot("section-menu");
  await p.keyboard.press("Escape");
});
await step("edit", async () => {
  await p.locator(".kbs-card").first().getByText("Edit", { exact: true }).click();
  await p.locator(".kbs-f-title input").click();
  await p.keyboard.press("End");
  await p.keyboard.type(" and exchanges");
  await shot("edit-form-caret");
  await click("Cancel");
});
await step("drag", async () => {
  const s = await p.locator(".kbs-grip").first().boundingBox(),
    t = await p.locator(".kbs-card").nth(1).boundingBox();
  await p.mouse.move(s.x + s.width / 2, s.y + s.height / 2);
  await p.mouse.down();
  await p.mouse.move(t.x + t.width / 2, t.y + 20, { steps: 12 });
  await p.waitForTimeout(150);
  await p.mouse.move(t.x + t.width / 2 + 2, t.y + 22);
  await p.mouse.up();
  await p.waitForTimeout(1200);
  say("after drag: " + (await p.locator(".kbs-card h3").allTextContents()).join(" | "));
  await shot("after-drag");
});
await step("gap", async () => {
  await p.locator(".kbs-gap").nth(1).hover();
  await shot("add-here");
});
await step("redo", async () => {
  await p.locator(".kbs-card .menu-btn").first().click();
  await click("Redo with AI…");
  await p.locator("[aria-label='What should change']").fill("Add an example");
  await shot("redo-panel");
  await click("Write it again");
  await p.getByText("Use this version").waitFor({ timeout: 60000 });
  await shot("redo-new-version");
  await click("Keep the current one");
});
await step("history", async () => {
  await click("History");
  await shot("history");
  await p.keyboard.press("Escape");
  await p.getByRole("tab", { name: "Documents" }).click();
});
await step("review", async () => {
  await p.locator("[role=tab]", { hasText: /^Review/ }).click();
  await p.waitForTimeout(1200);
  await shot("review");
});
await step("confluence", async () => {
  await p.getByRole("tab", { name: "Confluence" }).click();
  await p.waitForTimeout(1200);
  await shot("confluence");
});
await step("settings", async () => {
  await p.getByRole("tab", { name: "Settings" }).click();
  await shot("settings");
});
await step("search", async () => {
  await click("Search");
  await p.keyboard.type("refund");
  await p.keyboard.press("Enter");
  await p.waitForTimeout(1200);
  await shot("search");
});
await step("back", async () => {
  await click("‹ Knowledge", { exact: false });
  await p.waitForTimeout(1000);
  await shot("back-to-list");
});
fs.writeFileSync(`${out}/log.txt`, log.join("\n") + "\n");
await b.close().catch(() => {});
process.exit(0);
