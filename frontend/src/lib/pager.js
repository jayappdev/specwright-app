// Pure helpers of Pager.jsx (tested in pager.test.js).

// slice: one page of items (page from 1, clamped)
export function slice(items, page, size) {
  const total = items.length,
    pages = Math.max(1, Math.ceil(total / size));
  page = Math.min(Math.max(1, page), pages);
  const start = (page - 1) * size;
  return { items: items.slice(start, start + size), total, page, pages, start, size };
}

// regroup: the page's [groupIndex, item] pairs back into groups, in order
export function regroup(groups, pairs) {
  const out = [];
  for (const [gi, x] of pairs) {
    const last = out[out.length - 1];
    if (last && last.gi === gi) last.g[1].push(x);
    else out.push({ gi, g: [groups[gi][0], [x], ...groups[gi].slice(2)] });
  }
  return out.map((o) => o.g);
}

// pageList: the page numbers to show: 1 … 4 5 6 … 12
export function pageList(page, pages) {
  const want = new Set([1, pages, page - 1, page, page + 1]);
  /** @type {(number | string)[]} */
  const out = [];
  let last = 0;
  for (let n = 1; n <= pages; n++) {
    if (!want.has(n)) continue;
    if (last && n - last > 1) out.push("…");
    out.push(n);
    last = n;
  }
  return out;
}

// countBy: [[value, label, count]] for the values of items (labels' order first)
export function countBy(items, valueOf, labels) {
  const n = new Map();
  for (const x of items) {
    const v = valueOf(x);
    if (v) n.set(v, (n.get(v) || 0) + 1);
  }
  const order = labels ? Object.keys(labels) : [...n.keys()].sort();
  for (const v of n.keys()) if (!order.includes(v)) order.push(v);
  return order.map((v) => [v, labels?.[v] || v, n.get(v) || 0]);
}
