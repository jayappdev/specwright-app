package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// On Windows, a CLI installed with npm (copilot, claude, codex) is a .cmd
// batch file. Go starts a batch file through cmd.exe, and cmd.exe stops
// reading its command line at the first line break, so a multi-line prompt
// passed as an argument was cut after its first line and every flag after
// it was lost (--output-format json among them): the CLI then answered in
// plain text the JSON reader did not understand, and every chat ended with
// "No text answer". Characters such as & | < > ^ % in a prompt are also
// special to cmd.exe. Running the script the shim points at with node
// directly passes the arguments unchanged.

// npmShimRE finds the script an npm .cmd shim runs:
//
//	"%_prog%"  "%dp0%\node_modules\@github\copilot\npm-loader.js" %*
var npmShimRE = regexp.MustCompile(`(?i)"%~?dp0%?\\?([^"%]+\.[cm]?js)"`)

// shimTarget returns the program and leading arguments to run bin with:
// node and the shim's script for an npm .cmd/.bat shim, else bin itself.
func shimTarget(bin string) (string, []string) {
	ext := strings.ToLower(filepath.Ext(bin))
	if ext != ".cmd" && ext != ".bat" {
		return bin, nil
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		return bin, nil
	}
	dir := filepath.Dir(bin)
	script, ok := npmShimScript(dir, string(b))
	if !ok {
		return bin, nil
	}
	if _, err := os.Stat(script); err != nil {
		return bin, nil
	}
	// the shim prefers a node.exe next to it, as npm's own shim does
	node := filepath.Join(dir, "node.exe")
	if _, err := os.Stat(node); err != nil {
		if node, err = exec.LookPath("node"); err != nil {
			return bin, nil
		}
	}
	return node, []string{script}
}

// npmShimScript reads the script path out of an npm .cmd shim in dir.
func npmShimScript(dir, shim string) (string, bool) {
	m := npmShimRE.FindStringSubmatch(shim)
	if m == nil {
		return "", false
	}
	rel := strings.TrimLeft(strings.ReplaceAll(m[1], `\`, string(filepath.Separator)), `\/`)
	return filepath.Join(dir, rel), true
}
