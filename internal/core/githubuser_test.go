package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestGitHubUser(t *testing.T) {
	h, _ := newHub(t)
	calls := 0
	reply := func(out string, err error) {
		ghUserCmd = func(context.Context, []string) ([]byte, error) { calls++; return []byte(out), err }
	}
	old := ghUserCmd
	t.Cleanup(func() { ghUserCmd = old; ghUser.at = time.Time{}; ghUser.got = GitHubUser{} })
	reset := func() { ghUser.at = time.Time{}; ghUser.got = GitHubUser{} }

	reply(`{"login":"asmith","name":"Ana  Smith"}`, nil)
	if g := h.GitHubUser(); g.Login != "asmith" || g.Name != "Ana  Smith" || g.First != "Ana" {
		t.Fatalf("%+v", g)
	}
	h.GitHubUser() // kept for the session
	if calls != 1 {
		t.Fatalf("gh asked %d times", calls)
	}
	reset()
	reply(`{"login":"asmith","name":null}`, nil) // no profile name: the login
	if g := h.GitHubUser(); g.First != "asmith" {
		t.Fatalf("%+v", g)
	}
	reset()
	reply("", errors.New("gh: not logged in")) // signed out: nobody, asked again later
	if g := h.GitHubUser(); g != (GitHubUser{}) {
		t.Fatalf("%+v", g)
	}
	n := calls
	h.GitHubUser()
	if calls != n {
		t.Fatal("an empty answer is kept for a while")
	}
	ghUser.at = time.Now().Add(-ghUserRetry - time.Second)
	reply(`{"login":"asmith","name":"Ana"}`, nil)
	if g := h.GitHubUser(); g.First != "Ana" {
		t.Fatalf("asked again after a while: %+v", g)
	}
}
