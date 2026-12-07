// Save as knowledge (Flows › Start): the AI condenses the conversation into
// Markdown notes, the person reviews them, and they are saved into a
// knowledge base (core knowledgenotes.go).

export const CONDENSE = `Condense this conversation into notes for a knowledge base that the AI and colleagues will search later. Answer with the Markdown only: no preamble, no closing remarks.

- Start with "# " and a short title naming the subject.
- Then one paragraph: what this is about and why it matters.
- Then the sections that fit, in this order:
  ## Business context: the terms, rules and systems involved, who uses it and for what.
  ## What we found: the facts, numbers and decisions, each with its reason.
  ## How to get it: every SQL query, command or API call that gave a result, in a fenced block with its language (\`\`\`sql), each with one line on what it returns and the tables and columns it uses.
  ## Caveats and open questions.
- Write paragraphs and short lists, not a transcript. Keep exact names (tables, columns, systems, files), values and links.
- Leave out greetings, dead ends, retries and the back-and-forth.
- Use only what is in the conversation. When an answer does not show the exact SQL or tool input that was run, read it in the run's results folder.
- Never include passwords, tokens, keys, or connection strings with credentials.`;

// revise: the person's change to the notes as they are now
export const revise = (md, change) =>
  `Here are the knowledge-base notes as they are now:\n\n${md}\n\nChange them as asked: ${change.trim()}\n\nKeep the rest as it is. Answer with the whole revised Markdown only.`;

// notesOf: the AI's answer as Markdown (unwrapped when it put it all in a
// \`\`\`markdown block)
export function notesOf(answer) {
  const t = String(answer || "").trim();
  const m = t.match(/^```(?:markdown|md)?\s*\n([\s\S]*?)\n```$/i);
  return (m ? m[1] : t).trim();
}

// titleOf: the notes' first "# " heading
export const titleOf = (md) => (String(md || "").match(/^#\s+(.+)$/m)?.[1] || "").trim();

// descOf: the first paragraph after the title, for the knowledge base's
// description (the AI reads it to decide when to search)
export function descOf(md) {
  for (const p of String(md || "").split(/\n\s*\n/)) {
    const t = p.trim();
    if (!t || /^(#|```|[-*] |\d+\. |\|)/.test(t)) continue;
    const s = t.replace(/\s+/g, " ");
    return s.length > 240 ? s.slice(0, 237).replace(/\s+\S*$/, "") + "…" : s;
  }
  return "";
}
