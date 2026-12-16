package core

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

// executable reports whether a file keeps its executable bit. Windows has
// no Unix modes (a script runs there through its interpreter), so every
// file counts as executable there.
func executable(fi os.FileInfo) bool {
	return runtime.GOOS == "windows" || fi.Mode()&0o111 != 0
}

// posix is a test's POSIX shell command as the app's check commands run it:
// as is, except on Windows, where they run under cmd, so it goes through
// Git's sh. cmd ends a quoted part at any ", so the command has none.
func posix(c string) string {
	if runtime.GOOS != "windows" {
		return c
	}
	if strings.Contains(c, `"`) {
		panic("posix: no double quotes: " + c)
	}
	return `sh -c "` + c + `"`
}

// jsonOf is a tool command that prints its arguments as JSON: printf with
// format, or on Windows node printing the JavaScript value js. Windows has
// printf only from Git (MSYS), which splits an argument holding " other
// than Windows programs do, so the JSON came out cut.
func jsonOf(format, js string) string {
	if runtime.GOOS == "windows" {
		return "node -e 'process.stdout.write(JSON.stringify(" + js + "))'"
	}
	return "printf '" + format + "'"
}

// setHome makes dir the user's home folder for the test: HOME, and on
// Windows USERPROFILE, which os.UserHomeDir reads there.
func setHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", dir)
	}
}
