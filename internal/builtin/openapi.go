package builtin

// openapi_inspect: an OpenAPI (3.x) or Swagger (2.0) file, compactly: its
// endpoints in one line each, or one endpoint's parameters, request body
// and responses, or one schema, with $refs followed to a depth. An agent
// finds the endpoint it needs without reading a spec of thousands of lines.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

type apiSpec struct {
	doc     map[string]any
	swagger bool
}

func loadAPISpec(abs string) (*apiSpec, error) {
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	if len(data) > 32<<20 {
		return nil, errors.New("the file is over 32 MB")
	}
	var v any
	if err := yaml.Unmarshal(data, &v); err != nil { // JSON is YAML too
		return nil, fmt.Errorf("not YAML or JSON: %v", err)
	}
	doc, ok := normalizeYAML(v).(map[string]any)
	if !ok {
		return nil, errors.New("not an OpenAPI document (no top-level object)")
	}
	s := &apiSpec{doc: doc}
	switch {
	case doc["openapi"] != nil:
	case doc["swagger"] != nil:
		s.swagger = true
	default:
		return nil, errors.New("not an OpenAPI document: it has neither openapi nor swagger at the top")
	}
	return s, nil
}

// normalizeYAML turns YAML's map[any]any (older forms) and numbers into
// what encoding/json would give.
func normalizeYAML(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = normalizeYAML(e)
		}
		return x
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[fmt.Sprint(k)] = normalizeYAML(e)
		}
		return m
	case []any:
		for i, e := range x {
			x[i] = normalizeYAML(e)
		}
		return x
	}
	return v
}

func mapOf(v any) map[string]any { m, _ := v.(map[string]any); return m }
func strOf(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// ref follows a local $ref ("#/components/schemas/Order").
func (s *apiSpec) ref(r string) (map[string]any, string) {
	if !strings.HasPrefix(r, "#/") {
		return nil, r
	}
	var cur any = s.doc
	for _, part := range strings.Split(strings.TrimPrefix(r, "#/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		cur = mapOf(cur)[part]
	}
	return mapOf(cur), r[strings.LastIndex(r, "/")+1:]
}

// deref follows $refs until a node without one.
func (s *apiSpec) deref(m map[string]any) map[string]any {
	for i := 0; i < 10 && m != nil; i++ {
		r := strOf(m["$ref"])
		if r == "" {
			return m
		}
		m, _ = s.ref(r)
	}
	return m
}

func (s *apiSpec) schemas() map[string]any {
	if s.swagger {
		return mapOf(s.doc["definitions"])
	}
	return mapOf(mapOf(s.doc["components"])["schemas"])
}

// compact writes a schema in one short form: {id: string *, lines: [Line]}.
func (s *apiSpec) compact(m map[string]any, depth int, seen map[string]bool) string {
	if m == nil {
		return "any"
	}
	if r := strOf(m["$ref"]); r != "" {
		target, name := s.ref(r)
		if depth <= 0 || seen[name] {
			return name
		}
		seen[name] = true
		defer delete(seen, name)
		return name + " " + s.compact(target, depth-1, seen)
	}
	for _, k := range []string{"oneOf", "anyOf", "allOf"} {
		if l, ok := m[k].([]any); ok {
			var p []string
			for _, x := range l {
				p = append(p, s.compact(mapOf(x), depth, seen))
			}
			sep := map[string]string{"oneOf": " | ", "anyOf": " | ", "allOf": " & "}[k]
			return strings.Join(p, sep)
		}
	}
	if e, ok := m["enum"].([]any); ok {
		var p []string
		for _, x := range e {
			b, _ := json.Marshal(x)
			p = append(p, string(b))
		}
		return strings.Join(p, "|")
	}
	typ := strOf(m["type"])
	if typ == "" && m["properties"] != nil {
		typ = "object"
	}
	switch typ {
	case "array":
		return "[" + s.compact(mapOf(m["items"]), depth, seen) + "]"
	case "object":
		props := mapOf(m["properties"])
		if len(props) == 0 {
			if ap := mapOf(m["additionalProperties"]); ap != nil {
				return "{string: " + s.compact(ap, depth, seen) + "}"
			}
			return "object"
		}
		req := map[string]bool{}
		if r, ok := m["required"].([]any); ok {
			for _, x := range r {
				req[strOf(x)] = true
			}
		}
		names := make([]string, 0, len(props))
		for n := range props {
			names = append(names, n)
		}
		sort.Strings(names)
		var p []string
		for _, n := range names {
			f := n + ": " + s.compact(mapOf(props[n]), depth, seen) // only $refs use up depth
			if req[n] {
				f += " *"
			}
			p = append(p, f)
		}
		return "{" + strings.Join(p, ", ") + "}"
	}
	if f := strOf(m["format"]); f != "" {
		return typ + "(" + f + ")"
	}
	if typ == "" {
		return "any"
	}
	return typ
}

type apiOp struct {
	method, path string
	op           map[string]any
	pathItem     map[string]any
}

func (s *apiSpec) ops() []apiOp {
	var out []apiOp
	paths := mapOf(s.doc["paths"])
	keys := make([]string, 0, len(paths))
	for k := range paths {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, p := range keys {
		item := s.deref(mapOf(paths[p]))
		for _, m := range httpMethods {
			if op := mapOf(item[m]); op != nil {
				out = append(out, apiOp{method: strings.ToUpper(m), path: p, op: op, pathItem: item})
			}
		}
	}
	return out
}

func (o apiOp) line() string {
	l := o.method + " " + o.path
	if s := strOf(o.op["summary"]); s != "" {
		l += " — " + apiLine(s, 100)
	} else if id := strOf(o.op["operationId"]); id != "" {
		l += " — " + id
	}
	if t, ok := o.op["tags"].([]any); ok && len(t) > 0 {
		var ts []string
		for _, x := range t {
			ts = append(ts, strOf(x))
		}
		l += " [" + strings.Join(ts, ", ") + "]"
	}
	if o.op["deprecated"] == true {
		l += " (deprecated)"
	}
	return l
}

func apiLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func openapiInspect(_ context.Context, b *Box, a args) (string, error) {
	path, err := a.need("path")
	if err != nil {
		return "", err
	}
	abs, rel, err := b.resolve(path)
	if err != nil {
		return "", err
	}
	s, err := loadAPISpec(abs)
	if err != nil {
		return "", fmt.Errorf("%s: %v", rel, err)
	}
	depth := a.num("depth", 2, 0, 6)
	if name := strings.TrimSpace(a.str("schema")); name != "" {
		sc := mapOf(s.schemas()[name])
		if sc == nil {
			return "", fmt.Errorf("no schema named %s (%s)", name, schemaNames(s, 30))
		}
		out := name + " " + s.compact(sc, depth, map[string]bool{name: true})
		if d := strOf(sc["description"]); d != "" {
			out += "\n\n" + apiLine(d, 600)
		}
		return out, nil
	}
	if ep := strings.TrimSpace(a.str("endpoint")); ep != "" {
		return s.endpoint(ep, depth)
	}
	return s.overview(strings.ToLower(strings.TrimSpace(a.str("search"))), a.num("max_endpoints", 200, 1, 5000)), nil
}

func schemaNames(s *apiSpec, max int) string {
	names := make([]string, 0, len(s.schemas()))
	for n := range s.schemas() {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "it has no schemas"
	}
	more := ""
	if len(names) > max {
		more = fmt.Sprintf(" and %d more", len(names)-max)
		names = names[:max]
	}
	return "schemas: " + strings.Join(names, ", ") + more
}

func (s *apiSpec) overview(search string, max int) string {
	info := mapOf(s.doc["info"])
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s (%s %s)\n", firstStr(strOf(info["title"]), "API"), strOf(info["version"]),
		map[bool]string{true: "Swagger", false: "OpenAPI"}[s.swagger], strOf(s.doc[map[bool]string{true: "swagger", false: "openapi"}[s.swagger]]))
	if s.swagger {
		if h := strOf(s.doc["host"]); h != "" {
			fmt.Fprintf(&b, "Server: %s%s\n", h, strOf(s.doc["basePath"]))
		}
	} else if sv, ok := s.doc["servers"].([]any); ok {
		for _, x := range sv {
			fmt.Fprintf(&b, "Server: %s\n", strOf(mapOf(x)["url"]))
		}
	}
	ops := s.ops()
	shown := 0
	var lines []string
	for _, o := range ops {
		l := o.line()
		if search != "" && !strings.Contains(strings.ToLower(l+" "+strOf(o.op["operationId"])+" "+strOf(o.op["description"])), search) {
			continue
		}
		if shown < max {
			lines = append(lines, l)
		}
		shown++
	}
	what := fmt.Sprintf("\nEndpoints (%d", len(ops))
	if search != "" {
		what = fmt.Sprintf("\nEndpoints matching %q (%d of %d", search, shown, len(ops))
	}
	b.WriteString(what + "):\n")
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	if shown > max {
		fmt.Fprintf(&b, "… %d more; give search or max_endpoints\n", shown-max)
	}
	b.WriteString("\n" + schemaNames(s, 80) + "\n")
	b.WriteString("\nOne endpoint in full: endpoint \"GET /path\"; one schema: schema Name.")
	return b.String()
}

// endpoint describes one operation: "GET /orders/{id}", a path (every
// method), or an operationId.
func (s *apiSpec) endpoint(q string, depth int) (string, error) {
	method, path, hasMethod := strings.Cut(q, " ")
	if !hasMethod {
		path = q
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	path = strings.TrimSpace(path)
	var hits []apiOp
	for _, o := range s.ops() {
		switch {
		case hasMethod && o.method == method && o.path == path:
		case !hasMethod && (o.path == path || strOf(o.op["operationId"]) == q):
		default:
			continue
		}
		hits = append(hits, o)
	}
	if len(hits) == 0 {
		var near []string
		for _, o := range s.ops() {
			if strings.Contains(strings.ToLower(o.path), strings.ToLower(strings.Trim(path, "/{}"))) && len(near) < 10 {
				near = append(near, o.method+" "+o.path)
			}
		}
		msg := "no endpoint " + q
		if len(near) > 0 {
			msg += "; close: " + strings.Join(near, ", ")
		}
		return "", errors.New(msg)
	}
	var b strings.Builder
	for i, o := range hits {
		if i > 0 {
			b.WriteString("\n---\n")
		}
		b.WriteString(o.line() + "\n")
		if id := strOf(o.op["operationId"]); id != "" {
			b.WriteString("operationId: " + id + "\n")
		}
		if d := strOf(o.op["description"]); d != "" {
			b.WriteString(apiLine(d, 800) + "\n")
		}
		var params []any
		if p, ok := o.pathItem["parameters"].([]any); ok {
			params = append(params, p...)
		}
		if p, ok := o.op["parameters"].([]any); ok {
			params = append(params, p...)
		}
		var body map[string]any
		if len(params) > 0 {
			b.WriteString("\nParameters:\n")
		}
		for _, x := range params {
			p := s.deref(mapOf(x))
			if strOf(p["in"]) == "body" { // Swagger 2
				body = p
				continue
			}
			typ := s.compact(mapOf(p["schema"]), depth, map[string]bool{})
			if p["schema"] == nil {
				typ = s.compact(p, depth, map[string]bool{})
			}
			l := fmt.Sprintf("- %s (%s): %s", strOf(p["name"]), strOf(p["in"]), typ)
			if p["required"] == true {
				l += " *"
			}
			if d := strOf(p["description"]); d != "" {
				l += " — " + apiLine(d, 120)
			}
			b.WriteString(l + "\n")
		}
		if body != nil {
			fmt.Fprintf(&b, "\nRequest body: %s\n", s.compact(mapOf(body["schema"]), depth, map[string]bool{}))
		}
		if rb := s.deref(mapOf(o.op["requestBody"])); rb != nil {
			b.WriteString("\nRequest body")
			if rb["required"] == true {
				b.WriteString(" *")
			}
			b.WriteString(":\n")
			s.content(&b, mapOf(rb["content"]), depth)
		}
		if rs := mapOf(o.op["responses"]); len(rs) > 0 {
			b.WriteString("\nResponses:\n")
			codes := make([]string, 0, len(rs))
			for c := range rs {
				codes = append(codes, c)
			}
			sort.Strings(codes)
			for _, c := range codes {
				r := s.deref(mapOf(rs[c]))
				fmt.Fprintf(&b, "- %s %s\n", c, apiLine(strOf(r["description"]), 120))
				if s.swagger {
					if sc := mapOf(r["schema"]); sc != nil {
						fmt.Fprintf(&b, "  %s\n", s.compact(sc, depth, map[string]bool{}))
					}
				} else {
					s.content(&b, mapOf(r["content"]), depth)
				}
			}
		}
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func (s *apiSpec) content(b *strings.Builder, content map[string]any, depth int) {
	types := make([]string, 0, len(content))
	for t := range content {
		types = append(types, t)
	}
	sort.Strings(types)
	for _, t := range types {
		fmt.Fprintf(b, "  %s: %s\n", t, s.compact(mapOf(mapOf(content[t])["schema"]), depth, map[string]bool{}))
	}
}
