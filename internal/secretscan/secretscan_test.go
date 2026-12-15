package secretscan

import (
	"strings"
	"testing"
)

// The run store's redaction must not change because its pattern moved here.
func TestTokensUnchanged(t *testing.T) {
	const was = `(sk-ant-[A-Za-z0-9_\-]{8,}|github_pat_[A-Za-z0-9_]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|xox[abpr]-[A-Za-z0-9\-]{10,}|AKIA[0-9A-Z]{16}|(?i:bearer)\s+[A-Za-z0-9._\-]{16,})`
	if Tokens.String() != was {
		t.Fatalf("Tokens is\n%s\nwas\n%s", Tokens, was)
	}
}

// The keys below are fake, and split so that this file holds none whole
// for a scanner (GitHub's push protection, or secret_scan) to report.
func TestFinds(t *testing.T) {
	cases := map[string]string{ // line → the rule it should find
		`token := "gh` + `p_aB3dE5fG7hI9jK1lM3nO5pQ7rS9tU1vW3xY5"`:                       "github",
		`ANTHROPIC_API_KEY=sk-` + `ant-api03-Zx8Qv2LmN5pR7tW9yB1dF3hJ6kM0`:               "anthropic",
		`aws_access_key_id = AK` + `IAZ7Q3M5N8P2R4T6V9`:                                  "aws-key-id",
		`aws_secret_access_key = "wJalrXUtnFEMI/` + `K7MDENG/bPxRfiCYzQ9w8v7u6t"`:        "aws-secret",
		`-----BEGIN RSA PRIVATE ` + `KEY-----`:                                           "private-key",
		`-----BEGIN OPENSSH PRIVATE ` + `KEY-----`:                                       "private-key",
		`url: postgres://orders:Qz7!vR2mK9@db.internal:5432/orders`:                      "url-password",
		`"password": "Hx9#mQ2$vL7pW4"`:                                                   "assignment",
		`client_secret: 'f8Kq2Lm9Zt4Wx7Rb'`:                                              "assignment",
		`key = "AI` + `zaSyD8kQ2mZ7xW4vR9tL3pN6bH1jF5gC0yE2u"`:                           "google",
		`Authorization: Bearer 9f8e7d6c5b4a39281706f5e4d3c2b1a0`:                         "bearer",
		`STRIPE=sk_` + `live_51Hx9Kq2Lm8Zt4Wx7Rb3Nc6Vd`:                                  "stripe",
		`jwt=eyJhbGciOiJIUzI1NiJ9.` + `eyJzdWIiOiIxMjM0NTY3ODkwIn0.dBjftJeZ4CVPmB92K27u`: "jwt",
	}
	for line, rule := range cases {
		f := Line(line, 3)
		if len(f) != 1 || f[0].Rule != rule || f[0].Line != 3 {
			t.Errorf("%s: %+v, want one %s", line, f, rule)
			continue
		}
		if strings.Contains(f[0].Masked, line[f[0].Column+5:]) && f[0].Rule != "private-key" {
			t.Errorf("%s: the masked value shows too much: %s", line, f[0].Masked)
		}
	}
}

func TestSkips(t *testing.T) {
	for _, line := range []string{
		`password = "${DB_PASSWORD}"`,
		`password: "changeme123"`,
		`api_key = "<your api key>"`,
		`secret = "aaaaaaaaaaaa"`,
		`password = "correcthorse"`, // a word, not a key
		`url = "https://user:${PASS}@host/"`,
		`token := "gh` + `p_aB3dE5fG7hI9jK1lM3nO5pQ7rS9tU1vW3xY5" // secret-scan: ignore`,
		`const example = "postgres://user:password@localhost/db"`,
		`fmt.Println("hello world")`,
	} {
		if f := Line(line, 1); len(f) != 0 {
			t.Errorf("%s: %+v", line, f)
		}
	}
}

func TestMask(t *testing.T) {
	if m := Mask("gh" + "p_aB3dE5fG7hI9jK1lM3nO5pQ7rS9tU1vW3xY5"); m != "ghp_… (40 characters)" {
		t.Errorf("mask %q", m)
	}
	if m := Mask("Qz7!vR2mK9"); m != "Qz… (10 characters)" {
		t.Errorf("short mask %q", m)
	}
}

func TestText(t *testing.T) {
	f := Text("a\nb\r\npassword = \"Hx9#mQ2$vL7pW4\"\n")
	if len(f) != 1 || f[0].Line != 3 || f[0].Column != 13 {
		t.Fatalf("%+v", f)
	}
}
