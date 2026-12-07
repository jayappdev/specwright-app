package core

// Who is signed in to GitHub on this computer, for the app's greetings
// ("What's on your mind, Ana?"). Read with the GitHub CLI (gh api user),
// which uses its own sign-in: the app never sees the token. Kept for the
// app's session; an empty answer (gh missing or signed out) is asked again
// after a while.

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
	Name  string `json:"name,omitempty"`  // the profile's name; "" when it has none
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
	if !ghUser.at.IsZero() && (ghUser.got.Login != "" || time.Since(ghUser.at) < ghUserRetry) {
		return ghUser.got
	}
	ctx, cancel := context.WithTimeout(h.ctx, 6*time.Second)
	defer cancel()
	ghUser.got, ghUser.at = GitHubUser{}, time.Now()
	out, err := ghUserCmd(ctx, h.childEnv())
	if err != nil {
		return ghUser.got
	}
	var u struct {
		Login string `json:"login"`
		Name  string `json:"name"`
	}
	if json.Unmarshal(out, &u) != nil || strings.TrimSpace(u.Login) == "" {
		return ghUser.got
	}
	g := GitHubUser{Login: strings.TrimSpace(u.Login), Name: strings.TrimSpace(u.Name)}
	g.First = g.Login
	if f := strings.Fields(g.Name); len(f) > 0 {
		g.First = f[0]
	}
	ghUser.got = g
	return g
}
