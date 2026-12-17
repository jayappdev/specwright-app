// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// A condensed page's sections in the browser preview, as the Go backend
// reads and writes them (internal/core/kbsections.go): a section is a
// "##" topic with its parts; its kind, type, summary and keywords live in
// a marker under its heading, which you edit as fields; a change rewrites
// the page's "On this page" index.
import { clone, now } from "./util.js";

const HEADING = /^(#{1,6})\s+(.+?)\s*#*\s*$/;
const MARKER = /^\s*<!--\s*kb:\s*([a-z]+)(?:\s+([a-z-]+))?\s*((?:\|[^|>]*)*)-->\s*$/;
const INDEX = /\n?<!-- kb-index -->[\s\S]*?<!-- \/kb-index -->\n?/;

const anchor = (t) =>
  String(t)
    .toLowerCase()
    .trim()
    .replace(/[ -]/g, "-")
    .replace(/[^a-z0-9_\-\u0080-\uffff]/g, "");
const stamp = (s) => {
  let h = 0;
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0;
  return (h >>> 0).toString(16);
};
const isFence = (l) => l.trim().startsWith("```");

function splitPage(md) {
  const lines = md.split("\n");
  let level = 7,
    fence = false;
  for (const l of lines) {
    if (isFence(l)) fence = !fence;
    const m = !fence && HEADING.exec(l);
    if (m && m[1].length > 1) level = Math.min(level, m[1].length);
  }
  if (level === 7) return { head: md.trimEnd(), secs: [], level: 0 };
  const secs = [];
  let head = [],
    cur = null;
  fence = false;
  for (const l of lines) {
    if (isFence(l)) fence = !fence;
    const m = !fence && HEADING.exec(l);
    if (m && m[1].length > 1 && m[1].length <= level) {
      if (cur) secs.push(cur.join("\n").trimEnd());
      cur = [];
    }
    (cur || head).push(l);
  }
  if (cur) secs.push(cur.join("\n").trimEnd());
  return { head: head.join("\n").trimEnd(), secs, level };
}

const fields = (s) =>
  Object.fromEntries(
    String(s || "")
      .split("|")
      .map((p) => p.split(":"))
      .filter((p) => p.length > 1)
      .map(([k, ...v]) => [k.trim().toLowerCase(), v.join(":").trim()]),
  );

function parseSection(sec, level) {
  const lines = sec.split("\n");
  const m = HEADING.exec(lines[0]) || [];
  const out = { title: m[2] || "", level: m[1]?.length || level, stamp: stamp(sec), kind: "", type: "" };
  out.anchor = anchor(out.title);
  const subs = {},
    body = [];
  let own = false,
    seen = false,
    prev = "",
    fence = false;
  for (const l of lines.slice(1)) {
    if (isFence(l)) fence = !fence;
    const mk = !fence && MARKER.exec(l);
    if (mk && !own && !seen) {
      own = true;
      const f = fields(mk[3]);
      Object.assign(out, {
        kind: mk[1],
        type: mk[2] || "",
        summary: f.summary || "",
        keywords: (f.keywords || "")
          .split(/[,;]/)
          .map((w) => w.trim())
          .filter(Boolean),
      });
      continue;
    }
    if (mk && prev) {
      subs[prev] = l.trim();
      continue;
    }
    const h = !fence && HEADING.exec(l);
    if (h) (prev = h[2]), (seen = true);
    else if (l.trim()) (prev = ""), (seen = true);
    body.push(l);
  }
  if (!out.kind) Object.assign(out, { kind: "business", type: "concept", guessed: true });
  out.body = body.join("\n").replace(/^\n+|\n+$/g, "");
  return { sec: out, subs };
}

const clean = (s) =>
  String(s || "")
    .replace(/\|/g, "/")
    .replace(/-->/g, "—")
    .replace(/\n/g, " ")
    .trim();
const marker = (c) =>
  `<!-- kb: ${c.kind} ${c.type}` +
  (c.summary ? ` | summary: ${clean(c.summary)}` : "") +
  (c.keywords?.length ? ` | keywords: ${clean(c.keywords.join(", "))}` : "") +
  " -->";

function compose(e, level, subs = {}) {
  const out = ["#".repeat(level) + " " + e.title.trim(), marker(e)];
  const lines = String(e.body || "")
    .replace(/^\n+|\n+$/g, "")
    .split("\n");
  if (lines[0]?.trim()) out.push("");
  let fence = false;
  lines.forEach((l, i) => {
    if (isFence(l)) fence = !fence;
    out.push(l);
    const h = !fence && HEADING.exec(l);
    if (h && subs[h[2]] && !MARKER.test(lines[i + 1] || "")) out.push(subs[h[2]]);
  });
  return out.join("\n").trimEnd();
}

const KIND = { business: "Business", technical: "Technical" };
const cell = (s) =>
  String(s || "")
    .replace(/\|/g, "\\|")
    .replace(/\n/g, " ")
    .trim();

// withIndex: the page's own index again (kbskill.WithIndex)
function withIndex(d, head, secs, level) {
  const rows = [],
    n = { business: 0, technical: 0 };
  for (const s of secs) {
    const { sec } = parseSection(s, level);
    n[sec.kind] = (n[sec.kind] || 0) + 1;
    rows.push(
      `| [${cell(sec.title)}](#${sec.anchor}) | ${KIND[sec.kind] || ""} | ${sec.type} | ${cell(sec.summary)} | ${cell((sec.keywords || []).join(", "))} |`,
    );
  }
  const holds =
    n.business && n.technical
      ? "Business and technical"
      : n.technical
        ? "Technical"
        : n.business
          ? "Business"
          : "";
  const index =
    `<!-- kb-index -->\n| Page property | Value |\n|---|---|\n| Condensed from | ${d.doc || d.name} |\n` +
    (holds ? `| Holds | ${holds} |\n` : "") +
    `| Sections | ${n.business} business, ${n.technical} technical |\n\n` +
    (rows.length
      ? `**On this page**\n\n| Section | Kind | Type | Summary | Keywords |\n|---|---|---|---|---|\n${rows.join("\n")}\n`
      : "") +
    "<!-- /kb-index -->";
  const title = /^# /.test(head.trim())
    ? head.trim()
    : `# ${d.title.split(" › ").pop()}\n\n${head.trim()}`.trim();
  return [title, index, ...secs].join("\n\n") + "\n";
}

// the page as you edit it whole: no markers (they stay by title)
const stripMarkers = (md) =>
  md
    .split("\n")
    .filter((l) => !MARKER.test(l))
    .join("\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
const key = (t) => String(t).toLowerCase().split(/\s+/).filter(Boolean).join(" ");
function markersOf(md) {
  const out = {};
  let head = "",
    fence = false;
  for (const l of String(md).split("\n")) {
    if (isFence(l)) {
      (fence = !fence), (head = "");
      continue;
    }
    if (fence) continue;
    const h = HEADING.exec(l);
    if (h) {
      head = key(h[2]);
      continue;
    }
    if (!l.trim()) continue;
    if (head && MARKER.test(l) && !(head in out)) out[head] = l.trim();
    head = "";
  }
  return out;
}
function putMarkers(md, marks) {
  const lines = md.split("\n"),
    out = [];
  let fence = false;
  lines.forEach((l, i) => {
    out.push(l);
    if (isFence(l)) return void (fence = !fence);
    const h = !fence && HEADING.exec(l);
    if (!h || h[1].length < 2 || !marks[key(h[2])]) return;
    const next = lines.slice(i + 1).find((n) => n.trim()) || "";
    if (!MARKER.test(next)) out.push(marks[key(h[2])]);
  });
  return out.join("\n");
}

export function kbSectionMethods(db, persist, wait) {
  const page = (id, name) => {
    const st = (db.condense || {})[id];
    if (st?.running)
      throw new Error("the knowledge base is being condensed: change its sections once that is done");
    const d = (st?.docs || []).find((x) => x.name === name && x.file);
    if (!d) throw new Error(name + " is not condensed yet");
    return { st, d, ...splitPage((db.files[d.file] || "").replace(INDEX, "\n")) };
  };
  const list = (id, name) => {
    const docs = ((db.condense || {})[id]?.docs || []).filter(
      (d) => (d.name === name || d.doc === name) && d.file,
    );
    if (!docs.length) throw new Error(name + " is not condensed yet");
    return docs.flatMap((d) => {
      const { secs, level } = splitPage((db.files[d.file] || "").replace(INDEX, "\n"));
      return secs.map((s, index) => ({
        ...parseSection(s, level).sec,
        doc: d.name,
        part: d.doc ? d.title.split(" › ").slice(1).join(" › ") : "",
        index,
      }));
    });
  };
  // a page as it is now, before it changes (kbversions.go)
  const keep = (d, why) => {
    const text = db.files[d.file] || "";
    if (!text.trim()) return;
    const vs = ((db.kbVersions ||= {})[d.file] ||= []);
    if (vs.length && vs[0].text === text) return;
    const at = now();
    const { secs, level } = splitPage(text.replace(INDEX, "\n"));
    vs.unshift({
      id: `${at.replace(/\D/g, "")}${vs.length}-${why}`,
      at,
      why,
      size: text.length,
      sections: secs.map((s) => parseSection(s, level).sec.title),
      text,
    });
    vs.splice(30);
  };
  const versionsOf = (id, name) => {
    const d = ((db.condense || {})[id]?.docs || []).find((x) => x.name === name && x.file);
    if (!d) throw new Error(name + " is not condensed");
    return { d, vs: (db.kbVersions || {})[d.file] || [] };
  };
  const change = (id, name, index, st, fn) => {
    const p = page(id, name);
    keep(p.d, "edit");
    if (index !== -1 && (index < 0 || index >= p.secs.length || stamp(p.secs[index]) !== st))
      throw new Error("this section changed since you opened it: open it again");
    const secs = fn(p.secs, p.level);
    db.files[p.d.file] = withIndex(p.d, p.head, secs, p.level || 2);
    p.d.edited = now();
    p.d.size = db.files[p.d.file].length;
    persist();
    return clone(list(id, p.d.doc || p.d.name));
  };
  const check = (e) => {
    if (!String(e.title || "").trim()) throw new Error("give the section a title");
    if (!["business", "technical"].includes(e.kind))
      throw new Error("choose whether the section is business or technical");
  };
  return {
    async KBSections(id, name) {
      return clone(list(id, name));
    },
    async SaveKBSection(e) {
      check(e);
      return change(e.kb, e.doc, e.index, e.stamp, (secs, level) => {
        if (e.index === -1) {
          const at = Number.isInteger(e.at) && e.at >= 0 && e.at < secs.length ? e.at : secs.length;
          return [...secs.slice(0, at), compose(e, level || 2), ...secs.slice(at)];
        }
        const { subs } = parseSection(secs[e.index], level);
        secs[e.index] = compose(e, level, subs);
        return secs;
      });
    },
    async RemoveKBSection(id, doc, index, st) {
      if (index < 0) throw new Error("choose the section to remove");
      return change(id, doc, index, st, (secs) => secs.filter((_, i) => i !== index));
    },
    async MoveKBSection(id, doc, index, st, to) {
      if (index < 0) throw new Error("choose the section to move");
      return change(id, doc, index, st, (secs) => {
        if (to < 0 || to >= secs.length)
          throw new Error("it cannot move further: it is already first or last in its page");
        const [s] = secs.splice(index, 1);
        secs.splice(to, 0, s);
        return secs;
      });
    },
    async KBPage(id, doc) {
      const p = page(id, doc);
      const md = [p.head, ...p.secs].join("\n\n");
      return {
        doc,
        part: p.d.doc ? p.d.title.split(" › ").slice(1).join(" › ") : "",
        text: stripMarkers(md),
        stamp: stamp(md),
      };
    },
    async SaveKBPage(e) {
      if (!String(e.text || "").trim())
        throw new Error("the page is empty: remove its sections one by one instead, or condense it again");
      const p = page(e.kb, e.doc);
      const md = [p.head, ...p.secs].join("\n\n");
      if (stamp(md) !== e.stamp) throw new Error("the page changed since you opened it: open it again");
      const marks = { ...markersOf(md), ...markersOf(e.from || "") };
      const text = putMarkers(String(e.text).replace(/\r\n/g, "\n"), marks);
      const sp = splitPage(text);
      if (!sp.secs.length)
        throw new Error("the page needs at least one section: start each with a ## heading");
      keep(p.d, "edit");
      db.files[p.d.file] = withIndex(p.d, sp.head, sp.secs, sp.level || 2);
      p.d.edited = now();
      p.d.size = db.files[p.d.file].length;
      persist();
      return clone(list(e.kb, p.d.doc || p.d.name));
    },
    async ResectionKBPage(id, doc, note) {
      const p = page(id, doc);
      const md = [p.head, ...p.secs].join("\n\n");
      await wait(1500);
      // the preview's "AI": each ### part becomes a section of its own
      const secs = [];
      for (const s of p.secs) {
        const { sec } = parseSection(s, p.level);
        const [top, ...parts] = sec.body.split(/\n(?=### )/);
        secs.push(compose({ ...sec, body: top }, 2));
        for (const part of parts) {
          const [h, ...rest] = part.split("\n");
          const t = h.replace(/^#+\s*/, "");
          secs.push(
            compose({ title: t, kind: sec.kind, type: sec.type, summary: "", body: rest.join("\n") }, 2),
          );
        }
      }
      const from = [p.head, ...secs].join("\n\n");
      return {
        doc,
        text: stripMarkers(from),
        from,
        stamp: stamp(md),
        sections: secs.map((s, index) => ({ ...parseSection(s, 2).sec, doc, index })),
        lost: String(note || "").includes("shorter") ? ["02:00"] : [],
      };
    },
    async KBPageVersions(id, doc) {
      return clone(versionsOf(id, doc).vs.map(({ text, ...v }) => v));
    },
    async KBPageVersionText(id, doc, vid) {
      const v = versionsOf(id, doc).vs.find((x) => x.id === vid);
      if (!v) throw new Error("that version is no longer kept");
      return clone({ ...v, text: stripMarkers(v.text.replace(INDEX, "\n")) });
    },
    async RestoreKBPage(id, doc, vid) {
      const { d, vs } = versionsOf(id, doc);
      const v = vs.find((x) => x.id === vid);
      if (!v) throw new Error("that version is no longer kept");
      keep(d, "restore");
      db.files[d.file] = v.text;
      d.edited = now();
      d.size = v.text.length;
      persist();
      return clone(list(id, d.doc || d.name));
    },
    async RedoKBSection(id, doc, index, st, note, draft) {
      const p = page(id, doc);
      if (index < 0 || index >= p.secs.length || stamp(p.secs[index]) !== st)
        throw new Error("this section changed since you opened it: open it again");
      const { sec } = parseSection(String(draft || "").trim() || p.secs[index], p.level || 2);
      await wait(1200);
      const extra = String(note || "").trim();
      const r = {
        section: {
          ...sec,
          doc,
          index,
          stamp: st,
          summary: sec.summary || "What the original says about " + sec.title.toLowerCase() + ".",
          body:
            sec.body.replace(/\s+$/, "") +
            "\n- Written again from the original" +
            (extra ? `: ${extra}` : "") +
            ".",
        },
        lost: index === 0 ? ["FIN-7"] : [],
      };
      r.draft = compose(r.section, p.level || 2);
      return r;
    },
  };
}

// sampleKnowledge: a condensed knowledge base in the browser preview
// (window.__mockKnowledge()), to try the section cards without condensing
export function sampleKnowledge(db, persist) {
  const id = "policy";
  const src = "docs/policy/refunds.md";
  db.files[src] =
    "# Refunds\n\nOpened items may be returned within 30 days. Refunds over 500 EUR need finance (rule FIN-7).\n\nThe refund job runs `refund --order <id>` nightly at 02:00.\n";
  const file = `.codegen/knowledge/condensed/${id}/docs/docs-policy-refunds-md.md`;
  const d = { name: src, title: "Refunds", doc: "" };
  const secs = [
    "## Returns\n<!-- kb: business rule | summary: Which items come back, and when | keywords: return, refund, RMA -->\n\n- Opened items: within **30 days**.\n- Over **500 EUR**: finance approves (rule FIN-7).\n\n### Exceptions\n<!-- kb: business rule | summary: What is excluded -->\n\n- Gift cards are not refunded.",
    "## Refund job\n<!-- kb: technical runbook | summary: The nightly job that pays refunds | keywords: cron, batch -->\n\n1. Runs nightly at 02:00.\n2. Calls:\n\n```sh\nrefund --order <id>\n```",
    "## Who to ask\n\nFinance owns refunds over the limit; support owns the rest.",
  ];
  db.files[file] = withIndex(d, "# Refunds", secs, 2);
  db.kbs ||= [];
  if (!db.kbs.some((k) => k.id === id))
    db.kbs.push({
      id,
      name: "Refund policy",
      sources: [{ kind: "folder", value: "docs/policy" }],
      stats: { documents: 1, passages: 4, tables: 0, bytes: db.files[src].length },
      indexed: now(),
      use: "condensed",
    });
  db.condense ||= {};
  db.condense[id] = {
    kb: id,
    docs: [
      {
        ...d,
        file,
        bytes: db.files[src].length,
        size: db.files[file].length,
        at: now(),
        format: 2,
        original: db.files[src],
      },
    ],
    summary: "## Topics\n- Refunds",
  };
  persist();
  return id;
}
