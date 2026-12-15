import { backend } from "../../api/backend.js";
import { confirmDialog } from "../../Dialog.jsx";
import {
  S,
  update,
  toast,
  errMsg,
  currentStep,
  loadStepEvents,
  loadHarness,
  loadSlices,
} from "../../store.js";

// What the project's work is (core/tracks.go, workflow/tracks.go): a new
// feature (the Spec workflow), or a change to the existing project, which
// documents what exists first (its baseline) and then changes it.
//   next: what Start the next … starts; slices: done a slice at a time
export const TRACKS = [
  {
    id: "feature",
    when: "Build something that does not exist yet",
    example: "A loyalty points page for customers",
    steps: ["Constitution", "Specify", "Plan", "Tasks", "Implement", "Verify"],
    name: "New feature",
    hint: "Spec first: constitution, spec, plan, tasks, implement, verify (Spec Kit)",
    next: "iteration",
  },
  {
    id: "bugfix",
    when: "Something is broken or gives a wrong result",
    example: "Checkout fails with HTTP 500 at 100% off",
    steps: ["Reproduce", "Root cause", "Fix", "Verify"],
    name: "Fix a bug",
    hint: "A failing test first, then the root cause, the smallest fix, and a check that nothing else broke",
    next: "bug",
    folder: "bugs",
    intro:
      "Paste the report below: what happens, what should happen, how to make it happen, logs or a ticket link. A failing test comes first, then the cause, the smallest fix, and a check that nothing else broke.",
  },
  {
    id: "change",
    when: "It works; make it do something different",
    example: "Add a STUDENT15 discount code",
    steps: ["Discover", "Specify the change", "Plan", "Implement", "Verify"],
    name: "Change existing code",
    hint: "Document what exists, specify the change against it (add, change, remove, keep), plan, implement, verify",
    next: "change",
    folder: "changes",
    intro:
      "Discover documents the project as it is now in baseline/ (what it does as requirements, with their code and tests, and its conventions), once, then only what changed. The change is then specified against it: each requirement added, changed, removed, or kept, and Verify checks the kept ones still hold.",
  },
  {
    id: "refactor",
    when: "Same behaviour, cleaner code",
    example: "Split the 2,000-line OrderService",
    steps: ["Discover", "Pin behaviour", "Plan", "Refactor", "Verify"],
    name: "Refactor",
    hint: "Pin today's behaviour with tests, then restructure in small steps; behaviour stays the same",
    next: "change",
    folder: "changes",
    intro:
      "Discover documents the project as it is now (baseline/). Pin behaviour then writes tests that hold what the code does today, before anything changes; the refactoring goes in small steps, and Verify shows the behaviour is unchanged.",
  },
  {
    id: "modernize",
    when: "Same system, newer technology",
    example: "Java 8 to 21, Spring Boot 2 to 3",
    steps: ["Discover", "Inventory", "Pin behaviour", "Plan slices", "Slice by slice"],
    name: "Modernize",
    hint: "Upgrade a framework or language: inventory, pin behaviour, plan slices, then a slice at a time",
    next: "change",
    slices: true,
    folder: "changes",
    intro:
      "Discover documents the project as it is now (baseline/). The inventory lists what the upgrade touches; tests pin today's behaviour; the work is cut into slices, each shippable on its own, and done one at a time: after each slice is verified, Next slice takes the next.",
  },
  {
    id: "migrate",
    when: "Move to another database, cloud or API",
    example: "Oracle to PostgreSQL",
    steps: ["Discover", "Map", "Pin behaviour", "Plan slices", "Compare old and new"],
    name: "Migrate",
    hint: "Move to another database, cloud or API: map, pin behaviour, plan slices and cutover, compare old and new",
    next: "change",
    slices: true,
    folder: "changes",
    intro:
      "Discover documents the project as it is now (baseline/). The mapping covers both sides' data and contracts; tests pin today's behaviour; slices come with a cutover and rollback plan, and each slice is checked by running old and new on the same inputs.",
  },
];
export const trackOf = (wf) => {
  const t = (wf?.id || "").split("@")[0];
  return TRACKS.find((x) => x.id === t) || TRACKS[0];
};

export async function switchTrack(track) {
  try {
    const wf = await backend.SwitchTrack(track);
    S.wf = wf;
    S.sel = currentStep(wf);
    update();
    loadHarness();
    loadSlices();
    loadStepEvents(S.sel);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}
export async function nextIteration(wf) {
  const t = trackOf(wf);
  const msg =
    t.next === "iteration"
      ? "Every step goes back to pending; inputs are kept."
      : `Every step goes back to pending, ready for the next ${t.next}. This ${t.next}'s folder (${t.folder}/…) stays as it is; the baseline is reused.`;
  if (await confirmDialog(msg, { title: `Start the next ${t.next}?`, ok: "Start" })) {
    await backend.ResetWorkflow().catch((e) => toast(errMsg(e), "error"));
  }
}
// the first step that asks for input
export const firstAsk = (wf) => (wf.steps.find((x) => !x.input?.trim()) || wf.steps[0]).id;
