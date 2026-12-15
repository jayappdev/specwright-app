// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// Tool drafts the preview's AI "writes": a skeleton per language.
import { clone } from "./util.js";
import { EXAMPLES } from "./fixtures/toolExamples.js";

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
export const RUNTIMES = ["Node.js", "Go", "Bash"];
export const pickRuntime = (runsIn) => (runsIn && runsIn !== "Auto" ? runsIn : RUNTIMES[0]);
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

export function makeDraft(prompt, lang, connects) {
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
