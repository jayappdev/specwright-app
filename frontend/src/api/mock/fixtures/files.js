// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// The sample project's files, what each Spec step writes, and the scripted agent's moves.
export const FILES = {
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

export const WRITES = {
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

export const SCRIPT = {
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
