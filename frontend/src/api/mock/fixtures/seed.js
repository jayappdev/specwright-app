// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// The preview's starting workspace: profile, workflow, runs, tools and files.
import { clone } from "../util.js";
import { FILES } from "./files.js";
import { specKit } from "./tracks.js";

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
export function seed() {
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
    // past runs of the sample flow, a few minutes to weeks old (Flows › Runs › When)
    runs: [
      [3, "done"],
      [5 * 60, "done"],
      [2 * 1440, "failed"],
      [10 * 1440, "done"],
      [40 * 1440, "done"],
    ].map(([minutes, state], i) => ({
      id: `flow-sample-${i + 1}`,
      workspace: "~/src/orders-service",
      workflow: "todo-report",
      step: "flow",
      agent: "mock",
      model: "",
      state,
      started: new Date(Date.now() - minutes * 60e3).toISOString(),
      usage: {},
      kind: "flow",
      title: "TODO report",
      ask: "path: src/main/java",
    })),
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
