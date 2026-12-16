// splitOptions: a spec step's open question often ends with the answers it
// offers, "… Options: yes; no" (the step guides ask for that form). The
// question and its options come apart so the options show as tiles; a
// question without them comes back whole, with no options.
/** @param {string} q @returns {{ text: string, options: string[] }} */
export function splitOptions(q) {
  const m = /^(.*?)[\s.]*\bOptions?:\s*(.+)$/is.exec(q || "");
  if (!m) return { text: q || "", options: [] };
  const options = m[2]
    .split(";")
    .map((o) => o.trim().replace(/\.$/, ""))
    .filter(Boolean);
  if (options.length < 2) return { text: q, options: [] };
  return { text: m[1].trim(), options };
}
