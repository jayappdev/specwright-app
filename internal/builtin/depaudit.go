package builtin

// dependency_audit: which of the project's packages have known
// vulnerabilities and which are out of date, from each ecosystem's own
// tools (npm audit and outdated, govulncheck and go list -m -u, pip-audit,
// cargo audit and outdated, dotnet list package, Maven's versions plugin).
// They ask their registries, through the proxy set in Packages & proxy
// (the box's environment). A tool that is not installed is named, with how
// to get it; nothing is installed here.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Vuln is a known vulnerability in a package the project uses.
type Vuln struct {
	Package  string `json:"package"`
	Version  string `json:"version,omitempty"`
	ID       string `json:"id"`
	Severity string `json:"severity,omitempty"`
	Summary  string `json:"summary,omitempty"`
	FixedIn  string `json:"fixedIn,omitempty"`
	// Called is set by govulncheck: the project's code reaches the
	// vulnerable function (not just the module).
	Called *bool  `json:"called,omitempty"`
	Tool   string `json:"tool"`
}

// Outdated is a package with a newer version.
type Outdated struct {
	Package string `json:"package"`
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Major   bool   `json:"major,omitempty"` // the newer version changes the major number
	Tool    string `json:"tool"`
}

// AuditResult is what dependency_audit found.
type AuditResult struct {
	Dir             string     `json:"dir"`
	Ran             []string   `json:"ran"`
	Skipped         []string   `json:"skipped,omitempty"`
	Vulnerabilities []Vuln     `json:"vulnerabilities"`
	Outdated        []Outdated `json:"outdated"`
}

type auditor struct {
	name    string
	kind    string // vulnerable or outdated
	argv    []string
	install string // how to get the tool, when it is missing
	parse   func(out string) ([]Vuln, []Outdated, error)
}

func dependencyAudit(ctx context.Context, b *Box, a args) (string, error) {
	abs, rel, err := b.resolve(firstStr(a.str("path"), "."))
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", rel)
	}
	check := strings.ToLower(firstStr(strings.TrimSpace(a.str("check")), "all"))
	if check != "all" && check != "vulnerable" && check != "outdated" {
		return "", fmt.Errorf("check must be all, vulnerable or outdated, not %q", check)
	}
	timeout := time.Duration(a.num("timeout_seconds", 300, 10, 1800)) * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	auditors := detectAuditors(abs)
	if len(auditors) == 0 {
		return "", fmt.Errorf("no package manifest found in %s (looked for package.json, go.mod, requirements.txt or pyproject.toml, Cargo.toml, a .NET project, pom.xml)", rel)
	}
	res := AuditResult{Dir: rel, Vulnerabilities: []Vuln{}, Outdated: []Outdated{}}
	for _, au := range auditors {
		if check != "all" && check != au.kind {
			continue
		}
		if _, err := exec.LookPath(au.argv[0]); err != nil && !strings.HasPrefix(au.argv[0], "./") {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s (%s is not installed; %s)", au.name, au.argv[0], au.install))
			continue
		}
		out, runErr := b.runIn(ctx, abs, au.argv)
		if ctx.Err() != nil {
			res.Skipped = append(res.Skipped, au.name+" (stopped: timeout_seconds ran out)")
			break
		}
		vs, outs, err := au.parse(out)
		if err != nil {
			// Most of these tools exit non-zero when they find something,
			// so the exit code says little; output that cannot be read
			// does.
			why := err.Error()
			if tail := lastLines(out, 1); runErr != nil && tail != "" && !strings.Contains(why, tail) {
				why += ": " + tail
			}
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s (%s)", au.name, oneLine(why)))
			continue
		}
		res.Ran = append(res.Ran, au.name)
		for i := range vs {
			vs[i].Tool = au.name
		}
		for i := range outs {
			outs[i].Tool = au.name
			outs[i].Major = majorOf(outs[i].Current) != majorOf(outs[i].Latest)
		}
		res.Vulnerabilities = append(res.Vulnerabilities, vs...)
		res.Outdated = append(res.Outdated, outs...)
	}
	sort.SliceStable(res.Vulnerabilities, func(i, j int) bool {
		return sevRank(res.Vulnerabilities[i].Severity) > sevRank(res.Vulnerabilities[j].Severity)
	})
	sort.SliceStable(res.Outdated, func(i, j int) bool { return res.Outdated[i].Package < res.Outdated[j].Package })
	if strings.EqualFold(a.str("format"), "json") {
		return toJSON(res), nil
	}
	return auditText(res, check), nil
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 200 {
		s = s[:197] + "…"
	}
	return s
}

func sevRank(s string) int {
	switch strings.ToLower(s) {
	case "critical":
		return 4
	case "high":
		return 3
	case "moderate", "medium":
		return 2
	case "low":
		return 1
	}
	return 0
}

// majorOf is the part of a version that marks breaking changes: the
// first number, or the first two below 1.0 (0.25 to 0.28 may break, as
// semver allows).
func majorOf(v string) string {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.SplitN(v, ".", 3)
	if parts[0] == "0" && len(parts) > 1 {
		return "0." + parts[1]
	}
	return parts[0]
}

func detectAuditors(dir string) []auditor {
	has := func(n string) bool { _, err := os.Stat(filepath.Join(dir, n)); return err == nil }
	var as []auditor
	if has("package.json") {
		as = append(as,
			auditor{name: "npm audit", kind: "vulnerable", argv: []string{"npm", "audit", "--json"}, install: "it comes with Node.js", parse: parseNpmAudit},
			auditor{name: "npm outdated", kind: "outdated", argv: []string{"npm", "outdated", "--json"}, install: "it comes with Node.js", parse: parseNpmOutdated},
		)
	}
	if has("go.mod") {
		as = append(as,
			auditor{name: "govulncheck", kind: "vulnerable", argv: []string{"govulncheck", "-json", "./..."}, install: "install it with go install golang.org/x/vuln/cmd/govulncheck@latest", parse: parseGovulncheck},
			auditor{name: "go list -m -u", kind: "outdated", argv: []string{"go", "list", "-m", "-u", "-json", "all"}, install: "install Go", parse: parseGoOutdated},
		)
	}
	if has("requirements.txt") || has("pyproject.toml") || has("Pipfile.lock") || has("poetry.lock") {
		argv := []string{"pip-audit", "-f", "json", "--progress-spinner", "off"}
		if has("requirements.txt") {
			argv = append(argv, "-r", "requirements.txt")
		}
		as = append(as, auditor{name: "pip-audit", kind: "vulnerable", argv: argv, install: "install it with pip install pip-audit", parse: parsePipAudit})
	}
	if has("Cargo.toml") {
		as = append(as,
			auditor{name: "cargo audit", kind: "vulnerable", argv: []string{"cargo-audit", "audit", "--json"}, install: "install it with cargo install cargo-audit", parse: parseCargoAudit},
			auditor{name: "cargo outdated", kind: "outdated", argv: []string{"cargo-outdated", "outdated", "--format", "json", "--root-deps-only"}, install: "install it with cargo install cargo-outdated", parse: parseCargoOutdated},
		)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.sln")); len(m) > 0 || hasGlob(dir, "*.csproj") || hasGlob(dir, "*.fsproj") {
		as = append(as,
			auditor{name: "dotnet vulnerable", kind: "vulnerable", argv: []string{"dotnet", "list", "package", "--vulnerable", "--include-transitive", "--format", "json"}, install: "install the .NET SDK (7.0.200 or newer)", parse: parseDotnet},
			auditor{name: "dotnet outdated", kind: "outdated", argv: []string{"dotnet", "list", "package", "--outdated", "--format", "json"}, install: "install the .NET SDK (7.0.200 or newer)", parse: parseDotnet},
		)
	}
	if has("pom.xml") {
		mvn := "mvn"
		if has("mvnw") {
			mvn = "./mvnw"
		}
		as = append(as, auditor{name: "maven versions", kind: "outdated", argv: []string{mvn, "-B", "versions:display-dependency-updates", "-DprocessDependencyManagement=false"}, install: "install Maven", parse: parseMavenVersions})
	}
	return as
}

func hasGlob(dir, pat string) bool {
	m, _ := filepath.Glob(filepath.Join(dir, pat))
	return len(m) > 0
}

// jsonStart finds the JSON in a tool's output, after any lines it printed
// first.
func jsonStart(out string) (string, error) {
	i := strings.IndexAny(out, "{[")
	if i < 0 {
		return "", fmt.Errorf("no JSON in its output: %s", lastLines(out, 2))
	}
	return out[i:], nil
}

// --- the tools' answers -----------------------------------------------------------

func parseNpmAudit(out string) ([]Vuln, []Outdated, error) {
	js, err := jsonStart(out)
	if err != nil {
		return nil, nil, err
	}
	var r struct {
		Error *struct {
			Summary string `json:"summary"`
		} `json:"error"`
		Vulnerabilities map[string]struct {
			Name         string            `json:"name"`
			Severity     string            `json:"severity"`
			Range        string            `json:"range"`
			Via          []json.RawMessage `json:"via"`
			FixAvailable json.RawMessage   `json:"fixAvailable"`
		} `json:"vulnerabilities"`
	}
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		return nil, nil, fmt.Errorf("npm audit: %v", err)
	}
	if r.Error != nil {
		return nil, nil, fmt.Errorf("npm audit: %s", r.Error.Summary)
	}
	var vs []Vuln
	for name, v := range r.Vulnerabilities {
		fix := ""
		var fa struct {
			Name          string `json:"name"`
			Version       string `json:"version"`
			IsSemVerMajor bool   `json:"isSemVerMajor"`
		}
		if json.Unmarshal(v.FixAvailable, &fa) == nil && fa.Version != "" {
			fix = fa.Name + "@" + fa.Version
			if fa.IsSemVerMajor {
				fix += " (a major update)"
			}
		}
		direct := false
		for _, raw := range v.Via {
			var adv struct {
				Source   any    `json:"source"`
				URL      string `json:"url"`
				Title    string `json:"title"`
				Severity string `json:"severity"`
				Range    string `json:"range"`
			}
			if json.Unmarshal(raw, &adv) != nil || adv.Title == "" {
				continue // a name: vulnerable through another package
			}
			direct = true
			vs = append(vs, Vuln{Package: name, Version: v.Range, ID: advisoryID(adv.URL, adv.Source), Severity: firstStr(adv.Severity, v.Severity), Summary: adv.Title, FixedIn: fix})
		}
		if !direct {
			var via []string
			for _, raw := range v.Via {
				var s string
				if json.Unmarshal(raw, &s) == nil {
					via = append(via, s)
				}
			}
			vs = append(vs, Vuln{Package: name, Version: v.Range, ID: "through " + strings.Join(via, ", "), Severity: v.Severity, FixedIn: fix})
		}
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].Package < vs[j].Package })
	return vs, nil, nil
}

var ghsaRE = regexp.MustCompile(`GHSA-[0-9a-z]{4}-[0-9a-z]{4}-[0-9a-z]{4}`)

func advisoryID(url string, source any) string {
	if m := ghsaRE.FindString(url); m != "" {
		return m
	}
	if url != "" {
		return url
	}
	return fmt.Sprint(source)
}

func parseNpmOutdated(out string) ([]Vuln, []Outdated, error) {
	if strings.TrimSpace(out) == "" {
		return nil, nil, nil // nothing outdated
	}
	js, err := jsonStart(out)
	if err != nil {
		return nil, nil, err
	}
	var r map[string]json.RawMessage
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		return nil, nil, fmt.Errorf("npm outdated: %v", err)
	}
	var outs []Outdated
	for name, raw := range r {
		var e struct{ Current, Wanted, Latest string }
		if name == "error" || json.Unmarshal(raw, &e) != nil || e.Latest == "" {
			continue
		}
		outs = append(outs, Outdated{Package: name, Current: firstStr(e.Current, "not installed"), Latest: e.Latest})
	}
	return nil, outs, nil
}

func parseGovulncheck(out string) ([]Vuln, []Outdated, error) {
	dec := json.NewDecoder(strings.NewReader(out))
	osv := map[string]string{}
	type found struct {
		module, version, fixed string
		called                 bool
	}
	finds := map[string]*found{}
	var order []string
	for dec.More() {
		var m struct {
			Config *json.RawMessage `json:"config"`
			OSV    *struct {
				ID      string   `json:"id"`
				Summary string   `json:"summary"`
				Aliases []string `json:"aliases"`
			} `json:"osv"`
			Finding *struct {
				OSV          string `json:"osv"`
				FixedVersion string `json:"fixed_version"`
				Trace        []struct {
					Module   string `json:"module"`
					Version  string `json:"version"`
					Function string `json:"function"`
				} `json:"trace"`
			} `json:"finding"`
		}
		if err := dec.Decode(&m); err != nil {
			// It writes its error after the JSON it had so far (such as
			// when the vulnerability database cannot be reached): a
			// partial answer must not read as "nothing found".
			return nil, nil, fmt.Errorf("govulncheck: %s", lastLines(out, 1))
		}
		if m.OSV != nil {
			osv[m.OSV.ID] = m.OSV.Summary
		}
		if f := m.Finding; f != nil && len(f.Trace) > 0 {
			fd := finds[f.OSV]
			if fd == nil {
				fd = &found{module: f.Trace[0].Module, version: f.Trace[0].Version, fixed: f.FixedVersion}
				finds[f.OSV] = fd
				order = append(order, f.OSV)
			}
			if f.Trace[0].Function != "" {
				fd.called = true
			}
		}
	}
	var vs []Vuln
	for _, id := range order {
		f := finds[id]
		called := f.called
		vs = append(vs, Vuln{Package: f.module, Version: f.version, ID: id, Summary: osv[id], FixedIn: f.fixed, Called: &called})
	}
	return vs, nil, nil
}

func parseGoOutdated(out string) ([]Vuln, []Outdated, error) {
	dec := json.NewDecoder(strings.NewReader(out))
	var outs []Outdated
	for dec.More() {
		var m struct {
			Path, Version  string
			Main, Indirect bool
			Update         *struct{ Version string }
		}
		if err := dec.Decode(&m); err != nil {
			return nil, nil, fmt.Errorf("go list: %s", lastLines(out, 2))
		}
		if !m.Main && !m.Indirect && m.Update != nil {
			outs = append(outs, Outdated{Package: m.Path, Current: m.Version, Latest: m.Update.Version})
		}
	}
	return nil, outs, nil
}

func parsePipAudit(out string) ([]Vuln, []Outdated, error) {
	js, err := jsonStart(out)
	if err != nil {
		return nil, nil, err
	}
	type dep struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Vulns   []struct {
			ID          string   `json:"id"`
			FixVersions []string `json:"fix_versions"`
			Aliases     []string `json:"aliases"`
			Description string   `json:"description"`
		} `json:"vulns"`
	}
	var deps []dep
	var wrapped struct {
		Dependencies []dep `json:"dependencies"`
	}
	if json.Unmarshal([]byte(js), &wrapped) == nil && wrapped.Dependencies != nil {
		deps = wrapped.Dependencies
	} else if err := json.Unmarshal([]byte(js), &deps); err != nil {
		return nil, nil, fmt.Errorf("pip-audit: %v", err)
	}
	var vs []Vuln
	for _, d := range deps {
		for _, v := range d.Vulns {
			id := v.ID
			for _, a := range v.Aliases {
				if strings.HasPrefix(a, "CVE-") {
					id += " (" + a + ")"
					break
				}
			}
			vs = append(vs, Vuln{Package: d.Name, Version: d.Version, ID: id, Summary: firstSentence(v.Description, 160), FixedIn: strings.Join(v.FixVersions, ", ")})
		}
	}
	return vs, nil, nil
}

func firstSentence(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, ". "); i > 0 {
		s = s[:i+1]
	}
	if len(s) > max {
		s = s[:max-1] + "…"
	}
	return s
}

func parseCargoAudit(out string) ([]Vuln, []Outdated, error) {
	js, err := jsonStart(out)
	if err != nil {
		return nil, nil, err
	}
	var r struct {
		Vulnerabilities struct {
			List []struct {
				Advisory struct{ ID, Title string } `json:"advisory"`
				Versions struct {
					Patched []string `json:"patched"`
				} `json:"versions"`
				Package struct{ Name, Version string } `json:"package"`
			} `json:"list"`
		} `json:"vulnerabilities"`
	}
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		return nil, nil, fmt.Errorf("cargo audit: %v", err)
	}
	var vs []Vuln
	for _, v := range r.Vulnerabilities.List {
		vs = append(vs, Vuln{Package: v.Package.Name, Version: v.Package.Version, ID: v.Advisory.ID, Summary: v.Advisory.Title, FixedIn: strings.Join(v.Versions.Patched, ", ")})
	}
	return vs, nil, nil
}

func parseCargoOutdated(out string) ([]Vuln, []Outdated, error) {
	js, err := jsonStart(out)
	if err != nil {
		return nil, nil, err
	}
	var r struct {
		Dependencies []struct {
			Name, Project, Latest string
		} `json:"dependencies"`
	}
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		return nil, nil, fmt.Errorf("cargo outdated: %v", err)
	}
	var outs []Outdated
	for _, d := range r.Dependencies {
		if d.Latest != "" && d.Latest != "---" && d.Latest != d.Project {
			outs = append(outs, Outdated{Package: d.Name, Current: d.Project, Latest: d.Latest})
		}
	}
	return nil, outs, nil
}

func parseDotnet(out string) ([]Vuln, []Outdated, error) {
	js, err := jsonStart(out)
	if err != nil {
		return nil, nil, err
	}
	type pkg struct {
		ID              string `json:"id"`
		ResolvedVersion string `json:"resolvedVersion"`
		LatestVersion   string `json:"latestVersion"`
		Vulnerabilities []struct {
			Severity    string `json:"severity"`
			AdvisoryURL string `json:"advisoryurl"`
		} `json:"vulnerabilities"`
	}
	var r struct {
		Projects []struct {
			Path       string `json:"path"`
			Frameworks []struct {
				TopLevelPackages   []pkg `json:"topLevelPackages"`
				TransitivePackages []pkg `json:"transitivePackages"`
			} `json:"frameworks"`
		} `json:"projects"`
	}
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		return nil, nil, fmt.Errorf("dotnet list package: %v", err)
	}
	var vs []Vuln
	var outs []Outdated
	seen := map[string]bool{}
	for _, p := range r.Projects {
		for _, f := range p.Frameworks {
			for _, k := range append(append([]pkg{}, f.TopLevelPackages...), f.TransitivePackages...) {
				for _, v := range k.Vulnerabilities {
					key := k.ID + k.ResolvedVersion + v.AdvisoryURL
					if !seen[key] {
						seen[key] = true
						vs = append(vs, Vuln{Package: k.ID, Version: k.ResolvedVersion, ID: advisoryID(v.AdvisoryURL, ""), Severity: v.Severity})
					}
				}
				if k.LatestVersion != "" && k.LatestVersion != k.ResolvedVersion && !seen["o"+k.ID] {
					seen["o"+k.ID] = true
					outs = append(outs, Outdated{Package: k.ID, Current: k.ResolvedVersion, Latest: k.LatestVersion})
				}
			}
		}
	}
	return vs, outs, nil
}

// mavenUpdateRE: "[INFO]   org.slf4j:slf4j-api ........ 1.7.36 -> 2.0.16".
var mavenUpdateRE = regexp.MustCompile(`^\[INFO\]\s+([\w.\-]+:[\w.\-]+)\s*\.*\s*(\S+)\s+->\s+(\S+)\s*$`)

func parseMavenVersions(out string) ([]Vuln, []Outdated, error) {
	if !strings.Contains(out, "BUILD SUCCESS") && !strings.Contains(out, "->") {
		return nil, nil, fmt.Errorf("%s", lastLines(out, 2))
	}
	var outs []Outdated
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	pending := ""
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), " ")
		// a long name puts the versions on the next line
		if pending != "" {
			l = pending + " " + strings.TrimSpace(strings.TrimPrefix(l, "[INFO]"))
			pending = ""
		}
		if m := mavenUpdateRE.FindStringSubmatch(l); m != nil {
			outs = append(outs, Outdated{Package: m[1], Current: m[2], Latest: m[3]})
		} else if strings.HasPrefix(l, "[INFO]   ") && strings.Contains(l, ":") && strings.HasSuffix(l, "...") {
			pending = l
		}
	}
	return nil, outs, nil
}

func auditText(r AuditResult, check string) string {
	var s strings.Builder
	parts := []string{}
	if check != "outdated" {
		parts = append(parts, plural(len(r.Vulnerabilities), "known vulnerability", "known vulnerabilities"))
	}
	if check != "vulnerable" {
		parts = append(parts, plural(len(r.Outdated), "outdated package", "outdated packages"))
	}
	if len(r.Ran) == 0 {
		s.WriteString("Nothing could be checked.\n")
	} else {
		fmt.Fprintf(&s, "%s (ran %s).\n", strings.Join(parts, ", "), strings.Join(r.Ran, ", "))
	}
	if len(r.Vulnerabilities) > 0 {
		s.WriteString("\nVulnerable:\n")
		for _, v := range r.Vulnerabilities {
			line := "- " + v.Package
			if v.Version != "" {
				line += " " + v.Version
			}
			line += ": " + v.ID
			if v.Severity != "" {
				line += " (" + v.Severity + ")"
			}
			if v.Summary != "" {
				line += " " + v.Summary
			}
			if v.Called != nil && !*v.Called {
				line += "; your code does not call the affected functions"
			}
			if v.FixedIn != "" {
				line += "; fixed in " + v.FixedIn
			}
			s.WriteString(line + "\n")
		}
	}
	if len(r.Outdated) > 0 {
		s.WriteString("\nOutdated:\n")
		for _, o := range r.Outdated {
			major := ""
			if o.Major {
				major = " (major: check for breaking changes)"
			}
			fmt.Fprintf(&s, "- %s %s → %s%s\n", o.Package, o.Current, o.Latest, major)
		}
	}
	if len(r.Skipped) > 0 {
		s.WriteString("\nNot checked: " + strings.Join(r.Skipped, "; ") + ".")
	}
	return strings.TrimRight(s.String(), "\n")
}
