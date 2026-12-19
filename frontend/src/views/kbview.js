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

// TYPES: each kind's types, in the skill's order (kbskill.Types; a test
// keeps the two the same)
export const TYPES = {
  business: [
    "capability",
    "sub-capability",
    "entity",
    "concept",
    "rule",
    "process",
    "role",
    "metric",
    "decision",
    "glossary",
    "term",
    "how-to",
    "policy",
    "business-rule",
    "reference",
    "profile",
    "meeting-summary",
    "incident",
    "data-ownership",
    "data-classification",
    "data-lineage",
  ],
  technical: [
    "system",
    "component",
    "api",
    "data-model",
    "integration",
    "config",
    "runbook",
    "troubleshooting",
    "convention",
    "reference",
    "interface",
    "data-dictionary",
    "connector",
  ],
};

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

// SOURCE_KINDS: a source's kind, as people read it
export const SOURCE_KINDS = {
  folder: "Folder",
  file: "File",
  url: "Web page",
  github: "GitHub",
  tool: "Tool output",
  website: "Website",
  signedin: "Signed-in site",
  confluence: "Confluence",
  connector: "Connector",
};
