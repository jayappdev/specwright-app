// HtmlFrame and MdView: HTML and Markdown previews with their Mermaid and
// PlantUML diagrams drawn (diagrams.js). The text shows at once; the
// diagrams take its place as they are drawn.
import { useEffect, useMemo, useState } from "react";
import { hasDiagrams, renderDiagramsIn } from "./diagrams.js";
import { mdRender } from "./lib/markdown.js";

const done = new Map(); // source -> drawn, so a preview opened again is instant
function useDrawn(html, page) {
  const key = (page ? "p" : "f") + html;
  const [out, setOut] = useState(() => done.get(key) || html);
  useEffect(() => {
    if (done.has(key)) return setOut(done.get(key));
    setOut(html);
    if (!hasDiagrams(html)) return;
    let live = true;
    renderDiagramsIn(html, { page })
      .then((x) => {
        if (done.size > 50) done.clear();
        done.set(key, x);
        if (live) setOut(x);
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [key]);
  return out;
}

// themed: a page the app made for its output window (json_report marks it)
// takes the app's current colours and fonts: its CSS variables, filled in
// from the theme. A page opened in a browser keeps its own light/dark look.
const REPORT_MARKER = 'data-specwright-report="1"';
const THEME_VARS = [
  ["--r-bg", "--bg"],
  ["--r-fg", "--fg"],
  ["--r-muted", "--muted"],
  ["--r-surface", "--surface"],
  ["--r-border", "--border"],
  ["--r-link", "--link"],
  ["--r-ok", "--ok"],
  ["--r-bad", "--error"],
  ["--r-chip", "--hover"],
  ["--r-font", "--font-ui"],
  ["--r-mono", "--font-mono"],
  ["--r-radius", "--radius"],
  ["--r-size", "--font-size"],
];
export function themed(html) {
  if (!html.includes(REPORT_MARKER) || typeof document === "undefined") return html;
  const cs = getComputedStyle(document.documentElement);
  const decl = THEME_VARS.map(([to, from]) => [to, cs.getPropertyValue(from).trim()])
    .filter(([, v]) => v && !/[<>{}]/.test(v))
    .map(([k, v]) => `${k}:${v}`)
    .join(";");
  if (!decl) return html;
  // after the page's own :root, so the app's values win in both schemes
  const style = `<style>:root,:root:root{${decl}}</style>`;
  return html.includes("</head>") ? html.replace("</head>", style + "</head>") : style + html;
}

// HtmlFrame: a page in a sandboxed frame (no scripts), diagrams drawn
export function HtmlFrame({ html, ...props }) {
  const out = useDrawn(String(html || ""), true);
  return <iframe sandbox="" srcDoc={themed(out)} title="HTML preview" {...props} />;
}

// MdView: Markdown as HTML, diagrams drawn (```mermaid, ```plantuml)
export function MdView({ text, className }) {
  // rendered again only when the text changes, not on every redraw
  const html = useMemo(() => mdRender(String(text || "")), [text]);
  const out = useDrawn(html, false);
  return <div className={className} dangerouslySetInnerHTML={{ __html: out }} />;
}
