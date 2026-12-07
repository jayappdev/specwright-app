package core

// Who is signed in to GitHub on this computer, for the app's greetings
// ("What's on your mind, Ana?"). Read with the GitHub CLI (gh api user),
// which uses its own sign-in: the app never sees the token. Without a
// profile name, git's user.name (~/.gitconfig, or ~/.config/git/config)
// names them; only that setting is read, never credentials. Kept for the
// app's session; an empty answer (gh missing or signed out, no user.name)
// is asked again after a while.

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// GitHubUser is the GitHub account signed in to the GitHub CLI.
type GitHubUser struct {
	Login string `json:"login,omitempty"`
	Name  string `json:"name,omitempty"`  // the profile's name, else git's user.name
	First string `json:"first,omitempty"` // what a greeting calls them: the name's first word, else the login
}

// ghUserCmd runs `gh api user` (tests replace it).
var ghUserCmd = func(ctx context.Context, env []string) ([]byte, error) {
	p, err := exec.LookPath("gh")
	if err != nil {
		return nil, err
	}
	c := exec.CommandContext(ctx, p, "api", "user", "--hostname", "github.com")
	c.Env = append(env, "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	return c.Output()
}

// gitUserName reads git's global user.name (tests replace it).
var gitUserName = func(ctx context.Context, env []string) string {
	c := exec.CommandContext(ctx, "git", "config", "--global", "--get", "user.name")
	c.Env = env
	out, err := c.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

var ghUser struct {
	sync.Mutex
	got GitHubUser
	at  time.Time
}

// ghUserRetry: how long an empty answer is kept before gh is asked again.
const ghUserRetry = 10 * time.Minute

// GitHubUser says who is signed in to GitHub (empty when nobody is, or the
// GitHub CLI is not installed).
func (h *Hub) GitHubUser() GitHubUser {
	ghUser.Lock()
	defer ghUser.Unlock()
	if !ghUser.at.IsZero() && (ghUser.got.First != "" || time.Since(ghUser.at) < ghUserRetry) {
		return ghUser.got
	}
	ctx, cancel := context.WithTimeout(h.ctx, 6*time.Second)
	defer cancel()
	ghUser.got, ghUser.at = GitHubUser{}, time.Now()
	env := h.childEnv()
	var u struct {
		Login string `json:"login"`
		Name  string `json:"name"`
	}
	if out, err := ghUserCmd(ctx, env); err == nil {
		_ = json.Unmarshal(out, &u)
	}
	g := GitHubUser{Login: strings.TrimSpace(u.Login), Name: strings.TrimSpace(u.Name)}
	if g.Name == "" {
		g.Name = gitUserName(ctx, env)
	}
	g.First = g.Login
	if f := strings.Fields(g.Name); len(f) > 0 {
		g.First = f[0]
	}
	ghUser.got = g
	return g
}
