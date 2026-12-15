// contentFormat: what kind of content a text is (html, json, csv, md, txt;
// mermaid and plantuml by file name). Its Go twin is ContentExt
// (internal/textutil/content.go); both check testdata/content-formats.json.

// What kind of content a text is: html | json | csv | md | txt.
export function contentFormat(text, name = "") {
  const ext = (name.match(/\.([a-z0-9]+)$/i) || [])[1]?.toLowerCase();
  if (ext === "htm" || ext === "html") return "html";
  if (ext === "json") return "json";
  if (ext === "csv") return "csv";
  if (ext === "md" || ext === "markdown") return "md";
  if (ext === "mmd" || ext === "mermaid") return "mermaid";
  if (ext === "puml" || ext === "plantuml" || ext === "pu") return "plantuml";
  const t = String(text || "").trim();
  if (!t) return "txt";
  if (/^\s*(<!doctype|<html|<(div|p|h[1-6]|table|ul|ol|section|article|body|svg)\b)/i.test(t)) return "html";
  if (/^[[{]/.test(t)) {
    try {
      JSON.parse(t);
      return "json";
    } catch {
      /* not json */
    }
  }
  const lines = t.split("\n"),
    n = (lines[0].match(/,/g) || []).length;
  if (
    lines.length > 1 &&
    n > 0 &&
    lines.slice(1, 20).every((l) => !l.trim() || (l.match(/,/g) || []).length === n)
  )
    return "csv";
  if (/^(#{1,6}\s|\s*[-*+]\s+\S|\s*\d+\.\s+\S|\|.+\|\s*$|```)/m.test(t)) return "md";
  return "txt";
}
