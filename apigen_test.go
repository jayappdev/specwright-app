package main

// The UI's list of App methods and their TypeScript declarations are
// generated from App itself (M3), so the three hand-kept copies of the
// contract (app.go, backend.js, mockBackend.js) cannot drift apart:
//
//	go test -run TestAPIFiles -update .    (make api)
//
// Without -update the test fails when a file is out of date.

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

var updateAPI = flag.Bool("update", false, "rewrite the generated API files")

const (
	methodsFile = "frontend/src/api/methods.generated.js"
	typesFile   = "frontend/src/api/api.generated.d.ts"
)

func TestAPIFiles(t *testing.T) {
	methods, types := apiFiles()
	for _, f := range []struct{ path, want string }{{methodsFile, methods}, {typesFile, types}} {
		if *updateAPI {
			if err := os.WriteFile(f.path, []byte(f.want), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(f.path)
		if err != nil || string(got) != f.want {
			t.Errorf("%s is out of date: run make api", f.path)
		}
	}
}

// appMethods are App's methods the UI calls, sorted.
func appMethods() []reflect.Method {
	ty := reflect.TypeOf(&App{})
	var out []reflect.Method
	for i := 0; i < ty.NumMethod(); i++ {
		if m := ty.Method(i); !lifecycle[m.Name] {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func apiFiles() (methods, types string) {
	ms := appMethods()
	var names []string
	for _, m := range ms {
		names = append(names, m.Name)
	}
	b, _ := json.MarshalIndent(names, "", "  ")
	methods = "// Generated from App (app.go) by `make api`. Do not edit.\n" +
		"// Every method the UI may call on the backend.\nexport const METHODS = " + string(b) + ";\n"

	g := &tsGen{named: map[string]string{}}
	var api strings.Builder
	for _, m := range ms {
		ft := m.Type
		var params []string
		for i := 1; i < ft.NumIn(); i++ { // 0 is the receiver
			params = append(params, fmt.Sprintf("a%d: %s", i, g.ts(ft.In(i))))
		}
		res := "void"
		for i := 0; i < ft.NumOut(); i++ {
			if o := ft.Out(i); o.String() != "error" {
				res = g.ts(o)
			}
		}
		fmt.Fprintf(&api, "  %s(%s): Promise<%s>;\n", m.Name, strings.Join(params, ", "), res)
	}
	var tb strings.Builder
	tb.WriteString("// Generated from App (app.go) by `make api`. Do not edit.\n// The backend's methods and the shapes they take and return.\n\n")
	keys := make([]string, 0, len(g.named))
	for k := range g.named {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		tb.WriteString(g.named[k])
	}
	tb.WriteString("export interface Backend {\n" + api.String() + "}\n")
	return methods, tb.String()
}

// tsGen turns Go types into TypeScript, one interface per named struct.
type tsGen struct{ named map[string]string }

var timeType = reflect.TypeOf(time.Time{})

func (g *tsGen) ts(t reflect.Type) string {
	if t == timeType {
		return "string"
	}
	switch t.Kind() {
	case reflect.Pointer:
		return g.ts(t.Elem()) + " | null"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			if t.Name() == "RawMessage" {
				return "unknown"
			}
			return "string" // []byte is base64 in JSON
		}
		return "(" + g.ts(t.Elem()) + ")[]"
	case reflect.Map:
		return "Record<string, " + g.ts(t.Elem()) + ">"
	case reflect.Interface:
		return "unknown"
	case reflect.Struct:
		if t.Name() == "" {
			return g.fields(t)
		}
		name := tsName(t)
		if _, ok := g.named[name]; !ok {
			g.named[name] = "" // mark first: a type may refer to itself
			g.named[name] = "export interface " + name + " " + g.fields(t) + "\n\n"
		}
		return name
	}
	return "unknown"
}

// tsName is a struct's package and name ("core.Info" → "CoreInfo"), so two
// packages' types with one name do not collide.
func tsName(t reflect.Type) string {
	pkg := t.PkgPath()
	if i := strings.LastIndex(pkg, "/"); i >= 0 {
		pkg = pkg[i+1:]
	}
	if pkg == "" || pkg == "main" {
		return t.Name()
	}
	return strings.ToUpper(pkg[:1]) + pkg[1:] + t.Name()
}

// fields writes a struct's JSON fields: as encoding/json names them,
// embedded structs' fields inlined, `json:"-"` left out.
func (g *tsGen) fields(t reflect.Type) string {
	var b strings.Builder
	b.WriteString("{\n")
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := f.Tag.Get("json")
			if tag == "-" || (!f.IsExported() && !f.Anonymous) {
				continue
			}
			name, opts, _ := strings.Cut(tag, ",")
			ft := f.Type
			if f.Anonymous && name == "" {
				if ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}
				if ft.Kind() == reflect.Struct {
					walk(ft)
					continue
				}
			}
			if !f.IsExported() {
				continue
			}
			if name == "" {
				name = f.Name
			}
			opt := ""
			if strings.Contains(opts, "omitempty") || strings.Contains(opts, "omitzero") {
				opt = "?"
			}
			typ := g.ts(ft)
			if strings.Contains(opts, "string") {
				typ = "string"
			}
			fmt.Fprintf(&b, "  %s%s: %s;\n", quoteKey(name), opt, typ)
		}
	}
	walk(t)
	b.WriteString("}")
	return b.String()
}

func quoteKey(k string) string {
	for _, r := range k {
		if !(r == '_' || r == '$' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return fmt.Sprintf("%q", k)
		}
	}
	return k
}
