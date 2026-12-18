package core

import (
	"strings"
	"testing"
)

// The Windows toast script must hold no text of the notification: text an
// AI wrote could otherwise close a quoted string and run PowerShell.
func TestWindowsToastScriptHoldsNoText(t *testing.T) {
	if strings.Contains(windowsToastScript, "'x") || !strings.Contains(windowsToastScript, "$env:FS_TOAST_TEXT") {
		t.Fatal("the toast script should read its text from the environment")
	}
}
