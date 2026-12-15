package apphome

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// A string that starts with the project folder's name is a path built by
// hand. Such paths are what made renaming the folder a hunt through the
// code, so new Go code uses ProjectDir, ProjectRel or ProjectDirName.
// Prose that mentions the folder (prompts, messages) is not matched.
var handBuiltPath = regexp.MustCompile(`"\.codegen[/"]`)

func TestNoHandBuiltProjectPaths(t *testing.T) {
	var bad []string
	for _, dir := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.Contains(filepath.ToSlash(p), "/apphome/") {
				return nil
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			sc := bufio.NewScanner(f)
			sc.Buffer(nil, 1<<20)
			for n := 1; sc.Scan(); n++ {
				line := strings.TrimSpace(sc.Text())
				if !strings.HasPrefix(line, "//") && handBuiltPath.MatchString(line) {
					bad = append(bad, filepath.ToSlash(p)+":"+strconv.Itoa(n))
				}
			}
			return sc.Err()
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(bad) > 0 {
		t.Errorf("build these paths with apphome.ProjectDir, ProjectRel or ProjectDirName:\n%s", strings.Join(bad, "\n"))
	}
}
