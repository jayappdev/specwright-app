// Save as knowledge (Flows › Start): the AI turns the conversation into
// knowledge entries in the app's templates (the request comes from the
// backend, KnowledgeEntriesPrompt, with the templates in it), the person
// reviews them while the app checks each one, and they are saved into a
// knowledge base (core knowledgeentries.go).

// revise: the person's change to the entries as they are now
export const revise = (md, change) =>
  `Here are the knowledge base entries as they are now:\n\n${md}\n\nChange them as asked: ${change.trim()}\n\nKeep the rest as it is, and keep them knowledge entries: each one's "---" metadata block, and exactly its type's headings in order. Answer with all the entries only.`;

// fixPrompt: the blocking problems the app's checks found, for the AI to
// put right
export function fixPrompt(md, problems) {
  const lines = (problems || [])
    .filter((p) => p.block)
    .map(
      (p) => `- ${p.entry ? `Entry ${p.entry}${p.title ? ` (${p.title})` : ""}` : "The entries"}: ${p.text}`,
    );
  return revise(md, "fix these problems the app's checks found:\n" + lines.join("\n"));
}

// notesOf: the AI's answer as Markdown (unwrapped when it put it all in a
// ```markdown block)
export function notesOf(answer) {
  const t = String(answer || "").trim();
  const m = t.match(/^```(?:markdown|md)?\s*\n([\s\S]*?)\n```$/i);
  return (m ? m[1] : t).trim();
}

// entryTitles: each entry's title, from its metadata block
export function entryTitles(md) {
  const out = [];
  let inBlock = false;
  for (const l of String(md || "").split("\n")) {
    if (l.trim() === "---") inBlock = !inBlock;
    else if (inBlock && /^title:\s*\S/.test(l))
      out.push(
        l
          .replace(/^title:\s*/, "")
          .trim()
          .replace(/^["']|["']$/g, ""),
      );
  }
  return out;
}

// titleOf: the first entry's title (or the first "# " heading)
export const titleOf = (md) =>
  entryTitles(md)[0] || (String(md || "").match(/^#\s+(.+)$/m)?.[1] || "").trim();

// descOf: the first entry's Summary (else the first paragraph), for the
// knowledge base's description (the AI reads it to decide when to search)
export function descOf(md) {
  const text = String(md || "");
  const sum = text.match(/^##\s+Summary\s*\n+([\s\S]*?)(?=\n##\s|\n---\s*\n|$)/m)?.[1];
  for (const p of (sum || text).split(/\n\s*\n/)) {
    const t = p.trim();
    if (!t || /^(#|```|[-*] |\d+\. |\||---|[a-z_]+:\s)/.test(t)) continue;
    const s = t.replace(/\s+/g, " ");
    return s.length > 240 ? s.slice(0, 237).replace(/\s+\S*$/, "") + "…" : s;
  }
  return "";
}

// problemGroups: the checks' findings, those that stop the save first
export function problemGroups(problems) {
  const ps = problems || [];
  return { block: ps.filter((p) => p.block), warn: ps.filter((p) => !p.block) };
}
