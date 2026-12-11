import { backend } from "../../backend.js";
import { S, update, toast, errMsg, saveWorkflow, approverName } from "../../store.js";

export const OPTS = [
  ["rules", "Apply functionality rules", () => `${S.ws.profile.rules.length} rules from .codegen/rules`],
  [
    "global",
    "Use corporate skills",
    () =>
      S.ws.libraries
        .filter((l) => S.ws.profile.global.includes(l.id))
        .map((l) => l.name)
        .join(", ") || "none selected",
  ],
  [
    "project",
    "Use project skills",
    () =>
      S.ws.libraries
        .filter((l) => S.ws.profile.project.includes(l.id))
        .map((l) => l.name)
        .join(", ") || "none selected",
  ],
  [
    "diagrams",
    "Attach input diagrams",
    () => Object.keys(S.ws.profile.diagrams || {}).join(" + ") || "none attached",
  ],
  [
    "tools",
    "Allow tools and extensions",
    () =>
      (S.ws.extensions || [])
        .filter((t) => t.approved && t.status !== "in review" && t.status !== "needs approval")
        .map((t) => t.name)
        .join(", ") || "none approved",
  ],
];

export async function decide(st, kind) {
  try {
    // the person deciding, and their comment, go into the record (core harness.go)
    const by = (S.wfApproveAs ?? approverName(st.id)) || "";
    const comment = kind === "changes" ? st.feedback || "" : S.wfComment || "";
    await backend.Decide(st.lastRun, kind, comment, by);
    S.wfComment = "";
    S.wfApproveAs = undefined;
    if (kind === "changes") {
      st.feedback = "";
      saveWorkflow();
    }
    if (kind === "approve" && S.sel < S.wf.steps.length - 1) S.sel++;
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

export async function runStep(st) {
  try {
    await backend.SaveWorkflow(S.wf);
    const id = await backend.RunStep(st.id);
    st.lastRun = id;
    st.status = "running";
    S.loaded[id] = true;
    S.events[id] ||= [];
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

export function goSetUpSpecKit() {
  S.view = "inputs";
  update();
  setTimeout(() => document.querySelector(".sk-card")?.scrollIntoView({ block: "start" }), 50);
}
