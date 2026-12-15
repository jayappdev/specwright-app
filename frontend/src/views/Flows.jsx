// Flow designer: string tools together into a flow.
//   left      the project's flows (new, import)
//   palette   step types (AI prompt, merge, transform, output) and tools; drag onto the canvas
//   canvas    steps as cards; drag a card to move it, drag from its ● port to another card to connect
//   inspector the selected step, or the flow (name, context, skills) when nothing is selected
// Flows are saved to .codegen/flows/<id>.json (autosave). Running them comes with the executor.
import { registerPlace } from "../navigation.js";
import { loadLayout } from "../listLayout.jsx";
import { useEffect, useRef } from "react";
import { openFlowRunner } from "./flowrun/model.jsx";
import { Pane } from "../Pane.jsx";
import { S, update, refreshExtensions } from "../store.js";
import { Icon, Menu, usePopover } from "../ui.jsx";
import { AIDesigner } from "./flows/AIDesigner.jsx";
import { FlowWizard, openWizard, wz } from "./flows/FlowWizard.jsx";
import { NeedWorkspace } from "./Wizard.jsx";
import { openFlowGuide } from "./FlowGuide.jsx";
import { Canvas } from "./flows/Canvas.jsx";
import { Palette } from "./flows/Palette.jsx";
import { FlowLibrary } from "./flows/FlowLibrary.jsx";
import { RefComplete } from "./flows/RefComplete.jsx";
import { Inspector } from "./flows/Inspector.jsx";
import { Tests } from "./flows/Tests.jsx";
import {
  fl,
  nodeOf,
  loadList,
  loadBuiltins,
  checkDisk,
  save,
  importFlow,
  closeFlow,
  changed,
  exportFlow,
  renameFlow,
  duplicateFlow,
  deleteFlow,
  resolveConflict,
  openFlow,
  newFlow,
  pasteFromClipboard,
  palRail,
  inspAway,
} from "./flows/model.jsx";
// what other screens open through this view (some by a dynamic import)
export { createFlow, openFlowInDesigner } from "./flows/model.jsx";

function Issues() {
  const f = fl(),
    p = usePopover();
  const errs = f.issues.filter((i) => i.level === "error").length,
    warns = f.issues.length - errs;
  if (!f.issues.length) return <span className="badge badge-ok">no problems</span>;
  const label =
    (errs ? `${errs} problem${errs === 1 ? "" : "s"}` : "") +
    (errs && warns ? " · " : "") +
    (warns ? `${warns} warning${warns === 1 ? "" : "s"}` : "");
  return (
    <span className="fl-issues" ref={p.wrap}>
      <button
        ref={p.btn}
        className={"btn secondary fl-issue-btn" + (errs ? " has-errors" : "")}
        aria-haspopup="true"
        aria-expanded={p.open}
        title="Show the problems; pick one to go to its step"
        onClick={() => p.setOpen(!p.open)}
      >
        <Icon.warn /> {label} ▾
      </button>
      {p.open && (
        <div className="fl-issue-pop" role="list">
          {f.issues.map((i, k) => (
            <button
              key={k}
              role="listitem"
              className={"fl-issue " + i.level}
              onClick={() => {
                f.sel = i.node || null;
                f.selEdge = null;
                p.setOpen(false);
                update();
              }}
            >
              <b>{i.node ? nodeOf(i.node)?.title || i.node : "Flow"}</b> {i.message}
              {i.node && <span className="muted"> · go to step</span>}
            </button>
          ))}
        </div>
      )}
    </span>
  );
}

// --- screen --------------------------------------------------------------------------------

export function Flows() {
  const f = fl(),
    imp = useRef(null);
  useEffect(() => {
    if (S.ws) {
      loadList();
      refreshExtensions();
      loadBuiltins();
      loadLayout();
    }
  }, [S.ws?.root]);
  // shown again (switching from another view): the flow may have changed meanwhile
  useEffect(() => {
    if (S.ws && fl().flow) checkDisk("shown");
  }, []);
  useEffect(
    () => () => {
      if (fl().dirty) save();
    },
    [],
  );
  if (!S.ws) return <NeedWorkspace what="the flow designer" />;
  const importInput = (
    <input
      ref={imp}
      type="file"
      accept=".json,application/json"
      hidden
      onChange={(e) => {
        const file = e.target.files[0];
        e.target.value = "";
        if (file) importFlow(file);
      }}
    />
  );
  return (
    <div className={"flows" + (f.flow ? " is-editing" : " is-library")}>
      {importInput}
      {f.flow ? (
        <div className="fl-main">
          <header className="fl-bar">
            <button className="fl-back" title="Back to all flows" onClick={closeFlow}>
              <Icon.back /> Flows
            </button>
            <span className="fl-crumb" aria-hidden="true">
              /
            </span>
            <input
              className="fl-name"
              size={Math.min(48, Math.max(12, (f.flow.name || "").length + 2))}
              value={f.flow.name}
              aria-label="Flow name"
              onChange={(e) => {
                f.flow.name = e.target.value;
                changed();
              }}
            />
            {f.flow.nodes.some((n) => n.type === "chat") && (
              <span className="badge badge-info" title="A Chatflow: chatted with on the Chats screen">
                chat
              </span>
            )}
            <Issues />
            <Tests />
            <span className={"fl-saved" + (f.dirty && !f.saving ? " is-dirty" : " muted")} role="status">
              {f.saving ? "Saving…" : f.dirty ? "Unsaved changes" : "Saved"}
            </span>
            <span className="status-spacer" />
            <button
              className="btn secondary"
              onClick={() => {
                f.sel = null;
                f.selEdge = null;
                f.showSettings = true;
                update();
              }}
            >
              Flow settings
            </button>
            <button
              className="btn secondary"
              title={
                (f.dirty
                  ? "Saves the flow, then opens it in Flows › Runs"
                  : "Open this flow in Flows › Runs") +
                (f.flow.nodes.some((n) => n.type === "chat")
                  ? ": its setup runs there, then the chat opens"
                  : "")
              }
              onClick={async () => {
                if (f.dirty) await save();
                openFlowRunner(f.flow.id);
              }}
            >
              {f.flow.nodes.some((n) => n.type === "chat") ? (
                <>
                  <Icon.chat /> Start chat
                </>
              ) : (
                <>
                  <Icon.run /> Run
                </>
              )}
            </button>
            <button
              className="btn primary"
              disabled={f.saving || !f.dirty}
              title="Save (⌘S / Ctrl+S)"
              onClick={save}
            >
              Save
            </button>
            <Menu
              label="More flow actions"
              items={[
                ["Export…", exportFlow],
                ["Rename…", renameFlow],
                ["Duplicate", duplicateFlow],
                ["Import a flow…", () => imp.current?.click()],
                ["Delete flow…", deleteFlow, { danger: true }],
              ]}
            />
          </header>
          {f.repairs && (
            <div className="banner fl-conflict" role="status">
              <span>
                <b>This flow's file did not fit the Flow Designer format</b> (it was changed outside the
                designer, for example by the AI). It was repaired and saved:
                <ul className="ai-changes">
                  {f.repairs.map((r, i) => (
                    <li key={i}>{r}</li>
                  ))}
                </ul>
                Check the steps. Agents should change flows with the save_flow tool, which saves a new
                version.
              </span>
              <button
                className="link"
                onClick={() => {
                  f.repairs = null;
                  update();
                }}
              >
                Dismiss
              </button>
            </div>
          )}
          {f.conflict && (
            <div className="banner fl-conflict" role="alert">
              {f.conflict.gone ? (
                <>
                  <b>This flow's file was deleted outside the designer.</b> Your version is still here.
                  <span className="row-actions">
                    <button className="btn primary" onClick={() => resolveConflict("mine")}>
                      Save my version again
                    </button>
                  </span>
                </>
              ) : (
                <>
                  <b>This flow was changed outside the designer</b> (for example by the AI in Ask AI) while
                  you had unsaved edits here. Nothing has been overwritten.
                  <span className="row-actions">
                    <button className="btn primary" onClick={() => resolveConflict("theirs")}>
                      Load the new version
                    </button>
                    <button className="btn secondary" onClick={() => resolveConflict("mine")}>
                      Keep mine (overwrite it)
                    </button>
                  </span>
                </>
              )}
            </div>
          )}
          <div
            className={
              "fl-work" +
              (palRail() ? " pal-rail" : "") +
              (S.layout["flows:insp:c"] ? " insp-c" : inspAway() ? " insp-away" : "")
            }
          >
            {!palRail() && (
              <Pane
                k="flows-pal"
                v="--pane-pal"
                pane=".fl-palette"
                min={160}
                max={360}
                label="Resize the steps and tools panel"
              />
            )}
            {!S.layout["flows:insp:c"] && !inspAway() && (
              <Pane
                k="flows-insp"
                v="--pane-insp"
                pane=".fl-inspector"
                edge="left"
                min={260}
                max={560}
                label="Resize the inspector"
              />
            )}
            <Palette />
            <Canvas />
            <Inspector />
            <RefComplete />
            {f.ai?.open && <AIDesigner />}
            {wz().open && <FlowWizard />}
          </div>
        </div>
      ) : (
        <section className="view fl-lib-view">
          <FlowLibrary
            list={f.list}
            actions={{
              open: openFlow,
              run: openFlowRunner,
              create: newFlow,
              withAI: () => openWizard(),
              importFile: () => imp.current?.click(),
              paste: () => pasteFromClipboard(true),
              guide: () => openFlowGuide(""),
            }}
          />
          {f.ai?.open && <AIDesigner inline />}
          {wz().open && <FlowWizard />}
        </section>
      )}
    </div>
  );
}

// --- the AI designer ---------------------------------------------------------------

// Back / Forward: the flow open in the designer (navigation.js)
registerPlace("flows", {
  key: () => S.fl?.flow?.id || "",
  restore: (id) => (id ? openFlow(id) : closeFlow()),
  restoreEmpty: true, // "" is the list of flows: Back from a flow returns to it
});
