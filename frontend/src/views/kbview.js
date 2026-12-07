// Knowledge › View (KBView.jsx): helpers

// sections: consecutive passages under the same heading, joined again so a
// list or a code block split across passages reads whole
export function sectionsOf(passages) {
  const out = [];
  for (const p of passages || []) {
    const last = out[out.length - 1];
    if (last && last.heading === (p.heading || "")) last.text += "\n\n" + p.text;
    else out.push({ heading: p.heading || "", text: p.text });
  }
  return out;
}
