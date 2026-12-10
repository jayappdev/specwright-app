package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A new workspace's profile names its own stack, not Java and Maven
// whatever the code (a real run's agent had to work around it on Go).
func TestDetectStack(t *testing.T) {
	for files, want := range map[string]string{
		"go.mod":                            "Go/go",
		"pom.xml":                           "Java/Maven",
		"build.gradle":                      "Java/Gradle",
		"build.gradle.kts src/main/kotlin/": "Kotlin/Gradle",
		"app.csproj":                        "C#/dotnet",
		"pyproject.toml uv.lock":            "Python/uv",
		"requirements.txt":                  "Python/pip",
		"package.json pnpm-lock.yaml":       "TypeScript/pnpm",
		"package.json":                      "TypeScript/npm",
		"README.md":                         "/",
	} {
		dir := t.TempDir()
		for _, f := range strings.Fields(files) {
			p := filepath.Join(dir, f)
			if f[len(f)-1] == '/' {
				_ = os.MkdirAll(p, 0o755)
				continue
			}
			_ = os.WriteFile(p, []byte("x"), 0o644)
		}
		lang, build := DetectStack(dir)
		if lang+"/"+build != want {
			t.Errorf("%s: %s/%s, want %s", files, lang, build, want)
		}
	}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644)
	if p, err := LoadProfile(dir); err != nil || p.Lang != "Go" || p.Build != "go" {
		t.Fatal(p, err)
	}
	if err := SaveProfile(dir, &Profile{Lang: "Java", Build: "Maven"}); err != nil {
		t.Fatal(err)
	}
	if p, _ := LoadProfile(dir); p.Lang != "Java" {
		t.Fatal("a saved profile is the person's choice:", p.Lang)
	}
}
