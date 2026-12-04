package flow

// The JSONata transformation: a JSONata expression (jsonata.org) over the
// step's input JSON, with the flow's inputs as $inputs. It runs with
// github.com/xiatechs/jsonata-go: JSONata 1.5 and most later functions
// ($sum, $map, $filter, $reduce, ~>, $string, $number, …).

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	jsonata "github.com/xiatechs/jsonata-go"
)

// jsonataTimeout: how long one evaluation may take
var jsonataTimeout = 10 * time.Second

func needJSONata(n Node) error {
	if strings.TrimSpace(n.Expr) == "" {
		return errors.New("write a JSONata expression")
	}
	if _, err := jsonata.Compile(n.Expr); err != nil {
		return fmt.Errorf("the JSONata expression does not read: %v", err)
	}
	return nil
}

// rootList: an expression that starts by filtering or sorting the input
// itself ($[…], $^(…)); on a list this engine sorts only a named value, so
// it reads $input (the same data) instead of $
var rootList = regexp.MustCompile(`^\s*\$([\[^])`)

func jsonataApply(in string, n Node, d Data) (string, error) {
	expr := n.Expr
	if t := strings.TrimSpace(in); strings.HasPrefix(t, "[") {
		expr = rootList.ReplaceAllString(expr, "$$input$1")
	}
	e, err := jsonata.Compile(expr)
	if err != nil {
		return "", fmt.Errorf("the JSONata expression does not read: %v", err)
	}
	var v any
	if strings.TrimSpace(in) != "" {
		if err := json.Unmarshal([]byte(in), &v); err != nil {
			return "", fmt.Errorf("the input is not JSON: %v", err)
		}
	}
	inputs := map[string]any{}
	for k, val := range d.Inputs {
		inputs[k] = val
	}
	if err := e.RegisterVars(map[string]any{"inputs": inputs, "input": v}); err != nil {
		return "", err
	}
	type result struct {
		v   any
		err error
	}
	ch := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- result{err: fmt.Errorf("the JSONata expression failed: %v", r)}
			}
		}()
		out, err := e.Eval(v)
		ch <- result{out, err}
	}()
	var r result
	select {
	case r = <-ch:
	case <-time.After(jsonataTimeout):
		return "", fmt.Errorf("the JSONata expression took longer than %s", jsonataTimeout)
	}
	if errors.Is(r.err, jsonata.ErrUndefined) {
		return "", nil // nothing matched: an empty result
	}
	if r.err != nil {
		return "", fmt.Errorf("JSONata: %v", r.err)
	}
	if s, ok := r.v.(string); ok {
		return s, nil
	}
	b, err := json.MarshalIndent(r.v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
