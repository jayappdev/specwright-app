// Fails when files in src import each other in a circle (directly or through
// other files). Views share code through modules that import no views
// (views/flows/model.jsx, views/flowrun/model.jsx, views/tools/model.jsx),
// so a circle means something shared is in the wrong file.
// Usage: node scripts/import-cycles.mjs [src]
import fs from "fs";
import path from "path";

const root = path.resolve(process.argv[2] || new URL("../src", import.meta.url).pathname);
const graph = {};
const walk = (dir) => {
  for (const f of fs.readdirSync(dir)) {
    const p = path.join(dir, f);
    if (fs.statSync(p).isDirectory()) walk(p);
    else if (/\.(jsx?|mjs)$/.test(f) && !/\.test\.|\.generated\./.test(f)) graph[path.relative(root, p)] = [];
  }
};
walk(root);
for (const file of Object.keys(graph)) {
  const src = fs.readFileSync(path.join(root, file), "utf8");
  for (const m of src.matchAll(/^(?:import|export)[^;]*?from\s+"(\.[^"]+)"/gms)) {
    let to = path.relative(root, path.resolve(path.dirname(path.join(root, file)), m[1]));
    if (!graph[to]) for (const ext of [".js", ".jsx"]) if (graph[to + ext]) to += ext;
    if (graph[to]) graph[file].push(to);
  }
}

// strongly connected components (Tarjan): each with more than one file is a circle
let n = 0;
const index = {},
  low = {},
  stack = [],
  on = new Set(),
  circles = [];
const visit = (v) => {
  index[v] = low[v] = n++;
  stack.push(v);
  on.add(v);
  for (const w of graph[v]) {
    if (index[w] === undefined) {
      visit(w);
      low[v] = Math.min(low[v], low[w]);
    } else if (on.has(w)) low[v] = Math.min(low[v], index[w]);
  }
  if (low[v] === index[v]) {
    const c = [];
    let w;
    do {
      w = stack.pop();
      on.delete(w);
      c.push(w);
    } while (w !== v);
    if (c.length > 1) circles.push(c.sort());
  }
};
for (const v of Object.keys(graph)) if (index[v] === undefined) visit(v);

if (!circles.length) {
  console.log(`No import cycles in ${Object.keys(graph).length} files.`);
} else {
  for (const c of circles) {
    const inC = new Set(c);
    console.error(`Import cycle among ${c.length} files:`);
    for (const v of c) for (const w of graph[v]) if (inC.has(w)) console.error(`  ${v} -> ${w}`);
  }
  process.exit(1);
}
