package texttpl

import (
	"encoding/json"
	"strings"
	"testing"
)

func render(t *testing.T, tpl, data string, esc Escape) Result {
	t.Helper()
	p, err := Parse(tpl)
	if err != nil {
		t.Fatalf("parse %q: %v", tpl, err)
	}
	var v any
	if err := json.Unmarshal([]byte(data), &v); err != nil {
		t.Fatal(err)
	}
	return p.Render(v, esc)
}

func TestRender(t *testing.T) {
	data := `{"name":"Ada","total":12.5,"paid":false,"tags":[],"lines":[{"item":"Tea","qty":2},{"item":"Cake","qty":1}],"notes":"<b>hi</b>","meta":{"b":2,"a":1}}`
	cases := []struct{ tpl, want string }{
		{"Hi {{name}}, {{this.total}}", "Hi Ada, 12.5"},
		{"{{#each lines}}{{this_index}}. {{item}} x{{qty}} ({{parent.name}}){{/each}}", "1. Tea x2 (Ada)2. Cake x1 (Ada)"},
		{"{{#each lines}}{{root.name}}{{name}}{{/each}}", "AdaAdaAdaAda"},
		{"{{#if paid}}yes{{else}}no{{/if}}", "no"},
		{"{{#unless paid}}due{{/unless}}", "due"},
		{"{{#each tags}}x{{else}}none{{/each}}", "none"},
		{"{{#each meta}}{{key}}={{value}};{{/each}}", "a=1;b=2;"},
		{"{{lines.length}} {{lines.1.item}}", "2 Cake"},
		{"a{{! note }}b", "ab"},
		{"{{tags}}", "[]"},
	}
	for _, c := range cases {
		if got := render(t, c.tpl, data, EscapeNone).Text; got != c.want {
			t.Errorf("%q = %q, want %q", c.tpl, got, c.want)
		}
	}
}

func TestEscape(t *testing.T) {
	r := render(t, "{{notes}} {{{notes}}}", `{"notes":"<b>&</b>"}`, EscapeHTML)
	if r.Text != "&lt;b&gt;&amp;&lt;/b&gt; <b>&</b>" {
		t.Errorf("got %q", r.Text)
	}
	if r := render(t, "{{notes}}", `{"notes":"<b>"}`, EscapeNone); r.Text != "<b>" {
		t.Errorf("unescaped: %q", r.Text)
	}
}

func TestStandaloneLines(t *testing.T) {
	tpl := "# Order\n\n{{#each lines}}\n- {{item}}\n{{/each}}\n{{#if paid}}\nPaid\n{{else}}\nDue\n{{/if}}\nEnd\n"
	got := render(t, tpl, `{"paid":false,"lines":[{"item":"Tea"},{"item":"Cake"}]}`, EscapeNone).Text
	want := "# Order\n\n- Tea\n- Cake\nDue\nEnd\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// An indented block tag still takes its line; an inline one keeps it.
	got = render(t, "x\n  {{#if a}}\n  y\n  {{/if}}\nz {{#if a}}w{{/if}}\n", `{"a":true}`, EscapeNone).Text
	if got != "x\n  y\nz w\n" {
		t.Errorf("indented: %q", got)
	}
}

func TestMissing(t *testing.T) {
	r := render(t, "{{name}} {{nmae}} {{#each lines}}{{x}}{{/each}}", `{"name":"A","lines":[{"y":1}]}`, EscapeNone)
	if r.Text != "A  " || strings.Join(r.Missing, ",") != "nmae,x" {
		t.Errorf("got %q, missing %v", r.Text, r.Missing)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"{{#each x}}a":                     "is not closed with {{/each}}",
		"a{{/if}}":                         "without its opening block",
		"{{#each x}}{{/if}}":               "expected {{/each}}",
		"{{#with x}}{{/with}}":             "is not a block",
		"{{#if}}{{/if}}":                   "needs a name",
		"line\n{{name":                     "line 2",
		"{{else}}":                         "outside a block",
		"{{#if a}}{{else}}{{else}}{{/if}}": "a second {{else}}",
		"{{ }}":                            "empty",
	}
	for tpl, want := range cases {
		_, err := Parse(tpl)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err %v, want %q", tpl, err, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add("{{#each a}}{{this}}{{else}}x{{/each}}\n{{#if b}}\ny\n{{/if}}")
	f.Fuzz(func(t *testing.T, s string) {
		p, err := Parse(s)
		if err != nil {
			return
		}
		p.Render(map[string]any{"a": []any{1.0, "x"}, "b": true}, EscapeHTML)
	})
}

func TestEscapeWord(t *testing.T) {
	r := render(t, "{{a}}|{{{a}}}", `{"a":"x<y\nz"}`, EscapeWord)
	want := `x&lt;y</w:t><w:br/><w:t xml:space="preserve">z|x&lt;y</w:t><w:br/><w:t xml:space="preserve">z`
	if r.Text != want {
		t.Errorf("got %q", r.Text)
	}
}

func TestRenderMax(t *testing.T) {
	p, _ := Parse("{{#each a}}{{#each root.a}}xxxxxxxxxx{{/each}}{{/each}}")
	list := make([]any, 1000)
	r := p.RenderMax(map[string]any{"a": list}, EscapeNone, 5000)
	if !r.TooLong || len(r.Text) > 5100 {
		t.Errorf("too long %v, %d bytes", r.TooLong, len(r.Text))
	}
}
