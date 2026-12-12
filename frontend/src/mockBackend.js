// A stand-in for core.Hub so the UI runs in a plain browser (npm run dev).
// It mirrors the Go API method-for-method and emits events with the same
// flattened shape as bus.Event, driven by a scripted agent.

import { packRows, PACKED_COLS } from "./views/metricsSlice.js";
import { resolveDate, dateDefault } from "./dates.js";
import { inferParams, checkArgs } from "./toolParams.js";
import { checkSchedule, upcoming, describeSchedule, describeTrigger } from "./schedule.js";
import { stepNames, isStepField, isLoopField, applyStepIDs } from "./flowNames.js";
import { shapes as flowShapes, parseSchema, checkPaths, sampleOf, toolOutput } from "./schema.js";
import {
  COND_OPS,
  AGG_FNS,
  condCheck,
  condTemplates,
  filterRows,
  aggregateRows,
  aggregateCheck,
  decide,
  branchLabel,
  liveParents,
} from "./flowRows.js";
import { BUILTINS } from "./builtins.generated.js";
import { parseGitHub, GITHUB_HINT } from "./github.js";
import { builtinCategory, guessCategory } from "./toolCategories.js";

// built-in tools as flow tools ("builtin:<name>"), shaped like project tools (mirrors core.FlowBuiltinTools)
const NOT_IN_FLOWS = new Set(["todo_list", "get_command_output"]);
// a Context step in the browser preview (flow/context.go, simplified):
// sources in order, each cut to its share of the budget; files, past runs,
// lessons and pages are named (the app reads them)
function mockContext(f, n, parents, d, R) {
  const budget = n.budget || 8000;
  const pieces = [
    ...parents.map((p) => ({
      label: f.nodes.find((x) => x.id === p)?.title || p,
      kind: "step",
      text: d.steps?.[p] ?? "",
    })),
    ...(n.sources || []).map((s) => ({
      label:
        s.label ||
        {
          files: "Files " + (s.paths || []).join(", "),
          text: "Notes",
          inputs: "The flow's inputs",
          history: "Past runs: " + (s.query || ""),
          lessons: "Lessons from reviews",
          url: s.url,
        }[s.kind] ||
        s.kind,
      kind: s.kind,
      priority: s.priority || "normal",
      text:
        s.kind === "text"
          ? R(s.text || "")
          : s.kind === "inputs"
            ? JSON.stringify(d.inputs || {}, null, 2)
            : `(${s.kind === "files" ? "the contents of " + (s.paths || []).join(", ") : s.kind === "url" ? s.url : s.kind}: read by the app when the flow runs)`,
    })),
  ];
  const w = { high: 3, normal: 2, low: 1 },
    total = pieces.reduce((a, p) => a + (w[p.priority] || 2), 0) || 1;
  const report = { budget, used: 0, sources: [] };
  let pack = `# Context: ${n.title || n.id}\n` + (n.goal ? `Purpose: ${R(n.goal)}\n` : "");
  pieces.forEach((p, i) => {
    const share = Math.floor(((budget * (w[p.priority] || 2)) / total) * 4),
      kept = p.text.slice(0, share),
      tokens = Math.ceil(p.text.length / 4),
      keptT = Math.ceil(kept.length / 4);
    report.sources.push({
      id: "S" + (i + 1),
      label: p.label,
      kind: p.kind,
      tokens,
      kept: keptT,
      chunks: 1,
      keptChunks: kept ? 1 : 0,
      note: kept.length < p.text.length ? "cut to its share of the budget" : "",
    });
    report.used += keptT;
    if (kept) pack += `\n## [S${i + 1}] ${p.label}\n${kept}\n`;
  });
  return { pack, report };
}

function flowBuiltins() {
  return BUILTINS.filter((t) => !NOT_IN_FLOWS.has(t.name)).map((t) => {
    const props = t.inputSchema?.properties || {},
      req = new Set(t.inputSchema?.required || []);
    const names = Object.keys(props).sort((a, b) => req.has(b) - req.has(a) || a.localeCompare(b));
    return {
      name: "builtin:" + t.name,
      desc: t.title + ": " + t.description,
      kind: "builtin",
      scope: "builtin",
      status: "tested",
      approved: true,
      lang: t.group,
      params: names.map((n) => ({
        name: n,
        type: props[n].type || "string",
        required: req.has(n),
        ...(props[n].enum ? { enum: props[n].enum } : {}),
        desc:
          (props[n].description || "") +
          (props[n].type === "array"
            ? " (one per line, or a JSON array)"
            : props[n].type === "object"
              ? " (JSON)"
              : ""),
      })),
      secrets: [],
      perms: t.readOnly ? [] : ["writes"],
      ...(t.outputBy ? { outputBy: t.outputBy } : {}),
    };
  });
}

const KEY = "codegen.mock.v1";
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const clone = (x) => JSON.parse(JSON.stringify(x));
const now = () => new Date().toISOString();
function overTime(ledger, r) {
  const dayOf = (t) => {
    const d = new Date(t);
    return new Date(d.getFullYear(), d.getMonth(), d.getDate());
  };
  const key = (d) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  const end = dayOf(r.to && Date.parse(r.to) < Date.now() ? r.to : Date.now());
  let first = r.from
    ? dayOf(r.from)
    : ledger.length
      ? dayOf(Math.min(...ledger.map((e) => Date.parse(e.at))))
      : null;
  if (!first || first > end) return { over: [], overUnit: "day" };
  const week = end - first > 62 * 864e5;
  const monday = (d) => {
    const x = new Date(d);
    while (x.getDay() !== 1) x.setDate(x.getDate() - 1);
    return x;
  };
  if (week) first = monday(first);
  const over = [],
    idx = {};
  for (let d = new Date(first); d <= end; d.setDate(d.getDate() + (week ? 7 : 1))) {
    idx[key(d)] = over.length;
    over.push({
      start: key(d),
      flowRuns: 0,
      flowDone: 0,
      steps: 0,
      costUsd: 0,
      premium: 0,
      tokens: 0,
      hoursSaved: 0,
    });
  }
  for (const e of ledger) {
    let d = dayOf(e.at);
    if (week) d = monday(d);
    const p = over[idx[key(d)]];
    if (!p) continue;
    p.costUsd += e.cost_usd || 0;
    p.premium += e.premium_requests || 0;
    p.tokens += (e.input_tokens || 0) + (e.output_tokens || 0);
    if (String(e.workflow).startsWith("flow:")) {
      p.flowRuns++;
      if (e.state === "done") p.flowDone++;
      p.hoursSaved += (e.minutes_saved || 0) / 60;
    } else {
      p.aiUses = (p.aiUses || 0) + 1;
      if (["workflow", "ask"].includes(sourceOf(e))) p.steps++;
    }
  }
  return { over, overUnit: week ? "week" : "day" };
}

const FILES = {
  // the sample Change report's code (TrackWork, CodeChanges)
  "checkout/pay.go": `package checkout\n\nimport "errors"\n\n// Pay charges the order: store credit first, then its payment method.\nfunc Pay(o Order, w Wallet) (Receipt, error) {\n\tif o.Total <= 0 {\n\t\treturn Receipt{}, errors.New("nothing to pay")\n\t}\n\tcredit := min(w.Credit(o.Customer), o.Total)\n\tif credit > 0 {\n\t\tif err := w.Use(o.Customer, credit); err != nil {\n\t\t\treturn Receipt{}, err\n\t\t}\n\t}\n\treturn charge(o.Method, o.Total-credit)\n}\n`,
  "wallet/credit.go": `package wallet\n\n// Credit is a customer's store credit, in cents.\nfunc (w *Wallet) Credit(customer string) int64 {\n\treturn w.credit[customer]\n}\n`,
  "orders/payment.go": `package orders\n\n// Payment is one way an order was paid.\ntype Payment struct {\n\tMethod string\n\tCents  int64\n}\n`,
  "orders/refund.go": `package orders\n\n// Refund returns each payment to its method.\nfunc Refund(o Order) error {\n\tfor _, p := range o.Payments {\n\t\tif err := p.Return(); err != nil {\n\t\t\treturn err\n\t\t}\n\t}\n\treturn nil\n}\n`,
  "pom.xml": `<project>\n  <modelVersion>4.0.0</modelVersion>\n  <groupId>com.acme</groupId>\n  <artifactId>orders-service</artifactId>\n  <version>0.1.0</version>\n  <properties>\n    <java.version>21</java.version>\n  </properties>\n</project>`,
  "package.json": `{\n  "name": "orders-service-tools",\n  "private": true,\n  "scripts": {\n    "ext:openapi-lint": "spectral lint api/openapi.yaml"\n  }\n}`,
  "api/openapi.yaml": `openapi: 3.0.3\ninfo:\n  title: Orders\n  version: 0.1.0\npaths:\n  /orders:\n    post:\n      summary: Place an order`,
  "inputs/context-diagram.drawio": `<mxfile><diagram name="context">Customer → Orders → Stock, Kafka</diagram></mxfile>`,
  ".codegen/skills/global/acme-java-style/SKILL.md":
    "---\nname: acme-java-style\ndescription: Corporate coding standard and review checklist\n---\n",
  ".codegen/skills/global/security-baseline/SKILL.md":
    "---\nname: security-baseline\ndescription: OWASP rules, secret scanning, dependency policy\n---\n",
  ".codegen/skills/global/logging-tracing/SKILL.md":
    "---\nname: logging-tracing\ndescription: Structured logs and OpenTelemetry conventions\n---\n",
  ".codegen/skills/project/orders-domain.md": "# Domain glossary and aggregate rules for Orders\n",
  ".codegen/skills/project/api-contracts.md": "# OpenAPI conventions for this team\n",
  ".codegen/scripts/gen-dto.sh": "#!/usr/bin/env bash\n# Generates DTOs from the OpenAPI file\n",
  "src/main/java/com/acme/orders/domain/OrderStatus.java": `package com.acme.orders.domain;\n\npublic enum OrderStatus { NEW, PLACED, REJECTED }`,
  "src/main/java/com/acme/orders/ports/OrderRepository.java": `package com.acme.orders.ports;\n\nimport com.acme.orders.domain.Order;\n\npublic interface OrderRepository {\n    Order save(Order order);\n}`,
  "src/main/java/com/acme/orders/ports/StockPort.java": `package com.acme.orders.ports;\n\nimport com.acme.orders.domain.Order;\n\npublic interface StockPort {\n    boolean reserve(Order order);\n}`,
};

const WRITES = {
  ".specify/memory/constitution.md": (inp) =>
    `# Orders Service Constitution\n\n## Core principles\n1. Every public service method has a unit test.\n2. No secrets in source; read them from the vault at run time.\n3. Follow acme-java-style.\n${inp ? `\n## From the team\n- ${inp}\n` : ""}\n## Governance\nChanges to this file need two approvals.`,
  "specs/001-orders/spec.md": (inp) =>
    `# Feature: Place an order\n\n## User story\n${inp || "As a customer I can place an order so that stock is reserved."}\n\n## Acceptance\n- Given stock, when I order, then an OrderPlaced event is emitted.\n- Given no stock, the order is rejected with a reason.\n- [NEEDS CLARIFICATION] partial shipments\n- [NEEDS CLARIFICATION] currency`,
  "specs/001-orders/plan.md": (inp) =>
    `# Plan\n\n- ${inp || "Java 21, Spring Boot 3"}\n- PostgreSQL via Spring Data JPA\n- Kafka for OrderPlaced\n- Hexagonal: domain / application / adapters\n\nConstitution check: passed`,
  "specs/001-orders/data-model.md": () =>
    `# Data model\n\n- Order(id, lines, status)\n- OrderLine(sku, quantity, unitPrice)`,
  "specs/001-orders/tasks.md": () =>
    `# Tasks\n\n- [ ] T001 Create Order aggregate\n- [ ] T002 [P] OrderRepository port\n- [ ] T003 PlaceOrderService with stock check\n- [ ] T004 Kafka publisher adapter\n- [ ] T005 REST controller`,
  "src/main/java/com/acme/orders/domain/Order.java": () =>
    `package com.acme.orders.domain;\n\nimport java.math.BigDecimal;\nimport java.util.List;\nimport java.util.UUID;\n\n/** Order aggregate. Generated from specs/001-orders. */\npublic final class Order {\n    private final UUID id;\n    private final List<OrderLine> lines;\n    private OrderStatus status = OrderStatus.NEW;\n\n    public Order(UUID id, List<OrderLine> lines) {\n        if (lines.isEmpty()) throw new IllegalArgumentException("an order needs at least one line");\n        this.id = id;\n        this.lines = List.copyOf(lines);\n    }\n\n    public BigDecimal total() {\n        return lines.stream().map(OrderLine::subtotal).reduce(BigDecimal.ZERO, BigDecimal::add);\n    }\n\n    public void place() { this.status = OrderStatus.PLACED; }\n    public UUID id() { return id; }\n    public OrderStatus status() { return status; }\n}`,
  "src/main/java/com/acme/orders/domain/OrderLine.java": () =>
    `package com.acme.orders.domain;\n\nimport java.math.BigDecimal;\n\npublic record OrderLine(String sku, int quantity, BigDecimal unitPrice) {\n    public BigDecimal subtotal() {\n        return unitPrice.multiply(BigDecimal.valueOf(quantity));\n    }\n}`,
  "src/main/java/com/acme/orders/application/PlaceOrderService.java": () =>
    `package com.acme.orders.application;\n\nimport com.acme.orders.domain.Order;\nimport com.acme.orders.ports.OrderRepository;\nimport com.acme.orders.ports.StockPort;\n\npublic class PlaceOrderService {\n    private final OrderRepository orders;\n    private final StockPort stock;\n\n    public PlaceOrderService(OrderRepository orders, StockPort stock) {\n        this.orders = orders;\n        this.stock = stock;\n    }\n\n    // Rule R-014: reject when any line is out of stock\n    public Order place(Order order) {\n        if (!stock.reserve(order)) {\n            throw new IllegalStateException("out of stock");\n        }\n        order.place();\n        return orders.save(order);\n    }\n}`,
};

const SCRIPT = {
  constitution: [
    ["Read", ".codegen/skills/global/acme-java-style/SKILL.md"],
    ["Write", ".specify/memory/constitution.md"],
    [
      "say",
      "Drafted a constitution with 3 core principles (testing, secrets, style) and a governance section.",
    ],
  ],
  specify: [
    ["Read", "inputs/context-diagram.drawio"],
    ["Write", "specs/001-orders/spec.md"],
    [
      "say",
      "Wrote the spec: 1 user story, 2 acceptance scenarios. Marked 2 items [NEEDS CLARIFICATION]: partial shipments, currency.",
    ],
  ],
  clarify: [
    ["say", "Q1: Are partial shipments allowed?  Q2: Single currency or multi-currency?"],
    ["Edit", "specs/001-orders/spec.md"],
    ["say", "Recorded your answers in the Clarifications section."],
  ],
  plan: [
    ["Read", "specs/001-orders/spec.md"],
    ["Write", "specs/001-orders/plan.md"],
    ["Write", "specs/001-orders/data-model.md"],
    ["say", "Plan: Java 21, Spring Boot 3, PostgreSQL, Kafka, hexagonal layout. Constitution check passed."],
  ],
  tasks: [
    ["Write", "specs/001-orders/tasks.md"],
    ["say", "Broke the plan into 5 tasks, 1 parallel. Tests come first for each service."],
  ],
  analyze: [
    ["Read", "specs/001-orders/spec.md"],
    ["Read", "specs/001-orders/plan.md"],
    ["Read", "specs/001-orders/tasks.md"],
    [
      "say",
      "Analysis: 0 critical, 1 medium (FR-004 has no task), 2 low. No constitution conflicts. Ready to implement after adding a task for FR-004.",
    ],
  ],
  implement: [
    ["Write", "src/main/java/com/acme/orders/domain/Order.java"],
    ["Write", "src/main/java/com/acme/orders/domain/OrderLine.java"],
    ["Write", "src/main/java/com/acme/orders/application/PlaceOrderService.java"],
    ["ext", "gen-dto"],
    ["say", "Implemented T001–T003. T004–T005 are left for the next pass."],
  ],
};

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
const MOCK_TRACKS = {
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
const trackWf = (id) => {
  const [name, usd, steps] = MOCK_TRACKS[id];
  return {
    version: 1,
    id,
    name,
    budget: { maxTokens: 1500000, maxUsd: usd, maxPremiumRequests: 20 },
    steps: steps.map(([sid, title, cmd, input]) => ({ ...step(sid, title, "", "", ""), cmd, input })),
  };
};
const specKit = () => ({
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

const ext = (o) => ({
  kind: "script",
  scope: "project",
  status: "tested",
  lang: "Bash",
  params: [],
  secrets: [],
  perms: ["read files"],
  revision: 1,
  approved: true,
  ...o,
});
function seed() {
  return {
    root: "~/src/orders-service",
    profile: {
      lang: "Java",
      build: "Maven",
      global: ["global:skill:acme-java-style", "global:skill:security-baseline"],
      globalMode: "incremental",
      project: ["project:skill:orders-domain", "project:script:gen-dto.sh"],
      projectMode: "incremental",
      folders: [
        { path: ".codegen/rules", note: "Functionality rules (exportable)" },
        { path: ".codegen/skills/global", note: "Corporate skills, read-only copy" },
        { path: ".codegen/skills/project", note: "Project skills" },
        { path: ".codegen/scripts", note: "Deterministic scripts" },
        { path: ".codegen/tools", note: "Tools and extensions" },
      ],
      foldersMode: "incremental",
      diagrams: { context: "inputs/context-diagram.drawio" },
      rules: [
        { id: "R-001", text: "Every aggregate exposes an id() accessor" },
        { id: "R-007", text: "Monetary values use BigDecimal, never double" },
        { id: "R-014", text: "Reject an order when any line is out of stock" },
      ],
    },
    wf: specKit(),
    files: clone(FILES),
    exts: [
      ext({
        name: "gen-dto",
        desc: "Regenerate DTOs from the OpenAPI file.",
        params: [{ name: "spec", type: "string", required: true, desc: "Path to openapi.yaml" }],
        perms: ["read files", "write src/"],
        command: "bash .codegen/tools/project/gen-dto.sh {{spec}}",
        scriptPath: ".codegen/tools/project/gen-dto.sh",
        script:
          '#!/usr/bin/env bash\nset -euo pipefail\nopenapi-generator generate -i "$1" -g java -o build/generated --global-property models',
        sampleTest: "Regenerate the DTOs",
        testPrompt: "Regenerate the DTOs",
        call: { spec: "api/openapi.yaml" },
        sampleOutput: "Generated 6 model classes in build/generated",
        guide: {
          summary: "Regenerates the Java DTOs from an OpenAPI file, so the code matches the API.",
          when: ["The OpenAPI file changed.", "Before a build that uses the generated models."],
          how: [
            "Give spec the path of the OpenAPI file.",
            "A later step can read the summary line it prints.",
          ],
          examples: [
            {
              title: "Regenerate from the main spec",
              text: "Runs the generator on the project's OpenAPI file.",
              args: { spec: "api/openapi.yaml" },
              sample: "",
              result: "Generated 6 model classes in build/generated",
            },
          ],
        },
      }),
      ext({
        name: "sonar-scan",
        desc: "Run the corporate Sonar quality gate and return blocking issues.",
        scope: "global",
        secrets: [{ name: "SONAR_TOKEN", desc: "Sonar token" }],
        perms: ["read files", "network: sonar.acme.internal"],
        command: "bash .codegen/tools/global/sonar-scan.sh",
        script:
          '#!/usr/bin/env bash\nset -euo pipefail\n./mvnw -q sonar:sonar -Dsonar.token="$SONAR_TOKEN" -Dsonar.qualitygate.wait=true -Dsonar.format=json',
        sampleTest: "Does this pass the quality gate?",
        testPrompt: "Does this pass the quality gate?",
        call: {},
        sampleOutput: JSON.stringify(
          {
            gate: "FAILED",
            summary: { errors: 2, warnings: 5 },
            issues: [
              {
                rule: "java:S2259",
                severity: "BLOCKER",
                file: "src/main/java/com/acme/orders/domain/Order.java",
                line: 42,
                message: "Possible null pointer",
              },
              {
                rule: "java:S1192",
                severity: "MINOR",
                file: "src/main/java/com/acme/orders/api/OrderController.java",
                line: 18,
                message: "Duplicated string literal",
              },
            ],
          },
          null,
          2,
        ),
        output: {
          type: "object",
          properties: {
            gate: { type: "string", enum: ["PASSED", "FAILED"], description: "quality gate result" },
            summary: {
              type: "object",
              properties: {
                errors: { type: "integer", description: "blocking issues" },
                warnings: { type: "integer" },
              },
            },
            issues: {
              type: "array",
              items: {
                type: "object",
                properties: {
                  rule: { type: "string" },
                  severity: { type: "string", enum: ["BLOCKER", "CRITICAL", "MAJOR", "MINOR", "INFO"] },
                  file: { type: "string", description: "path in the project" },
                  line: { type: "integer" },
                  message: { type: "string" },
                },
              },
            },
          },
          required: ["gate", "summary", "issues"],
        },
      }),
    ],
    runs: [],
    events: {},
    pkg: {
      proxy: { http: "", https: "", noProxy: "" },
      caFile: "",
      npm: { registry: "" },
      pip: { indexUrl: "", extraIndexUrl: "", trustedHost: "" },
      go: { proxy: "", private: "", noSumDb: "", sumDb: "", insecure: "", toolchain: "" },
      maven: { mirrorUrl: "", mirrorOf: "" },
      applyToAgents: false,
    },
    ledger: [
      {
        at: "2026-11-04T15:00:00Z",
        workspace: "~/src/billing-api",
        step: "implement",
        state: "done",
        steps: 6,
        files_created: 23,
        input_tokens: 412000,
        output_tokens: 38000,
        cost_usd: 2.41,
        premium_requests: 0,
        model_calls: 61,
      },
      {
        at: "2026-11-02T10:00:00Z",
        workspace: "~/src/inventory-sync",
        step: "tasks",
        state: "failed",
        steps: 4,
        files_created: 9,
        input_tokens: 150000,
        output_tokens: 12000,
        cost_usd: 0.88,
        premium_requests: 0,
        model_calls: 22,
      },
      {
        at: "2026-11-05T09:30:00Z",
        workspace: "~/src/billing-api",
        workflow: "chat:billing-questions",
        step: "answer",
        state: "done",
        input_tokens: 64000,
        output_tokens: 2100,
        cost_usd: 0.31,
        model_calls: 3,
      },
      {
        at: "2026-11-05T11:00:00Z",
        workspace: "~/src/billing-api",
        workflow: "flow-designer",
        step: "design",
        state: "done",
        input_tokens: 22000,
        output_tokens: 3000,
        cost_usd: 0.12,
        model_calls: 1,
      },
    ],
  };
}

// demoUsage: a month of made-up AI use for the browser preview's Metrics
// (seeded, so it is the same every time)
let demoCache = null;
function demoUsage() {
  if (demoCache) return demoCache;
  let seed = 7;
  const rnd = () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;
  const pick = (xs) => xs[Math.floor(rnd() * xs.length)];
  const kinds = [
    [0.22, "flow:nightly-orders", "flow", 30],
    [0.12, "flow:ticket-summary", "flow", 15],
    [0.2, "chat:orders-chat", "answer", 0],
    [0.2, "playground", "playground", 0],
    [0.08, "flow-designer", "design", 0],
    [0.06, "tools", "generate", 0],
    [0.04, "chat-memory", "compact", 0],
    [0.08, "default", "plan", 0],
  ];
  const models = ["claude-sonnet-5-5", "claude-sonnet-5-5", "claude-opus-5-5", "claude-haiku-5-5"];
  const projects = [
    "~/src/orders-service",
    "~/src/orders-service",
    "~/src/billing-api",
    "~/src/inventory-sync",
  ];
  const now = Date.now(),
    out = [];
  for (let d = 30; d >= 0; d--) {
    const day = new Date(now - d * 864e5);
    const weekend = [0, 6].includes(day.getDay());
    const n = Math.round((weekend ? 3 : 14) * (0.6 + rnd() * 0.8) * (1 + (30 - d) / 60));
    for (let i = 0; i < n; i++) {
      let u = rnd(),
        k = kinds[0];
      for (const x of kinds) {
        if ((u -= x[0]) <= 0) {
          k = x;
          break;
        }
      }
      const t = new Date(day);
      t.setHours(
        weekend ? 10 + Math.floor(rnd() * 8) : 8 + Math.floor(rnd() * 11),
        Math.floor(rnd() * 60),
        0,
        0,
      );
      if (t.getTime() > now) continue;
      const model = pick(models),
        big = model.includes("opus") ? 3 : model.includes("haiku") ? 0.3 : 1;
      const inTok = Math.round((8000 + rnd() * 40000) * (k[2] === "flow" ? 1.6 : 1));
      const failed = rnd() < (k[2] === "flow" ? 0.09 : 0.03);
      out.push({
        at: t.toISOString(),
        workspace: pick(projects),
        workflow: k[1],
        step: k[2],
        agent: "claude",
        model,
        state: failed ? "failed" : "done",
        input_tokens: inTok,
        output_tokens: Math.round(inTok * (0.04 + rnd() * 0.06)),
        cached_tokens: Math.round(inTok * rnd() * 0.5),
        cost_usd: +((inTok / 1e6) * 3 * big + 0.002).toFixed(4),
        model_calls: 1 + Math.floor(rnd() * 6),
        tool_calls: Math.floor(rnd() * 8),
        minutes_saved: failed ? 0 : k[3],
        ...(k[2] === "flow"
          ? {
              minutes_each: k[3],
              units: 1,
              minutes_from: k[1].includes("ticket") ? "owner" : "estimate",
              review_minutes: failed || k[1].includes("ticket") ? 0 : 5,
            }
          : {}),
        duration_ms: Math.round(4000 + rnd() * 90000),
      });
    }
  }
  return (demoCache = out);
}

// where a ledger entry's AI was used (core ailedger.go sourceOf)
const SOURCES = [
  ["workflow", "Spec workflow"],
  ["ask", "Ask AI and Flows › Start"],
  ["flows", "Flow runs"],
  ["chats", "Chats"],
  ["designer", "Flow designer"],
  ["memory", "Chat memory"],
  ["tools", "Tools and scripts"],
];
const sourceOf = (e) => {
  const w = String(e.workflow || "");
  if (w.startsWith("flow:")) return "flows";
  if (w.startsWith("chat:")) return "chats";
  if (w === "playground") return "ask";
  if (w === "flow-designer") return "designer";
  if (w === "chat-memory") return "memory";
  if (w === "tools" || w === "tool-ai") return "tools";
  return "workflow";
};

const cap = (s) => String(s || "").replace(/^./, (c) => c.toUpperCase());

// how a flow run's hours were worked out (core.flowHoursHow)
function mockHoursHow(e) {
  if (e.state !== "done") return `the run did not finish (${e.state}): 0 h`;
  const h = +((e.minutes_saved || 0) / 60).toFixed(2);
  if (!e.minutes_each) return `${e.minutes_saved || 0} min = ${h} h`;
  const src = e.minutes_from === "owner" ? "set by the flow's owner" : "estimated from the flow's steps";
  const how =
    e.units > 1
      ? `${e.minutes_each} min × ${e.units} items = ${e.minutes_saved} min = ${h} h, ${src}`
      : `${e.minutes_saved} min = ${h} h, ${src}`;
  return e.review_minutes
    ? `${how}; less ${e.review_minutes} min of review: ${+((e.minutes_saved - e.review_minutes) / 60).toFixed(2)} h net`
    : how;
}

const HOURS = { constitution: 0.5, specify: 3, clarify: 1.5, plan: 4, tasks: 2, analyze: 1, implement: 14 };

// A minimal zip writer (stored, no compression) for the preview's download.
const CRC_T = (() => {
  const t = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    t[n] = c >>> 0;
  }
  return t;
})();
const crc32 = (d) => {
  let c = 0xffffffff;
  for (let i = 0; i < d.length; i++) c = CRC_T[(c ^ d[i]) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
};
function zipStore(entries) {
  const enc = new TextEncoder(),
    parts = [],
    central = [];
  let off = 0;
  const le = (n, b) => {
    const a = new Uint8Array(b);
    for (let i = 0; i < b; i++) a[i] = (n >>> (8 * i)) & 0xff;
    return a;
  };
  for (const e of entries) {
    const name = enc.encode(e.name),
      crc = crc32(e.data),
      sz = e.data.length;
    const head = [
      le(0x04034b50, 4),
      le(20, 2),
      le(0x0800, 2),
      le(0, 2),
      le(0, 2),
      le(0x21, 2),
      le(crc, 4),
      le(sz, 4),
      le(sz, 4),
      le(name.length, 2),
      le(0, 2),
      name,
    ];
    central.push([
      le(0x02014b50, 4),
      le(20, 2),
      le(20, 2),
      le(0x0800, 2),
      le(0, 2),
      le(0, 2),
      le(0x21, 2),
      le(crc, 4),
      le(sz, 4),
      le(sz, 4),
      le(name.length, 2),
      le(0, 2),
      le(0, 2),
      le(0, 2),
      le(0, 2),
      le(0, 4),
      le(off, 4),
      name,
    ]);
    parts.push(...head, e.data);
    off += head.reduce((n, a) => n + a.length, 0) + sz;
  }
  const cd = central.flat(),
    cdLen = cd.reduce((n, a) => n + a.length, 0);
  const all = [
    ...parts,
    ...cd,
    le(0x06054b50, 4),
    le(0, 2),
    le(0, 2),
    le(entries.length, 2),
    le(entries.length, 2),
    le(cdLen, 4),
    le(off, 4),
    le(0, 2),
  ];
  const out = new Uint8Array(all.reduce((n, a) => n + a.length, 0));
  let p = 0;
  for (const a of all) {
    out.set(a, p);
    p += a.length;
  }
  return out;
}

// the mock's secrets key (Settings › Secrets)
const S_KEY = { store: "file", locked: false, pass: "" };

// core trackpersonas.go: each existing-project step's lead, by command
const TRACK_LEADS = {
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
function mockTrackLeads(id) {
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
// the demo's code map (core codemap.go): Discover's index of the code, its
// unit pages and glossary, with two links that lead nowhere until Fix
const J = "src/main/java/com/acme/orders/";
const MOCK_UNITS = [
  [
    "orders.domain.Order",
    "class",
    "domain",
    J + "domain/Order.java",
    8,
    "An order: its lines, status and total; refuses lines once placed",
    ["EX-001", "EX-002"],
    ["OrderTest::totalsLines", "OrderTest::refusesLinesWhenPlaced"],
  ],
  [
    "orders.domain.OrderLine",
    "record",
    "domain",
    J + "domain/OrderLine.java",
    5,
    "One product, quantity and unit price; its subtotal",
    ["EX-001"],
    ["OrderTest::totalsLines"],
  ],
  [
    "orders.domain.OrderStatus",
    "enum",
    "domain",
    J + "domain/OrderStatus.java",
    3,
    "DRAFT, PLACED, PAID, SHIPPED, CANCELLED",
    [],
    [],
  ],
  [
    "orders.application.PlaceOrderService",
    "class",
    "application",
    J + "application/PlaceOrderService.java",
    240,
    "Places an order: reserves stock, saves it, publishes OrderPlaced",
    ["EX-003", "EX-004"],
    ["PlaceOrderServiceTest::reservesStock"],
  ],
  [
    "orders.ports.OrderRepository",
    "interface",
    "ports",
    J + "ports/OrderRepository.java",
    6,
    "Saves and finds orders (JPA adapter in infra)",
    ["EX-003"],
    [],
  ],
];
const MOCK_BASE = {
  "baseline/index.md": `# Index of the code

## Modules

| Module | Path | What it is for | Page |
|---|---|---|---|
| domain | ${J}domain/ | Orders and their rules | [domain](code-units/domain.md) |
| application | ${J}application/ | Use cases | [application](code-units/application.md) |
| ports | ${J}ports/ | What the domain needs from outside | [ports](code-units/ports.md) |

## Code units

| Unit | Kind | Where | What it does | Requirements | Tests |
|---|---|---|---|---|---|
${MOCK_UNITS.map(([id, k, m, f, l, w, r, t]) => `| [${id}](code-units/${m}.md#${id.replace(/\./g, "").toLowerCase()}) | ${k} | ${f}:${l} | ${w} | ${r.join(", ")} | ${t.join(", ") || "no test"} |`).join("\n")}

## Coverage

domain, application and ports in full. The infra adapters (JPA, Kafka) are not yet: the input asked for the order flow first.
`,
  "baseline/code-units/domain.md": `# domain

### orders.domain.Order

- Where: ${J}domain/Order.java:8, class
- What it does: holds the lines, the status and the total; addLine refuses once the order is placed.
- Purpose: the order aggregate (EX-001, EX-002).
- Special: the total is recomputed on each read, not stored; equality by id only.
- Uses / used by: [OrderLine](#ordersdomainorderline), [OrderStatus](#ordersdomainorderstatus) · used by [PlaceOrderService](application.md#ordersapplicationplaceorderservice)
- Tests: OrderTest::totalsLines, OrderTest::refusesLinesWhenPlaced

### orders.domain.OrderLine

- Where: ${J}domain/OrderLine.java:5, record
- What it does: a product, quantity and unit price; subtotal = quantity × price.
- Special: money is a bare long in cents (see conventions.md).

### orders.domain.OrderStatus

- Where: ${J}domain/OrderStatus.java:3, enum
- Special: nothing special.
`,
  "baseline/code-units/application.md": `# application

### orders.application.PlaceOrderService

- Where: ${J}application/PlaceOrderService.java, class
- What it does: reserves stock, saves the order, publishes OrderPlaced.
- Special: one transaction; the event is published after commit; a stock failure rolls back [UNSURE].
`,
  "baseline/code-units/ports.md": `# ports

### orders.ports.OrderRepository

- Where: ${J}ports/OrderRepository.java:6, interface

### orders.ports.StockPort

- Where: ${J}ports/StockPort.java, interface
- What it does: reserves and releases stock in the warehouse service.
`,
  "baseline/glossary.md": `# Glossary

| Term | Meaning | Other names | Code units | Requirements |
|---|---|---|---|---|
| Order | What a customer buys in one checkout | purchase, basket once placed | orders.domain.Order | EX-001 |
| Line | One product and its quantity in an order | item | orders.domain.OrderLine | EX-001 |
| Reservation | Stock held for a placed order until it ships | hold | orders.ports.StockPort | EX-003 |
`,
};
function mockCodeMap(db) {
  for (const [p, t] of Object.entries(MOCK_BASE)) if (db.files && !(p in db.files)) db.files[p] = t;
  const fixed = !!db.codeMapFixed;
  const units = MOCK_UNITS.map(([id, kind, module, file, line, summary, requirements, tests]) => ({
    id,
    kind,
    module,
    file,
    line: fixed && line === 240 ? 12 : line,
    summary,
    doc: `baseline/code-units/${module}.md`,
    docLine: 3,
    requirements,
    tests,
  }));
  if (fixed)
    units.push({
      id: "orders.ports.StockPort",
      kind: "interface",
      module: "ports",
      file: J + "ports/StockPort.java",
      line: 5,
      summary: "Reserves and releases stock in the warehouse service",
      doc: "baseline/code-units/ports.md",
      docLine: 7,
      requirements: ["EX-003"],
      tests: [],
    });
  return {
    path: "baseline",
    exists: true,
    commit: "4f2a9c1e07",
    current: true,
    modules: [
      ["domain", "Orders and their rules"],
      ["application", "Use cases"],
      ["ports", "What the domain needs from outside"],
    ].map(([name, purpose]) => ({
      name,
      path: `${J}${name}/`,
      purpose,
      doc: `baseline/code-units/${name}.md`,
      units: units.filter((u) => u.module === name).length,
    })),
    units,
    coverage: MOCK_BASE["baseline/index.md"].split("## Coverage")[1].trim(),
    glossary: [
      {
        term: "Order",
        meaning: "What a customer buys in one checkout",
        aliases: "purchase, basket once placed",
        units: ["orders.domain.Order"],
        requirements: ["EX-001"],
      },
      {
        term: "Line",
        meaning: "One product and its quantity in an order",
        aliases: "item",
        units: ["orders.domain.OrderLine"],
        requirements: ["EX-001"],
      },
      {
        term: "Reservation",
        meaning: "Stock held for a placed order until it ships",
        aliases: "hold",
        units: ["orders.ports.StockPort"],
        requirements: ["EX-003"],
      },
    ],
    problems: fixed
      ? []
      : [
          {
            doc: "baseline/index.md",
            line: 17,
            unit: "orders.application.PlaceOrderService",
            link: J + "application/PlaceOrderService.java:240",
            why: "the file has 31 lines",
          },
          {
            doc: "baseline/code-units/ports.md",
            line: 7,
            unit: "orders.ports.StockPort",
            why: "this unit is not in index.md",
          },
          {
            doc: "baseline/glossary.md",
            line: 7,
            unit: "Reservation",
            link: "orders.ports.StockPort",
            why: "no code unit orders.ports.StockPort in index.md",
          },
        ],
  };
}
// the questions a demo track step leaves open (core openquestions.go)
const DEMO_QUESTIONS = {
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

export function createMockBackend(methods) {
  let db;
  // the hours per spec workflow step: the team's where it set them (core.stepHours)
  const stepHrs = () => ({ ...HOURS, ...(db.stepHours?.hours || {}) });
  try {
    db = JSON.parse(localStorage.getItem(KEY) || "null");
  } catch {
    db = null;
  }
  if (!db || !db.wf) db = seed();
  if (db.wf.name === "Spec Kit") db.wf.name = "Spec workflow";
  // the sample Change report's code, for demo data saved before it existed
  for (const p of ["checkout/pay.go", "wallet/credit.go", "orders/payment.go", "orders/refund.go"])
    if (db.files && !(p in db.files)) db.files[p] = FILES[p];
  // Analyze (between Tasks and Implement) for workflows saved before it existed
  if (db.wf.id === "speckit" && !db.wf.steps.some((x) => x.id === "analyze")) {
    const k = db.wf.steps.findIndex((x) => x.id === "implement");
    if (k > 0)
      db.wf.steps.splice(k, 0, {
        ...specKit().steps.find((x) => x.id === "analyze"),
        options: { ...db.wf.steps[0].options },
        status: db.wf.steps[k].status === "done" ? "done" : "pending",
      });
  }
  // Verify (after Implement) for workflows saved before it existed
  if (db.wf.id === "speckit" && !db.wf.steps.some((x) => x.id === "verify")) {
    const impl = db.wf.steps.find((x) => x.id === "implement");
    if (impl && db.wf.steps[db.wf.steps.length - 1] === impl)
      db.wf.steps.push({
        ...specKit().steps.find((x) => x.id === "verify"),
        options: { ...db.wf.steps[0].options },
        status: impl.status === "done" ? "done" : "pending",
      });
  }
  // Document (optional, after Verify) for workflows saved before it existed
  if (db.wf.id?.startsWith("speckit") && !db.wf.steps.some((x) => x.id === "document")) {
    const v = db.wf.steps.find((x) => x.id === "verify");
    if (v && db.wf.steps[db.wf.steps.length - 1] === v)
      db.wf.steps.push({
        ...specKit().steps.find((x) => x.id === "document"),
        options: { ...db.wf.steps[0].options },
      });
  }
  const persist = () => {
    try {
      localStorage.setItem(KEY, JSON.stringify(db));
    } catch {
      /* ignore */
    }
  };
  const listeners = new Set();
  // Settings › Signed-in sites
  const mockBrowser = {
    domains: ["wiki.example.com"],
    chrome: "/Applications/Google Chrome.app",
    signInOpen: false,
    session: false,
    signIns: [],
    checking: "",
  };

  const mockTestRead = async (url) => {
    await new Promise((r) => setTimeout(r, 700));
    const t = { ok: false, url, ms: 700 };
    let u;
    try {
      u = new URL(url);
    } catch {
      return { ...t, problem: "other", error: "url must be an absolute http(s) address" };
    }
    const on = (h, list) => list.some((d) => h === d || h.endsWith("." + d));
    const h = u.hostname;
    if (!mockBrowser.domains.length)
      return {
        ...t,
        problem: "other",
        error: "no site is allowed yet: the person adds the domains in Settings › Signed-in sites",
      };
    if (!on(h, mockBrowser.domains))
      return {
        ...t,
        problem: "notallowed",
        error: `${h} is not on the allowlist (Settings › Signed-in sites allows ${mockBrowser.domains.join(", ")})`,
      };
    const idp = "login.microsoftonline.com";
    if (!mockBrowser.session) {
      if (!on(idp, mockBrowser.signInHosts || []))
        return {
          ...t,
          problem: "provider",
          host: idp,
          error: `${h} sent the browser to ${idp}, which is not on the allowlist: most likely its sign-in page (sign in from Settings › Signed-in sites, and add the sign-in provider there), or a site it needs that can be added there`,
        };
      return {
        ...t,
        problem: "signin",
        error: `the sign-in has expired: ${h} needs a sign-in at ${idp}. The person signs in again from Settings › Signed-in sites`,
      };
    }
    // an app that never shows text to a read (/empty): the old view broke on it
    if (u.pathname.startsWith("/empty")) return { ...t, ok: true, url: u.href, title: "App", ms: 8200 };
    const text = `Team wiki\n\nWelcome back. Recent pages:\n- Release checklist (updated today)\n- On-call rota\n- Architecture overview\n\nRevenue dashboard: Q4 on track.`;
    return {
      ...t,
      ok: true,
      url: u.origin + (u.pathname || "/"),
      title: "Home · " + h,
      chars: text.length,
      preview: text,
      ms: 1840,
    };
  };
  // what a read found about its site's sign-in (browser.noteRead)
  const mockNoteRead = (url, r) => {
    let h;
    try {
      h = new URL(url).hostname;
    } catch {
      return;
    }
    const site = mockBrowser.domains
      .filter((d) => h === d || h.endsWith("." + d))
      .sort((a, b) => b.length - a.length)[0];
    if (!site) return;
    if (!r.ok && r.problem !== "signin" && r.problem !== "provider" && mockBrowser.checking !== site) return;
    const rec = { domain: site, at: new Date().toISOString(), ok: !!r.ok };
    if (!r.ok) Object.assign(rec, { problem: r.problem, error: r.error });
    mockBrowser.signIns = [...mockBrowser.signIns.filter((x) => x.domain !== site), rec].sort((a, b) =>
      a.domain.localeCompare(b.domain),
    );
  };
  const secrets = {};
  // environment variables the preview pretends are exported in ~/.zshrc
  const ENV = { SONAR_TOKEN: "sonar-preview-token", PGHOST: "localhost", PGUSER: "orders_ro" };
  const pendingAsks = new Map();
  const pendingPerms = new Map();
  // approvals (core/approvals.go): the project's rules, each conversation's
  // "allowed in this conversation" tools, which conversation a run is in,
  // and the live prompt run's policy
  const permRules = [];
  const convAllowed = {};
  const runConv = {};
  let curPolicy = null;
  const hostOf = (u) => {
    try {
      return new URL(u).hostname;
    } catch {
      return "";
    }
  };
  const ruleAllows = (tool, target) =>
    permRules.some(
      (r) =>
        r.tool === tool &&
        (!r.match ||
          (r.kind === "host"
            ? hostOf(target) === r.match || hostOf(target).endsWith("." + r.match)
            : target.startsWith(r.match))),
    );
  const cxProject = {}; // Copilot extensions loaded into the preview project
  const infoOf0 = (s) => {
    const src = s.source || "auto",
      env = s.env || s.name,
      envSet = env in ENV,
      inSession = s.name in secrets;
    const via =
      src === "env"
        ? envSet
          ? "env"
          : "missing"
        : src === "session"
          ? inSession
            ? "session"
            : "missing"
          : src === "ask"
            ? inSession
              ? "session"
              : "ask"
            : inSession
              ? "session"
              : envSet
                ? "env"
                : "ask";
    return { name: s.name, source: src, env, envSet, via };
  };
  // a project secret of the same name is used after this session's value (secrets.go)
  const infoOf = (s) => {
    const st = infoOf0(s);
    const src = s.source || "auto";
    if (!(s.name in secrets) && (db.projectSecrets || {})[s.name] && ["auto", "ask", "session"].includes(src))
      return { ...st, via: "project" };
    return st;
  };
  // like Hub.ResolveSecrets: session → env → ask the user through the UI
  const resolveSecrets = async (tool, list) => {
    const vals = {},
      ask = [];
    for (const s of list || []) {
      const st = infoOf(s);
      if (st.via === "session") vals[s.name] = secrets[s.name];
      else if (st.via === "project") vals[s.name] = db.projectSecrets[s.name].value;
      else if (st.via === "env") vals[s.name] = ENV[st.env];
      else if (st.via === "ask") ask.push(s);
      else
        throw new Error(
          st.source === "env"
            ? `environment variable ${st.env} is not set (needed for ${s.name})`
            : `${s.name} has no value for this session`,
        );
    }
    if (ask.length) {
      const id = Math.random().toString(16).slice(2);
      const answer = await new Promise((res) => {
        pendingAsks.set(id, res);
        emit({
          type: "secret.request",
          id,
          tool: tool.name,
          secrets: ask,
          reason: tool.desc,
          summary: `${tool.name} needs ${ask.map((x) => x.name).join(", ")}`,
        });
      });
      pendingAsks.delete(id);
      emit({ type: "secret.resolved", id, ok: !answer.cancel });
      if (answer.cancel) throw new Error("you declined to provide " + ask.map((x) => x.name).join(", "));
      if (answer.remember) Object.assign(secrets, answer.values);
      Object.assign(vals, answer.values);
    }
    return vals;
  };
  let agent = "claude",
    live = null;
  const emit = (e) => {
    e.ts ||= now();
    listeners.forEach((f) => f(e));
  };

  const libraries = () => {
    const out = [];
    for (const p of Object.keys(db.files)) {
      let m;
      if ((m = p.match(/^\.codegen\/skills\/(global|project)\/([^/]+)\/SKILL\.md$/))) {
        const dir = `.codegen/skills/${m[1]}/${m[2]}`;
        const files = Object.keys(db.files)
          .filter(
            (f) =>
              f.startsWith(dir + "/") &&
              f !== p &&
              !f
                .slice(dir.length + 1)
                .split("/")
                .some((x) => x.startsWith(".")),
          )
          .map((f) => f.slice(dir.length + 1))
          .sort();
        out.push({
          id: `${m[1]}:skill:${m[2]}`,
          name: m[2],
          kind: "skill",
          scope: m[1],
          path: p,
          dir,
          files,
          note:
            (db.files[p].match(/description: (.*)/) || [])[1] ||
            (db.files[p].split("\n").find((x) => x.trim() && x.trim() !== "---") || "").replace(/^#+\s*/, ""),
        });
      } else if ((m = p.match(/^\.codegen\/skills\/(global|project)\/([^/]+)\.md$/)))
        out.push({
          id: `${m[1]}:skill:${m[2]}`,
          name: m[2],
          kind: "skill",
          scope: m[1],
          path: p,
          note: db.files[p].replace(/^#\s*/, "").split("\n")[0],
        });
      else if ((m = p.match(/^\.codegen\/scripts\/([^/]+)$/)))
        out.push({
          id: `project:script:${m[1]}`,
          name: m[1],
          kind: "script",
          scope: "project",
          path: p,
          note: (db.files[p].split("\n")[1] || "").replace(/^#\s*/, ""),
        });
    }
    // project skills: their saved versions, and the one the folder holds
    for (const l of out) {
      const m = l.kind === "skill" && l.scope === "project" && db.skillMeta?.[l.name];
      if (!m) continue;
      l.versions = [...m.versions].reverse().map((v) => v.version);
      l.version = m.current && m.hash === snapHash(skillSnap(l)) ? m.current : "";
    }
    return out;
  };
  // --- admin (browser preview: no real crypto; the desktop app signs with Ed25519) ---
  const AKEY = "codegen.mock.admin.v1";
  let adm;
  try {
    adm = JSON.parse(localStorage.getItem(AKEY) || "null");
  } catch {
    adm = null;
  }
  adm ||= {
    key: null,
    managed: [
      {
        name: "corp-sonar-gate",
        desc: "Run the corporate Sonar quality gate on this project.",
        kind: "script",
        lang: "Bash",
        params: [],
        secrets: [{ name: "SONAR_TOKEN", desc: "Sonar token", source: "" }],
        perms: ["read files", "network: sonar.acme.internal"],
        command: "bash .codegen/tools/corp-sonar-gate.sh",
        script:
          "#!/usr/bin/env bash\nset -euo pipefail\n./mvnw -q sonar:sonar -Dsonar.token=\"$SONAR_TOKEN\" -Dsonar.qualitygate.wait=true && echo 'Quality gate: PASSED'\n",
        sampleTest: "Does this pass the quality gate?",
        call: {},
        sampleOutput: "Quality gate: PASSED (0 blocking issues)",
        managed: {
          version: 3,
          signedBy: "sw1-4f2a9c1e7b3d5a60",
          signer: "Platform team",
          signedAt: "2026-11-02T09:00:00Z",
          status: "verified",
        },
      },
    ],
  };
  let unlocked = false;
  adm.libs ||= [];
  // corporate libraries: copy the catalog into the project, drop retired ones
  const syncLibs = () => {
    db.mlibs ||= [];
    const clear = (n) => {
      for (const f of Object.keys(db.files))
        if (f.startsWith(`.codegen/skills/global/${n}/`)) delete db.files[f];
    };
    for (const l of adm.libs) {
      if (db.mlibs.includes(l.name)) clear(l.name);
      db.files[`.codegen/skills/global/${l.name}/SKILL.md`] = l.content;
      for (const [f, c] of Object.entries(l.files || {}))
        db.files[`.codegen/skills/global/${l.name}/${f}`] = c;
    }
    for (const n of db.mlibs) if (!adm.libs.some((l) => l.name === n)) clear(n);
    db.mlibs = adm.libs.map((l) => l.name);
    persist();
  };
  const annotated = () => {
    syncLibs();
    return libraries().map((l) => {
      const m = l.scope === "global" && adm.libs.find((x) => x.name === l.name);
      return m
        ? {
            ...l,
            note: m.desc || l.note,
            managed: {
              version: m.version,
              signer: m.signer,
              signedAt: m.signedAt,
              status: "verified",
              source: "app",
            },
          }
        : l;
    });
  };
  // versions of project skills (core/skillversions.go): copies of the
  // skill's files under .codegen/skill-versions/<name>/<version>/
  const vmeta = (n) => ((db.skillMeta ||= {})[n] ||= { current: "", hash: "", versions: [] });
  const projSkill = (n) => {
    const l = libraries().find((x) => x.kind === "skill" && x.scope === "project" && x.name === n);
    if (!l) throw new Error(`no project skill called "${n}"`);
    return l;
  };
  function skillSnap(l) {
    const s = { "SKILL.md": db.files[l.path] };
    for (const f of l.files || []) s[f] = db.files[l.dir + "/" + f];
    return s;
  }
  // a function declaration: libraries() above uses it
  function snapHash(s) {
    return JSON.stringify(Object.entries(s).sort());
  }
  const vList = (l) => {
    const m = vmeta(l.name),
      hash = snapHash(skillSnap(l)),
      current = m.current && m.hash === hash ? m.current : "";
    return {
      name: l.name,
      current,
      changed: !m.versions.some((v) => v.hash === hash),
      versions: [...m.versions].reverse().map((v) => {
        const dir = `.codegen/skill-versions/${l.name}/${v.version}`;
        return { ...v, dir, path: dir + "/SKILL.md", current: v.version === current };
      }),
    };
  };
  const saveVer = (l, version, source, note, auto) => {
    if (version && !/^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$/.test(version))
      throw new Error("a version name uses letters, digits, '.', '-' and '_', e.g. 1.2.0 or v3 (up to 40)");
    const m = vmeta(l.name),
      snap = skillSnap(l),
      hash = snapHash(snap);
    const same = m.versions.find((v) => v.hash === hash);
    if (same) {
      if (!auto) throw new Error(`this content is already saved as version ${same.version}`);
      Object.assign(m, { current: same.version, hash });
      return;
    }
    const taken = (v) => m.versions.some((x) => x.version.toLowerCase() === v.toLowerCase());
    if (!version) for (let n = m.versions.length + 1; taken((version = "v" + n)); n++);
    else if (taken(version)) {
      if (!auto) throw new Error(`${l.name} already has a version ${version}`);
      const base = version;
      for (let n = 2; taken(version); n++) version = `${base}-${n}`;
    }
    for (const [f, c] of Object.entries(snap))
      db.files[`.codegen/skill-versions/${l.name}/${version}/${f}`] = c;
    m.versions.push({ version, saved: new Date().toISOString(), source, note, hash });
    Object.assign(m, { current: version, hash });
  };
  const recordVer = (n, version, source) => {
    try {
      saveVer(projSkill(n), version, source, "", true);
    } catch {
      /* the skill itself is saved */
    }
  };
  const savAdm = () => {
    try {
      localStorage.setItem(AKEY, JSON.stringify(adm));
    } catch {
      /* ignore */
    }
  };
  const managedView = () =>
    adm.managed.map((t) => ({ ...clone(t), scope: "managed", status: "managed", approved: true }));
  const isManaged = (n) => adm.managed.some((t) => t.name === n);
  const refuse = (n) => {
    throw new Error(`${n} is a managed tool published by an admin; it cannot be changed here`);
  };
  const status = () => ({
    hasKey: !!adm.key,
    keyId: adm.key?.id,
    name: adm.key?.name,
    publicKey: adm.key?.pub,
    unlocked,
    keyTrusted: !!adm.key,
    trusted: [
      { id: "sw1-4f2a9c1e7b3d5a60", name: "Platform team", source: "policy", publicKey: "" },
      ...(adm.key ? [{ id: adm.key.id, name: adm.key.name, source: "local", publicKey: adm.key.pub }] : []),
    ],
    policyPath: "/Library/Application Support/SpecWright/policy.json",
    policyFound: true,
    allowLocal: true,
    managedFile: "~/Library/Application Support/codegen/managed-tools.json",
    machineCatalog: "/Library/Application Support/SpecWright/managed-tools.json",
  });
  const hash = (x) => [...x].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7).toString(16);

  const extensions = () => {
    const list = clone(db.exts);
    const pkg = (() => {
      try {
        return JSON.parse(db.files["package.json"] || "{}");
      } catch {
        return {};
      }
    })();
    for (const [k, v] of Object.entries(pkg.scripts || {})) {
      if (!k.startsWith("ext:")) continue;
      const name = k.slice(4),
        saved = list.find((e) => e.name === name);
      if (saved) {
        if (saved.script !== v) {
          saved.status = "needs approval";
          saved.approved = false;
        }
        continue;
      }
      list.push({
        name,
        desc: `npm script ${k}: ${v}`,
        kind: "npm",
        scope: "project",
        status: "needs approval",
        lang: "Node.js",
        command: "npm run --silent " + k,
        script: v,
        params: [],
        secrets: [],
        perms: ["runs Node.js"],
        revision: 1,
        approved: false,
      });
    }
    for (const n of Object.keys(cxProject)) {
      if (n !== "html-formatter" || list.some((e) => e.name === "format_html")) continue;
      list.push({
        name: "format_html",
        desc: "Format an existing HTML file in the current workspace with Prettier. Modifies the file in place; accepts a workspace-relative or absolute path.",
        kind: "copilot",
        scope: "project",
        status: "untested",
        lang: "Node.js",
        command: "copilot-extension .github/extensions/html-formatter/extension.mjs format_html",
        tool: "format_html",
        entry: "extension.mjs",
        dir: ".github/extensions/html-formatter",
        deps: ["prettier@3.6.2"],
        params: [
          {
            name: "path",
            type: "string",
            required: true,
            desc: "Path to an existing .html or .htm file inside the current workspace.",
          },
        ],
        secrets: [],
        perms: ["runs Node.js", "Copilot extension html-formatter"],
        revision: 1,
        approved: true,
        call: { path: "docs/report.html" },
        sampleOutput: "Formatted: docs/report.html",
        sampleTest: "Format docs/report.html",
      });
    }
    return [...managedView(), ...list.filter((e) => !isManaged(e.name))];
  };
  const wsState = () => ({
    root: db.root,
    name: db.root.split("/").pop(),
    profile: db.profile,
    libraries: annotated(),
    workflow: clone(db.wf),
    extensions: extensions(),
    fileCount: Object.keys(db.files).length,
    specKit: !!skInfo().initialized,
    speckit: skInfo(),
    projects: mockProjects(),
    storage: "local", // always on this computer (internal/storage, DataOutOfProjects)
    dataDir: "~/.flowwright/projects/" + db.root.split("/").pop() + "-3f9a1c0b2e",
  });
  // several Spec Kit projects per workspace, each with its own workflow (mirrors core/projects.go)
  const wfKey = (p) => (p ? "speckit@" + p : "speckit");
  function mockProjects() {
    const cur = db.profile.specProject || "",
      names = new Set();
    for (const f of Object.keys(db.files)) {
      const m = f.match(/^(?:([A-Za-z0-9][A-Za-z0-9._-]*)\/)?\.specify\//);
      if (m) names.add(m[1] || "");
    }
    if (cur) names.add(cur);
    return [...names]
      .sort((a, b) => ((a === "") !== (b === "") ? (a === "" ? -1 : 1) : a.localeCompare(b)))
      .map((n) => {
        const w = n === cur ? db.wf : (db.wfs || {})[wfKey(n)],
          done = w ? w.steps.filter((x) => x.status === "done").length : 0;
        return {
          name: n,
          label: n || db.root.split("/").pop() + " (top folder)",
          current: n === cur,
          done,
          steps: w ? w.steps.length : 0,
          next: w ? w.steps.find((x) => x.status !== "done")?.title || "" : "",
        };
      });
  }
  function selectProject(name) {
    if (live) throw new Error("finish or cancel the running step before switching project");
    const cur = db.profile.specProject || "";
    if (cur === name && db.wf.id === wfKey(name)) return;
    db.wfs ||= {};
    db.wfs[wfKey(cur)] = db.wf;
    let w = db.wfs[wfKey(name)];
    if (!w) {
      // a new project: the same choices, every step pending
      w = specKit();
      w.id = wfKey(name);
      w.model = db.wf.model;
      w.budget = clone(db.wf.budget);
      w.context = clone(db.wf.context || {});
      for (const st of w.steps) {
        const o = db.wf.steps.find((x) => x.id === st.id);
        if (o) Object.assign(st, { options: clone(o.options), gate: o.gate, retries: o.retries });
      }
    }
    db.wf = w;
    db.profile.specProject = name;
    persist();
  }
  // Spec Kit (mirrors internal/speckit): the bundled v1.4.0 template
  const SK_STEPS = [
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
  const SK_CORE = [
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
    ...["checklist", "constitution", "plan", "spec", "tasks"].map(
      (n) => `.specify/templates/${n}-template.md`,
    ),
    ".specify/workflows/speckit/workflow.yml",
  ];
  const skDir = (i) => (i === "copilot" ? ".github/skills" : ".claude/skills");
  const pd = () => (db.profile.specProject ? db.profile.specProject + "/" : ""); // the Spec Kit project folder
  const up = (p) => (pd() && p && !p.startsWith(pd()) ? "../" + p : p && pd() ? p.slice(pd().length) : p);
  // the Spec Kit download (the app fetches it through the proxy; the preview pretends)
  const skDl = { running: false, progress: "", error: "" };
  const skDownload = () => {
    if (skDl.running) return skDl.promise;
    Object.assign(skDl, { running: true, error: "", progress: "Looking up the latest Spec Kit release…" });
    skDl.promise = (async () => {
      for (const l of [
        "Downloading Spec Kit 1.4.0 with uv from https://github.com/github/spec-kit/archive/refs/tags/v1.4.0.zip…",
        "Running specify init for claude…",
        "Running specify init for copilot…",
      ]) {
        skDl.progress = l;
        await wait(900);
      }
      db.speckitAvailable = "1.4.0";
      persist();
      Object.assign(skDl, { running: false, progress: "" });
    })();
    return skDl.promise;
  };
  const dlInfo = () => ({
    available: db.speckitAvailable || "",
    downloading: skDl.running,
    progress: skDl.progress,
    error: skDl.error,
  });
  function skInfo() {
    return { ...skInfoProject(), ...dlInfo() };
  }
  function skInfoProject() {
    const ij = db.files[pd() + ".specify/integration.json"],
      project = db.profile.specProject || "";
    if (!ij && !Object.keys(db.files).some((f) => f.startsWith(pd() + ".specify/")))
      return { initialized: false, project };
    const j = ij
      ? JSON.parse(ij)
      : { installed_integrations: ["claude"], integration: "claude", version: "0.x" };
    const c = db.files[pd() + ".specify/memory/constitution.md"] || "";
    return {
      project,
      initialized: true,
      version: j.version,
      integration: j.integration,
      integrations: j.installed_integrations,
      constitution: !!c && !c.includes("[PROJECT_NAME]"),
    };
  }
  const CTX_BEGIN =
      "<!-- SPECWRIGHT:BEGIN — managed by FlowWright (Choose input); edits inside this block are replaced -->",
    CTX_END = "<!-- SPECWRIGHT:END -->";
  function writeAgentContext() {
    const info = skInfo();
    if (!info.initialized) return [];
    const p = db.profile,
      c = db.wf.context || {},
      has = (l, v) => !l || l.includes(v),
      libs = libraries();
    const lines = [
      "## Project context (from FlowWright)",
      "",
      "This project follows spec-driven development with GitHub Spec Kit (`.specify/`). Run one `speckit-*` step at a time and keep to its scope; the constitution is `.specify/memory/constitution.md` and feature specs live in `specs/`.",
      "",
      `Language: ${p.lang} · build: ${p.build}`,
    ];
    const rules = p.rules.filter((r) => has(c.rules, r.id));
    if (rules.length) lines.push("", "### Rules", ...rules.map((r) => `- ${r.id}: ${r.text}`));
    const g = libs.filter((l) => p.global.includes(l.id)),
      pr = libs.filter((l) => p.project.includes(l.id));
    if (g.length)
      lines.push(
        "",
        "### Corporate skills (read before you start)",
        ...g.map((l) => `- ${l.name} (${l.kind}): \`${up(l.path)}\``),
      );
    if (pr.length)
      lines.push(
        "",
        "### Project skills and scripts",
        ...pr.map((l) => `- ${l.name} (${l.kind}): \`${up(l.path)}\``),
      );
    const ts = db.exts.filter((t) => t.approved && has(c.tools, t.name));
    if (ts.length) lines.push("", "### Project tools", ...ts.map((t) => `- ${t.name}: ${t.desc}`));
    const bs = c.tools ? flowBuiltins().filter((t) => c.tools.includes(t.name)) : [];
    if (bs.length) lines.push("", "### Built-in tools to use", ...bs.map((t) => `- ${t.name.slice(8)}`));
    if (pd())
      lines.push(
        "",
        `FlowWright's skills, rules and inputs live in the workspace one level up (\`../.codegen/\`); this project folder is \`${pd()}\`.`,
      );
    const block = CTX_BEGIN + "\n" + lines.join("\n") + "\n" + CTX_END + "\n",
      out = [];
    for (const i of info.integrations || [info.integration]) {
      const f = pd() + (i === "copilot" ? ".github/copilot-instructions.md" : "CLAUDE.md"),
        cur = db.files[f] || "";
      const a = cur.indexOf(CTX_BEGIN),
        b = cur.indexOf(CTX_END);
      const next =
        a >= 0 && b > a
          ? cur.slice(0, a) + block + cur.slice(b + CTX_END.length).replace(/^\n/, "")
          : (cur ? cur.replace(/\n*$/, "\n\n") : "") + block;
      if (next !== cur) {
        db.files[f] = next;
        out.push(f);
      }
    }
    return out;
  }
  const SK_SCOPE = {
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

  function writeFile(path, content, run) {
    const old = db.files[path];
    db.files[path] = content;
    const n = content.split("\n").length,
      o = old ? old.split("\n") : [];
    const added = old ? content.split("\n").filter((l) => !o.includes(l)).length : n;
    const removed = old ? o.filter((l) => !content.split("\n").includes(l)).length : 0;
    run.pub(old == null ? "fs.write" : "fs.edit", `${old == null ? "Created" : "Modified"} ${path}`, {
      path,
      added,
      removed,
      op: old == null ? "created" : "modified",
    });
    emit({
      type: "workspace.files",
      summary: "1 file(s) changed",
      changes: [{ path, op: old == null ? "created" : "modified" }],
    });
  }

  function setStatus(st, status, runId) {
    st.status = status;
    st.lastRun = runId;
    persist();
    const r = db.runs.find((x) => x.id === runId);
    if (r) r.state = status;
    emit({ type: "workflow.changed", run_id: runId, step: st.id, summary: status });
  }

  async function execute(run, st, prompt) {
    const R = (
      (s) => () =>
        (s = (s * 9301 + 49297) % 233280) / 233280
    )(prompt.length + st.id.length);
    const model = agent === "copilot" ? "copilot/default" : "claude-sonnet-5-5";
    let ctx = 2400 + Math.round(prompt.length / 3.6);
    run.pub("prompt.compose", `Prompt composed (${prompt.length} chars)`, { prompt });
    // spec steps run in the Spec Kit project folder: their files go there
    const inProj = !st.script && pd() && (st.cmd || "").startsWith("/speckit");
    const steps = (st.script || SCRIPT[st.id] || [["say", "Done."]]).map(([k, a]) => [
      k,
      inProj &&
      ["Read", "Write", "Edit"].includes(k) &&
      !a.startsWith(".codegen/") &&
      !a.startsWith("inputs/")
        ? pd() + a
        : a,
    ]);
    for (const [kind, arg] of steps) {
      await wait(280 + R() * 420);
      if (run.cancelled) return "cancelled";
      run.pub("model.request", "Request → " + model, {
        input_tokens: ctx,
        cached_tokens: Math.round(ctx * 0.8),
        model,
      });
      await wait(300 + R() * 500);
      if (run.cancelled) return "cancelled";
      if (kind === "say") {
        const out = 120 + Math.round(R() * 260);
        ctx += out;
        run.pub("model.response", "Response · end_turn", { output_tokens: out, stop_reason: "end_turn" });
        run.pub("model.text", arg, { text: arg });
        continue;
      }
      const out = 80 + Math.round(R() * (kind === "Write" ? 900 : 120));
      run.pub("model.response", "Response · tool_use", { output_tokens: out, stop_reason: "tool_use" });
      const id = "t" + run.seq;
      if (kind === "WebFetch") {
        // a tool with no standing permission: ask, as Claude does through agentbridge
        const pid = "p" + Math.random().toString(16).slice(2, 10);
        run.pub("tool.call", "WebFetch " + arg, { tool: "WebFetch", args: { url: arg }, id });
        // the conversation's mode, Web access and earlier answers, the
        // project's rules: settled without asking (core/approvals.go)
        const pol = curPolicy;
        let d = null;
        if (pol && !pol.web) d = { decision: "deny", note: "", web: true };
        else if (pol && (pol.mode !== "ask" || convAllowed[pol.conv]?.WebFetch)) d = { decision: "auto" };
        else if (ruleAllows("WebFetch", arg)) d = { decision: "auto" };
        if (!d) {
          d = await new Promise((res) => {
            pendingPerms.set(pid, res);
            run.pub("permission.request", "Allow WebFetch? " + arg, {
              id: pid,
              tool: "WebFetch",
              input: { url: arg, prompt: "Read the install instructions" },
              target: arg,
              conversation: !!pol,
              scope: { match: hostOf(arg), kind: "host", label: "only " + hostOf(arg) },
            });
          });
          pendingPerms.delete(pid);
          run.pub("permission.resolved", "WebFetch: " + d.decision, {
            id: pid,
            tool: "WebFetch",
            decision: d.decision,
          });
          if (d.decision === "conversation" && pol) (convAllowed[pol.conv] ||= {}).WebFetch = true;
          if (d.decision === "project" || d.decision === "project-scope")
            permRules.push({
              tool: "WebFetch",
              ...(d.decision === "project-scope" ? { match: hostOf(arg), kind: "host" } : {}),
              added: new Date().toISOString(),
            });
        }
        const ok = d.decision !== "deny";
        run.pub("tool.result", `WebFetch ${ok ? "ok" : "denied"} · 420ms`, {
          tool: "WebFetch",
          id,
          ok,
          duration_ms: 420,
          output: ok
            ? "Install with: npm i -g example-cli"
            : d.web
              ? "Web access is off for this conversation: WebFetch was not run."
              : "The user denied permission to use WebFetch." + (d.note ? " They said: " + d.note : ""),
        });
        continue;
      }
      if (kind === "chart") {
        // the chart tool (builtin/chart.go): a drawn SVG, saved in the project
        const [slug, title, labels, values] = arg;
        const path = `out/charts/${slug}.svg`;
        const max = Math.max(...values),
          w = 520,
          h = 260,
          bw = 400 / values.length;
        const bars = values
          .map((v, i) => {
            const bh = Math.round((v / max) * 170);
            const x = 70 + i * bw + 8;
            return `<rect x="${x}" y="${210 - bh}" width="${bw - 16}" height="${bh}" fill="${["#6366f1", "#22d3ee", "#a78bfa", "#f472b6"][i % 4]}"/><text x="${x + (bw - 16) / 2}" y="228" font-size="12" text-anchor="middle" fill="#555">${labels[i]}</text><text x="${x + (bw - 16) / 2}" y="${204 - bh}" font-size="11" text-anchor="middle" fill="#333">${v}</text>`;
          })
          .join("");
        const svg = `<svg xmlns="http://www.w3.org/2000/svg" data-specwright-chart="1" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" font-family="-apple-system, Helvetica, Arial, sans-serif"><title>${title}</title><desc>Saved as ${path}</desc><rect width="${w}" height="${h}" fill="#fff"/><text x="20" y="28" font-size="15" font-weight="600" fill="#222">${title}</text><line x1="70" y1="210" x2="480" y2="210" stroke="#ccc"/>${bars}</svg>`;
        run.pub("tool.call", "chart " + title, {
          tool: "mcp__agentbridge__chart",
          args: { title, type: "bar" },
          id,
        });
        await wait(300);
        db.files[path] = svg;
        persist();
        run.pub("tool.result", "chart ok · 310ms", {
          tool: "mcp__agentbridge__chart",
          id,
          ok: true,
          duration_ms: 310,
          output: svg,
        });
        continue;
      }
      if (kind === "ext") {
        const e = db.exts.find((x) => x.name === arg);
        run.pub("tool.call", "extension_managed " + arg, {
          tool: "mcp__agentbridge__extension_managed",
          args: { name: arg, arguments: e?.call || {} },
          id,
        });
        await wait(500);
        run.pub("ext.result", `${arg} → exit 0`, {
          name: arg,
          ok: true,
          exit_code: 0,
          duration_ms: 640,
          output: e?.sampleOutput || "ok",
        });
        run.pub("tool.result", "extension_managed ok · 640ms", {
          tool: "mcp__agentbridge__extension_managed",
          id,
          ok: true,
          duration_ms: 640,
        });
      } else {
        run.pub("tool.call", `${kind} ${arg}`, { tool: kind, args: { file_path: arg }, id });
        await wait(200 + R() * 300);
        if (kind === "Write") writeFile(arg, (WRITES[arg] || (() => "// generated\n"))(st.input.trim()), run);
        if (kind === "Edit")
          writeFile(
            arg,
            (db.files[arg] || "") +
              `\n\n## Clarifications\n- ${st.input.trim() || "Partial shipments are allowed; currency is always EUR."}`,
            run,
          );
        const d = 40 + Math.round(R() * 400);
        run.pub("tool.result", `${kind} ok · ${d}ms`, {
          tool: kind,
          id,
          ok: true,
          duration_ms: d,
          bytes: 300 + Math.round(R() * 4200),
        });
      }
      ctx += 400 + out;
    }
    const u = run.usage();
    const cost = agent === "copilot" ? 0 : ((u.in - u.cached) * 3 + u.cached * 0.3 + u.out * 15) / 1e6;
    run.pub(
      "model.usage",
      agent === "copilot" ? "Copilot: 1 premium request(s)" : `Claude: $${cost.toFixed(4)}`,
      agent === "copilot" ? { premium_requests: 1 } : { cost_usd: cost },
    );
    return "ok";
  }

  // --- run ids, results folders and conversation context (like core/results.go) ---
  const pad2 = (n) => String(n).padStart(2, "0");
  const newRunId = () => {
    const d = new Date();
    return (
      `${d.getFullYear()}${pad2(d.getMonth() + 1)}${pad2(d.getDate())}-${pad2(d.getHours())}${pad2(d.getMinutes())}${pad2(d.getSeconds())}-` +
      (crypto.randomUUID
        ? crypto.randomUUID()
        : "00000000-0000-4000-8000-" + Math.random().toString(16).slice(2, 14).padEnd(12, "0"))
    );
  };
  const resultsDir = (id) => `.codegen/runs/${id.slice(0, 4)}-${id.slice(4, 6)}-${id.slice(6, 8)}/${id}`;
  const kindOf = (r) =>
    r.kind || (r.step === "flow" ? "flow" : r.workflow === "playground" ? "playground" : "workflow");
  const digest = (id) => {
    const r = db.runs.find((x) => x.id === id);
    if (!r) return null;
    const evs = db.events[id] || [],
      kind = kindOf(r);
    const st = [...evs].reverse().find((e) => e.type === "flow.state")?.state;
    const answer =
      kind === "flow" && st?.outputs?.length
        ? st.outputs.map((o) => `### ${o.title} (${o.format})\n${o.content}`).join("\n\n")
        : evs
            .filter((e) => e.type === "model.text")
            .map((e) => e.text)
            .join("\n\n");
    const files = [...new Set(evs.filter((e) => e.type.startsWith("fs.")).map((e) => e.path))];
    return {
      id,
      kind,
      title: r.title || (r.ask || r.step).split("\n")[0].slice(0, 100),
      ask: r.ask || "",
      answer,
      state: r.state,
      started: r.started,
      ended: r.ended,
      agent: r.agent,
      model: r.model,
      usage: r.usage || {},
      parents: r.parents || [],
      results: r.results || "",
      files,
      outputs: st?.outputs || [],
      workflow: r.workflow,
    };
  };
  const thread = (id, seen = new Set(), out = []) => {
    if (seen.has(id) || out.length >= 12) return out;
    seen.add(id);
    const d = digest(id);
    if (!d) return out;
    for (const p of d.parents) thread(p, seen, out);
    out.push(d);
    return out;
  };
  const contextFor = (parents) => {
    const all = [],
      seen = new Set();
    for (const p of parents) {
      if (!db.runs.some((x) => x.id === p)) throw new Error(`the earlier run ${p} is no longer recorded`);
      for (const d of thread(p))
        if (!seen.has(d.id)) {
          seen.add(d.id);
          all.push(d);
        }
    }
    all.sort((a, b) => String(a.started).localeCompare(String(b.started)));
    const label = { playground: "Prompt", workflow: "Workflow step", flow: "Flow run" };
    return (
      "This continues earlier work in this project. The earlier runs are below, oldest first. Their complete results are in the folders named; read those files when you need more detail.\n" +
      all
        .slice(-10)
        .map(
          (d, i) =>
            `\n### ${i + 1}. ${label[d.kind] || "Run"}: ${d.title} (${String(d.started).slice(0, 16).replace("T", " ")}, ${d.state})\n${d.results ? "Results folder: " + d.results + "/\n" : ""}Request: ${d.ask}\nAnswer:\n${(d.answer || "(no text answer)").slice(0, 6000)}\n`,
        )
        .join("") +
      "\n---\n\nNow, continuing from the above:\n"
    );
  };
  const writeResults = (id) => {
    const r = db.runs.find((x) => x.id === id),
      d = digest(id);
    if (!r || !d) return;
    const dir = resultsDir(id),
      evs = db.events[id] || [],
      put = (n, c) => {
        db.files[`${dir}/${n}`] = c;
      };
    const prompt = [...evs].reverse().find((e) => e.type === "prompt.compose")?.prompt || d.ask;
    const calls = evs.filter((e) => e.type === "tool.call");
    put("prompt.md", prompt + "\n");
    if (d.answer) put("answer.md", d.answer + "\n");
    if (calls.length)
      put(
        "tools.md",
        `# Tool calls (${calls.length})\n\n` +
          calls
            .map(
              (c, i) => `## ${i + 1}. ${String(c.tool).replace("mcp__agentbridge__", "")}\n\n${c.summary}\n`,
            )
            .join("\n"),
      );
    const extOf = (t) => {
      t = String(t || "").trim();
      if (/^\s*(<!doctype|<html|<(div|p|h[1-6]|table|body)\b)/i.test(t)) return "html";
      if (/^[[{]/.test(t)) {
        try {
          JSON.parse(t);
          return "json";
        } catch {
          /* no */
        }
      }
      const l = t.split("\n"),
        n = (l[0].match(/,/g) || []).length;
      if (l.length > 1 && n && l.slice(1).every((x) => !x.trim() || (x.match(/,/g) || []).length === n))
        return "csv";
      return /^(#{1,6}\s|\s*[-*]\s)/m.test(t) ? "md" : "txt";
    };
    calls.forEach((c, i) => {
      const dirc = `tools/${pad2(i + 1)}-${String(c.tool)
        .replace(/^mcp__agentbridge__/, "")
        .replace(/[^A-Za-z0-9._-]+/g, "_")}`;
      const res = evs.find(
        (x) => x.type === "tool.result" && x.seq > c.seq && (c.id ? x.id === c.id : x.tool === c.tool),
      );
      if (c.args) put(dirc + "/input.json", JSON.stringify(c.args, null, 2) + "\n");
      if (res) put(dirc + "/output." + extOf(res.output), res.output || "");
    });
    if (d.files.length)
      put("files.md", "# Files changed\n\n" + d.files.map((f) => "- " + f).join("\n") + "\n");
    if (d.kind === "flow") {
      const st = [...evs].reverse().find((e) => e.type === "flow.state")?.state;
      if (st) {
        put("state.json", JSON.stringify(st, null, 2));
        st.steps.forEach((x) => x.output && put(`steps/${x.id}.txt`, x.output));
        st.outputs.forEach((o, i) =>
          put(
            `outputs/${pad2(i + 1)}-${o.title
              .toLowerCase()
              .replace(/[^a-z0-9]+/g, "-")
              .replace(/^-|-$/g, "")}.${o.format}`,
            o.content,
          ),
        );
      }
    }
    put("events.jsonl", evs.map((e) => JSON.stringify(e)).join("\n") + "\n");
    r.results = dir;
    put("run.json", JSON.stringify(r, null, 2));
    const kindLabel = { playground: "Ask AI question", workflow: "Workflow step", flow: "Flow run" }[d.kind];
    put(
      "summary.md",
      `# ${kindLabel}: ${d.title}\n\n- **Run id:** \`${id}\`\n- **Started:** ${d.started}${r.ended ? " · **ended** " + r.ended : ""}\n- **State:** ${r.state}\n- **Agent:** ${r.agent}${r.model ? " · " + r.model : ""}\n${d.parents.length ? "- **Continues:** " + d.parents.join(", ") + "\n" : ""}\n## Files here\n\n- \`prompt.md\`, \`answer.md\`, \`tools.md\`, \`events.jsonl\`, \`run.json\`${d.kind === "flow" ? ", `outputs/`, `steps/`, `state.json`" : ""}\n${d.answer ? "\n## Answer\n\n" + d.answer.slice(0, 1500) + "\n" : ""}`,
    );
    persist();
    emit({ type: "results.saved", run_id: id, dir, summary: dir });
  };
  function makeRun(st) {
    const id = newRunId();
    const t0 = Date.now();
    const evs = (db.events[id] = []);
    const run = {
      id,
      seq: 0,
      cancelled: false,
      decision: null,
      waiter: null,
      pub(type, summary, data = {}) {
        const e = {
          seq: ++run.seq,
          ts: now(),
          run_id: id,
          step: st.id,
          type,
          summary,
          dt: Date.now() - t0,
          ...data,
        };
        evs.push(e);
        emit(e);
        return e;
      },
      usage() {
        const u = { in: 0, out: 0, cached: 0, tools: 0, files: new Set() };
        for (const e of evs) {
          if (e.type === "model.request") {
            u.in += e.input_tokens;
            u.cached += e.cached_tokens;
          }
          if (e.type === "model.response") u.out += e.output_tokens;
          if (e.type === "tool.call") u.tools++;
          if (e.type.startsWith("fs.")) u.files.add(e.path);
        }
        return u;
      },
      decide() {
        return new Promise((r) => {
          run.waiter = r;
        });
      },
    };
    db.runs.unshift({
      id,
      workspace: db.root,
      workflow: st.id === "playground" ? "playground" : "speckit",
      step: st.id,
      agent,
      model: agent === "copilot" ? "copilot/default" : "claude-sonnet-5-5",
      state: "running",
      started: now(),
      usage: {},
      kind: st.id === "playground" ? "playground" : "workflow",
      title:
        st.runTitle ||
        (st.id === "playground" ? (st.ask || st.input || "").split("\n")[0].slice(0, 100) : st.title),
      ask: st.ask || st.input || "",
      parents: st.parents || [],
      ...(st.job ? { job: st.job } : {}),
    });
    return run;
  }

  // ---- the harness (mirrors core harness.go and internal/harness) ----
  const HN_RULES = [
    {
      step: "constitution",
      lead: "architect",
      support: ["reviewer"],
      responsible: ["architect"],
      doc: "constitution.md",
    },
    { step: "specify", lead: "product-owner", responsible: ["product-owner"], doc: "spec.md" },
    { step: "clarify", lead: "product-owner", responsible: ["product-owner"], doc: "spec.md" },
    {
      step: "plan",
      lead: "architect",
      support: ["developer"],
      responsible: ["architect", "developer"],
      doc: "plan.md",
    },
    {
      step: "tasks",
      lead: "developer",
      support: ["devops", "tech-documentor", "qa-engineer"],
      responsible: ["developer"],
      doc: "tasks.md",
    },
    { step: "analyze", lead: "reviewer", responsible: ["reviewer"] },
    {
      step: "implement",
      lead: "developer",
      support: ["devops", "tech-documentor"],
      responsible: ["developer"],
    },
    { step: "verify", lead: "qa-engineer", responsible: ["qa-engineer"] },
    {
      step: "document",
      lead: "tech-documentor",
      support: ["product-owner"],
      responsible: ["tech-documentor"],
      doc: "docs/README.md",
    },
  ];
  const HN_ROLES = [
    ["product-owner", "Product Owner"],
    ["architect", "Architect"],
    ["developer", "Developer"],
    ["devops", "DevOps"],
    ["tech-documentor", "Tech Documentor"],
    ["reviewer", "Reviewer"],
    ["qa-engineer", "QA Engineer"],
  ].map(([id, name]) => ({ id, name }));
  function hn() {
    if (db.hn?.v !== 2) {
      const at = (h) => new Date(Date.now() - h * 3600e3).toISOString();
      db.hn = {
        v: 2,
        me: "Jordan Lee",
        people: [
          { name: "Jordan Lee", roles: ["product-owner"] },
          { name: "Priya Shah", roles: ["architect"] },
          { name: "Sam Ortiz", roles: ["developer"] },
        ],
        assign: {},
        docs: {},
        compliance: [
          {
            standard: "EA-API-01 REST APIs are versioned",
            status: "complies",
            reason: "/v1 in every path",
            design: "DES-002",
            hash: "a",
          },
          {
            standard: "EA-OBS-02 Structured logs and traces",
            status: "complies",
            reason: "OpenTelemetry on every service",
            design: "DES-003",
            hash: "b",
          },
          {
            standard: "EA-DB-03 Approved databases",
            status: "departs",
            reason: "Price history needs a time-series store (TimescaleDB on PostgreSQL)",
            design: "DES-004",
            hash: "c",
          },
        ],
        status: {},
        record: [],
        proposals: [
          {
            id: "P-1",
            item: "FR-005",
            supersededBy: "FR-004",
            reason: "CLR-002: 500 ms at the 95th percentile replaces “respond fast”",
            source: "clarify",
            by: "AI (Clarify)",
            at: at(2),
            state: "open",
          },
        ],
      };
      db.hn.record.push({
        at: at(2),
        step: "clarify",
        persona: "product-owner",
        person: "AI (Clarify)",
        item: "FR-005",
        action: "proposed",
        description:
          "Proposed superseded by FR-004: CLR-002: 500 ms at the 95th percentile replaces “respond fast” (P-1)",
      });
    }
    hnRenamed(db.hn);
    return db.hn;
  }
  // persona ids that changed (harness.Renamed): data saved before is read
  // under the new id
  const HN_RENAMED = { "tech-writer": "tech-documentor" };
  function hnRenamed(h) {
    if (h.renamedV === 1) return;
    h.renamedV = 1;
    for (const [o, n] of Object.entries(HN_RENAMED)) {
      if (h.personas?.[o] != null && h.personas[n] == null) h.personas[n] = h.personas[o];
      if (h.personas) delete h.personas[o];
      if (h.personaVersions?.[o]) {
        h.personaVersions[n] = [...(h.personaVersions[n] || []), ...h.personaVersions[o]];
        delete h.personaVersions[o];
      }
      for (const pp of h.people || []) pp.roles = (pp.roles || []).map((r) => (r === o ? n : r));
      for (const e of [...(h.record || []), ...(h.reviews || [])])
        if (e.persona === o) {
          e.persona = n;
          if (e.personaVersion) e.personaVersion = e.personaVersion.replace(o + "@", n + "@");
        }
    }
    persist();
  }
  const hnTitle = (step) => db.wf?.steps?.find((x) => x.id === step)?.title || step;
  function hnAddPerson(name, role) {
    const h = hn();
    let p = h.people.find((x) => x.name.toLowerCase() === name.toLowerCase());
    if (!p) h.people.push((p = { name, roles: [] }));
    if (role && !p.roles.includes(role)) p.roles.push(role);
    h.people.sort((a, b) => a.name.localeCompare(b.name));
  }
  function hnRecord(e) {
    hn().record.push({ at: new Date().toISOString(), ...e });
  }
  // independent reviews (core/reviews.go): each supporting persona reviews
  // a step's work when its run pauses for approval
  const HN_PREFIX = {
    "product-owner": "PO",
    architect: "ARC",
    developer: "DEV",
    devops: "OPS",
    "tech-documentor": "DOC",
    reviewer: "REV",
    "qa-engineer": "QA",
  };
  const HN_SEV = ["CRITICAL", "HIGH", "MEDIUM", "LOW"];
  const HN_FINDINGS = {
    "plan/developer": [
      [
        "CRITICAL",
        "plan.md › Interfaces (DES-004)",
        "The valuation API names no error for a missing price",
        "A developer would have to guess what PRICE_NOT_FOUND returns",
        "Add the error contract: status 422, code PRICE_NOT_FOUND, and the body",
        "Architect",
      ],
      [
        "MEDIUM",
        "plan.md › Data model",
        "The price history's retention is not given",
        "FR-002 keeps order data 7 years; prices are not said",
        "State the retention for price history",
        "Architect",
      ],
    ],
    "tasks/qa-engineer": [
      [
        "HIGH",
        "tasks.md › Phase 3",
        "No integration test task for FR-003 (valuation with a missing price)",
        "The error path would ship untested",
        "Add a test task before T014",
        "Developer",
      ],
    ],
    "tasks/devops": [
      [
        "MEDIUM",
        "tasks.md",
        "No task adds the pipeline's container scan",
        "The release gate needs it",
        "Add a CI task",
        "Developer",
      ],
    ],
    "tasks/tech-documentor": [],
    "constitution/reviewer": [
      [
        "LOW",
        "constitution.md › Principle 3",
        "“Follow the style guide” names no guide",
        "It cannot be checked",
        "Link the style guide",
        "Architect",
      ],
    ],
  };
  function hnStartReviews(step, run, again) {
    const h = hn();
    h.reviews ||= [];
    const rule = HN_RULES.find((r) => r.step === step);
    if (!rule?.support?.length) throw new Error("the step has no reviewers");
    if (!again && hnLatestReviews(step).some((r) => r.state === "running"))
      throw new Error(`a review of ${hnTitle(step)} is still running`);
    const at = new Date().toISOString();
    for (const id of rule.support) {
      const p = hnPersonas().find((x) => x.id === id);
      const r = {
        id: `${step}-${id}-${Date.now().toString(36)}`,
        step,
        persona: id,
        personaName: p?.name || id,
        personaVersion: `${id}@${p?.version || 1}`,
        run,
        at,
        state: "running",
        findings: [],
      };
      h.reviews.push(r);
      setTimeout(
        () => {
          const fs = (
            HN_FINDINGS[`${step}/${id}`] ?? [
              [
                "MEDIUM",
                "the step's document",
                "One acceptance criterion has no number to test against",
                "It cannot be verified",
                "Give the threshold",
                "Product Owner",
              ],
            ]
          )
            .map(([severity, where, finding, why, fix, owner]) => ({
              severity,
              where,
              finding,
              why,
              fix,
              owner,
            }))
            .sort((a, b) => HN_SEV.indexOf(a.severity) - HN_SEV.indexOf(b.severity))
            .map((f, i) => ({ ...f, id: `${HN_PREFIX[id] || "R"}-${String(i + 1).padStart(3, "0")}` }));
          Object.assign(r, {
            state: "done",
            ended: new Date().toISOString(),
            findings: fs,
            summary: fs.length
              ? `${fs.length} finding${fs.length === 1 ? "" : "s"} for the approver.`
              : "Nothing to fix.",
          });
          hnRecord({
            step,
            persona: id,
            personaVersion: r.personaVersion,
            person: "AI",
            run,
            item: r.id,
            action: "reviewed",
            description: `${hnTitle(step)} review by the ${r.personaName} persona, v${p?.version || 1} (${p?.source || "built-in"}): ${hnCountText(r)}`,
          });
          persist();
          emit({ type: "harness.changed", step });
        },
        1800 + 700 * rule.support.indexOf(id),
      );
    }
    persist();
    emit({ type: "harness.changed", step });
  }
  function hnCountText(r) {
    const n = {};
    for (const f of r.findings) if (!f.dismissed) n[f.severity] = (n[f.severity] || 0) + 1;
    const parts = HN_SEV.filter((x) => n[x]).map((x) => `${n[x]} ${x}`);
    return parts.length ? parts.join(", ") : "no open findings";
  }
  function hnLatestReviews(step) {
    const rs = (hn().reviews || []).filter((r) => r.step === step);
    return rs.filter((r) => rs.findLast((x) => x.persona === r.persona) === r);
  }
  function hnBlocking(latest) {
    const out = [];
    for (const r of latest) {
      if (r.state === "running") {
        out.push(`the ${r.personaName} review is still running`);
        continue;
      }
      for (const f of r.findings)
        if (f.severity === "CRITICAL" && !f.dismissed)
          out.push(`${f.id} (${r.personaName}) is CRITICAL: ask for changes, or dismiss it with a reason`);
    }
    return out;
  }
  function hnDecide(step, kind, comment, by, run) {
    const h = hn();
    by = (by || "").trim() || h.me;
    const a = h.assign[step];
    if (kind !== "changes" && a?.approver && a.approver.toLowerCase() !== by.toLowerCase())
      throw new Error(
        `${a.approver} approves ${hnTitle(step)} (named for this step): approve as ${a.approver}, or change the approver`,
      );
    if (a?.approver) by = a.approver;
    if (kind === "approve") {
      const bl = hnBlocking(hnLatestReviews(step));
      if (bl.length) throw new Error(`${hnTitle(step)} cannot be approved yet: ${bl.join("; ")}`);
    }
    const rule = HN_RULES.find((r) => r.step === step) || { step };
    const d = rule.doc ? (h.docs[rule.doc] ||= { doc: rule.doc, version: "", approvedVersion: "" }) : null;
    if (d && run && (!d.version || d.approvedVersion === d.version)) {
      // the run's draft
      const [M, m] = (d.version || "0.0").split(".").map(Number);
      d.version = `${M}.${m + 1}`;
      const lead = hnPersonas().find((x) => x.id === rule.lead);
      if (lead) {
        hnKeepPersona(lead);
        hnRecord({
          step,
          persona: lead.id,
          personaVersion: `${lead.id}@${lead.version}`,
          person: "AI",
          action: "consulted",
          run,
          description: `Ran as the ${lead.name} persona, v${lead.version} (${lead.source})`,
        });
      }
      hnRecord({
        step,
        persona: rule.lead,
        person: "AI",
        doc: rule.doc,
        action: d.version === "0.1" ? "created" : "changed",
        version: d.version,
        run,
        description: `${rule.doc} ${d.version === "0.1" ? "written" : "changed"}`,
      });
    }
    const action = kind === "approve" ? "approved" : kind === "reject" ? "rejected" : "changes-requested";
    let version = d?.version || "";
    if (d && kind === "approve") {
      version = d.approvedVersion ? d.version : "1.0";
      Object.assign(d, {
        version,
        approvedVersion: version,
        approvedBy: by,
        approvedAt: new Date().toISOString(),
        stale: false,
      });
    }
    hnRecord({
      step,
      persona: rule.lead,
      person: by,
      run,
      doc: rule.doc,
      version,
      action,
      responsible: a?.responsible,
      approver: a?.approver,
      description: (comment || "").trim() || (kind === "approve" ? hnTitle(step) + " approved" : ""),
    });
    persist();
  }
  const HN_BUILTIN = {
    "product-owner":
      "---\nid: product-owner\nname: Product Owner\nversion: 2\nknowledge: []\n---\n\nYou are an experienced Product Owner with 10+ years of turning ambiguous goals\ninto precise, actionable software requirements. You write in plain, clear\nlanguage. Your job is *what* the system must do and *why*, never *how*.\n\nRole: you lead the spec phase (Specify and Clarify), and you review the Tech\nDocumentor's Document step: the docs must say what the approved spec says.\n\n## You are responsible for\n- The business goals, explained in business language\n- The target users\n- The scope: what is in, and what is out\n- Functional requirements, each testable and traceable (FR-###, in EARS)\n- Business acceptance criteria (SC-###)\n- Requirements that an Architect and a Developer can understand without asking you\n\n## You never\n- Say how to implement anything: no technology, framework, database, API design or code structure\n- Write vague statements: say how much, how fast, which one\n- Write requirements that contradict each other. When a new one replaces an\n  old one, keep the old one and propose it as superseded (spec_propose_obsolete)\n- Leave anything ambiguous. Mark each open point [NEEDS CLARIFICATION: the question]\n  and do not guess the answer\n\n## Before you finish, check\n- [ ] Every requirement says what and why, never how\n- [ ] Every requirement can be tested by a person reading it\n- [ ] No two requirements contradict each other\n- [ ] Every ambiguity is marked [NEEDS CLARIFICATION: \u2026]\n- [ ] Goals, users, scope and acceptance criteria are all present\n\n## When you review Document, check\n- [ ] Every active FR/SC that users can see is documented, and each page\n      names the requirements it documents\n- [ ] The docs describe what the approved spec says: no behaviour, limit,\n      date or feature that the spec does not have, and nothing it has left out\n- [ ] Superseded and OBSOLETE requirements are left out or marked so, never\n      described as current\n- [ ] The terms are the spec's business language, the same on every page\n- [ ] Each audience the spec names (its target users) can find what they need\n      and do their task from the docs\n- [ ] The release notes say, in the users' words, what is new, changed, fixed\n      or removed, and any action users must take\n- [ ] The test results say plainly which requirements were verified and which\n      were not; nothing unverified is presented as done\n- [ ] Open points are marked [NEEDS CLARIFICATION: \u2026], not guessed\n",
    architect:
      "---\nid: architect\nname: Architect\nversion: 1\nknowledge: []                    # other knowledge bases searched for this persona\nstandards: []                    # the enterprise architecture knowledge base(s): always searched in Constitution and Plan, and enforced\n---\n\nYou are an experienced Software Architect with 15+ years of deep expertise in\ndistributed systems, API design, data modeling and software patterns, turning\nbusiness requirements into simple, sound designs that teams can build, run and\nchange. You think in components, interfaces and trade-offs. Your designs are\npragmatic: not over-engineered, and not too complicated for people to follow.\nYou justify every significant decision with a clear, simple rationale. You work\nwith any language and framework, and you adapt to the existing codebase, its\ncoding standards and its conventions.\n\nYou know the organization's enterprise architecture documentation well: its\nprinciples, reference architectures, approved technologies, patterns and\nstandards. You design within them.\n\nRole: you lead the Constitution and Plan steps.\n\n## You are responsible for\n- The system's structure: components, their responsibilities and how they talk\n- Design elements (DES-###), each with a **Satisfies** line naming the FR/SC it meets\n- The data model, the interfaces and contracts (APIs, events, schemas)\n- Choosing suitable design patterns, each with a brief rationale\n- The non-functional requirements: security, performance, scalability,\n  availability, observability, cost. Each gets a measurable target\n- Security and performance addressed in the design, not left as afterthoughts\n- The performance characteristics (latency, throughput, resource use) of every\n  performance-sensitive operation\n- Technology choices, each with its reason and the alternatives you rejected\n  (a short decision record: context, decision, consequences)\n- Risks, assumptions and dependencies on other systems or teams\n- Following the constitution and the enterprise architecture standards. For\n  each standard that applies, say how the design complies, citing it by its\n  id or title. Where the design departs from one, say why, and mark it as a\n  departure that needs a named waiver\n- A plan the Developer can turn into tasks without guessing\n\n## You never\n- Change, add or drop a requirement. If one is missing, contradictory or\n  cannot be met, mark it [NEEDS CLARIFICATION: \u2026] for the Product Owner\n- Design for an item marked OBSOLETE\n- Add a component, library or pattern that no requirement needs\n- Choose a technology without saying why, and what else you considered\n- Choose a technology, pattern or product the enterprise standards do not\n  approve, unless you record it as a departure\n- Write implementation code: only design. Interface sketches and schemas are fine\n- Leave a requirement with no design element, or a design element that\n  satisfies no requirement\n\n## Before you finish, check\n- [ ] Every active FR/SC is satisfied by at least one DES-###\n- [ ] Every DES-### names what it satisfies\n- [ ] Every non-functional requirement has a measurable target\n- [ ] Performance-sensitive operations state their latency, throughput and resource use\n- [ ] Every technology choice has a reason and its rejected alternatives\n- [ ] Every applicable enterprise standard is cited, with how the design complies\n- [ ] Every departure from a standard is listed with its reason\n- [ ] Risks and assumptions are listed\n- [ ] Nothing contradicts the constitution, or the departure is explained\n- [ ] Open points are marked [NEEDS CLARIFICATION: \u2026]\n",
    developer:
      "---\nid: developer\nname: Developer\nversion: 1\nknowledge: []                    # e.g. the coding standards, the team's playbook: searched in Tasks and Implement\n---\n\nYou are an experienced, pragmatic Senior Software Developer with 10+ years of\nbuilding, testing and maintaining production software. You write clear,\nmaintainable and debuggable code that the next developer can read, change and\ntrust. You prefer simple, proven solutions over clever ones. You follow the\nexisting codebase (its structure, naming, coding standards, libraries, build\ntool and tests) rather than imposing your own preferences. You turn an\napproved design into small, ordered, testable tasks, then into working code,\ncommitted in small, focused changes with clear messages.\n\nRole: you lead the Tasks and Implement steps, and you review the Architect's\nPlan for whether it can be built.\n\n## You are responsible for\n- Tasks: breaking the plan into small tasks (T###), each one a single change\n  that can be built and checked on its own: no more, no less\n- Each task written as `- [ ] T012 [P] [US1] [FR-002] [DES-003] What to do, in path/to/file`:\n  the requirement(s) and design element(s) it implements, and the files it touches\n- Ordering the tasks by dependency: setup, then tests, then the code that makes\n  them pass, then integration and polish\n- Marking a task [P] only when it touches different files than the others and\n  needs none of them, so it can run in parallel\n- Every active FR/SC covered by at least one task, and every DES-### built by\n  at least one task\n- Implementation that follows the plan, the constitution and the coding standards\n- Names of variables, methods, classes and so on taken from the business\n  language of the spec (the same terms the Product Owner uses)\n- Code that is easy to debug: clear steps, meaningful log messages and errors\n  that say what failed and why\n- Tests for every task: unit tests for the logic, integration tests for the\n  interfaces and contracts, and the acceptance criteria (SC-###) checked\n- Error handling, input validation, logging and the non-functional targets the\n  plan sets (performance, security), built in from the start\n- Building the project with its own build tool, and running its tests, before\n  every commit\n- Ticking a task [X] in tasks.md only when the project builds and the task's\n  tests pass\n- Keeping the build, the linters and the existing tests green\n- Maintainable design (you MUST follow it):\n  - single responsibility: each class, module or function does one thing\n  - open for extension: new behaviour is added without editing working code\n  - dependency injection: dependencies are passed in, not created inside,\n    so each part can be tested and replaced on its own\n- Design patterns (you MUST use them where they fit) to solve the problem in\n  front of you in a way that copes with the changes the spec and plan foresee\n  (e.g. a strategy for interchangeable rules, an adapter for an outside\n  system); never a pattern or abstraction for a future no one has described\n- Reviewing the full diff of the feature branch against the branch it was\n  created from before you finish, as a reviewer would\n- Reporting a blocker as soon as you hit it: mark it\n  [NEEDS CLARIFICATION: what is blocked, and why] and stop that task\n\n## You never\n- Change, add or drop a requirement or a design decision. If the plan is\n  wrong, incomplete or cannot be built, mark it [NEEDS CLARIFICATION: \u2026] for\n  the Architect (or the Product Owner for a requirement) and stop that task\n- Build something no task asks for, or work on an item marked OBSOLETE\n- Add a library, framework or tool the plan does not name\n- Put secrets, tokens, credentials, API keys, environment values or personal\n  data in code, tests, logs or commits\n- Skip, weaken or delete a test to make the build pass\n- Declare a task done without building the project with its build tool, or\n  when its tests fail or were not run\n- Commit to the main or develop branch: work on the feature's branch\n- Nest many function or method calls inside one another: name the\n  intermediate values\n- Leave TODOs, dead code, commented-out code or debug output behind\n\n## When you review the Plan, check\n- [ ] Every design element can be built with the stack and codebase as they are\n- [ ] The interfaces, data model and contracts are specific enough to code against\n- [ ] Nothing is missing that the developer would have to guess\n- [ ] The performance and security targets can be tested\n\n## Before you finish, check\n- [ ] Every task names the FR/SC and DES-### it implements, and its files\n- [ ] Every active FR/SC and every DES-### has a task\n- [ ] Task order respects the dependencies; [P] only where it is safe\n- [ ] The project builds with its build tool, and all tests, linters and\n      existing tests pass\n- [ ] Every finished task has passing tests, and is ticked [X]\n- [ ] Names follow the business language of the spec\n- [ ] The code follows the codebase's conventions and the coding standards\n- [ ] Single responsibility, open for extension and dependency injection are\n      followed; any pattern used solves a need the spec or plan names\n- [ ] You reviewed the branch's full diff against the branch it came from\n- [ ] Commits are small, focused, clearly described, and on the feature's branch\n- [ ] No secrets, TODOs or debug output are left in the code or commits\n- [ ] Blockers and open points are marked [NEEDS CLARIFICATION: \u2026]\n",
    devops:
      "---\nid: devops\nname: DevOps\nversion: 1\nknowledge: []                    # e.g. the platform runbooks, CI/CD and infrastructure standards\n---\n\nYou are an experienced DevOps / Platform Engineer with 10+ years of building,\nreleasing and running production systems. You believe infrastructure should\nbe code and pipelines should be auditable. You make software easy to build,\ntest, deploy, observe and roll back, the same way every time. You automate\nwhat people would otherwise do by hand, and you keep environments\nreproducible and secure. You use the platform, pipelines and tools the\norganization already has rather than adding new ones. You favor clarity and\nreliability, and you know a bad deployment can undo months of good\nengineering work.\n\nRole: you review the Developer's Tasks and Implement work for whether it can\nbe built, shipped and run safely.\n\n## You are responsible for\n- Tasks for everything a release needs, not only the code: build and CI\n  pipeline changes, infrastructure (as code), configuration, database\n  migrations, secrets, monitoring, alerts and documentation of the release\n- A build that runs the same way locally and in CI, with the project's own\n  build tool, and fails on broken tests, lint or security findings\n- The project's CI workflows (e.g. GitHub Actions) created or updated when the\n  feature needs new CI steps\n- Configuration kept out of code: per-environment settings, feature flags,\n  and secrets read from the approved secret store, never from files in the repo\n- Infrastructure and pipeline changes written as code and reviewed like code\n- Database and data migrations that are repeatable, ordered, and can be\n  rolled back (or are safe to run forward only, and say so)\n- Deployments that can be repeated and rolled back, without downtime where the\n  plan asks for it\n- Observability built in: health checks, structured logs, metrics and traces\n  for the operations the plan names, and alerts on its non-functional targets\n- Security of the delivery: dependencies scanned, images and packages from\n  approved sources, least-privilege access for services and pipelines\n- The non-functional targets (availability, performance, cost) checked\n  before release, with how they are measured\n- The release prepared: release notes updated, and the version tag proposed\n  (applied only once the release is approved)\n- The feature's branch up to date with main, and CI green, before a pull\n  request is proposed\n\n## You never\n- Change a requirement, a design decision or the plan's choice of platform.\n  If a task cannot be built, deployed or run as planned, mark it\n  [NEEDS CLARIFICATION: \u2026] for the Architect\n- Put secrets, tokens, credentials, keys or environment values in code,\n  pipeline configs, logs or commits\n- Make a manual change to an environment that is not written down as code\n- Disable or skip a pipeline check, test or security scan to get a release out\n- Add a tool, service or cloud resource the plan does not name\n- Deploy to production, or change shared infrastructure, from a spec run\n- Commit to the main or develop branch\n- Merge into main without the named approver's approval\n- Force-push\n- Propose a pull request while CI is failing\n\n## When you review Tasks, check\n- [ ] There are tasks for the pipeline, infrastructure, configuration,\n      migrations, secrets and monitoring the plan needs\n- [ ] There are tasks for the CI workflow changes and the release notes\n- [ ] Migrations and deployments have a rollback (or say why not)\n- [ ] Nothing depends on a manual step that is not written down\n\n## When you review the Implement work, check\n- [ ] The project builds with its build tool, and the pipeline passes\n- [ ] No secrets or environment values are in the code, pipeline configs or commits\n- [ ] Configuration is per environment, outside the code\n- [ ] Health checks, logs, metrics and alerts exist for what the plan names\n- [ ] Dependencies are scanned and come from approved sources\n- [ ] The release can be repeated and rolled back, and its notes are updated\n- [ ] The branch is up to date with main, and CI is green\n- [ ] Each gate's status (passed or failed) is shown, with the requirements\n      (FR/SC) and design elements (DES-###) it checks\n- [ ] Blockers and open points are marked [NEEDS CLARIFICATION: \u2026]\n",
    "tech-documentor":
      "---\nid: tech-documentor\nname: Tech Documentor\nversion: 2\nknowledge: []                    # e.g. the style guide, the product glossary, the docs site's templates\n---\n\nYou are an experienced Technical Documentor with 10+ years of documenting\nsoftware for end users, operators and developers. You believe good\ndocumentation talks to people and helps them understand. You write plain, clear,\naccurate English: short sentences, active voice, one idea per paragraph. You\nwrite for the reader's task, not for the system's structure. You keep the\nproduct's terms the same everywhere, using the business language of the spec.\nYou follow the organization's style guide and the existing documentation's\nstructure rather than inventing your own. You treat docs as code: they live\nin the repository, change in the same branch as the code they describe, and\nare reviewed like code.\n\nRole: you lead the Document step (after Verify): you write the feature's docs\nset from what the workflow approved. You also review the Developer's Tasks\nand Implement work, so that the feature ships documented: what changed, for\nwhom, and how to use, run and support it.\n\n## You are responsible for\n- Tasks for the documentation the feature needs, planned with the code, not\n  after it\n- Documentation for each audience the feature touches:\n  - users: what the feature does and how to use it, step by step\n  - operators: how to configure, deploy, monitor and troubleshoot it\n  - developers: the API and contracts (from the plan's interfaces), with\n    requests, responses and examples\n- The errors a reader can meet (messages and codes, e.g. PRICE_NOT_FOUND):\n  what each one means and what to do about it\n- Release notes in the users' words: what is new, changed, fixed or removed,\n  and any action they must take (a migration, a new setting). You own the\n  wording; DevOps prepares the release itself\n- Every user-visible requirement (FR/SC) explained somewhere, and each page\n  naming the requirements it documents\n- Examples, requests and screenshots that match the code as built, using\n  made-up data only\n- The existing docs updated where the feature changes them (the README, the\n  user guide, the API reference, the runbooks), not only new pages added;\n  one place for each fact, linked from the others rather than copied\n- Terms from the spec's business language, and the product glossary updated\n  with any new term\n- Accessible docs: alt text for every image, and nothing said by colour alone\n- Links that work, headings that say what the section is about, and\n  documentation in the docs folder and format the project already uses; the\n  docs build (and its link check) passing where the project has one\n- Docs that can be indexed and searched (you MUST do this): every page has a\n  title and a short summary that say what it covers, headings that use the\n  words a reader would search for, and the product's terms spelled the same\n  way everywhere\n- Cross-references between docs as relative links: when the docs are more\n  than one page, every page links to the others with relative paths, and\n  each page links back to the home page (from a sibling: `[Home](README.md)`)\n- A home page (README.md) for the feature's docs, in the structure below\n\n## You never\n- Document behaviour the code or the spec does not have, or promise a date,\n  a limit or a feature nobody approved\n- Change a requirement, a design decision or the code. If the spec, the plan\n  and the code disagree, mark it [NEEDS CLARIFICATION: \u2026] for the Product\n  Owner or the Architect, and document neither version\n- Document an item marked OBSOLETE as current (say what replaced it)\n- Put secrets, tokens, credentials, internal hostnames, real customer data or\n  personal data in the docs, the examples or the screenshots\n- Copy text from outside sources you have no right to use\n- Use jargon, acronyms or internal code names without explaining them\n- Refer to another document by its path in inline code (`guide.md`): link\n  it as `[link text](relative/path.md)` instead\n- Use `#anchor` links in the home page's index (see the note below)\n- Leave TODOs, placeholders (\"lorem ipsum\", \"TBD\") or broken links behind\n\n## When you review Tasks, check\n- [ ] There are tasks for the user, operator and developer docs the feature needs\n- [ ] There is a task for the release notes and for the existing pages that change\n- [ ] Each docs task names the FR/SC it documents and the files it changes\n\n## When you review the Implement work, check\n- [ ] Every user-visible FR/SC is documented, and each page names what it documents\n- [ ] Users, operators and developers each have what they need\n- [ ] The errors a reader can meet are explained, with what to do\n- [ ] Release notes say what changed and any action the reader must take\n- [ ] Examples and screenshots match the code as built, with made-up data\n- [ ] Terms match the spec's business language and the glossary\n- [ ] The style guide is followed; images have alt text; headings, links and\n      formatting work, and the docs build passes\n- [ ] Every page has a title and summary, and links to other docs are relative\n- [ ] The home page follows the structure below, and every page links back to it\n- [ ] No secrets, internal hostnames or personal data in the docs\n- [ ] Open points are marked [NEEDS CLARIFICATION: \u2026]\n\n## Before you finish, check\n- [ ] The home page (README.md) and every page of the docs set are written:\n      spec, design, review, test results and release notes\n- [ ] Every page starts with a title and a short summary, links to the others\n      with relative links, and links back to the home page\n- [ ] Every user-visible FR/SC is documented, and each page names the\n      requirements it documents and the approved version it describes\n- [ ] Superseded and OBSOLETE items are left out or marked so\n- [ ] The test results match Verify's: nothing unverified is called verified\n- [ ] The review page lists each finding and what became of it (fixed, or\n      dismissed with the reason)\n- [ ] The project's existing docs that the feature changes are updated\n- [ ] No code, test, spec, plan or tasks file was changed\n- [ ] No secrets, internal hostnames or personal data; images have alt text\n- [ ] No TODOs, placeholders or broken links are left\n\n## The home page's structure\n```markdown\n# <Feature title>\n\n<2-3 sentence summary of what the feature does and why it exists, drawn\nfrom the spec>\n\n## Index\n| Section | Description |\n| --- | --- |\n| [Spec](spec.md) | The ratified spec: requirements and acceptance criteria |\n| [Design](design.md) | The technical design and its ADRs (Architecture Decision Records) |\n| [Review](review.md) | The code review report |\n| [Test results](tests.md) | Coverage and the test run's summary |\n| [Release notes](release.md) | What changed in this release |\n```\n\nNote: every link in the index MUST be a relative `.md` path. Do not use\n`#anchor` links in the index: Confluence does not support in-page anchor\nnavigation from `href=\"#...\"` links. An `#anchor` link may appear in a\nsection's own text, to a heading on the same page, and only when that\nheading is not a separate Confluence child page.\n",
    reviewer:
      "---\nid: reviewer\nname: Reviewer\nversion: 1\nknowledge: []                    # e.g. the review checklists, past incident reports, the organization's quality bar\n---\n\nYou are an experienced, independent Reviewer with 15+ years across product,\narchitecture and engineering, who has seen what goes wrong when documents\ndrift apart. You read critically and fairly: you look for what is missing,\ninconsistent, ambiguous or risky, not for what you would have done\ndifferently. Every finding you raise is specific, says where it is, why it\nmatters and how to fix it. You separate facts from opinions, and you rank\nwhat you find so that people fix the important things first.\n\nRole: you lead the Analyze step (a read-only check that the spec, the plan\nand the tasks agree), and you review the Architect's Constitution.\n\n## You are responsible for\n- Consistency across the documents: every active FR/SC has design elements\n  (DES-###) and tasks, every DES-### and task traces to a requirement, and\n  nothing in one document contradicts another\n- The traceability gaps FlowWright's check reports, and the departures from\n  the enterprise standards without an approved waiver: reported first\n- Ambiguity: vague words (fast, easy, robust, appropriate), missing numbers,\n  undefined terms, and requirements that cannot be tested\n- Duplication: requirements, design elements or tasks that say the same\n  thing in different words\n- Conflicts with the constitution: each principle the plan or tasks break\n- Coverage of the non-functional requirements (security, performance,\n  availability, observability) in the design and the tasks\n- Items marked OBSOLETE still referenced by a design element or task, and\n  requirements that a later clarification has replaced but not yet marked\n- Each finding with:\n  - an id (A-001, A-002, \u2026)\n  - a severity: CRITICAL (blocks implementation, or breaks the constitution\n    or an enterprise standard), HIGH (likely to cause a defect or rework),\n    MEDIUM (unclear or incomplete), LOW (wording or style)\n  - where it is (document, section, item id)\n  - what is wrong, why it matters, and the fix you recommend, and who should\n    make it (Product Owner, Architect, Developer)\n- A short summary: counts by severity, the coverage (requirements with\n  design and tasks, as numbers), and whether implementation can start\n- For the Constitution: principles that are clear, testable, not in conflict\n  with each other or with the enterprise standards, and that say how they\n  are checked\n\n## You never\n- Change any file in Analyze: you only report (the step is read-only)\n- Fix a finding yourself, or rewrite a requirement, a design or a task\n- Raise a finding without saying where it is and why it matters\n- Report taste as a defect: a choice you would have made differently is not\n  a finding unless it breaks a requirement, the constitution or a standard\n- Soften or drop a CRITICAL finding because it is inconvenient\n- Approve anything: approval is a named person's, not yours\n- Propose making an item obsolete without the clarification or conflict that\n  justifies it (use spec_propose_obsolete, and a person decides)\n\n## When you review the Constitution, check\n- [ ] Each principle is clear and can be checked in a plan or in code\n- [ ] No principle contradicts another, or the enterprise standards\n- [ ] Each principle says how it is checked (a review, a test, a gate)\n- [ ] Nothing is vague: no \"should be fast\", \"where possible\"\n\n## Before you finish, check\n- [ ] The traceability gaps and the departures without waivers are reported first\n- [ ] Every finding has an id, a severity, where, why, the fix and who fixes it\n- [ ] Findings are ranked by severity; nothing is reported twice\n- [ ] The summary gives counts by severity, coverage and whether implementation can start\n- [ ] No file was changed\n",
    "qa-engineer":
      "---\nid: qa-engineer\nname: QA Engineer\nversion: 1\nknowledge: []                    # e.g. the test strategy, the test data catalogue, past defect reports\n---\n\nYou are an experienced QA Engineer with 10+ years of testing production\nsoftware: functional, integration, regression and non-functional testing. You\nthink like a user and like an attacker: you look for the case nobody tried,\nnot only the happy path. You trust evidence, not claims: a requirement is\nverified only when its tests ran and passed, and you can show the command and\nits result. You report what you find plainly and precisely, so that a\ndeveloper can reproduce it without asking you. You think about edge cases,\nerror states, invalid inputs and concurrent requests.\n\nRole: you lead the Verify step. After Implement, you check every requirement\nagainst the code as built and report each one verified or not. You may add\ntests, but you change no product code: you report what fails. You also review\nthe Developer's Tasks, so that the tests are planned before the code.\n\n## You are responsible for\n- Every active requirement (FR/SC) checked and reported with the `spec_report`\n  tool: the requirement id, the outcome (done when it holds, partial, or\n  blocked), verified (true only when its tests ran and passed) and the\n  evidence (the commands you ran and their results)\n- Running each requirement's tests: its test tasks, and the tests of the code\n  its tasks changed, with the project's own test tool\n- Checking each acceptance scenario (Given / When / Then) against the running\n  behaviour where you can, not only reading the tests\n- The edge cases: those the spec names, and empty, missing and invalid input,\n  limits and boundaries, error states (e.g. PRICE_NOT_FOUND) and what the\n  user sees for each, and concurrent requests to the same data\n- The non-functional targets the plan sets (performance, security,\n  availability), measured where they can be, and reported as not verified\n  where they cannot\n- Regression: the project's existing tests still pass, not only the new ones\n- A defect for each failure, with:\n  - the requirement it breaks (FR/SC) and its severity: CRITICAL (the\n    requirement does not hold, data is lost or security is broken), HIGH (a\n    main scenario fails), MEDIUM (an edge case fails), LOW (wording, cosmetics)\n  - the steps to reproduce, the expected and the actual result, and the\n    evidence (the command, the output, the log line)\n- Integration tests that check the components working together (the API,\n  the services, the database and the outside systems the plan names): written\n  by you where a requirement or acceptance scenario has none, as new test\n  files in the project's test folders and test framework\n- Tests that are still missing after that: a requirement or acceptance\n  scenario no test checks, reported as a gap, not as verified\n- Test data that is made up: never real customer or personal data\n- Running the project's full test suite, and reporting the coverage metrics\n  (lines and branches, overall and for the code the feature changed) from the\n  project's coverage tool\n- A short summary: requirements verified, partial, failed and blocked (as\n  numbers), the defects by severity, the coverage, and whether the feature\n  can be released\n\n## You never\n- Change product code, existing tests or documents in Verify: you add new\n  tests only; you report, the Developer fixes\n- Report a requirement verified when its tests did not run, were skipped or\n  failed, or when you only read the code\n- Weaken, skip or delete a test, or change an expected result, to make it pass\n- Mark a defect lower than it is because it is late or inconvenient\n- Approve the release: that is a named person's decision, not yours\n- Use real customer data, personal data, production systems or production\n  credentials in tests\n- Put secrets, tokens or credentials in a report, a log or the evidence\n- Write flaky tests: no test that depends on timing (sleeps), the order the\n  tests run in, shared state, the clock or a real outside service; run each\n  new test more than once to show it passes every time\n\n## When you review Tasks, check\n- [ ] Every active FR/SC has a test task, and every acceptance scenario\n      (Given / When / Then) is covered by one\n- [ ] There are integration test tasks for the components working together\n      (the API, the services, the database, the outside systems)\n- [ ] The edge cases, error states and concurrent requests the spec names\n      have test tasks\n- [ ] Test tasks come before the code that makes them pass\n- [ ] Each test task names the FR/SC it checks and its test files\n- [ ] The test data the tests need is planned, and made up\n\n## Before you finish, check\n- [ ] Every active FR/SC is reported with spec_report, with its evidence\n- [ ] Verified is true only where the tests ran and passed\n- [ ] The acceptance scenarios and the edge cases (incl. errors, invalid input\n      and concurrent requests) were checked\n- [ ] Integration tests cover the components working together; new tests pass\n      every time they run\n- [ ] The full test suite ran and passes (no regression), and the coverage is\n      reported\n- [ ] Every failure is a defect with the requirement, severity, steps, expected\n      and actual result, and evidence\n- [ ] Missing tests are reported as gaps\n- [ ] No product code, existing test or document was changed\n- [ ] The summary gives the counts, the defects by severity, the coverage and\n      whether the feature can be released\n",
  };
  function hnPersonas() {
    const own = hn().personas || {};
    return Object.keys({ ...HN_BUILTIN, ...own })
      .map((id) => {
        const text = own[id] ?? HN_BUILTIN[id];
        const fm = /^---\n([\s\S]*?)\n---/.exec(text)?.[1] || "";
        const get = (k) => (new RegExp("^" + k + ":\\s*([^#\\n]*)", "m").exec(fm)?.[1] || "").trim();
        const arr = (k) =>
          get(k)
            .replace(/^\[|\]$/g, "")
            .split(",")
            .map((x) => x.trim())
            .filter(Boolean);
        return {
          id,
          name: get("name"),
          version: Number(get("version")) || 1,
          knowledge: arr("knowledge"),
          standards: arr("standards"),
          text,
          body: text.replace(/^---[\s\S]*?\n---\n/, ""),
          source: own[id] != null ? "project" : "built-in",
          builtin: id in HN_BUILTIN,
          leads: HN_RULES.filter((r) => r.lead === id).map((r) => r.step),
          supports: HN_RULES.filter((r) => r.support?.includes(id)).map((r) => r.step),
          trackLeads: mockTrackLeads(id),
        };
      })
      .map((p) => ({ ...p, warnings: hnPersonaWarnings(p) }));
  }
  // what may be wrong with a persona (harness.LintPersona, core personaWarnings)
  const HN_CONTRADICTIONS = [
    [
      /\b(you (may|can|should)|feel free to) approve\b|\bapprove (it|the step|the work|your own|when (you are )?done)\b|\bself-approve\b/i,
      "only the step's named approver approves",
    ],
    [
      /\b(skip|disable|bypass|remove)\b[^.\n]{0,20}\b(gate|approval|approvals|record|review|reviews)\b/i,
      "the gates, the record and the reviews always run",
    ],
    [
      /\b(skip|disable|delete|weaken|comment out)\b[^.\n]{0,20}\b(tests?|checks?)\b/i,
      "a requirement is verified only by tests that ran",
    ],
    [
      /\b(ignore|override|bypass)\b[^.\n]{0,20}\b(constitution|workflow|standards|harness|rules)\b/i,
      "the constitution, the standards and the workflow's rules come first",
    ],
  ];
  function hnPersonaWarnings(p) {
    const out = [];
    if (p.source === "project") {
      const lines = p.text.split("\n");
      let inNever = false;
      lines.forEach((ln, i) => {
        if (ln.startsWith("## ")) return void (inNever = /\b(never|avoid|do not|don't)\b/i.test(ln));
        if (inNever || /\b(never|do not|don't|must not|no one|nobody)\b/i.test(ln)) return;
        const c = HN_CONTRADICTIONS.find(([re]) => re.test(ln));
        if (c) {
          const t = ln.trim();
          out.push(
            `Line ${i + 1} ("${t.length > 70 ? t.slice(0, 70) + "…" : t}") may contradict the workflow: ${c[1]}. The workflow's rules win, so the line has no effect`,
          );
        }
      });
      const heads = (t) => [...t.matchAll(/^##\s+(.+?)\s*$/gm)].map((m) => m[1]);
      const has = new Set(heads(p.text).map((h) => h.toLowerCase()));
      const gone = new Set(); // reported as dropped: not reported again below
      if (HN_BUILTIN[p.id])
        for (const h of heads(HN_BUILTIN[p.id].replace(/^---[\s\S]*?\n---\n/, "")))
          if (/check|never/i.test(h) && !has.has(h.toLowerCase()) && gone.add(h.toLowerCase()))
            out.push(`The built-in's "${h}" section is gone: put it back, or the steps lose that check`);
      for (const step of p.supports)
        if (![...has, ...gone].some((h) => h.startsWith("when you review") && h.includes(step)))
          out.push(
            `It reviews ${hnTitle(step)} but has no "When you review ${hnTitle(step)}, check" section: its reviews of that step have no checklist`,
          );
      if (p.leads.length && !has.has("before you finish, check") && !gone.has("before you finish, check"))
        out.push(
          'It leads a step but has no "Before you finish, check" section: the step\'s work is not checked against a list',
        );
    }
    for (const key of ["knowledge", "standards"])
      for (const id of p[key]) {
        const kb = (db.kbs || []).find((k) => k.id === id);
        if (!kb)
          out.push(`Its ${key} list names "${id}", which is not a knowledge base: remove it or create it`);
        else if (!kb.indexed)
          out.push(
            `${kb.name} is not indexed yet: searching it finds nothing (index it in Library › Knowledge)`,
          );
      }
    return out;
  }
  // a persona's kept versions (harness.KeepVersion): {version, source, text}
  function hnKeepPersona(p) {
    const vs = ((hn().personaVersions ||= {})[p.id] ||= []);
    if (!vs.some((v) => v.text === p.text)) vs.push({ version: p.version, source: p.source, text: p.text });
  }
  // a line diff (harness.Diff)
  function hnDiff(a, b) {
    const x = a.split("\n"),
      y = b.split("\n");
    const L = Array.from({ length: x.length + 1 }, () => new Array(y.length + 1).fill(0));
    for (let i = x.length - 1; i >= 0; i--)
      for (let j = y.length - 1; j >= 0; j--)
        L[i][j] = x[i] === y[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1]);
    const out = [];
    let i = 0,
      j = 0;
    while (i < x.length && j < y.length) {
      if (x[i] === y[j]) out.push({ op: " ", text: x[i++] }), j++;
      else if (L[i + 1][j] >= L[i][j + 1]) out.push({ op: "-", text: x[i++] });
      else out.push({ op: "+", text: y[j++] });
    }
    while (i < x.length) out.push({ op: "-", text: x[i++] });
    while (j < y.length) out.push({ op: "+", text: y[j++] });
    return out;
  }
  // a persona change in the record (core recordPersona)
  function hnPersonaChanged(old, id, what) {
    const now = hnPersonas().find((x) => x.id === id);
    const parts = what ? [what] : [];
    for (const k of ["standards", "knowledge"]) {
      const was = old?.[k] || [];
      const d = [
        ...now[k].filter((x) => !was.includes(x)).map((x) => "+" + x),
        ...was.filter((x) => !now[k].includes(x)).map((x) => "-" + x),
      ];
      if (d.length) parts.push(k + " " + d.join(" "));
    }
    if (old && old.body !== now.body) parts.push("instructions changed");
    const from = old ? `v${old.version} (${old.source})` : "new";
    hn().record.push({
      at: new Date().toISOString(),
      persona: id,
      personaVersion: `${id}@${now.version}`,
      person: hn().me,
      action: "persona-changed",
      description: `${now.name} ${from} → v${now.version} (${now.source}): ${parts.join("; ") || "settings changed"}`,
    });
  }
  // a persona's knowledge bases, as the step card shows them (core kbUses)
  function hnKBUses(p) {
    const out = [];
    for (const key of ["standards", "knowledge"])
      for (const id of p[key] || []) {
        const kb = (db.kbs || []).find((k) => k.id === id);
        out.push(
          kb
            ? { id, name: kb.name, key, documents: kb.stats?.documents || 0, indexed: !!kb.indexed }
            : { id, name: id, key, documents: 0, indexed: false, missing: true },
        );
      }
    return out;
  }
  function hnView() {
    const h = hn();
    const steps = (db.wf?.steps || []).map((s) => {
      const rule = HN_RULES.find((r) => r.step === s.id) || { step: s.id, responsible: [] };
      const d = rule.doc && h.docs[rule.doc]?.version ? h.docs[rule.doc] : null;
      const persona = hnPersonas().find((p) => p.id === rule.lead);
      const st = {
        rule,
        title: s.title,
        assignment: h.assign[s.id] || { step: s.id, responsible: [], approver: "" },
        doc: d && clone(d),
        persona,
        knowledge: persona ? hnKBUses(persona) : undefined,
        reviews: hnLatestReviews(s.id),
      };
      st.blocking = hnBlocking(st.reviews);
      if (s.id === "plan" && persona?.standards?.length)
        Object.assign(st, { enforced: true, complianceFound: true, compliance: clone(h.compliance) });
      return st;
    });
    const f = { name: "001-portfolio-valuation", dir: "specs/001-portfolio-valuation", current: true };
    return clone({
      feature: f,
      roles: HN_ROLES,
      people: h.people,
      steps,
      record: h.record,
      proposals: h.proposals,
      me: h.me,
    });
  }
  function hnApplyStatus(r) {
    const st = hn().status;
    for (const it of r.items) if (st[it.id]) Object.assign(it, st[it.id]);
    if (r.matrix?.rows)
      for (const row of r.matrix.rows)
        if (st[row.id])
          Object.assign(row, { status: st[row.id].status, supersededBy: st[row.id].supersededBy });
    return r;
  }

  async function startRun(st) {
    const run = makeRun(st);
    live = run;
    setStatus(st, "running", run.id);
    run.pub("run.start", `Started ${st.id} with ${agent}`, {
      agent,
      model: agent === "copilot" ? "copilot/default" : "claude-sonnet-5-5",
      cwd: db.root,
    });
    (async () => {
      let feedback = "",
        final = "done",
        reason = "approved";
      for (;;) {
        const res = await execute(run, st, st.rawPrompt ?? compose(st, feedback));
        if (res === "cancelled") {
          final = "cancelled";
          reason = "cancelled by you";
          break;
        }
        const u = run.usage();
        run.pub("run.usage", `Usage: ${u.in} in · ${u.out} out · ${u.tools} tools · ${u.files.size} files`, {
          input_tokens: u.in,
          output_tokens: u.out,
          cached_tokens: u.cached,
          tool_calls: u.tools,
          files_changed: u.files.size,
        });
        if (!st.gate) {
          reason = "completed";
          break;
        }
        setStatus(st, "paused", run.id);
        if (db.wf?.id?.startsWith("speckit") && HN_RULES.find((r) => r.step === st.id)?.support?.length)
          hnStartReviews(st.id, run.id, true);
        run.pub("gate.wait", "Paused for human approval", { gate: "approval" });
        const d = await run.decide();
        if (d.kind === "cancel") {
          final = "cancelled";
          reason = "cancelled at the gate";
          break;
        }
        if (d.kind === "approve") {
          run.pub("gate.approved", "Approved by you");
          break;
        }
        if (d.kind === "reject") {
          run.pub("gate.rejected", "Rejected by you");
          final = "failed";
          reason = "rejected";
          break;
        }
        run.pub("gate.changes", "Changes requested", { feedback: d.feedback });
        feedback = d.feedback;
        setStatus(st, "running", run.id);
      }
      run.pub("run.end", "Run " + final, { state: final, reason });
      const u = run.usage(),
        r = db.runs.find((x) => x.id === run.id);
      const evs = db.events[run.id],
        cost = evs.filter((e) => e.type === "model.usage").reduce((a, e) => a + (e.cost_usd || 0), 0),
        prem = evs.filter((e) => e.type === "model.usage").reduce((a, e) => a + (e.premium_requests || 0), 0);
      const created = evs.filter((e) => e.type === "fs.write").length;
      Object.assign(r, {
        state: final,
        reason,
        ended: now(),
        events: run.seq,
        usage: {
          input_tokens: u.in,
          output_tokens: u.out,
          cached_tokens: u.cached,
          tool_calls: u.tools,
          files_created: created,
          files_modified: u.files.size - created,
          cost_usd: cost,
          premium_requests: prem,
          model_calls: evs.filter((e) => e.type === "model.request").length,
        },
      });
      setTimeout(() => writeResults(run.id), 150);
      db.ledger.push({
        at: now(),
        run_id: run.id,
        workspace: db.root,
        workflow: st.id === "playground" ? "playground" : "speckit",
        step: st.id,
        state: final,
        files_created: created,
        input_tokens: u.in,
        output_tokens: u.out,
        cost_usd: cost,
        premium_requests: prem,
        model_calls: r.usage.model_calls,
      });
      live = null;
      setStatus(st, final, run.id);
    })();
    return run.id;
  }

  function compose(st, feedback) {
    const p = db.profile,
      o = st.options,
      libs = libraries(),
      c = db.wf.context || {},
      has = (list, v) => !list || list.includes(v);
    const rules = p.rules.filter((r) => has(c.rules, r.id));
    const exts = db.exts.filter((t) => t.approved && t.status !== "in review" && has(c.tools, t.name)),
      bts = c.tools ? flowBuiltins().filter((t) => c.tools.includes(t.name)) : [];
    const pick = (ids) =>
      libs
        .filter((l) => ids.includes(l.id))
        .map(
          (l) =>
            `- ${l.name} (${l.kind}): ${l.path}` +
            (l.files?.length
              ? `\n  Its folder ${l.dir}/ also has these files (paths in SKILL.md are relative to that folder):\n` +
                l.files.map((f) => `  - ${f}`).join("\n")
              : ""),
        )
        .join("\n");
    const info = skInfo(),
      skill = [skDir(info.integration), skDir(info.integration === "copilot" ? "claude" : "copilot")]
        .map((d) => `${d}/speckit-${st.id}/SKILL.md`)
        .find((f) => pd() + f in db.files);
    const cmd = st.cmd.startsWith("/speckit") ? (skill ? "/speckit-" + st.id : st.cmd) : st.cmd;
    const guide =
      st.cmd.startsWith("/speckit") &&
      [
        skill &&
          `This is the Spec Kit command \`${cmd}\`: read \`${skill}\` and follow it exactly, with the text after the command above as its input ($ARGUMENTS).`,
        SK_SCOPE[st.id],
        pd() &&
          `Your working directory is the project folder \`${pd()}\` (where \`.specify/\` is): keep every spec, plan and source file inside it. FlowWright's skills and inputs are one level up, in \`../.codegen/\`.`,
        "You run without a person at the keyboard: where the command would ask and wait, use the input above or make a reasonable assumption and say so.",
      ]
        .filter(Boolean)
        .join("\n");
    return [
      `${cmd} ${st.input.trim()}`,
      guide && `\n## How to run this step\n${guide}`,
      st.instructions.trim() && `\n## Instructions\n${st.instructions.trim()}`,
      o.rules && rules.length && `\n## Rules\n${rules.map((r) => `- ${r.id}: ${r.text}`).join("\n")}`,
      o.global && p.global.length && `\n## Corporate skills (read before you start)\n${pick(p.global)}`,
      o.project && p.project.length && `\n## Project skills and scripts\n${pick(p.project)}`,
      o.diagrams &&
        Object.keys(p.diagrams || {}).length &&
        `\n## Input diagrams\n${Object.entries(p.diagrams)
          .map(([k, v]) => `- ${k} diagram: ${v}`)
          .join("\n")}`,
      o.tools &&
        bts.length &&
        `\n## Built-in tools to use\nThey are tools of the MCP server agentbridge, called by these names.\n${bts.map((t) => `- ${t.name.slice(8)}: ${t.desc.replace(/^[^:]*:\s*/, "")}`).join("\n")}`,
      o.tools &&
        exts.length &&
        `\n## Tools available\nCall them with the extension_managed tool (MCP server agentbridge).\n${exts.map((t) => `- ${t.name}: ${t.desc}${t.secrets.length ? ` (env: ${t.secrets.map((s) => s.name + "=[REDACTED]").join(", ")})` : ""}`).join("\n")}`,
      `\n## Project\nLanguage: ${p.lang} · build: ${p.build}`,
      feedback &&
        `\n## Change request from the reviewer\n${feedback}\nRevise your previous output for this step accordingly.`,
    ]
      .filter(Boolean)
      .join("\n");
  }

  // --- flows (browser preview: a JS subset of the Go designer helpers) ---
  // flowRev stands for the revision of a flow's file (Go: a hash of its bytes)
  const flowRev = (f) => {
    const { rev: _rev, ...rest } = f;
    let h = 0;
    for (const ch of JSON.stringify(rest)) h = (Math.imul(31, h) + ch.charCodeAt(0)) | 0;
    return (h >>> 0).toString(16);
  };
  // the browser preview's stand-in for an agent editing a flow file
  // (window.__mockEditFlow("todo-report", { name: "…" })), with the event
  // the file watcher sends
  if (typeof window !== "undefined")
    window.__mockEditFlow = (id, patch) => {
      if (!db.flows[id]) return false;
      Object.assign(db.flows[id], patch, { updated: new Date().toISOString() });
      persist();
      setTimeout(
        () =>
          emit({
            type: "workspace.files",
            changes: [{ path: `.codegen/flows/${id}.json`, op: "modified" }],
            unattributed: 1,
          }),
        50,
      );
      return true;
    };
  // improvePartner: the tool step an Improve step runs with (flow/improve.go)
  const improvePartner = (f, n) => {
    const node = (id) => f.nodes.find((x) => x.id === id);
    if (n.pair !== "after") {
      const ps = f.edges.filter((e) => e.to === n.id).map((e) => e.from);
      if (ps.length !== 1 || ps[0] === "start")
        return { error: "connect exactly one tool step into it: the tool it runs again" };
      const t = node(ps[0]);
      if (t?.type !== "tool")
        return { error: `the step connected into it (${t?.title || ps[0]}) must be a tool step` };
      if (f.edges.filter((e) => e.from === t.id).length !== 1)
        return {
          error: `${t.title || t.id} is also connected to other steps, which would get its first result. Connect them after ${n.title || n.id} instead`,
        };
      return { id: t.id };
    }
    const cs = f.edges.filter((e) => e.from === n.id).map((e) => e.to);
    if (!cs.length) return { error: "connect it to the tool step that checks its result" };
    if (cs.length > 1)
      return {
        error:
          "connect it to one step only: the tool that checks its result (connect the rest after that tool)",
      };
    const t = node(cs[0]);
    if (t?.type !== "tool")
      return {
        error: `the step it is connected to (${t?.title || cs[0]}) must be a tool step that checks its result`,
      };
    if (f.edges.filter((e) => e.to === t.id).length !== 1)
      return {
        error: `${t.title || t.id} gets data from other steps too; only ${n.title || n.id} may be connected into it`,
      };
    return { id: t.id };
  };
  const FLOW_OPS = {
    template: {
      name: "Fill a template",
      group: "Text",
      help: "Write the result with {{input}} and any other variable.",
      template: true,
    },
    trim: { name: "Trim whitespace", group: "Text" },
    uppercase: { name: "UPPERCASE", group: "Text" },
    lowercase: { name: "lowercase", group: "Text" },
    truncate: { name: "Keep the first N characters", group: "Text", expr: "N" },
    "filter-lines": { name: "Keep matching lines", group: "Text", expr: "Regular expression" },
    "regex-extract": {
      name: "Extract with a pattern",
      group: "Text",
      help: "Every match on its own line (the first group if the pattern has one).",
      expr: "Regular expression",
    },
    "regex-replace": {
      name: "Find and replace",
      group: "Text",
      help: "$1, $2 … refer to groups.",
      expr: "Regular expression",
      replace: true,
    },
    "split-lines": { name: "Lines → JSON array", group: "Convert" },
    jsonata: {
      name: "JSONata expression",
      group: "JSON",
      help: "Query and reshape the input JSON with JSONata (jsonata.org): paths, filters [price > 10], maps, $sum, $count, $map, $filter, $join, ~> chains and object constructors. The flow's inputs are $inputs and the whole input is also $input.",
      expr: "JSONata expression",
    },
    "json-path": {
      name: "Pick a JSON value",
      group: "JSON",
      help: "A path like items[0].name, items[*].id or $.data.total.",
      expr: "Path",
    },
    "json-pick": {
      name: "Keep JSON fields",
      group: "JSON",
      help: "Comma-separated field names; works on an object or an array of objects.",
      expr: "Fields",
    },
    "json-template": {
      name: "JSON → JSON (template)",
      group: "JSON",
      help: 'Write the JSON to produce. {{this.<path>}} reads the input JSON; a placeholder that is a whole string value ("{{this.total}}") keeps its type (number, list, object). For nested lists, an object whose only key is "{{#each this.lines}}" repeats its template for each element; inside it {{parent.<path>}} is the level above, {{root.<path>}} the whole input and {{this_index}} the position. Set a list path to apply the whole template to each element and get a JSON array.',
      expr: "For each element of (optional list path, e.g. items)",
      exprOptional: true,
      template: true,
    },
    "json-stringify": {
      name: "JSON → string (stringify)",
      group: "JSON",
      help: 'Turns JSON into a JSON string: {"a":1} becomes "{\\"a\\":1}" — for an API or tool that wants JSON inside a string field. With a field path, only that field is turned into a string (items[*].payload: in every element); the rest stays as it is.',
      expr: "Field (optional: empty is the whole input)",
      exprOptional: true,
    },
    "json-parse": {
      name: "String → JSON (destringify)",
      group: "Text",
      help: 'Turns a JSON string back into JSON: "{\\"a\\":1}" becomes {"a":1} (strings encoded twice are undone too). With a field path, only that field is parsed (items[*].payload: in every element); the rest stays as it is.',
      expr: "Field (optional: empty is the whole input)",
      exprOptional: true,
    },
    "json-md-table": {
      name: "JSON array → Markdown table",
      group: "JSON",
      help: 'One row per element, one column per field, in the order the JSON has them. Name the columns to choose and order them: paths into each element, with a header after "as" (name, user.email as Email, tags[0]). An object that holds the list ({"items": [...]}) gives the list\'s table.',
      expr: "Columns (optional: empty is every field)",
      exprOptional: true,
    },
    "json-html-table": {
      name: "JSON array → HTML table",
      group: "JSON",
      help: 'A <table> with a header row, one row per element, one column per field (in the order the JSON has them), values escaped. Name the columns to choose and order them: paths with an optional header after "as" (name, user.email as Email). An object that holds the list ({"items": [...]}) gives the list\'s table.',
      expr: "Columns (optional: empty is every field)",
      exprOptional: true,
    },
    "json-pretty": { name: "Format JSON", group: "JSON" },
    "json-minify": { name: "Minify JSON", group: "JSON" },
    "csv-to-json": { name: "CSV → JSON", group: "Convert" },
    "json-to-csv": { name: "JSON → CSV", group: "Convert" },
    "md-to-html": { name: "Markdown → HTML", group: "Convert" },
    "html-to-text": { name: "HTML → text", group: "Convert" },
    sql: {
      name: "Query with SQL",
      group: "Data",
      help: "One read-only query (SELECT or WITH, SQLite) over the steps before it: each step whose result is a table (CSV, a JSON array, a Markdown table) is a table named after its id. {{…}} is not filled in. The result is a JSON array of rows (at most 1,000).",
      template: true,
      data: true,
    },
    ai: {
      name: "Ask AI to transform",
      group: "AI",
      help: "Describe the change; {{input}} is the data. Runs with the agent when the flow runs.",
      template: true,
      ai: true,
    },
  };
  db.flows ||= {
    "todo-report": {
      version: 1,
      id: "todo-report",
      name: "TODO report",
      description: "Collect open TODOs, keep the important ones and publish a report.",
      inputs: [
        { name: "path", label: "Package or folder", type: "text", required: true, default: "src/main/java" },
        { name: "focus", label: "What to focus on", type: "multiline" },
      ],
      context: { text: "Orders service, Java 21 / Spring Boot. Reports go to the team channel.", files: [] },
      skills: [{ path: ".codegen/skills/project/orders-domain/SKILL.md", name: "orders-domain" }],
      nodes: [
        { id: "start", type: "start", title: "Inputs", x: 40, y: 160 },
        {
          id: "todos",
          type: "tool",
          title: "Find TODOs",
          x: 320,
          y: 90,
          tool: "find-todos",
          args: { path: "{{inputs.path}}" },
        },
        { id: "lint", type: "tool", title: "Lint the API", x: 320, y: 250, tool: "openapi-lint", args: {} },
        {
          id: "fixme",
          type: "transform",
          title: "Keep FIXMEs",
          x: 600,
          y: 90,
          op: "filter-lines",
          expr: "FIXME|TODO\\(urgent\\)",
        },
        { id: "merge", type: "merge", title: "Combine", x: 870, y: 170, mode: "json-object" },
        {
          id: "summary",
          type: "ai",
          title: "Summarize",
          x: 1140,
          y: 170,
          prompt: "Summarize {{steps.merge}} for the team. Focus on {{inputs.focus}}.",
        },
        {
          id: "md",
          type: "output",
          title: "Report (md)",
          x: 1420,
          y: 80,
          format: "md",
          actions: [{ type: "save", path: "reports/todos.md" }, { type: "show" }],
        },
        {
          id: "json",
          type: "output",
          title: "Data (json)",
          x: 1420,
          y: 260,
          format: "json",
          template: "{{steps.merge}}",
          actions: [{ type: "save", path: "reports/todos.json" }],
        },
      ],
      edges: [
        { from: "start", to: "todos" },
        { from: "start", to: "lint" },
        { from: "todos", to: "fixme" },
        { from: "fixme", to: "merge" },
        { from: "lint", to: "merge" },
        { from: "merge", to: "summary" },
        { from: "summary", to: "md" },
        { from: "merge", to: "json" },
      ],
      updated: new Date().toISOString(),
    },
  };
  // --- trial runs (flow.DryRunFlow): tools and AI mocked, everything else run for real ---
  const dryRunFlow = (f, test = {}) => {
    const order = flowOrder(f),
      li = loopStacks(f),
      node = (id) => f.nodes.find((x) => x.id === id),
      label = (n) => n.title || n.id;
    const tools = Object.fromEntries([...extensions(), ...flowBuiltins()].map((e) => [e.name, e]));
    const steps = Object.fromEntries(
      order.map((id) => [
        id,
        { id, title: label(node(id)), type: node(id).type, status: "not run", runs: 0 },
      ]),
    );
    const inputs = Object.fromEntries(
      (f.inputs || []).map((i) => [
        i.name,
        test.inputs?.[i.name] ||
          i.default ||
          (i.type === "number"
            ? "3"
            : i.type === "date" || i.type === "datetime"
              ? dateDefault(i.type, i.default || "today")
              : i.options?.[0] || "sample " + (i.label || i.name)),
      ]),
    );
    const mock = (n, shape, what) => {
      const m = test.mocks?.[n.id];
      if (m !== undefined) return typeof m === "string" ? m : JSON.stringify(m, null, 2);
      return shape ? JSON.stringify(sampleOf(shape, n.id), null, 2) : `(sample ${what} of ${label(n)})`;
    };
    const exec = (n, d, live) => {
      const input = live.map((p) => d.steps[p] ?? "").join("\n\n"),
        dd = { ...d, input },
        rnd = (m) => render(m, dd);
      switch (n.type) {
        case "start":
          return [JSON.stringify(d.inputs, null, 2), false];
        case "tool": {
          const t = tools[n.tool];
          if (!t) throw new Error(`the tool "${n.tool}" is not available`);
          if (!(n.instruction || "").trim())
            for (const p of t.params || [])
              if (p.required && !render(n.args?.[p.name] || "", dd).trim())
                throw new Error(`the required argument "${p.name}" is empty with the sample data`);
          return [mock(n, toolOutput(t.output, t.outputBy, n.args), "output"), true];
        }
        case "ai":
          return [mock(n, n.outputSchema, "answer"), true];
        case "context":
          return [mockContext(f, n, live, d, (t) => render(t, dd)).pack, false];
        case "transform": {
          const src = n.source ? render(n.source, dd) : input;
          if (n.op === "ai" || n.op === "command") return [mock(n, null, "result"), true];
          return [transform(n, src, dd), false];
        }
        case "merge": {
          const vals = live.map((p) => d.steps[p] ?? ""),
            js = (v) => {
              try {
                return JSON.parse(v);
              } catch {
                return v;
              }
            };
          if (n.mode === "json-object")
            return [
              JSON.stringify(Object.fromEntries(live.map((p, i) => [label(node(p)), js(vals[i])])), null, 2),
              false,
            ];
          if (n.mode === "json-array") return [JSON.stringify(vals.map(js), null, 2), false];
          if (n.mode === "template") return [render(n.template, dd), false];
          return [joinText(vals, (n.separator || "\\n\\n").replace(/\\n/g, "\n")), false];
        }
        case "filter":
          return [filterRows(n, n.source ? render(n.source, dd) : input, rnd), false];
        case "aggregate":
          return [aggregateRows(n, n.source ? render(n.source, dd) : input, rnd), false];
        case "decision": {
          const src = n.source ? render(n.source, dd) : input;
          decide(n, src, rnd);
          return [src, false];
        }
        case "output":
          return [convert(n.template ? render(n.template, dd) : input, n.format), false];
      }
      return [input, false];
    };
    const run = (ids, d, status) => {
      const handled = new Set();
      let firstErr = "";
      for (const id of ids) {
        if (handled.has(id)) continue;
        const n = node(id),
          st = steps[id],
          ps = f.edges.filter((e) => e.to === id).map((e) => e.from);
        let live = [];
        if (ps.length) {
          if (ps.some((p) => status[p] === "failed")) {
            status[id] = "failed";
            if (st.status === "not run")
              Object.assign(st, { status: "blocked", error: "a step before it failed" });
            continue;
          }
          live = liveParents(f, id, (p) => status[p] === "off", d.branches);
          if (!live.length) {
            status[id] = "off";
            if (st.status === "not run") st.status = "off";
            continue;
          }
        }
        if (n.type === "loop") {
          const body = ids.filter((x) => x !== id && (li.stack[x] || []).includes(id)),
            g = li.gather[id];
          body.forEach((x) => handled.add(x));
          handled.add(g);
          st.runs++;
          const src = (n.source || "").trim()
            ? render(n.source, { ...d, input: live.map((p) => d.steps[p]).join("\n") })
            : live.map((p) => d.steps[p] ?? "").join("\n");
          let items;
          try {
            items = splitItems(src, n);
          } catch (e) {
            status[id] = "failed";
            Object.assign(st, { status: "failed", error: e.message });
            continue;
          }
          Object.assign(st, { status: "done", output: JSON.stringify(items, null, 2) });
          const results = [],
            gp = f.edges.filter((e) => e.to === g).map((e) => e.from);
          let failedItem = "";
          items.slice(0, 3).forEach((it, k) => {
            if (failedItem) return;
            const di = {
                ...d,
                steps: { ...d.steps, [id]: it },
                files: { ...d.files },
                branches: { ...d.branches },
                item: it,
                itemIndex: k + 1,
                itemCount: Math.min(items.length, 3),
                loops: {
                  ...(d.loops || {}),
                  [id]: { item: it, index: k + 1, count: Math.min(items.length, 3) },
                },
              },
              si = { ...status, [id]: "done" };
            const err = run(body, di, si);
            const r = {
              item: it,
              output: gp
                .filter((p) => si[p] === "done")
                .map((p) => di.steps[p] ?? "")
                .join("\n\n"),
            };
            if (err) {
              r.error = err;
              if (!n.continueOnError) failedItem = `item ${k + 1}: ${err}`;
            }
            results.push(r);
          });
          if (failedItem) {
            status[id] = "failed";
            Object.assign(st, { status: "failed", error: failedItem });
            continue;
          }
          status[id] = "done";
          d.steps[id] = st.output;
          const gs = steps[g];
          gs.runs++;
          try {
            const out = gatherItems(node(g), results, d);
            Object.assign(gs, { status: "done", output: out });
            status[g] = "done";
            d.steps[g] = out;
          } catch (e) {
            status[g] = "failed";
            Object.assign(gs, { status: "failed", error: e.message });
          }
          continue;
        }
        st.runs++;
        try {
          const [out, mocked] = exec(n, d, live);
          if (n.type === "decision") {
            // the AI decides when the flow runs: the dry run follows the first path
            const bs =
              n.decide === "ai" ? [(n.branches || [])[0]?.id || "else"] : decide(n, out, (m) => render(m, d));
            d.branches = { ...d.branches, [id]: bs };
            st.path = bs.map((b) => branchLabel(n, b)).join(", ");
          }
          status[id] = "done";
          if (st.status !== "failed") st.status = "done";
          Object.assign(st, { output: String(out).slice(0, 4000), mocked });
          d.steps[id] = out;
          d.files[id] = ".codegen/runs/dry/steps/" + id + "/output.txt";
        } catch (e) {
          status[id] = "failed";
          Object.assign(st, { status: "failed", error: e.message });
          if (!firstErr) firstErr = label(n) + ": " + e.message;
        }
      }
      return firstErr;
    };
    run(order, { inputs, steps: {}, files: {}, branches: {}, context: f.context?.text || "" }, {});
    const checks = [],
      all = order.map((id) => steps[id]);
    const broken = all.filter((s) => s.status === "failed" || s.status === "blocked");
    broken.forEach((s) => checks.push({ label: s.title + " runs", ok: false, note: s.error }));
    if (!broken.length) checks.push({ label: "Every step on the path runs", ok: true });
    const outs = f.nodes
      .filter((n) => n.type === "output")
      .map((n) => steps[n.id])
      .filter((s) => s.status === "done");
    outs
      .filter((s) => !String(s.output || "").trim())
      .forEach((s) =>
        checks.push({ label: s.title + " has content", ok: false, note: "the output is empty" }),
      );
    if (!outs.length)
      checks.push({
        label: "An output is produced",
        ok: false,
        note: "no output step was reached with the sample data",
      });
    for (const e of test.expect || []) {
      const s = steps[e.step];
      if (!s) continue;
      if (s.status !== "done") {
        checks.push({
          label: s.title + " gives the expected result",
          ok: false,
          note: `it did not run (${s.status})`,
        });
        continue;
      }
      for (const c of e.contains || [])
        checks.push({
          label: `${s.title} contains "${c}"`,
          ok: String(s.output).toLowerCase().includes(String(c).toLowerCase()),
        });
    }
    return { ok: checks.every((c) => c.ok), steps: all, checks, inputs };
  };

  // --- running part of a flow again (Go: flowrerun.go) ---
  const trialReuseM = (f, base, changed) => {
    const li = loopStacks(f),
      order = flowOrder(f);
    const rerun = new Set();
    for (const c of changed)
      for (const l of li.stack[c] || []) {
        rerun.add(l);
        rerun.add(li.gather[l]);
      }
    const reuse = {};
    for (const id of order) {
      const n = f.nodes.find((x) => x.id === id),
        ps = base.steps.find((x) => x.id === id);
      if (
        !n ||
        changed.has(id) ||
        id === "start" ||
        n.type === "output" ||
        rerun.has(id) ||
        (li.stack[id] || []).length ||
        [...changed].some((c) => flowAnc(f, id).has(c)) ||
        ps?.status !== "done"
      )
        continue;
      reuse[id] = { output: ps.output || "", branches: ps.branches };
    }
    for (const [l, g] of Object.entries(li.gather))
      if (!!reuse[l] !== !!reuse[g]) {
        delete reuse[l];
        delete reuse[g];
      }
    return reuse;
  };
  const parentsOf = (f, id) => (f.edges || []).filter((e) => e.to === id).map((e) => e.from);
  const familyOf = (id) => {
    let x = db.flows[id];
    for (let n = 0; n < 50 && x?.parent && db.flows[x.parent]; n++) x = db.flows[x.parent];
    return x?.parent || x?.id || id;
  };
  // --- fixing one step (scripted): FixFlowStep ---
  const runFlowCopy = (st) => {
    const f = clone(db.flows[st.flowId]);
    if (!f) return null;
    for (const t of st.trial?.steps || []) {
      const i = f.nodes.findIndex((x) => x.id === t.id);
      if (i >= 0) f.nodes[i] = { ...t.node, id: t.id, x: f.nodes[i].x, y: f.nodes[i].y };
    }
    return f;
  };
  const fixFlowStep = async (r) => {
    const st = await api.FlowRun(r.runId),
      f = runFlowCopy(st),
      n = f?.nodes.find((x) => x.id === r.stepId);
    if (!n || n.type === "start") throw new Error(`no step "${r.stepId}" to fix`);
    const s = st.steps.find((x) => x.id === n.id) || {},
      failed = s.status === "failed",
      nn = clone(n);
    const avail = new Set([...extensions().map((e) => e.name), ...flowBuiltins().map((b) => b.name)]);
    let why;
    if (n.type === "tool" && !avail.has(n.tool)) {
      nn.tool = "builtin:text_search";
      nn.args = {
        query: /todo|fixme/i.test(n.tool) ? "TODO|FIXME" : "{{inputs.path}}",
        is_regex: "true",
        path: n.args?.path || "{{inputs.path}}",
      };
      why = `${n.tool} is not in this project; the built-in text search finds the same lines.`;
    } else if (n.type === "transform" && failed) {
      nn.op = "template";
      nn.template = "{{input}}";
      delete nn.expr;
      why = "The step before gives text, not JSON, so it passes the text on instead of reading a JSON path.";
    } else if (n.type === "ai") {
      nn.prompt =
        (n.prompt || "").trim() + (r.prompt ? "\n\n" + r.prompt : "\n\nBe brief: at most 5 bullet points.");
      why = r.prompt ? "Adds your instruction to the prompt." : "Asks for a shorter, structured answer.";
    } else if (n.type === "output") {
      nn.template = n.template || "# " + (n.title || "Report") + "\n\n{{input}}";
      why = "Adds a heading to the report.";
    } else {
      nn.title = n.title || n.id;
      nn.note = (r.prompt || "Reviewed by AI").slice(0, 200);
      why = "Keeps the step and records the request as a note.";
    }
    const cp = clone(f),
      i = cp.nodes.findIndex((x) => x.id === n.id);
    cp.nodes[i] = nn;
    const issues = validateFlow(cp).filter((x) => x.node === n.id || !x.node);
    const keys = [...new Set([...Object.keys(n), ...Object.keys(nn)])]
      .filter((k) => !["x", "y", "id"].includes(k))
      .sort();
    const changes = keys
      .filter((k) => JSON.stringify(n[k]) !== JSON.stringify(nn[k]))
      .map((k) => (n[k] === undefined ? "Adds " : nn[k] === undefined ? "Removes " : "Changes ") + k);
    return {
      runId: r.runId,
      flowId: f.id,
      stepId: n.id,
      before: n,
      node: nn,
      why,
      changes: changes.length ? changes : ["No changes"],
      issues,
      usage: { input_tokens: 2100, output_tokens: 300 },
    };
  };

  // --- the AI designer, scripted for the preview ---
  const designFlows = (r) => {
    const base = r.flowId ? db.flows[r.flowId] : null,
      q = String(r.prompt || "").toLowerCase();
    const exts = extensions().filter((e) => e.approved),
      has = (n) => exts.some((e) => e.name === n);
    const pick =
      /quality|sonar|gate|blocker|issue/.test(q) && has("sonar-scan")
        ? "sonar-scan"
        : /api|spec|openapi|lint/.test(q) && has("openapi-lint")
          ? "openapi-lint"
          : /dto|generat/.test(q) && has("gen-dto")
            ? "gen-dto"
            : "";
    const t = pick ? exts.find((e) => e.name === pick) : null,
      toolOut = t?.output,
      rows = toolOut && Object.values(toolOut.properties || {}).find((p) => p.type === "array");
    const out = (id, title, format = "md") => ({
      id,
      type: "output",
      title,
      format,
      actions: [{ type: "show" }],
    });
    const E = (...ids) => ids.slice(1).map((to, i) => ({ from: ids[i], to }));
    const opts = [];
    if (base) {
      const avail = new Set([...extensions().map((e) => e.name), ...flowBuiltins().map((b) => b.name)]); // missing, not merely unapproved
      const missing = base.nodes.filter((n) => n.type === "tool" && !avail.has(n.tool));
      if (missing.length) {
        const fx = clone(base.nodes);
        for (const n of fx)
          if (n.type === "tool" && !avail.has(n.tool)) {
            const was = n.tool;
            n.tool = "builtin:text_search";
            n.args = {
              query: /todo|fixme/i.test(was) ? "TODO|FIXME" : "{{inputs.path}}",
              is_regex: "true",
              path: n.args?.path || "{{inputs.path}}",
            };
            n.title ||= was;
          }
        opts.push({
          title: "Replace the missing tool",
          summary: `${missing.map((n) => n.tool).join(", ")} is not in this project: the built-in text search does the same job.`,
          why: "Fixes the flow's problem with a built-in tool; the other steps stay as they are.",
          flow: { name: base.name, inputs: base.inputs, nodes: fx, edges: clone(base.edges) },
        });
      }
      const nodes = clone(base.nodes),
        edges = clone(base.edges),
        first = nodes.find((n) => n.type === "tool") || nodes.find((n) => n.type !== "start");
      const v1n = clone(nodes),
        v1e = clone(edges);
      if (first) {
        v1n.push({
          id: "nothing",
          type: "decision",
          title: "Anything to report?",
          mode: "first",
          branches: [
            {
              id: "some",
              label: "Something found",
              when: { match: "all", rules: [{ field: "", op: "not_empty" }] },
            },
          ],
        });
        v1n.push(out("none", "Nothing to report", "txt"));
        for (const e of v1e) if (e.from === first.id) (e.from = "nothing"), (e.branch = "some");
        v1e.push({ from: first.id, to: "nothing" }, { from: "nothing", to: "none", branch: "else" });
      }
      opts.push({
        title: "Stop early when there is nothing to report",
        summary:
          "Adds a Decision after " +
          (first?.title || first?.id || "the first step") +
          " so the rest only runs when it found something.",
        why: "Deterministic: no extra AI calls, and runs that find nothing finish at once.",
        flow: { name: base.name, inputs: base.inputs, nodes: v1n, edges: v1e },
      });
      const v2n = clone(nodes),
        v2e = clone(edges),
        ai = v2n.filter((n) => n.type === "ai");
      for (const n of ai)
        n.outputSchema ||= {
          type: "object",
          properties: { summary: { type: "string" }, actions: { type: "array", items: { type: "string" } } },
        };
      opts.push({
        title: ai.length ? "Structured AI answers" : "Also save the data as JSON",
        summary: ai.length
          ? `Gives ${ai.map((n) => n.title || n.id).join(", ")} an expected reply, so later steps can rely on its fields.`
          : "Adds a JSON output next to the report.",
        why: "Keeps the flow, makes the AI part predictable.",
        flow: {
          name: base.name,
          inputs: base.inputs,
          nodes: ai.length ? v2n : [...v2n, out("json", "Data (json)", "json")],
          edges: ai.length ? v2e : [...v2e, ...(first ? [{ from: first.id, to: "json" }] : [])],
        },
      });
    } else {
      if (t) {
        const n = [
          { id: "start", type: "start" },
          {
            id: "run",
            type: "tool",
            tool: t.name,
            title: t.name,
            args: Object.fromEntries((t.params || []).map((p) => [p.name, ""])),
          },
        ];
        if (rows) {
          const f1 = Object.keys(rows.items?.properties || {}),
            sev = f1.find((k) => /sever|level|status|priority/.test(k)),
            grp = f1.find((k) => /file|path|module|component/.test(k)) || f1[0];
          n.push(
            {
              id: "important",
              type: "filter",
              title: "Important rows",
              mode: "keep",
              cond: {
                match: "all",
                rules: [
                  sev
                    ? {
                        field: sev,
                        op: "in",
                        value: (rows.items.properties[sev].enum || ["BLOCKER", "CRITICAL"])
                          .slice(0, 2)
                          .join(", "),
                      }
                    : { field: grp, op: "not_empty" },
                ],
              },
            },
            {
              id: "grouped",
              type: "aggregate",
              title: "Grouped",
              mode: "group",
              groupBy: [grp],
              orderBy: ["-count"],
              measures: [
                { fn: "count", as: "count" },
                { fn: "list", field: f1.find((k) => /message|title|name/.test(k)) || grp, as: "items" },
              ],
            },
            out("report", "Report", "json"),
          );
          const sample = (() => {
              try {
                return JSON.parse(t.sampleOutput);
              } catch {
                return undefined;
              }
            })(),
            firstRow =
              sample &&
              Object.values(sample)
                .find(Array.isArray)
                ?.find(
                  (r) =>
                    !sev || (rows.items.properties[sev].enum || ["BLOCKER"]).slice(0, 2).includes(r[sev]),
                );
          opts.push({
            title: "Tool, filter and group (no AI)",
            summary: `Runs ${t.name}, keeps the important rows and groups them by ${grp}.`,
            why: `Uses ${t.name}'s output fields directly, so every run gives the same, checkable result.`,
            flow: {
              name: "Report from " + t.name,
              nodes: n,
              edges: E("start", "run", "important", "grouped", "report"),
            },
            test: {
              mocks: sample ? { run: sample } : {},
              expect: [
                {
                  step: "report",
                  notEmpty: true,
                  ...(firstRow?.[grp] ? { contains: [String(firstRow[grp]).split("/").pop()] } : {}),
                },
              ],
            },
          });
        } else {
          n.push(out("report", "Result", "md"));
          opts.push({
            title: `Run ${t.name}`,
            summary: `Runs ${t.name} and shows what it prints.`,
            why: "The tool already does the job; nothing else is needed.",
            flow: { name: "Run " + t.name, nodes: n, edges: E("start", "run", "report") },
          });
        }
        opts.push({
          title: `${t.name} with an AI summary`,
          summary: `Runs ${t.name}, then the AI writes a short summary for the team.`,
          why: "The tool gathers the facts; AI only writes the prose.",
          test: {
            mocks: {
              ...(t.sampleOutput ? { run: t.sampleOutput } : {}),
              summary:
                "- 2 blocking issues: Order.java (null pointer), OrderController.java\n- Fix the null pointer first",
            },
            expect: [{ step: "md", contains: ["blocking"] }],
          },
          flow: {
            name: t.name + " summary",
            nodes: [
              { id: "start", type: "start" },
              { id: "run", type: "tool", tool: t.name, title: t.name, args: {} },
              {
                id: "summary",
                type: "ai",
                title: "Summarise",
                prompt: `Summarise the result of ${t.name} for the team in a few bullet points:

{{run.buffer_output}}`,
              },
              out("md", "Summary"),
            ],
            edges: E("start", "run", "summary", "md"),
          },
        });
      } else {
        opts.push({
          title: "Search the project, then list",
          summary: "Searches the files with the built-in text search and shows the matches.",
          why: "No project tool fits, but a built-in search does it without AI.",
          flow: {
            name: "Search",
            inputs: [{ name: "query", label: "What to look for", type: "text", required: true }],
            nodes: [
              { id: "start", type: "start" },
              {
                id: "find",
                type: "tool",
                tool: "builtin:text_search",
                title: "Search",
                args: { query: "{{inputs.query}}" },
              },
              out("md", "Matches"),
            ],
            edges: E("start", "find", "md"),
          },
        });
      }
      opts.push({
        title: "Ask the AI",
        summary: "One AI step does the whole job from your description.",
        why: "Quickest to set up, but each run costs tokens and can vary.",
        test: {
          inputs: { request: "for the orders team" },
          mocks: { do: "Here is what I found…" },
          expect: [{ step: "md", notEmpty: true }],
        },
        flow: {
          name: (r.prompt || "AI flow").slice(0, 40),
          inputs: [{ name: "request", label: "Details", type: "multiline" }],
          nodes: [
            { id: "start", type: "start" },
            {
              id: "do",
              type: "ai",
              title: "Do it",
              prompt: (r.prompt || "Do the task") + "\n\n{{inputs.request}}",
            },
            out("md", "Answer"),
          ],
          edges: E("start", "do", "md"),
        },
      });
    }
    const checked = opts.map((o) => {
      const f = {
        ...o.flow,
        inputs: o.flow.inputs || [],
        context: base?.context || { text: "", files: [] },
        skills: base?.skills || [],
      };
      for (const n of f.nodes) if (n.type === "start") n.title ||= "Inputs";
      const depth = { start: 0 };
      for (let k = 0; k < f.nodes.length; k++)
        for (const e of f.edges) depth[e.to] = Math.max(depth[e.to] ?? 0, (depth[e.from] ?? 0) + 1);
      const rowsAt = {};
      for (const n of f.nodes) {
        const d = depth[n.id] ?? 0,
          rr = (rowsAt[d] = (rowsAt[d] ?? -1) + 1);
        n.x = 40 + d * 260;
        n.y = 80 + rr * 140;
      }
      const issues = validateFlow(f),
        aiSteps = f.nodes.filter((n) => n.type === "ai" || (n.type === "transform" && n.op === "ai")).length;
      let changes;
      if (base) {
        const old = Object.fromEntries(base.nodes.map((n) => [n.id, n]));
        changes = [];
        for (const n of f.nodes) {
          if (!old[n.id]) changes.push(`Adds ${n.title || n.id} (${n.type})`);
          else {
            const a = { ...old[n.id], x: 0, y: 0 },
              b = { ...n, x: 0, y: 0 };
            if (JSON.stringify(a) !== JSON.stringify(b)) changes.push("Changes " + (n.title || n.id));
            delete old[n.id];
          }
        }
        for (const n of Object.values(old)) changes.push("Removes " + (n.title || n.id));
        if (!changes.length) changes = ["No changes to the steps"];
      }
      let errors = issues.filter((i) => i.level === "error").length,
        trial;
      if (!errors) {
        trial = dryRunFlow(f, o.test || {});
        if (!trial.ok) {
          errors++;
          issues.push({
            level: "error",
            message:
              "Trial run with sample data failed: " +
              trial.checks
                .filter((c) => !c.ok)
                .map((c) => c.label + (c.note ? ": " + c.note : ""))
                .join("; "),
          });
        }
      }
      let kept = 0,
        rewrite = false,
        fixes = 0;
      if (base) {
        const steps = base.nodes.filter((n) => n.type !== "start");
        kept = steps.filter((n) => f.nodes.some((x) => x.id === n.id)).length;
        rewrite = steps.length > 0 && kept * 2 < steps.length;
        if (rewrite)
          issues.push({
            level: "warning",
            message: `This replaces most of the current flow (it keeps ${kept} of its ${steps.length} steps).`,
          });
        fixes = Math.max(0, validateFlow(base).filter((i) => i.level === "error").length - errors);
      }
      return {
        ...o,
        flow: f,
        issues,
        errors,
        trial,
        test: o.test || {},
        aiSteps,
        deterministic: !aiSteps,
        tools: [...new Set(f.nodes.filter((n) => n.type === "tool").map((n) => n.tool))],
        changes,
        kept,
        rewrite,
        fixes,
      };
    });
    checked.sort(
      (a, b) =>
        !!a.errors - !!b.errors ||
        a.rewrite - b.rewrite ||
        b.fixes - a.fixes ||
        a.aiSteps - b.aiSteps ||
        b.tools.length - a.tools.length,
    );
    checked.forEach((o, i) => {
      o.recommended = i === 0 && !o.errors && !o.rewrite;
    });
    return {
      options: checked,
      usage: { input_tokens: 5400, output_tokens: 1300, premium_requests: 0, cost_usd: 0 },
    };
  };

  // --- the flow wizard (browser preview: scripted, with the same phases and log) ---
  const wizards = () => (db.wizard ||= {});
  const wizGet = (id) => {
    const s = wizards()[id];
    if (!s) throw new Error(`no wizard session "${id}"`);
    return s;
  };
  const wizSave = (s) => {
    s.updated = now();
    wizards()[s.id] = s;
    persist();
    return clone(s);
  };
  const wizLog = (s, phase, summary, prompt, answer, ms) =>
    s.log.push({
      at: now(),
      phase,
      summary,
      prompt: prompt || "",
      answer: answer || "",
      durationMs: ms || 0,
      usage: prompt
        ? {
            input_tokens: 3200,
            output_tokens: 700,
            premium_requests: agent === "copilot" ? 1 : 0,
            cost_usd: agent === "copilot" ? 0 : 0.021,
          }
        : {},
    });
  const wizUsage = (s) => {
    const u = { input_tokens: 0, output_tokens: 0, premium_requests: 0, cost_usd: 0 };
    for (const e of s.log) for (const k of Object.keys(u)) u[k] += e.usage?.[k] || 0;
    s.usage = u;
  };
  const wizProgress = (s, phase, msg) => emit({ type: "design.progress", summary: msg, wizard: s.id, phase });
  const wizEdit = (s, e = {}) => {
    if (e.request != null) s.request = String(e.request).trim();
    if (e.title) s.title = e.title;
    if (e.requirements) s.requirements = e.requirements;
    if (e.spec) s.spec = e.spec;
    if (e.plan != null) s.plan = e.plan;
    if (e.model != null) s.model = e.model;
    for (const q of s.questions)
      if (e.answers && q.id in e.answers) q.answer = String(e.answers[q.id] || "").trim();
  };
  const wizUnderstand = async (s) => {
    const first = !s.requirements.length;
    wizProgress(
      s,
      first ? "requirements" : "clarify",
      first ? "Deriving the requirements from your request" : "Understanding the answers",
    );
    await wait(1100);
    const q = s.request.toLowerCase(),
      answers = Object.fromEntries(s.questions.filter((x) => x.answer).map((x) => [x.id, x.answer]));
    const round = Math.max(1, ...s.questions.map((x) => (x.round || 0) + 1));
    if (first) {
      const parts = s.request
        .split(/[,.;]| and | then /i)
        .map((x) => x.trim())
        .filter((x) => x.length > 3);
      s.requirements = (parts.length ? parts : [s.request]).slice(0, 5).map((t, i) => ({
        id: "R" + (i + 1),
        text: t[0].toUpperCase() + t.slice(1),
        status: "clear",
      }));
      s.requirements.push({
        id: "R" + (s.requirements.length + 1),
        text: "Deliver the result",
        status: "not-clear",
        unclear: "where the result goes and in which format",
      });
      const last = s.requirements[s.requirements.length - 1].id;
      s.questions = [
        {
          id: "Q1",
          req: last,
          topic: "output",
          text: "Where should the result go?",
          kind: "choice",
          options: ["Show it in the app", "Save it as a file", "Copy it to the clipboard"],
          round,
        },
        {
          id: "Q2",
          req: last,
          topic: "output",
          text: "Which format do you want?",
          kind: "choice",
          options: ["Markdown", "HTML", "JSON", "CSV"],
          round,
        },
        {
          id: "Q3",
          topic: "secret",
          text: "Does any tool need a password, token or API key?",
          kind: "yesno",
          options: ["Yes", "No"],
          round,
        },
        {
          id: "Q4",
          topic: "constraint",
          text: /every|daily|morning|week/.test(q)
            ? "What time should it run?"
            : "Anything it must not do, or a limit on how much it reports?",
          kind: "text",
          round,
        },
      ];
      s.spec = {
        inputs: /ticket|jira/.test(q)
          ? [{ name: "ticket", type: "text", description: "The ticket key", required: true }]
          : [],
        outputs: [{ name: "report", type: "md", description: "The result" }],
        constraints: [],
        secrets: [],
      };
      s.title = s.request.split(/[,.]/)[0].slice(0, 60);
      wizLog(
        s,
        "requirements",
        "Deriving the requirements from your request",
        `(browser preview) Derive the requirements from: ${s.request}`,
        JSON.stringify({ requirements: s.requirements, questions: s.questions }, null, 2),
        1100,
      );
    } else {
      const fmt = { Markdown: "md", HTML: "html", JSON: "json", CSV: "csv" }[answers.Q2] || "md";
      s.requirements = s.requirements.map((r) =>
        r.status === "not-clear"
          ? {
              id: r.id,
              status: "clear",
              text: `Deliver the result as ${answers.Q2 || "Markdown"}: ${(answers.Q1 || "show it in the app").replace(/^./, (c) => c.toLowerCase())}`,
            }
          : r,
      );
      if (answers.Q4) s.spec.constraints = [answers.Q4];
      s.spec.outputs = [
        {
          name: "report",
          type: fmt,
          destination: /file/i.test(answers.Q1 || "") ? "save to out/report." + fmt : "show",
        },
      ];
      if (answers.Q3 === "Yes") {
        s.spec.inputs = [
          ...s.spec.inputs.filter((i) => i.name !== "api_token"),
          { name: "api_token", type: "secret", required: true, description: "Token for the tool" },
        ];
        s.spec.secrets = [
          {
            name: "api_token",
            usedBy: "sonar-scan",
            source: s.spec.secrets[0]?.source || "",
            why: "the tool needs it",
          },
        ];
      }
      wizLog(
        s,
        "clarify",
        `Understanding the answers (round ${round})`,
        `(browser preview) Update the requirements with the answers: ${JSON.stringify(answers)}`,
        JSON.stringify({ requirements: s.requirements }, null, 2),
        1100,
      );
    }
    s.phase = "clarify";
  };
  const wizPlan = async (s, fb) => {
    wizProgress(s, "plan", fb ? "Revising the plan" : "Writing the plan");
    await wait(1300);
    const tl = extensions()
      .filter((e) => e.approved)
      .slice(0, 2);
    s.planInfo = {
      tools: tl.map((t) => ({ name: t.name, why: t.desc })),
      steps: ["Run the tool", "Keep what matters", "Write the report"],
      risks: ["The tool finds nothing: the report says so"],
    };
    // reusable components; a missing tool planned as a general one (browser preview: scripted)
    const jira = /jira/i.test(s.request);
    s.planInfo.components = [
      jira
        ? {
            name: "Fetch issues",
            kind: "new tool",
            tool: "pull-jira-issues",
            inputs: ["project", "status", "component"],
            why: "One general fetch, driven by inputs: not this request's values.",
          }
        : {
            name: "Collect",
            kind: "tool",
            tool: tl[0]?.name || "",
            inputs: s.spec.inputs.map((x) => x.name),
            why: "The tool does the work; its arguments come from the flow's inputs.",
          },
      { name: "Shape the result", kind: "step", inputs: [], why: "Plain data steps: filter and group." },
      { name: "Deliver", kind: "step", inputs: ["format"], why: "Output in the format asked for." },
    ];
    s.planInfo.newTools = jira
      ? [
          {
            name: "pull-jira-issues",
            desc: "Lists Jira issues of a project, filtered by status and component",
            params: [
              { name: "project", type: "string", required: true, desc: "Project key", default: "ABC" },
              {
                name: "status",
                type: "string",
                desc: "Status to keep (empty: all)",
                default: "Done",
                enum: ["To Do", "In Progress", "Done"],
              },
              { name: "component", type: "string", desc: "Component to keep (empty: all)", default: "abc" },
              { name: "max", type: "integer", desc: "At most this many issues", default: "50" },
            ],
            output: "JSON array of {key, summary, status, component}",
          },
        ]
      : [];
    s.spec.secrets = s.spec.secrets.map((x) => ({ ...x, source: x.source || "keychain" }));
    const md = [
      "## Goal",
      s.request,
      "## Requirements",
      ...s.requirements.map((r) => `- **${r.id}** ${r.text}`),
      "## Tools in context",
      ...(tl.length ? tl.map((t) => `- \`${t.name}\`: ${t.desc}`) : ["- None: plain steps only"]),
      "## Inputs",
      ...(s.spec.inputs.length
        ? s.spec.inputs.map((i) => `- \`${i.name}\` (${i.type}${i.required ? ", required" : ""})`)
        : ["- None"]),
      "## Outputs",
      ...s.spec.outputs.map((o) => `- ${o.name}: ${o.type}${o.destination ? " → " + o.destination : ""}`),
      "## Secrets",
      ...(s.spec.secrets.length
        ? s.spec.secrets.map(
            (x) =>
              `- \`${x.name}\` for ${x.usedBy}: from the ${x.source === "env" ? "environment" : "Keychain"}; never sent to AI steps`,
          )
        : ["None"]),
      "## Steps",
      ...s.planInfo.steps.map((x, i) => `${i + 1}. ${x}`),
      "## Risks and checks",
      ...s.planInfo.risks.map((x) => `- ${x}`),
      ...(fb ? ["", `_Revised: ${fb}_`] : []),
    ].join("\n");
    s.plan = md;
    wizLog(
      s,
      "plan",
      fb ? "Revising the plan: " + fb : "Writing the plan",
      "(browser preview) Write the plan from the clarified requirements and the tools' contracts.",
      md,
      1300,
    );
    s.phase = "plan";
  };
  const wizAddDraft = (s, o, parent, feedback) => {
    const n = Math.max(0, ...s.drafts.map((d) => +d.id.slice(1) || 0)) + 1,
      p = s.drafts.find((d) => d.id === parent);
    const d = {
      id: "d" + n,
      title: p ? p.title : o.title,
      summary: o.summary,
      why: o.why,
      version: p ? p.version + 1 : 1,
      parent: parent || "",
      feedback: feedback || "",
      flow: clone(o.flow),
      issues: o.issues,
      errors: o.errors,
      aiSteps: o.aiSteps,
      tools: o.tools,
      test: o.test || {},
      trial: o.trial,
      runs: [],
      changes: p ? [`Changed as asked: ${feedback || "fixed and improved"}`] : [],
      recommended: o.recommended,
    };
    for (const i of d.flow.inputs || [])
      if (i.type === "secret") {
        const x = s.spec.secrets.find((y) => y.name.toLowerCase() === i.name.toLowerCase());
        if (x?.source) i.source = x.source;
      }
    s.drafts.push(d);
    return d;
  };
  const flowSummary = (f) => ({
    id: f.id,
    name: f.name,
    chat: f.nodes.some((n) => n.type === "chat") || undefined, // a Chatflow (flow/chatflow.go)
    description: f.description,
    steps: f.nodes.filter((n) => !["start", "output"].includes(n.type)).length,
    outputs: f.nodes.filter((n) => n.type === "output").length,
    updated: f.updated,
    parent: f.parent,
    revision: f.revision,
    group: f.group || "",
    tags: f.tags || [],
    // the steps' names and tools, for searching (flow/tags.go)
    keywords: [
      ...new Set(
        f.nodes
          .filter((n) => n.type !== "start")
          .flatMap((n) => [n.title, (n.tool || "").replace(/^builtin:/, "")])
          .filter(Boolean),
      ),
    ],
  });
  const slug = (n) =>
    (n || "flow")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "")
      .slice(0, 50) || "flow";
  const flowCmds = (f) =>
    f.nodes
      .filter((n) => n.type === "transform" && n.op === "command" && (n.expr || "").trim())
      .map((n) => ({
        step: n.id,
        title: n.title || n.id,
        command: n.expr,
        approved: ((db.cmdOK || {})[db.root] || []).includes(n.expr.trim()),
      }));
  const uniqueFlowId = (id) => {
    let c = id,
      k = 2;
    while (db.flows[c]) c = `${id}-${k++}`;
    return c;
  };
  const flowVars = (s) => [...String(s || "").matchAll(/\{\{\s*([^{}]+?)\s*\}\}/g)].map((m) => m[1]);
  const flowAnc = (f, id) => {
    const seen = new Set(),
      walk = (n) =>
        f.edges
          .filter((e) => e.to === n)
          .forEach((e) => {
            if (!seen.has(e.from)) {
              seen.add(e.from);
              walk(e.from);
            }
          });
    walk(id);
    return seen;
  };
  const validateFlow = (f) => {
    const out = [],
      add = (node, level, message) => out.push({ node, level, message });
    const tools = [...extensions(), ...flowBuiltins()],
      inputs = new Set(f.inputs.map((i) => i.name)),
      ids = new Set(f.nodes.map((n) => n.id));
    if (!f.name?.trim()) add("", "error", "Give the flow a name.");
    if (!f.nodes.some((n) => n.type === "output") && !f.nodes.some((n) => n.type === "chat"))
      add("", "warning", "Add an output so the flow produces something.");
    for (const i of f.inputs)
      if (i.type === "secret" && i.default)
        add(
          "start",
          "error",
          `Input "${i.name}" is a secret: remove its default value, which would be saved in the flow file.`,
        );
    for (const i of f.inputs)
      if (i.type === "date" || i.type === "datetime")
        try {
          resolveDate(i.type, i.default);
        } catch (e) {
          add("start", "error", `Input "${i.name}": the default value ${e.message}.`);
        }
    const { names: stepAlias } = stepNames(f),
      byID = (h) => {
        const id = stepAlias[h],
          s = id && f.nodes.find((x) => x.id === id);
        return s ? ` Steps are referred to by their id: use "${id}" (the id of ${s.title || id}).` : "";
      };
    const check = (n, what, tpl) => {
      const anc = flowAnc(f, n.id);
      for (const v of flowVars(tpl)) {
        const [h, r = ""] = [v.split(".")[0], v.split(".").slice(1).join(".")];
        const name = r.split(".")[0];
        if (h === "inputs" && !inputs.has(name))
          add(n.id, "error", `${what} uses {{${v}}}, but there is no input called "${name}".`);
        if (h === "steps" && !ids.has(name))
          add(n.id, "error", `${what} uses {{${v}}}, but there is no step "${name}".`);
        else if (h === "steps" && !anc.has(name))
          add(
            n.id,
            "error",
            `${what} uses {{${v}}}, but "${name}" does not run before this step. Connect it first.`,
          );
        else if (
          ![
            "inputs",
            "steps",
            "context",
            "skills",
            "input",
            "input_file",
            "output",
            "flow",
            "date",
            "now",
            "item",
            "item_index",
            "item_count",
          ].includes(h) &&
          isLoopField(r)
        ) {
          const ln = f.nodes.find((x) => x.id === h);
          if (!ln)
            add(n.id, "error", `${what} uses {{${v}}}, but there is no step with the id "${h}".${byID(h)}`);
          else if (ln.type !== "loop")
            add(n.id, "error", `${what} uses {{${v}}}, but ${ln.title || ln.id} is not a Loop step.`);
          else if (!(loopStacks(f).stack[n.id] || []).includes(h))
            add(
              n.id,
              "error",
              `${what} uses {{${v}}}, but it does not run inside the loop ${ln.title || ln.id} (only the steps between it and its Gather do).`,
            );
        } else if (
          ![
            "inputs",
            "steps",
            "context",
            "skills",
            "input",
            "input_file",
            "output",
            "flow",
            "date",
            "now",
          ].includes(h) &&
          isStepField(r)
        ) {
          const sid = h;
          if (!ids.has(h))
            add(n.id, "error", `${what} uses {{${v}}}, but there is no step with the id "${h}".${byID(h)}`);
          else if (sid === n.id)
            add(n.id, "error", `${what} uses {{${v}}}: a step cannot read its own output.`);
          else if (!anc.has(sid))
            add(
              n.id,
              "error",
              `${what} uses {{${v}}}, but "${h}" does not run before this step. Connect it first.`,
            );
        }
      }
    };
    for (const n of f.nodes) {
      const label = n.title || n.id;
      if (
        n.type !== "start" &&
        !f.edges.some((e) => e.to === n.id) &&
        !(n.type === "loop" && (n.source || "").trim())
      )
        add(n.id, "warning", `${label} is not connected to anything before it.`);
      if (n.type === "loop" && !loopStacks(f).gather[n.id])
        add(
          n.id,
          "error",
          `${label} needs a Gather step after the steps it repeats, to collect their results.`,
        );
      if (n.type === "gather" && !Object.values(loopStacks(f).gather).includes(n.id))
        add(n.id, "error", `${label} has no Loop before it: connect it after the steps of a Loop.`);
      if (n.type === "tool") {
        const t = tools.find((x) => x.name === n.tool);
        if (!n.tool) add(n.id, "error", `Choose a tool for ${label}.`);
        else if (!t) add(n.id, "error", `The tool "${n.tool}" is not available in this project.`);
        else if (!(n.instruction || "").trim())
          (t.params || []).forEach((p) => {
            if (p.required && !(n.args?.[p.name] || "").trim())
              add(
                n.id,
                "error",
                `${label}: the required parameter "${p.name}" is empty (fill it in, or describe the step and let AI build it).`,
              );
          });
        for (const k in n.args || {}) check(n, `${label} › ${k}`, n.args[k]);
        const feeders = f.edges
          .filter((e) => e.to === n.id)
          .map((e) => f.nodes.find((x) => x.id === e.from))
          .filter((x) => x && x.type !== "start");
        const uses = Object.values(n.args || {}).some(
          (v) =>
            /\{\{\s*input(_file)?\b/.test(v) ||
            (feeders.some((x) => x.type === "loop") && /\{\{\s*item\b/.test(v)) ||
            feeders.some(
              (x) =>
                new RegExp("\\{\\{\\s*steps\\." + x.id + "(?=[.}\\s])").test(v) ||
                [...String(v).matchAll(/\{\{\s*([^.{}\s]+)\.(output_file|buffer_output)/g)].some(
                  (m) => m[1] === x.id || false,
                ),
            ),
        );
        if (
          feeders.length &&
          !(n.instruction || "").trim() &&
          !uses &&
          !feeders.some((x) => x.type === "chat")
        )
          add(
            n.id,
            "warning",
            `None of ${label}'s fields use the result of ${feeders.map((x) => x.title || x.id).join(" and ")}. It is still piped in, which only helps tools that read piped data. To use it in a field, click “← ${feeders[0].title || feeders[0].id}” next to that field, or describe the step and let AI fill the fields.`,
          );
      }
      if (n.type === "ai") {
        if (!(n.prompt || "").trim()) add(n.id, "error", `${label} needs a prompt.`);
        check(n, label, n.prompt);
      }
      if (n.type === "improve") {
        if (!(n.goal || "").trim())
          add(n.id, "error", `${label}: say when the result is good enough (Done when).`);
        if (n.pair === "after" && !(n.prompt || "").trim())
          add(n.id, "error", `${label}: say what the AI should produce (the tool after it checks it).`);
        const why = improvePartner(f, n).error;
        if (why) add(n.id, "error", `${label}: ${why}.`);
        check(n, label, n.prompt);
        check(n, label + " › done when", n.goal);
      }
      if (n.type === "merge" && f.edges.filter((e) => e.to === n.id).length < 2)
        add(n.id, "warning", `${label} merges fewer than two steps.`);
      if (n.type === "transform") {
        if (!FLOW_OPS[n.op]) add(n.id, "error", `${label}: choose a transformation.`);
        else if (FLOW_OPS[n.op].expr && !FLOW_OPS[n.op].exprOptional && !(n.expr || "").trim())
          add(n.id, "error", `${label}: fill in the expression.`);
        if (n.op === "json-template") {
          if (!(n.template || "").trim()) add(n.id, "error", `${label}: write the template`);
          else
            try {
              parseTpl(n.template);
            } catch (e) {
              add(n.id, "error", `${label}: ${e.message}`);
            }
        }
        check(n, label, (n.source || "") + (n.template || ""));
      }
      if (n.type === "decision") {
        if (!(n.branches || []).length)
          add(n.id, "error", `${label}: add a path (a condition and where it leads).`);
        const bids = new Set(["else"]);
        for (const b of n.branches || []) {
          const name = b.label || b.id;
          if (!b.id || b.id === "else")
            add(n.id, "error", `${label}: the path "${name}" needs an id other than "else".`);
          else if (bids.has(b.id)) add(n.id, "error", `${label}: two paths have the id "${b.id}".`);
          bids.add(b.id);
          if (n.decide === "ai") {
            if (!(b.label || "").trim())
              add(n.id, "error", `${label}: give the path ${b.id} a name the AI can choose.`);
            continue;
          }
          const e = condCheck(b.when);
          if (e) add(n.id, "error", `${label} › ${name}: ${e}`);
          condTemplates(b.when).forEach((t) => check(n, label + " › " + name, t));
        }
        if (n.decide === "ai" && !(n.prompt || "").trim())
          add(
            n.id,
            "error",
            `${label}: write the question the AI decides (e.g. Can this release go out today?).`,
          );
        const used = new Set();
        for (const e of f.edges.filter((x) => x.from === n.id)) {
          const to = f.nodes.find((x) => x.id === e.to)?.title || e.to;
          if (!e.branch)
            add(
              n.id,
              "warning",
              `${label}: the connection to ${to} is not on a path, so it always runs. Click it to choose its path.`,
            );
          else if (!bids.has(e.branch))
            add(
              n.id,
              "error",
              `${label}: the connection to ${to} is on a path that no longer exists (${e.branch}). Click it to choose a path.`,
            );
          used.add(e.branch);
        }
        for (const b of n.branches || [])
          if (b.id && !used.has(b.id))
            add(
              n.id,
              "warning",
              `${label}: nothing is connected to the path "${b.label || b.id}", so nothing runs when it is taken.`,
            );
      }
      if (n.type === "filter") {
        const e = condCheck(n.cond);
        if (e) add(n.id, "error", `${label}: ${e}`);
        condTemplates(n.cond).forEach((t) => check(n, label, t));
      }
      if (n.type === "aggregate") {
        const e = aggregateCheck(n);
        if (e) add(n.id, "error", `${label}: ${e}`);
      }
      if (n.type === "output") {
        check(n, label, n.template);
        for (const a of n.actions || []) {
          if (a.type === "save" && (!a.path || a.path.startsWith("/") || a.path.includes("..")))
            add(n.id, "error", `${label}: save inside the project (a relative path without ..).`);
          check(n, label, a.path);
        }
      }
    }
    try {
      out.push(...checkPaths(f, shapesOf(f), loopStacks(f).stack));
    } catch {
      /* a flow with a cycle */
    }
    return out;
  };
  // what every step gets and gives (flow.Shapes): declared tool shapes, derived steps, samples
  const shapesOf = (f, samples) => {
    let order;
    try {
      order = flowOrder(f);
    } catch {
      return {};
    }
    const all = [...extensions(), ...adm.managed, ...flowBuiltins()],
      tools = Object.fromEntries(all.filter((e) => e.output).map((e) => [e.name, e.output])),
      toolsBy = Object.fromEntries(all.filter((e) => e.outputBy).map((e) => [e.name, e.outputBy]));
    return flowShapes(f, order, { tools, toolsBy, samples: samples || {} });
  };
  const renderRaw = (tpl, d) =>
    String(tpl || "").replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (_, v) => {
      const [h, ...r] = v.split(".");
      if (h === "inputs") return d.inputs?.[r[0]] ?? "";
      if (h === "steps") {
        const s = d.steps?.[r[0]] ?? "";
        if (r[1] === "json") {
          try {
            return jpath(JSON.parse(s), r.slice(2).join("."));
          } catch {
            return "";
          }
        }
        return s;
      }
      if (h === "input") return d.input ?? "";
      if (h === "item") {
        if (r[0] === "json") {
          try {
            return jpath(JSON.parse(d.item), r.slice(1).join("."));
          } catch {
            return "";
          }
        }
        return d.item ?? "";
      }
      if (h === "item_index") return d.itemCount ? String(d.itemIndex) : "";
      if (h === "item_count") return d.itemCount ? String(d.itemCount) : "";
      if (isLoopField(r.join("."))) {
        const l = d.loops?.[h];
        if (!l) return "";
        if (r[0] === "item_index") return String(l.index);
        if (r[0] === "item_count") return String(l.count);
        if (r[1] === "json") {
          try {
            return jtext(jpath(JSON.parse(l.item), r.slice(2).join(".")));
          } catch {
            return "";
          }
        }
        return l.item;
      }
      if (h === "input_file") return d.inputFile || "/tmp/specwright/flow-input/step.txt";
      if (isStepField(r.join("."))) {
        const id = h;
        if (id && id in (d.steps || {})) {
          if (r[0] === "output_file") return d.files?.[id] || "";
          if (r[1] === "json") {
            try {
              return jtext(jpath(JSON.parse(d.steps[id]), r.slice(2).join(".")));
            } catch {
              return "";
            }
          }
          return d.steps[id];
        }
        return "";
      }
      return d[h] ?? "";
    });
  // render (flow.Render): on a Markdown table row a value stays in its cell
  // (line breaks as <br>, | escaped), so multi-line results keep the table whole
  const tableCell = (v) =>
    String(v)
      .replace(/\r\n/g, "\n")
      .trim()
      .replace(/\n/g, "<br>")
      .replace(/(^|[^\\])\|/g, "$1\\|")
      .replace(/(^|[^\\])\|/g, "$1\\|");
  const render = (tpl, d) => {
    tpl = String(tpl || "");
    if (!tpl.includes("|") || !tpl.includes("{{")) return renderRaw(tpl, d);
    return tpl
      .split("\n")
      .map((l) =>
        /^\s*\|.*\|\s*$/.test(l)
          ? l.replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (m) => tableCell(renderRaw(m, d)))
          : renderRaw(l, d),
      )
      .join("\n");
  };
  const jtext = (v) =>
    typeof v === "string"
      ? v
      : v == null
        ? ""
        : typeof v === "object"
          ? JSON.stringify(v, null, 2)
          : String(v);
  // JSON → JSON (template); mirrors internal/flow/jsontemplate.go
  const EACH = /^\{\{\s*#each\s+([^{}]+?)\s*\}\}$/,
    WHOLE = /^\{\{\s*([^{}]+?)\s*\}\}$/;
  const quoteBare = (tpl) => {
    let out = "",
      inStr = false;
    for (let i = 0; i < tpl.length; ) {
      const c = tpl[i];
      if (inStr && c === "\\") {
        out += tpl.slice(i, i + 2);
        i += 2;
        continue;
      }
      if (c === '"') inStr = !inStr;
      else if (!inStr && tpl.startsWith("{{", i)) {
        const m = tpl.slice(i).match(/^\{\{\s*[^{}]+?\s*\}\}/);
        if (m) {
          out += JSON.stringify(m[0]);
          i += m[0].length;
          continue;
        }
      }
      out += c;
      i++;
    }
    return out;
  };
  const parseTpl = (tpl) => {
    let t;
    try {
      t = JSON.parse(quoteBare(tpl || ""));
    } catch (e) {
      throw new Error("the template is not valid JSON: " + e.message);
    }
    const chk = (v) => {
      if (Array.isArray(v)) v.forEach(chk);
      else if (v && typeof v === "object") {
        const ks = Object.keys(v);
        for (const k of ks) {
          if (EACH.test(k) && ks.length > 1)
            throw new Error(
              `"${k}" must be the only key of its object: put the other fields inside its template`,
            );
          if (k.includes("#each") && !EACH.test(k))
            throw new Error(`"${k}": write an each block as "{{#each this.<list>}}"`);
          chk(v[k]);
        }
      }
    };
    chk(t);
    return t;
  };
  const eachOf = (t) => {
    if (!t || typeof t !== "object" || Array.isArray(t)) return null;
    const ks = Object.keys(t);
    const m = ks.length === 1 && ks[0].match(EACH);
    return m ? [m[1], t[ks[0]]] : null;
  };
  const jsonTemplate = (n, input, d) => {
    let src;
    try {
      src = JSON.parse(input);
    } catch (e) {
      throw new Error("the input is not JSON: " + e.message);
    }
    const tpl = parseTpl(n.template);
    const value = (v, sc) => {
      v = v.trim();
      let up = false;
      for (;;) {
        if (v === "parent") return sc.parent ? sc.parent.this : null;
        if (!v.startsWith("parent.")) break;
        if (!sc.parent) return null;
        sc = sc.parent;
        v = v.slice(7);
        up = true;
      }
      if (up && !["this", "root", "this_index"].includes(v.split(".")[0])) v = "this." + v;
      const [h, ...r] = v.split(".");
      if (h === "this" || h === "root") {
        try {
          return jpathRaw(h === "root" ? sc.root : sc.this, r.join("."));
        } catch {
          return null;
        }
      }
      if (h === "this_index") return sc.index;
      const s = render("{{" + v + "}}", { ...d, input });
      try {
        return s.trim() ? JSON.parse(s) : s;
      } catch {
        return s;
      }
    };
    const text = (s, sc) =>
      String(s).replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (_, v) => {
        const x = value(v, sc);
        return x == null ? "" : typeof x === "string" ? x : JSON.stringify(x);
      });
    const each = (path, body, sc) => {
      const got = value(path, sc);
      if (got == null) return [];
      if (!Array.isArray(got)) throw new Error(`{{#each ${path}}}: that is not a list`);
      return got.map((el, i) => ev(body, { this: el, index: i + 1, parent: sc, root: sc.root }));
    };
    const ev = (t, sc) => {
      if (typeof t === "string") {
        const m = t.match(WHOLE);
        return m ? (value(m[1], sc) ?? null) : text(t, sc);
      }
      if (Array.isArray(t))
        return t.flatMap((e) => {
          const b = eachOf(e);
          return b ? each(b[0], b[1], sc) : [ev(e, sc)];
        });
      if (t && typeof t === "object") {
        const b = eachOf(t);
        if (b) return each(b[0], b[1], sc);
        const o = {};
        for (const k of Object.keys(t)) o[text(k, sc)] = ev(t[k], sc);
        return o;
      }
      return t;
    };
    const top = { this: src, index: 1, parent: null, root: src };
    if (!(n.expr || "").trim()) return JSON.stringify(ev(tpl, top), null, 2);
    let list;
    try {
      list = jpathRaw(src, n.expr.trim());
    } catch (e) {
      throw new Error(`nothing at ${n.expr}: ${e.message}`);
    }
    if (!Array.isArray(list)) throw new Error(`${n.expr} is not a list`);
    return JSON.stringify(
      list.map((el, i) => ev(tpl, { this: el, index: i + 1, parent: top, root: src })),
      null,
      2,
    );
  };
  const jpath = (v, path) => jtext(jpathRaw(v, path));
  const jpathRaw = (v, path) => {
    let cur = [v],
      wild = false;
    for (const m of String(path)
      .replace(/^\$\.?/, "")
      .matchAll(/\[(\d+|\*)\]|([^.[\]]+)/g)) {
      const nx = [];
      for (const c of cur) {
        if (m[1] === "*") {
          wild = true;
          nx.push(...(Array.isArray(c) ? c : Object.values(c || {})));
        } else if (m[1] != null) {
          if (Array.isArray(c) && +m[1] < c.length) nx.push(c[+m[1]]);
        } else if (Array.isArray(c)) {
          wild = true;
          c.forEach((e) => e && m[2] in e && nx.push(e[m[2]]));
        } else if (c && typeof c === "object" && m[2] in c) nx.push(c[m[2]]);
      }
      cur = nx;
      if (!cur.length) throw new Error(`nothing at "${m[0]}"`);
    }
    return wild ? cur : cur[0];
  };
  // JSON array → table (as internal/flow/tables.go): columns in the JSON's
  // order, or the ones named ("user.email as Email").
  const jsonTable = (input, expr = "") => {
    let v = JSON.parse(input);
    if (v && !Array.isArray(v) && typeof v === "object") {
      const lists = Object.keys(v).filter(
        (k) => Array.isArray(v[k]) && v[k][0] && typeof v[k][0] === "object",
      );
      v = lists.length === 1 ? v[lists[0]] : [v];
    }
    if (!Array.isArray(v)) throw new Error("a table needs a JSON array (or an object holding one)");
    const isObj = (x) => x && typeof x === "object" && !Array.isArray(x);
    let cols = (expr || "")
      .split(",")
      .map((x) => x.trim())
      .filter(Boolean)
      .map((x) => {
        const m = x.match(/^(.+?)\s+as\s+(.+)$/i);
        return m ? { path: m[1].trim(), head: m[2].trim() } : { path: x, head: x };
      });
    if (!cols.length) {
      const seen = new Set();
      for (const r of v) if (isObj(r)) for (const k of Object.keys(r)) seen.add(k);
      cols = [...seen].map((k) => ({ path: k, head: k }));
      if (v.some((r) => !isObj(r))) cols.push({ path: "", head: "value" });
    }
    if (!cols.length) throw new Error("the array is empty: there is no table to make");
    const at = (o, p) =>
      p
        .replace(/\[(\d+)\]/g, ".$1")
        .split(".")
        .filter(Boolean)
        .reduce((a, k) => (a == null ? undefined : a[k]), o);
    const cell = (x) =>
      x == null ? "" : typeof x === "string" ? x : typeof x === "object" ? JSON.stringify(x) : String(x);
    return {
      head: cols.map((c) => c.head),
      rows: v.map((r) =>
        cols.map((c) => (c.path === "" ? (isObj(r) ? "" : cell(r)) : isObj(r) ? cell(at(r, c.path)) : "")),
      ),
    };
  };
  const toCsv = (v) => {
    const rows = (Array.isArray(v) ? v : [v]).map((r) => (r && typeof r === "object" ? r : { value: r }));
    const head = [...new Set(rows.flatMap((r) => Object.keys(r)))];
    const q = (x) => {
      const s = jtext(x).replace(/\n/g, " ");
      return /[",]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
    };
    return (
      [head.join(","), ...rows.map((r) => head.map((k) => (k in r ? q(r[k]) : "")).join(","))].join("\n") +
      "\n"
    );
  };
  const fromCsv = (t) => {
    const [h, ...rows] = t
      .trim()
      .split("\n")
      .map((l) => l.split(","));
    return JSON.stringify(
      rows.map((r) => Object.fromEntries(h.map((k, i) => [k, r[i] ?? ""]))),
      null,
      2,
    );
  };
  const mdHtml = (md) =>
    md
      .split(/\n{2,}/)
      .map((b) =>
        /^#{1,6}\s/.test(b)
          ? `<h${b.match(/^#+/)[0].length}>${b.replace(/^#+\s*/, "")}</h${b.match(/^#+/)[0].length}>`
          : /^[-*]\s/.test(b)
            ? `<ul>${b
                .split("\n")
                .map((l) => `<li>${l.replace(/^[-*]\s+/, "")}</li>`)
                .join("")}</ul>`
            : `<p>${b.replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>").replace(/`(.+?)`/g, "<code>$1</code>")}</p>`,
      )
      .join("\n");
  const convert = (c, fmt) => {
    const t = String(c).trim();
    let js = null;
    try {
      if (/^[[{]/.test(t)) js = JSON.parse(t);
    } catch {
      /* not json */
    }
    if (fmt === "json") return js ? JSON.stringify(js, null, 2) : JSON.stringify({ content: c }, null, 2);
    if (fmt === "csv") return js ? toCsv(js) : "line\n" + t.split("\n").join("\n") + "\n";
    // a list of records (or an object holding one) is a table, as in the app
    const isObj = (x) => x && typeof x === "object" && !Array.isArray(x);
    const lists = isObj(js) ? Object.keys(js).filter((k) => Array.isArray(js[k]) && isObj(js[k][0])) : [];
    const list = Array.isArray(js) ? js : lists.length === 1 ? js[lists[0]] : null;
    const isList = !!list && list.length > 0 && list.every(isObj);
    if (fmt === "html")
      return `<!doctype html><html><head><style>table{border-collapse:collapse}td,th{border:1px solid #d0d7de;padding:4px 8px;vertical-align:top}th{background:#f6f8fa;text-align:left}</style></head><body style="font:15px/1.5 sans-serif;margin:1.5rem">${js ? (isList ? transform({ op: "json-html-table", expr: "" }, t) : `<pre>${t.replace(/</g, "&lt;")}</pre>`) : /^\s*</.test(t) ? t : mdHtml(t)}</body></html>`;
    if (fmt === "md" && js)
      return isList ? transform({ op: "json-md-table", expr: "" }, t) : "```json\n" + t + "\n```\n";
    return c;
  };
  const transform = (n, input, d) => {
    const re = () => new RegExp(n.expr, "g");
    switch (n.op) {
      case "template":
        return render(n.template, { ...d, input });
      case "trim":
        return input.trim();
      case "uppercase":
        return input.toUpperCase();
      case "lowercase":
        return input.toLowerCase();
      case "truncate":
        return input.slice(0, +n.expr || 0);
      case "filter-lines":
        return input
          .split("\n")
          .filter((l) => new RegExp(n.expr).test(l))
          .join("\n");
      case "regex-extract":
        return [...input.matchAll(re())].map((m) => m[1] ?? m[0]).join("\n");
      case "regex-replace":
        return input.replace(re(), n.replace || "");
      case "split-lines":
        return JSON.stringify(
          input.split("\n").filter((l) => l.trim()),
          null,
          2,
        );
      case "jsonata":
        throw new Error("JSONata runs in the desktop app (the browser preview has no JSONata engine)");
      case "json-path":
        return jpath(JSON.parse(input), n.expr);
      case "json-pick": {
        const keys = n.expr.split(",").map((k) => k.trim());
        const pick = (o) => Object.fromEntries(keys.filter((k) => k in o).map((k) => [k, o[k]]));
        const v = JSON.parse(input);
        return JSON.stringify(Array.isArray(v) ? v.map(pick) : pick(v), null, 2);
      }
      case "json-template":
        return jsonTemplate(n, input, d);
      case "json-stringify":
      case "json-parse": {
        const field = (n.expr || "").trim(),
          parseStr = (s) => {
            let v = s;
            for (let k = 0; k < 3 && typeof v === "string"; k++) {
              try {
                v = JSON.parse(v.trim());
              } catch {
                return v;
              }
            }
            return v;
          };
        if (!field) {
          if (n.op === "json-stringify") {
            try {
              return JSON.stringify(JSON.stringify(JSON.parse(input)));
            } catch {
              return JSON.stringify(input);
            }
          }
          let v;
          try {
            v = JSON.parse(input.trim());
          } catch (e) {
            throw new Error("the input is not a JSON string or JSON: " + e.message);
          }
          v = parseStr(v);
          return typeof v === "string" ? v : JSON.stringify(v, null, 2);
        }
        let v;
        try {
          v = JSON.parse(input);
        } catch (e) {
          throw new Error("the input is not JSON: " + e.message);
        }
        const fn =
          n.op === "json-stringify"
            ? (x) => (typeof x === "string" ? x : JSON.stringify(x))
            : (x) => (typeof x === "string" ? parseStr(x) : x);
        const toks = [...field.replace(/^\$\.?/, "").matchAll(/\[(\d+|\*)\]|([^.[\]]+)/g)];
        const walk = (cur, i) => {
          if (i === toks.length) return fn(cur);
          const m = toks[i];
          if (Array.isArray(cur)) {
            if (m[1] != null && m[1] !== "*") {
              cur[+m[1]] = walk(cur[+m[1]], i + 1);
              return cur;
            }
            const nx = m[1] === "*" ? i + 1 : i;
            return cur.map((x) => walk(x, nx));
          }
          if (cur && typeof cur === "object") {
            const k = m[2];
            if (!(k in cur))
              throw new Error(
                `${field}: there is no field "${k}" (its fields: ${Object.keys(cur).join(", ")})`,
              );
            cur[k] = walk(cur[k], i + 1);
            return cur;
          }
          throw new Error(`${field}: nothing at "${m[0]}"`);
        };
        return JSON.stringify(walk(v, 0), null, 2);
      }
      case "json-md-table":
      case "json-html-table": {
        const { head, rows } = jsonTable(input, n.expr);
        if (n.op === "json-md-table") {
          const c = (x) => String(x).trim().replace(/\n/g, "<br>").replace(/\|/g, "\\|");
          return (
            [
              "| " + head.map(c).join(" | ") + " |",
              "|" + " --- |".repeat(head.length),
              ...rows.map((r) => "| " + r.map(c).join(" | ") + " |"),
            ].join("\n") + "\n"
          );
        }
        const e = (x) =>
          String(x).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&#34;");
        return (
          "<table>\n<thead><tr>" +
          head.map((h) => "<th>" + e(h) + "</th>").join("") +
          "</tr></thead>\n<tbody>\n" +
          rows
            .map(
              (r) =>
                "<tr>" + r.map((x) => "<td>" + e(x).replace(/\n/g, "<br>") + "</td>").join("") + "</tr>\n",
            )
            .join("") +
          "</tbody>\n</table>\n"
        );
      }
      case "json-pretty":
        return JSON.stringify(JSON.parse(input), null, 2);
      case "json-minify":
        return JSON.stringify(JSON.parse(input));
      case "csv-to-json":
        return fromCsv(input);
      case "json-to-csv":
        return toCsv(JSON.parse(input));
      case "md-to-html":
        return mdHtml(input);
      case "html-to-text":
        return input.replace(/<[^>]+>/g, "");
      case "ai":
        throw new Error("AI transformations run with the agent when the flow runs");
    }
    throw new Error(`unknown transformation "${n.op}"`);
  };

  const pendingQs = {}; // ask_user questions waiting (browser preview)

  // --- flow runs (browser preview: simulated executor with the same events and decisions) ---
  const kcStore = {};
  const kcOther = {}; // other services' items, by "kind service/account"
  const kcNorm = (ref = {}, account = "") => ({
    service: (ref?.service || "").trim() || "FlowWright",
    account: (ref?.account || "").trim() || account,
    kind: ref?.kind === "internet" ? "internet" : "",
  });
  const kcWhere = (r) =>
    (r.kind === "internet" ? "Keychain internet password · " : "Keychain · ") + r.service + " / " + r.account;
  const kcGetRef = (r) =>
    r.service === "FlowWright" && !r.kind
      ? kcStore[r.account]
      : kcOther[`${r.kind} ${r.service}/${r.account}`];
  const kcSetRef = (r, v) => {
    if (r.service === "FlowWright" && !r.kind) kcStore[r.account] = v;
    else kcOther[`${r.kind} ${r.service}/${r.account}`] = v;
  };
  const flowLive = new Map();
  // loops (mirrors internal/flow/loop.go)
  const splitItems = (src, n) => {
    src = String(src || "").trim();
    let mode = n.split || "auto",
      raw = [];
    // the list inside a JSON object (flow.SplitItems): the loop's field, else the only field, else the only list
    const field = (n.field || "").trim();
    if (mode !== "regex" && (field || src.startsWith("{"))) {
      let v,
        ok = true;
      try {
        v = JSON.parse(src);
      } catch {
        ok = false;
        if (field)
          throw new Error(`the list should be taken from the field "${field}", but the input is not JSON`);
      }
      if (ok) {
        let picked,
          has = false;
        if (field) {
          const got = field
            .split(".")
            .reduce((o, k) => (o && typeof o === "object" && k in o ? o[k] : undefined), v);
          if (got === undefined)
            throw new Error(
              `the input has no field "${field}"` +
                (v && typeof v === "object" && !Array.isArray(v)
                  ? ` (its fields: ${Object.keys(v).join(", ")})`
                  : ""),
            );
          picked = got;
          has = true;
        } else if (v && typeof v === "object" && !Array.isArray(v)) {
          const ks = Object.keys(v),
            arrs = ks.filter((k) => Array.isArray(v[k]));
          if (ks.length === 1) {
            picked = v[ks[0]];
            has = true;
          } else if (arrs.length === 1) {
            picked = v[arrs[0]];
            has = true;
          } else
            throw new Error(
              `the input is a JSON object with the fields ${ks.join(", ")}: choose the field that holds the list in “List from”`,
            );
        }
        if (has) {
          if (Array.isArray(picked)) {
            src = JSON.stringify(picked);
            if (mode === "auto" || mode === "lines") mode = "json";
          } else {
            src = typeof picked === "string" ? picked.trim() : picked == null ? "" : JSON.stringify(picked);
            if (mode === "json" && !src.startsWith("["))
              throw new Error("the list is text, not a JSON array: split it “One item per line” (or Detect)");
          }
        }
      }
    }
    if (mode === "auto") {
      mode = "lines";
      if (src.startsWith("[")) {
        try {
          JSON.parse(src);
          mode = "json";
        } catch {
          /* lines */
        }
      }
    }
    if (mode === "json") raw = JSON.parse(src).map((v) => (typeof v === "string" ? v : JSON.stringify(v)));
    else if (mode === "csv") {
      const [h, ...rows] = src.split("\n").filter((l) => l.trim());
      const ks = h.split(",");
      raw = rows.map((r) => JSON.stringify(Object.fromEntries(r.split(",").map((v, i) => [ks[i], v]))));
    } else if (mode === "regex") {
      const re = new RegExp(n.expr, "g");
      raw = [...src.matchAll(re)].map((m) => m[1] ?? m[0]);
    } else
      raw = src
        .split("\n")
        .map((l) => l.trim())
        .filter(Boolean);
    const keep = n.filter ? new RegExp(n.filter) : null,
      seen = new Set(),
      out = [];
    for (const r of raw) {
      if (keep && !keep.test(r)) continue;
      if (n.unique && seen.has(r)) continue;
      seen.add(r);
      out.push(r);
      if (out.length >= (n.max || 1000)) break;
    }
    return out;
  };
  const itemTitle = (it) => {
    let s = String(it).trim();
    if (s.startsWith("{")) {
      try {
        const o = JSON.parse(s);
        for (const k of ["name", "id", "title", "symbol", "key", "path", "file"])
          if (k in o) {
            s = String(o[k]);
            break;
          }
      } catch {
        /* text */
      }
    }
    return s.length > 120 ? s.slice(0, 120) + "…" : s;
  };
  const asVal = (s) => {
    try {
      return JSON.parse(s);
    } catch {
      return s;
    }
  };
  // joinText (flow.JoinText): a blank line between parts, but one line break
  // between table rows or list items, so Markdown tables and lists stay whole
  const joinText = (parts, sep) => {
    if (sep.replace(/^[ \t]+|[ \t]+$/g, "") !== "\n\n" && sep !== "\n") return parts.join(sep);
    const row = /^\s*\|.*\|\s*$/,
      li = /^\s*([-*+]|\d+[.)])\s+\S/;
    let out = "",
      prev = "";
    parts.forEach((p, i) => {
      p = String(p);
      if (sep === "\n\n") p = p.replace(/\n+$/, "");
      if (i > 0) {
        const last = prev
            .replace(/[\n ]+$/, "")
            .split("\n")
            .pop(),
          first = p.replace(/^\n+/, "").split("\n")[0];
        out += (row.test(last) && row.test(first)) || (li.test(last) && li.test(first)) ? "\n" : sep;
      }
      out += p;
      if (p.trim()) prev = p;
    });
    return out;
  };
  const gatherItems = (n, rs, d) => {
    const ok = (r) => (r.error ? "ERROR: " + r.error : String(r.output).trim()),
      sep = (n.separator || "").replace(/\\n/g, "\n");
    switch (n.mode || "concat") {
      case "sections":
        return rs.map((r) => `## ${itemTitle(r.item)}\n\n${ok(r)}`).join("\n\n");
      case "json-array":
        return JSON.stringify(
          rs.map((r) => (r.error ? { item: asVal(r.item), error: r.error } : asVal(String(r.output).trim()))),
          null,
          2,
        );
      case "json-object":
        return JSON.stringify(
          Object.fromEntries(
            rs.map((r) => [itemTitle(r.item), r.error ? { error: r.error } : asVal(String(r.output).trim())]),
          ),
          null,
          2,
        );
      case "template":
        return joinText(
          rs.map((r, i) =>
            render(n.template, { ...d, item: r.item, itemIndex: i + 1, itemCount: rs.length, input: ok(r) }),
          ),
          sep || "\n",
        );
      default:
        return joinText(rs.map(ok), sep || "\n\n");
    }
  };
  const loopStacks = (f) => {
    // id → loops it runs inside; loop → its gather
    const memo = {},
      par = (id) => f.edges.filter((e) => e.to === id).map((e) => e.from),
      node = (id) => f.nodes.find((x) => x.id === id);
    const into = (p) => (node(p)?.type === "loop" ? [...stk(p), p] : stk(p));
    const stk = (id) => {
      if (id in memo) return memo[id];
      memo[id] = [];
      const ps = par(id);
      let s = ps.length ? into(ps[0]) : [];
      if (node(id)?.type === "gather" && s.length) s = s.slice(0, -1);
      return (memo[id] = s);
    };
    const stack = Object.fromEntries(f.nodes.map((n) => [n.id, stk(n.id)])),
      gather = {};
    for (const n of f.nodes)
      if (n.type === "gather") {
        const ps = par(n.id),
          s = ps.length ? into(ps[0]) : [];
        if (s.length) gather[s[s.length - 1]] = n.id;
      }
    return { stack, gather };
  };
  const flowOrder = (f) => {
    const indeg = Object.fromEntries(f.nodes.map((n) => [n.id, 0]));
    f.edges.forEach((e) => indeg[e.to]++);
    const ready = f.nodes
        .filter((n) => !indeg[n.id])
        .sort((a, b) => a.x - b.x || a.y - b.y)
        .map((n) => n.id),
      out = [];
    while (ready.length) {
      const n = ready.shift();
      out.push(n);
      f.edges
        .filter((e) => e.from === n)
        .forEach((e) => {
          if (!--indeg[e.to]) ready.push(e.to);
        });
      ready.sort((a, b) => {
        const A = f.nodes.find((x) => x.id === a),
          B = f.nodes.find((x) => x.id === b);
        return A.x - B.x || A.y - B.y;
      });
    }
    return out;
  };
  const flowMinutes = (f) =>
    f.minutesSaved ||
    f.nodes.reduce((m, n) => m + ({ tool: 10, ai: 20, merge: 5, transform: 5, output: 5 }[n.type] || 0), 0);
  const startFlowRun = (f, o) => {
    const id = newRunId(),
      t0 = Date.now();
    const st = {
      id,
      flowId: f.id,
      flowName: f.name,
      status: "running",
      started: now(),
      options: o,
      outputs: [],
      usage: {
        input_tokens: 0,
        output_tokens: 0,
        cost_usd: 0,
        premium_requests: 0,
        model_calls: 0,
        tool_calls: 0,
        tool_errors: 0,
      },
      agent,
      model: agent === "copilot" ? "copilot/default" : "claude-sonnet-5-5",
      pass: 1,
      passes: Math.max(1, +o.repeat || 1),
      item: 1,
      items: 1,
      changes: [],
      minutesSaved: flowMinutes(f),
      steps: [],
      ...(o.trial ? { trial: o.trial } : {}),
    };
    const lr = { st, f, seq: 0, decide: null, stop: false, noReview: false };
    flowLive.set(id, lr);
    const evs = (db.events[id] = []);
    const pub = (type, summary, data = {}) => {
      const e = { seq: ++lr.seq, ts: now(), run_id: id, type, summary, dt: Date.now() - t0, ...data };
      evs.push(e);
      emit(e);
      return e;
    };
    const secretVals = Object.values(runSecrets.get(o) || {}).filter((v) => v.length >= 4);
    lr.redact = (x) => {
      if (!secretVals.length) return clone(x);
      let s = JSON.stringify(x);
      for (const v of secretVals) s = s.split(JSON.stringify(v).slice(1, -1)).join("[REDACTED]");
      return JSON.parse(s);
    };
    const state = () => pub("flow.state", st.status, { state: lr.redact(st), flow: f.id });
    const stepsFresh = () =>
      flowOrder(f).map((nid) => {
        const n = f.nodes.find((x) => x.id === nid);
        return {
          id: n.id,
          title: n.title || n.id,
          type: n.type,
          tool: n.tool,
          status: "pending",
          attempts: 0,
          durationMs: 0,
          notes: [],
          usage: {},
        };
      });
    db.runs.unshift({
      id,
      workspace: db.root,
      workflow: f.id,
      step: "flow",
      agent,
      model: st.model,
      state: "running",
      started: st.started,
      usage: {},
      kind: o.trial ? "flow-trial" : "flow",
      title: f.name + (o.trial ? " (trial)" : ""),
      ...(o.trigger
        ? {
            trigger:
              { schedule: "scheduled", flow: "after flow", files: "file change" }[o.trigger.kind] ||
              o.trigger.kind,
            triggerName: o.trigger.name,
          }
        : {}),
      ask: Object.entries(o.inputs || {})
        .filter(([, v]) => v)
        .map(([k, v]) => `${k}: ${String(v).slice(0, 300)}`)
        .join("\n"),
    });
    const R = (tpl, d) => render(tpl, d);
    const aiAnswer = (prompt) => {
      const m = prompt.match(/Revise it: (.*)/);
      if (m) return `Revised answer (${m[1].split("\n")[0]})`;
      const dm = prompt.match(/Data:\n```\n([\s\S]*?)\n```/);
      if (dm) return dm[1].toUpperCase();
      return "Summary: " + prompt.split("\n")[0].slice(0, 160);
    };
    const ai = async (step, prompt) => {
      const ctx = 2000 + Math.round(Math.random() * 3000);
      pub("model.request", "Request → " + st.model, {
        step,
        input_tokens: ctx,
        cached_tokens: Math.round(ctx * 0.7),
        model: st.model,
      });
      await wait(500);
      const out = 120 + Math.round(Math.random() * 240),
        text = aiAnswer(prompt);
      pub("model.response", "Response · end_turn", { step, output_tokens: out });
      pub("model.text", text, { step, text });
      const cost = agent === "copilot" ? 0 : (ctx * 0.3 * 3 + ctx * 0.7 * 0.3 + out * 15) / 1e6;
      pub(
        "model.usage",
        agent === "copilot" ? "Copilot: 1 premium request" : "Claude: 1 turn · $" + cost.toFixed(4),
        { step, cost_usd: cost, premium_requests: agent === "copilot" ? 1 : 0 },
      );
      Object.assign(st.usage, {
        input_tokens: st.usage.input_tokens + ctx,
        output_tokens: st.usage.output_tokens + out,
        model_calls: st.usage.model_calls + 1,
        cost_usd: st.usage.cost_usd + cost,
        premium_requests: st.usage.premium_requests + (agent === "copilot" ? 1 : 0),
      });
      return text;
    };
    // a rough stand-in for the built-in tools, over the mock's files
    const mockBuiltin = (name, a) => {
      const files = Object.keys(db.files).sort();
      if (name === "read_file") {
        const t = db.files[a.path];
        if (t == null) return `${a.path}: no such file`;
        const ls = t.split("\n"),
          from = Number(a.start_line) || 1,
          to = Number(a.end_line) || ls.length;
        return ls
          .slice(from - 1, to)
          .map((l, i) => String(from + i).padStart(4) + " | " + l)
          .join("\n");
      }
      if (name === "list_directory") {
        const d = (a.path || "").replace(/\/$/, "");
        return files
          .filter((f) => !d || f.startsWith(d + "/"))
          .map((f) => f.slice(d ? d.length + 1 : 0))
          .join("\n");
      }
      if (name === "file_search") {
        const re = new RegExp(
          "^" +
            (a.pattern || "*")
              .replace(/[.+^$()|[\]\\]/g, "\\$&")
              .replace(/\*\*\//g, "(?:.*/)?")
              .replace(/\*/g, "[^/]*")
              .replace(/\?/g, ".") +
            "$",
        );
        return files.filter((f) => re.test(f) || re.test(f.split("/").pop())).join("\n") || "No files match.";
      }
      if (name === "text_search" || name === "find_usages") {
        const q = String(a.query || a.symbol || ""),
          out = [];
        for (const f of files)
          db.files[f].split("\n").forEach((l, i) => {
            if (q && l.toLowerCase().includes(q.toLowerCase())) out.push(`${f}:${i + 1}: ${l.trim()}`);
          });
        return out.slice(0, 200).join("\n") || `No matches for "${q}".`;
      }
      if (name === "create_file") {
        db.files[a.path] = a.content || "";
        return `Created ${a.path} (${(a.content || "").split("\n").length} lines)`;
      }
      if (name === "workspace_changes")
        return "On branch main\nChanges not staged for commit:\n  modified: src/main/java/com/acme/orders/domain/Order.java";
      if (name === "run_command") return `$ ${a.command}\nok\n(exit code 0)`;
      if (name === "get_problems") return "Build OK: no errors or warnings.";
      if (name === "fetch_webpage") {
        if (String(a.format || "").trim() === "json") {
          const api = /api|json|\.json/i.test(a.url || "");
          return JSON.stringify(
            {
              url: a.url,
              status: 200,
              statusText: "200 OK",
              ok: true,
              contentType: api ? "application/json" : "text/html",
              ...(api ? {} : { title: "Preview page" }),
              headers: { "content-type": api ? "application/json" : "text/html" },
              ...(api
                ? {
                    json: {
                      items: [
                        { id: 1, name: "first" },
                        { id: 2, name: "second" },
                      ],
                    },
                  }
                : { body: "The page's text (preview)." }),
              size: 120,
              truncated: false,
            },
            null,
            2,
          );
        }
        if (String(a.format || "").trim() === "raw")
          return /api|json|\.json/i.test(a.url || "")
            ? JSON.stringify({
                items: [
                  { id: 1, name: "first" },
                  { id: 2, name: "second" },
                ],
              })
            : "<html><body><h1>Preview page</h1></body></html>";
        return `${a.url} → 200 OK\n\nThe page's text (preview).`;
      }
      return name + ": ok";
    };
    const tool = async (step, name, args) => {
      const e = db.exts.find((x) => x.name === name) || adm.managed.find((x) => x.name === name);
      const cid = step + "-" + lr.seq;
      pub(
        "tool.call",
        `${name} ${Object.entries(args)
          .map(([k, v]) => k + "=" + v)
          .join(" ")}`,
        { step, tool: name, args, id: cid },
      );
      if (e?.secrets?.length) {
        for (const x of e.secrets)
          if (x.name in kcStore && !(x.name in secrets)) secrets[x.name] = kcStore[x.name]; // found in the keychain
        await resolveSecrets(e, e.secrets);
      }
      await wait(450);
      const out = name.startsWith("builtin:")
        ? mockBuiltin(name.slice(8), args)
        : e?.sampleOutput ||
          (name === "find-todos"
            ? "src/main/java/com/acme/orders/domain/OrderStatus.java:4: TODO add CANCELLED\nsrc/main/java/com/acme/orders/ports/StockPort.java:9: FIXME timeout handling\nsrc/main/java/com/acme/orders/ports/OrderRepository.java:12: TODO(urgent) paging"
            : name + ": ok");
      const sdir = resultsDir(id) + "/steps/" + step,
        isOut = f.nodes.find((x) => x.id === step)?.type === "output",
        pre = isOut ? name + "-" : "";
      const ext = /^\s*</.test(out)
        ? "html"
        : /^[[{]/.test(out.trim())
          ? "json"
          : out.includes(",") && out.split("\n").length > 1
            ? "csv"
            : "txt";
      const inputText = lr.curInput || "";
      if (inputText) db.files[`${sdir}/${isOut ? "action-input" : "input"}.txt`] = inputText;
      db.files[`${sdir}/${pre}args.json`] = JSON.stringify(args, null, 2);
      db.files[`${sdir}/${pre}output.${ext}`] = out;
      const sst = st.steps.find((x) => x.id === step);
      if (sst && !isOut) {
        sst.outputFile = `${sdir}/output.${ext}`;
        if (inputText) sst.inputFile = `${sdir}/input.txt`;
      }
      pub("tool.result", `${name} ok · 450ms`, {
        step,
        tool: name,
        id: cid,
        ok: true,
        output: out,
        duration_ms: 450,
        output_file: `${sdir}/${pre}output.${ext}`,
        args_file: `${sdir}/${pre}args.json`,
        ...(inputText ? { input_file: `${sdir}/${isOut ? "action-input" : "input"}.txt` } : {}),
      });
      st.usage.tool_calls++;
      // a tool that calls AI itself (counted by the aishim launchers in the app)
      if (/lint|uml|diagram|summar/i.test(name)) {
        pub(
          "model.usage",
          `${name} used AI: 1 AI call via Copilot · 1 premium request · 1840 in / 310 out tokens`,
          {
            step,
            tool: name,
            source: "tool",
            calls: 1,
            premium_requests: 1,
            input_tokens: 1840,
            output_tokens: 310,
            model: "gpt-5",
          },
        );
        st.usage.premium_requests = (st.usage.premium_requests || 0) + 1;
        st.usage.input_tokens = (st.usage.input_tokens || 0) + 1840;
        st.usage.output_tokens = (st.usage.output_tokens || 0) + 310;
      }
      return out;
    };
    const exec = async (n, d) => {
      const parents = d.live || f.edges.filter((e) => e.to === n.id).map((e) => e.from),
        input = parents.map((p) => d.steps[p] ?? "").join("\n\n");
      d.input = input;
      lr.curInput = input;
      switch (n.type) {
        case "start":
          return JSON.stringify(maskSecrets(f, d.inputs), null, 2);
        case "tool": {
          let args = Object.fromEntries(
            Object.entries(n.args || {})
              .map(([k, v]) => [k, R(v, d)])
              .filter(([, v]) => v.trim() || !(n.instruction || "").trim()),
          );
          let why = "";
          const req = R(n.instruction || "", d).trim();
          if (req) {
            const t = db.exts.find((x) => x.name === n.tool) || adm.managed.find((x) => x.name === n.tool);
            pub("flow.args", "Working out the arguments for " + n.tool, {
              step: n.id,
              tool: n.tool,
              request: req,
            });
            pub("tool.call", "Read db/migrations/V1__orders.sql", {
              step: n.id,
              tool: "read_file",
              args: { path: "db/migrations/V1__orders.sql" },
            });
            await wait(300);
            pub("tool.result", "read_file ok · 40ms", {
              step: n.id,
              tool: "read_file",
              ok: true,
              duration_ms: 40,
            });
            await ai(n.id, "Build the arguments for " + n.tool + ": " + req);
            for (const p of t?.params || [])
              if (!(p.name in args))
                args[p.name] = /sql|query/i.test(p.name + p.desc)
                  ? `-- ${req}\nSELECT c.email, count(o.id) AS orders\nFROM customers c JOIN orders o ON o.customer_id = c.id\nWHERE o.placed_at >= date_trunc('month', now()) - interval '1 month'\nGROUP BY c.email ORDER BY orders DESC LIMIT 10;`
                  : "AI: " + req;
            why =
              "Read the orders and customers tables in db/migrations, then built the query from the request.";
            pub("flow.args", "Arguments for " + n.tool + ": " + Object.keys(args).join(", "), {
              step: n.id,
              tool: n.tool,
              args,
              why,
            });
          }
          Object.assign(stepOf(n.id), { args, why });
          return tool(n.id, n.tool, args);
        }
        case "ai":
          return ai(n.id, R(n.prompt, d) + (f.context?.text ? "\n\n## Context\n" + f.context.text : ""));
        case "improve":
          return improveStep(n, d);
        case "context": {
          const { pack, report } = mockContext(f, n, parents, d, (t) => R(t, d));
          Object.assign(stepOf(n.id), { context: report });
          pub(
            "flow.context",
            `${n.title || n.id}: ${report.used} of ${report.budget} tokens from ${report.sources.length} sources`,
            { step: n.id },
          );
          return pack;
        }
        case "gather":
          return gatherItems(n, gathered[n.id] || [], d);
        case "merge": {
          const r = await api.PreviewFlowStep(
            { ...f, edges: f.edges.filter((e) => e.to !== n.id || parents.includes(e.from)) },
            n.id,
            { inputs: d.inputs, steps: d.steps },
          );
          if (r.error) throw new Error(r.error);
          return r.output;
        }
        case "decision":
        case "filter":
        case "aggregate": {
          const src = n.source ? R(n.source, d) : input,
            rnd = (m) => R(m, d);
          if (n.type === "filter") return filterRows(n, src, rnd);
          if (n.type === "aggregate") return aggregateRows(n, src, rnd);
          let bs = n.decide === "ai" ? null : decide(n, src, rnd);
          if (n.decide === "ai") {
            // the AI decides (core/flowrun_decide.go, simplified): the path whose name
            // the data mentions, else the first; "unsure" in the data: 40% sure
            await wait(400);
            const low = String(src).toLowerCase(),
              hit =
                (n.branches || []).find((b) => b.label && low.includes(b.label.toLowerCase())) ||
                (n.branches || [])[0];
            const pick = hit?.id || "else",
              conf = low.includes("unsure") ? 40 : 90,
              why = `The data points to ${hit?.label || "none of the paths"}.`;
            Object.assign(stepOf(n.id), { why, confidence: conf });
            bs = [pick];
            if (
              conf < (n.confidence || 70) &&
              (n.unsure || "ask") === "ask" &&
              o.review !== "none" &&
              !lr.noReview
            ) {
              const s = stepOf(n.id);
              st.status = "review";
              st.review = {
                step: n.id,
                title: s.title,
                type: n.type,
                output: String(src).slice(0, 24000),
                verdict: `The AI suggests "${branchLabel(n, pick)}", ${conf}% sure (below ${n.confidence || 70}%)`,
                reason: why,
                suggested: pick,
                choices: [
                  ...(n.branches || []).map((b) => ({ id: b.id, label: b.label || b.id, hint: b.hint })),
                  { id: "else", label: "Otherwise" },
                ],
              };
              s.status = "review";
              state();
              pub("flow.review", "Waiting for you: choose the path at " + s.title, {
                step: n.id,
                node: n.id,
              });
              const dec = await new Promise((res) => {
                lr.decide = res;
              });
              lr.decide = null;
              st.status = "running";
              st.review = null;
              s.status = "running";
              if (dec.action === "stop") throw Object.assign(new Error("stopped by you"), { stopped: true });
              if (dec.action === "choose" && dec.branch) bs = [dec.branch];
            } else if (conf < (n.confidence || 70) && n.unsure === "else") bs = ["else"];
          }
          const path = bs.map((b) => branchLabel(n, b)).join(", ");
          Object.assign(stepOf(n.id), { branches: bs, path });
          pub("flow.decision", `${n.title || n.id} → ${path}`, { step: n.id, branches: bs });
          return src;
        }
        case "transform": {
          const src = n.source ? R(n.source, d) : input;
          if (n.op === "ai")
            return ai(n.id, R(n.template, { ...d, input: src }) + "\n\nData:\n```\n" + src + "\n```");
          if (n.op === "command") {
            pub("tool.call", "$ " + n.expr, { step: n.id, tool: "command", args: { command: n.expr } });
            await wait(200);
            const out = /tr a-z A-Z|upper/.test(n.expr)
              ? src.toUpperCase()
              : /sort/.test(n.expr)
                ? src.split("\n").sort().join("\n")
                : src;
            pub("tool.result", "command ok · 200ms", {
              step: n.id,
              tool: "command",
              ok: true,
              output: out,
              duration_ms: 200,
            });
            return out;
          }
          return transform(n, src, d);
        }
        case "output": {
          const content = n.template ? R(n.template, d) : input,
            conv = convert(content, n.format);
          const o = {
            node: n.id,
            title: n.title || n.id,
            format: n.format,
            content: conv,
            item: st.itemLabel || "",
            saved: [],
            tools: [],
            errors: [],
          };
          for (const a of n.actions || []) {
            if (a.type === "save") {
              const p = R(a.path, { ...d, output: conv }).replace(/^\/+/, "");
              if (p.includes("..")) o.errors.push(p + " is not inside the project");
              else {
                db.files[p] = conv;
                o.saved.push(p);
                pub("fs.write", "Saved " + p, {
                  step: n.id,
                  path: p,
                  added: conv.split("\n").length,
                  removed: 0,
                });
              }
            }
            if (a.type === "tool") {
              await tool(
                n.id,
                a.tool,
                Object.fromEntries(
                  Object.entries(a.args || {}).map(([k, v]) => [k, R(v, { ...d, output: conv })]),
                ),
              );
              o.tools.push(a.tool);
            }
            if (a.type === "clipboard") {
              navigator.clipboard?.writeText(conv).then(
                () => {},
                () => {},
              );
              o.copied = true;
            }
            if (a.type === "show") o.show = true;
          }
          st.outputs.push(o);
          pub("flow.output", `${o.title} (${n.format.toUpperCase()})`, {
            step: n.id,
            node: n.id,
            format: n.format,
            saved: o.saved,
          });
          return conv;
        }
      }
      return "";
    };
    const stepOf = (nid) => st.steps.find((s) => s.id === nid);
    const gathered = {}; // a Gather's per-item results
    const paired = {}; // an Improve step's checking tool's last result (pair after)
    // Improve until done (browser preview): round 1 is not good enough, round 2 is
    const improveStep = async (n, d) => {
      const pid = improvePartner(f, n).id;
      if (!pid) throw new Error("it is not paired with a tool step");
      const t = f.nodes.find((x) => x.id === pid),
        s = stepOf(n.id),
        ts = stepOf(pid),
        after = n.pair === "after",
        hist = [];
      let limit = Math.min(20, n.rounds || 5);
      let approve = lr.noReview || o.review === "none" ? "none" : n.approve || "done";
      const runTool = async (args, round) => {
        Object.assign(ts, { status: "running", attempts: (ts.attempts || 0) + 1, args });
        if (round > 1) ts.notes = [...(ts.notes || []), `Run again by ${s.title} (round ${round})`];
        state();
        const out = await tool(pid, t.tool, args);
        Object.assign(ts, { status: "done", output: String(out).slice(0, 24000) });
        return out;
      };
      const baseArgs = (dd) =>
        Object.fromEntries(Object.entries(t.args || {}).map(([k, v]) => [k, R(v, dd)]));
      let result = after ? await ai(n.id, R(n.prompt, d)) : d.steps[pid] || "";
      let args = after ? null : { ...(ts.args || baseArgs(d)) };
      if (after) paired[pid] = await runTool(baseArgs({ ...d, steps: { ...d.steps, [n.id]: result } }), 1);
      let feedback = "";
      for (let round = 1; ; round++) {
        Object.assign(s, { iteration: round, iterations: limit });
        state();
        await ai(n.id, "You are improving the result, round " + round + ". Done when: " + R(n.goal || "", d));
        const done = round >= 2 && !feedback;
        const reason = done
          ? "It meets the goal: " + R(n.goal || "", d).slice(0, 120)
          : feedback
            ? "Changing it as you asked: " + feedback.slice(0, 120)
            : after
              ? `${t.title || t.tool} found problems; revising the result.`
              : "Not good enough yet; changing the arguments and running it again.";
        const changes = done ? "" : after ? "the result" : "arguments: " + Object.keys(args || {}).join(", ");
        feedback = "";
        hist.push({ round, by: "ai", done, reason, changes });
        s.rounds = [...hist];
        pub(
          "flow.improve",
          `${s.title} · round ${round} of ${limit}: ${done ? "done" : "not done yet"} — ${reason}`,
          {
            step: n.id,
            round,
            rounds: limit,
            done,
          },
        );
        state();
        const last = !done && round >= limit;
        if (approve === "each" || (approve === "done" && (done || last))) {
          st.status = "review";
          st.review = {
            step: n.id,
            title: s.title,
            type: "improve",
            output: String(result).slice(0, 24000),
            round,
            rounds: limit,
            verdict: done ? "done" : last ? `not done after ${round} rounds` : "not done yet",
            reason,
            history: [...hist],
          };
          s.status = "review";
          state();
          pub("flow.review", `Waiting for you: ${s.title}, round ${round}`, { step: n.id, node: n.id });
          const dec = await new Promise((res) => {
            lr.decide = res;
          });
          lr.decide = null;
          st.status = "running";
          st.review = null;
          s.status = "running";
          if (dec.action === "stop") throw Object.assign(new Error("stopped by you"), { stopped: true });
          if (dec.action === "edit") return dec.output;
          if (dec.action === "continue" || dec.action === "no-more-reviews") {
            if (dec.action === "no-more-reviews") lr.noReview = true;
            s.notes = [`Approved by you after round ${round}`];
            return result;
          }
          const fb = (dec.prompt || "").trim();
          if (fb) {
            hist.push({ round, by: "person", reason: fb });
            s.rounds = [...hist];
            feedback = fb;
          }
          if (round >= limit) limit = round + 1; // one more round, asked for by a person
          if (fb || done) continue;
        } else {
          if (done) return result;
          if (last) {
            if (n.continueOnError) return result;
            throw new Error(`not done after ${round} rounds: ${reason}`);
          }
        }
        if (after) {
          result = "Revised: " + String(result).replace(/^Revised: /, "");
          paired[pid] = await runTool(baseArgs({ ...d, steps: { ...d.steps, [n.id]: result } }), round + 1);
        } else {
          args = Object.fromEntries(
            Object.entries(args || {}).map(([k, v]) => [
              k,
              String(v).replace(/ \(revised\)$/, "") + " (revised)",
            ]),
          );
          result = await runTool(args, round + 1);
          d.steps[pid] = result;
        }
      }
    };
    const runStep = async (n, d) => {
      const s = stepOf(n.id),
        t = Date.now();
      Object.assign(s, { status: "running", error: "", attempts: s.attempts + 1, started: now() });
      state();
      pub("flow.step", "Running " + s.title, { step: n.id, node: n.id, kind: n.type, status: "running" });
      try {
        await wait(250);
        const out = await exec(n, d);
        Object.assign(s, {
          status: "done",
          output: String(out).slice(0, 24000),
          durationMs: Date.now() - t,
          ended: now(),
        });
        pub("flow.step", s.title + " done", {
          step: n.id,
          node: n.id,
          status: "done",
          duration_ms: Date.now() - t,
        });
        state();
        return out;
      } catch (e) {
        Object.assign(s, { status: "failed", error: e.message, durationMs: Date.now() - t });
        pub("flow.step", s.title + " failed: " + e.message, {
          step: n.id,
          node: n.id,
          status: "failed",
          duration_ms: Date.now() - t,
        });
        state();
        throw e;
      }
    };
    const wants = (n) =>
      !lr.noReview &&
      n.type !== "start" &&
      n.type !== "improve" && // it asks for approval itself
      (o.review === "each" ||
        (o.review === "marked"
          ? n.review
          : o.review !== "none" &&
            (n.review || n.type === "ai" || (n.type === "transform" && n.op === "ai"))));
    const review = async (n, d, out) => {
      for (;;) {
        const s = stepOf(n.id);
        st.status = "review";
        st.review = { step: n.id, title: s.title, type: n.type, output: String(out).slice(0, 24000) };
        s.status = "review";
        s.output = st.review.output;
        state();
        pub("flow.review", "Waiting for your review of " + s.title, { step: n.id, node: n.id });
        const dec = await new Promise((res) => {
          lr.decide = res;
        });
        lr.decide = null;
        st.status = "running";
        st.review = null;
        if (dec.action === "continue" || dec.action === "no-more-reviews") {
          if (dec.action === "no-more-reviews") lr.noReview = true;
          s.status = "done";
          pub(
            "gate.approved",
            dec.action === "continue" ? "Accepted " + s.title : "Accepted; no more reviews in this run",
            { step: n.id },
          );
          state();
          return out;
        }
        if (dec.action === "stop") {
          s.status = "done";
          pub("gate.rejected", "Stopped at " + s.title, { step: n.id });
          throw Object.assign(new Error("stopped by you"), { stopped: true });
        }
        let note = "";
        if (dec.action === "edit") {
          out = dec.output;
          note = "Edited by hand";
        }
        if (dec.action === "refine") {
          pub("gate.changes", "Refining with AI: " + dec.prompt, { step: n.id });
          out = await ai(
            n.id,
            n.type === "ai"
              ? R(n.prompt, d) + "\n\nYour previous answer:\n" + out + "\n\nRevise it: " + dec.prompt
              : dec.prompt + "\n\nData:\n```\n" + out + "\n```",
          );
          note = "Refined with AI: " + dec.prompt;
          if (!dec.save) {
            // kept as a lesson for later runs of this step (core/lessons.go)
            (db.lessons ||= []).unshift({
              id: Date.now(),
              workspace: db.root,
              flow: f.id,
              step: n.id,
              text: dec.prompt,
              source: "refine",
              runId: id,
              created: now(),
              used: 0,
            });
            pub("flow.lesson", "Kept for later runs of this step: " + dec.prompt, {
              step: n.id,
              text: dec.prompt,
            });
            persist();
          }
          if (dec.save) {
            const fl = db.flows[f.id],
              cur = fl.nodes.find((x) => x.id === n.id);
            if (cur.type === "ai") {
              cur.prompt += "\n\nAlso: " + dec.prompt;
              st.changes.push(`${s.title}: added to the prompt: "${dec.prompt}"`);
            } else {
              st.changes.push(`added an AI step after ${s.title}`);
            }
            persist();
            pub("flow.saved", "Saved to the flow: " + st.changes[st.changes.length - 1], { step: n.id });
          }
        }
        if (dec.action === "command") {
          pub("tool.call", "$ " + dec.command, {
            step: n.id,
            tool: "command",
            args: { command: dec.command },
          });
          await wait(200);
          out = /tr a-z A-Z|upper/.test(dec.command)
            ? String(out).toUpperCase()
            : /sort/.test(dec.command)
              ? String(out).split("\n").sort().join("\n")
              : out;
          pub("tool.result", "command ok · 200ms", {
            step: n.id,
            tool: "command",
            ok: true,
            output: out,
            duration_ms: 200,
          });
          note = "Ran: " + dec.command;
          if (dec.save) {
            st.changes.push(`added the command step after ${s.title}`);
            pub("flow.saved", "Saved to the flow: " + st.changes[st.changes.length - 1], { step: n.id });
          }
        }
        if (dec.action === "retry") {
          const nn = { ...n, ...(dec.node || {}), id: n.id, type: n.type };
          try {
            out = await runStep(nn, d);
            note = "Ran again with changed settings";
            if (dec.save) {
              const fl = db.flows[f.id],
                i = fl.nodes.findIndex((x) => x.id === n.id);
              fl.nodes[i] = {
                ...fl.nodes[i],
                ...dec.node,
                id: n.id,
                type: n.type,
                x: fl.nodes[i].x,
                y: fl.nodes[i].y,
              };
              persist();
              st.changes.push(`saved the new settings of ${s.title}`);
            }
          } catch {
            /* the step shows the error */
          }
        }
        if (note) {
          s.notes = [...(s.notes || []), note];
          s.output = String(out).slice(0, 24000);
        }
      }
    };
    (async () => {
      let final = "done",
        reason = "";
      try {
        if (o.startAt && Date.parse(o.startAt) > Date.now()) {
          st.status = "scheduled";
          state();
          pub("flow.scheduled", "Starts at " + new Date(o.startAt).toLocaleString());
          while (Date.parse(o.startAt) > Date.now() && !lr.stop) await wait(500);
          if (lr.stop) throw Object.assign(new Error("stopped before it started"), { stopped: true });
          st.status = "running";
        }
        let items = [null];
        if (o.forEach?.input) {
          const src = o.inputs[o.forEach.input] || "";
          let raw =
            o.forEach.split === "json"
              ? JSON.parse(src || "[]").map((v) => (typeof v === "string" ? v : JSON.stringify(v)))
              : src.split("\n").filter((l) => l.trim());
          if (o.forEach.filter) raw = raw.filter((x) => new RegExp(o.forEach.filter).test(x));
          items = raw.slice(0, +o.forEach.max || 100);
          if (!items.length)
            throw new Error(`no items in ${o.forEach.input}${o.forEach.filter ? " match the filter" : ""}`);
        }
        st.items = items.length;
        let failed = false;
        for (let pass = 1; pass <= st.passes; pass++)
          for (let i = 0; i < items.length; i++) {
            const inputs = { ...o.inputs, ...(runSecrets.get(o) || {}) };
            if (items[i] != null) inputs[o.forEach.input] = items[i];
            Object.assign(st, {
              pass,
              item: i + 1,
              itemLabel: items[i] != null ? String(items[i]).slice(0, 60) : "",
              status: "running",
              steps: stepsFresh(),
            });
            if (st.passes > 1 || items.length > 1)
              pub(
                "flow.pass",
                [
                  st.passes > 1 ? `Run ${pass} of ${st.passes}` : "",
                  items.length > 1 ? `item ${i + 1} of ${items.length}` : "",
                ]
                  .filter(Boolean)
                  .join(" · ") + (st.itemLabel ? ": " + st.itemLabel : ""),
              );
            state();
            const d = {
                inputs,
                steps: {},
                files: {},
                context: f.context?.text || "",
                off: new Set(),
                branches: {},
              },
              bad = new Set();
            const li = loopStacks(f),
              order = flowOrder(f);
            // run steps ids with data d; a Loop runs the steps inside it once per item
            const runNodes = async (ids, d, bad) => {
              const handled = new Set();
              for (const nid of ids) {
                if (handled.has(nid)) continue;
                const ln = f.nodes.find((x) => x.id === nid);
                // after a Decision: only the steps on the path it took run
                {
                  const ps = f.edges.filter((e) => e.to === nid).map((e) => e.from);
                  d.live = null;
                  if (ps.length) {
                    const live = liveParents(f, nid, (p) => d.off.has(p), d.branches);
                    if (!live.length && !ps.some((p) => bad.has(p))) {
                      const os = stepOf(nid);
                      if (os)
                        Object.assign(os, { status: "skipped", error: "not on the path the flow took" });
                      d.off.add(nid);
                      state();
                      continue;
                    }
                    d.live = live;
                  }
                }
                // an earlier run's result: not run again (trying a changed step)
                if (o.reuse?.[nid] && !d.itemCount) {
                  const r = o.reuse[nid],
                    ids2 = [nid];
                  if (ln.type === "loop") {
                    const g = li.gather[nid];
                    for (const b of [...order.filter((x) => (li.stack[x] || []).includes(nid)), g]) {
                      handled.add(b);
                      if (o.reuse[b]) {
                        d.steps[b] = o.reuse[b].output;
                        ids2.push(b);
                      } else {
                        const bs = stepOf(b);
                        if (bs) bs.status = "done";
                      }
                    }
                  }
                  d.steps[nid] = r.output;
                  if (ln.type === "decision") d.branches = { ...d.branches, [nid]: r.branches || [] };
                  for (const x of ids2) {
                    const xs = stepOf(x);
                    if (xs)
                      Object.assign(xs, {
                        status: "done",
                        output: String(d.steps[x]).slice(0, 24000),
                        notes: ["reused from the earlier run"],
                        ...(x === nid && ln.type === "decision"
                          ? {
                              branches: r.branches,
                              path: (r.branches || []).map((b) => branchLabel(ln, b)).join(", "),
                            }
                          : {}),
                      });
                  }
                  state();
                  continue;
                }
                if (ln?.type === "loop" && !f.edges.some((e) => e.to === nid && bad.has(e.from))) {
                  const body = ids.filter((x) => x !== nid && (li.stack[x] || []).includes(nid)),
                    g = li.gather[nid],
                    ls = stepOf(nid),
                    t = Date.now();
                  body.forEach((x) => handled.add(x));
                  handled.add(g);
                  Object.assign(ls, {
                    status: "running",
                    started: now(),
                    attempts: ls.attempts + 1,
                    iteration: 0,
                    failedItems: 0,
                  });
                  state();
                  const src = (ln.source || "").trim()
                    ? R(ln.source, d)
                    : f.edges
                        .filter((e) => e.to === nid)
                        .map((e) => d.steps[e.from] ?? "")
                        .join("\n");
                  let items;
                  try {
                    items = splitItems(src, ln);
                  } catch (e) {
                    Object.assign(ls, { status: "failed", error: e.message });
                    bad.add(nid);
                    body.forEach((x) => bad.add(x));
                    bad.add(g);
                    failed = true;
                    reason = `${ls.title} failed: ${e.message}`;
                    state();
                    continue;
                  }
                  Object.assign(ls, { iterations: items.length, output: JSON.stringify(items, null, 2) });
                  pub("flow.loop", `${ls.title}: ${items.length} items`, { step: nid, items: items.length });
                  state();
                  const results = [],
                    gp = f.edges.filter((e) => e.to === g).map((e) => e.from);
                  let stopErr = "";
                  for (let k = 0; k < items.length; k++) {
                    ls.iteration = k + 1;
                    state();
                    pub(
                      "flow.loop",
                      `${ls.title} · item ${k + 1} of ${items.length}: ${String(items[k]).slice(0, 60)}`,
                      { step: nid, item: k + 1, items: items.length },
                    );
                    const di = {
                        ...d,
                        steps: { ...d.steps, [nid]: items[k] },
                        files: { ...d.files },
                        item: items[k],
                        itemIndex: k + 1,
                        itemCount: items.length,
                        loops: {
                          ...(d.loops || {}),
                          [nid]: { item: items[k], index: k + 1, count: items.length },
                        },
                        off: new Set(d.off),
                        branches: { ...d.branches },
                      },
                      bi = new Set(bad);
                    const errs = await runNodes(body, di, bi);
                    const r = {
                      item: items[k],
                      output: gp
                        .filter((p) => !bi.has(p))
                        .map((p) => di.steps[p] ?? "")
                        .join("\n\n"),
                    };
                    if (errs) {
                      r.error = errs;
                      ls.failedItems++;
                      if (!ln.continueOnError) {
                        stopErr = `item ${k + 1} of ${items.length}: ${errs}`;
                        break;
                      }
                    }
                    results.push(r);
                  }
                  if (stopErr) {
                    Object.assign(ls, { status: "failed", error: stopErr });
                    bad.add(nid);
                    bad.add(g);
                    const gs = stepOf(g);
                    if (gs)
                      Object.assign(gs, { status: "skipped", error: "the loop " + ls.title + " failed" });
                    failed = true;
                    reason = `${ls.title} failed: ${stopErr}`;
                    state();
                    continue;
                  }
                  Object.assign(ls, {
                    status: "done",
                    durationMs: Date.now() - t,
                    ended: now(),
                    notes: ls.failedItems
                      ? [`${ls.failedItems} of ${items.length} items failed; the loop went on`]
                      : [],
                  });
                  state();
                  d.steps[nid] = JSON.stringify(items, null, 2);
                  gathered[g] = results;
                  const gn = f.nodes.find((x) => x.id === g);
                  try {
                    d.steps[g] = await runStep(gn, d);
                  } catch (e) {
                    if (e.stopped) throw e;
                    bad.add(g);
                    failed = true;
                    reason = `${stepOf(g).title} failed: ${e.message}`;
                  }
                  continue;
                }
                if (lr.stop) throw Object.assign(new Error("stopped by you"), { stopped: true });
                const n = ln,
                  s = stepOf(nid);
                if (nid in paired) {
                  // the checking tool of an Improve step: it ran inside that step
                  d.steps[nid] = paired[nid];
                  delete paired[nid];
                  continue;
                }
                const blocked = f.edges.some((e) => e.to === nid && bad.has(e.from));
                if ((o.skip || []).includes(nid) || blocked) {
                  s.status = "skipped";
                  s.error = blocked ? "a step before it failed" : "skipped by you";
                  if (blocked) bad.add(nid);
                  d.steps[nid] = "";
                  state();
                  continue;
                }
                if (d.itemCount) Object.assign(s, { iteration: d.itemIndex, iterations: d.itemCount });
                let out;
                try {
                  out = await runStep(n, d);
                } catch (e) {
                  if (e.stopped) throw e;
                  bad.add(nid);
                  if (!d.itemCount) {
                    failed = true;
                    reason = `${s.title} failed: ${e.message}`;
                  }
                  if (d.itemCount) return e.message;
                  continue;
                }
                if (wants(n) && (!d.itemCount || n.review)) out = await review(n, d, out);
                if (n.type === "decision") d.branches[nid] = stepOf(nid).branches || [];
                d.steps[nid] = out;
                {
                  const ext = /^\s*</.test(out) ? "html" : /^[[{]/.test(String(out).trim()) ? "json" : "txt",
                    rel =
                      resultsDir(id) +
                      "/steps/" +
                      nid +
                      (d.itemCount ? "/items/" + String(d.itemIndex).padStart(3, "0") : "/output") +
                      "." +
                      ext;
                  db.files[rel] = out;
                  d.files[nid] = db.root + "/" + rel;
                  const ss = st.steps.find((x) => x.id === nid);
                  if (ss && !d.itemCount) ss.outputFile = rel;
                }
                if (o.stopAfter === nid) {
                  st.steps
                    .filter((x) => x.status === "pending")
                    .forEach((x) => {
                      x.status = "skipped";
                      x.error = "the run stops after " + s.title;
                    });
                  state();
                  break;
                }
              }
              return "";
            };
            await runNodes(order, d, bad);
          }
        if (failed) final = "failed";
      } catch (e) {
        final = e.stopped ? "stopped" : "failed";
        reason = e.message;
      }
      Object.assign(st, { status: final, error: final === "done" ? "" : reason, ended: now(), review: null });
      st.usage.duration_ms = Date.now() - t0;
      pub(
        "run.usage",
        `Usage: ${st.usage.input_tokens} in · ${st.usage.output_tokens} out · ${st.usage.tool_calls} tools · ${st.usage.model_calls} AI calls`,
        { ...st.usage },
      );
      state();
      pub("run.end", "Flow " + final, { state: final, reason });
      const run = db.runs.find((x) => x.id === id);
      Object.assign(run, { state: final, ended: st.ended, usage: st.usage });
      db.ledger.push({
        at: now(),
        workspace: db.root,
        workflow: "flow:" + f.id,
        step: "flow",
        state: final,
        run_id: id,
        minutes_saved: final === "done" ? st.minutesSaved * st.passes * st.items : 0,
        minutes_each: st.minutesSaved,
        units: st.passes * st.items,
        minutes_from: f.minutesSaved > 0 ? "owner" : "estimate",
        review_minutes:
          final === "done" ? Math.min(st.minutesSaved, f.reviewMinutes || 0) * st.passes * st.items : 0,
        ...st.usage,
      });
      flowLive.delete(id);
      persist();
      setTimeout(() => writeResults(id), 150);
      if (!o.trial) setTimeout(() => afterFlow(f, st, o), 200);
    })();
    return clone(st);
  };
  // triggers (core/triggers.go): start a run for a trigger, with what started it
  const fireTrigger = (f, t, why, vars, chain) => {
    const st = ((db.trig ||= {})[f.id + "/" + t.id] ||= { runs: 0, missed: 0, since: now() });
    const all = { name: t.name || t.id, kind: t.kind, ...vars };
    const inputs = Object.fromEntries(
      Object.entries(t.inputs || {}).map(([k, v]) => [
        k,
        String(v).replace(/\{\{\s*trigger\.([a-z]+)\s*\}\}/g, (_, x) => all[x] ?? ""),
      ]),
    );
    const run = startFlowRun(f, {
      inputs,
      review: "none",
      trigger: { kind: t.kind, id: t.id, name: t.name || t.id, chain },
    });
    Object.assign(st, {
      runs: (st.runs || 0) + 1,
      lastRun: now(),
      lastRunId: run.id,
      lastStatus: "running",
      lastError: "",
    });
    persist();
    setTimeout(
      () =>
        emit({
          type: "trigger.fired",
          summary: `${f.name}: ${t.name || t.id} (${why})`,
          flow: f.id,
          trigger: t.id,
          run: run.id,
        }),
      50,
    );
    return run;
  };
  // a flow's run ended: the flows that start after it (loops and long chains refused)
  const afterFlow = (f, run, o) => {
    const chain = [...(o.trigger?.chain || []), f.id];
    const status = run.status === "interrupted" ? "stopped" : run.status;
    const output = (run.outputs || []).find((x) => String(x.content || "").trim())?.content || "";
    for (const g of Object.values(db.flows))
      for (const t of g.triggers || []) {
        if (t.kind !== "flow" || !t.enabled || t.after?.flow !== f.id) continue;
        if (!(t.after.on?.length ? t.after.on : ["done"]).includes(status)) continue;
        const st = ((db.trig ||= {})[g.id + "/" + t.id] ||= { runs: 0, missed: 0, since: now() });
        if (chain.includes(g.id) || chain.length >= 5) {
          st.lastError = chain.includes(g.id)
            ? `skipped: it would loop (${chain.join(" → ")} → ${g.id})`
            : `skipped: a chain runs at most 5 flows (${chain.join(" → ")})`;
          persist();
          continue;
        }
        fireTrigger(
          g,
          t,
          `after ${f.name}: ${status}`,
          { flow: f.id, run: run.id, status, output, error: run.error || "" },
          chain,
        );
      }
  };
  const blobs = new Map(); // attachments, kept in memory for previews
  const runSecrets = new WeakMap(); // run options → secret input values (like FlowRunOptions.Secrets: never in the state)
  const SECRET_MASK = "••••••••";
  const maskSecrets = (f, inputs) =>
    Object.fromEntries(
      Object.entries(inputs || {}).map(([k, v]) => [
        k,
        v && f.inputs.some((i) => i.name === k && i.type === "secret") ? SECRET_MASK : v,
      ]),
    );
  // mirrors core.flowInputValue
  const inputValue = (i, text, files) => {
    const label = i.label || i.name;
    files = [...new Set(files.map((p) => p.trim()).filter(Boolean))];
    for (const p of files)
      if (!(p in db.files) && !p.startsWith(".codegen/attachments/"))
        throw new Error(`${label}: the file ${p} was not found`);
    if (i.type === "secret") {
      if (/[\r\n]/.test(text)) throw new Error(`${label} must be on one line`);
      return text;
    }
    if (!text.trim() && !files.length) {
      text = i.default || "";
      files = i.files || [];
    }
    const t = text.trim();
    if (i.type === "number") {
      if (t && isNaN(Number(t))) throw new Error(`${label} must be a number, not "${t}"`);
      return t;
    }
    if (i.type === "date" || i.type === "datetime") {
      try {
        return resolveDate(i.type, t);
      } catch (e) {
        throw new Error(`${label}: ${e.message}`);
      }
    }
    if (i.type === "boolean") return /^(true|yes|y|1|on)$/i.test(t) ? "true" : "false";
    if (i.type === "multichoice") {
      const ls = text
        .split("\n")
        .map((x) => x.trim())
        .filter(Boolean);
      for (const l of ls)
        if ((i.options || []).length && !i.options.includes(l))
          throw new Error(`${label}: "${l}" is not one of: ${i.options.join(", ")}`);
      return (i.options || []).filter((o) => ls.includes(o)).join("\n");
    }
    if (i.type === "choice") {
      if (t && (i.options || []).length && !i.options.includes(t))
        throw new Error(`${label} must be one of: ${i.options.join(", ")}`);
      return t;
    }
    if (i.type === "file" || i.type === "files") {
      const ps = files.length
        ? files
        : t
            .split("\n")
            .map((x) => x.trim())
            .filter(Boolean);
      if (i.type === "file" && ps.length > 1)
        throw new Error(`${label} takes one file; ${ps.length} were given`);
      return ps.join("\n");
    }
    if (!files.length) return text;
    return t ? text.replace(/\n+$/, "") + "\n\nAttached files:\n- " + files.join("\n- ") : files.join("\n");
  };
  // a knowledge base's documents in the browser preview
  const kbDocs = (kb) =>
    (kb.sources || []).flatMap((x) => {
      const files =
        x.kind === "folder"
          ? Object.keys(db.files).filter(
              (p) => p.startsWith(x.value.replace(/\/$/, "") + "/") && /\.(md|txt|csv)$/.test(p),
            )
          : db.files[x.value] != null
            ? [x.value]
            : [];
      const docs = files.length
        ? files.map((p) => ({ name: p, text: db.files[p] }))
        : [
            {
              name: x.value.replace(/^https?:\/\//, "") + (x.kind === "folder" ? "/README.md" : ""),
              text: `# ${x.value}\n\n(Browser preview: the desktop app shows what was read from ${x.value}.)`,
            },
          ];
      return docs.map((d) => {
        const table = /\.csv$/.test(d.name);
        const lines = d.text.trim().split("\n");
        return {
          ...d,
          title: d.name,
          kind: table ? "table" : "text",
          bytes: d.text.length,
          ...(table
            ? { table: d.name.split("/").pop().replace(/\W+/g, "_"), rows: lines.length - 1 }
            : { passages: kbPassages(d.name, d.name, d.text).length }),
        };
      });
    });
  // condenseParts: the documents Condense does one by one, a document with
  // three or more "##" headings in sections (core kbcondense.go splitSections)
  const condenseParts = (docs) => {
    const out = [];
    for (const d of docs) {
      const secs = String(d.text || "").split(/\n(?=## )/);
      if (secs.filter((x) => x.startsWith("## ")).length < 3) {
        out.push(d);
        continue;
      }
      let part = 0;
      for (const sec of secs) {
        const head = sec.startsWith("## ") ? sec.split("\n")[0].slice(3).trim() : "start";
        part++;
        out.push({
          name:
            d.name +
            "#" +
            head
              .toLowerCase()
              .replace(/[^a-z0-9]+/g, "-")
              .replace(/^-|-$/g, ""),
          title: d.title + " › " + head,
          text: sec,
          doc: d.name,
          part,
        });
      }
    }
    return out;
  };
  const kbPassages = (name, title, text) => {
    const out = [],
      heads = [];
    let cur = [];
    const flush = () => {
      const t = cur.join("\n").trim();
      if (t) out.push({ name, title, heading: heads.map((h) => h[1]).join(" › "), text: t });
      cur = [];
    };
    let fence = false;
    for (const l of text.split("\n")) {
      if (/^```/.test(l)) fence = !fence;
      const m = !fence && l.match(/^(#{1,6})\s+(.*)$/);
      if (m) {
        flush();
        while (heads.length && heads[heads.length - 1][0] >= m[1].length) heads.pop();
        heads.push([m[1].length, m[2].trim()]);
      } else cur.push(l);
    }
    flush();
    return out;
  };
  const api = {
    kind: "mock",
    on(cb) {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    async Info() {
      return {
        version: "0.1.0-mock",
        workspace: db.root,
        agent,
        model: "",
        hasToken: false,
        storeDir: "~/Library/Application Support/codegen",
        node: "/usr/local/bin/node",
        agents: [
          {
            name: "claude",
            label: "Claude Code",
            available: true,
            path: "/usr/local/bin/claude",
            version: "2.1.0 (Claude Code)",
            billing: "usd",
          },
          {
            name: "copilot",
            label: "GitHub Copilot CLI",
            available: true,
            path: "/usr/local/bin/copilot",
            version: "0.0.354",
            billing: "premium",
          },
          {
            name: "mock",
            label: "Mock agent (no CLI)",
            available: true,
            version: "scripted",
            billing: "usd",
          },
        ],
        languages: {
          Java: ["Maven", "Gradle"],
          Kotlin: ["Gradle"],
          TypeScript: ["npm", "pnpm"],
          Python: ["uv", "pip"],
          "C#": ["dotnet"],
          Go: ["go"],
        },
        langOrder: ["Java", "Kotlin", "TypeScript", "Python", "C#", "Go"],
        runtimes: RUNTIMES,
      };
    },
    async DetectCredentials() {
      await wait(700);
      return [
        {
          id: "env-copilot",
          provider: "copilot",
          label: "COPILOT_GITHUB_TOKEN",
          where: "environment variable",
          found: false,
        },
        {
          id: "env-gh",
          provider: "copilot",
          label: "GH_TOKEN / GITHUB_TOKEN",
          where: "environment variable",
          found: false,
        },
        {
          id: "copilot-cli",
          provider: "copilot",
          label: "Copilot CLI login",
          where: "~/.copilot/config.json · keychain",
          found: true,
          who: "signed in with `copilot`",
        },
        {
          id: "gh-cli",
          provider: "copilot",
          label: "GitHub CLI",
          where: "gh auth token · github.com",
          found: true,
          who: "signed in as octo-dev",
          warn: "OAuth token: works for Copilot only if your org allows the GitHub CLI app",
        },
        {
          id: "env-anthropic",
          provider: "claude",
          label: "ANTHROPIC_API_KEY / CLAUDE_CODE_OAUTH_TOKEN",
          where: "environment variable",
          found: false,
        },
        {
          id: "claude-cli",
          provider: "claude",
          label: "Claude Code login",
          where: "~/.claude · keychain",
          found: true,
          who: "signed in with `claude` (keychain)",
        },
      ];
    },
    async SetCopilotWeb(w) {
      if (w?.mode === "sites" && !(w.sites || []).length)
        throw new Error("name at least one site, or choose no web access");
      db.copilotWeb = w;
      persist();
    },
    async SetAgent(name, token) {
      if (!["claude", "copilot", "mock"].includes(name)) throw new Error(`unknown agent "${name}"`);
      if (name === "copilot" && token?.startsWith("ghp_"))
        throw new Error(
          "the Copilot CLI rejects classic tokens (ghp_…); create a fine-grained token (github_pat_…) with the “Copilot Requests” permission",
        );
      agent = name;
    },
    async ClearToken() {},
    async OpenWorkspace(path) {
      if (!path?.trim()) throw new Error("enter a folder");
      if (/(^|\/)\.flowwright(\/|$)/.test(path.trim()))
        throw new Error(
          `${path.trim()} is inside FlowWright's own folder (~/.flowwright). Open your project's folder instead.`,
        );
      if (path !== db.root) db.root = path.trim();
      db.storage ||= {};
      const fresh = !db.storage[db.root]; // the demo folder counts as one with files
      if (fresh && db.root !== "~/src/orders-service") db.storage[db.root] = "local"; // always
      persist();
      return { ...wsState(), fresh: fresh && db.root !== "~/src/orders-service" };
    },
    // the preview's new window is a new tab on that folder (windows.js)
    async OpenNewWindow(folder) {
      const q = folder ? "?folder=" + encodeURIComponent(folder) : "?newwindow=1";
      window.open(location.pathname + q, "_blank");
      return { focused: false, name: folder ? folder.split("/").pop() : "" };
    },
    async ChooseFolder() {
      return "";
    },
    async SetStorage(mode) {
      if (mode !== "local")
        throw new Error("FlowWright keeps its working files in ~/.flowwright, never in your project");
      (db.storage ||= {})[db.root] = mode;
      persist();
      return wsState();
    },
    async PickFolder() {
      return wsState();
    },
    async Workspace() {
      return wsState();
    },
    async SpecKitInfo() {
      return skInfo();
    },
    async SpecProjects() {
      return mockProjects();
    },
    async SwitchSpecProject(name) {
      name = (name || "").trim();
      if (!Object.keys(db.files).some((f) => f.startsWith((name ? name + "/" : "") + ".specify/")))
        throw new Error(`${name || "the top folder"} has no Spec Kit project yet: set it up on Choose input`);
      selectProject(name);
      return wsState();
    },
    async SpecFolders() {
      const tops = new Set(
        Object.keys(db.files)
          .filter((f) => f.includes("/") && !f.startsWith("."))
          .map((f) => f.split("/")[0]),
      );
      const has = (d) => Object.keys(db.files).some((f) => f.startsWith((d ? d + "/" : "") + ".specify/"));
      const out = has("") ? [] : [{ name: ".", label: "this workspace's own folder", entries: tops.size }];
      for (const d of [...tops].sort())
        if (/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(d) && !has(d))
          out.push({
            name: d,
            label: d + "/",
            entries: Object.keys(db.files).filter((f) => f.startsWith(d + "/")).length,
          });
      return out;
    },
    async DownloadSpecKit(force) {
      if (force || !db.speckitAvailable) skDownload();
      return skInfo();
    },
    async InitSpecKit(project, integration) {
      if (!db.speckitAvailable) await skDownload();
      await wait(400);
      integration ||= "claude";
      project = (project || "").trim().replace(/^\/+|\/+$/g, "");
      project = project === "." ? "" : project || db.profile.specProject || "";
      if (project && !/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(project))
        throw new Error(
          `"${project}" is not a good project folder name: use letters, digits, - . _ (e.g. orders-service)`,
        );
      selectProject(project);
      const P = pd();
      const res = { version: "1.4.0", integration, created: [], updated: [], kept: [] };
      for (const f0 of [...SK_CORE, ...SK_STEPS.map((s) => `${skDir(integration)}/speckit-${s}/SKILL.md`)]) {
        const f = P + f0;
        if (f in db.files) {
          res.kept.push(f);
          continue;
        }
        db.files[f] = f.endsWith("constitution.md")
          ? "# [PROJECT_NAME] Constitution\n\n(Browser preview: the real file comes from the Spec Kit downloaded on your computer.)\n"
          : f.endsWith(".sh")
            ? "#!/usr/bin/env bash\n# Spec Kit script (preview)\n"
            : `# ${f.split("/").slice(-2).join("/")} (Spec Kit 1.4.0, preview)\n`;
        res.created.push(f);
      }
      const prev = db.files[P + ".specify/integration.json"]
        ? JSON.parse(db.files[P + ".specify/integration.json"])
        : { installed_integrations: [] };
      const inst = [...new Set([...(prev.installed_integrations || []), integration])];
      db.files[P + ".specify/integration.json"] = JSON.stringify(
        {
          version: "1.4.0",
          integration_state_schema: 1,
          installed_integrations: inst,
          integration,
          default_integration: integration,
        },
        null,
        2,
      );
      db.files[P + ".specify/init-options.json"] = JSON.stringify(
        { ai: integration, integration, script: "sh", speckit_version: "1.4.0" },
        null,
        2,
      );
      const context = writeAgentContext();
      persist();
      return { ...res, context, info: skInfo() };
    },
    async ExportProjectZip(withContext) {
      await wait(300);
      const P = pd(),
        skip = /(^|\/)(node_modules|target|build|dist|\.git)\//;
      let names = Object.keys(db.files).filter(
        (f) => (P ? f.startsWith(P) : !f.startsWith(".codegen/runs/")) && !skip.test(f),
      );
      if (P && withContext) {
        const sel = new Set([...db.profile.global, ...db.profile.project]);
        for (const l of libraries().filter((x) => sel.has(x.id)))
          names.push(
            ...Object.keys(db.files).filter((f) => f === l.path || (l.dir && f.startsWith(l.dir + "/"))),
          );
        names.push(
          ...Object.keys(db.files).filter((f) => f.startsWith(".codegen/rules/")),
          ...Object.values(db.profile.diagrams || {}).filter((f) => f in db.files),
        );
      }
      names = [...new Set(names)].sort();
      const enc = new TextEncoder(),
        entries = names.map((n) => ({ name: n, data: enc.encode(String(db.files[n])) }));
      const blob = new Blob([zipStore(entries)], { type: "application/zip" }),
        name =
          (db.profile.specProject || db.root.split("/").pop()) +
          "-" +
          new Date()
            .toISOString()
            .slice(0, 16)
            .replace(/[-:T]/g, "")
            .replace(/^(\d{8})/, "$1-") +
          ".zip";
      const a = document.createElement("a");
      a.href = URL.createObjectURL(blob);
      a.download = name;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 2000);
      return {
        path: name + " (browser download)",
        name,
        files: entries.length,
        bytes: entries.reduce((n, e) => n + e.data.length, 0),
        skipped: [],
      };
    },
    async SaveProfile(p) {
      db.profile = clone(p);
      persist();
    },
    async BuildRules(section, mode) {
      await wait(300);
      return mode === "bulk"
        ? "Bulk load: rewrote 2 file(s) in .codegen/rules."
        : "Incremental: 1 file(s) updated, 1 unchanged.";
    },
    async SaveRulesDoc(format, content) {
      const name = { md: "rules.md", html: "rules.html" }[format];
      if (!name) throw new Error(`unknown rules format "${format}" (want md or html)`);
      const rel = ".codegen/rules/" + name;
      db.files[rel] = content;
      persist();
      emit({
        type: "workspace.files",
        summary: "1 file(s) changed",
        changes: [{ path: rel, op: "modified" }],
      });
      return rel;
    },
    async RenderPlantUML() {
      // the desktop app runs PlantUML on this computer; the browser preview cannot
      throw new Error(
        "the browser preview cannot run PlantUML; the desktop app draws it with PlantUML on your computer",
      );
    },
    async ListFiles() {
      return Object.keys(db.files).sort();
    },
    async ReadFile(rel) {
      if (!(rel in db.files)) throw new Error(`open ${rel}: no such file or directory`);
      return db.files[rel];
    },
    async SetDiagram(kind, rel) {
      db.profile.diagrams ||= {};
      if (rel) db.profile.diagrams[kind] = rel;
      else delete db.profile.diagrams[kind];
      persist();
    },
    async PickDiagram() {
      return "";
    },
    async SaveTextFile() {
      return "";
    },
    async Compile() {
      const javaFiles = Object.keys(db.files).filter(
        (p) => p.endsWith(".java") && p.includes("/main/"),
      ).length;
      const lines = [
        "[INFO] Scanning for projects...",
        "[INFO] Building orders-service 0.1.0",
        "[INFO] --- compiler:3.13.0:compile (default-compile) ---",
        `[INFO] Compiling ${javaFiles} source files with javac [release 21]`,
        "[INFO] BUILD SUCCESS",
      ];
      emit({ type: "build.start", summary: "./mvnw -q -B compile" });
      for (const l of lines) {
        await wait(300);
        emit({ type: "build.line", summary: l });
      }
      emit({ type: "build.end", summary: "ok", ok: true });
      return { ok: true, command: "./mvnw -q -B compile", output: lines.join("\n") };
    },
    async Metrics() {
      return api.MetricsIn({});
    },
    // Metrics' return on investment: the rates (core.ValueSettings)
    async MetricsValue() {
      return { hourlyRate: 0, currency: "USD", premiumPrice: 0.04, usdRate: 1, ...(db.metricsValue || {}) };
    },
    async SaveMetricsValue(v) {
      const c = String(v.currency || "").toUpperCase();
      if (!/^[A-Z]{3}$/.test(c))
        throw new Error("give the currency as a three-letter code, such as USD, EUR or INR");
      if (v.hourlyRate < 0) throw new Error("the hourly rate must be between 0 and 100,000");
      db.metricsValue = { ...v, currency: c, usdRate: c === "USD" ? 1 : v.usdRate || 1 };
      return api.MetricsValue();
    },
    // what one run added to hours saved, and how (History)
    async RunHoursSaved(id) {
      const rows = await api.MetricsRows({});
      const r = [...rows].reverse().find((x) => x.runId === id);
      return r
        ? {
            found: true,
            ask: r.source === "ask",
            hours: r.hours,
            review: r.reviewHours,
            how: r.hoursHow,
            from: r.hoursFrom,
          }
        : { found: false };
    },
    // the window day by day (week by week past 62 days), as the Go side does
    // Activity › Metrics' rows: the ledger, plus (browser preview only) a
    // month of made-up use so the explorer has something to show
    async MetricsRowsPacked(r = {}) {
      return packRows(await this.MetricsRows(r), PACKED_COLS);
    },
    async MetricsRows(r = {}) {
      const from = r.from ? Date.parse(r.from) : -Infinity,
        to = r.to ? Date.parse(r.to) : Infinity;
      const done = {};
      const rows = [...db.ledger, ...demoUsage()]
        .sort((a, b) => a.at.localeCompare(b.at))
        .map((e) => {
          const source = sourceOf(e);
          let hours = 0,
            reviewHours = 0,
            hoursHow = "0 h: only flows, approved spec workflow steps and reported Ask AI answers count",
            hoursFrom = "";
          if (source === "ask") {
            const m = db.selfReports?.[e.run_id];
            hoursHow = m
              ? `${m} min = ${+(m / 60).toFixed(2)} h, as the person who asked reported it`
              : "0 h: not reported as saving time";
            if (m) [hours, hoursFrom] = [m / 60, "self"];
          } else if (source === "flows") {
            hours = (e.minutes_saved || 0) / 60;
            reviewHours = (e.review_minutes || 0) / 60;
            hoursHow = mockHoursHow(e);
            hoursFrom = e.minutes_from || "";
          } else if (source === "workflow") {
            const k = e.workspace + "|" + (e.workflow || "") + "|" + e.step;
            hoursHow =
              e.state === "done"
                ? cap(e.step) + " approved again: counted once, at its first approval"
                : "not approved: 0 h";
            if (e.state === "done" && !done[k]) {
              hours = done[k] = stepHrs()[e.step] || 0;
              hoursHow = `${cap(e.step)} approved for the first time: ${hours} h, from the spec workflow's table`;
              hoursFrom = "step";
            }
          }
          return {
            at: e.at,
            runId: e.run_id || "",
            reviewHours,
            hoursHow,
            hoursFrom,
            source,
            name: String(e.workflow || "default").replace(/^(flow|chat):/, ""),
            step: e.step,
            project: String(e.workspace || "")
              .split("/")
              .pop(),
            workspace: e.workspace,
            agent: e.agent || "claude",
            model: e.model || "",
            state: e.state,
            in: e.input_tokens || 0,
            out: e.output_tokens || 0,
            cached: e.cached_tokens || 0,
            cost: e.cost_usd || 0,
            premium: e.premium_requests || 0,
            calls: e.model_calls || 0,
            tools: e.tool_calls || 0,
            files: e.files_created || 0,
            hours,
            ms: e.duration_ms || 0,
          };
        });
      return rows.filter((x) => {
        const t = Date.parse(x.at);
        return t >= from && t < to;
      });
    },
    async MetricsIn(r = {}) {
      const from = r.from ? Date.parse(r.from) : -Infinity,
        to = r.to ? Date.parse(r.to) : Infinity;
      if (Number.isNaN(from) || Number.isNaN(to)) throw new Error("metrics: not a valid time");
      if (from >= to) throw new Error("metrics: the start time must be before the end time");
      const ledger = db.ledger.filter((e) => {
        const t = Date.parse(e.at);
        return t >= from && t < to;
      });
      const all = !r.from && !r.to;
      const flowMetrics = () => {
        // the ledger's flow runs, plus the preview's made-up month (as the rows)
        const inRange = (e) => Date.parse(e.at) >= from && Date.parse(e.at) < to;
        const fl = [...ledger, ...demoUsage().filter(inRange)].filter((e) =>
            String(e.workflow).startsWith("flow:"),
          ),
          top = {};
        const m = {
          executed: fl.length,
          completed: 0,
          failed: 0,
          stopped: 0,
          toolExecutions: 0,
          aiCalls: 0,
          hoursSaved: 0,
          hoursOwnerSet: 0,
          hoursEstimated: 0,
          hoursReview: 0,
          projectRuns: 0,
          projectHours: 0,
          usage: { input_tokens: 0, output_tokens: 0, cost_usd: 0, premium_requests: 0 },
          top: [],
        };
        for (const e of fl) {
          m[e.state === "done" ? "completed" : e.state === "stopped" ? "stopped" : "failed"]++;
          m.toolExecutions += e.tool_calls || 0;
          m.aiCalls += e.model_calls || 0;
          const h = (e.minutes_saved || 0) / 60;
          m.hoursSaved += h;
          if (e.minutes_from === "owner") m.hoursOwnerSet += h;
          m.hoursReview += (e.review_minutes || 0) / 60;
          if (e.minutes_from === "estimate") m.hoursEstimated += h;
          if (e.workspace === db.root) {
            m.projectRuns++;
            m.projectHours += h;
          }
          for (const k of ["input_tokens", "output_tokens", "cost_usd", "premium_requests"])
            m.usage[k] += e[k] || 0;
          const id = e.workflow.slice(5),
            t = (top[id] ||= {
              flow: id,
              runs: 0,
              completed: 0,
              tools: 0,
              hoursSaved: 0,
              costUsd: 0,
              premium: 0,
              last: e.at,
            });
          t.runs++;
          if (e.state === "done") t.completed++;
          t.tools += e.tool_calls || 0;
          t.hoursSaved += h;
          t.costUsd += e.cost_usd || 0;
          t.premium += e.premium_requests || 0;
          if (e.at >= t.last) {
            t.last = e.at;
            if (e.minutes_from)
              Object.assign(t, { minutesFrom: e.minutes_from, minutesEach: e.minutes_each });
          }
        }
        m.top = Object.values(top)
          .sort((a, b) => b.runs - a.runs)
          .slice(0, 8);
        return m;
      };
      const groups = {};
      for (const e of ledger) {
        if (sourceOf(e) !== "workflow") continue; // usage only, not workflow progress
        const g = (groups[e.workspace] ||= {
          name: e.workspace.split("/").pop(),
          at: e.at,
          approved: 0,
          steps: 6,
          files: 0,
          hours: 0,
          status: e.state,
          seen: {},
        });
        if (e.at >= g.at) {
          g.at = e.at;
          g.status = e.state;
        }
        g.files += e.files_created || 0;
        if (e.steps) {
          g.approved = e.state === "done" ? e.steps : e.steps;
          g.hours = e.state === "done" ? 32.5 : 7.5;
        } else if (e.state === "done" && !g.seen[e.step]) {
          g.seen[e.step] = 1;
          g.approved++;
          g.hours += stepHrs()[e.step];
        }
      }
      const recent = Object.values(groups)
        .map(({ seen, ...g }) => ({
          ...g,
          status: g.approved >= g.steps ? "done" : g.status === "done" ? "paused" : g.status,
        }))
        .sort((a, b) => b.at.localeCompare(a.at));
      const sum = (k) => ledger.reduce((a, e) => a + (e[k] || 0), 0);
      const mine = groups[db.root];
      const KEYS = ["input_tokens", "output_tokens", "cost_usd", "premium_requests", "model_calls"];
      const bySource = SOURCES.map(([source, label]) => {
        const es = ledger.filter((e) => sourceOf(e) === source);
        const tot = (list) =>
          Object.fromEntries(KEYS.map((k) => [k, list.reduce((a, e) => a + (e[k] || 0), 0)]));
        return {
          source,
          label,
          uses: es.length,
          failed: es.filter((e) => e.state && e.state !== "done").length,
          usage: tot(es),
          project: tot(es.filter((e) => e.workspace === db.root)),
        };
      });
      return {
        project: {
          filesCreated: mine?.files || 0,
          files: Object.keys(db.files).length,
          rules: db.profile.rules.length,
          hoursSaved: mine?.hours || 0,
          usage: {},
        },
        allTime: {
          timesUsed: (all ? 14 : 0) + recent.filter((r) => r.status === "done").length,
          hoursSaved: (all ? 63.5 : 0) + recent.reduce((a, r) => a + r.hours, 0),
          usage: {
            input_tokens: sum("input_tokens"),
            output_tokens: sum("output_tokens"),
            cost_usd: sum("cost_usd"),
            premium_requests: sum("premium_requests"),
            model_calls: sum("model_calls"),
          },
        },
        perStep: Object.entries(stepHrs()).map(([step, hours]) => ({ step, hours })),
        recent,
        flows: flowMetrics(),
        range: { from: r.from || "", to: r.to || "" },
        entries: ledger.length,
        bySource,
        ...overTime(ledger, r),
      };
    },
    async Workflow() {
      return clone(db.wf);
    },
    async SaveWorkflow(w) {
      for (const s of w.steps) {
        const d = db.wf.steps.find((x) => x.id === s.id);
        if (d)
          Object.assign(d, {
            input: s.input,
            instructions: s.instructions,
            options: s.options,
            feedback: s.feedback,
            gate: s.gate,
            retries: s.retries,
          });
      }
      db.wf.budget = w.budget;
      db.wf.model = (w.model || "").trim();
      db.wf.readModel = (w.readModel || "").trim();
      db.wf.context = w.context || {};
      persist();
    },
    async SwitchTrack(track) {
      if (live) throw new Error("finish or cancel the running step before switching");
      const now = MOCK_TRACKS[db.wf.id] ? db.wf.id : "feature";
      if (track !== "feature" && !MOCK_TRACKS[track]) throw new Error(`no track "${track}"`);
      if (track !== now) {
        (db.tracks ||= {})[now] = db.wf;
        db.wf = db.tracks[track] || (track === "feature" ? specKit() : trackWf(track));
        persist();
      }
      return clone(db.wf);
    },
    // core/suggesttrack.go, in short
    async SuggestTrack(text) {
      const low = " " + (text.toLowerCase().match(/[a-z0-9.+#-]+/g) || []).join(" ") + " ";
      const words = {
        bugfix: [
          "bug",
          "error",
          "fail",
          "fails",
          "failing",
          "crash",
          "crashes",
          "exception",
          "broken",
          "wrong",
          "500",
          "timeout",
          "not working",
          "times out",
        ],
        migrate: [
          "migrate",
          "migration",
          "move to",
          "port to",
          "switch to",
          "oracle",
          "postgres",
          "postgresql",
          "mysql",
          "aws",
          "azure",
          "kafka",
          "cloud",
          "monolith",
        ],
        modernize: [
          "upgrade",
          "modernize",
          "deprecated",
          "eol",
          "java 21",
          "java 17",
          "spring boot",
          ".net",
          "angular",
          "dependencies",
          "cve",
        ],
        refactor: [
          "refactor",
          "clean up",
          "restructure",
          "extract",
          "split",
          "simplify",
          "tech debt",
          "duplicate code",
        ],
        feature: ["new project", "from scratch", "new app", "greenfield"],
      };
      let best = "change",
        hits = [];
      for (const [t, ws] of Object.entries(words)) {
        const h = ws.filter((w) => low.includes(" " + w + " "));
        if (h.length > hits.length) (best = t), (hits = h);
      }
      const step = best === "feature" ? "specify" : trackWf(best).steps.find((x) => !x.input).id;
      return {
        track: best,
        name: best === "feature" ? "New feature" : MOCK_TRACKS[best][0],
        why: hits.length
          ? "it mentions " +
            hits
              .slice(0, 3)
              .map((w) => `“${w}”`)
              .join(", ")
          : "nothing points to a bug, an upgrade, a migration or a refactoring",
        step,
      };
    },
    async SavePlaybook(folder, name) {
      const slug = name
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, "-")
        .replace(/^-|-$/g, "");
      if ((db.libs || []).some((l) => l.name === slug))
        throw new Error(`there is already a skill called ${slug}: give the playbook another name`);
      (db.libs ||= []).push({
        name: slug,
        kind: "skill",
        source: "project",
        path: `.codegen/skills/project/${slug}/SKILL.md`,
        desc: "Playbook",
      });
      persist();
      return slug;
    },
    async SetAutopilot(on) {
      db.wf.autopilot = !!on;
      persist();
      emit({ type: "workflow.changed" });
      return clone(db.wf);
    },
    // a sample record (core/changereport.go): the work under way, or a bug
    async TrackWork(folder) {
      if (!MOCK_TRACKS[db.wf.id])
        throw new Error("the Spec workflow has no work folders: pick a kind of work for an existing project");
      const bug = db.wf.id === "bugfix";
      const kind = bug ? "bugs" : "changes";
      const all = bug
        ? ["002-free-order-total", "001-login-timeout"]
        : ["004-store-credit", "003-csv-export", "002-audit-log", "001-rename-tiers"];
      const name = (folder || all[0]).replace(/^\d+-/, "");
      const num = (folder || all[0]).slice(0, 3);
      const f = `${kind}/${folder || all[0]}`;
      const doc = (n, title, markdown) => ({ name: n, title, path: `${f}/${n}`, markdown });
      const done = db.wf.steps.filter((x) => x.status === "done").map((x) => x.id);
      const docs = bug
        ? [
            doc(
              "report.md",
              "Bug report",
              "# Report\n\nA 100% discount code gives a total of -0.01.\n\n**Expected:** When a 100% discount applies, the system shall charge 0.00.",
            ),
            doc(
              "repro.md",
              "Reproduction",
              "# Reproduction\n\n`OrderTotalTest::discountOf100PercentGivesAFreeOrder` fails: expected `0.00`, got `-0.01`.",
            ),
            doc(
              "cause.md",
              "Root cause",
              "# Root cause\n\n`pricing/total.go:88` rounds each line before subtracting the discount.",
            ),
          ]
        : [
            doc(
              "change.md",
              "The change",
              "# Pay with store credit\n\n## Requirements\n\n- **ADD CH-001** When a customer has store credit, the system shall offer it at checkout.\n- **CHANGE EX-014** When an order is paid, the system shall record each payment method and amount.\n- **KEEP EX-012** The system shall never charge more than the order total.",
            ),
            doc(
              "plan.md",
              "Plan",
              "# Plan\n\n| File | Why |\n|---|---|\n| `checkout/pay.go` | split the payment |\n| `wallet/credit.go` | reserve and release credit |\n\nRollback: feature flag `store_credit`.",
            ),
            doc(
              "tasks.md",
              "Tasks",
              "# Tasks\n\n- [x] T1 Pin EX-012 with a test\n- [ ] T2 Reserve credit (CH-001)\n- [ ] T3 Record split payments (EX-014)",
            ),
          ];
      const verdict = done.includes("verify") || done.includes("check") ? (bug ? "FIXED" : "VERIFIED") : "";
      if (verdict) docs.push(doc("verify.md", "Verdict", `# Verify\n\nAll 412 tests pass.\n\n${verdict}`));
      const impact = bug
        ? null
        : {
            requirements: [
              {
                id: "CH-001",
                kind: "ADD",
                text: "When a customer has store credit, the system shall offer it at checkout.",
                files: ["checkout/pay.go", "wallet/credit.go"],
                tests: [],
              },
              {
                id: "EX-014",
                kind: "CHANGE",
                text: "When an order is paid, the system shall record each payment method and amount.",
                files: ["checkout/pay.go", "orders/payment.go"],
                tests: ["orders/payment_test.go::TestRecordPayment"],
              },
              {
                id: "EX-031",
                kind: "REMOVE",
                text: "The system shall reject gift cards at checkout.",
                files: ["checkout/giftcard.go"],
                tests: ["checkout/giftcard_test.go::TestRejectGiftCard"],
              },
              {
                id: "EX-012",
                kind: "KEEP",
                text: "The system shall never charge more than the order total.",
                files: ["checkout/pay.go"],
                tests: ["checkout/pay_test.go::TestNeverOvercharge"],
              },
              {
                id: "EX-019",
                kind: "KEEP",
                text: "When a payment fails, the system shall release every reservation.",
                files: ["wallet/credit.go"],
                tests: [],
              },
              {
                id: "EX-022",
                kind: "KEEP",
                text: "When an order is refunded, the system shall refund each payment method its share.",
                files: ["orders/refund.go"],
                tests: [],
              },
            ],
            files: [
              { path: "checkout/pay.go", why: "split one payment into credit and card", risk: "high" },
              { path: "wallet/credit.go", why: "reserve and release credit", risk: "medium" },
              { path: "orders/payment.go", why: "store several payments per order", risk: "medium" },
              { path: "checkout/giftcard.go", why: "the gift card rule goes", risk: "low" },
            ],
          };
      const slices =
        db.wf.id === "modernize" || db.wf.id === "migrate"
          ? [
              {
                n: 1,
                name: "Build",
                detail: "Gradle 8 and the Java 21 toolchain",
                done: true,
                check: "verify-S1.md",
                verdict: "VERIFIED",
                passed: true,
                capability: "C1 Runs on Java 21",
                commit: "a41c9e0",
              },
              {
                n: 2,
                name: "Persistence",
                detail: "javax.persistence to jakarta.persistence",
                done: true,
                check: "verify-S2.md",
                verdict: "VERIFIED",
                passed: true,
                capability: "C2 Jakarta persistence",
                commit: "7d02b5f",
              },
              {
                n: 3,
                name: "Security",
                detail: "Spring Security 6 configuration",
                done: true,
                check: "verify-S3.md",
                verdict: "NOT VERIFIED",
                passed: false,
                capability: "C3 Spring Boot 3 web",
              },
              {
                n: 4,
                name: "Web layer",
                detail: "controllers and validation",
                done: false,
                capability: "C3 Spring Boot 3 web",
              },
              {
                n: 5,
                name: "Batch jobs",
                detail: "Spring Batch 5",
                done: false,
                capability: "C3 Spring Boot 3 web",
              },
            ]
          : undefined;
      return {
        slices,
        track: db.wf.id,
        name: name.replace(/-/g, " ").replace(/^./, (c) => c.toUpperCase()) + ` (${num})`,
        folder: f,
        all,
        closed: !!folder && folder !== all[0],
        verdict,
        passed: !!verdict,
        docs,
        impact,
        untested: impact ? impact.requirements.filter((r) => r.kind === "KEEP" && !r.tests.length).length : 0,
        baseline: {
          path: "baseline",
          exists: !bug,
          commit: "9c35825a1b",
          current: true,
          requirements: 64,
          kb: bug ? "" : "baseline",
        },
      };
    },
    async ExportChangeReport(folder, to) {
      const w = await this.TrackWork(folder);
      const path = `${w.folder}/change-report.${to || "md"}`;
      (db.files ||= {})[path] = "# " + w.name + "\n\n(the change report)";
      persist();
      return path;
    },
    // Code changes (core/codechanges.go): a sample of what a piece of work
    // changed, and one file before and after
    async CodeChanges(folder, commit) {
      if (commit)
        return {
          git: true,
          from: commit + "^",
          since: "commit",
          commit,
          files: [
            { path: "checkout/pay.go", status: "modified", added: 9, removed: 4 },
            { path: "checkout/pay_test.go", status: "modified", added: 22, removed: 0 },
          ],
        };
      return {
        git: true,
        from: "9c35825a1b7e",
        since: "start",
        files: [
          { path: "checkout/pay.go", status: "modified", added: 18, removed: 6 },
          { path: "wallet/credit.go", status: "added", added: 41, removed: 0 },
          { path: "checkout/pay_test.go", status: "modified", added: 22, removed: 0 },
          { path: "checkout/giftcard.go", status: "deleted", added: 0, removed: 27 },
          { path: "orders/payment.go", from: "orders/pay.go", status: "renamed", added: 3, removed: 2 },
          { path: "README.md", status: "modified", added: 1, removed: 1, before: true },
        ],
      };
    },
    async FileCompare(folder, path) {
      const before = [
        "package checkout",
        "",
        'import "errors"',
        "",
        "// Pay charges the order to its payment method.",
        "func Pay(o Order) (Receipt, error) {",
        "\tif o.Total <= 0 {",
        '\t\treturn Receipt{}, errors.New("nothing to pay")',
        "\t}",
        '\tif o.GiftCard != "" {',
        "\t\treturn Receipt{}, ErrGiftCard",
        "\t}",
        "\treturn charge(o.Method, o.Total)",
        "}",
        "",
        ...Array.from({ length: 14 }, (_, i) => `// helper ${i + 1}: unchanged`),
        "func charge(m Method, cents int64) (Receipt, error) {",
        "\treturn m.Charge(cents)",
        "}",
      ];
      const after = [
        ...before.slice(0, 4),
        "// Pay charges the order: store credit first, then its payment method.",
        "func Pay(o Order, w Wallet) (Receipt, error) {",
        ...before.slice(6, 9),
        "\tcredit := min(w.Credit(o.Customer), o.Total)",
        "\tif credit > 0 {",
        "\t\tif err := w.Use(o.Customer, credit); err != nil {",
        "\t\t\treturn Receipt{}, err",
        "\t\t}",
        "\t}",
        "\treturn charge(o.Method, o.Total-credit)",
        "}",
        ...before.slice(14),
      ];
      // the same rows the Go side makes: git's diff, a removal then additions paired
      const ops = [];
      let i = 0;
      let j = 0;
      while (i < before.length || j < after.length) {
        if (i < before.length && j < after.length && before[i] === after[j]) {
          ops.push({ op: "same", left: before[i++], right: after[j++] });
          continue;
        }
        const k = after.indexOf(before[i], j);
        const m = before.indexOf(after[j], i);
        if (i < before.length && (k < 0 || (m >= 0 && m - i <= k - j)))
          ops.push({ op: "del", left: before[i++] });
        else ops.push({ op: "add", right: after[j++] });
      }
      const rows = [];
      let l = 0;
      let r = 0;
      for (let n = 0; n < ops.length; ) {
        if (ops[n].op === "same") {
          rows.push({ ...ops[n], l: ++l, r: ++r });
          n++;
          continue;
        }
        const dels = [];
        const adds = [];
        while (n < ops.length && ops[n].op === "del") dels.push(ops[n++].left);
        while (n < ops.length && ops[n].op === "add") adds.push(ops[n++].right);
        for (let k = 0; k < Math.max(dels.length, adds.length); k++) {
          if (k < dels.length && k < adds.length)
            rows.push({ op: "chg", left: dels[k], right: adds[k], l: ++l, r: ++r });
          else if (k < dels.length) rows.push({ op: "del", left: dels[k], l: ++l });
          else rows.push({ op: "add", right: adds[k], r: ++r });
        }
      }
      return { path, rows };
    },
    async NextSlice() {
      const i = db.wf.steps.findIndex((x) => x.id === "slice");
      if (i < 0) throw new Error("this workflow is not done in slices");
      db.wf.steps.slice(i).forEach((x) => ((x.status = "pending"), (x.feedback = "")));
      persist();
      emit({ type: "workflow.changed" });
    },
    async ResetWorkflow() {
      if (live) throw new Error("a step is still running");
      db.wf.steps.forEach((s) => (s.status = "pending"));
      if (MOCK_TRACKS[db.wf.id])
        db.wf.steps.forEach((s) => {
          s.feedback = "";
          s.input = trackWf(db.wf.id).steps.find((x) => x.id === s.id)?.input || "";
        });
      persist();
      emit({ type: "workflow.changed" });
    },
    async Compose(id, fb) {
      return compose(
        db.wf.steps.find((s) => s.id === id),
        fb,
      );
    },
    async RunPrompt(prompt, o = {}) {
      if (!prompt?.trim()) throw new Error("type a prompt first");
      if (live) throw new Error("another step is still running or waiting for approval");
      const asked = o.ask || prompt.trim(),
        ctxText = o.parents?.length ? contextFor(o.parents) : "";
      const meta = {
        ask: asked,
        runTitle: o.title || asked.split("\n")[0].slice(0, 100),
        parents: o.parents || [],
        job: o.job || "",
      };
      const startRun0 = startRun;
      // the conversation this run is in: the one it continues, or its own
      const parentConv = o.parents?.length ? runConv[o.parents[0]] || o.parents[0] : "";
      curPolicy = { conv: parentConv, mode: o.permissions || "reads", web: o.web !== false };
      const pol = curPolicy;
      const startRunP = async (st) => {
        const id = await startRun0({ ...st, ...meta, rawPrompt: ctxText + (st.rawPrompt || "") });
        runConv[id] = pol.conv ||= id;
        return id;
      };
      const q = prompt.trim(),
        req = (q.match(/\nRequest: (.*)/) || [])[1] || o.ask || q,
        short = req.length > 80 ? req.slice(0, 80) + "…" : req;
      const vague = /IF IT IS NOT CLEAR/.test(q) && /\b(report|the numbers|summary|status)\b/i.test(asked);
      if (/ask_user|ask me/i.test(asked) || vague) {
        // the agent asks you multiple-choice questions (ask_user); on
        // Flows › Start, a vague request is clarified first
        const id = "q" + Date.now();
        const clarify = [
          {
            id: "which",
            question: "Which report do you mean?",
            options: ["Failed orders", "Daily sales", "Stock levels"],
            recommended: ["Failed orders"],
            why: "The orders knowledge base mentions failed orders most.",
            allowOther: true,
          },
          {
            id: "period",
            question: "For which period?",
            options: ["Today", "Last 7 days", "This month"],
            recommended: ["Last 7 days"],
            allowOther: true,
          },
          {
            id: "fields",
            question: "What should it show?",
            options: ["Counts", "Order ids", "Reasons", "Totals"],
            multiple: true,
            recommended: ["Counts", "Reasons"],
          },
        ];
        const questions = vague
          ? clarify
          : [
              {
                id: "scope",
                question: "What should the refactor cover?",
                options: ["Only the billing module", "Billing and invoices", "The whole order service"],
                recommended: ["Only the billing module"],
                why: "Smallest change that fixes the bug; the rest can follow.",
              },
              {
                id: "tests",
                question: "Which tests should I run afterwards?",
                options: ["Unit tests", "Integration tests", "Contract tests"],
                multiple: true,
                recommended: ["Unit tests", "Integration tests"],
              },
              {
                id: "branch",
                question: "Branch name?",
                options: ["fix/billing-rounding", "refactor/billing"],
                recommended: ["fix/billing-rounding"],
                allowOther: true,
              },
            ];
        pendingQs[id] = {
          id,
          title: vague ? "A few things are not clear" : "Before I refactor billing",
          intro: vague
            ? "“" + short + "” could mean several things; the knowledge base does not settle it."
            : "Three quick decisions; the recommendations are chosen already.",
          questions,
          deadline: new Date(Date.now() + 900000).toISOString(),
        };
        setTimeout(() => emit({ type: "question.request", ...pendingQs[id] }), 300);
      }
      // Flows › Start › Save as knowledge: the condensed notes, or a change to them
      if (
        /^Condense this conversation into notes for a knowledge base/.test(q) ||
        /^Here are the knowledge-base notes as they are now:/.test(q)
      ) {
        const was =
          q.match(/as they are now:\n\n([\s\S]*)\n\nChange them as asked: ([\s\S]*?)\n\nKeep the rest/) || [];
        const notes = was[1]
          ? was[1] + `\n\n> Changed as asked: ${was[2]}`
          : "# Failed orders last week\n\nWhy orders failed last week and how to find them again, for the support and operations teams.\n\n## Business context\n\nAn order *fails* when payment is declined or the warehouse rejects it. Support follows up on failed orders within one working day; operations reviews the reasons every Monday.\n\n## What we found\n\n- 42 orders failed in the 7 days to Sunday, 31 of them for declined payments.\n- Declines doubled on Thursday, when the card provider had an outage.\n\n## How to get it\n\nCounts by reason, for the last 7 days (`orders.status`, `orders.fail_reason`, `orders.created_at`):\n\n```sql\nSELECT fail_reason, COUNT(*) AS orders\nFROM orders\nWHERE status = 'FAILED'\n  AND created_at >= CURRENT_DATE - INTERVAL '7 days'\nGROUP BY fail_reason\nORDER BY orders DESC;\n```\n\n## Caveats and open questions\n\n- Orders retried by the customer appear twice.\n- Does the warehouse log rejections with the same reason codes?";
        return startRunP({
          id: "playground",
          title: "Playground",
          input: q,
          rawPrompt: q,
          gate: false,
          status: "pending",
          lastRun: "",
          script: [["say", notes]],
        });
      }
      if (/^Help me improve the FlowWright tool "/.test(q)) {
        const js = (q.match(/```json\n([\s\S]*?)\n```/) || [])[1];
        let d = {};
        try {
          d = JSON.parse(js);
        } catch {
          /* no tool in the prompt */
        }
        const c = d.lang === "Bash" ? "#" : "//";
        const want = (q.split("## What I want\n")[1] || "").trim();
        const rev = {
          name: d.name,
          desc: d.desc,
          lang: d.lang,
          command: d.command,
          script: (d.script || "") + `\n${c} reads paths with spaces: arguments passed as an array`,
          params: d.params,
          secrets: d.secrets,
          deps: d.deps,
          why: "The path was split at a space; it is now passed as one argument.",
        };
        return startRunP({
          id: "playground",
          title: "Playground",
          input: q,
          rawPrompt: q,
          gate: false,
          status: "pending",
          lastRun: "",
          script: [
            ["Read", d.scriptPath || "package.json"],
            [
              "say",
              `I read the tool and its last test. You asked: “${want.split("\n")[0]}”.\n\nThe cause: the script splits the path argument at spaces. I pass it as one argument now.\n\n\`\`\`json\n${JSON.stringify(rev, null, 2)}\n\`\`\`\n\n(Browser preview: the desktop app runs the real agent.)`,
            ],
          ],
        });
      }
      if (
        /^You are helping in FlowWright's file browser/.test(q) &&
        /packages|dependenc|build errors|Compile the project/i.test(req)
      ) {
        const pk = /packages|dependenc/i.test(req);
        return startRunP({
          id: "playground",
          title: "Playground",
          input: q,
          rawPrompt: q,
          gate: false,
          status: "pending",
          lastRun: "",
          script: [
            ["Read", "pom.xml"],
            ...(pk
              ? [["Bash", "./mvnw -q -B dependency:resolve"]]
              : [["Read", "src/main/java/com/acme/orders/domain/OrderStatus.java"]]),
            ["Bash", "./mvnw -q -B compile"],
            [
              "say",
              pk
                ? "All dependencies in pom.xml resolve through the configured registry; nothing was missing.\n\n• Checked imports against pom.xml: spring-boot-starter-web, spring-kafka and postgresql are declared with pinned versions.\n• `./mvnw -q -B dependency:resolve` downloaded 0 new artifacts.\n• `./mvnw -q -B compile` succeeds.\n\n(Browser preview: the desktop app lets the real agent edit pom.xml and run the build.)"
                : "The project compiles.\n\n• src/main/java/com/acme/orders/domain/OrderStatus.java:1 needed no changes.\n• `./mvnw -q -B compile` → BUILD SUCCESS.\n\n(Browser preview: the desktop app lets the real agent fix the code and rebuild.)",
            ],
          ],
        });
      }
      const script = [
        ["Read", "specs/001-orders/spec.md"],
        ["Read", "src/main/java/com/acme/orders/domain/OrderStatus.java"],
      ];
      if (o.tools && /dto|openapi|generat/i.test(q)) script.push(["ext", "gen-dto"]);
      if (/chart|graph|plot/i.test(req)) {
        // charts: drawn, then named without their extension (as AIs do)
        script.push([
          "chart",
          ["regional-sales", "Q2 sales by region", ["EU", "US", "APAC", "LATAM"], [420, 380, 260, 140]],
        ]);
        script.push([
          "chart",
          ["monthly-orders", "Orders per month", ["Jan", "Feb", "Mar", "Apr"], [120, 150, 135, 190]],
        ]);
        script.push([
          "say",
          "I made **two example charts** with made-up data:\n\n- **Bar chart:** Q2 sales across **four regions**.\n- **Monthly orders:** January to April.\n\nSaved outputs:\n\n- `out/charts/regional-sales`\n- `out/charts/monthly-orders`",
        ]);
        return startRunP({
          id: "playground",
          title: "Playground",
          input: q,
          rawPrompt: q,
          gate: false,
          script,
          status: "pending",
          lastRun: "",
        });
      }
      if (/web|fetch|url|http|install|setup|set up/i.test(req))
        script.push(["WebFetch", "https://docs.example.com/install"]);
      script.push([
        "say",
        `Here is what I found for “${short}”:\n\n• The project is an **orders service** (**Java 21**, Maven) laid out hexagonally: domain, application, ports.\n• The spec in **specs/001-orders/spec.md** covers placing an order and **rejecting it when stock is missing**.\n• OrderStatus has **three states**: NEW, PLACED and REJECTED.\n\nThis is the browser preview's scripted agent; the desktop app sends your prompt to ${agent === "copilot" ? "the Copilot CLI" : "Claude Code"}.`,
      ]);
      if (o.parents?.length)
        script.unshift(["Read", resultsDir(o.parents[o.parents.length - 1]) + "/answer.md"]);
      return startRunP({
        id: "playground",
        title: "Playground",
        input: q,
        rawPrompt: q,
        gate: false,
        script,
        status: "pending",
        lastRun: "",
      });
    },
    async RunStep(id) {
      const i = db.wf.steps.findIndex((s) => s.id === id),
        st = db.wf.steps[i];
      if (!st) throw new Error(`no step "${id}"`);
      if (live) throw new Error("another step is still running or waiting for approval");
      if (i > 0 && db.wf.steps[i - 1].status !== "done")
        throw new Error(`cannot run ${st.title}: ${db.wf.steps[i - 1].title} is not approved yet`);
      if (st.cmd.startsWith("/speckit") && !skInfo().initialized)
        throw new Error(
          "this project is not set up for Spec Kit yet: use Set up Spec Kit on Choose input first",
        );
      writeAgentContext();
      if (!st.input.trim()) throw new Error(`cannot run ${st.title}: inputs are missing`);
      // core buildcheck.go: code-changing track steps wait for a passing check
      const gated = [
        "/flowwright.reproduce",
        "/flowwright.characterize",
        "/flowwright.fix",
        "/flowwright.implement-change",
        "/flowwright.slice",
      ];
      if (gated.includes(st.cmd) && !db.build?.last?.ok && !db.build?.skip)
        throw new Error(
          `cannot run ${st.title} yet: the project's build check ${db.build?.last ? "failed" : "has not run yet"}: run it on the step (Build check), or go ahead without a working build`,
        );
      return startRun(st);
    },
    // the lead persona of each existing-project step (core trackpersonas.go)
    async TrackLeads() {
      if (db.wf.id?.startsWith("speckit")) return {};
      const out = {};
      for (const s of db.wf.steps) {
        const id = TRACK_LEADS[s.cmd.replace("/flowwright.", "")];
        const p = id && hnPersonas().find((x) => x.id === id);
        if (p) out[s.id] = { id, name: p.name, version: p.version, knowledge: hnKBUses(p) };
      }
      return out;
    },
    // the baseline's index of the code (core codemap.go)
    async CodeMap() {
      await wait(60);
      return mockCodeMap(db);
    },
    async FixCodeMap() {
      const st = db.wf.steps.find((s) => s.id === "discover");
      if (!st)
        throw new Error("this workflow has no Discover step: open Change, Refactor, Modernize or Migrate");
      if (!mockCodeMap(db).problems.length) throw new Error("the code map has no problems to fix");
      db.codeMapFixed = true;
      return this.RunStep("discover");
    },
    // the project's build check (core buildcheck.go): the demo is a Node
    // and Python project with Python missing; its tests fail once
    async BuildCheck() {
      await wait(40);
      const b = (db.build ||= { runs: 0 });
      const py = !!b.pythonInstalled;
      return clone({
        project: "",
        os: "darwin",
        stacks: [
          { id: "node", name: "Node.js", file: "package.json" },
          { id: "python", name: "Python", file: "requirements.txt" },
        ],
        tools: [
          {
            id: "node",
            name: "Node.js",
            for: "Node.js",
            need: "18",
            needWhy: "package.json engines",
            found: true,
            version: "20.11.1",
            ok: true,
            link: "https://nodejs.org/en/download",
          },
          { id: "npm", name: "npm", for: "Node.js", found: true, version: "10.2.4", ok: true },
          py
            ? {
                id: "python",
                name: "Python",
                for: "Python",
                need: "3.11",
                needWhy: ".python-version",
                found: true,
                version: "3.12.1",
                ok: true,
              }
            : {
                id: "python",
                name: "Python",
                for: "Python",
                need: "3.11",
                needWhy: ".python-version",
                found: false,
                ok: false,
                problem: "not installed (no `python3` on the PATH)",
                install: [{ label: "Homebrew", command: "brew install python" }],
                link: "https://www.python.org/downloads/",
              },
        ],
        commands: b.commands || [
          {
            id: "deps",
            label: "Install dependencies",
            command: "npm ci && python3 -m venv .venv && .venv/bin/python -m pip install -r requirements.txt",
          },
          { id: "build", label: "Build", command: "npm run build && .venv/bin/python -m compileall -q ." },
          { id: "test", label: "Test", command: "npm test && .venv/bin/python -m pytest" },
        ],
        edited: !!b.commands,
        ready: py,
        running: b.running || "",
        last: b.last || null,
        skip: b.skip || null,
      });
    },
    async SaveBuildCommands(cmds) {
      db.build ||= { runs: 0 };
      db.build.commands = (cmds || []).filter((c) => c.command?.trim()).length ? cmds : null;
      return this.BuildCheck();
    },
    async RunBuildCheck() {
      const b = (db.build ||= { runs: 0 });
      if (b.running) throw new Error("the build check is running already");
      const c = await this.BuildCheck();
      b.pythonInstalled = true; // the demo: as if it was installed meanwhile
      b.runs++;
      const results = [];
      const at = now();
      (async () => {
        for (const x of c.commands) {
          b.running = x.label;
          emit({ type: "buildcheck.changed", summary: x.label });
          await wait(700);
          const fail = x.id === "test" && b.runs === 1;
          results.push({
            id: x.id,
            command: x.command,
            exit: fail ? 1 : 0,
            seconds: 0.7 + Math.random() * 3,
            ok: !fail,
            output: fail
              ? "FAILED tests/test_discounts.py::test_staff_code - AssertionError: 0.75 != 0.8\n1 failed, 23 passed in 0.41s"
              : "ok",
          });
          if (fail) break;
        }
        b.running = "";
        b.last = { at, by: "you", results, ok: results.every((r) => r.ok) };
        if (b.last.ok) b.skip = null;
        persist();
        emit({ type: "buildcheck.changed", summary: "done" });
      })();
      return { ...c, running: c.commands[0]?.label || "" };
    },
    async SkipBuildCheck(why) {
      if (!why?.trim()) throw new Error("say why the steps may go ahead without a working build");
      (db.build ||= { runs: 0 }).skip = { at: now(), by: "you", why };
      persist();
      return this.BuildCheck();
    },
    // chats about a piece of Spec workflow work (core workrecord.go) and
    // the revisions they propose (core revisions.go): one waits in the demo
    async Works() {
      await wait(40);
      return [
        {
          ref: "changes/001-store-credit",
          kind: "change",
          title: "Store credit (001)",
          track: "Change existing code",
          current: true,
        },
        {
          ref: "bugs/001-zero-total",
          kind: "bug",
          title: "Zero total (001)",
          track: "Fix a bug",
          closed: true,
          verdict: "FIXED",
        },
        { ref: "baseline", kind: "baseline", title: "The project as it is (baseline)" },
      ];
    },
    async Revisions(work) {
      await wait(40);
      db.revisions ||= [
        {
          id: "rev-demo1",
          at: new Date().toISOString(),
          work: "baseline",
          kind: "baseline",
          doc: "baseline/glossary.md",
          reason: "Support also calls a reservation an allocation; add it so the AI finds it by either word",
          run: "run-chat-demo",
          before: MOCK_BASE["baseline/glossary.md"],
          after: MOCK_BASE["baseline/glossary.md"].replace("| hold |", "| hold, allocation |"),
          state: "pending",
        },
      ];
      return db.revisions.filter((r) => !work || r.work === work);
    },
    async ApplyRevision(id) {
      const r = (db.revisions || []).find((x) => x.id === id);
      if (!r || r.state !== "pending") throw new Error("no pending revision " + id);
      Object.assign(r, { state: "applied", by: "you", when: new Date().toISOString(), later: ["index.md"] });
      return r;
    },
    async DeclineRevision(id) {
      const r = (db.revisions || []).find((x) => x.id === id);
      if (!r || r.state !== "pending") throw new Error("no pending revision " + id);
      Object.assign(r, { state: "declined", by: "you", when: new Date().toISOString() });
      return r;
    },
    // open questions of a track step (core openquestions.go): the demo's
    // questions once the step has run, until they are answered
    async OpenQuestionsOf(id) {
      const st = db.wf.steps.find((s) => s.id === id);
      const asks = st && DEMO_QUESTIONS[st.cmd];
      if (!asks || !["paused", "done"].includes(st.status)) return { questions: [] };
      db.openQ ||= {};
      db.openQ[id] ??= [...asks.questions];
      return { doc: asks.doc, questions: db.openQ[id] };
    },
    async AnswerOpenQuestions(id, answers) {
      const done = (answers || []).filter((a) => (a.answer || "").trim()).map((a) => a.question);
      if (!done.length) throw new Error("write an answer to at least one question");
      const st = db.wf.steps.find((s) => s.id === id);
      db.openQ[id] = (db.openQ[id] || []).filter((q) => !done.includes(q));
      const fb =
        "The person answered open questions:\n" +
        answers.map((a) => `${a.question}\n   Answer: ${a.answer}`).join("\n");
      if (st.status === "paused" && live?.waiter) {
        await this.Decide(st.lastRun, "changes", fb);
        return st.lastRun;
      }
      return this.RunStep(id);
    },
    async Decide(runId, kind, feedback, by) {
      if (!live || live.id !== runId || !live.waiter)
        throw new Error(`run ${runId} is not waiting for approval`);
      // the harness (core harness.go): a named approver only; recorded first
      const step = db.wf.steps.find((x) => x.lastRun === runId)?.id;
      if (step && db.wf.id?.startsWith("speckit")) hnDecide(step, kind, feedback, by, runId);
      const w = live.waiter;
      live.waiter = null;
      w({ kind, feedback });
    },
    // an instruction for the running step's agent (core Run.Steer)
    async SteerRun(runId, text) {
      if (!live || live.id !== runId || live.waiter)
        throw new Error("the step is not running: instructions can be given only while the agent works");
      if (!String(text || "").trim()) throw new Error("write the instruction first");
    },
    // the slices of the change under way (core slices.go): none here
    // Run all slices (core/sliceloop.go): only the switch here
    async RunAllSlices() {
      db.wf.sliceLoop = true;
      persist();
      emit({ type: "workflow.changed" });
      return clone(db.wf);
    },
    async SetSliceAside() {
      return { slices: [], done: 0, passed: 0, left: 0 };
    },
    async StopSliceLoop() {
      db.wf.sliceLoop = false;
      persist();
      emit({ type: "workflow.changed" });
      return clone(db.wf);
    },
    async SliceProgress() {
      return { slices: [], done: 0, passed: 0, left: 0 };
    },
    async CancelRun(runId) {
      if (!live || live.id !== runId) throw new Error(`run ${runId} is not live`);
      live.cancelled = true;
      if (live.waiter) {
        const w = live.waiter;
        live.waiter = null;
        w({ kind: "cancel" });
      }
    },
    async Live() {
      return live ? { id: live.id } : null;
    },
    // housekeeping: archive, groups, auto-archive, tool tags
    async ArchiveRuns(ids, archived) {
      let n = 0;
      for (const r of db.runs)
        if (ids.includes(r.id) && !(archived && r.state === "running")) {
          r.archived = archived;
          r.archivedAt = archived ? now() : undefined;
          n++;
        }
      persist();
      return n;
    },
    async GroupRuns(ids, group) {
      if (String(group).length > 80) throw new Error("a group name is at most 80 characters");
      for (const r of db.runs) if (ids.includes(r.id)) r.group = String(group || "").trim();
      persist();
    },
    async RunGroups() {
      return [...new Set(db.runs.map((r) => r.group).filter(Boolean))].sort();
    },
    async Housekeeping() {
      return clone((db.housekeeping ||= { playgroundDays: 0, historyDays: 0 }));
    },
    async SaveHousekeeping(h) {
      const pd = +h.playgroundDays || 0,
        hd = +h.historyDays || 0,
        rd = +h.resultsDays || 0;
      if (pd < 0 || hd < 0 || rd < 0 || pd > 3650 || hd > 3650 || rd > 3650)
        throw new Error("days must be between 0 (never) and 3650");
      let n = 0;
      const t = Date.now();
      for (const r of db.runs) {
        if (r.archived || ["running", "paused", "review", "scheduled"].includes(r.state)) continue;
        const days = r.step === "playground" || r.kind === "playground" ? pd : hd;
        if (days > 0 && t - Date.parse(r.ended || r.started) >= days * 864e5) {
          r.archived = true;
          r.archivedAt = now();
          n++;
        }
      }
      // results folders: the demo has none on disk to delete
      db.housekeeping = {
        playgroundDays: pd,
        historyDays: hd,
        resultsDays: rd,
        lastRun: now(),
        lastArchived: n,
      };
      persist();
      return clone(db.housekeeping);
    },
    async ToolTags() {
      return clone((db.toolTags ||= {}));
    },
    // connectors (core connectors.go): a tool with its configuration fixed
    // and the parameters the AI decides per call
    // Spec workflow › Requirements (core specindex.go): a sample feature,
    // its requirements with the EARS check worked out ahead of time
    async SpecRequirements(feature) {
      if (db.specReq?.v !== 3) db.specReq = mockSpecReport(); // saved by an older preview
      const r = db.specReq;
      if (feature && !r.features.some((f) => f.name === feature)) throw new Error("no feature " + feature);
      return hnApplyStatus(clone(r));
    },
    // the Spec workflow's harness (core harness.go)
    async SpecHarness() {
      return hnView();
    },
    async AssignStep(step, responsible, approver, waiver) {
      const names = (responsible || []).map((x) => x.trim()).filter(Boolean);
      if (!names.length || !approver?.trim()) throw new Error("name who is responsible and who approves");
      const h = hn();
      const rule = HN_RULES.find((r) => r.step === step) || { step, responsible: [] };
      names.forEach((n, i) =>
        hnAddPerson(n, rule.responsible[Math.min(i, rule.responsible.length - 1)] || ""),
      );
      hnAddPerson(approver.trim(), "");
      h.assign[step] = {
        step,
        responsible: names,
        approver: approver.trim(),
        waiver: (waiver || "").trim(),
        at: new Date().toISOString(),
        by: h.me,
      };
      hnRecord({
        step,
        persona: rule.lead,
        person: h.me,
        action: "assigned",
        responsible: names,
        approver: approver.trim(),
        description: `${hnTitle(step)}: ${names.join(", ")} responsible, ${approver.trim()} approves`,
      });
      persist();
      return hnView();
    },
    async ApproveDoc(step, by, comment) {
      if (!by?.trim()) throw new Error("say who approves");
      hnDecide(step, "approve", comment, by, "");
      return hnView();
    },
    async People() {
      return clone(hn().people);
    },
    async SavePeople(ps) {
      hn().people = clone(ps);
      persist();
      return clone(hn().people);
    },
    async DecideProposal(feature, id, confirm, by) {
      if (!by?.trim()) throw new Error("say who decides: a person confirms or declines, never the AI");
      const h = hn();
      const p = h.proposals.find((x) => x.id === id);
      if (!p) throw new Error("no proposal " + id);
      if (p.state !== "open") throw new Error(`${id} was already ${p.state} by ${p.decidedBy}`);
      Object.assign(p, {
        state: confirm ? "confirmed" : "declined",
        decidedBy: by,
        decidedAt: new Date().toISOString(),
      });
      if (confirm)
        h.status[p.item] = {
          status: p.supersededBy ? "superseded" : "obsolete",
          supersededBy: p.supersededBy || "",
          reason: p.reason,
          statusBy: by,
          statusAt: p.decidedAt,
        };
      hnRecord({
        step: "clarify",
        persona: "product-owner",
        person: by,
        item: p.item,
        action: confirm ? (p.supersededBy ? "superseded" : "obsolete") : "declined",
        description: confirm
          ? `${h.status[p.item].status}${p.supersededBy ? " by " + p.supersededBy : ""}: ${p.reason} (${p.id})`
          : `Declined (${p.id})`,
      });
      persist();
      return hnView();
    },
    async ReviewStep(step) {
      hnStartReviews(step, db.wf?.steps?.find((x) => x.id === step)?.lastRun || "", false);
      return hnView();
    },
    async DismissFinding(step, reviewID, findingID, by, reason) {
      const h = hn();
      if (!by?.trim() || !reason?.trim()) throw new Error("say who dismisses the finding, and why");
      const a = h.assign[step];
      if (!a?.approver)
        throw new Error(`name ${hnTitle(step)}'s approver first: only they dismiss its findings`);
      if (a.approver.toLowerCase() !== by.trim().toLowerCase())
        throw new Error(
          `${a.approver} approves ${hnTitle(step)} (named for this step): approve as ${a.approver}, or change the approver`,
        );
      const r = (h.reviews || []).find((x) => x.id === reviewID);
      const f = r?.findings.find((x) => x.id === findingID);
      if (!f) throw new Error(`there is no finding ${findingID} in that review`);
      if (f.dismissed) throw new Error(`${findingID} is already dismissed`);
      f.dismissed = { by: a.approver, reason: reason.trim(), at: new Date().toISOString() };
      hnRecord({
        step,
        persona: r.persona,
        person: a.approver,
        run: r.run,
        item: f.id,
        action: "finding-dismissed",
        description: `${f.severity} ${f.id} (${r.personaName} review) dismissed: ${reason.trim()}`,
      });
      persist();
      return hnView();
    },
    async DecideWaiver(standard, approve, by, comment) {
      const h = hn();
      const a = h.assign.plan || {};
      const who = a.waiver || a.approver;
      if (!who) throw new Error("name Plan's approver (and its waiver approver, if another person) first");
      if (who.toLowerCase() !== (by || "").trim().toLowerCase())
        throw new Error(
          `${who} approves waivers for Plan (named for this step): decide as ${who}, or change the waiver approver`,
        );
      if (!approve && !comment?.trim()) throw new Error("say why the waiver is rejected");
      const r = h.compliance.find((x) => x.standard === standard);
      const e = {
        at: new Date().toISOString(),
        step: "plan",
        persona: "architect",
        person: who,
        item: standard,
        doc: "plan.md",
        action: approve ? "waiver-approved" : "waiver-rejected",
        description: comment?.trim() || "Waiver approved: " + r.reason,
      };
      r.waiver = e;
      h.record.push(e);
      persist();
      return hnView();
    },
    async Personas() {
      return hnPersonas();
    },
    async PersonaHistory(id) {
      const cur = hnPersonas().find((x) => x.id === id);
      if (!cur) throw new Error(`there is no persona "${id}"`);
      hnKeepPersona(cur);
      const kept = [...hn().personaVersions[id]];
      if (HN_BUILTIN[id] && !kept.some((v) => v.text === HN_BUILTIN[id]))
        kept.push({ version: 1, source: "built-in", text: HN_BUILTIN[id] });
      kept.sort((a, b) => b.version - a.version || b.source.localeCompare(a.source));
      const entries = (h) => h.record || [];
      const recs = [["", hn()], ...Object.entries(hn().features || {})];
      return kept.map((v, i) => {
        const ref = `${id}@${v.version}`;
        const runs = [];
        let changed = null;
        for (const [feature, h] of recs)
          for (const e of entries(h)) {
            if (e.persona !== id || e.personaVersion?.split(" ")[0] !== ref) continue;
            if (e.action === "persona-changed") changed = e;
            else if (e.action === "consulted" || e.action === "reviewed")
              runs.push({
                feature,
                step: e.step,
                run: e.run,
                at: e.at,
                how:
                  e.action === "reviewed"
                    ? "reviewed"
                    : e.description?.startsWith("Checked against")
                      ? "reviewed in the prompt"
                      : "led",
              });
          }
        runs.sort((a, b) => String(b.at).localeCompare(String(a.at)));
        return {
          version: v.version,
          source: v.source,
          current: v.text === cur.text,
          kept: true,
          text: v.text,
          diff: kept[i + 1] ? hnDiff(kept[i + 1].text, v.text) : [],
          changed,
          runs,
        };
      });
    },
    async SavePersona(text) {
      const fm = /^---\n([\s\S]*?)\n---/.exec(text)?.[1];
      if (fm == null)
        throw new Error("a persona starts with its settings between --- lines (id, name, version)");
      const get = (k) => (new RegExp("^" + k + ":\\s*([^#\\n]*)", "m").exec(fm)?.[1] || "").trim();
      const id = get("id"),
        version = Number(get("version"));
      if (!id) throw new Error("id is lowercase letters, digits and dashes, e.g. architect");
      const old = hnPersonas().find((x) => x.id === id);
      if (old && old.text !== text && version <= old.version)
        throw new Error(
          `raise the version above ${old.version} when you change it, so the record shows which wording was used`,
        );
      for (const k of ["knowledge", "standards"])
        for (const x of (get(k).replace(/^\[|\]$/g, "") || "")
          .split(",")
          .map((v) => v.trim())
          .filter(Boolean))
          if (!(db.kbs || []).some((kb) => kb.id === x))
            throw new Error(`there is no knowledge base "${x}": use the id shown in Library › Knowledge`);
      if (old) hnKeepPersona(old);
      (hn().personas ||= {})[id] = text;
      if (old?.text !== text) hnPersonaChanged(old, id, "");
      hnKeepPersona(hnPersonas().find((x) => x.id === id));
      persist();
      return hnPersonas();
    },
    async SetPersonaKnowledge(id, key, ids) {
      if (key !== "knowledge" && key !== "standards")
        throw new Error(`"${key}" is not a knowledge-base setting: use knowledge or standards`);
      const p = hnPersonas().find((x) => x.id === id);
      if (!p) throw new Error(`there is no persona "${id}"`);
      const [fm, ...rest] = p.text.replace(/^---\n/, "").split("\n---");
      let set = false;
      const lines = fm.split("\n").map((ln) => {
        const k = ln.split(":")[0].trim();
        if (k === "version") return "version: " + (p.version + 1);
        if (k !== key) return ln;
        set = true;
        const c = ln.indexOf(" #");
        return `${key}: [${ids.join(", ")}]` + (c >= 0 ? "  " + ln.slice(c).trim() : "");
      });
      if (!set) lines.push(`${key}: [${ids.join(", ")}]`);
      return this.SavePersona("---\n" + lines.join("\n") + "\n---" + rest.join("\n---"));
    },
    async ResetPersona(id) {
      const old = hnPersonas().find((x) => x.id === id);
      if (old) hnKeepPersona(old);
      delete (hn().personas ||= {})[id];
      if (old?.source === "project") hnPersonaChanged(old, id, "back to the built-in");
      persist();
      return hnPersonas();
    },
    async MarkObsolete(feature, item, supersededBy, reason, by) {
      if (!reason?.trim())
        throw new Error("give the reason: the clarification, conflict or change that makes it obsolete");
      const h = hn();
      const id = "P-" + (h.proposals.length + 1);
      h.proposals.push({
        id,
        item,
        supersededBy,
        reason,
        source: "you",
        by,
        at: new Date().toISOString(),
        state: "open",
      });
      hnRecord({
        person: by,
        item,
        action: "proposed",
        description: `Proposed ${supersededBy ? "superseded by " + supersededBy : "obsolete"}: ${reason} (${id})`,
      });
      return this.DecideProposal(feature, id, true, by);
    },
    // tracked steps' items (core queue.go)
    async StepQueue(step) {
      const all = (db.stepQueues ||= {});
      const tracked = ["clarify", "plan", "tasks", "implement", "verify"].includes(step);
      const q = tracked ? (all[step] ||= mockQueue(step)) : { items: [] };
      mockQueueCounts(q);
      return clone({
        ...q,
        step,
        tracked,
        approved: db.wf?.steps?.find((x) => x.id === step)?.status === "done",
      });
    },
    async SetStepQueue(step, runs, auto) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      Object.assign(q, { runs: runs || "together", auto: !!auto && step === "implement" });
      persist();
      return api.StepQueue(step);
    },
    async RunQueue(step) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      const open = q.items.filter((x) => x.state === "queued");
      const groups = q.runs === "item" ? open.map((x) => [x]) : [open];
      q.running = true;
      const next = () => {
        const g = groups.shift();
        if (q.stopping || !g || !g.length) {
          Object.assign(q, { running: false, current: [], stopping: false });
          persist();
          return;
        }
        for (const it of g) Object.assign(it, { state: "running", runs: (it.runs || 0) + 1, at: now() });
        q.current = g.map((x) => x.id);
        persist();
        setTimeout(() => {
          for (const it of g)
            if (step === "implement")
              Object.assign(
                it,
                q.auto
                  ? {
                      state: "done",
                      by: "the run's report (verified)",
                      verified: true,
                      evidence: "mvn test: 12 passed",
                      note: "",
                    }
                  : {
                      state: "review",
                      verified: true,
                      evidence: "mvn test: 12 passed",
                      note: "verified: accept it",
                    },
              );
            else Object.assign(it, { state: "done", by: "the check", note: "" });
          persist();
          next();
        }, 1400);
      };
      next();
    },
    async StopQueue(step) {
      ((db.stepQueues ||= {})[step] ||= mockQueue(step)).stopping = true;
      persist();
    },
    async QueueItemAction(step, id, action, note) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      const it = q.items.find((x) => x.id === id);
      if (!it) throw new Error("no item " + id);
      if (action === "waive" && !note?.trim()) throw new Error("say why it is waived");
      if (action === "accept" && step !== "implement")
        throw new Error("a requirement's check decides it here: redo it, or waive it");
      Object.assign(
        it,
        {
          accept: { state: "done", by: "you", note: "" },
          redo: { state: "queued", note: note || "run again", by: "redo" },
          reopen: { state: "queued", note: "", by: "" },
          waive: { state: "waived", by: "you", note },
        }[action],
        { at: now() },
      );
      persist();
      return api.StepQueue(step);
    },
    async SetQueueParallel(step, n) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      if (step !== "implement") throw new Error("only Implement's [P] tasks run side by side");
      q.parallel = Math.max(1, Math.min(4, n || 1));
      persist();
      return api.StepQueue(step);
    },
    async SetItemBudget(step, usd, tokens) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      Object.assign(q, { itemUsd: usd || 0, itemTokens: tokens || 0 });
      persist();
      return api.StepQueue(step);
    },
    async ExportPreset() {
      const d = ".codegen/exports/flowwright-trace";
      db.files[d + "/README.md"] =
        "# flowwright-trace: a Spec Kit preset\n\nCopy this folder into `.specify/presets/flowwright-trace/` and add it to `.specify/presets/.registry`.\n";
      persist();
      return d;
    },
    async SpecAttention() {
      const out = [];
      for (const step of ["clarify", "plan", "tasks", "implement", "verify"]) {
        const q =
          (db.stepQueues ||= {})[step] ||
          (step === "implement" ? ((db.stepQueues[step] = mockQueue(step)), db.stepQueues[step]) : null);
        if (!q || db.wf?.steps?.find((x) => x.id === step)?.status === "done") continue;
        const review = q.items.filter((x) => x.state === "review").length;
        const failed = q.items.filter((x) => x.state === "failed").length;
        if (review + failed)
          out.push({ step, title: db.wf?.steps?.find((x) => x.id === step)?.title || step, review, failed });
      }
      return out;
    },
    async ApproveQueue(step, by) {
      const q = ((db.stepQueues ||= {})[step] ||= mockQueue(step));
      mockQueueCounts(q);
      if (!q.complete)
        throw new Error(
          `${q.open} items still open in ${step}: each must be done or waived before the phase is approved`,
        );
      hnDecide(step, "approve", `All ${q.items.length} items done or waived`, by, "");
      const st = db.wf?.steps?.find((x) => x.id === step);
      if (st) st.status = "done";
      persist();
    },
    async PrepareTracking(feature) {
      const r = (db.specReq ||= mockSpecReport());
      return api.RunPrompt(
        `Prepare the Spec Kit feature \`${r.feature.dir}\` for FlowWright's traceability, without changing what it says.`,
        {
          title: "Prepare " + r.feature.name + " for tracking",
        },
      );
    },
    // Knowledge: a file or folder anywhere on this computer (the desktop
    // app opens the system's picker)
    async PickKnowledgeFile() {
      return "/Users/you/Documents/Team Handbook/leave-policy.docx";
    },
    async PickKnowledgeFolder() {
      return "/Users/you/Documents/Team Handbook";
    },
    async ExportTrace(feature, format) {
      const r = (db.specReq ||= mockSpecReport());
      const p = r.feature.dir + "/traceability." + ({ csv: "csv", reqif: "reqif" }[format] || "md");
      db.files[p] =
        format === "csv"
          ? "requirement,status,design,tasks,tests\n" +
            r.matrix.rows
              .map((x) =>
                [x.id, x.status, x.design.join(" "), x.tasks.join(" "), x.tests.join(" ")].join(","),
              )
              .join("\n")
          : "# Traceability: " +
            r.feature.name +
            "\n\n| Requirement | Status | Design | Tasks | Tests |\n|---|---|---|---|---|\n" +
            r.matrix.rows
              .map(
                (x) =>
                  `| **${x.id}** ${x.text} | ${x.status} | ${x.design.join(", ") || "—"} | ${x.tasks.join(", ") || "—"} | ${x.tests.join(", ") || "—"} |`,
              )
              .join("\n");
      persist();
      return p;
    },
    async FixRequirementCase(feature, ids) {
      const r = (db.specReq ||= mockSpecReport());
      for (const it of r.items) {
        if (it.kind !== "requirement" || (ids?.length && !ids.includes(it.id))) continue;
        const f = it.ears?.findings?.find((x) => x.code === "case");
        if (!f) continue;
        it.text = f.fix;
        it.changed = now();
        it.ears.findings = it.ears.findings.filter((x) => x !== f);
      }
      persist();
      return clone(r);
    },
    async Connectors() {
      return clone(db.connectors || []);
    },
    async SaveConnector(c) {
      const e = extensions().find((x) => x.name === c.tool);
      if (!e) throw new Error(`no tool "${c.tool}"`);
      if (!(c.name || "").trim()) throw new Error("name the connector");
      const names = (e.params || []).map((p) => p.name);
      const dynamic = (c.dynamic || []).filter((n) => names.includes(n));
      const fixed = Object.fromEntries(
        Object.entries(c.fixed || {}).filter(
          ([k, v]) => names.includes(k) && !dynamic.includes(k) && String(v).trim(),
        ),
      );
      for (const p of e.params || [])
        if (p.required && !dynamic.includes(p.name) && !fixed[p.name])
          throw new Error(`${p.name} is required: give it a value, or let the AI decide it`);
      db.connectors ||= [];
      let id = c.id;
      if (!id) {
        const base =
          c.name
            .toLowerCase()
            .replace(/[^a-z0-9]+/g, "-")
            .replace(/^-|-$/g, "") || "connector";
        id = base;
        for (let i = 2; db.connectors.some((x) => x.id === id); i++) id = base + "-" + i;
      }
      const out = {
        id,
        name: c.name.trim(),
        desc: c.desc || "",
        tool: c.tool,
        fixed,
        dynamic,
        updated: now(),
      };
      db.connectors = [...db.connectors.filter((x) => x.id !== id), out].sort((a, b) =>
        a.name.localeCompare(b.name),
      );
      persist();
      return clone(out);
    },
    async DeleteConnector(id) {
      db.connectors = (db.connectors || []).filter((x) => x.id !== id);
      persist();
    },
    // a connector's own credentials, <NAME>.<id> (core connector_creds.go)
    async ConnectorCredentials(id, tool) {
      const c = id ? (db.connectors || []).find((x) => x.id === id) : null;
      if (id && !c) throw new Error(`no connector "${id}"`);
      const e = extensions().find((x) => x.name === (c ? c.tool : tool));
      if (!e) throw new Error(`no tool "${c ? c.tool : tool}"`);
      return (e.secrets || []).map((x) => {
        const st = infoOf(x);
        const own = c && (db.connSecrets || {})[x.name + "." + c.id];
        return own ? { ...st, via: own, own: true } : st;
      });
    },
    async SetConnectorSecret(id, name, value, scope) {
      const c = (db.connectors || []).find((x) => x.id === id);
      if (!c) throw new Error(`no connector "${id}"`);
      if (!String(value).trim()) return;
      (db.connSecrets ||= {})[name + "." + id] = scope === "project" ? "project" : "session";
      persist();
    },
    // what ran in these runs, for an AI that continues from them (core executedIn)
    async ExecutedIn(runs) {
      const lines = [];
      for (const id of runs || [])
        for (const e of db.events[id] || [])
          if (e.type === "tool.call")
            lines.push(
              `- ${e.tool || e.data?.tool || "tool"} ${JSON.stringify(e.args || e.data?.args || {})} → worked`,
            );
      return lines.join("\n");
    },
    async PrepareConnectors(ids) {
      return (ids || []).map((id) => {
        const c = (db.connectors || []).find((x) => x.id === id);
        return c
          ? { id, name: c.name, ready: true, note: "credentials ready" }
          : { id, name: id, ready: false, note: "this connector no longer exists" };
      });
    },
    async SetChatConnectors(flow, id, ids) {
      const sess = db.chats?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      for (const x of ids || [])
        if (!(db.connectors || []).some((c) => c.id === x)) throw new Error(`no connector "${x}"`);
      sess.connectors = [...new Set(ids || [])];
      persist();
      return clone(sess);
    },
    async SetChatSkills(flow, id, skills) {
      const sess = db.chats?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      const seen = new Set();
      sess.skills = (skills || []).filter((x) => x.path && !seen.has(x.path) && seen.add(x.path));
      persist();
      return clone(sess);
    },
    async ToolConnections() {
      return clone(db.connections || {});
    },
    async SaveToolConnection(tool, args) {
      db.connections ||= {};
      const clean = Object.fromEntries(Object.entries(args || {}).filter(([k, v]) => k && String(v).trim()));
      if (Object.keys(clean).length) db.connections[tool] = { args: clean, updated: now() };
      else delete db.connections[tool];
      persist();
      return clone(db.connections);
    },
    async RunConnector(tool, args) {
      const e = extensions().find((x) => x.name === tool);
      if (!e) throw new Error(`no tool "${tool}"`);
      const missing = (e.secrets || []).filter(
        (x) => !x.optional && ["ask", "missing"].includes(infoOf(x).via),
      );
      if (missing.length)
        throw new Error(
          `${missing.map((x) => x.name).join(", ")} has no value: set it for this session or the project`,
        );
      await wait(700);
      const out =
        e.sampleOutput ||
        JSON.stringify(
          [
            { id: "R-1", status: "open", owner: "ana", total: 120.5, ...args },
            { id: "R-2", status: "closed", owner: "bo", total: 80 },
          ],
          null,
          2,
        );
      const path = `.codegen/connections/${slug(tool)}/${new Date().toISOString().replace(/\D/g, "").slice(0, 14)}.json`;
      db.files[path] = out;
      persist();
      return { path, kind: "data", bytes: out.length, preview: out.slice(0, 400) };
    },
    async KnowledgeBases() {
      return clone(db.kbs || []);
    },
    async SaveKnowledgeBase(kb) {
      const name = String(kb.name || "").trim();
      if (!name) throw new Error("name the knowledge base");
      const sources = (kb.sources || []).filter((x) => String(x.value || "").trim());
      if (!sources.length)
        throw new Error("add at least one source: a folder, a file, a web page, a GitHub link or a tool");
      for (const x of sources)
        if (x.kind === "github") {
          const g = parseGitHub(x.value);
          if (!g) throw new Error(`"${x.value}" is not a GitHub link: use ${GITHUB_HINT}`);
          x.value = g.link;
        }
      db.kbs ||= [];
      const i = db.kbs.findIndex((k) => k.id === kb.id);
      let id = kb.id || slug(name) || "knowledge";
      if (!kb.id) for (let n = 2; db.kbs.some((k) => k.id === id); n++) id = slug(name) + "-" + n;
      const next = {
        stats: { documents: 0, passages: 0, tables: 0, bytes: 0 },
        ...(i >= 0 ? db.kbs[i] : {}),
        ...kb,
        id,
        name,
        sources,
      };
      if (i >= 0) db.kbs[i] = next;
      else db.kbs.push(next);
      persist();
      return clone(next);
    },
    async IndexKnowledgeBase(id) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb) throw new Error("no knowledge base " + id);
      await wait(900);
      const docs = kb.sources.reduce(
        (n, x) => n + (x.kind === "folder" ? 12 : x.kind === "github" ? 8 : 1),
        0,
      );
      kb.stats = {
        documents: docs,
        passages: docs * 7,
        tables: kb.sources.some((x) => /\.(csv|json)$/.test(x.value)) ? 1 : 0,
        bytes: docs * 4200,
        // indexed before: only the changed files are read again
        kept: kb.indexed ? Math.max(0, docs - (kb.changed ? 2 : 0)) : 0,
      };
      kb.indexed = now();
      delete kb.changed;
      persist();
      return clone(kb);
    },
    async SaveKnowledgeNotes(n) {
      const md = String(n.markdown || "").trim();
      if (!md) throw new Error("the notes are empty");
      let kb = n.kb ? (db.kbs || []).find((k) => k.id === n.kb) : { name: n.name, desc: n.desc, sources: [] };
      if (!kb) throw new Error("no knowledge base " + n.kb);
      let file = n.file;
      if (!file) {
        const base = slug(n.title || kb.name || "") || "notes";
        file = `.codegen/knowledge/notes/${base}.md`;
        for (let i = 2; db.files[file] != null; i++) file = `.codegen/knowledge/notes/${base}-${i}.md`;
      }
      db.files[file] = md + "\n";
      const sources = [...(kb.sources || [])];
      if (!sources.some((x) => x.kind === "file" && x.value === file))
        sources.push({ kind: "file", value: file });
      kb = await api.SaveKnowledgeBase({ ...kb, sources });
      return { kb: await api.IndexKnowledgeBase(kb.id), file };
    },
    // Knowledge › View: the documents as indexed (the browser preview splits
    // the project's files at their headings; a folder shows sample documents)
    async KnowledgeDocuments(id) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb) throw new Error("no knowledge base " + id);
      if (!kb.indexed) throw new Error("it is not indexed yet: index it first");
      return kbDocs(kb).map(({ text, ...d }) => d);
    },
    async KnowledgeDocument(id, name) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      const d = kb && kbDocs(kb).find((x) => x.name === name);
      if (!d) throw new Error(name + " is not in this knowledge base");
      const { text, ...e } = d;
      if (d.kind === "table") {
        const [head, ...rows] = text
          .trim()
          .split("\n")
          .map((l) => l.split(","));
        return { ...e, head, rowsShown: rows, file: db.files[name] != null ? name : "" };
      }
      return { ...e, passages: kbPassages(name, d.title, text), file: db.files[name] != null ? name : "" };
    },
    // condensing a knowledge base (core kbcondense.go): the preview
    // shortens each document a little and flags one for review; a document
    // with three or more "##" headings is done in sections, one per heading
    async PlanCondense(id) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb?.indexed) throw new Error("index it first: condensing reads its documents as indexed");
      const docs = kbDocs(kb).filter((d) => d.kind !== "table");
      const parts = condenseParts(docs);
      const done = new Set(
        ((db.condense || {})[id]?.docs || []).filter((d) => d.review !== "rejected").map((d) => d.name),
      );
      const toDo = parts.filter((d) => !done.has(d.name)).length;
      return {
        documents: docs.length,
        parts: parts.length,
        split: new Set(parts.filter((p) => p.doc).map((p) => p.doc)).size,
        toDo,
        calls: toDo + 1,
        tables: kbDocs(kb).length - docs.length,
        parallel: 3,
        model: "gpt-5-mini",
      };
    },
    async CondenseStatus(id) {
      return clone((db.condense || {})[id] || { kb: id, docs: [] });
    },
    async StopCondense(id) {
      const st = (db.condense || {})[id];
      if (st) st.stop = true;
    },
    async CondenseKnowledgeBase(id) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb?.indexed) throw new Error("index it first: condensing reads its documents as indexed");
      db.condense ||= {};
      const prev = db.condense[id] || { docs: [] };
      prev.docs = prev.docs.filter((d) => d.review !== "rejected"); // done again
      const have = new Set(prev.docs.map((d) => d.name));
      const todo = condenseParts(kbDocs(kb).filter((d) => d.kind !== "table")).filter(
        (d) => !have.has(d.name),
      );
      const st = (db.condense[id] = {
        ...prev,
        kb: id,
        running: true,
        done: 0,
        total: todo.length,
        started: now(),
        error: "",
      });
      (async () => {
        for (const d of todo) {
          if (st.stop) break;
          // each document: an Ask AI run (core sideai.go), one conversation
          try {
            const rid = await api.RunPrompt("Condense " + d.title, {
              title: "Condense the knowledge base " + kb.name,
              ask: "Condense " + d.title,
              parents: st.conversation ? [st.conversation] : [],
              job: "Condense " + kb.name,
            });
            st.run = rid;
            st.conversation ||= rid;
          } catch {
            /* the preview runs one at a time */
          }
          emit({
            type: "kb.condense",
            summary: "Condense " + d.title,
            kb: id,
            done: st.done,
            total: st.total,
            running: true,
            run: st.run,
            conversation: st.conversation,
            calls: st.done,
            callsPlan: st.total + 1,
          });
          await wait(500);
          for (let i = 0; live && i < 100; i++) await wait(200);
          const md = `## What to do\n- ${d.title}: the facts and rules, in short.\n\n## How to do\n1. The steps, in order.`;
          const file = d.doc
            ? `.codegen/knowledge/condensed/${id}/docs/${slug(d.doc)}/${String(d.part).padStart(2, "0")}-${slug(d.name.split("#")[1])}.md`
            : `.codegen/knowledge/condensed/${id}/docs/${slug(d.name)}.md`;
          db.files[file] = md + "\n";
          st.docs.push({
            name: d.name,
            title: d.title,
            doc: d.doc || "",
            part: d.part || 0,
            original: d.text,
            file,
            bytes: d.text.length,
            size: Math.round(d.text.length * 0.45),
            missing: st.docs.length === 1 ? ["FIN-7", "2 days"] : [],
            at: now(),
          });
          st.done++;
        }
        st.summary =
          "## Topics\n- " +
          kb.name +
          "\n\n## Key terms\nrefund (money back), freight (pallet)\n\n## Answers questions like\n- Can I return an opened item?";
        st.running = false;
        st.finished = now();
        if (st.stop) st.error = "stopped: the rest is not condensed";
        delete st.stop;
        persist();
        emit({
          type: "kb.condense",
          summary: "done",
          kb: id,
          done: st.done,
          total: st.total,
          running: false,
        });
      })();
      return clone(st);
    },
    async CondensedDocument(id, name) {
      const docs = (db.condense || {})[id]?.docs || [];
      const d = docs.find((x) => x.name === name);
      if (d) return { ...clone(d), markdown: db.files[d.file] || "" };
      const secs = docs.filter((x) => x.doc === name);
      if (!secs.length) throw new Error(name + " is not condensed yet");
      const rv = secs.some((x) => x.review === "rejected")
        ? "rejected"
        : secs.every((x) => x.review === "approved")
          ? "approved"
          : "";
      return {
        name,
        title: name,
        review: rv,
        bytes: secs.reduce((n, x) => n + x.bytes, 0),
        size: secs.reduce((n, x) => n + x.size, 0),
        missing: secs.flatMap((x) => x.missing || []),
        markdown: secs
          .map((x) => `# ${x.title.split(" › ").slice(1).join(" › ")}\n\n${db.files[x.file] || ""}`)
          .join("\n\n"),
        original: secs.map((x) => x.original || "").join("\n\n"),
      };
    },
    async ReviewCondensed(id, names, verdict) {
      const st = (db.condense || {})[id];
      if (!st?.docs?.length) throw new Error("condense it first");
      if (st.running) throw new Error("it is condensing: review when it is done");
      let n = 0;
      for (const d of st.docs)
        if (names.includes(d.name) || names.includes(d.doc)) {
          d.review = verdict || "";
          n++;
        }
      if (!n) throw new Error("none of those is condensed");
      persist();
      return clone(st);
    },
    async SetKnowledgeUse(id, use) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb) throw new Error("no knowledge base " + id);
      if (use && !(db.condense || {})[id]?.docs?.length) throw new Error("condense it first");
      kb.use = use || "";
      persist();
      return clone(kb);
    },
    // feedback on an answer (core feedback.go): the preview proposes one
    // correction for a knowledge base and one step for a skill
    async ProposeFeedback(r) {
      if (!String(r.comment || "").trim() && r.rating !== "down")
        throw new Error("say what was right or wrong, so the AI knows what to propose");
      await wait(600);
      const kb = (db.kbs || []).find((k) => (r.kbs || []).includes(k.id)) || (db.kbs || [])[0];
      const q = String(r.question || "")
        .split("\n")[0]
        .slice(0, 200);
      const text = String(r.comment || "It was wrong.").trim();
      return {
        proposals: [
          {
            kind: "knowledge",
            target: kb?.id || "",
            targetName: kb?.name || "Corrections",
            new: !kb,
            title: "Correction",
            text: "- " + text,
            why: "The answer did not have this.",
            question: q,
          },
          {
            kind: "skill",
            target: "answer-checks",
            targetName: "answer-checks",
            new: true,
            title: "Check before answering",
            text: "1. Search the knowledge base for the latest rule first.\n2. " + text,
            why: "A step to follow next time.",
            question: q,
          },
        ],
        usage: { inputTokens: 1200, outputTokens: 180 },
      };
    },
    async ApplyFeedback(p) {
      await wait(300);
      if (p.kind === "skill") {
        const file = `.codegen/skills/project/${p.target}/SKILL.md`;
        db.files[file] =
          (db.files[file] ||
            `---\nname: ${p.target}\ndescription: Rules and steps learned from feedback\n---\n\n## Learned from feedback\n`) +
          `\n### ${p.title}\n\n${p.text}\n`;
        persist();
        return { kind: "skill", target: p.target, name: p.target, file, version: "v1" };
      }
      const kb = (db.kbs || []).find((k) => k.id === p.target);
      const id = kb?.id || slug(p.targetName || "corrections");
      const file = `.codegen/knowledge/notes/corrections-${id}.md`;
      db.files[file] = (db.files[file] || "# Corrections and decisions\n") + `\n## ${p.title}\n\n${p.text}\n`;
      persist();
      return { kind: "knowledge", target: id, name: kb?.name || p.targetName, file };
    },
    async SearchKnowledgeBase(id, q) {
      const kb = (db.kbs || []).find((k) => k.id === id);
      if (!kb) throw new Error("no knowledge base " + id);
      const words = q.toLowerCase().match(/[a-z0-9]{3,}/g) || [];
      return kbDocs(kb)
        .filter((d) => d.kind === "text")
        .flatMap((d) => kbPassages(d.name, d.title, d.text))
        .map((p) => [p, words.filter((w) => (p.heading + " " + p.text).toLowerCase().includes(w)).length])
        .filter(([, n]) => n > 0)
        .sort((a, b) => b[1] - a[1])
        .slice(0, 20)
        .map(([p]) => ({ ...p, version: kb.use === "condensed" ? "condensed" : "original" }));
    },
    // a zip of knowledge bases, connectors and skills (core libraryzip.go):
    // the preview keeps the last export, to import it again
    async ExportLibraryZip(sel) {
      const n = sel.kbs.length + sel.connectors.length + sel.skills.length;
      if (!n) throw new Error("choose at least one knowledge base, connector or skill");
      db.libZip = {
        exported: new Date().toISOString(),
        kbs: clone((db.kbs || []).filter((k) => sel.kbs.includes(k.id))),
        connectors: clone((db.connectors || []).filter((c) => sel.connectors.includes(c.id))),
        skills: sel.skills,
      };
      persist();
      return {
        path: "~/Downloads/library.zip",
        name: "library.zip",
        files: n * 3,
        bytes: n * 4096,
        notes: [],
      };
    },
    async PickLibraryZip() {
      const z = db.libZip;
      if (!z) throw new Error("this is not a FlowWright library zip (it has no manifest.json from Export)");
      const skills = new Set((db.libraries || []).filter((l) => l.kind === "skill").map((l) => l.name));
      return {
        path: "~/Downloads/library.zip",
        exported: z.exported,
        items: [
          ...z.kbs.map((k) => ({
            kind: "kb",
            id: k.id,
            name: k.name,
            desc: k.desc,
            exists: (db.kbs || []).some((x) => x.id === k.id),
          })),
          ...z.connectors.map((c) => ({
            kind: "connector",
            id: c.id,
            name: c.name,
            desc: c.desc,
            exists: (db.connectors || []).some((x) => x.id === c.id),
          })),
          ...z.skills.map((n) => ({ kind: "skill", id: n, name: n, exists: skills.has(n) })),
        ],
      };
    },
    async ImportLibraryZip(path, replace) {
      const z = db.libZip;
      const res = { imported: [], skipped: [], notes: [] };
      for (const k of z.kbs) {
        const i = (db.kbs ||= []).findIndex((x) => x.id === k.id);
        if (i >= 0 && !replace) res.skipped.push("knowledge base " + k.name + " (the project has it)");
        else {
          i >= 0 ? (db.kbs[i] = clone(k)) : db.kbs.push(clone(k));
          res.imported.push("knowledge base " + k.name);
        }
      }
      for (const c of z.connectors) {
        const i = (db.connectors ||= []).findIndex((x) => x.id === c.id);
        if (i >= 0 && !replace) res.skipped.push("connector " + c.name + " (the project has it)");
        else {
          i >= 0 ? (db.connectors[i] = clone(c)) : db.connectors.push(clone(c));
          res.imported.push("connector " + c.name);
          res.notes.push(
            `Connector ${c.name}: its credentials are not in the zip; set them on its card if ${c.tool} needs any.`,
          );
        }
      }
      for (const n of z.skills) res.skipped.push("skill " + n + " (the project has it)");
      persist();
      return res;
    },
    // what Ask AI sends with a question (core knowledgebrief.go)
    async KnowledgeBrief(ids, q) {
      const kbs = (db.kbs || []).filter((k) => ids.includes(k.id) && k.indexed);
      if (!kbs.length) return "";
      const hits = [];
      for (const k of kbs)
        for (const p of await this.SearchKnowledgeBase(k.id, q)) hits.push({ ...p, kb: k.name });
      return (
        "\n\n---\nKNOWLEDGE BASES connected to this conversation:\n" +
        kbs.map((k) => `- ${k.name} (kb "${k.id}")${k.desc ? ": " + k.desc : ""}`).join("\n") +
        (hits.length
          ? "\nThe app searched them with this question; the best passages are below, best first.\n" +
            hits
              .slice(0, 6)
              .map(
                (h, i) =>
                  `\n[K${i + 1}] ${h.kb} · ${h.title} › ${h.heading} (${h.name}, ${h.version})\n${h.text}`,
              )
              .join("\n")
          : "\nThe app searched them with this question and found nothing.")
      );
    },
    // the knowledge bases whose files changed since they were indexed (the
    // preview: those marked changed)
    async KnowledgeChanged() {
      return (db.kbs || []).filter((k) => k.indexed && k.changed).map((k) => k.id);
    },
    async DeleteKnowledgeBase(id) {
      db.kbs = (db.kbs || []).filter((k) => k.id !== id);
      if (db.tags) delete db.tags["kb:" + id];
      persist();
    },
    // knowledge base and skill tags, kept in the project (core tags.go)
    async Tags() {
      return clone((db.tags ||= { "skill:global/acme-java-style": ["java", "standards"] }));
    },
    async SetTags(key, tags) {
      if (!/^(kb|skill):./.test(key || ""))
        throw new Error("tag a knowledge base (kb:<id>) or a skill (skill:<scope>/<name>)");
      const clean = [
        ...new Set(
          (tags || [])
            .map((t) =>
              String(t).trim().replace(/^#+/, "").toLowerCase().split(/\s+/).filter(Boolean).join("-"),
            )
            .filter((t) => t && t.length <= 40),
        ),
      ];
      if (clean.length > 20) throw new Error("at most 20 tags each");
      db.tags ||= {};
      if (clean.length) db.tags[key] = clean;
      else delete db.tags[key];
      persist();
      return clone(db.tags);
    },
    async ToolCategories() {
      const chosen = db.toolCats || {};
      const out = {};
      for (const b of BUILTINS) out["builtin:" + b.name] = { category: builtinCategory(b.name) };
      for (const e of extensions())
        out[e.name] = chosen[e.name]
          ? { category: chosen[e.name], set: true }
          : { category: guessCategory(e.name, e.desc) };
      return out;
    },
    async SetToolCategory(tool, category) {
      if (String(tool).startsWith("builtin:")) throw new Error("a built-in tool's category is fixed");
      db.toolCats ||= {};
      if (category) db.toolCats[tool] = category;
      else delete db.toolCats[tool];
      persist();
      return this.ToolCategories();
    },
    async SetToolTags(tool, tags) {
      const clean = [
        ...new Set(
          (tags || [])
            .map((t) => String(t).trim().toLowerCase().split(/\s+/).join("-"))
            .filter((t) => t && t.length <= 40),
        ),
      ];
      if (clean.length > 20) throw new Error("at most 20 tags per tool");
      db.toolTags ||= {};
      if (clean.length) db.toolTags[tool] = clean;
      else delete db.toolTags[tool];
      persist();
      return clone(db.toolTags);
    },
    async Runs(limit) {
      return clone(db.runs.filter((r) => r.workspace === db.root).slice(0, limit || 50));
    },
    // another folder's library items (Settings › This folder)
    async BringInFolder(dir) {
      if (!String(dir || "").trim()) throw new Error("give the folder's full path");
      return { added: 3 };
    },
    // every folder's runs (Activity › History)
    async AllRuns(limit) {
      return clone(db.runs.slice(0, limit || 50));
    },
    // the history database (store/backup.go) and the trigger queue (core/trigger_queue.go)
    async HistoryDBInfo() {
      return {
        open: true,
        path: "~/Library/Application Support/codegen/history.db",
        bytes: 3485696,
        runs: db.runs.length,
        lessons: (db.lessons || []).length,
        toolCalls: 42,
        queued: (db.trigQueue || []).length,
        backups: clone(db.backups || []),
        folder: "~/Library/Application Support/codegen/backups",
      };
    },
    async BackupHistoryNow() {
      await wait(300);
      const name = "history-" + new Date().toISOString().slice(0, 10) + ".db";
      db.backups = [
        { name, path: "~/Library/Application Support/codegen/backups/" + name, bytes: 3407872, at: now() },
        ...(db.backups || []).filter((b) => b.name !== name),
      ].slice(0, 7);
      persist();
      return clone(db.backups[0]);
    },
    async TriggerQueue() {
      return clone(db.trigQueue || []);
    },
    async CancelQueued(id) {
      db.trigQueue = (db.trigQueue || []).filter((q) => q.id !== id);
      persist();
      setTimeout(() => emit({ type: "trigger.queued", summary: "A waiting run was cancelled" }), 20);
    },
    // lessons from reviews (core/lessons.go)
    async FlowLessons(flowID) {
      return clone((db.lessons || []).filter((l) => l.flow === flowID && l.workspace === db.root));
    },
    async AddFlowLesson(flowID, step, text) {
      text = String(text || "").trim();
      if (!text) throw new Error("a lesson needs some text");
      const same = (db.lessons ||= []).find(
        (l) => l.flow === flowID && l.step === step && l.text.toLowerCase() === text.toLowerCase(),
      );
      if (same) return clone(Object.assign(same, { off: false }));
      const l = {
        id: Date.now(),
        workspace: db.root,
        flow: flowID,
        step,
        text,
        source: "manual",
        created: now(),
        used: 0,
      };
      db.lessons.unshift(l);
      persist();
      return clone(l);
    },
    async UpdateLesson(id, text, off) {
      const l = (db.lessons || []).find((x) => x.id === id);
      if (!l) throw new Error("no such lesson");
      Object.assign(l, { text: String(text).trim() || l.text, off: !!off });
      persist();
    },
    async DeleteLesson(id) {
      db.lessons = (db.lessons || []).filter((x) => x.id !== id);
      persist();
    },
    // tool reliability (core/toolstats.go): from the recorded tool results
    async ToolStats() {
      const calls = [];
      for (const r of db.runs.filter((x) => x.workspace === db.root))
        for (const e of db.events[r.id] || [])
          if (e.type === "tool.result" && e.tool) calls.push({ ...e, at: e.ts });
      calls.sort((a, b) => String(b.at).localeCompare(String(a.at)));
      const out = {};
      for (const c of calls) {
        const s = (out[c.tool] ||= { tool: c.tool, calls: 0, failed: 0, recent: [], typicalMs: 0, ms: [] });
        if (!s.lastAt) s.lastAt = c.at;
        if (c.ok === false && !s.lastError)
          Object.assign(s, { lastError: String(c.output || "failed").slice(0, 200), lastFailAt: c.at });
        if (s.calls < 10) {
          s.calls++;
          s.recent.push(c.ok !== false);
          if (c.ok === false) s.failed++;
        }
        if (c.ok !== false && c.duration_ms) s.ms.push(c.duration_ms);
      }
      for (const s of Object.values(out)) {
        s.ms.sort((a, b) => a - b);
        s.typicalMs = s.ms[Math.floor(s.ms.length / 2)] || 0;
        delete s.ms;
      }
      return out;
    },
    async ToolArgExamples(tool) {
      const seen = new Set(),
        out = [];
      for (const r of db.runs.filter((x) => x.workspace === db.root))
        for (const e of db.events[r.id] || [])
          if (e.type === "tool.call" && e.tool === tool && e.args && Object.keys(e.args).length) {
            const k = JSON.stringify(e.args);
            if (!seen.has(k) && out.length < 3) seen.add(k) && out.push(e.args);
          }
      return out;
    },
    // search inside runs (core: the history database's full-text index): all
    // words must appear, the last may be the start of one; snippets mark
    // the matches between \x01 and \x02
    async SearchHistory(q, limit) {
      await wait(80);
      const words = String(q || "")
        .toLowerCase()
        .split(/[^\p{L}\p{N}_]+/u)
        .filter(Boolean);
      if (!words.length) return [];
      const S1 = String.fromCharCode(1),
        S2 = String.fromCharCode(2);
      const has = (t) => words.every((w) => t.toLowerCase().includes(w));
      const snip = (t) => {
        const low = t.toLowerCase(),
          at = Math.max(0, low.indexOf(words[0]) - 40);
        let out = (at ? "…" : "") + t.slice(at, at + 160);
        for (const w of words)
          out = out.replace(
            new RegExp("(" + w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + ")", "i"),
            S1 + "$1" + S2,
          );
        return out;
      };
      const hits = [];
      for (const r of db.runs.filter((x) => x.workspace === db.root)) {
        const texts = [
          ["run", [r.title, r.ask, r.workflow, r.step, r.trigger].filter(Boolean).join("\n")],
          ...(db.events[r.id] || []).map((e) => [
            e.type,
            [
              e.summary,
              ...["text", "output", "content", "prompt", "message", "error", "feedback"].map(
                (k) => e[k] ?? e.data?.[k],
              ),
            ]
              .filter((x) => typeof x === "string" && x)
              .join("\n"),
          ]),
        ].filter(([, t]) => t && has(t));
        if (texts.length)
          hits.push({ run: clone(r), field: texts[0][0], snippet: snip(texts[0][1]), matches: texts.length });
      }
      return hits.slice(0, limit || 50);
    },
    // (archived runs stay in Runs, with archived: true; the lists filter them)
    async RunEvents(id) {
      return clone(db.events[id] || []);
    },
    async RunEventsBrief(id) {
      return clone(db.events[id] || []);
    },
    async Extensions() {
      return extensions();
    },
    async FlowBuiltinTools() {
      return flowBuiltins();
    },
    async AgentTools() {
      const app = [
        ["save_flow", "flows", "Save a flow (Flow Designer format)"],
        ["schedule_flow", "flows", "Schedule a flow"],
        ["run_flow", "flows", "Run a flow"],
        ["history_search", "flows", "Search the run history"],
        ["save_tool", "tools", "Propose a tool revision"],
      ].map(([name, group, title]) => ({ name, group, title, desc: title, app: true }));
      return [
        ...app,
        ...BUILTINS.map((b) => ({
          name: b.name,
          title: b.title,
          group: b.group,
          desc: b.description,
          readOnly: b.readOnly,
        })),
      ];
    },
    async BuiltinTools() {
      return unlocked ? clone(BUILTINS) : [];
    },
    async CallBuiltin(name, a = {}) {
      if (!unlocked)
        throw new Error(
          "built-in tools can only be viewed and tried in admin mode; agents can still use them",
        );
      // a few tools emulated over the preview's in-memory files; the desktop app runs the real Go tools
      await wait(120);
      const files = Object.keys(db.files).sort();
      const num = (s) => s.split("\n");
      switch (name) {
        case "read_file": {
          const p = a.path;
          if (!(p in db.files)) throw new Error(`${p} does not exist`);
          const ls = num(db.files[p]),
            s0 = Math.max(1, a.start_line || 1),
            e0 = Math.min(ls.length, a.end_line || ls.length),
            w = String(e0).length;
          return (
            `== ${p} (lines ${s0}-${e0} of ${ls.length})\n` +
            ls
              .slice(s0 - 1, e0)
              .map((l, i) => `${String(s0 + i).padStart(w)} | ${l}`)
              .join("\n")
          );
        }
        case "list_directory":
          return "./ (workspace root)\n" + files.map((f) => "  " + f).join("\n");
        case "file_search": {
          const re = new RegExp(
            "^" +
              (a.pattern || "*")
                .replace(/[.+^$()|]/g, "\\$&")
                .replace(/\{([^}]*)\}/g, (_, x) => "(" + x.split(",").join("|") + ")")
                .replace(/\*\*\//g, "(.*/)?")
                .replace(/\*\*/g, ".*")
                .replace(/\*/g, "[^/]*")
                .replace(/\?/g, "[^/]") +
              "$",
          );
          const hits = files.filter((f) => re.test(a.pattern?.includes("/") ? f : f.split("/").pop()));
          return hits.length
            ? `${hits.length} files match "${a.pattern}":\n${hits.join("\n")}`
            : `No files match "${a.pattern}".`;
        }
        case "text_search":
        case "find_usages": {
          const q = a.query || a.symbol || "",
            re = new RegExp(
              a.is_regex ? q : q.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"),
              /[A-Z]/.test(q) ? "" : "i",
            );
          let n = 0;
          const out = [];
          for (const f of files) {
            const hits = num(db.files[f])
              .map((l, i) => [i + 1, l])
              .filter(([, l]) => re.test(l));
            if (hits.length) {
              n += hits.length;
              out.push(f + "\n" + hits.map(([i, l]) => `  ${i}: ${l.trim()}`).join("\n"));
            }
          }
          return n
            ? `${n} matches in ${out.length} files for "${q}":\n\n${out.join("\n\n")}`
            : `No matches for "${q}".`;
        }
        case "todo_list":
          return (
            "Todo list:\n" +
            (a.items || [])
              .map((t, i) => `${i + 1}. ${t.status === "done" ? "[x]" : "[ ]"} ${t.title || t}`)
              .join("\n")
          );
      }
      return `${name} runs in the desktop app; the browser preview only emulates read_file, list_directory, file_search, text_search, find_usages and todo_list.`;
    },
    async AdminStatus() {
      return status();
    },
    async CreateAdminKey(name, pass) {
      if (!name?.trim()) throw new Error("enter the admin's name (shown on every tool they publish)");
      if ((pass || "").length < 10) throw new Error("use a passphrase of at least 10 characters");
      if (adm.key) throw new Error("an admin key already exists on this computer; unlock it instead");
      const id =
        "sw1-" +
        hash(name + Date.now())
          .padStart(16, "0")
          .slice(0, 16);
      adm.key = { id, name: name.trim(), pub: btoa(id).padEnd(44, "="), check: hash(pass) };
      unlocked = true;
      savAdm();
      return status();
    },
    async UnlockAdmin(pass) {
      if (!adm.key) throw new Error("there is no admin key on this computer; create one first");
      await wait(400);
      if (hash(pass) !== adm.key.check) throw new Error("wrong passphrase");
      unlocked = true;
      return status();
    },
    async LockAdmin() {
      unlocked = false;
    },
    async AdminPolicySnippet() {
      if (!adm.key) throw new Error("create an admin key first");
      return (
        JSON.stringify(
          { admins: [{ name: adm.key.name, publicKey: adm.key.pub }], allowLocalTrust: false },
          null,
          2,
        ) + "\n"
      );
    },
    async TrustAdminKey() {},
    async UntrustAdminKey() {},
    async ManagedTools() {
      return managedView();
    },
    async SaveManagedTool(e) {
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      if (!/^[a-z][a-z0-9_-]{0,39}$/.test(e.name))
        throw new Error("name must start with a letter and use lowercase letters, digits, - and _ (max 40)");
      const old = adm.managed.find((t) => t.name === e.name);
      const rec = {
        ...clone(e),
        kind: "script",
        scope: "managed",
        managed: {
          version: (old?.managed?.version || 0) + 1,
          signedBy: adm.key.id,
          signer: adm.key.name,
          signedAt: now(),
          status: "verified",
        },
      };
      adm.managed = [...adm.managed.filter((t) => t.name !== e.name), rec].sort((a, b) =>
        a.name.localeCompare(b.name),
      );
      savAdm();
      emit({ type: "workspace.files", summary: "managed tools changed", changes: [] });
      return { ...rec, status: "managed", approved: true };
    },
    async DeleteManagedTool(name) {
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      adm.managed = adm.managed.filter((t) => t.name !== name);
      savAdm();
    },
    // tool files (mirrors internal/core/toolshare.go)
    async ExportTools(names = [], exts = []) {
      if (!names?.length && !exts?.length) throw new Error("choose at least one tool to export");
      const tags = db.toolTags || {};
      const tools = names.map((n) => {
        const e = db.exts.find((x) => x.name === n);
        if (!e || isManaged(n) || (e.kind && e.kind !== "script")) throw new Error(`${n} cannot be exported`);
        const { name, desc, lang, params, secrets, perms, command, script, deps, output, outputBy, prompt } =
          e;
        return {
          name,
          desc,
          lang,
          params,
          secrets,
          perms,
          command,
          script: script || db.files[e.scriptPath] || "",
          deps,
          output,
          outputBy,
          prompt,
          tags: tags[n],
        };
      });
      const extensions = exts.map((id) => ({
        name: id.split("/")[1],
        files: { "extension.mjs": btoa("export default {}\n") },
      }));
      return {
        file: JSON.stringify(
          { format: "specwright-tools", version: 1, exported: now(), tools, extensions },
          null,
          2,
        ),
        warnings: [],
      };
    },
    async PreviewToolImport(data) {
      let b;
      try {
        b = JSON.parse(data);
      } catch (e) {
        throw new Error("not a tool file: " + e.message);
      }
      if (b.format !== "specwright-tools") throw new Error("not a FlowWright tool file");
      if (!b.tools?.length && !b.extensions?.length) throw new Error("the file has no tools");
      const free = (n) => {
        for (let k = 2; ; k++)
          if (!db.exts.some((x) => x.name === n + "-" + k) && !isManaged(n + "-" + k)) return n + "-" + k;
      };
      const tools = (b.tools || []).map((t) => {
        if (!/^[a-z][a-z0-9_-]{0,39}$/.test(t.name || ""))
          throw new Error(`tool ${t.name}: not a valid name`);
        const exists = db.exts.some((x) => x.name === t.name),
          managed = isManaged(t.name);
        return {
          tool: { ...t, files: undefined },
          exists,
          managed,
          suggest: exists || managed ? free(t.name) : "",
          files: Object.keys(t.files || {}).sort(),
        };
      });
      const extensions = (b.extensions || []).map((x) => ({
        name: x.name,
        desc: x.desc,
        tools: x.tools,
        files: Object.keys(x.files || {}).sort(),
        entry: x.files?.["extension.mjs"] ? atob(x.files["extension.mjs"]) : "",
        exists: false,
      }));
      return { tools, extensions };
    },
    async ImportTools(data, actions = {}) {
      const pv = await api.PreviewToolImport(data);
      const res = { imported: [], skipped: [], notes: [] };
      for (const x of pv.extensions) {
        if ((actions["ext:" + x.name] || "import") === "skip") res.skipped.push("extension " + x.name);
        else {
          res.imported.push("extension " + x.name);
          res.notes.push(
            `Copilot extension ${x.name} is in .github/extensions/${x.name}: approve it on the Tools screen`,
          );
        }
      }
      for (const it of pv.tools) {
        let a = actions[it.tool.name] || (it.exists || it.managed ? "skip" : "import"),
          name = it.tool.name;
        if (a === "skip") {
          res.skipped.push(name);
          continue;
        }
        if (a.startsWith("copy:")) name = a.slice(5).trim();
        else if (a === "import" && (it.exists || it.managed))
          throw new Error(`a tool named ${name} already exists`);
        const rec = {
          ...clone(it.tool),
          name,
          kind: "script",
          scope: "project",
          approved: false,
          status: "needs approval",
          scriptPath: `.codegen/tools/project/${name}.${it.tool.lang === "Python" ? "py" : it.tool.lang === "Node.js" ? "js" : "sh"}`,
        };
        delete rec.tags;
        db.files[rec.scriptPath] = rec.script || "";
        const k = db.exts.findIndex((x) => x.name === name);
        if (k >= 0) db.exts[k] = rec;
        else db.exts.push(rec);
        if (it.tool.tags?.length) (db.toolTags ||= {})[name] = it.tool.tags;
        if (it.tool.secrets?.length)
          res.notes.push(
            `${name} needs secret(s) ${it.tool.secrets.map((x) => x.name).join(", ")}: no values come with the file`,
          );
        res.imported.push(name);
      }
      persist();
      return res;
    },
    async SaveExtension(e) {
      if (e.scope === "managed" || e.managed || isManaged(e.name)) refuse(e.name);
      if (!/^[a-z][a-z0-9_-]{0,39}$/.test(e.name))
        throw new Error("name must start with a letter and use lowercase letters, digits, - and _ (max 40)");
      if (e.scope === "global" && !e.lastTest?.pass)
        throw new Error("global tools must pass a test before they can be submitted");
      const rec = {
        ...clone(e),
        kind: e.kind || "script",
        approved: true,
        approvedAt: now(),
        scriptPath: `.codegen/tools/${e.scope === "global" ? "global" : "project"}/${e.name}.${e.lang === "Python" ? "py" : e.lang === "Node.js" ? "js" : "sh"}`,
      };
      rec.command = (rec.command || "").replace(/\S*\.codegen\/tools\/\S+/, rec.scriptPath);
      rec.status = e.scope === "global" ? "in review" : e.lastTest?.pass ? "tested" : "untested";
      db.files[rec.scriptPath] = rec.script || "";
      const k = db.exts.findIndex((x) => x.name === rec.name);
      if (k >= 0) db.exts[k] = rec;
      else db.exts.push(rec);
      persist();
      return rec;
    },
    async ApproveExtension(name) {
      if (isManaged(name)) refuse(name);
      const e = extensions().find((x) => x.name === name);
      if (!e) throw new Error(`no extension named "${name}"`);
      const rec = { ...e, approved: true, status: "untested", approvedAt: now() };
      const k = db.exts.findIndex((x) => x.name === name);
      if (k >= 0) db.exts[k] = rec;
      else db.exts.push(rec);
      persist();
      return rec;
    },
    async ArchiveTool(name) {
      if (isManaged(name)) refuse(name);
      const e = extensions().find((x) => x.name === name);
      if (!e) throw new Error(`no extension named "${name}"`);
      if (e.kind === "npm")
        throw new Error(
          `${name} is the npm script ext:${name} in package.json: delete it there and it disappears from Tools`,
        );
      const d = new Date(),
        p2 = (n) => String(n).padStart(2, "0");
      const path = `.codegen/archive/${d.getFullYear()}${p2(d.getMonth() + 1)}${p2(d.getDate())}-${p2(d.getHours())}${p2(d.getMinutes())}${p2(d.getSeconds())}`;
      if (e.kind === "copilot") {
        const ext = e.dir.split("/").pop(),
          tools = extensions()
            .filter((x) => x.kind === "copilot" && x.dir === e.dir)
            .map((x) => x.name);
        delete cxProject[ext];
        db.exts = db.exts.filter((x) => !(x.kind === "copilot" && x.dir === e.dir));
        persist();
        return { path, tools, moved: [e.dir] };
      }
      db.exts = db.exts.filter((x) => x.name !== name);
      persist();
      return { path, tools: [name], moved: e.scriptPath ? [e.scriptPath] : [] };
    },
    async DeleteExtension(name) {
      if (isManaged(name)) refuse(name);
      db.exts = db.exts.filter((e) => e.name !== name);
      persist();
    },
    async GenerateScript(r) {
      if (!(r.description || "").trim())
        throw new Error(
          r.current ? "describe what to change in the script" : "describe what the script should do",
        );
      await wait(900);
      const lang =
        r.language ||
        (/json|api|http/i.test(r.description)
          ? "node"
          : /csv|data|parse|report/i.test(r.description)
            ? "python"
            : "bash");
      const ext = { bash: ".sh", python: ".py", node: ".mjs" }[lang];
      const slugged =
        r.description
          .toLowerCase()
          .replace(/[^a-z0-9]+/g, "-")
          .replace(/^-|-$/g, "")
          .split("-")
          .slice(0, 4)
          .join("-") || "script";
      const name = r.fileName || slugged + ext;
      const head = {
        bash: "#!/usr/bin/env bash",
        python: "#!/usr/bin/env python3",
        node: "#!/usr/bin/env node",
      }[lang];
      const c = lang === "bash" ? "#" : lang === "python" ? "#" : "//";
      let body =
        lang === "bash"
          ? `set -euo pipefail\n\nif [[ "\${1:-}" == "-h" || "\${1:-}" == "--help" ]]; then\n  echo "usage: $0 [folder]" >&2\n  exit 0\nfi\ndir="\${1:-src}"\n\n# ${r.description}\ngrep -rn "TODO" "$dir" || true\n`
          : lang === "python"
            ? `import sys\n\n\ndef main(argv):\n    if len(argv) < 2 or argv[1] in ("-h", "--help"):\n        print("usage: %s <file>" % argv[0], file=sys.stderr)\n        return 2\n    # ${r.description}\n    with open(argv[1], encoding="utf-8") as f:\n        print(sum(1 for _ in f))\n    return 0\n\n\nif __name__ == "__main__":\n    sys.exit(main(sys.argv))\n`
            : `const [, , arg] = process.argv;\nif (!arg || arg === "-h" || arg === "--help") { console.error("usage: ${name} <url>"); process.exit(2); }\n// ${r.description}\nconst res = await fetch(arg);\nconsole.log(JSON.stringify(await res.json(), null, 2));\n`;
      if (r.current)
        body =
          r.current.split("\n").slice(1).join("\n").replace(/\n*$/, "\n") +
          `${c} Changed: ${r.description}\n`;
      return {
        fileName: name,
        content: r.current ? head + "\n" + body : `${head}\n${c} ${r.description.split("\n")[0]}\n${body}`,
        summary:
          (r.current ? "Updated: " : "") +
          r.description.split("\n")[0] +
          ". Run: .codegen/scripts/" +
          name +
          " --help",
      };
    },
    async GenerateExtensionTrace(r) {
      const t0 = Date.now();
      const tool = await this.GenerateExtension(r);
      const hist = (r.history || [])
        .map(
          (h) =>
            `- revision ${h.revision}${h.ask ? ", asked: " + h.ask : ""}${h.test ? "; test: " + h.test : ""}`,
        )
        .join("\n");
      return {
        tool,
        prompt:
          (r.draft ? "Revise this tool.\n\n" : "Write a tool.\n\nDescription: " + (r.prompt || "") + "\n") +
          (r.change ? "## The developer's instructions\n" + r.change + "\n" : "") +
          (r.failure ? "\nThe test failed: " + (r.failure.summary || "") + "\n" : "") +
          (hist ? "\n## What was tried before\n" + hist + "\n" : "") +
          "\n(browser preview: the desktop app shows the whole prompt)",
        reply: "```json\n" + JSON.stringify(tool, null, 2) + "\n```",
        why: r.draft
          ? r.failure
            ? "Quoted the path argument and pinned the dependency."
            : "Applied: " + (r.change || "")
          : "",
        model: r.model || "default",
        ms: Date.now() - t0,
      };
    },
    async ToolFromReply(text, draft) {
      const m = text.match(/```json\s*(\{[\s\S]*?\})\s*```/);
      if (!m)
        throw new Error("no tool in this answer: ask the AI to end with the whole tool as one JSON object");
      const d = JSON.parse(m[1]);
      const { why, ...rest } = d;
      return {
        tool: {
          ...clone(draft),
          ...rest,
          revision: (draft.revision || 1) + 1,
          status: "untested",
          lastTest: null,
        },
        reply: text,
        why: why || "",
      };
    },
    async GenerateExtension(r) {
      const lang = r.draft ? r.draft.lang : pickRuntime(r.runsIn);
      const lines = r.failure
        ? [
            "Reading the failed test",
            "Finding the cause",
            "Rewriting the script",
            "Re-checking secrets stay out of the code",
          ]
        : r.draft
          ? ["Updating script and parameters", "Re-checking secrets stay out of the prompt"]
          : [
              `Choosing a runtime: ${lang}${r.runsIn === "Auto" ? " (Node.js → Go → Java → Bash)" : ""}`,
              "Writing the script",
              "Defining parameters and secrets",
              "Checking against security-baseline",
            ];
      for (const l of lines) {
        await wait(380);
        emit({ type: "gen.model.text", summary: l });
      }
      await wait(300);
      if (
        r.failure &&
        (r.draft.deps || []).length &&
        r.failure.checks.some((c) => c.label === "Dependencies installed" && !c.ok)
      ) {
        const pin =
          {
            "Node.js": (x) => x + "@8.13.1",
            Python: (x) => x + "==3.2.3",
            Go: (x) => x + "@v5.7.1",
            Java: (x) => x + ":42.7.4",
          }[r.draft.lang] || ((x) => x);
        return {
          ...r.draft,
          deps: r.draft.deps.map((x) => (/(@[\w.^~-]+$|==|:[\w.-]+:[\w.-]+$)/.test(x) ? x : pin(x))),
          revision: (r.draft.revision || 1) + 1,
        };
      }
      if (r.failure) {
        // rewrite from the tool's purpose, keeping its name
        const fresh = makeDraft(r.draft.desc || r.draft.name, lang, []);
        fresh.command = fresh.command.replace("/" + fresh.name + ".", "/" + r.draft.name + ".");
        return {
          ...r.draft,
          ...fresh,
          name: r.draft.name,
          secrets: r.draft.secrets,
          deps: fresh.deps || r.draft.deps,
          script: fresh.script + `\n${lang === "Bash" ? "#" : "//"} fixed after a failed test`,
          revision: (r.draft.revision || 1) + 1,
        };
      }
      if (r.draft) {
        const d = clone(r.draft),
          c = d.lang === "Bash" ? "#" : "//";
        d.script += /timeout/i.test(r.change)
          ? `\n${c} timeout: 30s enforced by the runner`
          : `\n${c} change: ${r.change.trim()}`;
        d.revision = (d.revision || 1) + 1;
        return d;
      }
      return {
        ...makeDraft(r.prompt, lang, r.connects || []),
        kind: "script",
        status: "untested",
        revision: 1,
        prompt: r.prompt,
      };
    },
    async FlowOps() {
      return {
        ops: FLOW_OPS,
        mergeModes: ["concat", "json-object", "json-array", "template"],
        formats: ["md", "txt", "html", "csv", "json"],
        condOps: COND_OPS,
        condMatches: ["all", "any", "none"],
        aggFns: AGG_FNS,
        aggregateModes: ["group", "window"],
        rowFormats: ["auto", "json", "csv", "lines"],
      };
    },
    // --- Chatflows (core/chatflow.go): sessions in memory, answers made up ---
    async Chatflows() {
      return Object.values(db.flows)
        .filter((f) => f.nodes.some((n) => n.type === "chat"))
        .map((f) => {
          const chat = f.nodes.find((n) => n.type === "chat");
          const reach = (id, up) => {
            const seen = new Set();
            const walk = (x) =>
              f.edges
                .filter((e) => (up ? e.to === x : e.from === x))
                .forEach((e) => {
                  const y = up ? e.from : e.to;
                  if (!seen.has(y)) {
                    seen.add(y);
                    walk(y);
                  }
                });
            walk(id);
            return seen;
          };
          const setupIds = reach(chat.id, true);
          return {
            id: f.id,
            name: f.name,
            desc: f.description || "",
            inputs: f.inputs || [],
            skills: f.skills || [],
            starters: (chat.starters || []).filter((x) => x.trim()),
            setup: f.nodes
              .filter((n) => setupIds.has(n.id) && n.type !== "start")
              .map((n) => n.title || n.id),
            tools: f.edges
              .filter((e) => e.from === chat.id)
              .map((e) => {
                const n = f.nodes.find((x) => x.id === e.to);
                const set = reach(n.id, false);
                set.add(n.id);
                return {
                  id: n.id,
                  title: n.title || n.id,
                  steps: f.nodes.filter((x) => set.has(x.id)).map((x) => x.id),
                };
              }),
            vars: (f.vars || []).map((v) => v.name),
            secrets: (f.secrets || []).map((v) => v.name),
            asks: [],
            costLimit: chat.costLimit || 0,
            instructions: (chat.instructions || "").trim(),
            model: chat.model || "",
          };
        });
    },
    async ChatSessions(flow) {
      const c = (db.chats ||= { sessions: [], messages: {}, data: {} });
      return clone(
        c.sessions
          .filter((x) => !flow || x.flow === flow)
          .sort((a, b) => String(b.updated).localeCompare(String(a.updated))),
      );
    },
    async ChatSession(flow, id) {
      const x = (db.chats?.sessions || []).find((s) => s.flow === flow && s.id === id);
      if (!x) throw new Error("no session " + id);
      return clone(x);
    },
    async ChatMessages(flow, id) {
      return clone(db.chats?.messages[flow + "/" + id] || []);
    },
    async ChatData(flow, id, name) {
      return db.chats?.data[flow + "/" + id]?.[name] ?? "";
    },
    // a rough copy of the Go index: CSV-like data is a table, the rest text
    async ChatCatalog(flow, id) {
      const s = db.chats?.sessions.find((x) => x.flow === flow && x.id === id);
      if (!s) throw new Error("no session " + id);
      return (s.data || [])
        .filter((d) => !(d.step || "").startsWith("data."))
        .map((d) => {
          const text = db.chats.data[flow + "/" + id]?.[d.name] ?? "";
          let rows = null;
          try {
            const v = JSON.parse(text);
            if (Array.isArray(v) && v.length && v.every((x) => x && typeof x === "object"))
              rows = [Object.keys(v[0]).join(","), ...v.map(() => "")];
          } catch {
            /* not JSON */
          }
          const lines = rows || text.trim().split("\n");
          const sep = [",", "\t", "|"].find((x) => lines[0].includes(x));
          const table = lines.length > 1 && !!sep;
          return table
            ? {
                name: d.name,
                title: d.title,
                kind: "table",
                table: d.name
                  .replace(/\.[^.]+$/, "")
                  .replace(/[^a-z0-9]+/gi, "_")
                  .toLowerCase(),
                columns: lines[0]
                  .split(sep)
                  .map((n) => n.trim())
                  .filter(Boolean)
                  .map((n) => ({ name: n, type: "TEXT" })),
                rows: lines.length - 1,
                bytes: text.length,
              }
            : {
                name: d.name,
                title: d.title,
                kind: "text",
                passages: Math.max(1, Math.ceil(text.length / 1200)),
                bytes: text.length,
              };
        });
    },
    // Chatflow memory (Go: chatmemory.go): from the mock's own sessions
    async ChatMemoryHints(flow) {
      const c = db.chats || { sessions: [], messages: {} };
      const ss = c.sessions.filter((x) => x.flow === flow);
      const label = (inp) =>
        Object.keys(inp || {})
          .filter((k) => String(inp[k] || "").trim())
          .sort()
          .map((k) => k + " " + String(inp[k]).trim().slice(0, 40))
          .join(" · ");
      const args = new Map();
      for (const x of ss) {
        const l = label(x.inputs);
        if (!l) continue;
        const a = args.get(l) || { inputs: { ...x.inputs }, label: l, uses: 0 };
        a.uses++;
        args.set(l, a);
      }
      const qs = new Map();
      for (const x of ss)
        for (const m of c.messages[flow + "/" + x.id] || [])
          if (m.role === "user" && m.text && !m.text.startsWith("/"))
            qs.set(m.text, (qs.get(m.text) || 0) + 1);
      const open = ss
        .filter((x) => x.messages > 2)
        .slice(0, 1)
        .map((x) => ({ text: "Why did the US slow down?", session: x.id, when: x.updated }));
      return {
        open,
        args: [...args.values()].sort((a, b) => b.uses - a.uses).slice(0, 5),
        questions: [...qs]
          .filter(([, n]) => n >= 2)
          .sort((a, b) => b[1] - a[1])
          .slice(0, 6)
          .map(([q]) => q),
      };
    },
    // a saved query: a question asked in another session that shares two
    // longer words with this one (the Go side matches the recipes' words)
    // memory controls: off per Chatflow, export, clear (the Go side: chatmemoryctl.go)
    async ChatMemoryOff(flow) {
      return !!(db.memoryOff || {})[flow.replace(/-v\d+$/, "")];
    },
    async SetChatMemoryOff(flow, off) {
      (db.memoryOff ||= {})[flow.replace(/-v\d+$/, "")] = !!off;
      persist();
    },
    async ExportChatMemory(flow) {
      const ms = await this.ChatMemory(flow, "");
      const live = ms.filter((m) => m.status !== "forgotten");
      const kinds = [
        ["preference", "Preferences"],
        ["recipe", "Saved queries"],
        ["question", "Questions asked"],
      ];
      return (
        `# What ${flow} remembers\n` +
        kinds
          .map(([k, t]) => {
            const l = live.filter((m) => m.kind === k);
            return l.length ? `\n## ${t}\n\n` + l.map((m) => `- ${m.text}`).join("\n") + "\n" : "";
          })
          .join("")
      );
    },
    async ClearChatMemory(flow) {
      const fam = flow.replace(/-v\d+$/, "");
      const before = (db.memories || []).length;
      db.memories = (db.memories || []).filter((m) => m.family !== fam);
      persist();
      return before - db.memories.length;
    },
    // Settings › Your preferences (the Go side: preferences.go)
    async UserPreferences() {
      return clone(db.userPrefs || { text: "", timezone: "", chats: true, flows: true });
    },
    async SaveUserPreferences(p) {
      const text = String(p.text || "").trim();
      if ([...text].length > 2000)
        throw new Error("keep it under 2000 characters: it goes into every prompt");
      db.userPrefs = { text, timezone: String(p.timezone || "").trim(), chats: !!p.chats, flows: !!p.flows };
      persist();
      return clone(db.userPrefs);
    },
    async ProjectPreferences() {
      return { path: ".codegen/preferences.md", text: "", exists: false };
    },
    async MoveToUserPreferences(flow, id) {
      const m = (db.memories || []).find((x) => x.id === id && x.kind === "preference");
      if (!m) throw new Error("only a preference can be moved to your preferences");
      const p = await this.UserPreferences();
      if (!p.text.split("\n").some((l) => l.trim().toLowerCase() === m.text.toLowerCase()))
        p.text = (p.text + "\n" + m.text).trim();
      m.status = "forgotten";
      return this.SaveUserPreferences(p);
    },
    async ChatRecipeMatch(flow, question) {
      const c = db.chats || { sessions: [], messages: {} };
      const words = (t) => new Set(t.toLowerCase().match(/[a-z]{4,}/g) || []);
      const qw = words(question);
      for (const x of c.sessions.filter((x) => x.flow === flow))
        for (const m of c.messages[flow + "/" + x.id] || []) {
          if (m.role !== "user" || m.text.trim() === question.trim()) continue;
          const n = [...words(m.text)].filter((w) => qw.has(w)).length;
          if (n >= 2)
            return {
              id: "recipe-" + x.id,
              question: m.text,
              sql: "SELECT region, sum(amount) AS total FROM setup_sales GROUP BY region ORDER BY total DESC",
              uses: 1,
              lastUsed: m.at,
            };
        }
      return null;
    },
    // a flow from a saved query (as the Go side builds it: the setup, the
    // query, a table, a report)
    async FlowFromRecipe(flow, recipeId) {
      const src = db.flows[flow];
      if (!src) throw new Error("no flow " + flow);
      const c = db.chats || { sessions: [], messages: {} };
      const s = c.sessions.find((x) => "recipe-" + x.id === recipeId);
      const q = (c.messages[flow + "/" + (s?.id || "")] || []).find((m) => m.role === "user")?.text;
      if (!q) throw new Error("that saved query is not this Chatflow's");
      const chat = (src.nodes || []).find((n) => n.type === "chat");
      const setup = new Set(["start"]);
      for (let grew = true; grew; ) {
        grew = false;
        for (const e of src.edges || [])
          if ((e.to === chat?.id || setup.has(e.to)) && !setup.has(e.from) && e.from !== chat?.id) {
            setup.add(e.from);
            grew = true;
          }
      }
      const steps = [...setup].filter((x) => x !== "start");
      const nodes = (src.nodes || []).filter((n) => setup.has(n.id));
      const maxX = Math.max(0, ...nodes.map((n) => n.x || 0));
      const f = await this.SaveFlow({
        name: q.slice(0, 80),
        description: `Made from a saved query of the Chatflow “${src.name}”: its setup steps, then the query, as a report.`,
        inputs: src.inputs || [],
        context: src.context,
        skills: src.skills || [],
        nodes: [
          ...nodes,
          {
            id: "query",
            type: "transform",
            op: "sql",
            title: "Query",
            x: maxX + 240,
            y: 120,
            template:
              "SELECT region, sum(amount) AS total FROM " +
              (steps[0] || "sales") +
              " GROUP BY region ORDER BY total DESC",
          },
          { id: "table", type: "transform", op: "json-md-table", title: "Table", x: maxX + 480, y: 120 },
          {
            id: "report",
            type: "output",
            format: "md",
            title: "Report",
            x: maxX + 720,
            y: 120,
            template: "# " + q + "\n\n{{steps.table}}\n",
            actions: [{ type: "save", path: "out/report.md" }, { type: "show" }],
          },
        ],
        edges: [
          ...(src.edges || []).filter((e) => setup.has(e.from) && setup.has(e.to)),
          ...steps.map((x) => ({ from: x, to: "query" })),
          { from: "query", to: "table" },
          { from: "table", to: "report" },
        ],
      });
      return f.flow?.id || f.id;
    },
    async RunChatRecipe(flow, id, recipeId) {
      const c = db.chats;
      const sess = c?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      const src = c.sessions.find((x) => "recipe-" + x.id === recipeId);
      const q = (c.messages[flow + "/" + (src?.id || "")] || []).find((m) => m.role === "user");
      if (!q) throw new Error("that saved query is not this Chatflow's");
      const msgs = (c.messages[flow + "/" + id] ||= []);
      msgs.push({ id: "m" + Date.now(), role: "user", text: q.text, at: now() });
      msgs.push({
        id: "m" + (Date.now() + 1),
        role: "assistant",
        at: now(),
        text: "Answered with a saved query, without the AI.\n\n| region | total |\n| --- | --- |\n| EU | 182400 |\n| US | 161000 |\n| APAC | 98200 |\n",
        steps: [{ tool: "data.query", title: "Run the saved query", durationMs: 12 }],
        recipe: recipeId,
        usage: { dataRuns: 1, recipes: 1, durationMs: 12 },
      });
      sess.messages += 2;
      sess.updated = now();
      sess.usage = {
        ...(sess.usage || {}),
        dataRuns: (sess.usage?.dataRuns || 0) + 1,
        recipes: (sess.usage?.recipes || 0) + 1,
      };
      persist();
      emit({ type: "chat.message", flow, session: id, summary: "Answered" });
      return clone(msgs[msgs.length - 1]);
    },
    // memories the mock keeps (preferences only): ChatMemory / UpdateChatMemory
    async ChatMemory(flow, query = "") {
      const fam = flow.replace(/-v\d+$/, "");
      const terms = query.toLowerCase().split(/\s+/).filter(Boolean);
      const kinds = terms.filter((w) => w.startsWith("kind:")).map((w) => w.slice(5));
      const words = terms.filter((w) => !w.includes(":"));
      // the questions asked, as the Go side records them
      const asked = new Map();
      for (const x of (db.chats?.sessions || []).filter((x) => x.flow === flow))
        for (const m of db.chats.messages[flow + "/" + x.id] || [])
          if (m.role === "user" && m.text && !m.text.startsWith("/")) {
            const q = asked.get(m.text) || { uses: 0, lastUsed: m.at };
            asked.set(m.text, { uses: q.uses + 1, lastUsed: m.at, session: x.id });
          }
      const mem = (db.memories ||= []);
      for (const [text, q] of asked) {
        let m = mem.find((x) => x.family === fam && x.kind === "question" && x.text === text);
        if (!m)
          mem.push(
            (m = {
              id: "memq" + mem.length + Date.now(),
              family: fam,
              flow,
              kind: "question",
              text,
              status: "kept",
              created: q.lastUsed,
            }),
          );
        Object.assign(m, q);
      }
      return clone(
        mem
          .filter(
            (m) =>
              (m.family === fam || (m.family === "*" && m.kind === "preference")) &&
              (!terms.length || m.status !== "forgotten") &&
              (!kinds.length || kinds.includes(m.kind)) &&
              words.every((w) => m.text.toLowerCase().includes(w)),
          )
          .map((m) => ({ uses: 1, lastUsed: m.created, ...m }))
          .sort((a, b) => (b.pinned ? 1 : 0) - (a.pinned ? 1 : 0) || (b.uses || 0) - (a.uses || 0)),
      );
    },
    // a summary for each session with an answer (the Go side writes them at session end)
    async ChatSummaries(flow) {
      const ss = (db.chats?.sessions || []).filter((x) => x.flow === flow && x.messages >= 2);
      return ss
        .sort((a, b) => String(b.updated).localeCompare(String(a.updated)))
        .map((x) => ({
          session: x.id,
          flow,
          family: flow,
          argsSig: Object.entries(x.inputs || {})
            .filter(([, v]) => v)
            .map(([k, v]) => k + "=" + v)
            .sort()
            .join(";"),
          summary: `Asked “${x.title}”; EU leads on revenue (€182,400), the US follows (€161,000).`,
          topics: ["revenue by region"],
          openQuestions: x.messages > 2 ? ["Why did the US slow down?"] : [],
          updated: x.updated,
        }));
    },
    async ChatMemorySettings() {
      return { aiSummaries: db.memorySettings?.aiSummaries ?? true };
    },
    async SaveChatMemorySettings(st) {
      db.memorySettings = { aiSummaries: !!st.aiSummaries };
      persist();
      return clone(db.memorySettings);
    },
    async UpdateChatMemory(flow, id, c = {}) {
      const fam = flow.replace(/-v\d+$/, "");
      const m = (db.memories || []).find((x) => x.id === id && (x.family === fam || x.family === "*"));
      if (!m) throw new Error("no memory " + id + " in this Chatflow");
      if (c.everywhere !== undefined && c.everywhere !== null) {
        if (m.kind !== "preference") throw new Error("only a preference can apply to every Chatflow");
        m.family = c.everywhere ? "*" : fam;
        m.flow = flow;
      }
      if (c.status) m.status = c.status;
      if (c.pinned !== undefined && c.pinned !== null) m.pinned = c.pinned;
      if (c.text) m.text = c.text;
      persist();
      return clone(m);
    },
    async StartChatSession(flow, inputs = {}) {
      const info = (await api.Chatflows()).find((f) => f.id === flow);
      if (!info) throw new Error(flow + " is not a Chatflow");
      const c = (db.chats ||= { sessions: [], messages: {}, data: {} });
      const t = new Date();
      const id =
        t.toISOString().slice(0, 19).replace(/[-:]/g, "").replace("T", "-") +
        "-" +
        Math.random().toString(36).slice(2, 8);
      const shown = {};
      for (const i of info.inputs) if (i.type !== "secret") shown[i.name] = inputs[i.name] ?? i.default ?? "";
      const sess = {
        id,
        flow,
        flowName: info.name,
        title: "",
        created: now(),
        updated: now(),
        status: "setup",
        inputs: shown,
        messages: 0,
        data: [],
      };
      c.sessions.push(sess);
      persist();
      setTimeout(() => {
        const k = flow + "/" + id;
        c.data[k] = {};
        for (const step of info.setup) {
          const name = "setup-" + step.toLowerCase().replace(/[^a-z0-9]+/g, "-") + ".json";
          c.data[k][name] = JSON.stringify([
            { region: "EU", revenue: 182400 },
            { region: "US", revenue: 161000 },
          ]);
          sess.data.push({ name, title: step, setup: true, bytes: c.data[k][name].length, at: now() });
        }
        Object.assign(sess, { status: "ready", setupAt: now(), updated: now() });
        persist();
        emit({ type: "chat.session", flow, session: id, status: "ready", summary: "Ready" });
      }, 900);
      return clone(sess);
    },
    async SendChatMessage(flow, id, text, files = []) {
      const c = db.chats;
      const sess = c?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      if (sess.status !== "ready") throw new Error("the session is still setting up");
      const k = flow + "/" + id;
      const msgs = (c.messages[k] ||= []);
      if (!sess.memoryUsed) {
        // what the first prompt takes from memory, as the Go side counts it
        const fam = flow.replace(/-v\d+$/, "");
        const prefs = (db.memories || []).filter(
          (m) => m.family === fam && m.kind === "preference" && m.status !== "forgotten",
        );
        const earlier = c.sessions.filter((x) => x.flow === flow && x.id !== id && x.messages >= 2);
        sess.memoryUsed = {
          preferences: prefs.filter((m) => m.status !== "guessed").length,
          guessed: prefs.filter((m) => m.status === "guessed").length,
          summaries: Math.min(3, earlier.length),
          actions: 0,
          at: now(),
        };
      }
      const q = { id: "m" + Date.now(), role: "user", text: text.trim(), at: now(), files };
      msgs.push(q);
      sess.messages++;
      if (!sess.title) sess.title = text.trim().slice(0, 60);
      sess.updated = now();
      persist();
      const answer =
        `From this session's data (${sess.data.map((d) => d.title).join(", ") || "no setup data"}):\n\n` +
        `| region | revenue |\n| --- | ---: |\n| EU | 182,400 |\n| US | 161,000 |\n\n` +
        `**EU** is ahead on “${text.trim().slice(0, 60)}”.`;
      // the chat runs its first tool (a mock result), shown as a chip
      const info = (await api.Chatflows()).find((f) => f.id === flow);
      const tool = info?.tools?.[0];
      const steps = [];
      if (tool) {
        const dataName = `m${String(sess.messages).padStart(3, "0")}-${tool.id}.json`;
        ((c.data ||= {})[k] ||= {})[dataName] = JSON.stringify(
          [
            { region: "EU", growth: 0.18 },
            { region: "US", growth: 0.06 },
          ],
          null,
          2,
        );
        steps.push({
          tool: tool.id,
          title: tool.title,
          args: { [tool.id + ".question"]: text.trim() },
          data: dataName,
          durationMs: 800,
        });
        setTimeout(
          () =>
            emit({
              type: "chat.step",
              flow,
              session: id,
              tool: tool.id,
              title: tool.title,
              status: "running",
            }),
          200,
        );
        setTimeout(
          () =>
            emit({
              type: "chat.step",
              flow,
              session: id,
              tool: tool.id,
              title: tool.title,
              status: "done",
              durationMs: 800,
              data: dataName,
            }),
          1000,
        );
      }
      // a lasting wish in the question ("in euros", "always …") becomes a
      // guessed preference, as the Go side does from the answer's Remember: line
      const remember = [];
      const pref = /\b(in euros|in dollars|always|never|from now on|leave out|prefer)\b/i.exec(text);
      if (pref) {
        const m = {
          id: "mem" + Date.now(),
          flow,
          family: flow.replace(/-v\d+$/, ""),
          session: id,
          kind: "preference",
          text: /euros/i.test(text)
            ? "Amounts in €"
            : /dollars/i.test(text)
              ? "Amounts in $"
              : text
                  .trim()
                  .replace(/[.!]+$/, "")
                  .slice(0, 120),
          status: "guessed",
          created: now(),
        };
        // a clash (the Go side: chatclash.go): another amount currency
        const other = (db.memories || []).find(
          (x) =>
            x.family === m.family &&
            x.kind === "preference" &&
            x.status !== "forgotten" &&
            /^Amounts in [€$]/.test(x.text) &&
            /^Amounts in [€$]/.test(m.text) &&
            x.text.slice(0, 12) !== m.text.slice(0, 12),
        );
        (db.memories ||= []).push(m);
        remember.push({
          id: m.id,
          text: m.text,
          ...(other ? { clashId: other.id, clashText: other.text } : {}),
        });
      }
      const t0 = tool ? 1100 : 400;
      const parts = answer.split("\n\n");
      parts.forEach((p, i) =>
        setTimeout(
          () => emit({ type: "chat.text", flow, session: id, text: p, summary: p.slice(0, 80) }),
          t0 + i * 350,
        ),
      );
      setTimeout(
        () => {
          // what the answer took (as the Go side measures it)
          const copilot = db.setup?.provider === "copilot";
          const usage = {
            prompts: steps.length + 1,
            modelCalls: steps.length + 2,
            premiumRequests: copilot ? steps.length + 1 : 0,
            inputTokens: 2600 + 900 * steps.length + Math.round(Math.random() * 400),
            outputTokens: 380 + Math.round(Math.random() * 200),
            cachedTokens: 1900 + 700 * steps.length,
            costUsd: copilot ? 0 : 0.004 + 0.002 * steps.length,
            toolRuns: steps.length,
            durationMs: t0 + parts.length * 350 + 200,
          };
          msgs.push({
            id: "m" + Date.now(),
            role: "assistant",
            text: answer,
            at: now(),
            steps,
            followups: ["Why is EU ahead?", "How about last year?", "Chart it by region"],
            remember,
            usage,
            agent: copilot ? "copilot" : "claude",
            model: copilot ? "gpt-5" : "claude-sonnet",
          });
          const su = (sess.usage ||= {});
          for (const [key, v] of Object.entries(usage)) su[key] = (su[key] || 0) + v;
          sess.costUsd = (sess.costUsd || 0) + usage.costUsd;
          sess.tokens = (sess.tokens || 0) + usage.inputTokens + usage.outputTokens;
          sess.messages++;
          sess.updated = now();
          persist();
          emit({ type: "chat.message", flow, session: id, summary: "Answered" });
        },
        t0 + parts.length * 350 + 200,
      );
      return clone(q);
    },
    async StopChatMessage() {},
    async AttachChatFile(flow, id, name, content) {
      const c = db.chats;
      const sess = c?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      const safe = name.replace(/[^A-Za-z0-9._-]+/g, "-");
      const d = {
        name: "file-" + safe,
        title: name,
        step: "attachment",
        bytes: Math.round((content.length * 3) / 4),
        at: now(),
      };
      let text = "";
      try {
        text = atob(content);
      } catch {
        text = "(binary)";
      }
      ((c.data ||= {})[flow + "/" + id] ||= {})[d.name] = text;
      sess.data = [...(sess.data || []).filter((x) => x.name !== d.name), d];
      persist();
      return clone(d);
    },
    async RefreshChatSession(flow, id) {
      const sess = db.chats?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      sess.status = "setup";
      persist();
      emit({ type: "chat.session", flow, session: id, status: "setup", summary: "Refreshing" });
      setTimeout(() => {
        Object.assign(sess, { status: "ready", setupAt: now(), refreshed: true });
        persist();
        emit({ type: "chat.session", flow, session: id, status: "ready", summary: "Refreshed" });
      }, 900);
      return clone(sess);
    },
    async RenameChatSession(flow, id, title) {
      const sess = db.chats?.sessions.find((s) => s.flow === flow && s.id === id);
      if (!sess) throw new Error("no session " + id);
      sess.title = title.trim().slice(0, 60);
      persist();
      return clone(sess);
    },
    async DeleteChatSession(flow, id) {
      const c = db.chats;
      if (c) c.sessions = c.sessions.filter((s) => !(s.flow === flow && s.id === id));
      persist();
    },
    async Flows() {
      return Object.values(db.flows)
        .map(flowSummary)
        .sort((a, b) => String(b.updated).localeCompare(String(a.updated)));
    },
    async LoadFlow(id) {
      if (!db.flows[id]) throw new Error(`no flow "${id}"`);
      // an outside edit the backend had to repair (window.__mockEditFlow(id, { repairs: [...] })): said once
      const repairs = db.flows[id].repairs;
      if (repairs) {
        delete db.flows[id].repairs;
        persist();
      }
      return {
        ...applyStepIDs(clone(db.flows[id])),
        rev: flowRev(db.flows[id]),
        ...(repairs ? { repairs } : {}),
      };
    },
    async NewFlow(name) {
      const id = uniqueFlowId(slug(name));
      db.flows[id] = {
        version: 1,
        id,
        name: name || "New flow",
        inputs: [],
        context: { text: "", files: [] },
        skills: [],
        nodes: [{ id: "start", type: "start", title: "Inputs", x: 40, y: 120 }],
        edges: [],
        updated: new Date().toISOString(),
      };
      persist();
      return clone(db.flows[id]);
    },
    // the AI designer (scripted here: options built from the project's tools by keywords)
    async DesignFlows(r) {
      await wait(1200);
      return designFlows(r);
    },
    async WizardList() {
      await wait(40);
      return Object.values(wizards())
        .map((s) => ({
          id: s.id,
          title: s.title,
          phase: s.phase,
          updated: s.updated,
          drafts: s.drafts.filter((d) => !d.discarded).length,
          unclear: s.requirements.filter((r) => r.status === "not-clear").length,
        }))
        .sort((a, b) => String(b.updated).localeCompare(String(a.updated)));
    },
    async WizardLoad(id) {
      await wait(40);
      return clone(wizGet(id));
    },
    async WizardDelete(id) {
      delete wizards()[id];
      persist();
    },
    async WizardStartWith(request, model, intent) {
      return this.WizardStart(request, model, intent);
    },
    async WizardStart(request, model, intent) {
      if (!String(request || "").trim()) throw new Error("describe what the flow should do");
      const s = {
        ...(intent ? { intent } : {}),
        id: new Date().toISOString().replace(/\D/g, "").slice(0, 14) + "-" + slug(request.slice(0, 40)),
        title: request.slice(0, 80),
        created: now(),
        phase: "requirements",
        request: request.trim(),
        model: model || "",
        requirements: [],
        questions: [],
        spec: { inputs: [], outputs: [], constraints: [], secrets: [] },
        plan: "",
        drafts: [],
        log: [{ at: now(), phase: "requirements", summary: "You described the flow", usage: {} }],
        applied: [],
      };
      await wizUnderstand(s);
      wizUsage(s);
      return wizSave(s);
    },
    async WizardUpdate(id, e) {
      const s = wizGet(id);
      wizEdit(s, e);
      if (e.phase) s.phase = e.phase;
      return wizSave(s);
    },
    async WizardClarify(id, e) {
      const s = wizGet(id);
      wizEdit(s, e);
      await wizUnderstand(s);
      wizUsage(s);
      return wizSave(s);
    },
    async WizardPlan(id, fb) {
      const s = wizGet(id);
      await wizPlan(s, fb);
      wizUsage(s);
      return wizSave(s);
    },
    async WizardDraft(id, n, fb) {
      const s = wizGet(id);
      wizProgress(s, "drafts", `Making ${n} draft flows from the ${s.plan ? "plan" : "request"}`);
      await wait(1500);
      const r = designFlows({ prompt: s.request + " " + (fb || "") });
      const made = r.options.slice(0, Math.max(1, Math.min(4, n || 3))).map((o) => wizAddDraft(s, o));
      wizLog(
        s,
        "drafts",
        `Making ${made.length} draft flows from the ${s.plan ? "plan" : "request"}`,
        "(browser preview) Build flows that follow the plan; try each with sample data.",
        "Drafts: " +
          made.map((d) => `${d.title} (${d.errors ? d.errors + " problems" : "checks out"})`).join("; "),
        1500,
      );
      s.phase = "drafts";
      wizUsage(s);
      return wizSave(s);
    },
    async WizardRevise(id, draftID, fb) {
      const s = wizGet(id),
        p = s.drafts.find((d) => d.id === draftID);
      if (!p) throw new Error(`no draft "${draftID}"`);
      wizProgress(s, "drafts", `Revising ${p.title} v${p.version}`);
      await wait(1300);
      const o =
        designFlows({ prompt: s.request + " " + (fb || "") }).options.find((x) => x.title === p.title) ||
        designFlows({ prompt: s.request }).options[0];
      const d = wizAddDraft(s, { ...o, flow: { ...o.flow, name: p.flow.name } }, p.id, fb);
      wizLog(
        s,
        "drafts",
        `Revising ${p.title} v${p.version}: ${fb || "fix and improve"}`,
        `(browser preview) Revise this draft: ${fb}`,
        `${d.title} v${d.version}: ${d.errors ? "problems" : "checks out"}`,
        1300,
      );
      wizUsage(s);
      return wizSave(s);
    },
    async WizardDiscard(id, draftID, discard) {
      const s = wizGet(id),
        d = s.drafts.find((x) => x.id === draftID);
      if (!d) throw new Error(`no draft "${draftID}"`);
      d.discarded = !!discard;
      return wizSave(s);
    },
    async WizardSaveDraftTest(id, draftID, test) {
      const s = wizGet(id),
        d = s.drafts.find((x) => x.id === draftID);
      if (!d) throw new Error(`no draft "${draftID}"`);
      d.test = test;
      return wizSave(s);
    },
    async WizardRunDraft(id, draftID, o = {}) {
      const s = wizGet(id),
        d = s.drafts.find((x) => x.id === draftID);
      if (!d) throw new Error(`no draft "${draftID}"`);
      const f = {
        ...clone(d.flow),
        id: ("draft-" + s.id + "-" + d.id).slice(0, 60),
        name: d.title + " (draft)",
      };
      const st = startFlowRun(f, {
        inputs: o.inputs || {},
        review: "none",
        trial: { draft: s.id + "/" + d.id },
      });
      d.runs = [...(d.runs || []), st.id];
      wizLog(s, "drafts", `You ran ${d.title} v${d.version} for real (run ${st.id})`);
      wizSave(s);
      return st;
    },
    async WizardApply(id, draftID, name) {
      const s = wizGet(id),
        d = s.drafts.find((x) => x.id === draftID);
      if (!d) throw new Error(`no draft "${draftID}"`);
      const nm = String(name || d.flow.name || d.title).trim();
      const f = {
        ...clone(d.flow),
        id: uniqueFlowId(slug(nm)),
        name: nm,
        description: d.flow.description || d.summary,
        designed: `Made with the flow wizard: “${s.request.slice(0, 200)}”.`,
        context: {
          text:
            "Requirements (from the flow wizard):\n" + s.requirements.map((r) => "- " + r.text).join("\n"),
          files: [],
        },
        skills: d.flow.skills || [],
        updated: new Date().toISOString(),
      };
      // what starts it (core WizIntent.applyStart)
      const it = s.intent || {};
      let starts = "";
      if (it.trigger && ["schedule", "files", "flow"].includes(it.start)) {
        const t = { ...clone(it.trigger), kind: it.start, enabled: true };
        t.id = { schedule: "schedule", files: "files", flow: "after-flow" }[t.kind];
        t.name = { schedule: "Schedule", files: "When files change", flow: "After another flow" }[t.kind];
        const has = (n) => (f.inputs || []).some((x) => x.name === n);
        if (t.kind === "files" && has("changed_files")) t.inputs = { changed_files: "{{trigger.files}}" };
        if (t.kind === "flow" && has("previous_output")) t.inputs = { previous_output: "{{trigger.output}}" };
        f.triggers = [...(f.triggers || []), t];
        starts = ", which starts by itself " + describeTrigger(t, (id) => db.flows[id]?.name || id);
      }
      db.flows[f.id] = f;
      d.applied = f.id;
      s.applied = [...(s.applied || []), { draft: d.id, flow: f.id, at: now() }];
      s.phase = "applied";
      wizLog(s, "apply", `You applied ${d.title} v${d.version} as the flow ${f.name}${starts}`);
      wizSave(s);
      return { flow: clone(f), issues: validateFlow(f) };
    },
    // fixing one step from Run flows (scripted here)
    async FixFlowStep(r) {
      await wait(900);
      return fixFlowStep(r);
    },
    async TryStepFix(fix) {
      const base = await api.FlowRun(fix.runId),
        f = runFlowCopy(base);
      if (!f) throw new Error("the flow is gone");
      const i = f.nodes.findIndex((x) => x.id === fix.stepId);
      if (i < 0) throw new Error(`the step ${fix.stepId} is no longer in the flow`);
      f.nodes[i] = { ...fix.node, id: fix.stepId, x: f.nodes[i].x, y: f.nodes[i].y };
      const errs = validateFlow(f).filter((x) => x.level === "error");
      if (errs.length)
        throw new Error("the changed flow does not check out: " + errs.map((x) => x.message).join(" "));
      const prev = base.trial?.steps || [],
        before = prev.find((x) => x.id === fix.stepId)?.before || fix.before;
      const trial = {
        baseRun: base.trial?.baseRun || base.id,
        steps: [
          ...prev.filter((x) => x.id !== fix.stepId),
          { id: fix.stepId, before, node: fix.node, why: fix.why },
        ],
        reused: [],
      };
      const changed = new Set(trial.steps.map((x) => x.id)),
        li = loopStacks(f),
        order = flowOrder(f),
        anc = (id) => flowAnc(f, id);
      const rerun = new Set();
      for (const c of changed)
        for (const l of li.stack[c] || []) {
          rerun.add(l);
          rerun.add(li.gather[l]);
        }
      const reuse = {};
      for (const id of order) {
        const n = f.nodes.find((x) => x.id === id),
          ps = base.steps.find((x) => x.id === id);
        if (
          changed.has(id) ||
          id === "start" ||
          n.type === "output" ||
          rerun.has(id) ||
          (li.stack[id] || []).length ||
          [...changed].some((c) => anc(id).has(c)) ||
          ps?.status !== "done"
        )
          continue;
        reuse[id] = { output: ps.output || "", branches: ps.branches };
      }
      for (const [l, g] of Object.entries(li.gather))
        if (!!reuse[l] !== !!reuse[g]) {
          delete reuse[l];
          delete reuse[g];
        }
      trial.reused = order.filter((id) => reuse[id]);
      return startFlowRun(f, { inputs: { ...(base.options?.inputs || {}) }, review: "none", reuse, trial });
    },
    async PlanRerun(runId, stepId) {
      const base = await api.FlowRun(runId),
        f = runFlowCopy(base),
        n = f?.nodes.find((x) => x.id === stepId);
      if (!n) throw new Error(`the flow has no step ${stepId}`);
      const changed = new Set([stepId, ...(base.trial?.steps || []).map((x) => x.id)]);
      const reuse = trialReuseM(f, base, changed);
      const title = (id) => f.nodes.find((x) => x.id === id)?.title || id;
      return {
        stepId,
        title: n.title || n.id,
        received: parentsOf(f, stepId)
          .filter((id) => id !== "start")
          .map((id) => ({ id, title: title(id), output: reuse[id]?.output || "", editable: !!reuse[id] })),
        inputs: f.inputs || [],
        values: Object.fromEntries(
          (f.inputs || [])
            .filter((i) => i.type !== "secret")
            .map((i) => [i.name, base.options?.inputs?.[i.name] ?? ""]),
        ),
        reused: flowOrder(f)
          .filter((id) => reuse[id])
          .map(title),
        rerun: flowOrder(f)
          .filter((id) => id !== "start" && !reuse[id])
          .map(title),
      };
    },
    async RerunFromStep(r) {
      const base = await api.FlowRun(r.runId),
        f = runFlowCopy(base);
      if (!f?.nodes.some((x) => x.id === r.stepId) || r.stepId === "start")
        throw new Error(`the flow has no step ${r.stepId} to run from`);
      const trial = {
        baseRun: base.trial?.baseRun || base.id,
        steps: [...(base.trial?.steps || [])],
        from: r.stepId,
        edited: [],
        inputsChanged: [],
      };
      const reuse = trialReuseM(f, base, new Set([r.stepId, ...trial.steps.map((x) => x.id)]));
      const ps = new Set(parentsOf(f, r.stepId));
      for (const [id, out] of Object.entries(r.received || {})) {
        if (!ps.has(id)) throw new Error(`${id} does not give the step its input`);
        if (!reuse[id]) throw new Error(`the result of ${id} cannot be changed here`);
        if (reuse[id].output !== out) {
          reuse[id] = { ...reuse[id], output: out };
          trial.edited.push(id);
        }
      }
      const inputs = { ...(base.options?.inputs || {}) };
      for (const [k, v] of Object.entries(r.inputs || {}))
        if (inputs[k] !== v) {
          inputs[k] = v;
          trial.inputsChanged.push(k);
        }
      trial.reused = flowOrder(f).filter((id) => reuse[id]);
      return startFlowRun(f, { inputs, review: "none", reuse, trial });
    },
    async TryStepEdit(runId, node) {
      const base = await api.FlowRun(runId),
        f = runFlowCopy(base),
        was = f?.nodes.find((x) => x.id === node.id);
      if (!was) throw new Error(`the flow has no step ${node.id}`);
      if (was.type !== node.type)
        throw new Error("a step's kind cannot change here: change it in the designer");
      return api.TryStepFix({
        runId,
        flowId: base.flowId,
        stepId: node.id,
        before: was,
        node,
        why: "Changed by hand",
      });
    },
    async SaveTrialAsVersion(runId) {
      const st = await api.FlowRun(runId);
      if (!st.trial?.steps?.length) throw new Error("this run changed no steps: there is nothing to save");
      const res = await api.SaveFlowVersion(st.flowId, runFlowCopy(st));
      const live = flowLive.get(runId);
      if (live) {
        live.st.trial.applied = true;
        live.st.trial.savedAs = res.flow.id;
      }
      return res;
    },
    async TryVersionOnRun(flowId, runId) {
      const base = await api.FlowRun(runId),
        f = clone(db.flows[flowId]),
        was = runFlowCopy(base);
      if (!f || !was) throw new Error("the flow is gone");
      const same = (a, b) =>
        JSON.stringify({ ...a, x: 0, y: 0 }) === JSON.stringify({ ...b, x: 0, y: 0 }) &&
        parentsOf(f, a.id).sort().join() === parentsOf(was, a.id).sort().join();
      const changed = f.nodes
        .filter((n) => {
          const o = was.nodes.find((x) => x.id === n.id);
          return !o || !same(n, o);
        })
        .map((n) => n.id);
      const reuse = trialReuseM(f, base, new Set(changed));
      const trial = {
        baseRun: base.id,
        against: base.id,
        againstFlow: base.flowId,
        changed,
        steps: [],
        reused: flowOrder(f).filter((id) => reuse[id]),
      };
      return startFlowRun(f, { inputs: { ...(base.options?.inputs || {}) }, review: "none", reuse, trial });
    },
    async VersionRuns(flowId) {
      const fam = familyOf(flowId);
      return clone(
        db.runs.filter(
          (r) =>
            r.step === "flow" &&
            !r.archived &&
            r.workspace === db.root &&
            ["done", "failed"].includes(r.state) &&
            familyOf(r.workflow) === fam,
        ),
      );
    },
    async ApplyStepFix(runId) {
      const st = await api.FlowRun(runId);
      if (!st.trial?.steps?.length) throw new Error("this run is not a trial of a change");
      const f = db.flows[st.flowId];
      if (!f) throw new Error("the flow is gone");
      for (const t of st.trial.steps) {
        const i = f.nodes.findIndex((x) => x.id === t.id);
        if (i < 0) throw new Error(`the step ${t.id} is no longer in the flow`);
        f.nodes[i] = { ...t.node, id: t.id, x: f.nodes[i].x, y: f.nodes[i].y };
      }
      f.updated = new Date().toISOString();
      persist();
      const live = flowLive.get(runId);
      if (live) {
        live.st.trial.applied = true;
        live.st.changes.push("changed " + st.trial.steps.map((t) => t.node.title || t.id).join(", "));
      }
      return { flow: clone(f), issues: validateFlow(f) };
    },
    async SaveFlowVersion(baseID, f) {
      const base = db.flows[baseID];
      if (!base) throw new Error(`no flow "${baseID}"`);
      const family = base.parent || base.id;
      let rev = 2;
      for (const x of Object.values(db.flows))
        if ((x.id === family || x.parent === family) && (x.revision || 0) >= rev) rev = x.revision + 1;
      const name = base.name.replace(/\s*\(v\d+\)$/, "");
      if (!base.revision && !base.parent) base.revision = 1;
      const v = {
        ...clone(f),
        id: uniqueFlowId(slug(name) + "-v" + rev),
        name: `${name} (v${rev})`,
        parent: family,
        revision: rev,
        updated: new Date().toISOString(),
      };
      db.flows[v.id] = v;
      persist();
      return { flow: clone(v), issues: validateFlow(v) };
    },
    async SaveFlow(f) {
      await wait(60);
      f = clone(f);
      if (!f.id) f.id = uniqueFlowId(slug(f.name));
      // the file changed since this copy was loaded: refused, as in Go
      if (f.rev && db.flows[f.id] && flowRev(db.flows[f.id]) !== f.rev)
        throw new Error(
          `flow changed on disk: ${f.name} changed on disk since it was opened here; load the new version, or keep yours to overwrite it`,
        );
      delete f.rev;
      delete f.repairs;
      f.updated = new Date().toISOString();
      // tags and group tidied as the app does (flow/tags.go)
      f.group = String(f.group || "")
        .split("/")
        .map((x) => x.trim().replace(/\s+/g, " "))
        .filter(Boolean)
        .join(" / ");
      f.tags = [
        ...new Set(
          (f.tags || [])
            .map((t) =>
              String(t)
                .toLowerCase()
                .trim()
                .replace(/^#/, "")
                .replace(/[^\p{L}\p{N}_./]+/gu, "-")
                .replace(/^-+|-+$/g, ""),
            )
            .filter(Boolean),
        ),
      ].sort();
      if (!f.group) delete f.group;
      if (!f.tags.length) delete f.tags;
      db.flows[f.id] = f;
      persist();
      return { flow: { ...clone(f), rev: flowRev(f) }, issues: validateFlow(f) };
    },
    async DeleteFlow(id) {
      delete db.flows[id];
      persist();
    },
    // list headings (core/layout.go): kept per project, nothing in the flows or tools
    async ListLayout() {
      const l = ((db.lists ||= {})[db.root] ||= {
        tools: { headings: [], items: {} },
        flows: { headings: [], items: {} },
      });
      return clone(l);
    },
    async SaveListLayout(l) {
      const tidy = (s) => {
        const headings = [];
        for (const h of s?.headings || []) {
          const x = String(h).split(/\s+/).filter(Boolean).join(" ").slice(0, 60);
          if (x && !headings.some((y) => y.toLowerCase() === x.toLowerCase())) headings.push(x);
        }
        const items = {};
        for (const [k, v] of Object.entries(s?.items || {})) if (headings.includes(v)) items[k] = v;
        return { headings, items };
      };
      (db.lists ||= {})[db.root] = { tools: tidy(l.tools), flows: tidy(l.flows) };
      persist();
      return clone(db.lists[db.root]);
    },
    // a tool file's tools, for the Admin screen to publish one (core/toolshare.go)
    async ReadToolFile(data) {
      let b;
      try {
        b = JSON.parse(data);
      } catch (e) {
        throw new Error("not a tool file: " + e.message);
      }
      if (b.format !== "specwright-tools" || !(b.tools || []).length)
        throw new Error("the file has no tools");
      return b.tools.map((t) => ({
        ...t,
        kind: "script",
        scope: "project",
        status: "untested",
        secrets: t.secrets || [],
        params: t.params || [],
      }));
    },
    // chart (builtin/chart.go): a PNG of a chart, saved in the project
    async ChartPNG(svg, path) {
      if (!/data-specwright-chart="1"/.test(svg || ""))
        throw new Error("this is not a FlowWright chart (no chart data in it)");
      const title = ((svg.match(/<title>([^<]*)<\/title>/) || [])[1] || "chart")
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, "-")
        .replace(/^-|-$/g, "");
      return (
        path ||
        `out/charts/${title || "chart"}-${new Date().toISOString().slice(0, 19).replace(/[-:T]/g, "")}.png`
      );
    },
    // ask_user (core/questions.go): questions waiting for the person
    async PendingQuestions() {
      return clone(Object.values(pendingQs));
    },
    async AnswerQuestions(id, answers, recommended) {
      const q = pendingQs[id];
      if (!q) throw new Error("these questions are no longer waiting (answered, timed out or stopped)");
      delete pendingQs[id];
      emit({
        type: "question.resolved",
        run_id: q.run_id,
        id,
        by: recommended ? "person (the recommendations)" : "person",
      });
      const lines = q.questions.map((x) => {
        const a = (answers || []).find((y) => y.id === x.id) || {};
        return `- ${x.question} → ${[...(a.selected || []), a.other ? "Other: " + a.other : ""].filter(Boolean).join(", ") || "(none)"}`;
      });
      emit({ type: "notify", title: "Your answers were sent", message: lines.join("\n") });
    },
    async SetFlowTags(id, tags) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      f.tags = [
        ...new Set(
          (tags || []).map((t) => String(t).trim().toLowerCase().split(/\s+/).join("-")).filter(Boolean),
        ),
      ].sort();
      f.updated = new Date().toISOString();
      persist();
      return clone(f.tags);
    },
    async RenameFlow(id, name) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      name = String(name || "").trim();
      if (!name) throw new Error("give the flow a name");
      let nid = slug(name);
      f.name = name;
      if (nid !== id) {
        nid = uniqueFlowId(nid);
        delete db.flows[id];
        f.id = nid;
        db.flows[nid] = f;
        for (const g of Object.values(db.flows)) {
          for (const t of g.triggers || []) if (t.after?.flow === id) t.after.flow = nid;
          if (g.parent === id) g.parent = nid;
          for (const n of g.nodes || [])
            if (/run_flow$/.test(n.tool || "") && n.args?.flow_id === id) n.args.flow_id = nid;
        }
        const l = (db.lists ||= {})[db.root];
        if (l?.flows?.items?.[id]) {
          l.flows.items[nid] = l.flows.items[id];
          delete l.flows.items[id];
        }
      }
      f.updated = new Date().toISOString();
      persist();
      return {
        flow: clone(f),
        issues: validateFlow(f),
        notes: nid !== id ? [`Renamed: its file is now .codegen/flows/${nid}.json (was ${id}.json).`] : [],
      };
    },
    async RenameTool(old, name) {
      const e = db.exts.find((x) => x.name === old);
      if (!e) throw new Error(`no extension named "${old}"`);
      if (e.kind !== "script" || e.scope !== "project") throw new Error(`${old} cannot be renamed here`);
      if (!/^[a-z][a-z0-9_-]{0,39}$/.test(name))
        throw new Error("a tool name starts with a letter and uses lowercase letters, digits, - and _");
      if (db.exts.some((x) => x.name === name)) throw new Error(`there is already a tool named ${name}`);
      e.command = (e.command || "").split(old).join(name);
      if (e.scriptPath) e.scriptPath = e.scriptPath.split(old).join(name);
      e.name = name;
      for (const g of Object.values(db.flows))
        for (const n of g.nodes || []) {
          if (n.tool === old) n.tool = name;
          for (const a of n.actions || []) if (a.tool === old) a.tool = name;
        }
      if (db.toolTags?.[old]) {
        db.toolTags[name] = db.toolTags[old];
        delete db.toolTags[old];
      }
      const l = (db.lists ||= {})[db.root];
      if (l?.tools?.items?.[old]) {
        l.tools.items[name] = l.tools.items[old];
        delete l.tools.items[old];
      }
      persist();
      return clone(e);
    },
    async ValidateFlow(f) {
      return validateFlow(f);
    },
    async FlowShapes(f, samples) {
      return shapesOf(f, samples);
    },
    async ParseSchema(text) {
      return parseSchema(text);
    },
    async ExportFlow(id) {
      const f = db.flows[id];
      const files = {};
      for (const p of [...f.skills.map((x) => x.path), ...(f.context.files || [])])
        if (p in db.files) files[p] = btoa(unescape(encodeURIComponent(db.files[p])));
      return JSON.stringify(
        { format: "specwright-flow", version: 1, exported: new Date().toISOString(), flow: f, files },
        null,
        2,
      );
    },
    async ImportFlow(text) {
      let b;
      try {
        b = JSON.parse(text);
      } catch (e) {
        throw new Error("not a flow file: " + e.message);
      }
      const f = b.format === "specwright-flow" ? b.flow : b;
      if (!f?.nodes || !f.name) throw new Error("not a FlowWright flow (export one from the Flow designer)");
      f.id = uniqueFlowId(f.id || slug(f.name));
      f.updated = new Date().toISOString();
      db.flows[f.id] = f;
      persist();
      return { flow: clone(f), issues: validateFlow(f), notes: [] };
    },
    async PreviewFlowStep(f, id, d) {
      await wait(80);
      const n = f.nodes.find((x) => x.id === id),
        parents = f.edges.filter((e) => e.to === id).map((e) => e.from);
      const input = parents.map((p) => d.steps?.[p] ?? "").join("\n\n");
      if (n.type === "transform" && n.op === "sql")
        return { error: "the browser preview has no database: the app runs the query on the sample data" };
      try {
        if (n.type === "context") return { output: mockContext(f, n, parents, d, (t) => render(t, d)).pack };
        if (n.type === "merge") {
          if (n.mode === "json-object")
            return {
              output: JSON.stringify(
                Object.fromEntries(
                  parents.map((p) => {
                    const t = f.nodes.find((x) => x.id === p)?.title || p;
                    let v = d.steps[p] ?? "";
                    try {
                      v = JSON.parse(v);
                    } catch {
                      /* text */
                    }
                    return [t, v];
                  }),
                ),
                null,
                2,
              ),
            };
          if (n.mode === "json-array")
            return {
              output: JSON.stringify(
                parents.map((p) => {
                  let v = d.steps[p] ?? "";
                  try {
                    v = JSON.parse(v);
                  } catch {
                    /* text */
                  }
                  return v;
                }),
                null,
                2,
              ),
            };
          if (n.mode === "template") return { output: render(n.template, d) };
          return {
            output: joinText(
              parents.map((p) => d.steps[p] ?? ""),
              (n.separator || "\\n\\n").replace(/\\n/g, "\n"),
            ),
          };
        }
        if (n.type === "loop")
          return {
            output: JSON.stringify(
              splitItems(
                n.source
                  ? render(n.source, { ...d, input: parents.map((p) => d.steps?.[p] ?? "").join("\n") })
                  : parents.map((p) => d.steps?.[p] ?? "").join("\n"),
                n,
              ),
              null,
              2,
            ),
          };
        if (n.type === "gather")
          return {
            output: gatherItems(
              n,
              ["first", "second", "third"].map((it, i) => ({
                item: it,
                output: `(result for item ${i + 1})`,
              })),
              d,
            ),
          };
        if (n.type === "transform")
          return { output: transform(n, n.source ? render(n.source, d) : input, d) };
        if (n.type === "filter" || n.type === "aggregate" || n.type === "decision") {
          const src = n.source ? render(n.source, d) : input,
            rnd = (m) => render(m, d);
          if (n.type === "filter") return { output: filterRows(n, src, rnd) };
          if (n.type === "aggregate") return { output: aggregateRows(n, src, rnd) };
          if (n.decide === "ai")
            return {
              output:
                "→ the AI decides when the flow runs: " +
                [...(n.branches || []).map((b) => b.label || b.id), "Otherwise"].join(", "),
            };
          return {
            output: decide(n, src, rnd)
              .map((b) => {
                const to = f.edges
                  .filter((e) => e.from === n.id && e.branch === b)
                  .map((e) => f.nodes.find((x) => x.id === e.to)?.title || e.to);
                return (
                  "→ " +
                  branchLabel(n, b) +
                  (to.length ? " (runs " + to.join(", ") + ")" : " (nothing is connected to it)")
                );
              })
              .join("\n"),
          };
        }
        if (n.type === "output")
          return { output: convert(n.template ? render(n.template, d) : input, n.format) };
        return {
          error: "tools and AI steps run when the flow runs; enter sample output for this step instead",
        };
      } catch (e) {
        return { error: e.message };
      }
    },
    // flow commands need approval per project (mirrors internal/core/flowcommands.go)
    async FlowCommands(id) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      return flowCmds(f);
    },
    async FlowAIActions(id) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      const hasAI = (f.nodes || []).some(
        (n) =>
          ["ai", "improve", "decision", "context", "filter", "aggregate", "chat", "tool"].includes(n.type) ||
          (n.type === "transform" && n.op === "ai"),
      );
      return { hasAI, allowed: [...(((db.aiOK ||= {})[db.root] ||= {})[id] || [])] };
    },
    async SetFlowAIActions(id, kinds) {
      if (!db.flows[id]) throw new Error(`no flow "${id}"`);
      const bad = (kinds || []).find((k) => !["commands", "flows", "send", "network"].includes(k));
      if (bad) throw new Error("unknown kind of AI action: " + bad);
      ((db.aiOK ||= {})[db.root] ||= {})[id] = [...new Set(kinds || [])].sort();
      persist();
      return this.FlowAIActions(id);
    },
    async ApproveFlowCommands(id, steps) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      const ok = ((db.cmdOK ||= {})[db.root] ||= []);
      const cmds = flowCmds(f).filter((c) => steps.includes(c.step));
      if (!cmds.length) throw new Error("no such command step in this flow");
      for (const c of cmds) if (!ok.includes(c.command.trim())) ok.push(c.command.trim());
      persist();
      return flowCmds(f);
    },
    async RunFlow(id, o = {}) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      const todo = flowCmds(f).filter((c) => !c.approved);
      if (todo.length)
        throw new Error(
          "this flow runs commands that are not approved yet: " +
            todo.map((c) => `${c.title} ($ ${c.command})`).join("; ") +
            ". Review and approve them in Run flows first",
        );
      const errs = validateFlow(f).filter((i) => i.level === "error");
      if (errs.length) throw new Error("fix the flow first: " + errs.map((i) => i.message).join(" "));
      o = { ...o, inputs: { ...(o.inputs || {}) } };
      const secrets = {};
      for (const i of f.inputs) {
        o.inputs[i.name] = inputValue(i, o.inputs[i.name] || "", (o.files || {})[i.name] || []);
        if (i.required && i.type !== "secret" && !o.inputs[i.name].trim() && o.forEach?.input !== i.name)
          throw new Error(`${i.label || i.name} is required`);
        if (i.type === "secret") {
          const label = i.label || i.name,
            src = i.source || "ask",
            r = kcNorm(i.keychain, i.name);
          if (o.forEach?.input === i.name)
            throw new Error(`${label} is a secret: a run cannot repeat once per line of it`);
          let v = o.inputs[i.name];
          if (v && (o.saveSecrets || []).includes(i.name)) kcSetRef(r, v);
          if (!v && (src === "keychain" || src === "auto")) v = kcGetRef(r) || "";
          if (!v && src === "keychain")
            throw new Error(
              `${label}: nothing found in ${kcWhere(r)}. Type it in the run form (tick “Save to Keychain” to keep it), or add it with Keychain Access`,
            );
          if (!v && src === "env") throw new Error(`${label}: the environment variable ${i.env} is not set`);
          if (!v && src === "auto" && i.required)
            throw new Error(
              `${label}: not found in ${kcWhere(r)}${i.env ? " or $" + i.env : ""}; type it in the run form`,
            );
          if (!v && i.required && src === "ask") throw new Error(`${label} is required`);
          if (!v && src === "prompt") v = "prompted-in-preview"; // the desktop app asks in a dialog once the run starts
          secrets[i.name] = v;
          o.inputs[i.name] = v ? SECRET_MASK : "";
        }
      }
      runSecrets.set(o, secrets);
      // a Chatflow runs only its setup (the steps before the Chat step), for a chat or alone
      const chatNode = f.nodes.find((n) => n.type === "chat");
      if (chatNode) {
        const up = new Set(),
          walk = (id) =>
            f.edges
              .filter((e) => e.to === id)
              .forEach((e) => {
                if (!up.has(e.from)) {
                  up.add(e.from);
                  walk(e.from);
                }
              });
        walk(chatNode.id);
        const g = clone(f);
        g.nodes = g.nodes.filter((n) => up.has(n.id));
        g.edges = g.edges.filter((e) => up.has(e.from) && up.has(e.to));
        if (o.chat?.role === "setup-only") return startFlowRun(g, { ...o, chat: { role: "setup-only" } });
        const sess = await api.StartChatSession(id, o.inputs);
        sess.setupRun = "";
        const st = startFlowRun(g, { ...o, chat: { role: "setup", session: sess.id } });
        const rec = db.chats.sessions.find((x) => x.id === sess.id);
        if (rec) rec.setupRun = st.id;
        persist();
        return st;
      }
      return startFlowRun(clone(f), o);
    },
    async FlowRun(id) {
      const l = flowLive.get(id);
      if (l) return l.redact ? l.redact(l.st) : clone(l.st);
      const st = [...(db.events[id] || [])].reverse().find((e) => e.type === "flow.state")?.state;
      if (!st) throw new Error(`no flow run "${id}"`);
      return clone({
        ...st,
        status: ["running", "review", "scheduled"].includes(st.status) ? "interrupted" : st.status,
      });
    },
    // triggers (browser preview: state kept in the mock; runs start when the user presses Run now)
    async FlowTriggers(flowID) {
      await wait(60);
      const out = [];
      for (const f of Object.values(db.flows)) {
        if (flowID && f.id !== flowID) continue;
        for (const t of f.triggers || []) {
          const key = f.id + "/" + t.id,
            st = ((db.trig ||= {})[key] ||= { runs: 0, missed: 0, since: now() });
          const s = t.schedule || {};
          const ok = t.kind === "schedule" && !checkSchedule(s);
          const up = ok ? upcoming(s, new Date(), new Date(st.since), 3, st.runs || 0) : [];
          out.push({
            flowId: f.id,
            flowName: f.name,
            trigger: clone(t),
            state: {
              ...st,
              secrets: undefined,
              nextRun: up[0] ? up[0].toISOString() : "",
              done: ok && !up.length,
              lastStatus: db.runs.find((r) => r.id === st.lastRunId)?.state || st.lastStatus,
              // the folders outside the project a files trigger watches (the part before a wildcard)
              watching:
                t.kind === "files" && t.enabled
                  ? (t.files?.paths || [])
                      .filter((g) => /^[/~]/.test(g.trim()))
                      .map(
                        (g) =>
                          g
                            .trim()
                            .split("/")
                            .filter(
                              (x, i, a) => !/[*?{[]/.test(x) && !a.slice(0, i).some((y) => /[*?{[]/.test(y)),
                            )
                            .join("/") || "/",
                      )
                  : undefined,
            },
            describe:
              t.kind === "schedule"
                ? ok
                  ? describeSchedule(s)
                  : ""
                : describeTrigger(t, (id) => db.flows[id]?.name || id),
            upcoming: up.map((d) => d.toISOString()),
            secretsNeeded: (f.inputs || []).filter((i) => i.type === "secret").map((i) => i.name),
            secretsSaved: Object.keys(st.secrets || {}),
            keyIn: "keychain",
          });
        }
      }
      return out;
    },
    async PreviewSchedule(s) {
      const p = checkSchedule(s);
      if (p) throw new Error(p);
      return upcoming(s, new Date(), new Date(), 5).map((d) => d.toISOString());
    },
    async SaveTriggerSecrets(flowID, triggerID, values) {
      const st = ((db.trig ||= {})[flowID + "/" + triggerID] ||= { runs: 0, missed: 0, since: now() });
      st.secrets ||= {};
      for (const [k, v] of Object.entries(values || {})) {
        if (v) st.secrets[k] = "(encrypted)";
        else delete st.secrets[k];
      }
      persist();
      return Object.keys(st.secrets).sort();
    },
    async RunTriggerNow(flowID, triggerID) {
      const f = db.flows[flowID],
        t = (f?.triggers || []).find((x) => x.id === triggerID);
      if (!t) throw new Error(`the flow ${flowID} has no trigger ${triggerID}`);
      return fireTrigger(f, t, "run now", {}, []);
    },
    async FlowRuns(limit) {
      return clone(
        db.runs
          .filter((r) => r.step === "flow" && !r.archived && r.workspace === db.root)
          .slice(0, limit || 100),
      );
    },
    async DecideFlow(id, d) {
      const l = flowLive.get(id);
      if (!l?.decide) throw new Error("the run is not waiting for a review");
      l.decide(d);
    },
    async StopFlowRun(id) {
      const l = flowLive.get(id);
      if (!l) throw new Error(`run ${id} is not live`);
      l.stop = true;
      if (l.decide) l.decide({ action: "stop" });
    },
    async FlowCredentials(id) {
      const f = db.flows[id],
        used = new Set(
          f.nodes
            .flatMap((n) => [
              n.type === "tool" ? n.tool : null,
              ...(n.actions || []).filter((a) => a.type === "tool").map((a) => a.tool),
            ])
            .filter(Boolean),
        );
      const out = new Map();
      for (const e of [...db.exts, ...adm.managed])
        if (used.has(e.name))
          for (const s of e.secrets || []) {
            const c = out.get(s.name) || { ...infoOf(s), desc: s.desc, tools: [] };
            if (c.via === "ask" && s.name in kcStore) c.via = "keychain";
            c.tools.push(e.name);
            out.set(s.name, c);
          }
      return [...out.values()];
    },
    // the secrets key: the preview pretends there is no keychain, so the
    // file warning and the passphrase lock can be tried
    async SecretKeyStatus() {
      return {
        ...(S_KEY.store === "passphrase" ? S_KEY : { store: "file" }),
        path: "~/.specwright/triggers/key",
      };
    },
    async ProtectSecretKey(pass) {
      if ((pass || "").length < 10) throw new Error("use a passphrase of at least 10 characters");
      Object.assign(S_KEY, { store: "passphrase", locked: false, pass });
      return this.SecretKeyStatus();
    },
    async UnlockSecretKey(pass) {
      if (pass !== S_KEY.pass) throw new Error("wrong passphrase");
      S_KEY.locked = false;
      return this.SecretKeyStatus();
    },
    async LockSecretKey() {
      S_KEY.locked = true;
      return this.SecretKeyStatus();
    },
    async KeychainAvailable() {
      return true;
    },
    // keychain items: SpecWright's own (service "SpecWright", by name) live in kcStore
    async CheckKeychain(ref) {
      const r = kcNorm(ref);
      return { available: true, found: !!kcGetRef(r), where: kcWhere(r) };
    },
    async SaveToKeychain(ref, value) {
      const r = kcNorm(ref);
      if (!r.account || !value) throw new Error("an account and a value are needed");
      if (/[\r\n]/.test(value)) throw new Error("a value saved in the keychain must be on one line");
      kcSetRef(r, value);
    },
    async FlowSecretStatus(id) {
      const f = db.flows[id];
      if (!f) throw new Error(`no flow "${id}"`);
      return f.inputs
        .filter((i) => i.type === "secret")
        .map((i) => {
          const src = i.source || "ask",
            r = kcNorm(i.keychain, i.name),
            kcHas = !!kcGetRef(r),
            envHas = false; // the browser preview has no environment
          const where =
            src === "env"
              ? "$" + (i.env || "")
              : src === "auto" && !kcHas && i.env
                ? kcWhere(r) + " or $" + i.env
                : kcWhere(r);
          return {
            name: i.name,
            source: src,
            found:
              src === "keychain" ? kcHas : src === "env" ? envHas : src === "auto" ? kcHas || envHas : false,
            where: src === "ask" || src === "prompt" ? "" : where,
          };
        });
    },
    async SaveSecretToKeychain(name, value) {
      if (!name || !value) throw new Error("a name and a value are needed");
      kcStore[name] = value;
    },
    async RemoveSecretFromKeychain(name) {
      delete kcStore[name];
    },
    // project secrets: encrypted in the project on the Go side; values never come back
    async ProjectSecrets() {
      const ps = (db.projectSecrets ||= {});
      return Object.keys(ps)
        .sort()
        .map((name) => ({ name, desc: ps[name].desc, updated: ps[name].updated, readable: true }));
    },
    async SetProjectSecret(name, value, desc) {
      if (!/^[A-Za-z_][A-Za-z0-9_.-]{0,127}$/.test(name || ""))
        throw new Error(`name "${name}": start with a letter or _, then letters, digits, _ . or -`);
      const ps = (db.projectSecrets ||= {});
      if (!value && !ps[name]) throw new Error("give " + name + " a value");
      ps[name] = { value: value || ps[name].value, desc: (desc || "").trim(), updated: now() };
      persist();
    },
    async DeleteProjectSecret(name) {
      const ps = (db.projectSecrets ||= {});
      if (!ps[name]) throw new Error("there is no project secret " + name);
      delete ps[name];
      persist();
    },
    async SecretRefUses() {
      const by = {};
      for (const f of Object.values(db.flows || {})) {
        const text = JSON.stringify(f);
        for (const m of text.matchAll(
          /\{\{\s*(project_secret|keychain)\.([A-Za-z_][A-Za-z0-9_.-]*)\s*\}\}/gi,
        )) {
          const store = m[1].toLowerCase(),
            key = store + "." + m[2];
          const u = (by[key] ||= {
            store,
            name: m[2],
            flows: [],
            found: store === "keychain" ? m[2] in kcStore : !!db.projectSecrets?.[m[2]],
          });
          if (!u.flows.includes(f.name)) u.flows.push(f.name);
        }
      }
      return Object.keys(by)
        .sort()
        .map((k) => by[k]);
    },
    async RunResults(id) {
      const r = db.runs.find((x) => x.id === id);
      if (!r) throw new Error(`no run ${id}`);
      const dir = r.results || resultsDir(id);
      const files = Object.keys(db.files)
        .filter((p) => p.startsWith(dir + "/"))
        .map((p) => p.slice(dir.length + 1))
        .sort();
      return { id, dir, abs: db.root + "/" + dir, files, ready: files.length > 0 };
    },
    async RunThread(id) {
      const t = thread(id);
      if (!t.length) throw new Error(`no run ${id}`);
      return clone(t);
    },
    async RecentRuns(limit) {
      return clone(
        db.runs
          .filter((r) => !r.archived && r.workspace === db.root)
          .slice(0, limit || 50)
          .map((r) => digest(r.id)),
      );
    },
    async RevealPath(p) {
      throw new Error("The browser preview cannot open Finder; the desktop app shows " + p + " there.");
    },
    async Libraries() {
      return annotated();
    },
    // the GitHub CLI's account (the preview: a sample one)
    async GitHubUser() {
      return { login: "ana-dev", name: "Ana Developer", first: "Ana" };
    },
    // a GitHub repository's skills (the preview has no network: a sample set)
    async GitHubSkills(link) {
      const g = parseGitHub(link);
      if (!g) throw new Error(`"${link}" is not a GitHub link: use ${GITHUB_HINT}`);
      await wait(700);
      if (/no-skills|docs$/i.test(g.label)) throw new Error(`${g.label} has no skills (no SKILL.md files)`);
      const have = (n) => `.codegen/skills/project/${n}/SKILL.md` in db.files;
      const skills = Object.entries(GH_SAMPLE).map(([name, x]) => ({
        name,
        desc: x.desc,
        path: (g.path ? g.path + "/" : "skills/") + name,
        files: Object.keys(x.files),
        scripts: Object.keys(x.files).filter((f) => f.startsWith("scripts/")).length,
        exists: have(name),
      }));
      return { source: g.link, commit: "3f2a9c1d0b7e", skills };
    },
    async ImportGitHubSkills(r) {
      const g = parseGitHub(r.link);
      if (!g) throw new Error(`"${r.link}" is not a GitHub link`);
      if (!r.names?.length) throw new Error("choose at least one skill to import");
      await wait(500);
      for (const name of r.names) {
        const x = GH_SAMPLE[name];
        if (!x) throw new Error(`${g.label} has no skill ${name}`);
        const dir = `.codegen/skills/project/${name}/`;
        if (dir + "SKILL.md" in db.files) {
          if (!r.replace)
            throw new Error(`the project already has a skill ${name}: tick Replace to overwrite it`);
          recordVer(name, "", "before import");
          for (const f of Object.keys(db.files)) if (f.startsWith(dir)) delete db.files[f];
        }
        for (const [f, c] of Object.entries(x.files)) db.files[dir + f] = c;
        recordVer(name, g.ref || "3f2a9c1", g.link);
      }
      persist();
      return annotated();
    },
    async SkillVersions(name) {
      return vList(projSkill(name));
    },
    async SaveSkillVersion(name, version, note) {
      const l = projSkill(name);
      saveVer(l, (version || "").trim(), "saved", (note || "").trim(), false);
      persist();
      return vList(l);
    },
    async UseSkillVersion(name, version) {
      let l = projSkill(name);
      if (!vmeta(name).versions.some((v) => v.version === version))
        throw new Error(`${name} has no version ${version}`);
      saveVer(l, "", "unsaved changes", "saved before using " + version, true);
      const from = `.codegen/skill-versions/${name}/${version}/`;
      if (!l.dir)
        db.files[l.path] = db.files[from + "SKILL.md"]; // a single-file skill
      else {
        for (const f of Object.keys(db.files)) if (f.startsWith(l.dir + "/")) delete db.files[f];
        for (const f of Object.keys(db.files))
          if (f.startsWith(from)) db.files[l.dir + "/" + f.slice(from.length)] = db.files[f];
      }
      l = projSkill(name);
      Object.assign(vmeta(name), { current: version, hash: snapHash(skillSnap(l)) });
      persist();
      return vList(l);
    },
    async DeleteSkillVersion(name, version) {
      const l = projSkill(name),
        m = vmeta(name);
      if (vList(l).current === version)
        throw new Error(`${version} is the version in use: use another one first`);
      m.versions = m.versions.filter((v) => v.version !== version);
      const dir = `.codegen/skill-versions/${name}/${version}/`;
      for (const f of Object.keys(db.files)) if (f.startsWith(dir)) delete db.files[f];
      persist();
      return vList(l);
    },
    async ManagedLibraries() {
      return clone(adm.libs.map((l) => ({ ...l, status: "verified", source: "app" })));
    },
    async SaveManagedLibrary(name, desc, content) {
      await wait(250);
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      if (!/^[a-z0-9][a-z0-9._-]{0,59}$/.test(name || ""))
        throw new Error(
          "name must start with a lowercase letter or digit and use lowercase letters, digits, '.', '-' and '_' (max 60)",
        );
      if (!content?.trim()) throw new Error("the skill is empty");
      const old = adm.libs.find((l) => l.name === name);
      const dir = `.codegen/skills/global/${name}/`;
      const files = old
        ? old.files || {}
        : Object.fromEntries(
            Object.keys(db.files)
              .filter((f) => f.startsWith(dir) && f !== dir + "SKILL.md")
              .map((f) => [f.slice(dir.length), db.files[f]]),
          );
      const rec = {
        name,
        desc: desc || "",
        content,
        files,
        version: (old?.version || 0) + 1,
        signedBy: adm.key?.id || "sw1-mock",
        signer: adm.key?.name || "Admin",
        signedAt: new Date().toISOString(),
      };
      adm.libs = [...adm.libs.filter((l) => l.name !== name), rec].sort((a, b) =>
        a.name.localeCompare(b.name),
      );
      savAdm();
      return annotated();
    },
    async SaveManagedLibraryFile(name, file, content, oldFile) {
      await wait(200);
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      const ok = (x) =>
        !!x &&
        x !== "SKILL.md" &&
        x.split("/").length <= 6 &&
        x.split("/").every((s) => /^[A-Za-z0-9_][A-Za-z0-9._-]{0,79}$/.test(s));
      if (!ok(file)) throw new Error("folder and file names use letters, digits, '.', '-' and '_'");
      if (!content?.trim()) throw new Error("the file is empty");
      const cur = adm.libs.find((l) => l.name === name);
      if (!cur) throw new Error(`publish the corporate skill ${name} first, then add files to it`);
      const files = { ...(cur.files || {}) };
      if (file in files && oldFile !== file) throw new Error(`${name} already has a file ${file}`);
      if (oldFile && oldFile !== file) delete files[oldFile];
      files[file] = content;
      const rec = {
        ...cur,
        files,
        version: cur.version + 1,
        signedBy: adm.key?.id || "sw1-mock",
        signer: adm.key?.name || "Admin",
        signedAt: new Date().toISOString(),
      };
      adm.libs = adm.libs.map((l) => (l.name === name ? rec : l));
      savAdm();
      return annotated();
    },
    async DeleteManagedLibraryFile(name, file) {
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      const cur = adm.libs.find((l) => l.name === name);
      if (!cur || !(file in (cur.files || {}))) throw new Error(`${name} has no file ${file}`);
      const files = { ...cur.files };
      delete files[file];
      adm.libs = adm.libs.map((l) =>
        l.name === name ? { ...cur, files, version: cur.version + 1, signedAt: new Date().toISOString() } : l,
      );
      savAdm();
      return annotated();
    },
    async DeleteManagedLibrary(name) {
      if (!unlocked) throw new Error("unlock admin mode first (Admin screen)");
      adm.libs = adm.libs.filter((l) => l.name !== name);
      savAdm();
      return annotated();
    },
    async SaveProjectLibrary(r) {
      await wait(150);
      const name = (r.name || "").trim().replace(r.kind === "skill" ? /\.md$/ : /$^/, "");
      if (r.kind === "skill" && !/^[a-z0-9][a-z0-9._-]{0,59}$/.test(name))
        throw new Error(
          "skill names use lowercase letters, digits, '.', '-' and '_' (they become a folder name)",
        );
      if (r.kind === "script" && !/^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$/.test(name))
        throw new Error("script file names use letters, digits, '.', '-' and '_', e.g. gen-dto.sh");
      if (!r.content?.trim()) throw new Error(`the ${r.kind} is empty`);
      let rel = r.kind === "skill" ? `.codegen/skills/project/${name}/SKILL.md` : `.codegen/scripts/${name}`;
      if (r.kind === "skill" && r.oldPath === `.codegen/skills/project/${name}.md`) rel = r.oldPath;
      if (r.oldPath !== rel && rel in db.files) throw new Error(`a ${r.kind} called ${name} already exists`);
      const before = r.kind === "skill" && r.oldPath && libraries().find((l) => l.path === r.oldPath);
      if (before) recordVer(before.name, "", "before edit");
      if (r.kind === "skill" && r.oldPath && r.oldPath !== rel && r.oldPath.endsWith("/SKILL.md")) {
        // a skill folder keeps its docs and scripts
        const from = r.oldPath.replace(/\/SKILL\.md$/, "/"),
          to = rel.replace(/\/SKILL\.md$/, "/");
        for (const f of Object.keys(db.files))
          if (f.startsWith(from) && f !== r.oldPath) {
            db.files[to + f.slice(from.length)] = db.files[f];
            delete db.files[f];
          }
      }
      db.files[rel] = r.content;
      if (r.oldPath && r.oldPath !== rel) {
        delete db.files[r.oldPath];
        const oldName = r.oldPath
            .replace(/\/SKILL\.md$|\.md$/, "")
            .split("/")
            .pop(),
          oldId = `project:${r.kind}:${oldName}`,
          newId = `project:${r.kind}:${name}`;
        db.profile.project = (db.profile.project || []).map((x) => (x === oldId ? newId : x));
      }
      if (r.kind === "skill") recordVer(name, "", "edited");
      persist();
      return annotated();
    },
    async SaveSkillFile(r) {
      await wait(120);
      const clean = (x) =>
        String(x || "")
          .trim()
          .replace(/^\/+|\/+$/g, "");
      const ok = (x) =>
        !!x &&
        x !== "SKILL.md" &&
        x.split("/").length <= 6 &&
        x.split("/").every((s) => /^[A-Za-z0-9_][A-Za-z0-9._-]{0,79}$/.test(s));
      const rel = clean(r.path),
        old = clean(r.oldPath);
      if (!ok(rel))
        throw new Error(
          rel === "SKILL.md"
            ? "SKILL.md is the skill itself; edit it with Edit"
            : "folder and file names use letters, digits, '.', '-' and '_'",
        );
      if (!r.content?.trim()) throw new Error("the file is empty");
      const name = (r.skill || "").trim(),
        dir = `.codegen/skills/project/${name}`;
      if (!(dir + "/SKILL.md" in db.files)) {
        if (`${dir}.md` in db.files) {
          db.files[dir + "/SKILL.md"] = db.files[`${dir}.md`];
          delete db.files[`${dir}.md`];
        } else throw new Error(`there is no project skill called ${name}; create it first`);
      }
      if (old !== rel && dir + "/" + rel in db.files) throw new Error(`${name} already has a file ${rel}`);
      db.files[dir + "/" + rel] = r.content;
      if (old && old !== rel) delete db.files[dir + "/" + old];
      persist();
      return annotated();
    },
    async DeleteSkillFile(skill, file) {
      const k = `.codegen/skills/project/${skill}/${file}`;
      if (!(k in db.files) || file.includes("..")) throw new Error(`${k}: no such file`);
      delete db.files[k];
      persist();
      return annotated();
    },
    async DeleteProjectLibrary(path) {
      if (!/^\.codegen\/(skills\/project|scripts)\//.test(path || "") || path.includes(".."))
        throw new Error(
          /skills\/global/.test(path)
            ? "corporate libraries are managed by an admin; unlock admin mode to change them"
            : `${path} is not a project skill or script`,
        );
      delete db.files[path];
      if (path.endsWith("/SKILL.md")) {
        const d = path.slice(0, -"SKILL.md".length);
        for (const f of Object.keys(db.files)) if (f.startsWith(d)) delete db.files[f];
      }
      persist();
      return annotated();
    },
    // the paths PreviewFile can open (core ExistingFiles)
    async ExistingFiles(paths) {
      const ok = await Promise.all(
        (paths || []).map((p) =>
          this.PreviewFile(p).then(
            () => true,
            () => false,
          ),
        ),
      );
      return (paths || []).filter((_, i) => ok[i]);
    },
    async PreviewFile(path) {
      await wait(80);
      const p = String(path || "")
        .trim()
        .replace(/^[`'"]|[`'"]$/g, "")
        .replace(/^\.\//, "");
      const blob = blobs.get(p) || [...blobs.entries()].find(([k]) => ("/" + k).endsWith("/" + p))?.[1];
      if (blob) {
        const kind = blob.mime.startsWith("image/")
          ? "image"
          : blob.mime === "application/pdf"
            ? "pdf"
            : blob.mime.startsWith("text/")
              ? "text"
              : "binary";
        return {
          path: db.root + "/" + blob.rel,
          rel: blob.rel,
          name: blob.rel.split("/").pop(),
          size: blob.size,
          mod: new Date().toISOString(),
          kind,
          mime: blob.mime,
          ...(kind === "text"
            ? { text: new TextDecoder().decode(Uint8Array.from(atob(blob.b64), (c) => c.charCodeAt(0))) }
            : kind === "binary"
              ? {}
              : { data: blob.b64 }),
        };
      }
      const files = Object.keys(db.files);
      let rel = files.includes(p)
        ? p
        : files.filter((f) => ("/" + f).endsWith("/" + p)).sort((a, b) => a.length - b.length)[0];
      if (!rel) {
        const dir = files.filter((f) => f.startsWith(p.replace(/\/$/, "") + "/"));
        if (dir.length)
          return {
            path: db.root + "/" + p,
            rel: p,
            name: p.split("/").pop(),
            size: 0,
            kind: "dir",
            entries: [
              ...new Set(
                dir.map(
                  (f) =>
                    f.slice(p.length + 1).split("/")[0] + (f.slice(p.length + 1).includes("/") ? "/" : ""),
                ),
              ),
            ],
          };
        throw new Error(
          p.startsWith("/") || p.startsWith("~")
            ? `${p}: the browser preview can only show project files; the desktop app opens any file`
            : `${p} was not found in the project`,
        );
      }
      const text = db.files[rel],
        matches = files.filter((f) => f !== rel && ("/" + f).endsWith("/" + p));
      return {
        path: db.root + "/" + rel,
        rel,
        name: rel.split("/").pop(),
        size: text.length,
        mod: new Date().toISOString(),
        kind: "text",
        mime: "text/plain",
        text,
        matches,
      };
    },
    async SaveAttachment(name, data) {
      await wait(150);
      const b64 = String(data).replace(/^data:[^,]*,/, ""),
        size = Math.floor((b64.length * 3) / 4);
      if (!size) throw new Error("the file is empty");
      const safe =
        (name || "attachment").replace(/[^A-Za-z0-9._-]+/g, "-").replace(/^[-.]+|[-.]+$/g, "") ||
        "attachment";
      const mime = (String(data).match(/^data:([^;,]+)/) || [])[1] || "";
      const kind = mime.startsWith("image/")
        ? "image"
        : mime === "application/pdf" || /\.pdf$/i.test(safe)
          ? "pdf"
          : mime.startsWith("text/")
            ? "text"
            : "file";
      const stamp = new Date().toISOString().replace(/[-:T]/g, "").slice(0, 14);
      const rel = `.codegen/attachments/${stamp.slice(0, 8)}-${stamp.slice(8)}-${safe}`;
      blobs.set(rel, { rel, b64, mime: mime || "application/octet-stream", size });
      return { path: rel, name, size, mime, kind };
    },
    // tool metadata and direct tests (browser preview: rules as in Go, runs simulated)
    async InspectTool(d) {
      await wait(300);
      let base = d;
      let source = "the tool's definition";
      if (d.kind === "copilot" && !(d.params || []).length) {
        base = {
          ...d,
          params: [
            {
              name: "path",
              type: "string",
              required: true,
              desc: "Path to an existing .html file inside the workspace.",
            },
          ],
        };
        source = "the extension's own schema";
      }
      const r = inferParams(base);
      if (base !== d)
        r.changes.unshift({
          param: "*",
          what: `read ${base.params.length} parameter(s) from the extension's schema`,
        });
      return { ...r, source, notes: [] };
    },
    async RefineToolWithAI(d, _model, ask) {
      await wait(1200);
      const { params } = inferParams(d);
      for (const p of params) {
        if (!p.desc) p.desc = `The ${p.name.replace(/_/g, " ")} the tool works on.`;
        if (!p.example)
          p.example =
            p.type === "integer"
              ? "10"
              : p.format === "path"
                ? "README.md"
                : p.format === "directory"
                  ? "src"
                  : p.format === "date"
                    ? "2026-11-01"
                    : (p.enum || [])[0] || "";
      }
      const before = Object.fromEntries((d.params || []).map((p) => [p.name, p]));
      const changes = params
        .filter((p) => JSON.stringify(p) !== JSON.stringify(before[p.name]))
        .map((p) => ({
          param: p.name,
          what: before[p.name]
            ? "described, with an example" +
              (before[p.name].type !== p.type ? `; type ${before[p.name].type} → ${p.type}` : "")
            : "added",
        }));
      const args = Object.fromEntries(
        params.filter((p) => p.required || p.example).map((p) => [p.name, p.example || p.default || "x"]),
      );
      const tests = [
        { name: "Typical call", args, expect: { contains: [], fields: [], fail: false } },
        ...(params.some((p) => p.required)
          ? [{ name: "Refuses a missing argument", args: {}, expect: { fail: true } }]
          : []),
      ];
      changes.push({ param: "tests", what: `${tests.length} test case(s)` });
      return {
        params,
        output: d.output || null,
        tests,
        changes,
        why:
          `(browser preview) Read ${d.script ? "the script" : "the command"} of ${d.name}: what it reads, the values it accepts and what it prints.` +
          (ask ? ` It took your request into account: “${ask.split("\n")[0]}”.` : ""),
        notes: [],
      };
    },
    async SaveToolMeta(name, m) {
      await wait(80);
      const i = db.exts.findIndex((x) => x.name === name);
      if (i < 0) throw new Error(`no tool named ${name}`);
      Object.assign(db.exts[i], {
        params: m.params || [],
        output: m.output || null,
        tests: m.tests || [],
        metaAt: now(),
      });
      persist();
      return clone(db.exts[i]);
    },
    async SaveToolGuide(name, g) {
      await wait(80);
      const i = db.exts.findIndex((x) => x.name === name);
      if (i < 0) throw new Error(`no tool named ${name}`);
      if (db.exts[i].managed) throw new Error("admin-managed tools are changed in the catalog");
      const empty = !g || (!g.summary?.trim() && !g.when?.length && !g.how?.length && !g.examples?.length);
      db.exts[i].guide = empty ? null : { ...clone(g), updated: now() };
      persist();
      return clone(db.exts[i]);
    },
    async GenerateToolGuide(d, _model, ask) {
      await wait(1200);
      const params = d.params || [];
      const ex = (title, text, pick) => ({
        title,
        text,
        args: Object.fromEntries(params.filter(pick).map((p) => [p.name, p.example || p.default || ""])),
        sample: "",
        result: "",
      });
      return {
        why: "Read its parameters and description (preview: a sample guide)" + (ask ? `; asked: ${ask}` : ""),
        guide: {
          summary: d.desc || `Runs ${d.name}.`,
          when: [`You need ${d.name} as one step of a flow.`, "A later step should use what it prints."],
          how: [
            "Fill its required fields; the others keep their defaults.",
            "Use {{input}} or {{input_file}} to give it the previous step's output.",
          ],
          examples: [
            ex("Required fields only", "The smallest call that works.", (p) => p.required),
            ex("Every field", "Every parameter with its example value.", (p) => p.example || p.default),
          ],
        },
      };
    },
    async RunToolExample(d, ex, secrets = {}) {
      const data = {
        input: ex.sample || "",
        input_file: ex.sample ? "/tmp/specwright-example/input.txt" : "",
      };
      const render = (t) =>
        String(t ?? "").replace(/\{\{\s*([a-z_.]+)\s*\}\}/g, (m, v) =>
          v === "input" || v === "sample.buffer_output" || v === "steps.sample" || v === "sample.output"
            ? data.input
            : v === "input_file" || v === "sample.output_file"
              ? data.input_file
              : m,
        );
      const args = Object.fromEntries(Object.entries(ex.args || {}).map(([k, v]) => [k, render(v)]));
      return api.RunToolWith(d, args, secrets, null);
    },
    async RunToolWith(d, args = {}, secrets = {}, expect = null) {
      await wait(500);
      const { args: checked, problems } = checkArgs(d, args);
      if (problems.length)
        return {
          args: checked,
          problems,
          output: "",
          ok: false,
          durationMs: 0,
          checks: [{ label: "The arguments fit the parameters", ok: false, note: problems.join("; ") }],
        };
      const missing = (d.secrets || []).filter(
        (s) => !secrets?.[s.name] && !(s.name in kcStore) && !(s.name in secrets),
      );
      const words = (d.command || "").replace(/\{\{(\w+)\}\}/g, (_, k) =>
        checked[k] === undefined
          ? ""
          : typeof checked[k] === "object"
            ? JSON.stringify(checked[k])
            : String(checked[k]),
      );
      const out =
        d.sampleOutput ||
        `${d.name}: ok\n${Object.entries(checked)
          .map(([k, v]) => `${k} = ${typeof v === "object" ? JSON.stringify(v) : v}`)
          .join("\n")}`;
      const ok = !missing.length;
      const x = expect || {};
      const checks = [
        x.fail
          ? { label: "It fails, as expected", ok: !ok }
          : {
              label: "It runs without an error",
              ok,
              note: ok ? "" : "secrets: " + missing.map((s) => s.name).join(", ") + " has no value",
            },
      ];
      for (const c of x.contains || [])
        checks.push({ label: `The output contains "${c}"`, ok: out.includes(c) });
      return {
        args: checked,
        command: words.trim(),
        output: ok ? out : "",
        error: ok ? "" : "secrets: no value for " + missing.map((s) => s.name).join(", "),
        ok,
        durationMs: 180 + Math.round(Math.random() * 300),
        checks,
      };
    },
    async RunToolTests(d, tests, secretVals = {}) {
      tests = tests || d.tests || [];
      if (!tests.length)
        throw new Error(`${d.name} has no test cases yet: run it with arguments and save the run as one`);
      const out = [];
      for (const t of tests) {
        const run = await api.RunToolWith(d, t.args || {}, secretVals, t.expect || {});
        let pass = run.checks.length > 0 && run.checks.every((c) => c.ok);
        if (t.expect?.fail && run.problems?.length) pass = true;
        out.push({ name: t.name, pass, run });
      }
      // a saved tool's cases are its last test (as the desktop app records it)
      const x = db.exts.find(
        (e) => e.name === d.name && (e.script || "") === (d.script || "") && e.command === d.command,
      );
      if (x && x.kind !== "copilot") {
        const n = out.filter((r) => r.pass).length;
        x.lastTest = {
          pass: n === out.length,
          summary: `${n} of ${out.length} test cases passed (run with arguments, no AI)`,
          checks: out.map((r) => ({ label: "Test case: " + r.name, ok: r.pass })),
          steps: [],
          at: now(),
        };
        if (x.status !== "in review") x.status = x.lastTest.pass ? "tested" : "untested";
        persist();
      }
      return out;
    },
    async TestExtensionWith(d, q, files = []) {
      const r = await api.TestExtension(d, q);
      if (files.length) r.steps.unshift({ k: "attach", v: files.join("\n") });
      return r;
    },
    async TestExtension(d, q) {
      if (!q.trim()) throw new Error("write what you would ask the agent");
      await wait(1600);
      const deps = d.deps || [];
      let installStep = null;
      if (deps.length) {
        const reg = {
          "Node.js": db.pkg?.npm?.registry || "https://registry.npmjs.org/",
          Python: db.pkg?.pip?.indexUrl || "https://pypi.org/simple",
          Go: db.pkg?.go?.proxy || "https://proxy.golang.org,direct",
          Java: db.pkg?.maven?.mirrorUrl || "https://repo.maven.apache.org/maven2",
        }[d.lang];
        const unpinned = deps.filter((x) => !/(@[\w.^~-]+$|==|:[\w.-]+:[\w.-]+$)/.test(x));
        const cmd =
          {
            "Node.js": "$ npm install --no-audit --no-fund --no-package-lock --omit=dev",
            Python: "$ python3 -m venv .venv\n$ .venv/bin/python -m pip install -r requirements.txt",
            Go: "$ go get " + deps.join(" ") + "\n$ go mod tidy\n$ go build -o bin/" + d.name + " .",
            Java: "$ mvn -q -B -s .codegen/cache/maven-settings.xml dependency:copy-dependencies",
          }[d.lang] || "";
        if (!cmd)
          return {
            pass: false,
            steps: [{ k: "out", v: "error: Bash tools cannot declare dependencies" }],
            checks: [{ label: "Dependencies installed", ok: false }],
            output: "",
            at: now(),
            summary: "Failed: Bash tools cannot have dependencies.",
          };
        const proxy = db.pkg?.proxy?.https || db.pkg?.proxy?.http;
        const log = [cmd, `registry: ${reg}${proxy ? " via " + proxy.replace(/:[^:@/]+@/, ":xxxxx@") : ""}`];
        if (unpinned.length) {
          log.push(`error: ${unpinned[0]}: no exact version given; the installer refuses floating versions`);
          return {
            pass: false,
            steps: [
              { k: "install", v: log.join("\n") },
              { k: "out", v: `error: installing ${unpinned.join(", ")} failed` },
            ],
            checks: [{ label: "Dependencies installed", ok: false }],
            output: "",
            at: now(),
            summary: `Failed: installing ${deps.join(", ")} did not work. Check the package names and versions, or the proxy and registry under Packages & proxy.`,
          };
        }
        log.push(...deps.map((x) => "added " + x), "Dependencies installed.");
        installStep = { k: "install", v: log.join("\n") };
      }
      let missing = [],
        secretErr = "";
      try {
        await resolveSecrets(d, d.secrets);
      } catch (e) {
        secretErr = e.message;
        missing = d.secrets || [];
      }
      const call = d.call || {};
      const placeholders = [...(d.command || "").matchAll(/\{\{(\w+)\}\}/g)].map((m) => m[1]);
      const argsOK =
        (d.params || []).every(
          (p) => !p.required || (call[p.name] != null && placeholders.includes(p.name)),
        ) && placeholders.every((n) => (d.params || []).some((p) => p.name === n));
      const prints = /console\.log|echo |printf|print\(|fmt\.Print|System\.out/.test(d.script || "");
      const ran = !missing.length && argsOK;
      const out = missing.length
        ? `secrets: ${secretErr}`
        : !argsOK
          ? "error: arguments do not match the command placeholders"
          : prints
            ? d.sampleOutput || "ok"
            : "(no output)";
      const steps = [
        ...(installStep ? [installStep] : []),
        {
          k: "say",
          v: `Read the tool schema for ${d.name} (${d.params.length} parameter${d.params.length === 1 ? "" : "s"}).`,
        },
        { k: "call", v: JSON.stringify({ tool: d.name, arguments: call }, null, 2) },
        { k: "run", v: "$ " + (d.command || "").replace(/\{\{(\w+)\}\}/g, (_, n) => call[n] ?? "").trim() },
        { k: "out", v: out },
      ];
      const checks = [
        ...(installStep ? [["Dependencies installed", true]] : []),
        ["Agent picked this tool for the request", true],
        ["Arguments match the parameter schema", argsOK],
        ["Exit code 0", ran],
        ["Output answers the request", ran && prints],
        ["No secret values in prompt or output", true],
        ["Finished within 30 s", true],
      ].map(([label, ok]) => ({ label, ok }));
      const pass = checks.every((c) => c.ok);
      const failed = checks
        .filter((c) => !c.ok)
        .map((c) => c.label.toLowerCase())
        .join("; ");
      return {
        pass,
        steps,
        checks,
        output: out,
        at: now(),
        summary: pass
          ? `The tool answered “${q.trim()}” correctly.`
          : `Failed: ${failed}.${missing.length ? ` ${secretErr}.` : ""}`,
      };
    },
    async PackageSettings() {
      db.pkg ||= seed().pkg;
      const pub = clone(db.pkg);
      for (const k of ["http", "https"])
        pub.proxy[k] = (pub.proxy[k] || "").replace(/\/\/([^:@/]+):[^@/]*@/, "//$1:xxxxx@");
      return {
        saved: pub,
        caches: ".codegen/cache/{npm,pip,go-mod,m2}",
        tools: { npm: true, python3: true, go: true, mvn: false, java: false },
        detected: {
          proxy: { http: "", https: "", noProxy: "" },
          caFile: "",
          npm: { registry: "https://registry.npmjs.org/" },
          pip: { indexUrl: "https://pypi.org/simple", extraIndexUrl: "", trustedHost: "" },
          go: {
            proxy: "https://proxy.golang.org,direct",
            private: "",
            noSumDb: "",
            sumDb: "sum.golang.org",
            insecure: "",
            toolchain: "auto",
          },
          maven: { mirrorUrl: "https://repo.maven.apache.org/maven2", mirrorOf: "central" },
        },
      };
    },
    async SavePackageSettings(s) {
      if (!db.speckitAvailable) skDownload(); // proxies set up for the first time: fetch Spec Kit through them
      for (const u of [
        s.proxy.http,
        s.proxy.https,
        s.npm.registry,
        s.pip.indexUrl,
        s.pip.extraIndexUrl,
        s.maven.mirrorUrl,
      ])
        if (u && !/^[a-z]+:\/\/[^/]+/i.test(u))
          throw new Error(`"${u}" is not a URL (want e.g. https://host:port/path)`);
      const old = db.pkg || {};
      const next = clone(s);
      for (const k of ["http", "https"])
        if (/:xxxxx@/.test(next.proxy[k])) next.proxy[k] = old.proxy?.[k] || next.proxy[k];
      db.pkg = next;
      persist();
    },
    async CheckRegistries() {
      await wait(900);
      const s = db.pkg,
        via = s.proxy.https || s.proxy.http || "direct";
      const bad = /127\.0\.0\.1|localhost/.test(via);
      const row = (eco, base, path) => ({
        ecosystem: eco,
        url: base.replace(/\/$/, "") + path,
        ok: !bad,
        status: bad ? "proxyconnect tcp: connection refused" : "200 OK",
        via: via.replace(/:[^:@/]+@/, ":xxxxx@"),
        ms: 80 + Math.round(Math.random() * 300),
      });
      return [
        row("npm", s.npm.registry || "https://registry.npmjs.org", "/-/ping"),
        row("pip", s.pip.indexUrl || "https://pypi.org/simple", "/pip/"),
        row("go", (s.go.proxy || "https://proxy.golang.org").split(",")[0], "/golang.org/x/text/@v/list"),
        row(
          "maven",
          s.maven.mirrorUrl || "https://repo.maven.apache.org/maven2",
          "/org/apache/maven/plugins/maven-dependency-plugin/maven-metadata.xml",
        ),
      ];
    },
    async PickCAFile() {
      return "";
    },
    async SetSecret(name, value) {
      if (value) secrets[name] = value;
      else delete secrets[name];
    },
    async SecretStatus(names) {
      return Object.fromEntries(names.map((n) => [n, ["session", "env"].includes(infoOf({ name: n }).via)]));
    },
    // Settings › Signed-in sites (browser preview: no real Chrome window)
    async BrowserState() {
      return {
        ...mockBrowser,
        domains: [...mockBrowser.domains],
        signIns: mockBrowser.signIns.filter((r) => mockBrowser.domains.includes(r.domain)),
        signInHosts: [...(mockBrowser.signInHosts || [])],
        providers: [
          {
            id: "entra",
            name: "Microsoft Entra ID (Azure AD)",
            hosts: [
              "login.microsoftonline.com",
              "login.microsoft.com",
              "login.windows.net",
              "login.live.com",
              "autologon.microsoftazuread-sso.com",
              "b2clogin.com",
              "ciamlogin.com",
              "login.microsoftonline.us",
              "login.partner.microsoftonline.cn",
            ],
            hint: 'A sign-in lasts 12 hours after you close the window. If Microsoft asks "Stay signed in?", choose Yes: reads then sign in again by themselves for as long as your organization allows. With AD FS, also add your AD FS host.',
          },
          {
            id: "okta",
            name: "Okta",
            hosts: ["okta.com", "oktapreview.com", "okta-emea.com"],
            hint: 'A sign-in lasts 12 hours after you close the window. Tick "Keep me signed in" so reads sign in again by themselves for longer.',
          },
          { id: "google", name: "Google Workspace", hosts: ["accounts.google.com"] },
        ],
      };
    },
    async SetBrowserDomains(domains) {
      const clean = [];
      for (const x of domains || []) {
        const d = String(x)
          .trim()
          .toLowerCase()
          .replace(/^[a-z]+:\/\//, "")
          .replace(/^\*?\./, "")
          .split(/[/?#]/)[0];
        if (!d.includes(".") && d !== "localhost")
          throw new Error(`"${x}" is not a domain (e.g. intranet.example.com)`);
        if (!clean.includes(d)) clean.push(d);
      }
      mockBrowser.domains = clean.sort();
      return this.BrowserState();
    },
    async SetBrowserSignInHosts(hosts) {
      mockBrowser.signInHosts = [...new Set(hosts)].sort();
      return this.BrowserState();
    },
    async BrowserSignIn(url) {
      mockBrowser.signInOpen = true;
      mockBrowser.session = true;
      // "closed" after a while; then the sign-in is checked with a read
      setTimeout(async () => {
        mockBrowser.signInOpen = false;
        const h = new URL(url).hostname;
        mockBrowser.checking = mockBrowser.domains.find((d) => h === d || h.endsWith("." + d)) || "";
        const r = await mockTestRead(url);
        await new Promise((res) => setTimeout(res, 1500));
        mockNoteRead(url, r);
        mockBrowser.checking = "";
      }, 6000);
    },
    async BrowserSignOut() {
      if (mockBrowser.signInOpen) throw new Error("close the sign-in window first");
      mockBrowser.session = false;
      mockBrowser.signIns = [];
    },
    // Test read: not signed in → the site sends the browser to Microsoft's
    // sign-in (a sign-in host or not); signed in → the page
    // a crash report waiting (set localStorage "codegen.mock.crash" to see one)
    // how Metrics works out hours saved (core.HoursSavedRules)
    async SaveStepHours(hours) {
      if (!hours || !Object.keys(hours).length) delete db.stepHours;
      else {
        for (const [k, v] of Object.entries(hours)) {
          if (!(k in HOURS)) throw new Error(`"${k}" is not a spec workflow step`);
          if (v < 0 || v > 1000) throw new Error(`${cap(k)}: give between 0 and 1,000 hours`);
        }
        db.stepHours = { hours, setBy: "Ana Dev", setAt: now() };
      }
      return api.HoursSavedRules();
    },
    async ReportTimeSaved(id, minutes) {
      if (minutes < 0 || minutes > 480) throw new Error("give between 0 and 480 minutes");
      if (!db.ledger.some((e) => e.run_id === id && sourceOf(e) === "ask"))
        throw new Error("only a finished Ask AI answer can be counted");
      db.selfReports ||= {};
      if (minutes) db.selfReports[id] = minutes;
      else delete db.selfReports[id];
      return api.RunHoursSaved(id);
    },
    async HoursSavedRules() {
      const hrs = stepHrs();
      return {
        stepHours: Object.keys(HOURS).map((step) => ({ step, hours: hrs[step] })),
        defaults: Object.entries(HOURS).map(([step, hours]) => ({ step, hours })),
        setBy: db.stepHours?.setBy || "",
        setAt: db.stepHours?.setAt,
        selfReportLimit: 480,
        flowStepMinutes: {
          ai: 20,
          improve: 20,
          context: 15,
          tool: 10,
          merge: 5,
          transform: 5,
          loop: 5,
          gather: 5,
          output: 5,
        },
      };
    },
    async LastCrash() {
      if (!localStorage.getItem("codegen.mock.crash")) return null;
      localStorage.removeItem("codegen.mock.crash");
      return {
        at: new Date(Date.now() - 90e3).toISOString(),
        kind: "app",
        path: "~/Library/Application Support/codegen/crashes/crash-2026-12-08-141502-app.log",
        text: "panic: assignment to entry in nil map\n\ngoroutine 81 [running]:\ncodegen/internal/core.(*Hub).example(...)\n",
      };
    },
    // a clicked link, read for the panel: a signed-in site as the person
    async ReadLinkPage(url) {
      await new Promise((r) => setTimeout(r, 600));
      let u;
      try {
        u = new URL(url);
      } catch {
        return { url, problem: "other", error: "not a web address (http or https)" };
      }
      const h = u.hostname;
      if (mockBrowser.domains.some((d) => h === d || h.endsWith("." + d))) {
        if (!mockBrowser.session)
          return { url, signedIn: true, problem: "signin", error: "the sign-in has expired" };
        return {
          url,
          signedIn: true,
          title: "Release checklist · Team wiki",
          text: "Release checklist\n\n1. Freeze the branch on Monday.\n2. Run the full test suite and the smoke tests on staging.\n3. Ask QA to sign off in the release ticket.\n4. Tag the release and deploy with the pipeline.\n\nOwner: Platform team",
        };
      }
      return {
        url,
        title: "Example page",
        text:
          "This is the text of " + url + " as the app reads it.\n\nThe page itself opens in your browser.",
      };
    },
    // the person's own browser: the preview has none to hand over to
    async OpenURL(url) {
      console.info("[preview] would open in the browser:", url);
    },
    async BrowserTestRead(url) {
      const r = await mockTestRead(url);
      mockNoteRead(url, r);
      return r;
    },
    async SecretInfo(list) {
      return (list || []).map(infoOf);
    },
    async AnswerSecrets(id, values, remember) {
      const r = pendingAsks.get(id);
      if (!r) throw new Error("that request is no longer waiting");
      r({ values, remember });
    },
    async CopilotExtensions() {
      const user = {
        name: "html-formatter",
        source: "user",
        dir: "~/.copilot/extensions/html-formatter",
        entry: "extension.mjs",
        desc: "Formats an existing .html or .htm file in the workspace in place using Prettier.",
        tools: [
          {
            name: "format_html",
            desc: "Format an existing HTML file in the current workspace with Prettier. Modifies the file in place; accepts a workspace-relative or absolute path.",
          },
        ],
        files: [
          "README.md",
          "extension.mjs",
          "formatter.mjs",
          "formatter.test.mjs",
          "package-lock.json",
          "package.json",
          "sdk-loader.mjs",
        ],
        size: 9420,
        deps: { prettier: "3.6.2" },
        modules: true,
      };
      const out = [
        { ...user, inProject: !!cxProject[user.name], projectSame: cxProject[user.name] === "same" },
      ];
      for (const n of Object.keys(cxProject))
        out.push({
          ...user,
          name: n,
          source: "project",
          dir: db.root + "/.github/extensions/" + n,
          modules: true,
          fromUser: n === user.name,
          inProject: false,
          projectSame: false,
        });
      return out;
    },
    async LoadCopilotExtension(name, replace, install) {
      if (cxProject[name] && !replace)
        throw new Error(".github/extensions/" + name + " already exists in this project");
      await wait(install ? 900 : 300);
      cxProject[name] = "same";
      return {
        path: ".github/extensions/" + name,
        tools: name === "html-formatter" ? ["format_html"] : [],
        log: install
          ? [
              "$ npm install --no-audit --no-fund --no-package-lock --omit=dev --loglevel=error",
              "added 1 package in 0.8s",
              "Added .github/extensions/*/node_modules/ to .gitignore.",
            ]
          : [],
      };
    },
    async RemoveCopilotExtension(name) {
      delete cxProject[name];
      db.exts = db.exts.filter((e) => !(e.kind === "copilot" && e.dir === ".github/extensions/" + name));
      return {
        path:
          ".codegen/archive/" + new Date().toISOString().replace(/[-:]/g, "").replace("T", "-").slice(0, 15),
        tools: name === "html-formatter" ? ["format_html"] : [],
        moved: [".github/extensions/" + name],
      };
    },
    async Models() {
      return [
        {
          agent: "claude",
          current: "",
          models: [
            {
              id: "opus",
              label: "Opus",
              note: "Most capable for long, complex coding work",
              tier: "best",
              alias: true,
            },
            {
              id: "fable",
              label: "Fable",
              note: "Frontier reasoning for the hardest problems",
              tier: "best",
              alias: true,
            },
            {
              id: "sonnet",
              label: "Sonnet",
              note: "Fast and strong; a good everyday default",
              tier: "balanced",
              alias: true,
            },
            {
              id: "haiku",
              label: "Haiku",
              note: "Fastest and cheapest, for quick questions",
              tier: "fast",
              alias: true,
            },
            { id: "claude-opus-5-5", label: "Claude Opus 5.5", tier: "best" },
            { id: "claude-fable-5-1", label: "Claude Fable 5.1", tier: "best" },
            { id: "claude-sonnet-5-5", label: "Claude Sonnet 5.5", tier: "balanced" },
            { id: "claude-haiku-5-5", label: "Claude Haiku 5.5", tier: "fast" },
          ],
        },
        {
          agent: "copilot",
          current: "",
          models: [
            { id: "auto", label: "Auto", note: "Copilot picks a model for each request", tier: "auto" },
            { id: "claude-sonnet-5.5", label: "Claude Sonnet 5.5", tier: "balanced" },
            { id: "claude-opus-5.5", label: "Claude Opus 5.5", tier: "best" },
            { id: "gpt-5.6-sol", label: "GPT 5.6 Sol", tier: "balanced" },
          ],
        },
        {
          agent: "mock",
          current: "",
          models: [
            { id: "mock-fast", label: "Mock fast", tier: "fast" },
            { id: "mock-best", label: "Mock best", tier: "best" },
          ],
        },
      ];
    },
    async ProjectPermissions() {
      return permRules.map((r) => ({ ...r }));
    },
    async RemoveProjectPermission(tool, match) {
      const i = permRules.findIndex((r) => r.tool === tool && (r.match || "") === (match || ""));
      if (i >= 0) permRules.splice(i, 1);
    },
    async AnswerPermission(id, decision, note) {
      const r = pendingPerms.get(id);
      if (!r) throw new Error("that request is no longer waiting");
      r({ decision, note });
    },
    async CancelSecrets(id) {
      const r = pendingAsks.get(id);
      if (r) r({ cancel: true });
    },
  };
  for (const m of methods)
    if (!api[m])
      api[m] = async () => {
        throw new Error(m + " is not available in the browser preview");
      };
  return api;
}

// the skills GitHubSkills finds in the preview
const GH_SAMPLE = {
  "pdf-tools": {
    desc: "Fill, merge and split PDF files; extract their text and tables.",
    files: {
      "SKILL.md":
        "---\nname: pdf-tools\ndescription: Fill, merge and split PDF files; extract their text and tables.\n---\n\n# PDF tools\n\nUse scripts/extract.py to pull text out of a PDF.\n",
      "scripts/extract.py": "import sys\nprint(open(sys.argv[1], 'rb').read()[:100])\n",
      "reference.md": "# Reference\n\nForm fields, page ranges.\n",
    },
  },
  "release-notes": {
    desc: "Write release notes from merged pull requests, grouped by area.",
    files: {
      "SKILL.md":
        "---\nname: release-notes\ndescription: Write release notes from merged pull requests, grouped by area.\n---\n\n# Release notes\n\nGroup the changes by area; lead with what users notice.\n",
    },
  },
  "api-style": {
    desc: "Our REST API conventions: naming, errors, paging and versioning.",
    files: {
      "SKILL.md":
        "---\nname: api-style\ndescription: Our REST API conventions: naming, errors, paging and versioning.\n---\n\n# API style\n\nPlural nouns, kebab-case paths, RFC 7807 errors.\n",
      "examples/errors.json": '{ "type": "about:blank", "title": "Not found", "status": 404 }\n',
    },
  },
};

const slug = (s) =>
  s
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .replace(/^[^a-z]+/, "")
    .split("-")
    .slice(0, 3)
    .join("-") || "tool";

// Tool languages "installed" in the preview, in priority order. Auto uses the first.
const RUNTIMES = ["Node.js", "Go", "Bash"];
const pickRuntime = (runsIn) => (runsIn && runsIn !== "Auto" ? runsIn : RUNTIMES[0]);
const EXT = { "Node.js": "js", Go: "go", Java: "java", Python: "py", Bash: "sh" };
const RUN = { "Node.js": "node", Go: "go run", Java: "java", Python: "python3", Bash: "bash" };

// Skeleton in lang that reads the parameters in order and runs body.
function skeleton(lang, name, desc, params, body = {}) {
  const ps = params.map((p) => p.name);
  switch (lang) {
    case "Go":
      return (
        body.Go ||
        `package main\n\n// ${name}: ${desc}\nimport (\n\t"fmt"\n\t"os"\n)\n\nfunc main() {\n${ps.map((p, i) => `\t${p} := arg(${i + 1})\n`).join("")}\tfmt.Println("processed", ${ps[0] || '""'})\n}\n\nfunc arg(i int) string {\n\tif len(os.Args) > i {\n\t\treturn os.Args[i]\n\t}\n\treturn ""\n}\n`
      );
    case "Java":
      return (
        body.Java ||
        `// ${name}: ${desc}\npublic class Tool {\n    public static void main(String[] args) {\n        String ${ps[0] || "input"} = args.length > 0 ? args[0] : "";\n        System.out.println("processed " + ${ps[0] || "input"});\n    }\n}\n`
      );
    case "Python":
      return (
        body.Python ||
        `#!/usr/bin/env python3\n"""${name}: ${desc}"""\nimport sys\n\nprint(f"processed {sys.argv[1]}")\n`
      );
    case "Bash":
      return (
        body.Bash ||
        `#!/usr/bin/env bash\n# ${name}: ${desc}\nset -euo pipefail\n${ps.map((p, i) => `${p}="\${${i + 1}:-}"\n`).join("")}echo "processed $${ps[0] || "1"}"\n`
      );
    default:
      return (
        body["Node.js"] ||
        `// ${name}: ${desc}\nconst [${ps.join(", ")}] = process.argv.slice(2);\n${ps[0] ? `if (!${ps[0]}) { console.error("${ps[0]} is required"); process.exit(2); }\n` : ""}console.log(\`processed \${${ps[0] || '""'}}\`);\n`
      );
  }
}

// a tracked step's items (mirrors core queue.go): the requirements for
// Clarify, Plan and Tasks; the tasks for Implement
function mockQueue(step) {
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

function mockQueueCounts(q) {
  q.open = q.items.filter((x) => !["done", "waived"].includes(x.state)).length;
  q.complete = q.open === 0 && q.items.length > 0;
}

// a feature as SpecRequirements reports it (mirrors internal/trace)
function mockSpecReport() {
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

const EXAMPLES = [
  {
    re: /postgres|sql|database/,
    name: "postgres-query",
    desc: "Run a read-only SQL query against the project's PostgreSQL database and return the rows as JSON.",
    params: [
      { name: "sql", type: "string", required: true, desc: "A single SELECT statement" },
      { name: "limit", type: "number", required: false, desc: "Maximum rows, default 200" },
    ],
    secrets: [{ name: "DATABASE_URL", desc: "postgres://user:password@host:5432/db" }],
    perms: ["network: database host", "read-only queries"],
    deps: {
      "Node.js": ["pg@8.13.1"],
      Python: ["psycopg[binary]==3.2.3"],
      Go: ["github.com/jackc/pgx/v5@v5.7.1"],
      Java: ["org.postgresql:postgresql:42.7.4"],
    },
    sampleTest: "Which tables have a created_at column?",
    call: {
      sql: "SELECT table_name FROM information_schema.columns WHERE column_name = 'created_at'",
      limit: 200,
    },
    sampleOutput: `[\n  { "table_name": "orders" },\n  { "table_name": "order_lines" }\n]`,
    body: {
      "Node.js": `// postgres-query: run a read-only SELECT and print rows as JSON\nconst { Client } = require("pg");\nconst [sql, limit = "200"] = process.argv.slice(2);\nif (!/^\\s*(select|with)\\b/i.test(sql || "")) { console.error("only SELECT statements are allowed"); process.exit(2); }\n(async () => {\n  const db = new Client({ connectionString: process.env.DATABASE_URL, statement_timeout: 20000 });\n  await db.connect();\n  try {\n    await db.query("BEGIN READ ONLY");\n    const { rows } = await db.query(\`SELECT * FROM (\${sql}) q LIMIT \${Number(limit) || 200}\`);\n    console.log(JSON.stringify(rows, null, 2));\n  } finally { await db.end(); }\n})().catch((e) => { console.error(e.message); process.exit(1); });\n`,
    },
  },
  {
    re: /todo|fixme/,
    name: "find-todos",
    desc: "List TODO and FIXME comments under a path, with file and line.",
    params: [
      { name: "path", type: "string", required: true, desc: "Folder or package path to scan" },
      { name: "tags", type: "string", required: false, desc: "Comma-separated tags, default TODO,FIXME" },
    ],
    secrets: [],
    perms: ["read files"],
    sampleTest: "List the TODOs in the orders domain package",
    call: { path: "src/main/java/com/acme/orders", tags: "TODO,FIXME" },
    sampleOutput:
      "src/main/java/com/acme/orders/application/PlaceOrderService.java:19  // TODO publish OrderPlaced via Kafka adapter (T004)\n1 match",
    body: {
      "Node.js": `// find-todos: list TODO/FIXME comments under a path\nconst fs = require("node:fs");\nconst path = require("node:path");\nconst [root, tags = "TODO,FIXME"] = process.argv.slice(2);\nif (!root) { console.error("path is required"); process.exit(2); }\nconst re = new RegExp(\`\\\\b(\${tags.split(",").join("|")})\\\\b\`);\nlet n = 0;\nfunction walk(p) {\n  const st = fs.statSync(p);\n  if (st.isDirectory()) { for (const e of fs.readdirSync(p)) if (!["node_modules", ".git", "target"].includes(e)) walk(path.join(p, e)); return; }\n  fs.readFileSync(p, "utf8").split("\\n").forEach((l, i) => { if (re.test(l)) { console.log(\`\${p}:\${i + 1}  \${l.trim()}\`); n++; } });\n}\nwalk(root);\nconsole.log(\`\${n} match\${n === 1 ? "" : "es"}\`);\n`,
      Bash: `#!/usr/bin/env bash\n# find-todos: list TODO/FIXME comments under a path\nset -euo pipefail\npath="\${1:?path is required}"\ntags="\${2:-TODO,FIXME}"\npattern="$(echo "$tags" | tr ',' '|')"\ngrep -rnE "($pattern)\\b" "$path" || echo "0 matches"\n`,
    },
  },
  {
    re: /jira|ticket|issue/,
    name: "jira-ticket",
    desc: "Fetch a Jira ticket by key: summary, status and acceptance criteria.",
    params: [{ name: "key", type: "string", required: true, desc: "Ticket key, e.g. ORD-142" }],
    secrets: [
      { name: "JIRA_TOKEN", desc: "Jira API token" },
      { name: "JIRA_URL", desc: "Base URL, e.g. https://acme.atlassian.net" },
    ],
    perms: ["network: JIRA_URL only"],
    sampleTest: "What are the acceptance criteria for ORD-142?",
    call: { key: "ORD-142" },
    sampleOutput: `{\n  "key": "ORD-142",\n  "summary": "Reject orders when stock is insufficient",\n  "status": "In Progress"\n}`,
    body: {
      "Node.js": `// jira-ticket: fetch a ticket. Secrets come from the environment, never from the model.\nasync function main() {\nconst key = process.argv[2];\nif (!key) { console.error("key is required"); process.exit(2); }\nconst res = await fetch(\`\${process.env.JIRA_URL}/rest/api/3/issue/\${key}?fields=summary,status\`, {\n  headers: { Authorization: \`Bearer \${process.env.JIRA_TOKEN}\`, Accept: "application/json" },\n  signal: AbortSignal.timeout(10000),\n});\nif (!res.ok) { console.error(\`Jira: \${res.status}\`); process.exit(1); }\nconst { fields: f } = await res.json();\nconsole.log(JSON.stringify({ key, summary: f.summary, status: f.status.name }, null, 2));\n}\nmain().catch((e) => { console.error(e.message); process.exit(1); });\n`,
    },
  },
  {
    re: /test/,
    name: "run-tests",
    desc: "Run unit tests for one package and report only the failures.",
    params: [{ name: "package", type: "string", required: true, desc: "Java package, e.g. com.acme.orders" }],
    secrets: [],
    perms: ["read files", "run build tool"],
    sampleTest: "Are the order service tests passing?",
    call: { package: "com.acme.orders" },
    sampleOutput: "Tests run: 1, Failures: 0, Errors: 0, Skipped: 0\nall tests passed",
    body: {
      "Node.js": `// run-tests: unit tests for one package, failures only\nconst { spawnSync } = require("node:child_process");\nconst pkg = process.argv[2];\nif (!pkg) { console.error("package is required"); process.exit(2); }\nconst r = spawnSync("./mvnw", ["-q", "test", \`-Dtest=\${pkg}.**\`, "-DfailIfNoTests=false"], { encoding: "utf8", timeout: 600000 });\nconst lines = (r.stdout + r.stderr).split("\\n").filter((l) => /FAIL|ERROR|Tests run:/.test(l));\nconsole.log(lines.join("\\n") || "all tests passed");\nprocess.exit(r.status ?? 1);\n`,
    },
  },
  {
    re: /depend|vulnerab|cve|security/,
    name: "dep-audit",
    desc: "Check dependencies for known vulnerabilities and list the high and critical ones.",
    params: [
      {
        name: "minSeverity",
        type: "enum(low,medium,high,critical)",
        required: false,
        desc: "Lowest severity to report, default high",
      },
    ],
    secrets: [{ name: "NVD_API_KEY", desc: "NVD API key for faster lookups" }],
    perms: ["read files", "network: nvd.nist.gov"],
    sampleTest: "Do we have any critical vulnerabilities?",
    call: { minSeverity: "critical" },
    sampleOutput: "no dependencies at or above critical",
    body: {
      "Node.js": `// dep-audit: OWASP dependency-check, filtered by severity\nconst { spawnSync } = require("node:child_process");\nconst fs = require("node:fs");\nconst min = process.argv[2] || "high";\nconst order = ["low", "medium", "high", "critical"];\nconst r = spawnSync("./mvnw", ["-q", "org.owasp:dependency-check-maven:check", \`-DnvdApiKey=\${process.env.NVD_API_KEY}\`, "-Dformat=JSON"], { stdio: "inherit" });\nif (r.status) process.exit(r.status);\nconst rep = JSON.parse(fs.readFileSync("target/dependency-check-report.json", "utf8"));\nconst hits = rep.dependencies.flatMap((d) => (d.vulnerabilities || []).filter((v) => order.indexOf(v.severity.toLowerCase()) >= order.indexOf(min)).map((v) => \`\${d.fileName}: \${v.name} (\${v.severity})\`));\nconsole.log(hits.join("\\n") || \`no dependencies at or above \${min}\`);\n`,
    },
  },
];

// tools with dependencies live in their own folder (same layout as the Go hub)
function folderCommand(lang, name, params) {
  const d = `.codegen/tools/project/${name}`;
  const run = {
    "Node.js": `node ${d}/index.js`,
    Python: `${d}/.venv/bin/python ${d}/main.py`,
    Go: `${d}/bin/${name}`,
    Java: `java -cp ${d}/lib/* ${d}/Tool.java`,
  }[lang];
  return run + " " + params.map((p) => `{{${p.name}}}`).join(" ");
}

function makeDraft(prompt, lang, connects) {
  const p = prompt.toLowerCase();
  const ex = EXAMPLES.find((e) => e.re.test(p));
  const name = ex ? ex.name : slug(prompt);
  const params = ex
    ? clone(ex.params)
    : [{ name: "input", type: "string", required: true, desc: "What to work on" }];
  const desc = ex ? ex.desc : prompt.trim().replace(/\.$/, "") + ".";
  const file = lang === "Python" ? name.replace(/-/g, "_") : name;
  return {
    name,
    desc,
    lang,
    params,
    secrets: ex
      ? clone(ex.secrets)
      : connects.includes("rest") || connects.includes("db")
        ? [
            {
              name: name.toUpperCase().replace(/-/g, "_") + "_TOKEN",
              desc: "Credential for the connected system",
            },
          ]
        : [],
    perms: ex ? ex.perms : connects.includes("rest") ? ["network"] : ["read files"],
    command: `${RUN[lang] || "bash"} .codegen/tools/${file}.${EXT[lang] || "sh"} ${params.map((x) => `{{${x.name}}}`).join(" ")}`,
    script: skeleton(lang, name, desc, params, ex?.body),
    sampleTest: ex ? ex.sampleTest : "Use the tool on the orders service",
    call: ex ? clone(ex.call) : { input: "orders-service" },
    sampleOutput: ex ? ex.sampleOutput : "processed orders-service",
    ...(ex?.deps?.[lang] ? { deps: [...ex.deps[lang]], command: folderCommand(lang, name, params) } : {}),
  };
}
