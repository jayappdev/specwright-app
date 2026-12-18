package core

// Hooks the built-in tools need from the app: a secret by name (for
// http_request and notify), and a desktop notification (notify).

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"unicode/utf16"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/safeenv"
)

// secretByName finds a secret's value as a project tool would (session,
// environment, keychain, or asking the user) and keeps it out of every
// result and record (the redactor).
func (h *Hub) secretByName(ctx context.Context, name string) (string, error) {
	vals, err := h.ResolveSecrets(ctx, extension.Extension{Name: "a built-in tool", Desc: "A built-in tool needs " + name,
		Secrets: []extension.Secret{{Name: name}}})
	if err != nil {
		return "", err
	}
	v := vals[name]
	h.Store.Redactor().Add(v)
	return v, nil
}

// desktopNotify shows the app's own message (the toast and the status
// bar's list) and, unless you are using the app, a notification on this
// computer. While the window has the focus the app's message is enough: a
// macOS notification would sit over the top of the window, its buttons
// included, until it fades (Settings › Notifications › "Also while Flow
// Studio is in front" sends it anyway, as for attention.go's).
func (h *Hub) desktopNotify(title, message, link string) error {
	h.Bus.Publish(bus.Event{Type: "notify", Summary: title, Data: map[string]any{"title": title, "message": message, "link": link}})
	if notifyCommand == nil || (h.windowFocused() && !h.NotifySettings().WhenFocusedToo) {
		return nil
	}
	go func() { _ = notifyCommand(title, message) }()
	return nil
}

// windowsToastScript shows a toast with the text in FS_TOAST_TITLE and
// FS_TOAST_TEXT; it holds no text of its own to escape.
const windowsToastScript = `$t = $env:FS_TOAST_TITLE; $m = $env:FS_TOAST_TEXT; ` +
	`[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null; ` +
	`$x = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02); ` +
	`$n = $x.GetElementsByTagName('text'); $n.Item(0).AppendChild($x.CreateTextNode($t)) > $null; $n.Item(1).AppendChild($x.CreateTextNode($m)) > $null; ` +
	`[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('Flow Studio').Show([Windows.UI.Notifications.ToastNotification]::new($x))`

// notifyCommand shows an OS notification (replaceable in tests). The text
// goes to the OS as arguments, never inside a script.
var notifyCommand = func(title, message string) error {
	msg := strings.TrimSpace(message)
	switch runtime.GOOS {
	case "darwin":
		return procutil.Command(procutil.System("osascript"), "-e", "on run argv", "-e", "display notification (item 2 of argv) with title (item 1 of argv)", "-e", "end run", title, msg).Run()
	case "linux":
		if _, err := exec.LookPath("notify-send"); err != nil {
			return err
		}
		return procutil.Command("notify-send", "--app-name=Flow Studio", "--", title, msg).Run()
	case "windows":
		// The text never goes into the script: PowerShell also ends a
		// quoted string at the curly quotes (U+2018 to U+201B), so text an
		// AI wrote could close the string and run commands. The fixed
		// script reads title and message from the environment instead.
		ps := windowsToastScript
		u := utf16.Encode([]rune(ps))
		raw := make([]byte, 0, 2*len(u))
		for _, c := range u {
			raw = append(raw, byte(c), byte(c>>8))
		}
		cmd := procutil.Command(procutil.System("powershell"), "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw))
		cmd.Env = append(safeenv.Clean(os.Environ()), "FS_TOAST_TITLE="+title, "FS_TOAST_TEXT="+msg)
		return cmd.Run()
	}
	return nil
}
