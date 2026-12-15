// The Tools screen with nothing open: what tools are, a way to build one,
// and the tools by category (a card filters the list to that category).
import { S, update } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { CATEGORIES } from "../../lib/toolCategories.js";
import { EXAMPLES, newTool } from "./model.jsx";
import { filterCategory } from "./Finder.jsx";
import { builtinsVisible } from "../Builtins.jsx";
import { selectMcp, MCP_NEW } from "../McpServers.jsx";

const CAT_ICON = { connector: Icon.link, transformer: Icon.redo, knowledge: Icon.book, action: Icon.run };

export function ToolsHome({ exts }) {
  const cats = S.toolCats || {};
  // what the list shows: the project's tools, and the built-in ones when they are shown
  const count = (id) =>
    Object.entries(cats).filter(
      ([k, c]) => c.category === id && (!k.startsWith("builtin:") || builtinsVisible()),
    ).length;
  const start = (prompt) => {
    newTool(false);
    if (prompt) S.tb.prompt = prompt;
    update();
  };
  // with a few tools made, building one is a line, not the page's hero
  const slim = exts.length >= 3;
  return (
    <div className="tb-home">
      <header className="tb-home-head">
        <h1>Tools</h1>
        <p className="muted">
          Scripts, API calls and commands that the AI and your flows can run. {exts.length}, shared by every
          folder, plus the built-in ones.
        </p>
      </header>

      <section className={"tb-new-card" + (slim ? " slim" : "")}>
        <span className="tb-new-icon" aria-hidden="true">
          <Icon.tool />
        </span>
        <div className="tb-new-body">
          <h2>Build a new tool</h2>
          {!slim && (
            <p className="muted">
              Describe what it should do: the AI writes it, then you review it, test it and save it. Nothing
              runs until you approve it.
            </p>
          )}
          <div className="row-actions">
            <button className="btn primary" onClick={() => start("")}>
              <Icon.spark /> Describe it to the AI
            </button>
            <button className="btn secondary" onClick={() => newTool(true)}>
              <Icon.pencil /> Write it by hand
            </button>
            <button
              className="btn secondary"
              title="Use the tools of an MCP server program: Workflow Studio runs it, no agent loads MCP"
              onClick={() => selectMcp(MCP_NEW)}
            >
              <Icon.link /> Import an MCP server
            </button>
          </div>
          {!slim && (
            <div className="tb-examples">
              <span className="muted">Try</span>
              {EXAMPLES.slice(0, 3).map((e) => (
                <button key={e} className="fi-chip" onClick={() => start(e)}>
                  {e}
                </button>
              ))}
            </div>
          )}
        </div>
      </section>

      <h2 className="tb-home-h2">By category</h2>
      <div className="tb-cats">
        {CATEGORIES.map((c) => {
          const I = CAT_ICON[c.id] || Icon.tool;
          return (
            <button key={c.id} className="tb-cat" onClick={() => filterCategory(c.id)}>
              <span className="tb-cat-top">
                <span className="tb-cat-icon" aria-hidden="true">
                  <I />
                </span>
                <b>{c.label}</b>
                <span className="tb-cat-count">{count(c.id)}</span>
              </span>
              <span className="muted">{c.desc}</span>
            </button>
          );
        })}
      </div>
    </div>
  );
}
