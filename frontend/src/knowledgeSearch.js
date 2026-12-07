// Search on the Knowledge screen: every word of the query must appear in
// one of the item's texts, case ignored. An empty query matches everything.
export function matchesQuery(q, texts) {
  const words = String(q || "")
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean);
  if (!words.length) return true;
  const hay = texts
    .flat()
    .filter((t) => t != null && t !== "")
    .join("\n")
    .toLowerCase();
  return words.every((w) => hay.includes(w));
}

// what each kind of item is searched by
export const kbTexts = (kb) => [kb.name, kb.desc, (kb.sources || []).map((x) => [x.kind, x.value])];
export const connectorTexts = (c) => [c.name, c.tool, c.desc, Object.keys(c.fixed || {}), c.dynamic || []];
export const skillTexts = (x) => [
  x.name,
  x.note,
  x.path,
  x.scope === "global" ? "organisation organization" : "project",
];
