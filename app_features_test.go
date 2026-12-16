package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strings"
	"testing"

	"workflowstudio/internal/core"
	"workflowstudio/internal/features"
)

// Every call featureOf names refuses when this build does not have its
// feature: gate() runs before the App touches the hub (it has none here).
func TestFeatureCallsRefuseWhenOff(t *testing.T) {
	a := &App{}
	v := reflect.ValueOf(a)
	for name, ids := range featureOf {
		m := v.MethodByName(name)
		if !m.IsValid() {
			t.Errorf("featureOf names %s, which App does not have", name)
			continue
		}
		var others []string
		for _, f := range features.All {
			if !slices.Contains(ids, f.ID) {
				others = append(others, f.ID)
			}
		}
		undo := features.SetForTest(others)
		args := make([]reflect.Value, m.Type().NumIn())
		for i := range args {
			args[i] = reflect.Zero(m.Type().In(i))
		}
		out := m.Call(args)
		undo()
		err, _ := out[len(out)-1].Interface().(error)
		if !features.IsOff(err) {
			t.Errorf("%s: with %v left out, want its error, got %v", name, ids, err)
		}
	}
}

// A new call in a feature's file is gated too, unless it is listed here as
// one every build keeps.
func TestFeatureFilesAreGated(t *testing.T) {
	for file, id := range map[string]string{"app_dashboards.go": features.Dashboards} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !ast.IsExported(fn.Name.Name) {
				continue
			}
			if !slices.Equal(featureOf[fn.Name.Name], []string{id}) {
				t.Errorf("%s in %s is not gated: add it to featureOf in app_features.go", fn.Name.Name, file)
			}
		}
	}
	for name := range methodsOfApp(t) {
		if (strings.HasPrefix(name, "Wizard") || (strings.HasPrefix(name, "Chat") && !strings.Contains(name, "Memory") &&
			!slices.Contains([]string{"Chatflows", "ChatSummaries"}, name))) && featureOf[name] == nil {
			t.Errorf("%s is not gated: add it to featureOf in app_features.go, or here as one every build keeps", name)
		}
	}
}

func methodsOfApp(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	ty := reflect.TypeOf(&App{})
	for i := 0; i < ty.NumMethod(); i++ {
		out[ty.Method(i).Name] = true
	}
	return out
}

func TestFeaturesCall(t *testing.T) {
	e := (&App{}).Features()
	if e.Name != "Development" || len(e.On) != len(features.All) {
		t.Fatalf("development builds and tests have every feature: %+v", e)
	}
}

// The wizard opens with either feature that uses it; Quick design only
// with the AI Flow Designer.
func TestWizardGate(t *testing.T) {
	defer features.SetForTest([]string{features.Automate})()
	if _, err := (&App{}).DesignFlows(core.DesignRequest{}); !features.IsOff(err) {
		t.Fatal(err)
	}
	if err := gate(featureOf["WizardStart"]...); err != nil {
		t.Fatal(err)
	}
}
