import { registerPlace } from "../navigation.js";
import { ToolTester } from "./tools/ToolTester.jsx";
import { ToolGuideEditor } from "./tools/ToolGuide.jsx";
import { useEffect } from "react";
import { ShareMenu, exportTools } from "./tools/Share.jsx";
import { Pane } from "../Pane.jsx";
import { HideListButton, ListRail, listHidden } from "../components/ListPane.jsx";
import { loadLayout } from "../listLayout.jsx";
import { S, update } from "../store.js";
import { Icon, ListHead } from "../ui.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { BuiltinList, BuiltinView, builtinsVisible } from "./Builtins.jsx";
import { CopilotExtList, CopilotExtView, CopilotToolReview } from "./CopilotExts.jsx";
import { McpServerList, McpServerView, McpToolReview } from "./McpServers.jsx";
import { ToolTile, ToolGrid } from "../ToolTile.jsx";
import { ManagedBanner } from "./tools/Cards.jsx";
import { ToolsHome } from "./tools/ToolsHome.jsx";
import { confirmDialog } from "../Dialog.jsx";
import {
  FoundTools,
  ToolFinder,
  ToolTagsBar,
  finding,
  loadToolCats,
  loadToolTags,
  withTags,
} from "./tools/Finder.jsx";
import { tbDefaults, STAGES, newTool, openTool } from "./tools/model.jsx";

// leave the new tool being built (asking first when there is work in it)
async function leaveBuilding() {
  const tb = S.tb;
  if (
    (tb?.draft || (tb?.prompt || "").trim()) &&
    !(await confirmDialog("Leave this new tool? What you described and the draft are not kept.", {
      ok: "Leave",
      danger: true,
    }))
  )
    return;
  S.tb = tbDefaults();
  update();
}
import { DescribeStage } from "./tools/DescribeStage.jsx";
import { ReviewStage } from "./tools/ReviewStage.jsx";
import { TestTabs, AITestStage } from "./tools/TestStage.jsx";
import { CopilotSaveStage, PublishStage, SaveStage } from "./tools/SaveStage.jsx";
import { UseInSpec } from "../components/UseInSpec.jsx";
// what other screens open through this view (some by a dynamic import)
export { newTool, openTool, archiveTool } from "./tools/model.jsx";

export function Tools() {
  useEffect(() => {
    loadToolTags();
  }, [S.toolTags === null]);
  useEffect(() => {
    loadLayout();
  }, [S.ws?.root]);
  useEffect(() => {
    if (S.ws) loadToolCats();
  }, [S.ws?.root, (S.ws?.extensions || []).map((e) => e.name + e.desc).join("|")]);
  if (!S.ws) return <NeedWorkspace what="tools" />;
  if (!S.tb) S.tb = tbDefaults();
  const tb = S.tb,
    d = tb.draft,
    si = STAGES.findIndex(([id]) => id === tb.stage),
    exts = S.ws.extensions || [];
  const reach = (k) =>
    tb.ro
      ? (k === 1 || k === 2) && d
      : k === 0 ||
        (k <= 2 && d) ||
        // an imported tool ("needs approval") can be approved after reading it, without a test
        (k === 3 &&
          d &&
          (d.kind === "npm" || d.status === "needs approval" || tb.direct || (tb.test && !tb.test.running)));
  const set = (k, v) => {
    tb[k] = v;
    update();
  };
  const setD = (k, v) => {
    d[k] = v;
    update();
  };
  const other = S.cx?.sel || (S.bt?.sel && builtinsVisible());
  // building a new tool: the list steps aside; nothing open: the Tools home
  const building = !tb.editing && tb.building && !other;
  const home = !tb.editing && !tb.building && !other;
  // only secrets with no way to get a value block a test; "ask" ones prompt
  const missing = (d?.secrets || []).filter((s) => !s.optional && S.secretInfo[s.name]?.via === "missing");
  let body = null;

  if (tb.stage === "describe") {
    body = <DescribeStage tb={tb} set={set} />;
  } else if (tb.stage === "review" && d && d.kind === "copilot") {
    body = <CopilotToolReview d={d} onNext={() => set("stage", "test")} />;
  } else if ((tb.stage === "review" || tb.stage === "save") && d && d.kind === "mcp") {
    body = <McpToolReview d={d} onNext={() => set("stage", "test")} />;
  } else if (tb.stage === "save" && d && d.kind === "copilot") {
    body = <CopilotSaveStage d={d} set={set} />;
  } else if (tb.stage === "review" && d) {
    body = <ReviewStage tb={tb} d={d} set={set} setD={setD} />;
  } else if (tb.stage === "test" && d && tb.testTab === "guide") {
    body = (
      <>
        <TestTabs tb={tb} />
        <ToolGuideEditor tb={tb} d={d} />
        <div className="row-actions">
          <button className="btn secondary" onClick={() => set("stage", "review")}>
            Back to review
          </button>
        </div>
      </>
    );
  } else if (tb.stage === "test" && d && (tb.testTab || "args") === "args") {
    body = (
      <>
        <TestTabs tb={tb} />
        <ToolTester tb={tb} d={d} />
        <div className="row-actions">
          <button className="btn secondary" onClick={() => set("stage", "review")}>
            Back to review
          </button>
          {!tb.ro && (
            <button
              className="btn primary"
              disabled={!(tb.direct || (tb.test && !tb.test.running))}
              title={tb.direct ? "" : "Run it once (with arguments or with AI) first"}
              onClick={() => set("stage", "save")}
            >
              {d.kind === "copilot" || d.kind === "mcp" ? "Next" : tb.admin ? "Next: publish" : "Next: save"}
            </button>
          )}
        </div>
      </>
    );
  } else if (tb.stage === "test" && d) {
    body = <AITestStage tb={tb} d={d} set={set} missing={missing} />;
  } else if (tb.stage === "save" && d && tb.admin) {
    body = <PublishStage tb={tb} d={d} set={set} />;
  } else if (tb.stage === "save" && d) {
    body = <SaveStage tb={tb} d={d} set={set} />;
  }

  // the list can step aside (Hide the list), leaving a strip to bring it back
  const hidden = !building && listHidden("tools");
  return (
    <div className={"files tools-screen" + (building ? " is-building" : "") + (hidden ? " list-hidden" : "")}>
      {!building && !hidden && (
        <Pane k="tools" v="--pane-l" pane=".ftree" min={200} max={560} label="Resize the tool list" />
      )}
      {hidden && <ListRail id="tools" label="Tools" count={exts.length} />}
      {!building && !hidden && (
        <nav className="ftree" aria-label="Tools">
          <ListHead title="Tools">
            <button className="btn primary" onClick={() => newTool(false)}>
              <Icon.plus /> New
            </button>
            <ShareMenu />
            <HideListButton id="tools" />
          </ListHead>
          <ToolFinder />
          {finding() ? (
            <FoundTools exts={exts} />
          ) : (
            <>
              <BuiltinList />
              {[
                ["managed", "Managed by admin · all projects"],
                ["project", "Project tools"],
                ["global", "Global tools"],
              ].map(([g, l]) => (
                <ToolGrid
                  key={g}
                  title={l}
                  compact
                  tools={withTags(exts.filter((t) => t.scope === g))}
                  render={(t) => (
                    <ToolTile
                      key={t.name}
                      t={t}
                      compact
                      active={S.tb?.editing === t.name}
                      onOpen={() => openTool(t)}
                    />
                  )}
                />
              ))}
              <CopilotExtList />
              <McpServerList />
            </>
          )}
        </nav>
      )}
      <div className="fview">
        {S.bt?.sel && builtinsVisible() && !S.cx?.sel ? <ToolTagsBar name={"builtin:" + S.bt.sel} /> : null}
        {/* what opens slides in over what was there */}
        <div
          key={
            (S.cx?.sel && S.cx.source + ":" + S.cx.sel) ||
            (other && S.bt?.sel) ||
            (home ? "home" : building ? "building" : "edit:" + (tb.editing || ""))
          }
          className="fview-in"
        >
          {S.cx?.sel && S.cx.source === "mcp" ? (
            <McpServerView />
          ) : S.cx?.sel ? (
            <CopilotExtView />
          ) : S.bt?.sel && builtinsVisible() ? (
            <BuiltinView />
          ) : home ? (
            <ToolsHome exts={exts} />
          ) : (
            <div className="tb-body">
              {building && (
                <div className="tb-focusbar">
                  <button className="tb-back" onClick={leaveBuilding} title="Back to all tools">
                    <Icon.back /> All tools
                  </button>
                  <span className="tb-crumb" aria-hidden="true">
                    /
                  </span>
                  <span className="muted">{tb.admin ? "New managed tool" : "New tool"}</span>
                </div>
              )}
              <header className="view-head">
                <h1>
                  {tb.admin
                    ? tb.editing
                      ? "Managed tool · " + tb.editing
                      : "New managed tool"
                    : tb.ro
                      ? "Managed tool · " + tb.editing
                      : tb.editing
                        ? (d?.kind === "copilot"
                            ? "Copilot tool · "
                            : d?.kind === "mcp"
                              ? "MCP tool · "
                              : "Edit tool · ") + tb.editing
                        : "New tool"}
                </h1>
                {(tb.admin || tb.ro) && (
                  <span className={"badge " + (tb.admin ? "badge-warn" : "")}>
                    <Icon.lock /> {tb.admin ? "admin mode" : "read-only"}
                  </span>
                )}
                {tb.editing && !tb.admin && !tb.ro && (d?.kind || "script") === "script" && (
                  <button
                    className="btn secondary u-ml-auto"
                    title="Save this tool to a file another project can import"
                    onClick={() => exportTools([tb.editing])}
                  >
                    Export
                  </button>
                )}
              </header>
              {tb.editing && <ToolTagsBar name={tb.editing} />}
              {tb.editing && !tb.admin && <UseInSpec kind="tools" id={tb.editing} />}
              {tb.ro && <ManagedBanner d={d} />}
              {tb.admin && !tb.editing && (
                <div className="banner admin-banner">
                  <Icon.lock /> Admin mode: this tool will be signed and published to every project in the
                  app.
                </div>
              )}
              <ol className="tb-steps" aria-label="Steps">
                {STAGES.map(([id, l], k) => (
                  <li key={id} className={(k === si ? "on " : "") + (k < si ? "done" : "")}>
                    <button
                      type="button"
                      disabled={!reach(k)}
                      aria-current={k === si ? "step" : undefined}
                      onClick={() => set("stage", id)}
                    >
                      <span className="tb-step-dot">{k < si ? <Icon.check /> : k + 1}</span>
                      {l}
                    </button>
                  </li>
                ))}
              </ol>
              <div className="tb-stage"> {body}</div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

// Back / Forward: the tool open on the Tools screen (navigation.js)
registerPlace("tools", {
  key: () => S.tb?.editing || "",
  restore: (name) => {
    const t = (S.ws?.extensions || []).find((x) => x.name === name);
    if (t) openTool(t);
  },
});
