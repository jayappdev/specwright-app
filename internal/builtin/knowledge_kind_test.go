package builtin

import "testing"

func TestKindArg(t *testing.T) {
	cases := map[string][2]string{
		"":               {"", ""},
		"Business":       {"business", ""},
		"technical api":  {"technical", "api"},
		"rule":           {"business", "rule"},
		"  data-model  ": {"technical", "data-model"},
	}
	for in, want := range cases {
		k, ty, err := kindArg(in)
		if err != nil || k != want[0] || ty != want[1] {
			t.Errorf("%q → %q %q %v", in, k, ty, err)
		}
	}
	for _, bad := range []string{"other", "business api", "a b c"} {
		if _, _, err := kindArg(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
