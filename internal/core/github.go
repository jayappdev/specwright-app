package core

// Importing from GitHub: a repository, a folder in it or one file, named by
// its github.com link (https://github.com/owner/repo, …/tree/<branch>/<path>,
// …/blob/<branch>/<file>) or owner/repo. Fetched with git, so a private
// repository works with the person's own git sign-in (credential helper,
// SSH is not needed); only the named folder or file is checked out, at
// depth 1. Used by knowledge bases (a "github" source, fetched again when
// the knowledge base is indexed) and skills (ImportGitHubSkills).

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"regexp"
	"runtime"
	"strings"
	"time"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/textutil"
)

// GitHubRef is a parsed github.com link.
type GitHubRef struct {
	Owner string `json:"owner"`
	Repo  string `json:"repo"`
	Ref   string `json:"ref,omitempty"`  // branch or tag; "" = the default branch
	Path  string `json:"path,omitempty"` // a folder or file in the repository; "" = all of it
	File  bool   `json:"file,omitempty"` // Path is a file (a /blob/ link)
}

// String is the link back.
func (g GitHubRef) String() string {
	s := "https://github.com/" + g.Owner + "/" + g.Repo
	if g.Ref != "" || g.Path != "" {
		kind := "tree"
		if g.File {
			kind = "blob"
		}
		s += "/" + kind + "/" + textutil.FirstNonEmpty(g.Ref, "HEAD")
		if g.Path != "" {
			s += "/" + g.Path
		}
	}
	return s
}

// Label is a short name: owner/repo[/path].
func (g GitHubRef) Label() string {
	s := g.Owner + "/" + g.Repo
	if g.Path != "" {
		s += "/" + g.Path
	}
	return s
}

var ghPartRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// ParseGitHubURL reads a github.com link or owner/repo.
func ParseGitHubURL(s string) (GitHubRef, error) {
	s = strings.TrimSpace(s)
	bad := func() (GitHubRef, error) {
		return GitHubRef{}, fmt.Errorf("%q is not a GitHub link: use https://github.com/owner/repo, a folder in it (…/tree/main/docs) or a file (…/blob/main/README.md)", s)
	}
	if s == "" {
		return bad()
	}
	rest := s
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || !strings.EqualFold(strings.TrimPrefix(u.Host, "www."), "github.com") {
			return bad()
		}
		rest = u.Path
	} else if after, ok := strings.CutPrefix(strings.ToLower(s), "github.com/"); ok {
		rest = s[len(s)-len(after):]
	}
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 2 || !ghPartRE.MatchString(parts[0]) || !ghPartRE.MatchString(strings.TrimSuffix(parts[1], ".git")) {
		return bad()
	}
	g := GitHubRef{Owner: parts[0], Repo: strings.TrimSuffix(parts[1], ".git")}
	if len(parts) >= 4 && (parts[2] == "tree" || parts[2] == "blob") {
		if parts[3] != "HEAD" {
			g.Ref = parts[3]
		}
		g.File = parts[2] == "blob"
		g.Path = strings.Join(parts[4:], "/")
		if g.Path != "" && path.Clean(g.Path) != g.Path || strings.HasPrefix(g.Path, "..") {
			return bad()
		}
		if g.File && g.Path == "" {
			return bad()
		}
	} else if len(parts) > 2 {
		return bad()
	}
	return g, nil
}

// githubCloneURL is where git fetches a repository from (tests point it at
// a local one).
var githubCloneURL = func(g GitHubRef) string { return "https://github.com/" + g.Owner + "/" + g.Repo + ".git" }

// GitHubFetchTimeout bounds one fetch.
var GitHubFetchTimeout = 3 * time.Minute

// fetchGitHub checks out g (only its folder or file) into dest, which must
// not exist, and returns the commit. dest keeps no .git folder.
func (h *Hub) fetchGitHub(g GitHubRef, dest string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New("importing from GitHub needs git: install it (e.g. Xcode command line tools, or git-scm.com) and try again")
	}
	ctx, cancel := context.WithTimeout(context.Background(), GitHubFetchTimeout)
	defer cancel()
	env := h.cliEnv("GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never") // HOME: git's sign-in (credential helper)
	run := func(dir string, args ...string) (string, error) {
		if runtime.GOOS == "windows" {
			// the clone sits deep in the project's folder: without this, git
			// for Windows cannot write a file past 260 characters
			args = append([]string{"-c", "core.longpaths=true"}, args...)
		}
		c := procutil.CommandContext(ctx, "git", args...)
		c.Dir, c.Env = dir, env
		out, err := c.CombinedOutput()
		if ctx.Err() != nil {
			return "", fmt.Errorf("GitHub did not answer within %s", GitHubFetchTimeout)
		}
		if err != nil {
			return "", errors.New(gitError(g, strings.TrimSpace(string(out))))
		}
		return strings.TrimSpace(string(out)), nil
	}
	args := []string{"clone", "--depth", "1", "--no-checkout", "--filter=blob:none", "--quiet"}
	if g.Ref != "" {
		args = append(args, "--branch", g.Ref)
	}
	if _, err := run("", append(args, githubCloneURL(g), dest)...); err != nil {
		_ = os.RemoveAll(dest)
		return "", err
	}
	defer os.RemoveAll(dest + "/.git")
	if g.Path != "" {
		if _, err := run(dest, "sparse-checkout", "set", "--no-cone", "/"+g.Path); err != nil {
			_ = os.RemoveAll(dest)
			return "", err
		}
	}
	if _, err := run(dest, "checkout", "--quiet"); err != nil {
		_ = os.RemoveAll(dest)
		return "", err
	}
	commit, _ := run(dest, "rev-parse", "HEAD")
	if g.Path != "" {
		if _, err := os.Stat(dest + "/" + g.Path); err != nil {
			_ = os.RemoveAll(dest)
			return "", fmt.Errorf("%s has no %s %s", g.Owner+"/"+g.Repo, map[bool]string{true: "file", false: "folder"}[g.File], g.Path)
		}
	}
	return commit, nil
}

// gitError turns git's message into what to do.
func gitError(g GitHubRef, out string) string {
	l := strings.ToLower(out)
	repo := g.Owner + "/" + g.Repo
	switch {
	case strings.Contains(l, "remote branch") && strings.Contains(l, "not found"):
		return fmt.Sprintf("%s has no branch or tag %q", repo, g.Ref)
	case strings.Contains(l, "repository not found"), strings.Contains(l, "could not read username"), strings.Contains(l, "authentication failed"), strings.Contains(l, "terminal prompts disabled"):
		return fmt.Sprintf("%s was not found, or it is private and git is not signed in to GitHub: sign in once (e.g. gh auth login, or a git credential helper) and try again", repo)
	case strings.Contains(l, "could not resolve host"), strings.Contains(l, "unable to access"):
		return "GitHub could not be reached: check the network or the proxy (Settings › Network and packages). " + textutil.ClipLine(out, 200)
	}
	return "git: " + textutil.ClipLine(out, 300)
}
