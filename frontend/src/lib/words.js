// Words for things the app names by id: a dataset's columns, a tile's
// measure. People read "Category rows" and "Total open", not
// "category_rows" and "sum(open)". As internal/textutil/words.go.

/** words: "account-restriction_total" → "Account restriction total";
 * text with spaces is kept, apart from a capital first letter.
 * @param {string} s @returns {string} */
export function words(s) {
  s = String(s ?? "").trim();
  if (!/\s/.test(s))
    s = s
      .split(/[-_.]+/)
      .filter(Boolean)
      .join(" ");
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/** lowerFirst: "Open tickets" → "open tickets", but "SLA breaches" stays.
 * @param {string} s @returns {string} */
export const lowerFirst = (s) => (/^.[A-Z]/.test(s) ? s : s.charAt(0).toLowerCase() + s.slice(1));

const MEASURES = { sum: "Total", avg: "Average", min: "Lowest", max: "Highest" };

/** measureWords: what a tile measures, as dashboard designs write it
 * (count(), sum(open), avg(age), a column), in words.
 * @param {string} expr @returns {string} */
export function measureWords(expr) {
  const e = String(expr ?? "").trim();
  if (!e || /^count\(\s*\)$/i.test(e)) return "Count";
  const m = /^(sum|avg|min|max)\(\s*([^)]+?)\s*\)$/i.exec(e);
  if (m) return MEASURES[m[1].toLowerCase()] + " " + lowerFirst(words(m[2]));
  return /[()]/.test(e) ? e : words(e);
}
