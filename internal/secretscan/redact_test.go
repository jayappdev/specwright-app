package secretscan

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"proxy http://bob:hunter22@proxy.corp:8080 ok":     "proxy http://bob:[REDACTED]@proxy.corp:8080 ok",
		"Authorization: Basic Ym9iOmh1bnRlcjIy":            "Authorization: Basic [REDACTED]",
		"Cookie: session=abc123; theme=dark":               "Cookie: [REDACTED]",
		"token glpat-abcdefghijklmnopqrstu here":           "token [REDACTED] here",
		"a basic configuration of the build":               "a basic configuration of the build",
		"key sk-ant-abcdefghijklmnop":                      "key [REDACTED]",
		"eyJhbGciOiJIUzI1.eyJzdWIiOiIxMjM0.SflKxwRJSMeKKF": "[REDACTED]",
	} {
		if got := Redact(in); got != want {
			t.Errorf("Redact(%q) = %q, want %q", in, got, want)
		}
	}
	if strings.Contains(Redact("postgres://u:pw12345@db/x"), "pw12345") {
		t.Fatal("a database URL's password was kept")
	}
}
