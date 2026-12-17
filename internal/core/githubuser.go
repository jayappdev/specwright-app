package core

// Who is signed in to GitHub on this computer, for the app's greetings
// ("What's on your mind, Ana?"). Read with the GitHub CLI (gh api user),
// which uses its own sign-in: the app never sees the token. github.com
// first, then any other host gh is signed in to (a company's GitHub
// Enterprise Server). Without a profile name, git's user.name
// (~/.gitconfig, or ~/.config/git/config) names them; only that setting is
// read, never credentials. Kept for the app's session; an empty answer is
// asked again after a while, and says why (the heading's tooltip).

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/textutil"
)

// GitHubUser is the GitHub account signed in to the GitHub CLI.
type GitHubUser struct {
	Login string `json:"login,omitempty"`
	Host  string `json:"host,omitempty"`  // github.com, or the company's GitHub
	Name  string `json:"name,omitempty"`  // the profile's name, else git's user.name
	First string `json:"first,omitempty"` // what a greeting calls them: the first name (firstName), else the login
	Why   string `json:"why,omitempty"`   // why there is no account, when there is none
}

// errNoGH: the GitHub CLI is not installed (or not on the PATH).
var errNoGH = errors.New("the GitHub CLI (gh) is not installed")

func ghRun(ctx context.Context, env []string, args ...string) ([]byte, error) {
	p, err := exec.LookPath("gh")
	if err != nil {
		return nil, errNoGH
	}
	c := procutil.CommandContext(ctx, p, args...)
	c.Env = append(env, "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	return c.CombinedOutput()
}

// ghUserCmd runs `gh api user` against a host (tests replace it).
var ghUserCmd = func(ctx context.Context, env []string, host string) ([]byte, error) {
	return ghRun(ctx, env, "api", "user", "--hostname", host)
}

// ghStatusCmd runs `gh auth status`, which names the hosts gh is signed in
// to (tests replace it).
var ghStatusCmd = func(ctx context.Context, env []string) ([]byte, error) {
	return ghRun(ctx, env, "auth", "status")
}

var ghLoggedInRE = regexp.MustCompile(`Logged in to (\S+)`)

// ghHosts: the hosts in `gh auth status`, github.com first
func ghHosts(out string) []string {
	hosts := []string{"github.com"}
	for _, m := range ghLoggedInRE.FindAllStringSubmatch(out, -1) {
		if h := strings.TrimSpace(m[1]); h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// gitUserName reads git's global user.name (tests replace it).
var gitUserName = func(ctx context.Context, env []string) string {
	c := procutil.CommandContext(ctx, "git", "config", "--global", "--get", "user.name")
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

// GitHubUser says who is signed in to GitHub (empty, with Why, when nobody
// is, or the GitHub CLI is not installed).
func (h *Hub) GitHubUser() GitHubUser {
	ghUser.Lock()
	defer ghUser.Unlock()
	if !ghUser.at.IsZero() && (ghUser.got.First != "" || time.Since(ghUser.at) < ghUserRetry) {
		return ghUser.got
	}
	ctx, cancel := context.WithTimeout(h.ctx, 12*time.Second) // a company proxy can be slow
	defer cancel()
	env := h.cliEnv() // HOME, the keychain and the proxy: without them gh finds no sign-in
	g := GitHubUser{}
	var u struct {
		Login string `json:"login"`
		Name  string `json:"name"`
	}
	hosts := []string{"github.com"}
	out, err := ghUserCmd(ctx, env, hosts[0])
	if err != nil && !errors.Is(err, errNoGH) && ctx.Err() == nil {
		// not github.com: a host the company runs, if gh is signed in to one
		if st, _ := ghStatusCmd(ctx, env); len(st) > 0 {
			hosts = ghHosts(string(st))
		}
		for _, host := range hosts[1:] {
			if o, e := ghUserCmd(ctx, env, host); e == nil {
				out, err, hosts = o, nil, []string{host}
				break
			}
		}
	}
	if err == nil && json.Unmarshal(out, &u) == nil && strings.TrimSpace(u.Login) != "" {
		g = GitHubUser{Login: strings.TrimSpace(u.Login), Host: hosts[0], Name: strings.TrimSpace(u.Name)}
	} else {
		g.Why = ghWhy(err, out, ctx.Err())
	}
	if g.Name == "" {
		g.Name = gitUserName(ctx, env)
	}
	g.First = textutil.FirstNonEmpty(firstName(g.Name), g.Login)
	if g.First != "" {
		g.Why = ""
	}
	ghUser.got, ghUser.at = g, time.Now()
	return g
}

// nameSuffixes come after a comma without being a first name ("Ana Smith, Jr.")
var nameSuffixes = map[string]bool{"jr": true, "sr": true, "ii": true, "iii": true, "iv": true, "phd": true, "md": true, "esq": true}

// firstName is what a greeting calls someone: "Ana Smith" → Ana, and the
// directory form "Smith, Ana" (or "Smith, Ana Maria") → Ana; a comma before
// a suffix ("Ana Smith, Jr.") is not that form.
func firstName(name string) string {
	name = strings.TrimSpace(name)
	if last, rest, ok := strings.Cut(name, ","); ok {
		f := strings.Fields(rest)
		suffix := len(f) > 0 && nameSuffixes[strings.ToLower(strings.Trim(f[0], "."))]
		if len(f) > 0 && !suffix {
			return f[0]
		}
		name = last
	}
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}

// ghWhy says why gh gave no account, in words
func ghWhy(err error, out []byte, ctxErr error) string {
	o := strings.ToLower(string(out))
	switch {
	case errors.Is(err, errNoGH):
		return "The GitHub CLI (gh) is not installed, and git has no user.name."
	case ctxErr != nil:
		return "GitHub did not answer in time (a proxy or VPN?)."
	case strings.Contains(o, "auth login") || strings.Contains(o, "not logged") || strings.Contains(o, "401"):
		return "The GitHub CLI is not signed in: run gh auth login."
	case err != nil:
		msg := strings.TrimSpace(string(out))
		if i := strings.IndexByte(msg, '\n'); i > 0 {
			msg = msg[:i]
		}
		return "The GitHub CLI could not reach GitHub: " + clipText(textutil.FirstNonEmpty(msg, err.Error()), 160)
	}
	return "The GitHub CLI gave no account."
}
