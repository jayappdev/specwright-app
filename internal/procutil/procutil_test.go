package procutil

import (
	"bufio"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestCommandKeepsItsArguments(t *testing.T) {
	c := CommandContext(context.Background(), "git", "status", "--short")
	if got := strings.Join(c.Args, " "); got != "git status --short" {
		t.Errorf("args = %q", got)
	}
	if c := Command("git"); CreateNoWindow != 0 && (c.SysProcAttr == nil) {
		t.Error("no SysProcAttr: the console window would open")
	}
}

// A program started with exec.Command opens a console window on Windows,
// which flashes or stays open while it runs. New Go code starts programs
// with procutil.Command or CommandContext.
var bareCommand = regexp.MustCompile(`\bexec\.Command(Context)?\(`)

func TestNoBareExecCommand(t *testing.T) {
	var bad []string
	for _, dir := range []string{"../../internal", "../../cmd", "../.."} {
		root := dir
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				// the module root: only its own files (its folders are walked above or are not app code)
				if root == "../.." && p != root {
					return filepath.SkipDir
				}
				return nil
			}
			s := filepath.ToSlash(p)
			if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.Contains(s, "/procutil/") {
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
				// code only: comments and the text of prompts may name it
				if !strings.HasPrefix(line, "//") && bareCommand.MatchString(line) && !strings.Contains(line, "Go: exec.Command(name, args...)") {
					bad = append(bad, s+":"+strconv.Itoa(n))
				}
			}
			return sc.Err()
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(bad) > 0 {
		t.Errorf("start these with procutil.Command or CommandContext (no console window on Windows):\n%s", strings.Join(bad, "\n"))
	}
}
