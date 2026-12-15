package schemacheck

import (
	"encoding/json"
	"strings"
	"testing"
)

func check(t *testing.T, schema, data string) []string {
	t.Helper()
	c, err := New([]byte(schema))
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	var v any
	if err := json.Unmarshal([]byte(data), &v); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range c.Check(v, 0) {
		out = append(out, f.String())
	}
	return out
}

const order = `{
  "type": "object",
  "required": ["id", "customer", "lines"],
  "additionalProperties": false,
  "properties": {
    "id": {"type": "integer", "minimum": 1},
    "customer": {"$ref": "#/$defs/customer"},
    "status": {"enum": ["new", "paid", "sent"]},
    "lines": {"type": "array", "minItems": 1, "items": {
      "type": "object", "required": ["item", "price"],
      "properties": {"item": {"type": "string", "minLength": 1}, "price": {"type": "number", "exclusiveMinimum": 0}}
    }},
    "placed": {"type": "string", "format": "date"},
    "note": {"type": ["string", "null"], "maxLength": 10}
  },
  "$defs": {"customer": {"type": "object", "required": ["email"], "properties": {"email": {"type": "string", "format": "email"}}}}
}`

func TestValid(t *testing.T) {
	if f := check(t, order, `{"id": 7, "customer": {"email": "ann@example.com"}, "status": "paid", "lines": [{"item": "Tea", "price": 4.5}], "placed": "2026-12-15", "note": null}`); len(f) != 0 {
		t.Fatalf("%v", f)
	}
}

func TestFailures(t *testing.T) {
	got := check(t, order, `{"id": 0, "customer": {"email": "ann"}, "status": "lost", "lines": [{"item": "", "price": "12,50"}, {"price": 0}], "placed": "15/12/2026", "note": "far too long a note", "extra": 1}`)
	want := []string{
		`(the whole value): has "extra", which is not allowed (allowed: customer, id, lines, note, placed, status)`,
		`customer/email: is "ann"; should be an e-mail address`,
		`id: is 0; should be at least 1`,
		`lines/0/item: is empty; should have at least 1 character`,
		`lines/0/price: should be a number, not text "12,50"`,
		`lines/1: "item" is missing`,
		`lines/1/price: is 0; should be more than 0`,
		`note: has 19 characters; should have at most 10`,
		`placed: is "15/12/2026"; should be a date like 2026-12-31`,
		`status: is "lost"; should be one of "new", "paid", "sent"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := check(t, order, `[1]`); len(got) != 1 || got[0] != "(the whole value): should be an object, not a list" {
		t.Fatalf("%v", got)
	}
}

func TestLogic(t *testing.T) {
	s := `{"oneOf": [{"type": "integer"}, {"type": "string", "pattern": "^[A-Z]{3}$"}]}`
	if f := check(t, s, `"EUR"`); len(f) != 0 {
		t.Fatal(f)
	}
	if f := check(t, s, `"euro"`); len(f) != 1 || !strings.Contains(f[0], "fits none of the 2 allowed forms (nearest:") {
		t.Fatal(f)
	}
	if f := check(t, `{"anyOf": [{"type": "number"}, {"minimum": 0}]}`, `5`); len(f) != 0 {
		t.Fatal(f)
	}
	if f := check(t, `{"oneOf": [{"type": "number"}, {"minimum": 0}]}`, `5`); len(f) != 1 || !strings.Contains(f[0], "should fit exactly one") {
		t.Fatal(f)
	}
	ifThen := `{"if": {"properties": {"kind": {"const": "card"}}}, "then": {"required": ["last4"]}, "else": {"required": ["iban"]}}`
	if f := check(t, ifThen, `{"kind": "card"}`); len(f) != 1 || f[0] != `(the whole value): "last4" is missing` {
		t.Fatal(f)
	}
	if f := check(t, ifThen, `{"kind": "bank"}`); len(f) != 1 || f[0] != `(the whole value): "iban" is missing` {
		t.Fatal(f)
	}
	if f := check(t, `{"not": {"type": "null"}}`, `null`); len(f) != 1 || f[0] != "(the whole value): is null, which is not allowed" {
		t.Fatal(f)
	}
	arr := `{"type": "array", "uniqueItems": true, "contains": {"const": "a"}, "prefixItems": [{"type": "string"}], "items": {"type": "integer"}}`
	if f := check(t, arr, `["b", 1, 1.5, 1]`); strings.Join(f, "|") != `(the whole value): has 0 matching items; should have at least 1|2: should be a whole number, not a number 1.5|3: repeats item 1` {
		t.Fatal(f)
	}
}

func TestSchemaErrors(t *testing.T) {
	for s, want := range map[string]string{
		`{"$ref": "other.json#/a"}`:              "points outside the schema",
		`{"$ref": "#/$defs/missing"}`:            `has no "$defs"`,
		`{"type": "string", "pattern": "a(b"}`:   "pattern",
		`[1]`:                                    "must be a JSON object",
		`{`:                                      "not JSON",
		`{"properties": {"a": {"$ref": "#/x"}}}`: `has no "x"`,
	} {
		if _, err := New([]byte(s)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", s, err, want)
		}
	}
}

func TestMax(t *testing.T) {
	c, _ := New([]byte(`{"type": "array", "items": {"type": "string"}}`))
	if f := c.Check([]any{1.0, 2.0, 3.0, 4.0}, 2); len(f) != 2 {
		t.Fatalf("%v", f)
	}
}

// A schema that refers to itself ends instead of looping.
func TestRecursion(t *testing.T) {
	tree := `{"$defs": {"node": {"type": "object", "properties": {"children": {"type": "array", "items": {"$ref": "#/$defs/node"}}}}}, "$ref": "#/$defs/node"}`
	if f := check(t, tree, `{"children": [{"children": [{"children": "x"}]}]}`); len(f) != 1 || !strings.HasPrefix(f[0], "children/0/children/0/children: should be a list") {
		t.Fatal(f)
	}
	if f := check(t, `{"$ref": "#"}`, `1`); len(f) != 0 {
		t.Fatal(f)
	}
}

func FuzzCheck(f *testing.F) {
	f.Add(order, `{"id": 1}`)
	f.Fuzz(func(t *testing.T, schema, data string) {
		c, err := New([]byte(schema))
		if err != nil {
			return
		}
		var v any
		if json.Unmarshal([]byte(data), &v) != nil {
			return
		}
		c.Check(v, 50)
	})
}
