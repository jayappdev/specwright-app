// Command palette (⌘K / Ctrl+K): go to any view, open or run a flow, start
// or open a chat, open a tool, knowledge base, skill, persona, past run or
// project file, make something new, open a Settings tab, or toggle the
// sidebar labels, by typing a few letters. What is not already in memory is
// loaded when the palette opens (openPalette); project files are offered
// only once two letters are typed, after everything else. ⌘1…⌘9 go straight to the
// views in sidebar order. Both are ignored while another dialog is open.
import { useEffect, useMemo, useRef, useState } from "react";
import { backend } from "./api/backend.js";
import { S, update, featureOn } from "./store.js";
import { register, listShortcuts } from "./shortcuts.js";

let commands = () => [];
// views: [{ id, label, group }] in sidebar order, from App
export function useCommandPalette(views, toggleRail) {
  commands = () => {
    const out = views.map((v, k) => ({
      id: "view:" + v.id,
      label: v.label,
      hint: v.group + (k < 9 ? ` · ⌘${k + 1}` : ""),
      run: () => {
        S.view = v.id;
        update();
      },
    }));
    // actions: make something new (the + New menu's)
    const go = (view) => {
      S.view = view;
      update();
    };
    // what this build has (store featureOn): the others are not offered
    const keep = (x) => !x.feature || featureOn(x.feature);
    out.push(
      ...[
        {
          id: "new:flow",
          label: "New flow",
          hint: "Create · ⌘N",
          run: () => import("./views/Flows.jsx").then((m) => m.createFlow()),
        },
        {
          id: "new:flow-ai",
          feature: "aidesigner",
          label: "New flow with AI",
          hint: "Create",
          run: () => {
            go("flows");
            import("./views/flows/FlowWizard.jsx").then((m) => m.openWizard());
          },
        },
        {
          id: "new:tool",
          label: "New tool",
          hint: "Create",
          run: () => import("./views/Tools.jsx").then((m) => m.newTool(false)),
        },
        {
          id: "new:prompt",
          feature: "askai",
          label: "Ask AI (new conversation)",
          hint: "Create",
          run: () => {
            if (S.pg) Object.assign(S.pg, { sel: "", prompt: "" });
            go("playground");
          },
        },
      ].filter(keep),
    );
    for (const f of S.cmdFlows || []) {
      out.push({
        id: "flow:" + f.id,
        label: "Open flow: " + f.name,
        hint: "Flows › Designer",
        run: () => import("./views/Flows.jsx").then((m) => m.openFlowInDesigner(f.id)),
      });
      if (f.chat && !featureOn("chats")) continue;
      out.push({
        id: "run:" + f.id,
        label: (f.chat ? "Start chat with: " : "Run flow: ") + f.name,
        hint: "Flows › Runs",
        run: () => import("./views/FlowRun.jsx").then((m) => m.openFlowRunner(f.id)),
      });
    }
    for (const c of featureOn("chats") ? S.cmdChats || [] : []) {
      if (c.archived) continue;
      out.push({
        id: "chat:" + c.flow + "/" + c.id,
        label: "Open chat: " + (c.title || "New session"),
        hint: "Chats · " + (c.flowName || c.flow),
        run: () => import("./views/Chats.jsx").then((m) => m.openChatSession(c.flow, c.id)),
      });
    }
    // the Library and Activity: what is loaded when the palette opens
    const more = S.cmdMore || {};
    for (const t of S.ws?.extensions || [])
      out.push({
        id: "tool:" + t.name,
        label: "Open tool: " + t.name,
        hint: "Library › Tools",
        run: () => import("./views/tools/model.jsx").then((m) => m.openTool(t)),
      });
    for (const kb of featureOn("knowledge") ? more.kbs || [] : [])
      out.push({
        id: "kb:" + kb.id,
        label: "Open knowledge base: " + (kb.name || kb.id),
        hint: "Library › Knowledge",
        run: () => {
          go("knowledge");
          import("./views/KBView.jsx").then((m) => m.openKBView(kb.id));
        },
      });
    for (const l of more.skills || [])
      out.push({
        id: "skill:" + l.scope + ":" + l.id,
        label: "Open skill: " + l.name,
        hint: "Library › Skills" + (l.scope === "global" ? " · corporate" : ""),
        run: () => {
          go("skills");
          if (l.scope === "project")
            import("./views/LibraryEditor.jsx").then((m) => m.openLibraryEditor("project", "skill", l));
        },
      });
    for (const x of more.personas || [])
      out.push({
        id: "persona:" + x.id,
        label: "Open persona: " + x.name,
        hint: "Library › Personas",
        run: () => import("./views/Personas.jsx").then((m) => m.openPersona(x.id)),
      });
    for (const r of more.runs || [])
      out.push({
        id: "hrun:" + r.id,
        label: "Open run: " + (r.title || r.ask || r.workflow || r.step || r.id),
        hint: "Activity › History · " + (r.started ? new Date(r.started).toLocaleDateString() : ""),
        run: () => import("./views/History.jsx").then((m) => m.openHistoryRun(r.id)),
      });
    for (const [tab, name] of [
      ["appearance", "Appearance"],
      ["agent", "Agent and model"],
      ["runs", "Runs"],
      ["network", "Network and packages"],
      ["secrets", "Secrets"],
      ["approvals", "Approvals"],
      ["folder", "This folder"],
    ])
      out.push({
        id: "settings:" + tab,
        label: "Settings: " + name,
        hint: "Settings",
        run: () => import("./views/Appearance.jsx").then((m) => m.openSettings(tab)),
      });
    // windows (windows.js): one folder each
    out.push(
      {
        id: "win:new",
        label: "New window",
        hint: "Window · ⇧⌘N",
        run: () => import("./windows.js").then((m) => m.newWindow("")),
      },
      {
        id: "win:open",
        label: "Open folder…",
        hint: "Window · ⌘O",
        run: () => import("./windows.js").then((m) => m.chooseFolder(false)),
      },
      {
        id: "win:open-new",
        label: "Open folder in new window…",
        hint: "Window · ⇧⌘O",
        run: () => import("./windows.js").then((m) => m.chooseFolder(true)),
      },
    );
    for (const r of (S.recent || []).filter((x) => x !== S.ws?.root).slice(0, 5))
      out.push({
        id: "win:recent:" + r,
        label: "Open in new window: " + r.split(/[\\/]/).pop(),
        hint: r,
        run: () => import("./windows.js").then((m) => m.newWindow(r)),
      });
    out.push({
      id: "keys",
      label: "Keyboard shortcuts",
      hint: "Help · ?",
      run: () => import("./KeysSheet.jsx").then((m) => m.openKeysSheet()),
    });
    out.push({
      id: "rail",
      label: S.railOpen ? "Hide sidebar labels" : "Show sidebar labels",
      hint: "Sidebar",
      run: toggleRail,
    });
    // keyboard shortcuts, found by typing e.g. "shortcut" or "save"
    const viewName = Object.fromEntries(views.map((v) => [v.id, v.label]));
    for (const s of listShortcuts())
      out.push({
        id: "key:" + s.scope + s.label,
        label: "Shortcut: " + s.label,
        hint: s.keys + " · " + (viewName[s.scope] || "anywhere"),
        run: () => {},
      });
    return out;
  };
  useEffect(() => {
    const offs = [
      register({
        id: "palette",
        scope: "global",
        keys: ["mod+k"],
        inFields: true,
        label: "Search views, flows, chats, tools, runs, files and actions",
        run: (e) => {
          e.preventDefault();
          openPalette();
        },
      }),
      register({
        id: "go-view",
        scope: "global",
        keys: [1, 2, 3, 4, 5, 6, 7, 8, 9].map((n) => "mod+" + n),
        inFields: true,
        help: [["mod+1", "Go to a view in sidebar order (⌘1 … ⌘9)"]],
        run: (e) => {
          const v = views[+e.key - 1];
          if (!v || !S.setup.done) return false;
          e.preventDefault();
          S.view = v.id;
          update();
        },
      }),
    ];
    return () => offs.forEach((off) => off());
  }, [views]);
}

// project files: matched only once the search has two letters, and listed
// after everything else
export function fileCommands(files, q) {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  if (q.trim().length < 2) return [];
  return (files || [])
    .filter((f) => words.every((w) => f.toLowerCase().includes(w)))
    .slice(0, 20)
    .map((f) => ({
      id: "file:" + f,
      label: "Open file: " + f.split("/").pop(),
      hint: "Library › Files · " + f,
      run: () => import("./views/Files.jsx").then((m) => m.openProjectFile(f)),
    }));
}

export function openPalette() {
  S.palette = { q: "" };
  update();
  if (S.ws)
    Promise.all([
      backend.Flows().catch(() => []),
      featureOn("chats") ? backend.ChatSessions("").catch(() => []) : [],
    ]).then(([fl, ch]) => {
      S.cmdFlows = fl || [];
      S.cmdChats = ch || [];
      update();
    });
  // the rest, as it comes: each list on its own, so a slow one holds none back
  const more = (S.cmdMore = { ...S.cmdMore });
  const load = (k, p) =>
    p
      .then((v) => {
        more[k] = v || [];
        S.cmdMore = { ...more };
        update();
      })
      .catch(() => {});
  load("runs", backend.AllRuns(200));
  if (!S.ws) return;
  load("kbs", backend.KnowledgeBases());
  load("personas", backend.Personas());
  load(
    "skills",
    backend.Libraries().then((l) => (l || []).filter((x) => x.kind === "skill")),
  );
  load("files", backend.ListFiles());
}

export function CommandPalette() {
  const p = S.palette,
    [q, setQ] = useState(""),
    [k, setK] = useState(0),
    list = useRef(null);
  useEffect(() => {
    setQ("");
    setK(0);
  }, [!!p]);
  const items = useMemo(() => {
    if (!p) return [];
    const words = q.toLowerCase().split(/\s+/).filter(Boolean);
    const found = commands()
      .filter((c) => words.every((w) => (c.label + " " + c.hint).toLowerCase().includes(w)))
      .slice(0, 40);
    return [...found, ...fileCommands(S.cmdMore?.files, q)].slice(0, 50);
  }, [p, q, S.cmdFlows, S.cmdChats, S.cmdMore]);
  useEffect(() => {
    list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" });
  }, [k]);
  if (!p) return null;
  const close = () => {
    S.palette = null;
    update();
  };
  const go = (c) => {
    close();
    c?.run();
  };
  const key = (e) => {
    if (e.key === "Escape") {
      e.preventDefault();
      close();
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      setK((k + 1) % Math.max(1, items.length));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setK((k - 1 + items.length) % Math.max(1, items.length));
    } else if (e.key === "Enter") {
      e.preventDefault();
      go(items[k]);
    }
  };
  return (
    <div
      className="modal-scrim cmd-scrim"
      role="presentation"
      onMouseDown={(e) => e.target === e.currentTarget && close()}
    >
      <div className="cmd" role="dialog" aria-modal="true" aria-label="Command palette">
        <input
          autoFocus
          className="cmd-input"
          role="combobox"
          aria-expanded="true"
          aria-controls="cmd-list"
          aria-activedescendant={items[k] ? "cmd-" + k : undefined}
          placeholder="Go anywhere, open a flow, chat, tool, run or file, or make something new…"
          value={q}
          onChange={(e) => {
            setQ(e.target.value);
            setK(0);
          }}
          onKeyDown={key}
        />
        <ul id="cmd-list" className="cmd-list" role="listbox" ref={list}>
          {items.map((c, i) => (
            <li
              key={c.id}
              id={"cmd-" + i}
              role="option"
              aria-selected={i === k}
              className={i === k ? "on" : ""}
              onMouseEnter={() => setK(i)}
              onMouseDown={(e) => {
                e.preventDefault();
                go(c);
              }}
            >
              <span>{c.label}</span>
              <small className="muted" title={c.hint}>
                <bdi dir="ltr">{c.hint}</bdi>
              </small>
            </li>
          ))}
          {!items.length && <li className="muted cmd-empty">Nothing matches “{q}”.</li>}
        </ul>
        <div className="cmd-foot muted">↑↓ to choose · Enter to open · Esc to close · ⌘1…⌘9 go to a view</div>
      </div>
    </div>
  );
}
