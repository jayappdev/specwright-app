package builtin

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateData(t *testing.T) {
	b, root := box(t)
	schema := map[string]any{"type": "object", "required": []any{"id", "price"}, "properties": map[string]any{
		"id": map[string]any{"type": "integer"}, "price": map[string]any{"type": "number", "minimum": 0}}}
	// an AI answer in a fence, as text
	if out := call(t, b, "validate_data", map[string]any{"data": "```json\n{\"id\": 7, \"price\": 4.5}\n```", "schema": schema}); out != "Valid: the data fits the schema." {
		t.Fatalf("valid: %s", out)
	}
	out := call(t, b, "validate_data", map[string]any{"data": map[string]any{"id": 7.5, "price": "12,50"}, "schema": schema})
	if out != "Not valid: 2 problems.\n- id: should be a whole number, not a number 7.5\n- price: should be a number, not text \"12,50\"" {
		t.Fatalf("invalid:\n%s", out)
	}
	if out := call(t, b, "validate_data", map[string]any{"data": "Sure! Here it is: {\"id\": 1}", "schema": schema}); !strings.Contains(out, "(the whole value): is not JSON") {
		t.Fatalf("prose: %s", out)
	}

	// files: JSON Lines are checked line by line; fail makes it an error
	writeFiles(t, root, map[string]string{
		"schema.json": `{"type": "object", "required": ["id"]}`,
		"rows.jsonl":  "{\"id\": 1}\n\n{\"name\": \"x\"}\nnot json\n",
	})
	var r ValidateResult
	if err := json.Unmarshal([]byte(call(t, b, "validate_data", map[string]any{"data_path": "rows.jsonl", "schema_path": "schema.json", "format": "json"})), &r); err != nil {
		t.Fatal(err)
	}
	if r.Valid || r.Checked != 3 || len(r.Failures) != 2 || r.Failures[0].Path != "line 3" || r.Failures[1].Path != "line 4" {
		t.Fatalf("%+v", r)
	}
	if err := callErr(t, b, "validate_data", map[string]any{"data_path": "rows.jsonl", "schema_path": "schema.json", "fail": true}); err == nil || !strings.Contains(err.Error(), `line 3: "id" is missing`) {
		t.Fatalf("fail: %v", err)
	}
	if out := call(t, b, "validate_data", map[string]any{"data": []any{1, 2, 3}, "schema": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "max_errors": 2}); !strings.HasPrefix(out, "Not valid: more than 2 problems.") {
		t.Fatalf("max: %s", out)
	}
	for _, c := range []struct {
		a    map[string]any
		want string
	}{
		{map[string]any{"data": "{}"}, "give schema"},
		{map[string]any{"schema": schema}, "give data"},
		{map[string]any{"data": "{}", "schema": `{"$ref": "x.json"}`}, "points outside the schema"},
		{map[string]any{"data": "{}", "schema": schema, "schema_path": "schema.json"}, "not both"},
		{map[string]any{"data_path": "../x.json", "schema": schema}, ""},
	} {
		if err := callErr(t, b, "validate_data", c.a); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.a, err, c.want)
		}
	}
}
