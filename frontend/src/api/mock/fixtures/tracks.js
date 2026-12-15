// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// The Spec workflow's steps and tracks, as the preview shows them (workflow/tracks.go).
const step = (id, title, ask, ph, tpl) => ({
  id,
  title,
  cmd: "/speckit." + id,
  ask,
  placeholder: ph,
  template: tpl,
  input: "",
  instructions: "",
  feedback: "",
  options: { rules: true, global: true, project: true, diagrams: true, tools: false },
  gate: true,
  retries: 1,
  status: "pending",
  lastRun: "",
});
// the tracks besides Feature (workflow/tracks.go): [id, title, cmd, default input ("" = asked)]
const DISCOVER = [
  "discover",
  "Discover",
  "/flowwright.discover",
  "Document the project as it is now (its baseline), or bring the baseline up to date.",
];
export const MOCK_TRACKS = {
  bugfix: [
    "Bugfix",
    5,
    [
      ["reproduce", "Reproduce", "/flowwright.reproduce", ""],
      [
        "cause",
        "Root cause",
        "/flowwright.cause",
        "Find the root cause of the reproduced bug, with evidence, and the smallest fix.",
      ],
      [
        "fix",
        "Fix",
        "/flowwright.fix",
        "Fix the bug as the root cause says, with the smallest change, and run the tests.",
      ],
      [
        "check",
        "Verify",
        "/flowwright.bugcheck",
        "Check the bug is fixed and nothing else broke, and write the release note.",
      ],
    ],
  ],
  change: [
    "Change existing code",
    8,
    [
      DISCOVER,
      ["specify", "Specify the change", "/flowwright.change", ""],
      ["plan", "Plan", "/flowwright.plan-change", "Plan the change within the existing code."],
      [
        "implement",
        "Implement",
        "/flowwright.implement-change",
        "Implement the tasks in order, tests first.",
      ],
      [
        "verify",
        "Verify",
        "/flowwright.verify-change",
        "Verify every requirement of the change; update the baseline.",
      ],
    ],
  ],
  refactor: [
    "Refactor",
    8,
    [
      DISCOVER,
      ["characterize", "Pin behaviour", "/flowwright.characterize", ""],
      ["plan", "Plan", "/flowwright.plan-change", "Plan the refactoring in small steps."],
      ["implement", "Refactor", "/flowwright.implement-change", "Refactor step by step as planned."],
      [
        "verify",
        "Verify",
        "/flowwright.verify-change",
        "Verify behaviour is unchanged; update the baseline.",
      ],
    ],
  ],
  modernize: [
    "Modernize",
    15,
    [
      DISCOVER,
      ["inventory", "Inventory", "/flowwright.inventory", ""],
      [
        "characterize",
        "Pin behaviour",
        "/flowwright.characterize",
        "Pin the behaviour of the code the inventory says will change.",
      ],
      ["slices", "Plan slices", "/flowwright.slices", "Cut the work into small slices."],
      ["slice", "Next slice", "/flowwright.slice", "Do the next slice in slices.md."],
      ["check", "Verify slice", "/flowwright.verify-slice", "Verify the slice."],
    ],
  ],
  migrate: [
    "Migrate",
    15,
    [
      DISCOVER,
      ["map", "Map data and contracts", "/flowwright.map", ""],
      [
        "characterize",
        "Pin behaviour",
        "/flowwright.characterize",
        "Pin the behaviour of the code the mapping says will change.",
      ],
      [
        "slices",
        "Plan slices",
        "/flowwright.slices",
        "Cut the work into small slices, with the cutover plan.",
      ],
      ["slice", "Next slice", "/flowwright.slice", "Do the next slice in slices.md."],
      ["compare", "Compare old and new", "/flowwright.compare", "Compare old and new on the same inputs."],
    ],
  ],
};
export const trackWf = (id) => {
  const [name, usd, steps] = MOCK_TRACKS[id];
  return {
    version: 1,
    id,
    name,
    budget: { maxTokens: 1500000, maxUsd: usd, maxPremiumRequests: 20 },
    steps: steps.map(([sid, title, cmd, input]) => ({ ...step(sid, title, "", "", ""), cmd, input })),
  };
};
export const specKit = () => ({
  version: 1,
  id: "speckit",
  name: "Spec workflow",
  budget: { maxTokens: 2000000, maxUsd: 10, maxPremiumRequests: 30 },
  steps: [
    step(
      "constitution",
      "Constitution",
      "Project principles (code quality, testing, security, performance)",
      "e.g. Every public service has unit tests; no secrets in code; follow ACME Java style.",
      "Keep principles short and testable. Reuse corporate rules instead of restating them.",
    ),
    step(
      "specify",
      "Specify",
      "What to build and why (no tech stack yet)",
      "e.g. An order service that accepts orders, validates stock and emits OrderPlaced events.",
      "Describe what and why only. Mark anything unknown as [NEEDS CLARIFICATION].",
    ),
    step(
      "clarify",
      "Clarify",
      "Answers to open questions, or areas to probe",
      "e.g. Partial shipments are allowed; currency is always EUR.",
      "Ask at most 5 questions, highest impact first. Record answers in the spec.",
    ),
    step(
      "plan",
      "Plan",
      "Tech stack and architecture choices",
      "e.g. Java 21, Spring Boot 3, PostgreSQL, Kafka, hexagonal layout.",
      "Check the plan against the constitution. Prefer the corporate golden path.",
    ),
    step(
      "tasks",
      "Tasks",
      "Constraints for the task breakdown",
      "e.g. Tests first; keep tasks under half a day; mark parallel tasks.",
      "Order tasks by dependency, tests first. Mark tasks that can run in parallel with [P].",
    ),
    {
      ...step(
        "analyze",
        "Analyze",
        "What to check before implementation",
        "e.g. Every requirement has tasks; the plan follows the constitution.",
        "Read-only: report gaps, duplicates and conflicts across spec, plan and tasks, constitution conflicts first.",
      ),
      input:
        "Check spec.md, plan.md and tasks.md for gaps, ambiguities and conflicts with the constitution before implementation.",
    },
    step(
      "implement",
      "Implement",
      "Scope for this implementation pass",
      "e.g. Implement phase 1 and 2 tasks only.",
      "Work task by task, run the build after each one, stop on the first failure.",
    ),
    {
      ...step(
        "verify",
        "Verify",
        "What to check, beyond each requirement's tests",
        "e.g. Run the integration tests against the test database too.",
        "Run each requirement's tests; report it verified only when they ran and passed.",
      ),
      cmd: "/flowwright.verify",
      input: "Run the tests of every requirement and report each one.",
    },
    {
      ...step(
        "document",
        "Document",
        "What to document, beyond the feature's docs set",
        "e.g. Update the operator runbook for the new valuation job too.",
        "Write the feature's docs set from the approved documents, the reviews and the test results; update the project's docs the feature changes.",
      ),
      cmd: "/flowwright.document",
      input: "Write the feature's docs set, and update the project's docs the feature changes.",
      optional: true,
    },
  ],
});

export const HOURS = {
  constitution: 0.5,
  specify: 3,
  clarify: 1.5,
  plan: 4,
  tasks: 2,
  analyze: 1,
  implement: 14,
};

// core trackpersonas.go: each existing-project step's lead, by command
export const TRACK_LEADS = {
  discover: "developer",
  "plan-change": "developer",
  inventory: "developer",
  map: "developer",
  slices: "developer",
  change: "product-owner",
  reproduce: "qa-engineer",
  characterize: "qa-engineer",
  bugcheck: "qa-engineer",
  "verify-change": "qa-engineer",
  "verify-slice": "qa-engineer",
  compare: "qa-engineer",
  cause: "reviewer",
  fix: "developer",
  "implement-change": "developer",
  slice: "developer",
};
// the track steps a persona leads, once per command (core trackStepsLedBy)
export function mockTrackLeads(id) {
  const out = [];
  for (const [name, , steps] of Object.values(MOCK_TRACKS))
    for (const [, title, cmd] of steps) {
      if (TRACK_LEADS[cmd.replace("/flowwright.", "")] !== id) continue;
      let e = out.find((x) => x.cmd === cmd);
      if (!e) out.push((e = { cmd, title, tracks: [] }));
      else if (!e.title.split(" / ").includes(title)) e.title += " / " + title;
      e.tracks.push(name);
    }
  return out;
}

// the questions a demo track step leaves open (core openquestions.go)
export const DEMO_QUESTIONS = {
  "/flowwright.change": {
    doc: "changes/001-demo/change.md",
    questions: [
      "Can store credit pay part of an order, with the card paying the rest? Options: yes; no, credit or card only",
      "Which currency is credit kept in? Options: always EUR; the order's currency",
    ],
  },
  "/flowwright.map": {
    doc: "changes/001-demo/mapping.md",
    questions: [
      "Oracle's ROWID is used as an order reference in the export: keep a column for it, or drop it? Options: keep as legacy_rowid; drop",
    ],
  },
  "/flowwright.inventory": {
    doc: "changes/001-demo/inventory.md",
    questions: [
      "javax.xml.bind has no Java 21 version: move to Jakarta XML Binding, or replace XML with JSON? Options: Jakarta XML Binding; JSON",
    ],
  },
  "/flowwright.reproduce": {
    doc: "bugs/001-demo/repro.md",
    questions: ["Which discount code shows the error? The test data has none at 100%."],
  },
};
