// Markdown → HTML for showing results (run outputs, previews, files): the
// GitHub flavour AI agents and tools write — headings, paragraphs with line
// breaks, nested and task lists, tables with alignment, fenced and indented
// code, quotes, rules, links, images, bold, italic, strikethrough, inline
// code. Raw HTML is shown as text (only <br> is kept, which tables use), so
// nothing in a result can run. The rich-text editor keeps its own, smaller
// converter (richtext.js) because it must turn its HTML back into Markdown.

const esc = (s) =>
  String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
// safeUrl keeps the addresses a result may link to: the web, mail, an
// anchor, a path (relative, absolute or file:///), a drive path (C:\…) and
// pictures as data. Any other scheme (javascript:, search-ms:, smb:, …)
// and a link to another host with no scheme (//host/x) becomes "#".
const safeUrl = (u) => {
  u = String(u || "").trim();
  if (/^data:image\//i.test(u)) return u;
  if (/^(\/\/|\\\\)/.test(u)) return "#";
  const m = /^([a-z][a-z0-9+.-]*):/i.exec(u);
  if (!m || m[1].length === 1) return u; // no scheme, or a drive letter
  return /^(https?|mailto|file)$/i.test(m[1]) ? u : "#";
};

// localRef: a link or image address that is a file of the workspace
// (out/charts/sales.svg, ./report.html, file:///…), as {path, line}; null
// for a web address, an anchor or another scheme
export function localRef(u) {
  u = String(u || "").trim();
  if (/^file:\/\//i.test(u)) {
    try {
      u = decodeURIComponent(new URL(u).pathname);
    } catch {
      return null;
    }
  } else if (!u || /^([a-z][\w+.-]*:|\/\/|#)/i.test(u)) return null;
  const m = u.match(/^(.*?)(?:#L?(\d+)(?:-L?\d+)?)?$/);
  const path = m[1].replace(/^\.\//, "");
  return path ? { path, line: m[2] ? +m[2] : 0 } : null;
}
// fileAttrs: what makes an element open the file in the preview (FileLinks.jsx)
const fileAttrs = (r) =>
  ` class="file-link" role="link" tabindex="0" data-file="${esc(r.path)}"${r.line ? ` data-line="${r.line}"` : ""} title="Preview ${esc(r.path)}"`;

const hostOf = (u) => {
  try {
    return new URL(u, "https://x.invalid").host;
  } catch {
    return "another site";
  }
};

// --- inline ------------------------------------------------------------------------

export function mdInline(src) {
  const keep = []; // finished HTML, kept away from later rules
  const put = (html) => `\u0000${keep.push(html) - 1}\u0000`;
  let s = String(src);
  // code spans (any number of backticks)
  s = s.replace(/(`+)([\s\S]*?[^`])\1(?!`)/g, (_, _t, c) =>
    put(`<code>${esc(c.replace(/^ (.*) $/, "$1"))}</code>`),
  );
  // backslash escapes
  s = s.replace(/\\([\\`*_{}[\]()#+\-.!|~<>])/g, (_, c) => put(esc(c)));
  // <br> (tables use it), autolinks <https://…>
  s = s.replace(/<br\s*\/?>/gi, () => put("<br>"));
  s = s.replace(/<((?:https?|mailto):[^>\s]+)>/g, (_, u) =>
    put(`<a href="${esc(safeUrl(u))}">${esc(u)}</a>`),
  );
  // images and links: [text](url "title")
  s = s.replace(/!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"([^"]*)")?\s*\)/g, (_, a, u, t) =>
    // an image from another site is a link, not loaded: loading it would send
    // whatever its address carries (e.g. data an injected answer put in it)
    // to that site (docs/security, item 3)
    /^(https?:)?\/\//i.test(u)
      ? put(
          `<a href="${esc(safeUrl(u))}" class="md-remote-img" title="An image from ${esc(hostOf(u))}: not loaded automatically">Image: ${esc(a || hostOf(u))}</a>`,
        )
      : localRef(u)
        ? // a workspace file: the app cannot load it by its path, so it is a
          // link to the preview (answers also draw it under them: Visuals)
          put(`<span${fileAttrs(localRef(u))}>${esc(a || localRef(u).path.split("/").pop())}</span>`)
        : put(`<img src="${esc(safeUrl(u))}" alt="${esc(a)}"${t ? ` title="${esc(t)}"` : ""}>`),
  );
  s = s.replace(/\[([^\]]+)\]\(\s*<?([^)\s>]+)>?(?:\s+"([^"]*)")?\s*\)/g, (_, txt, u, t) =>
    // a workspace file opens in the preview; followed as an address it
    // would only replace the app's page
    localRef(u)
      ? put(`<span${fileAttrs(localRef(u))}>${mdInline(txt)}</span>`)
      : put(`<a href="${esc(safeUrl(u))}"${t ? ` title="${esc(t)}"` : ""}>${mdInline(txt)}</a>`),
  );
  // bare URLs
  s = s.replace(
    /(^|[\s(])((?:https?:\/\/|www\.)[^\s<]*[^\s<.,:;"')\]])/g,
    (_, p, u) =>
      p + put(`<a href="${esc(safeUrl(u.startsWith("www.") ? "https://" + u : u))}">${esc(u)}</a>`),
  );
  s = esc(s);
  // emphasis: ***, **, __, *, _, ~~
  s = s
    .replace(/\*\*\*(?=\S)([\s\S]*?\S)\*\*\*/g, "<strong><em>$1</em></strong>")
    .replace(/\*\*(?=\S)([\s\S]*?\S)\*\*/g, "<strong>$1</strong>")
    .replace(/(^|[^\w])__(?=\S)([\s\S]*?\S)__(?!\w)/g, "$1<strong>$2</strong>")
    .replace(/(^|[^*\w])\*(?=[^\s*])([\s\S]*?[^\s*])\*(?!\*)/g, "$1<em>$2</em>")
    .replace(/(^|[^\w])_(?=[^\s_])([\s\S]*?[^\s_])_(?!\w)/g, "$1<em>$2</em>")
    .replace(/~~(?=\S)([\s\S]*?\S)~~/g, "<del>$1</del>");
  // eslint-disable-next-line no-control-regex -- NUL marks placeholders that cannot occur in text
  return s.replace(/\u0000(\d+)\u0000/g, (_, i) => keep[+i]);
}

// a paragraph's lines: soft breaks become spaces, hard breaks (two spaces or
// a backslash at the end) become <br>
const paraHtml = (lines) =>
  lines
    .map((l, k) => {
      const last = k === lines.length - 1,
        hard = !last && (/ {2,}$/.test(l) || /\\$/.test(l));
      return mdInline(l.replace(/\\$/, "").trim()) + (last ? "" : hard ? "<br>" : "\n");
    })
    .join("");

// --- blocks ------------------------------------------------------------------------

const FENCE = /^ {0,3}(`{3,}|~{3,})\s*([^`\s]*)[^`]*$/;
const ATX = /^ {0,3}(#{1,6})(?:\s+(.*?))?(?:\s+#+)?\s*$/;
const HR = /^ {0,3}([-*_])(?:\s*\1){2,}\s*$/;
const QUOTE = /^ {0,3}>\s?/;
const LI = /^( {0,3})([-*+]|\d{1,9}[.)])(\s+|$)(.*)$/;
const DELIM = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;

function splitRow(line) {
  let s = line.trim();
  if (s.startsWith("|")) s = s.slice(1);
  if (s.endsWith("|") && !s.endsWith("\\|")) s = s.slice(0, -1);
  const cells = [];
  let cur = "",
    code = false;
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c === "\\" && s[i + 1] === "|") {
      cur += "|";
      i++;
      continue;
    }
    if (c === "`") code = !code;
    if (c === "|" && !code) {
      cells.push(cur.trim());
      cur = "";
      continue;
    }
    cur += c;
  }
  cells.push(cur.trim());
  return cells;
}

const isTableStart = (lines, i) =>
  lines[i].includes("|") &&
  i + 1 < lines.length &&
  DELIM.test(lines[i + 1]) &&
  lines[i + 1].includes("-") &&
  (lines[i + 1].includes("|") || splitRow(lines[i]).length === 1) &&
  splitRow(lines[i + 1]).length === splitRow(lines[i]).length;

// does a line start a block (and so end a paragraph)?
const startsBlock = (lines, i) => {
  const l = lines[i];
  if (FENCE.test(l) || ATX.test(l) || HR.test(l) || QUOTE.test(l) || isTableStart(lines, i)) return true;
  const m = l.match(LI);
  return !!m && m[4].trim() !== "" && (!/\d/.test(m[2]) || /^1[.)]$/.test(m[2]));
};

const indentOf = (l) => {
  let n = 0;
  for (const c of l) {
    if (c === " ") n++;
    else if (c === "\t") n += 4 - (n % 4);
    else break;
  }
  return n;
};
const dedent = (l, n) => {
  let i = 0,
    w = 0;
  while (i < l.length && w < n && (l[i] === " " || l[i] === "\t")) {
    w += l[i] === "\t" ? 4 - (w % 4) : 1;
    i++;
  }
  return l.slice(i);
};

function blocks(lines) {
  const out = [];
  for (let i = 0; i < lines.length; ) {
    const l = lines[i];
    if (!l.trim()) {
      i++;
      continue;
    }
    // fenced code
    let m = l.match(FENCE);
    if (m) {
      const fence = m[1],
        lang = m[2],
        body = [],
        ind = indentOf(l);
      for (
        i++;
        i < lines.length &&
        !new RegExp(`^ {0,3}${fence[0] === "`" ? "`" : "~"}{${fence.length},}\\s*$`).test(lines[i]);
        i++
      )
        body.push(dedent(lines[i], ind));
      i++;
      out.push(
        `<pre><code${lang ? ` class="language-${esc(lang)}"` : ""}>${esc(body.join("\n"))}</code></pre>`,
      );
      continue;
    }
    // headings
    m = l.match(ATX);
    if (m) {
      out.push(`<h${m[1].length}>${mdInline(m[2] || "")}</h${m[1].length}>`);
      i++;
      continue;
    }
    // rule (before lists: "- - -" and "* * *")
    if (HR.test(l)) {
      out.push("<hr>");
      i++;
      continue;
    }
    // table
    if (isTableStart(lines, i)) {
      const head = splitRow(l),
        align = splitRow(lines[i + 1]).map((c) =>
          /^:-+:$/.test(c) ? "center" : /-+:$/.test(c) ? "right" : /^:-+/.test(c) ? "left" : "",
        );
      const cell = (tag, c, k) =>
        `<${tag}${align[k] ? ` style="text-align:${align[k]}"` : ""}>${mdInline(c)}</${tag}>`;
      const rows = [];
      for (i += 2; i < lines.length; i++) {
        // a blank line between rows (a table joined from parts): the table goes on
        if (
          !lines[i].trim() &&
          i + 1 < lines.length &&
          /^\s*\|/.test(lines[i + 1]) &&
          !DELIM.test(lines[i + 1]) &&
          splitRow(lines[i + 1]).length === head.length
        )
          continue;
        if (!lines[i].trim() || !lines[i].includes("|") || startsBlock(lines, i)) break;
        rows.push(splitRow(lines[i]));
      }
      out.push(
        `<div class="md-table"><table><thead><tr>${head.map((c, k) => cell("th", c, k)).join("")}</tr></thead><tbody>${rows.map((r) => `<tr>${head.map((_, k) => cell("td", r[k] ?? "", k)).join("")}</tr>`).join("")}</tbody></table></div>`,
      );
      continue;
    }
    // quote (nested quotes and lazy lines)
    if (QUOTE.test(l)) {
      const body = [];
      for (; i < lines.length && lines[i].trim(); i++) body.push(lines[i].replace(QUOTE, ""));
      out.push(`<blockquote>${blocks(body)}</blockquote>`);
      continue;
    }
    // list
    m = l.match(LI);
    if (m) {
      i = list(lines, i, out);
      continue;
    }
    // indented code
    if (indentOf(l) >= 4) {
      const body = [];
      for (; i < lines.length && (indentOf(lines[i]) >= 4 || !lines[i].trim()); i++)
        body.push(dedent(lines[i], 4));
      while (body.length && !body[body.length - 1].trim()) body.pop();
      out.push(`<pre><code>${esc(body.join("\n"))}</code></pre>`);
      continue;
    }
    // paragraph (a "---" or "===" under it makes it a heading)
    const para = [l];
    for (i++; i < lines.length && lines[i].trim() && !startsBlock(lines, i); i++) {
      if (/^ {0,3}=+\s*$/.test(lines[i])) break;
      para.push(lines[i]);
    }
    if (i < lines.length && /^ {0,3}(=+|-+)\s*$/.test(lines[i]) && lines[i].trim()) {
      const lv = lines[i].trim()[0] === "=" ? 1 : 2;
      out.push(`<h${lv}>${mdInline(para.join(" ").trim())}</h${lv}>`);
      i++;
      continue;
    }
    out.push(`<p>${paraHtml(para)}</p>`);
  }
  return out.join("\n");
}

function list(lines, i, out) {
  const first = lines[i].match(LI),
    ordered = /\d/.test(first[2]),
    kind = ordered ? first[2].slice(-1) : first[2];
  const items = [];
  let loose = false,
    sawBlank = false;
  for (; i < lines.length; ) {
    const l = lines[i],
      m = l.match(LI);
    const sameList = m && (ordered ? /\d/.test(m[2]) && m[2].slice(-1) === kind : m[2] === kind);
    const cur = items[items.length - 1];
    if (sameList && (!cur || indentOf(l) < cur.indent)) {
      if (sawBlank && cur) loose = true;
      const pad = m[3].length > 4 || !m[4] ? 1 : m[3].length;
      items.push({
        indent: m[1].length + m[2].length + pad,
        start: ordered ? parseInt(m[2], 10) : 1,
        lines: [m[4]],
        loose: false,
      });
      sawBlank = false;
      i++;
      continue;
    }
    if (!cur) break;
    if (!l.trim()) {
      cur.lines.push("");
      sawBlank = true;
      i++;
      continue;
    }
    if (indentOf(l) >= cur.indent) {
      if (sawBlank && !/^\s*$/.test(cur.lines.join(""))) cur.loose = true;
      cur.lines.push(dedent(l, cur.indent));
      sawBlank = false;
      i++;
      continue;
    }
    if (!sawBlank && !startsBlock(lines, i) && !m) {
      cur.lines.push(l.trim());
      i++;
      continue;
    } // a lazy continuation line
    break;
  }
  // trailing blank lines of the last item go, but never its first line: an
  // empty item ("-" or "1." alone) keeps [""]
  while (
    items.length &&
    items[items.length - 1].lines.length > 1 &&
    !items[items.length - 1].lines[items[items.length - 1].lines.length - 1].trim()
  )
    items[items.length - 1].lines.pop();
  const tag = ordered ? "ol" : "ul",
    start = ordered && items[0].start !== 1 ? ` start="${items[0].start}"` : "";
  const tasks = items.some((x) => /^\[[ xX]\]\s/.test(x.lines[0] ?? ""));
  const html = items
    .map((it) => {
      let task = "";
      const t = (it.lines[0] ?? "").match(/^\[([ xX])\]\s+(.*)$/);
      if (t) {
        task = `<input type="checkbox" disabled${t[1] !== " " ? " checked" : ""}> `;
        it.lines[0] = t[2];
      }
      let body = blocks(it.lines);
      if (!loose && !it.loose) body = body.replace(/^<p>([\s\S]*?)<\/p>/, "$1"); // a tight list: no paragraph spacing
      return `<li${task ? ' class="task"' : ""}>${task}${body}</li>`;
    })
    .join("");
  out.push(`<${tag}${start}${tasks ? ' class="tasks"' : ""}>${html}</${tag}>`);
  return i;
}

// mdRender: Markdown → safe HTML for display. Should the renderer fail on
// some input, the text is shown as it is rather than nothing (or an error
// in place of a whole view).
// dropComments: HTML comments are hidden, as Markdown viewers hide them
// (a knowledge page's markers, <!-- kb: … -->, among them); those in code
// blocks are code and stay
export function dropComments(lines) {
  const out = [];
  let fence = false,
    open = false;
  for (const l of lines) {
    if (!open && /^\s*(```|~~~)/.test(l)) fence = !fence;
    if (fence) {
      out.push(l);
      continue;
    }
    let t = l;
    if (open) {
      const end = t.indexOf("-->");
      if (end < 0) continue;
      t = t.slice(end + 3);
      open = false;
    }
    t = t.replace(/<!--[\s\S]*?-->/g, "");
    const start = t.indexOf("<!--");
    if (start >= 0) {
      t = t.slice(0, start);
      open = true;
    }
    // a line that held only a comment goes, not leaving a blank that
    // would end a table or a list
    if (t.trim() === "" && l.trim() !== "") continue;
    out.push(t);
  }
  return out;
}

// frontMatter: a knowledge entry's "---" metadata block (its id, type,
// owner, tags…) shown as a table of its fields rather than as a rule and
// run-on text: the one a page starts with, and each one after it when the
// text holds several entries (a block of "field: value" lines with a type
// or a title)
function frontMatter(lines) {
  const out = [];
  let fence = false;
  for (let i = 0; i < lines.length; i++) {
    const t = lines[i].trim();
    if (/^(```|~~~)/.test(t)) fence = !fence;
    if (fence || t !== "---") {
      out.push(lines[i]);
      continue;
    }
    let end = -1;
    for (let j = i + 1; j < lines.length && j < i + 60; j++)
      if (lines[j].trim() === "---") {
        end = j;
        break;
      }
    const fields = end > i + 1 ? lines.slice(i + 1, end) : [];
    const ok =
      fields.length > 0 &&
      fields.every((l) => /^[A-Za-z_][\w-]*:(\s|$)/.test(l)) &&
      (i === 0 || fields.some((l) => /^(type|title):\s*\S/.test(l)));
    if (!ok) {
      out.push(lines[i]);
      continue;
    }
    const rows = [];
    for (const l of fields) {
      const m = l.match(/^([A-Za-z_][\w-]*):\s*(.*)$/);
      const v = m[2].replace(/^\[(.*)\]$/, "$1").replace(/^["'](.*)["']$/, "$1");
      if (v) rows.push(`| ${m[1].replace(/_/g, " ")} | ${v.replace(/\|/g, "\\|")} |`);
    }
    if (out.length && out[out.length - 1].trim() !== "") out.push("");
    out.push("| Field | Value |", "|---|---|", ...rows, "");
    i = end;
  }
  return out;
}

export function mdRender(md = "") {
  const text = String(md ?? "");
  try {
    return blocks(
      dropComments(
        frontMatter(
          text
            .replace(/\r\n?/g, "\n")
            .replace(/^\ufeff/, "")
            .split("\n"),
        ),
      ),
    );
  } catch (e) {
    console.warn("markdown: shown as plain text:", e);
    return `<pre class="md-plain">${esc(text)}</pre>`;
  }
}
