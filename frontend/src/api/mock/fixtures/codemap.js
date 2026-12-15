// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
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
export const MOCK_BASE = {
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
export function mockCodeMap(db) {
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
