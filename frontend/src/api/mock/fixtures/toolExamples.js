// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// Sample tools the preview drafts from a prompt.
export const EXAMPLES = [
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
