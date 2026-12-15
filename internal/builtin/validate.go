package builtin

// validate_data: checks JSON against a JSON Schema and lists every
// failure (internal/schemacheck), as a gate after an AI step or before
// data leaves a flow, so a bad answer fails early and says why.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"workflowstudio/internal/schemacheck"
)

const validateMaxErrors = 1000

// ValidateResult is what validate_data found.
type ValidateResult struct {
	Valid    bool                  `json:"valid"`
	Checked  int                   `json:"checked"` // values checked: 1, or the lines of a JSON Lines file
	Failures []schemacheck.Failure `json:"failures"`
	More     bool                  `json:"more,omitempty"` // there were more than max_errors
}

func validateData(_ context.Context, b *Box, a args) (string, error) {
	schemaText, err := jsonArg(b, a, "schema", "schema_path")
	if err != nil {
		return "", err
	}
	if schemaText == nil {
		return "", errors.New(`give schema (a JSON Schema) or schema_path (a .json file in the workspace)`)
	}
	c, err := schemacheck.New(schemaText)
	if err != nil {
		return "", fmt.Errorf("schema: %v", err)
	}
	max := a.num("max_errors", 50, 1, validateMaxErrors)
	res := ValidateResult{Failures: []schemacheck.Failure{}}
	add := func(prefix string, fs []schemacheck.Failure) {
		for _, f := range fs {
			if len(res.Failures) >= max {
				res.More = true
				return
			}
			if prefix != "" {
				f.Path = strings.TrimSuffix(prefix+"/"+f.Path, "/")
			}
			res.Failures = append(res.Failures, f)
		}
	}
	check := func(prefix string, raw []byte) {
		res.Checked++
		v, err := parseLoose(raw)
		if err != nil {
			add(prefix, []schemacheck.Failure{{Message: "is not JSON: " + err.Error()}})
			return
		}
		add(prefix, c.Check(v, max+1))
	}

	if p := a.str("data_path"); p != "" {
		if a["data"] != nil {
			return "", errors.New("give data or data_path, not both")
		}
		abs, rel, err := b.resolve(p)
		if err != nil {
			return "", err
		}
		raw, err := readCapped(abs, rel, tplMaxData)
		if err != nil {
			return "", err
		}
		switch strings.ToLower(filepath.Ext(rel)) {
		case ".jsonl", ".ndjson":
			for i, line := range strings.Split(string(raw), "\n") {
				if strings.TrimSpace(line) != "" {
					check(fmt.Sprintf("line %d", i+1), []byte(line))
				}
			}
		default:
			check("", raw)
		}
	} else {
		switch d := a["data"].(type) {
		case nil:
			return "", errors.New(`give data (the JSON, or JSON as text such as an AI step's answer) or data_path (a .json or .jsonl file)`)
		case string:
			check("", []byte(d))
		default:
			raw, err := json.Marshal(d)
			if err != nil {
				return "", err
			}
			check("", raw)
		}
	}
	res.Valid = len(res.Failures) == 0

	var out string
	if strings.EqualFold(a.str("format"), "json") {
		out = toJSON(res)
	} else {
		out = validateText(res)
	}
	if a.flag("fail") && !res.Valid {
		return "", errors.New(out)
	}
	return out, nil
}

// jsonArg reads a JSON argument given inline (a value, or JSON as text)
// or as a workspace file; nil when neither is given.
func jsonArg(b *Box, a args, inline, file string) ([]byte, error) {
	if p := a.str(file); p != "" {
		if a[inline] != nil {
			return nil, fmt.Errorf("give %s or %s, not both", inline, file)
		}
		abs, rel, err := b.resolve(p)
		if err != nil {
			return nil, err
		}
		return readCapped(abs, rel, tplMaxTemplate)
	}
	switch v := a[inline].(type) {
	case nil:
		return nil, nil
	case string:
		return []byte(v), nil
	default:
		return json.Marshal(v)
	}
}

// parseLoose reads JSON as an AI step tends to give it: maybe inside a
// ```json fence, maybe with text around a single object or list.
func parseLoose(raw []byte) (any, error) {
	s := strings.TrimSpace(string(raw))
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:] // the fence's language word
		}
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(s))
	err := dec.Decode(&v)
	if err == nil {
		if dec.More() {
			return nil, errors.New("more than one JSON value")
		}
		return v, nil
	}
	return nil, err
}

func validateText(r ValidateResult) string {
	if r.Valid {
		if r.Checked > 1 {
			return fmt.Sprintf("Valid: all %d values fit the schema.", r.Checked)
		}
		return "Valid: the data fits the schema."
	}
	var s strings.Builder
	n := fmt.Sprint(len(r.Failures))
	if r.More {
		n = "more than " + n
	}
	fmt.Fprintf(&s, "Not valid: %s %s.\n", n, map[bool]string{true: "problem", false: "problems"}[len(r.Failures) == 1 && !r.More])
	for _, f := range r.Failures {
		s.WriteString("- " + f.String() + "\n")
	}
	return strings.TrimRight(s.String(), "\n")
}
