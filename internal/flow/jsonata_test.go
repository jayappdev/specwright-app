package flow

import (
	"strings"
	"testing"
	"time"
)

func TestJSONataTransform(t *testing.T) {
	orders := `{"orders": [
	  {"id": "A-1", "region": "EU", "price": 10, "quantity": 3},
	  {"id": "A-2", "region": "US", "price": 0.5, "quantity": 10},
	  {"id": "A-3", "region": "EU", "price": 100, "quantity": 1}]}`
	run := func(expr string, d Data) (string, error) {
		return Ops["jsonata"].apply(orders, Node{Type: "transform", Op: "jsonata", Expr: expr}, d)
	}
	for _, c := range []struct{ expr, want string }{
		{`$sum(orders.(price * quantity))`, "135"},
		{`orders[region = "EU"].id`, "[\n  \"A-1\",\n  \"A-3\"\n]"},
		{`$count(orders[price > 5])`, "2"},
		{`orders{region: $sum($.(price * quantity))}`, "\"EU\": 130"},
		{`orders^(>price).id`, "[\n  \"A-3\","},
		{`$join(orders.id, ", ")`, "A-1, A-2, A-3"},
		{`orders ~> $map(function($o) { $o.id & ":" & $o.quantity })`, "\"A-2:10\""},
		{`orders[region = $inputs.region].id`, "A-2"},
		{`orders[region = "nowhere"]`, ""},
	} {
		got, err := run(c.expr, Data{Inputs: map[string]string{"region": "US"}})
		if err != nil {
			t.Fatalf("%s: %v", c.expr, err)
		}
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.expr, got, c.want)
		}
	}
	// a broken expression is a problem in the designer, before any run
	if err := Ops["jsonata"].check(Node{Expr: "orders[price >"}); err == nil || !strings.Contains(err.Error(), "does not read") {
		t.Fatal(err)
	}
	if err := Ops["jsonata"].check(Node{Expr: " "}); err == nil {
		t.Fatal("empty")
	}
	// input that is not JSON
	if _, err := Ops["jsonata"].apply("not json", Node{Expr: "$"}, Data{}); err == nil || !strings.Contains(err.Error(), "not JSON") {
		t.Fatal(err)
	}
	// an evaluation that does not end is stopped
	old := jsonataTimeout
	jsonataTimeout = 50 * time.Millisecond
	defer func() { jsonataTimeout = old }()
	if _, err := run(`($f := function($n) { $f($n + 1) }; $f(0))`, Data{}); err == nil {
		t.Fatal("a runaway expression is stopped (by the time limit or the stack)")
	}
}

func TestJSONataOnAList(t *testing.T) {
	list := `[{"id":"a","status":"open","total":1},{"id":"b","status":"open","total":3},{"id":"c","status":"closed","total":2}]`
	for expr, want := range map[string]string{
		`$^(>total).id`:                       `"b",` + "\n" + `  "c",`,
		`$[status = "open"]^(>total).id`:      `"b",` + "\n" + `  "a"`,
		`$input[status = "open"]^(>total).id`: `"b",` + "\n" + `  "a"`,
		`$count($)`:                           "3",
	} {
		got, err := Ops["jsonata"].apply(list, Node{Expr: expr}, Data{})
		if err != nil || !strings.Contains(got, want) {
			t.Errorf("%s: %q %v, want %q", expr, got, err, want)
		}
	}
}

func TestJSONataInAFlow(t *testing.T) {
	f := &Flow{Name: "t", Nodes: []Node{{ID: "start", Type: "start"}, {ID: "j", Type: "transform", Op: "jsonata", Expr: "orders[price >"},
		{ID: "out", Type: "output", Format: "json"}}, Edges: []Edge{{From: "start", To: "j"}, {From: "j", To: "out"}}}
	bad := false
	for _, is := range Validate(f, nil) {
		bad = bad || (is.Node == "j" && is.Level == "error" && strings.Contains(is.Message, "JSONata"))
	}
	if !bad {
		t.Fatalf("a broken expression is a problem in the designer: %+v", Validate(f, nil))
	}
	f.Nodes[1].Expr = `$sum(orders.price)`
	for _, is := range Validate(f, nil) {
		if is.Node == "j" && is.Level == "error" {
			t.Fatalf("a good one is not: %+v", is)
		}
	}
}
