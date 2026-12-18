// Package safeenv keeps secrets out of the commands the app starts
// (docs/security/2026-11-26-security-review.md, item 5).
//
// A command step, run_command, a project tool, a build or a dependency
// install runs code the app did not write (and an AI may have steered).
// It used to inherit every variable the app was started with: cloud keys,
// API keys, tokens. Clean drops the variables whose names say they hold a
// secret; everything else (PATH, HOME, proxies, JAVA_HOME, registries, CA
// files, SSH_AUTH_SOCK, …) passes, so builds and tools keep working.
//
// A secret a command needs goes in explicitly: a tool's declared secrets,
// the project's secrets, or a name an admin lists in the machine policy
// ("keepEnvVars": ["NPM_TOKEN"]).
//
// The AI CLIs themselves (claude, copilot) are not cleaned: they need the
// login they were started with.
package safeenv

import (
	"net/url"
	"runtime"
	"strings"
	"sync"
)

// secretWords: a variable whose name contains one of these holds a secret.
var secretWords = []string{
	"TOKEN", "SECRET", "PASSWORD", "PASSWD", "PASSPHRASE", "CREDENTIAL",
	"API_KEY", "APIKEY", "ACCESS_KEY", "PRIVATE_KEY", "SESSION_KEY", "CLIENT_KEY",
	"CONNECTION_STRING", "SAS_KEY", "WEBHOOK",
}

// secretSuffixes: a name ending in one of these holds a secret
// (AZURE_OPENAI_KEY, AZURE_DEVOPS_EXT_PAT, MYSQL_PWD, SENTRY_DSN,
// NPM_CONFIG__AUTH). Only as an ending: PWD and OLDPWD are folders.
var secretSuffixes = []string{"_KEY", "_PAT", "_PWD", "_DSN", "_AUTH", "_COOKIE"}

// secretPrefixes: OP_SESSION_<account> is a 1Password CLI session.
var secretPrefixes = []string{"OP_SESSION_"}

// secretNames: whole names that hold a secret without saying so.
var secretNames = map[string]bool{
	"ANTHROPIC_AUTH": true, "GOOGLE_APPLICATION_CREDENTIALS": true,
	"AZURE_STORAGE_KEY": true, "DATABASE_URL": true,
}

var (
	mu   sync.RWMutex
	keep func() []string
)

// SetKeep sets where the names that pass anyway come from (the machine
// policy's keepEnvVars).
func SetKeep(f func() []string) { mu.Lock(); keep = f; mu.Unlock() }

// Secret reports whether a variable's name says it holds a secret.
func Secret(name string) bool {
	n := strings.ToUpper(name)
	if secretNames[n] {
		return true
	}
	for _, w := range secretWords {
		if strings.Contains(n, w) {
			return true
		}
	}
	for _, w := range secretSuffixes {
		if strings.HasSuffix(n, w) {
			return true
		}
	}
	for _, w := range secretPrefixes {
		if strings.HasPrefix(n, w) {
			return true
		}
	}
	return false
}

// proxyNames keep a password in their URL on purpose: builds behind an
// authenticating proxy need it.
var proxyNames = map[string]bool{"HTTP_PROXY": true, "HTTPS_PROXY": true, "ALL_PROXY": true, "NO_PROXY": true}

// secretValue: a value that is a URL with a password in it
// (REDIS_URL=redis://:pw@host, MONGODB_URI=mongodb://u:pw@host), whatever
// the variable is called.
func secretValue(name, v string) bool {
	if proxyNames[strings.ToUpper(name)] || !strings.Contains(v, "@") || !strings.Contains(v, "://") {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil || u.User == nil {
		return false
	}
	_, has := u.User.Password()
	return has
}

// Clean returns env without the secret variables (see Secret), except
// those the policy keeps.
func Clean(env []string) []string {
	mu.RLock()
	f := keep
	mu.RUnlock()
	kept := map[string]bool{}
	if f != nil {
		for _, n := range f() {
			kept[strings.ToUpper(strings.TrimSpace(n))] = true
		}
	}
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if (Secret(k) || secretValue(k, v)) && !kept[strings.ToUpper(k)] {
			continue
		}
		out = append(out, kv)
	}
	if runtime.GOOS == "windows" {
		// cmd.exe looks for a program in the current folder before PATH:
		// a git.bat or npm.cmd at a cloned project's root would run in
		// place of the real one. This turns that off.
		out = append(out, "NoDefaultCurrentDirectoryInExePath=1")
	}
	return out
}
