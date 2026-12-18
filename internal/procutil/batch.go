package procutil

import (
	"fmt"
	"path/filepath"
	"strings"
)

// isBatch: path is a Windows batch file (.cmd or .bat). npm, npx, mvn and
// gradle are batch files on Windows.
func isBatch(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cmd", ".bat":
		return true
	}
	return false
}

// batchCmdLine is the command line for a batch file with these arguments.
//
// Windows runs a batch file through cmd.exe, which reads the command line
// with its own rules: Go's quoting (made for programs that parse it with
// CommandLineToArgvW) lets an argument such as `x" & calc & "` end the
// quoting early and run a second command. So every argument is put in
// double quotes, where cmd.exe reads & | < > ^ ( ) as plain text, and an
// argument that would still escape (a quote, a %VAR% that cmd.exe expands
// even inside quotes, a line break) is refused.
func batchCmdLine(path string, args []string) (string, error) {
	parts := []string{quoteBatch(path)}
	for _, a := range args {
		if strings.ContainsAny(a, "\"%\r\n\x00") {
			return "", fmt.Errorf("%s cannot be given %q: Windows would read part of it as another command (a quote, %% or a line break)", filepath.Base(path), a)
		}
		parts = append(parts, quoteBatch(a))
	}
	return strings.Join(parts, " "), nil
}

// quoteBatch puts s in double quotes. Backslashes before the closing
// quote are doubled, so the program's own parsing does not read the quote
// as part of the argument.
func quoteBatch(s string) string {
	n := len(s) - len(strings.TrimRight(s, `\`))
	return `"` + s + strings.Repeat(`\`, n) + `"`
}
