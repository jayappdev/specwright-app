// The Flow designer's palette: step types and tools to drag onto the canvas.
import { toolRef } from "../../lib/flowNames.js";
import { S, update, featureOn } from "../../store.js";
import { Icon } from "../../ui.jsx";
import { ToolIcon } from "../../ToolTile.jsx";
import { openFlowGuide } from "../FlowGuide.jsx";
import {
  STEP_TYPES,
  StepIcon,
  addNode,
  builtinTools,
  fl,
  projectTools,
  togglePane,
  palRail,
} from "./model.jsx";
import { groupByCategory } from "../../lib/toolCategories.js";
import { loadToolCats } from "../tools/Finder.jsx";
import { useEffect } from "react";

// --- palette ---------------------------------------------------------------------------

// Visualization: a chart step (the built-in chart tool, as a tool step).
// steps made of a built-in tool, listed with the step types
const VIZ = [
  {
    type: "visualization",
    name: "Visualization",
    tool: "builtin:chart",
    title: "Chart",
    args: { type: "bar" },
    help: "A chart from rows: bar, line, pie, donut, area, scatter, heatmap, KPI tiles, gauges, bullets, sparklines; shown as a picture, Export PNG",
    keywords: "chart graph plot bar line pie donut area scatter heatmap png kpi gauge bullet sparkline tiles",
  },
  {
    type: "formattedtable",
    name: "Formatted table",
    tool: "builtin:table",
    title: "Table",
    args: {},
    help: "Rows as an HTML table: formats, sorting, totals, colours by thresholds, data bars, sparklines",
    keywords: "table grid report format currency percent totals conditional sparkline",
  },
  {
    type: "jsonreport",
    name: "JSON report",
    tool: "builtin:json_report",
    title: "Report",
    args: {},
    help: "Any JSON array as a report: a table or cards by its shape, nested fields and lists handled; saved as HTML and Markdown",
    keywords: "json report array records html markdown md table cards present pretty format list",
  },
  {
    type: "dashboard",
    name: "Dashboard",
    tool: "builtin:dashboard",
    title: "Dashboard",
    args: { columns: "2" },
    help: "Several charts, tables and notes on one page, saved as HTML",
    keywords: "dashboard report page panels html summary",
  },
  {
    type: "presentation",
    name: "Presentation",
    tool: "builtin:presentation",
    title: "Presentation",
    args: { style: "studio" },
    help: "A slide deck from slides or Markdown, in a style you pick: one HTML page to present, print or share",
    keywords: "presentation slides deck slideshow pitch html present keynote powerpoint",
  },
  {
    type: "subflow",
    name: "Run a flow",
    tool: "builtin:run_flow",
    title: "Run a flow",
    args: {},
    help: "Another of this project's flows as one step: give its inputs, get its outputs",
    keywords: "flow subflow sub-flow reuse call nested building block",
  },
  {
    type: "humantask",
    name: "Human task",
    tool: "builtin:human_task",
    title: "Human task",
    args: { approval: "true" },
    help: "Wait for a named person to approve, reject or fill in a form, with a time limit and a default",
    keywords: "human task approval approve sign-off signoff form person manual gate review wait",
  },
];

export function Palette() {
  useEffect(() => {
    if (S.ws) loadToolCats();
  }, [S.ws?.root, projectTools().length]);
  const f = fl(),
    match = (t) => !f.q || (t.name + " " + t.desc).toLowerCase().includes(f.q.toLowerCase());
  const ts = projectTools().filter(match),
    bs = builtinTools().filter(match);
  const item = (spec, label, sub, icon) => (
    <div
      key={label}
      className="fl-pal-item"
      draggable
      title={sub}
      role="button"
      tabIndex={0}
      onDragStart={(e) => {
        e.dataTransfer.setData("application/x-flow-step", JSON.stringify(spec));
        e.dataTransfer.effectAllowed = "copy";
        // the rail folds back while dragging, out of the canvas's way
        const work = e.currentTarget.closest(".fl-work");
        setTimeout(() => work?.classList.add("pal-dragging"));
      }}
      onDragEnd={(e) => e.currentTarget.closest(".fl-work")?.classList.remove("pal-dragging")}
      onClick={() => addNode(spec)}
      onKeyDown={(e) => e.key === "Enter" && addNode(spec)}
    >
      {icon}
      <span>
        <b>{label}</b>
        <small>{sub}</small>
      </span>
    </div>
  );
  const rail = palRail();
  return (
    <aside className={"fl-palette" + (rail ? " rail" : "")} aria-label="Steps and tools">
      <div className="tree-folder fl-pal-head">
        Steps{" "}
        <button className="link" title="How each step works, with examples" onClick={() => openFlowGuide("")}>
          How to use them ↗
        </button>
        <button
          className="icon-btn fl-collapse"
          aria-pressed={!rail}
          aria-label={rail ? "Keep steps and tools open" : "Fold steps and tools to icons"}
          title={
            rail
              ? "Keep steps and tools open (now they fold to icons and open when you point at them)"
              : "Fold steps and tools to icons; they open when you point at them"
          }
          onClick={() => togglePane("flows:pal:full")}
        >
          <Icon.panelL />
        </button>
      </div>
      <input
        className="fl-search"
        type="search"
        placeholder="Filter steps and tools"
        aria-label="Filter steps and tools"
        value={f.q}
        onChange={(e) => {
          f.q = e.target.value;
          update();
        }}
      />
      {[...STEP_TYPES.filter((t) => t.type !== "chat" || featureOn("chats")), ...VIZ]
        .filter(
          (s) =>
            !f.q ||
            (s.name + " " + s.help + " " + (s.keywords || "")).toLowerCase().includes(f.q.toLowerCase()),
        )
        .sort((a, b) => (a.type === "output") - (b.type === "output")) // Output stays last
        .map((s) =>
          s.tool
            ? item(
                { type: "tool", tool: s.tool, title: s.title, args: { ...s.args } },
                s.name,
                s.help,
                <StepIcon n={{ type: "tool", tool: s.tool }} tools={builtinTools()} size={30} />,
              )
            : item({ type: s.type }, s.name, s.help, <StepIcon n={{ type: s.type }} tools={[]} size={30} />),
        )}
      {groupByCategory([...ts, ...bs], S.toolCats, (t) => t.name).map(([c, list]) => (
        <div key={c.id} className="fl-pal-cat">
          <div className="tree-folder" title={c.desc}>
            {c.label} · {list.length}
          </div>
          {list.map((t) =>
            t.name.startsWith("builtin:")
              ? item(
                  { type: "tool", tool: t.name },
                  toolRef(t.name),
                  t.desc.replace(/^[^:]*:\s*/, ""),
                  <ToolIcon t={t} size={30} />,
                )
              : item({ type: "tool", tool: t.name }, t.name, t.desc, <ToolIcon t={t} size={30} />),
          )}
        </div>
      ))}
      {!projectTools().length && !f.q && (
        <p className="muted u-p-0-6">No project tools yet. Create one on the Tools screen.</p>
      )}
      {!!f.q &&
        !ts.length &&
        !bs.length &&
        ![...STEP_TYPES, ...VIZ].some((s) =>
          (s.name + " " + s.help + " " + (s.keywords || "")).toLowerCase().includes(f.q.toLowerCase()),
        ) && <p className="muted u-p-0-6">Nothing matches “{f.q}”.</p>}
      <p className="muted fl-pal-hint">Drag onto the canvas, or click to add after the selected step.</p>
    </aside>
  );
}
