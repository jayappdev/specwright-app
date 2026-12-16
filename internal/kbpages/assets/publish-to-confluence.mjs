#!/usr/bin/env node
// Publishes the pages in this folder to a Confluence Cloud space, in the
// order of manifest.json (each page after the page it goes under). Run it
// again after preparing the pages again: it updates the pages it published
// before, and never changes a page it did not publish (those carry the
// label kb-managed).
//
//   export CONFLUENCE_EMAIL=you@example.com
//   export CONFLUENCE_API_TOKEN=...   (id.atlassian.com › Security › API tokens)
//   node publish-to-confluence.mjs --site https://your-company.atlassian.net --space KEY [--parent "Page title"] [--prefix "KB: "] [--dry-run]
//
// Needs Node.js 18 or later; nothing to install.

import { readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

// a failure: its message, without a stack trace
process.on("unhandledRejection", (e) => {
  console.error(e?.message || e);
  process.exit(1);
});

const here = path.dirname(fileURLToPath(import.meta.url));
const args = {};
for (let i = 2; i < process.argv.length; i++) {
  const a = process.argv[i];
  if (a === "--dry-run") args.dryRun = true;
  else if (a.startsWith("--")) args[a.slice(2)] = process.argv[++i];
}
const email = process.env.CONFLUENCE_EMAIL;
const token = process.env.CONFLUENCE_API_TOKEN;
if (!args.site || !args.space || (!args.dryRun && (!email || !token))) {
  console.error(
    'Usage: node publish-to-confluence.mjs --site https://your-company.atlassian.net --space KEY [--parent "Page title"] [--prefix "KB: "] [--dry-run]\n' +
      "Set CONFLUENCE_EMAIL and CONFLUENCE_API_TOKEN first (an API token from id.atlassian.com › Security › API tokens).",
  );
  process.exit(2);
}
const site = args.site.replace(/\/+$/, "");
const prefix = args.prefix || "";
const auth = "Basic " + Buffer.from(`${email}:${token}`).toString("base64");
const enc = encodeURIComponent;
const xml = (s) => s.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

async function api(method, url, body) {
  const r = await fetch(site + "/wiki/rest/api" + url, {
    method,
    headers: { Authorization: auth, Accept: "application/json", "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!r.ok) throw new Error(`${method} ${url}: ${r.status} ${(await r.text()).slice(0, 500)}`);
  return r.status === 204 ? null : r.json();
}

async function find(title) {
  const r = await api("GET", `/content?spaceKey=${enc(args.space)}&title=${enc(title)}&expand=version,metadata.labels`);
  return r.results[0];
}

const manifest = JSON.parse(await readFile(path.join(here, "manifest.json"), "utf8"));
let top = null;
if (args.parent && !args.dryRun) {
  const p = await find(args.parent);
  if (!p) throw new Error(`No page called "${args.parent}" in the space ${args.space}.`);
  top = p.id;
}
const ids = {};
for (const pg of manifest.pages) {
  const title = prefix + pg.title;
  let body = await readFile(path.join(here, pg.file), "utf8");
  if (prefix) {
    for (const other of manifest.pages) {
      body = body.split(`ri:content-title="${xml(other.title)}"`).join(`ri:content-title="${xml(prefix + other.title)}"`);
    }
  }
  const parent = pg.parent ? ids[pg.parent] : top;
  if (args.dryRun) {
    console.log(`would publish "${title}"${pg.parent ? ` under "${prefix}${manifest.pages.find((p) => p.id === pg.parent)?.title}"` : ""}`);
    continue;
  }
  const page = {
    type: "page",
    title,
    space: { key: args.space },
    body: { storage: { value: body, representation: "storage" } },
    ...(parent ? { ancestors: [{ id: parent }] } : {}),
  };
  const existing = await find(title);
  let id;
  if (existing) {
    const labels = (existing.metadata?.labels?.results || []).map((l) => l.name);
    if (!labels.includes("kb-managed")) {
      throw new Error(
        `A page called "${title}" is already in the space and was not published from here. Use --prefix to keep these pages apart, or rename that page.`,
      );
    }
    id = (await api("PUT", `/content/${existing.id}`, { ...page, id: existing.id, version: { number: existing.version.number + 1 } })).id;
  } else {
    id = (await api("POST", "/content", page)).id;
  }
  ids[pg.id] = id;
  await api("POST", `/content/${id}/label`, pg.labels.map((name) => ({ prefix: "global", name })));
  console.log(`published "${title}"`);
}
console.log(args.dryRun ? "Nothing was sent (--dry-run)." : `Done: ${manifest.pages.length} pages.`);
