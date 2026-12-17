package builtin

// git_commit: the changing half of git, so a run can end in a commit or a
// pull request instead of manual work. commit and branch change the local
// repository (the person approves them like any edit); push and
// pull_request send the work out, so they go through the outward approval
// (SendsOut): asked each time for an agent, approved per step in a flow.
// There is no force push, no history rewriting and no deleting branches.
// A commit whose added lines hold something that looks like a secret is
// refused.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"workflowstudio/internal/procutil"
	"workflowstudio/internal/safeenv"
	"workflowstudio/internal/secretscan"
)

func gitCommitTool(ctx context.Context, b *Box, a args) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New("git is not installed")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(a.num("timeout_seconds", 120, 10, 900))*time.Second)
	defer cancel()
	if out, err := b.git(ctx, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
		return "", errors.New("the workspace is not a git repository")
	}
	switch action := strings.ToLower(strings.TrimSpace(a.str("action"))); action {
	case "commit":
		return b.gitCommit(ctx, a)
	case "branch":
		return b.gitBranch(ctx, a)
	case "push":
		branch, remote, err := b.pushTarget(ctx, a.str("branch"), a.str("remote"))
		if err != nil {
			return "", err
		}
		return b.gitPush(ctx, remote, branch)
	case "pull_request":
		return b.gitPullRequest(ctx, a)
	default:
		return "", fmt.Errorf("action must be commit, branch, push or pull_request, not %q", action)
	}
}

// gitCommitSendsOut is SendsOut for git_commit: push and pull_request.
func gitCommitSendsOut(a args) (bool, string) {
	remote := firstStr(strings.TrimSpace(a.str("remote")), "origin")
	branch := firstStr(strings.TrimSpace(a.str("branch")), "the current branch")
	switch strings.ToLower(strings.TrimSpace(a.str("action"))) {
	case "push":
		return true, fmt.Sprintf("push %s to %s", branch, remote)
	case "pull_request":
		into := firstStr(strings.TrimSpace(a.str("base")), "the default branch")
		return true, fmt.Sprintf("push %s to %s and open a pull request into %s: %q", branch, remote, into, clipStr(a.str("title"), 120))
	}
	return false, ""
}

func (b *Box) gitCommit(ctx context.Context, a args) (string, error) {
	msg := strings.TrimSpace(a.str("message"))
	if msg == "" {
		return "", errors.New("message is required: what changed and why")
	}
	files := a.strs("files")
	switch {
	case len(files) > 0:
		rels := []string{}
		for _, f := range files {
			_, rel, err := b.resolve(f)
			if err != nil {
				return "", err
			}
			rels = append(rels, rel)
		}
		// -A stages deletions of the files named too.
		if _, err := b.git(ctx, append([]string{"add", "-A", "--"}, rels...)...); err != nil {
			return "", err
		}
	case a.flag("all"):
		if _, err := b.git(ctx, "add", "-A"); err != nil {
			return "", err
		}
	}
	staged, err := b.git(ctx, "diff", "--cached", "--name-only", "-z")
	if err != nil {
		return "", err
	}
	if strings.Trim(staged, "\x00") == "" {
		return "", errors.New("nothing to commit: give files, or all: true to commit every change")
	}
	// The secret check reads what is about to be committed, as git has it.
	diff, err := b.git(ctx, "diff", "--cached", "-U0", "--no-color", "--no-ext-diff")
	if err != nil {
		return "", err
	}
	var found []string
	for _, h := range addedLines(diff) {
		for i, l := range h.lines {
			for _, f := range secretscan.Line(l, h.first+i) {
				found = append(found, fmt.Sprintf("%s:%d %s (%s)", h.path, f.Line, f.Name, f.Masked))
			}
		}
	}
	if len(found) > 0 {
		if len(found) > 10 {
			found = append(found[:10], fmt.Sprintf("and %d more", len(found)-10))
		}
		return "", fmt.Errorf("not committed: the changes hold what looks like a secret: %s. Move it to a secret or an environment variable; for a test value that only looks like one, add a \"secret-scan: ignore\" comment on its line. The files stay staged", strings.Join(found, "; "))
	}
	if _, err := b.git(ctx, "commit", "-q", "-m", msg); err != nil {
		return "", err
	}
	out, err := b.git(ctx, "log", "-1", "--format=%h %s", "--shortstat")
	if err != nil {
		return "", err
	}
	branch, _ := b.git(ctx, "branch", "--show-current")
	var parts []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			parts = append(parts, l)
		}
	}
	return fmt.Sprintf("Committed on %s: %s", firstStr(strings.TrimSpace(branch), "(detached)"), strings.Join(parts, " · ")), nil
}

func (b *Box) checkBranchName(ctx context.Context, name string) error {
	if name == "" || strings.HasPrefix(name, "-") {
		return fmt.Errorf("%q is not a branch name", name)
	}
	if _, err := b.git(ctx, "check-ref-format", "--branch", name); err != nil {
		return fmt.Errorf("%q is not a branch name", name)
	}
	return nil
}

func (b *Box) gitBranch(ctx context.Context, a args) (string, error) {
	name := strings.TrimSpace(a.str("branch"))
	if err := b.checkBranchName(ctx, name); err != nil {
		return "", err
	}
	from := strings.TrimSpace(a.str("from"))
	if err := checkRef("from", from); err != nil {
		return "", err
	}
	if _, err := b.git(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+name); err == nil {
		if from != "" {
			return "", fmt.Errorf("the branch %s exists already; leave from out to switch to it", name)
		}
		if _, err := b.git(ctx, "switch", name); err != nil {
			return "", err
		}
		return "Switched to the branch " + name + ".", nil
	}
	argv := []string{"switch", "-c", name}
	if from != "" {
		argv = append(argv, from)
	}
	if _, err := b.git(ctx, argv...); err != nil {
		return "", err
	}
	if from != "" {
		name += " from " + from
	}
	return "Created the branch " + name + " and switched to it; uncommitted changes came along.", nil
}

var remoteRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

func (b *Box) pushTarget(ctx context.Context, branch, remote string) (string, string, error) {
	branch, remote = strings.TrimSpace(branch), firstStr(strings.TrimSpace(remote), "origin")
	if !remoteRE.MatchString(remote) || strings.HasPrefix(remote, "-") {
		return "", "", fmt.Errorf("%q is not a remote name", remote)
	}
	if _, err := b.git(ctx, "remote", "get-url", remote); err != nil {
		return "", "", fmt.Errorf("there is no remote called %s", remote)
	}
	if branch == "" {
		out, err := b.git(ctx, "branch", "--show-current")
		if err != nil || strings.TrimSpace(out) == "" {
			return "", "", errors.New("not on a branch: give branch")
		}
		branch = strings.TrimSpace(out)
	}
	if err := b.checkBranchName(ctx, branch); err != nil {
		return "", "", err
	}
	if _, err := b.git(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
		return "", "", fmt.Errorf("there is no local branch %s", branch)
	}
	return branch, remote, nil
}

// gitNet runs git for a command that reaches a remote: with the box's
// environment (the proxy set in Packages & proxy), and never asking for a
// password on a terminal no one sees.
func (b *Box) gitNet(ctx context.Context, gitArgs ...string) (string, error) {
	c := procutil.CommandContext(ctx, "git", append([]string{"-c", "core.quotepath=false", "--no-pager"}, gitArgs...)...)
	c.Dir = b.Root()
	c.Env = append(append(safeenv.Clean(os.Environ()), b.boxEnv()...), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	err := c.Run()
	return out.String(), err
}

func (b *Box) gitPush(ctx context.Context, remote, branch string) (string, error) {
	// No force: a push the remote refuses because it has other commits
	// is reported, and the person decides.
	out, err := b.gitNet(ctx, "push", "--porcelain", "-u", remote, "refs/heads/"+branch+":refs/heads/"+branch)
	if err != nil {
		why := lastLines(out, 3)
		switch {
		case strings.Contains(out, "[rejected]") || strings.Contains(out, "non-fast-forward") || strings.Contains(out, "fetch first"):
			why = "the remote has commits this branch does not; pull or merge them first (nothing was overwritten)"
		case strings.Contains(out, "Authentication failed") || strings.Contains(out, "could not read Username") || strings.Contains(out, "Permission denied"):
			why = "git could not sign in to " + remote + "; set up git's credentials for it on this computer (" + lastLines(out, 1) + ")"
		}
		return "", fmt.Errorf("push %s to %s failed: %s", branch, remote, why)
	}
	return fmt.Sprintf("Pushed %s to %s.", branch, remote), nil
}

func (b *Box) gitPullRequest(ctx context.Context, a args) (string, error) {
	title := strings.TrimSpace(a.str("title"))
	if title == "" {
		return "", errors.New("title is required")
	}
	head, remote, err := b.pushTarget(ctx, a.str("branch"), a.str("remote"))
	if err != nil {
		return "", err
	}
	base := strings.TrimSpace(a.str("base"))
	if base == "" {
		if out, err := b.git(ctx, "symbolic-ref", "--short", "refs/remotes/"+remote+"/HEAD"); err == nil {
			base = strings.TrimPrefix(strings.TrimSpace(out), remote+"/")
		}
		base = firstStr(base, "main")
	}
	if err := b.checkBranchName(ctx, base); err != nil {
		return "", err
	}
	if base == head {
		return "", fmt.Errorf("the pull request would merge %s into itself: switch to a work branch (action branch) first", head)
	}
	pushed, err := b.gitPush(ctx, remote, head)
	if err != nil {
		return "", err
	}
	remoteURL, _ := b.git(ctx, "remote", "get-url", remote)
	compare := compareURL(strings.TrimSpace(remoteURL), base, head)

	gh, ghErr := exec.LookPath("gh")
	if ghErr != nil {
		if compare != "" {
			return pushed + " gh (GitHub's command line tool) is not installed, so open the pull request here: " + compare, nil
		}
		return pushed + " Open the pull request on the remote's site: gh is not installed, and only GitHub is supported here.", nil
	}
	argv := []string{"pr", "create", "--title", title, "--body", firstStr(a.str("body"), " "), "--base", base, "--head", head}
	if a.flag("draft") {
		argv = append(argv, "--draft")
	}
	c := procutil.CommandContext(ctx, gh, argv...)
	c.Dir = b.Root()
	c.Env = append(append(safeenv.Clean(os.Environ()), b.boxEnv()...), "GH_PROMPT_DISABLED=1", "NO_COLOR=1")
	if sec := strings.TrimSpace(a.str("token_secret")); sec != "" {
		// Asked for by name: this call only.
		tok, err := b.secretValue(ctx, sec)
		if err != nil {
			return "", err
		}
		c.Env = append(c.Env, "GH_TOKEN="+tok)
	}
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	if err := c.Run(); err != nil {
		text := out.String()
		why := lastLines(text, 2)
		if strings.Contains(text, "already exists") {
			return pushed + " A pull request for " + head + " is open already: " + firstStr(prURLRE.FindString(text), compare), nil
		}
		if strings.Contains(text, "gh auth login") || strings.Contains(text, "authentication") {
			why = "gh is not signed in: run gh auth login on this computer, or give token_secret"
		}
		hint := ""
		if compare != "" {
			hint = " You can open it here instead: " + compare
		}
		return "", fmt.Errorf("%s But the pull request could not be opened: %s.%s", pushed, why, hint)
	}
	return pushed + " Opened the pull request: " + firstStr(prURLRE.FindString(out.String()), strings.TrimSpace(out.String())), nil
}

var prURLRE = regexp.MustCompile(`https?://\S+/pull/\d+`)

// compareURL is GitHub's page for opening a pull request from head into
// base, or "" for a remote that is not on github.com.
func compareURL(remote, base, head string) string {
	path := ""
	switch {
	case strings.HasPrefix(remote, "git@github.com:"):
		path = strings.TrimPrefix(remote, "git@github.com:")
	default:
		u, err := url.Parse(remote)
		if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
			return ""
		}
		path = strings.TrimPrefix(u.Path, "/")
	}
	path = strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git")
	if strings.Count(path, "/") != 1 {
		return ""
	}
	return "https://github.com/" + path + "/compare/" + url.PathEscape(base) + "..." + url.PathEscape(head) + "?expand=1"
}
