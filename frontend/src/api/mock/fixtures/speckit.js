// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// Spec Kit's bundled template, as the preview pretends to install it (internal/speckit).
// Spec Kit (mirrors internal/speckit): the bundled v1.4.0 template
export const SK_STEPS = [
  "analyze",
  "checklist",
  "clarify",
  "constitution",
  "converge",
  "implement",
  "plan",
  "specify",
  "tasks",
];
export const SK_CORE = [
  ".specify/.gitignore",
  ".specify/memory/.constitution-template.json",
  ".specify/memory/constitution.md",
  ...[
    "check-prerequisites",
    "common",
    "create-new-feature",
    "resolve-template",
    "setup-plan",
    "setup-tasks",
  ].map((n) => `.specify/scripts/bash/${n}.sh`),
  ...["checklist", "constitution", "plan", "spec", "tasks"].map((n) => `.specify/templates/${n}-template.md`),
  ".specify/workflows/speckit/workflow.yml",
];
export const SK_SCOPE = {
  constitution:
    "Only create or update `.specify/memory/constitution.md` (with its Sync Impact Report). Do not create specs, plans, tasks or code; list anything else as Next Actions.",
  specify:
    "Create this feature's spec only: the feature folder under `specs/` (made by `.specify/scripts/bash/create-new-feature.sh`), its `spec.md` and requirements checklist. No plan, tasks or code.",
  clarify:
    "Only update the current feature's `spec.md`. This run is not interactive: use the answers given above, and record any question still open in the spec instead of waiting for a reply.",
  plan: "Only write the plan documents in the current feature folder: `plan.md`, `research.md`, `data-model.md`, `contracts/` and `quickstart.md`. No tasks or code.",
  tasks: "Only write `tasks.md` in the current feature folder.",
  analyze: "Read-only: report findings; do not change any file.",
  implement:
    "Implement the tasks in `tasks.md` in order, marking each one done ([X]) when it is finished. Stop at the first failing build or test and report it.",
};
