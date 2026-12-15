package extension

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstallHint(t *testing.T) {
	cases := map[string]string{
		"npm error code E401\nnpm error Unable to authenticate":   "asked for a sign-in",
		"npm error Failed to replace env in config: ${NPM_TOKEN}": "keepEnvVars",
		"npm error code SELF_SIGNED_CERT_IN_CHAIN":                "corporate CA bundle",
		"npm error code ETIMEDOUT":                                "could not be reached",
		"npm error code E404\nnpm error 404 Not Found - GET":      "not found",
		"something else": "",
	}
	for out, want := range cases {
		got := installHint(strings.Split(out, "\n"))
		if want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%q: hint %q, want it to say %q", out, got, want)
		}
	}
}

// A failed install's error carries the installer's last lines, not only
// "exit status 1".
func TestInstallErrorCarriesOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as npm")
	}
	bin := t.TempDir()
	fake := "#!/bin/sh\necho 'npm error code E401'\necho 'npm error 401 Unauthorized - GET https://repo.example/is-number'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "npm"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	err := Install(context.Background(), t.TempDir(), dir, Extension{Name: "t", Lang: "Node.js", Deps: []string{"is-number@7.0.0"}}, PackageSettings{}, func(string) {})
	if err == nil {
		t.Fatal("install should fail")
	}
	for _, want := range []string{"npm install failed: exit status 1", "asked for a sign-in", "401 Unauthorized - GET https://repo.example/is-number"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}
