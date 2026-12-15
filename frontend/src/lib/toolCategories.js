// Tool categories (core: toolcategory.go): what kind of job a tool does.
// The backend works out a project tool's category until someone sets it;
// built-in tools have a fixed one. Screens group tools by them.

export const CATEGORIES = [
  {
    id: "connector",
    label: "Connectors",
    one: "Connector",
    desc: "Reach systems outside the project to fetch or post data: web pages, APIs, databases (Postgres, Snowflake…).",
  },
  {
    id: "transformer",
    label: "Data transformers",
    one: "Data transformer",
    desc: "Turn data into another form: diagrams ⇄ text, Markdown → HTML, tables, charts, documents.",
  },
  {
    id: "knowledge",
    label: "Knowledge",
    one: "Knowledge",
    desc: "Find and read what the project knows: files, docs, knowledge bases, the Workflow Studio guide.",
  },
  {
    id: "action",
    label: "Actions",
    one: "Action",
    desc: "Change the workspace or run something: edit files, run commands and tests.",
  },
];

export const categoryOf = (cats, key) => cats?.[key]?.category || "action";

// groupByCategory: [[category, items]] in the categories' order, empty ones left out
export function groupByCategory(items, cats, keyOf = (t) => t.key || t.name) {
  return CATEGORIES.map((c) => [c, items.filter((t) => categoryOf(cats, keyOf(t)) === c.id)]).filter(
    ([, list]) => list.length,
  );
}

// the browser preview's stand-in for the backend's guess (same idea, fewer words)
/** @type {[string, RegExp][]} */
const WORDS = [
  [
    "connector",
    /\b(https?|api|rest|url|fetch|download|upload|post|send|email|slack|jira|confluence|github|s3|database|db|sql|postgres|mysql|snowflake|bigquery|mongo|redis|kafka|salesforce|sharepoint|crm|warehouse|sonar|gate)\b/g,
  ],
  [
    "transformer",
    /\b(convert|transform|translate|render|format|parse|diagram|mermaid|markdown|md|html|pdf|docx|csv|json|xml|yaml|chart|table|report|template|dto)\b/g,
  ],
  ["knowledge", /\b(search|docs|documentation|knowledge|wiki|index|lookup|guide|glossary|reference|faq)\b/g],
  [
    "action",
    /\b(build|deploy|run|test|lint|compile|generate|gen|scan|migrate|release|create|update|delete|install)\b/g,
  ],
];
export function guessCategory(name = "", desc = "") {
  const n = name.toLowerCase().replace(/[-_.]/g, " "),
    d = desc.toLowerCase();
  let best = "action",
    score = 0;
  for (const [c, re] of WORDS) {
    const s = 2 * (n.match(re) || []).length + (d.match(re) || []).length;
    if (s > score) [best, score] = [c, s];
  }
  return best;
}

const BUILTIN = {
  connector: ["fetch_webpage", "http_request", "http_batch", "query_data", "notify"],
  transformer: [
    "chart",
    "spreadsheet",
    "table",
    "json_report",
    "dashboard",
    "presentation",
    "export_doc",
    "template_render",
    "validate_data",
    "data_diff",
    "file_compare",
    "jsonata",
  ],
  knowledge: [
    "read_file",
    "list_directory",
    "file_search",
    "text_search",
    "find_usages",
    "workspace_changes",
    "secret_scan",
    "git",
    "app_guide",
    "search_knowledge",
    "save_knowledge",
  ],
};
// as builtinCat in internal/core/toolcategory.go: a tool not listed goes by
// its group (web → connector, chart → transformer, read and search →
// knowledge, the rest → action)
const BY_GROUP = { web: "connector", chart: "transformer", read: "knowledge", search: "knowledge" };
export const builtinCategory = (name, group = "") =>
  Object.keys(BUILTIN).find((c) => BUILTIN[c].includes(name)) || BY_GROUP[group] || "action";
