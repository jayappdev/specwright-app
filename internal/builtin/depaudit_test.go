package builtin

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseNpmAudit(t *testing.T) {
	out := `npm warn something first
{"auditReportVersion":2,"vulnerabilities":{
 "lodash":{"name":"lodash","severity":"high","range":"<4.17.21","via":[{"source":1106913,"url":"https://github.com/advisories/GHSA-35jh-r3h4-6jhm","title":"Command injection in lodash","severity":"high","range":"<4.17.21"}],"fixAvailable":{"name":"lodash","version":"4.17.21","isSemVerMajor":false}},
 "wrapper":{"name":"wrapper","severity":"moderate","range":"1.0.0","via":["lodash"],"fixAvailable":true}}}`
	vs, _, err := parseNpmAudit(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 2 || vs[0].Package != "lodash" || vs[0].ID != "GHSA-35jh-r3h4-6jhm" || vs[0].FixedIn != "lodash@4.17.21" || vs[0].Severity != "high" {
		t.Fatalf("got %+v", vs)
	}
	if vs[1].Package != "wrapper" || vs[1].ID != "through lodash" {
		t.Fatalf("got %+v", vs[1])
	}
	if _, _, err := parseNpmAudit(`{"error":{"code":"ENOLOCK","summary":"This command requires an existing lockfile."}}`); err == nil || !strings.Contains(err.Error(), "lockfile") {
		t.Fatalf("want the lockfile error, got %v", err)
	}
}

func TestParseNpmOutdated(t *testing.T) {
	_, os, err := parseNpmOutdated(`{"react":{"current":"17.0.2","wanted":"17.0.2","latest":"19.0.0"},"left-pad":{"wanted":"1.3.0","latest":"1.3.0"}}`)
	if err != nil || len(os) != 2 {
		t.Fatalf("got %+v %v", os, err)
	}
	if _, os, err := parseNpmOutdated(""); err != nil || len(os) != 0 {
		t.Fatalf("empty output means nothing outdated, got %v %v", os, err)
	}
}

func TestParseGovulncheck(t *testing.T) {
	out := `{"config":{"protocol_version":"v1.0.0"}}
{"osv":{"id":"GO-2024-2611","summary":"Infinite loop in JSON unmarshaling"}}
{"osv":{"id":"GO-2023-1111","summary":"Not reached"}}
{"finding":{"osv":"GO-2024-2611","fixed_version":"v1.33.0","trace":[{"module":"google.golang.org/protobuf","version":"v1.32.0","package":"google.golang.org/protobuf/encoding/protojson","function":"Unmarshal"}]}}
{"finding":{"osv":"GO-2023-1111","fixed_version":"v0.5.0","trace":[{"module":"example.com/m","version":"v0.4.0"}]}}`
	vs, _, err := parseGovulncheck(out)
	if err != nil || len(vs) != 2 {
		t.Fatalf("got %+v %v", vs, err)
	}
	if vs[0].ID != "GO-2024-2611" || !*vs[0].Called || vs[0].FixedIn != "v1.33.0" || vs[0].Summary == "" {
		t.Fatalf("got %+v", vs[0])
	}
	if *vs[1].Called {
		t.Fatalf("a module-level finding is not called: %+v", vs[1])
	}
	if _, _, err := parseGovulncheck("govulncheck: loading packages: no go.mod"); err == nil {
		t.Fatal("want an error for output that is not JSON")
	}
}

func TestParseGoOutdated(t *testing.T) {
	out := `{"Path":"example.com/me","Main":true}
{"Path":"golang.org/x/text","Version":"v0.3.0","Update":{"Version":"v0.21.0"}}
{"Path":"golang.org/x/sys","Version":"v0.1.0","Indirect":true,"Update":{"Version":"v0.28.0"}}
{"Path":"github.com/a/b","Version":"v1.0.0"}`
	_, os, err := parseGoOutdated(out)
	if err != nil || len(os) != 1 || os[0].Package != "golang.org/x/text" || os[0].Latest != "v0.21.0" {
		t.Fatalf("got %+v %v", os, err)
	}
}

func TestParsePipAudit(t *testing.T) {
	out := `{"dependencies":[{"name":"requests","version":"2.19.0","vulns":[{"id":"PYSEC-2018-28","fix_versions":["2.20.0"],"aliases":["CVE-2018-18074"],"description":"The Requests package sends an Authorization header. More text here."}]},{"name":"idna","version":"3.7","vulns":[]}],"fixes":[]}`
	vs, _, err := parsePipAudit(out)
	if err != nil || len(vs) != 1 {
		t.Fatalf("got %+v %v", vs, err)
	}
	if vs[0].ID != "PYSEC-2018-28 (CVE-2018-18074)" || vs[0].FixedIn != "2.20.0" || vs[0].Summary != "The Requests package sends an Authorization header." {
		t.Fatalf("got %+v", vs[0])
	}
}

func TestParseCargo(t *testing.T) {
	vs, _, err := parseCargoAudit(`{"vulnerabilities":{"found":true,"count":1,"list":[{"advisory":{"id":"RUSTSEC-2020-0071","title":"Potential segfault in the time crate"},"versions":{"patched":[">=0.2.23"]},"package":{"name":"time","version":"0.1.45"}}]}}`)
	if err != nil || len(vs) != 1 || vs[0].ID != "RUSTSEC-2020-0071" || vs[0].FixedIn != ">=0.2.23" {
		t.Fatalf("got %+v %v", vs, err)
	}
	_, os, err := parseCargoOutdated(`{"crate_name":"me","dependencies":[{"name":"serde","project":"1.0.100","compat":"1.0.200","latest":"1.0.200","kind":"Normal","platform":null},{"name":"rand","project":"0.8.5","latest":"---"}]}`)
	if err != nil || len(os) != 1 || os[0].Package != "serde" {
		t.Fatalf("got %+v %v", os, err)
	}
}

func TestParseDotnet(t *testing.T) {
	out := `{"version":1,"parameters":"--vulnerable","projects":[{"path":"a.csproj","frameworks":[{"framework":"net8.0",
	"topLevelPackages":[{"id":"Newtonsoft.Json","requestedVersion":"12.0.1","resolvedVersion":"12.0.1","latestVersion":"13.0.3","vulnerabilities":[{"severity":"High","advisoryurl":"https://github.com/advisories/GHSA-5crp-9r3c-p9vr"}]}],
	"transitivePackages":[]}]}]}`
	vs, os, err := parseDotnet(out)
	if err != nil || len(vs) != 1 || vs[0].ID != "GHSA-5crp-9r3c-p9vr" || vs[0].Severity != "High" {
		t.Fatalf("got %+v %v", vs, err)
	}
	if len(os) != 1 || os[0].Latest != "13.0.3" {
		t.Fatalf("got %+v", os)
	}
}

func TestParseMavenVersions(t *testing.T) {
	out := `[INFO] --- versions:2.18.0:display-dependency-updates (default-cli) @ app ---
[INFO] The following dependencies in Dependencies have newer versions:
[INFO]   org.slf4j:slf4j-api ................................. 1.7.36 -> 2.0.16
[INFO]   org.example.with.a.very.long.group:and-a-long-artifact-name ...
[INFO]                                                         1.0 -> 1.2
[INFO]
[INFO] BUILD SUCCESS`
	_, os, err := parseMavenVersions(out)
	if err != nil || len(os) != 2 {
		t.Fatalf("got %+v %v", os, err)
	}
	if os[0].Package != "org.slf4j:slf4j-api" || os[0].Current != "1.7.36" || os[0].Latest != "2.0.16" {
		t.Fatalf("got %+v", os[0])
	}
	if os[1].Package != "org.example.with.a.very.long.group:and-a-long-artifact-name" || os[1].Latest != "1.2" {
		t.Fatalf("got %+v", os[1])
	}
}

func TestDependencyAuditRunsTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as npm")
	}
	b, root := box(t)
	writeFiles(t, root, map[string]string{"package.json": `{"name":"x"}`, "pom.xml": "<project/>"})
	bin := t.TempDir()
	// A stand-in npm: audit finds one problem, outdated one update.
	script := `#!/bin/sh
case "$1" in
audit) echo '{"vulnerabilities":{"minimist":{"name":"minimist","severity":"critical","range":"<1.2.6","via":[{"url":"https://github.com/advisories/GHSA-xvch-5gv4-984h","title":"Prototype pollution"}],"fixAvailable":{"name":"minimist","version":"1.2.8"}}}}'; exit 1;;
outdated) echo '{"react":{"current":"18.2.0","latest":"19.0.0"},"zod":{"current":"3.22.0","latest":"3.24.1"}}'; exit 1;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "npm"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	out := call(t, b, "dependency_audit", map[string]any{})
	for _, want := range []string{
		"1 known vulnerability, 2 outdated packages (ran npm audit, npm outdated)",
		"minimist <1.2.6: GHSA-xvch-5gv4-984h (critical) Prototype pollution; fixed in minimist@1.2.8",
		"react 18.2.0 → 19.0.0 (major",
		"zod 3.22.0 → 3.24.1\n",
		"Not checked: maven versions (mvn is not installed; install Maven)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}

	out = call(t, b, "dependency_audit", map[string]any{"check": "vulnerable"})
	if strings.Contains(out, "outdated") || strings.Contains(out, "maven") {
		t.Errorf("check vulnerable ran the outdated tools:\n%s", out)
	}
	if err := callErr(t, b, "dependency_audit", map[string]any{"check": "old"}); err == nil {
		t.Error("want an error for an unknown check")
	}
}

func TestDependencyAuditNoManifest(t *testing.T) {
	b, _ := box(t)
	if err := callErr(t, b, "dependency_audit", map[string]any{}); err == nil || !strings.Contains(err.Error(), "no package manifest") {
		t.Fatalf("got %v", err)
	}
	if err := callErr(t, b, "dependency_audit", map[string]any{"path": "../outside"}); err == nil {
		t.Fatal("a path outside the workspace must be refused")
	}
}

func TestMajorOf(t *testing.T) {
	for v, want := range map[string]string{"v1.2.3": "1", "19.0.0": "19", "0.25.12": "0.25", "0.28.2": "0.28", "2.0.0-rc.1": "2", "3": "3", "not installed": "not installed"} {
		if got := majorOf(v); got != want {
			t.Errorf("majorOf(%q) = %q, want %q", v, got, want)
		}
	}
}

func TestParseGovulncheckCutShort(t *testing.T) {
	out := "{\n  \"config\": {\"protocol_version\": \"v1.0.0\"}\n}\n{\"progress\": {\"message\": \"Fetching vulnerabilities from the database...\"}}\n\ngovulncheck: fetching vulnerabilities: Get \"https://vuln.go.dev/index/modules.json.gz\": Forbidden\n"
	if _, _, err := parseGovulncheck(out); err == nil || !strings.Contains(err.Error(), "Forbidden") {
		t.Fatalf("a run cut short must be an error, got %v", err)
	}
}
