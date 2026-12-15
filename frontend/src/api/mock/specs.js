// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// a tracked step's items (mirrors core queue.go): the requirements for
// Clarify, Plan and Tasks; the tasks for Implement
export function mockQueue(step) {
  const reqs = [
    [
      "FR-001",
      "WHEN a valuation request is received, THE VALUATION SERVICE SHALL value every holding at its current unit price.",
    ],
    [
      "FR-002",
      "IF a symbol is unknown to the price source, THEN THE VALUATION SERVICE SHALL reject the request with error PRICE_NOT_FOUND.",
    ],
    [
      "FR-003",
      "WHILE the price source is unavailable, THE SYSTEM SHALL answer with HTTP 503 and a retry time.",
    ],
    ["FR-004", "WITHIN 500 ms of receiving a request, THE VALUATION SERVICE SHALL return the valuation."],
    ["FR-005", "THE VALUATION SERVICE SHALL respond fast and round values appropriately."],
  ];
  const missing = {
    clarify: { "FR-005": "" },
    plan: { "FR-005": "no design element satisfies it" },
    tasks: { "FR-003": "no test task", "FR-005": "no task builds it" },
  }[step];
  const t = (id, text, links, state = "queued", extra = {}) => ({
    id,
    text,
    links,
    state,
    phase: "Phase 3: User Story 1",
    ...extra,
  });
  const items =
    step === "implement"
      ? [
          t("T001", "Create the Maven project per the plan", [], "done", {
            phase: "Phase 1: Setup",
            ticked: true,
            by: "ticked in tasks.md",
          }),
          t("T010", "Contract test for POST /valuations", ["FR-001"], "done", {
            p: true,
            test: true,
            by: "you",
            verified: true,
            evidence: "mvn test: 9 passed",
          }),
          t("T011", "Unknown-symbol test", ["FR-002"], "review", {
            p: true,
            test: true,
            verified: true,
            evidence: "mvn test: 10 passed",
            note: "verified: accept it",
          }),
          t("T012", "Implement the PriceSource port and its adapter", ["DES-001", "DES-002"], "review", {
            note: "done, but not verified",
            evidence: "the build could not run: Maven is not installed",
          }),
          t("T013", "Implement ValuationService", ["FR-001", "DES-001"], "queued", {
            note: "the run did not finish it",
          }),
          t("T014", "Map unknown symbols to PRICE_NOT_FOUND", ["FR-002"]),
          t("T015", "Return 503 with Retry-After while the price source is down", ["FR-003", "DES-003"]),
        ]
      : reqs.map(([id, text]) =>
          id in (missing || {})
            ? {
                id,
                text,
                state: "queued",
                note:
                  missing[id] || "Vague wording: “appropriately”, “fast”. Say how much, how fast or which.",
              }
            : { id, text, state: "done", by: "the check" },
        );
  return {
    kind: step === "implement" ? "task" : "requirement",
    runs: "together",
    auto: false,
    feature: "001-portfolio-valuation",
    running: false,
    items,
  };
}

export function mockQueueCounts(q) {
  q.open = q.items.filter((x) => !["done", "waived"].includes(x.state)).length;
  q.complete = q.open === 0 && q.items.length > 0;
}

// a feature as SpecRequirements reports it (mirrors internal/trace)
export function mockSpecReport() {
  const at = new Date(Date.now() - 3 * 3600e3).toISOString();
  const req = (id, text, pattern, findings = []) => ({
    id,
    kind: "requirement",
    text,
    hash: id,
    section: "spec.md › Feature Specification › Requirements › Functional Requirements",
    pattern,
    added: at,
    ears: { pattern, findings },
  });
  const f = { name: "001-portfolio-valuation", dir: "specs/001-portfolio-valuation", current: true };
  return {
    features: [f],
    feature: f,
    v: 3,
    system: "VALUATION SERVICE",
    template: true,
    needsPrep: true,
    items: [
      req(
        "FR-001",
        "WHEN a valuation request is received, THE VALUATION SERVICE SHALL value every holding at its current unit price.",
        "event",
      ),
      req(
        "FR-002",
        "IF a symbol is unknown to the price source, THEN THE VALUATION SERVICE SHALL reject the request with error PRICE_NOT_FOUND.",
        "unwanted",
      ),
      req(
        "FR-003",
        "while the price source is unavailable, the system shall answer with HTTP 503 and a retry time.",
        "state",
        [
          {
            code: "case",
            level: "error",
            message: "EARS keywords must be in capitals (WHEN … THE SYSTEM SHALL …).",
            fix: "WHILE the price source is unavailable, THE SYSTEM SHALL answer with HTTP 503 and a retry time.",
          },
        ],
      ),
      req(
        "FR-004",
        "WITHIN 500 ms of receiving a request, THE VALUATION SERVICE SHALL return the valuation.",
        "complex",
      ),
      req(
        "FR-005",
        "THE VALUATION SERVICE SHALL respond fast and round values appropriately.",
        "ubiquitous",
        [
          {
            code: "vague",
            level: "warning",
            message: "Vague wording: “appropriately”, “fast”. Say how much, how fast or which.",
          },
        ],
      ),
      req("FR-006", "The service MUST log every request.", "", [
        {
          code: "no-shall",
          level: "error",
          message: "No SHALL: say what the system shall do (THE SYSTEM SHALL …).",
        },
      ]),
      {
        id: "SC-001",
        kind: "criterion",
        text: "95 % of valuations return within 500 ms.",
        hash: "sc1",
        added: at,
      },
      {
        id: "CLR-001",
        kind: "clarification",
        text: "Q: Which price wins when the source returns two? → A: The latest by timestamp (FR-001).",
        links: ["FR-001"],
        hash: "c1",
        added: at,
      },
      {
        id: "CLR-002",
        kind: "clarification",
        text: "Q: How long may a valuation take? → A: 500 ms at the 95th percentile (FR-004).",
        links: ["FR-004"],
        hash: "c2",
        added: at,
      },
    ],
    docs: [
      ["spec.md", 2005, 12],
      ["plan.md", 1961, 12],
      ["research.md", 1204, 9],
      ["data-model.md", 787, 12],
      ["contracts/portfolio-valuation.yaml", 833, 1],
      ["quickstart.md", 566, 6],
      ["tasks.md", 212, 5],
      ["constitution.md", 1009, 11],
    ].map(([name, tokens, sections]) => ({
      name,
      path: name === "constitution.md" ? ".specify/memory/constitution.md" : f.dir + "/" + name,
      tokens,
      sections,
    })),
    total: 8577,
    matrix: {
      requirements: 6,
      designs: 4,
      tasks: 14,
      tasksDone: 5,
      untraced: 1,
      hasPlan: true,
      hasTasks: true,
      rows: [
        [
          "FR-001",
          "WHEN a valuation request is received, THE VALUATION SERVICE SHALL value every holding at its current unit price.",
          "event",
          ["DES-001", "DES-002"],
          ["T010", "T012", "T013"],
          3,
          ["T010"],
          "built",
        ],
        [
          "FR-002",
          "IF a symbol is unknown to the price source, THEN THE VALUATION SERVICE SHALL reject the request with error PRICE_NOT_FOUND.",
          "unwanted",
          ["DES-002"],
          ["T011", "T014"],
          1,
          ["T011"],
          "building",
        ],
        [
          "FR-003",
          "WHILE the price source is unavailable, THE SYSTEM SHALL answer with HTTP 503 and a retry time.",
          "state",
          ["DES-003"],
          ["T015"],
          0,
          [],
          "planned",
        ],
        [
          "FR-004",
          "WITHIN 500 ms of receiving a request, THE VALUATION SERVICE SHALL return the valuation.",
          "complex",
          ["DES-004"],
          ["T016", "T017"],
          1,
          ["T016"],
          "building",
        ],
        [
          "FR-005",
          "THE VALUATION SERVICE SHALL respond fast and round values appropriately.",
          "ubiquitous",
          [],
          [],
          0,
          [],
          "specified",
        ],
        ["FR-006", "The service MUST log every request.", "", ["DES-001"], ["T018"], 0, ["T018"], "planned"],
      ].map(([id, text, pattern, design, tasks, tasksDone, tests, status]) => ({
        id,
        text,
        pattern,
        design,
        tasks,
        tasksDone,
        tests,
        status,
        verified: status === "built" ? tests.length : 0,
        clarified: { "FR-001": ["CLR-001"], "FR-004": ["CLR-002"] }[id] || [],
        code: tasks.length
          ? ["src/main/java/com/example/testdomain/business/PortfolioValuationOrchestrator.java"]
          : [],
      })),
      gaps: [
        { code: "no-test", id: "FR-003", level: "error", message: "FR-003 has no test task." },
        {
          code: "no-design",
          id: "FR-005",
          level: "error",
          message: "FR-005 has no design element that satisfies it.",
        },
        { code: "no-tasks", id: "FR-005", level: "error", message: "FR-005 has no task that builds it." },
        { code: "no-test", id: "FR-005", level: "error", message: "FR-005 has no test task." },
        {
          code: "task-untraced",
          id: "T019",
          level: "warning",
          message:
            "T019 names no requirement: tag it [FR-…] (only setup, foundational and polish tasks may name none).",
        },
      ],
    },
    reads: [{ run: "r-plan", step: "plan", calls: 5, read: 1840, total: 8577, at }],
  };
}
