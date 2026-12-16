package core

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestGitHubUser(t *testing.T) {
	h, _ := newHub(t)
	calls := 0
	byHost := map[string]string{}
	status := ""
	gitName := ""
	oldUser, oldStatus, oldGit := ghUserCmd, ghStatusCmd, gitUserName
	ghUserCmd = func(_ context.Context, env []string, host string) ([]byte, error) {
		calls++
		home := false
		for _, kv := range env {
			// gh on Windows reads the user's folder, not HOME
			home = home || strings.HasPrefix(kv, "HOME=") || (runtime.GOOS == "windows" && strings.HasPrefix(strings.ToUpper(kv), "USERPROFILE="))
		}
		if !home {
			return nil, errors.New("no HOME: gh finds no sign-in")
		}
		if out, ok := byHost[host]; ok {
			return []byte(out), nil
		}
		return []byte("HTTP 401: Bad credentials"), errors.New("exit status 1")
	}
	ghStatusCmd = func(context.Context, []string) ([]byte, error) { return []byte(status), nil }
	gitUserName = func(context.Context, []string) string { return gitName }
	reset := func() { ghUser.at = time.Time{}; ghUser.got = GitHubUser{} }
	t.Cleanup(func() { ghUserCmd, ghStatusCmd, gitUserName = oldUser, oldStatus, oldGit; reset() })

	byHost["github.com"] = `{"login":"asmith","name":"Ana  Smith"}`
	if g := h.GitHubUser(); g.Login != "asmith" || g.Host != "github.com" || g.First != "Ana" || g.Why != "" {
		t.Fatalf("%+v", g)
	}
	h.GitHubUser() // kept for the session
	if calls != 1 {
		t.Fatalf("gh asked %d times", calls)
	}
	reset()
	byHost["github.com"] = `{"login":"asmith","name":null}` // no profile name: the login
	if g := h.GitHubUser(); g.First != "asmith" {
		t.Fatalf("%+v", g)
	}
	reset()
	gitName = "Ana Smith" // no profile name: git's user.name, before the login
	if g := h.GitHubUser(); g.First != "Ana" || g.Login != "asmith" {
		t.Fatalf("%+v", g)
	}

	// signed in to the company's GitHub only (GitHub Enterprise Server)
	reset()
	gitName = ""
	delete(byHost, "github.com")
	status = "github.acme.corp\n  ✓ Logged in to github.acme.corp account asmith (keyring)\n"
	byHost["github.acme.corp"] = `{"login":"asmith","name":"Ana Smith"}`
	if g := h.GitHubUser(); g.Host != "github.acme.corp" || g.First != "Ana" {
		t.Fatalf("%+v", g)
	}

	// signed out: nobody, says why, asked again later
	reset()
	delete(byHost, "github.acme.corp")
	status = ""
	g := h.GitHubUser()
	if g.First != "" || !strings.Contains(g.Why, "gh auth login") {
		t.Fatalf("%+v", g)
	}
	n := calls
	h.GitHubUser()
	if calls != n {
		t.Fatal("an empty answer is kept for a while")
	}
	ghUser.at = time.Now().Add(-ghUserRetry - time.Second)
	byHost["github.com"] = `{"login":"asmith","name":"Ana"}`
	if g := h.GitHubUser(); g.First != "Ana" {
		t.Fatalf("asked again after a while: %+v", g)
	}
	if hs := ghHosts("✓ Logged in to github.com account a\n✓ Logged in to ghe.acme.io account b"); strings.Join(hs, ",") != "github.com,ghe.acme.io" {
		t.Fatal(hs)
	}
}

// a command the app runs itself gets the whole environment (HOME, PATH),
// not only the app's own additions
func TestCLIEnv(t *testing.T) {
	h, _ := newHub(t)
	t.Setenv("HOME", "/Users/ana")
	env := strings.Join(h.cliEnv("X_EXTRA=1"), "\n")
	if !strings.Contains(env, "HOME=/Users/ana") || !strings.Contains(env, "X_EXTRA=1") || !strings.Contains(env, "PATH=") {
		t.Fatal(env)
	}
}

func TestFirstName(t *testing.T) {
	for in, want := range map[string]string{
		"Ana Smith": "Ana", "Smith, Ana": "Ana", "Smith,Ana Maria": "Ana", "  Smith ,  Ana ": "Ana",
		"Ana Smith, Jr.": "Ana", "Ana Smith, PhD": "Ana", "Smith,": "Smith", "Ana": "Ana", "": "",
	} {
		if got := firstName(in); got != want {
			t.Errorf("firstName(%q) = %q, want %q", in, got, want)
		}
	}
}
