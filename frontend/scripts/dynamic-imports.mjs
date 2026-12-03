// Fails when a dynamic import names something its module does not export:
// import("./x.jsx").then((m) => m.name(…)) and const { a } = await import("./x.jsx").
// (Moving code between modules breaks these silently: nothing checks them at build time.)
// Usage: node scripts/dynamic-imports.mjs [src]. Was: dynimports.mjs <src>: every import("./x.jsx").then((m) => m.name …) / const { a } = await import("./x.jsx")
// names something x.jsx exports (directly or re-exported)
import fs from "fs";
import path from "path";
const root = path.resolve(process.argv[2] || new URL("../src", import.meta.url).pathname);
const walk = (d) =>
  fs.readdirSync(d).flatMap((f) => {
    const p = path.join(d, f);
    return fs.statSync(p).isDirectory()
      ? walk(p)
      : /\.jsx?$/.test(f) && !/\.test\.|generated|mockBackend/.test(f)
        ? [p]
        : [];
  });
const exportsOf = (f) => {
  const s = fs.readFileSync(f, "utf8");
  const out = new Set();
  for (const m of s.matchAll(/^export (?:async )?(?:function|const|let|class) ([A-Za-z_$][\w$]*)/gm))
    out.add(m[1]);
  for (const m of s.matchAll(/^export const [^\n]*$/gm))
    for (const n of m[0].matchAll(/(?:^export const |,\s*)([A-Za-z_$][\w$]*)\s*=/g)) out.add(n[1]);
  for (const m of s.matchAll(/^export \{([^}]*)\}/gm))
    for (const n of m[1].split(",")) {
      const p = n
        .trim()
        .split(/\s+as\s+/)
        .pop();
      if (p) out.add(p);
    }
  return out;
};
let bad = 0;
for (const f of walk(root)) {
  const s = fs.readFileSync(f, "utf8");
  const uses = [];
  for (const m of s.matchAll(/import\("(\.[^"]+)"\)\.then\(\s*\(?(\w+)\)?\s*=>/g)) {
    let win = s.slice(m.index + m[0].length, m.index + m[0].length + 240);
    const next = win.indexOf("import(");
    if (next >= 0) win = win.slice(0, next);
    for (const u of win.matchAll(new RegExp("\\b" + m[2] + "\\.(\\w+)", "g"))) uses.push([m[1], u[1]]);
  }
  for (const m of s.matchAll(/const \{([^}={]*)\}\s*=\s*await import\("(\.[^"]+)"\)/g))
    for (const n of m[1].split(",")) if (n.trim()) uses.push([m[2], n.trim().split(/\s*:\s*/)[0]]);
  for (const [spec, name] of uses) {
    const t = path.resolve(path.dirname(f), spec);
    if (!fs.existsSync(t)) {
      console.log(`${path.relative(root, f)}: ${spec} does not exist`);
      bad++;
      continue;
    }
    if (!exportsOf(t).has(name)) {
      console.log(`${path.relative(root, f)}: ${spec} has no export ${name}`);
      bad++;
    }
  }
}
console.log(bad ? `${bad} broken dynamic import(s)` : "All dynamic imports name real exports.");
process.exit(bad ? 1 : 0);
