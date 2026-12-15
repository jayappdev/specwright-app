package builtin

import (
	"strings"
	"testing"
)

const petstore = `openapi: 3.0.3
info: {title: Shop, version: "2.1"}
servers: [{url: https://api.example.com/v2}]
paths:
  /orders:
    get:
      summary: List orders
      operationId: listOrders
      tags: [orders]
      parameters:
        - {name: status, in: query, schema: {type: string, enum: [open, closed]}}
      responses:
        "200":
          description: The orders
          content:
            application/json:
              schema: {type: array, items: {$ref: "#/components/schemas/Order"}}
    post:
      summary: Place an order
      requestBody:
        required: true
        content:
          application/json:
            schema: {$ref: "#/components/schemas/Order"}
      responses:
        "201": {description: Placed}
  /orders/{id}:
    parameters:
      - {name: id, in: path, required: true, schema: {type: string, format: uuid}}
    get:
      summary: One order
      deprecated: true
      responses:
        "404": {$ref: "#/components/responses/NotFound"}
components:
  responses:
    NotFound: {description: No such order}
  schemas:
    Order:
      type: object
      required: [id]
      properties:
        id: {type: string, format: uuid}
        lines: {type: array, items: {$ref: "#/components/schemas/Line"}}
        parent: {$ref: "#/components/schemas/Order"}
    Line:
      type: object
      properties:
        sku: {type: string}
        qty: {type: integer}
`

func TestOpenAPIInspect(t *testing.T) {
	b, root := box(t)
	writeFiles(t, root, map[string]string{"api/shop.yaml": petstore, "api/not.yaml": "name: x\n"})
	out := call(t, b, "openapi_inspect", map[string]any{"path": "api/shop.yaml"})
	for _, want := range []string{"Shop 2.1 (OpenAPI 3.0.3)", "Server: https://api.example.com/v2", "Endpoints (3):",
		"GET /orders — List orders [orders]", "POST /orders — Place an order", "GET /orders/{id} — One order (deprecated)", "schemas: Line, Order"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	out = call(t, b, "openapi_inspect", map[string]any{"path": "api/shop.yaml", "search": "place"})
	if !strings.Contains(out, "(1 of 3)") || strings.Contains(out, "List orders") {
		t.Errorf("search:\n%s", out)
	}
	out = call(t, b, "openapi_inspect", map[string]any{"path": "api/shop.yaml", "endpoint": "GET /orders"})
	if !strings.Contains(out, `- status (query): "open"|"closed"`) || !strings.Contains(out, "- 200 The orders") ||
		!strings.Contains(out, "application/json: [Order {id: string(uuid) *, lines: [Line {qty: integer, sku: string}], parent: Order}]") {
		t.Errorf("endpoint:\n%s", out)
	}
	// path-level parameters, a response by $ref, an operationId
	out = call(t, b, "openapi_inspect", map[string]any{"path": "api/shop.yaml", "endpoint": "/orders/{id}"})
	if !strings.Contains(out, "- id (path): string(uuid) *") || !strings.Contains(out, "- 404 No such order") {
		t.Errorf("by path:\n%s", out)
	}
	if out = call(t, b, "openapi_inspect", map[string]any{"path": "api/shop.yaml", "endpoint": "listOrders"}); !strings.HasPrefix(out, "GET /orders") {
		t.Errorf("by operationId:\n%s", out)
	}
	out = call(t, b, "openapi_inspect", map[string]any{"path": "api/shop.yaml", "schema": "Line"})
	if out != "Line {qty: integer, sku: string}" {
		t.Errorf("schema: %q", out)
	}
	for _, a := range []map[string]any{{"path": "api/not.yaml"}, {"path": "api/shop.yaml", "schema": "Nope"}, {"path": "api/shop.yaml", "endpoint": "DELETE /orders"}, {"path": "../x.yaml"}} {
		if err := callErr(t, b, "openapi_inspect", a); err == nil {
			t.Errorf("%v should fail", a)
		}
	}
}
