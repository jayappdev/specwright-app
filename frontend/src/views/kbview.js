// Knowledge › View (KBView.jsx): helpers

// sections: consecutive passages under the same heading, joined again so a
// list or a code block split across passages reads whole (with the first
// passage's kind and type: business or technical)
export function sectionsOf(passages) {
  const out = [];
  for (const p of passages || []) {
    const last = out[out.length - 1];
    if (last && last.heading === (p.heading || "")) last.text += "\n\n" + p.text;
    else out.push({ heading: p.heading || "", text: p.text, kind: p.kind || "", type: p.type || "" });
  }
  return out;
}

// KINDS: the two kinds of knowledge, as people read them
export const KINDS = { business: "Business", technical: "Technical" };

// kindLabel: "Business · rule", "Technical · data model"
export function kindLabel(kind, type) {
  if (!KINDS[kind]) return "";
  return type ? `${KINDS[kind]} · ${type.replace(/-/g, " ")}` : KINDS[kind];
}

// stripMarkers: the knowledge page markers (<!-- kb: … -->), for showing a
// passage's text as a snippet
export const stripMarkers = (t) =>
  String(t || "")
    .replace(/<!--\s*\/?kb[\s\S]*?-->/g, "")
    .trim();
