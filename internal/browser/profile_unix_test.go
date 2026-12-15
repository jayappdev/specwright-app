//go:build !windows

package browser

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// chromeTempDir is t.TempDir for a Chrome profile: a stopped Chrome's
// helper processes can still write to the profile for a moment, which
// makes the testing package's own removal fail ("directory not empty"),
// so this one retries for a few seconds.
func chromeTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "browser-test-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // registered first, so it runs after the Chrome processes are stopped
		var err error
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if err = os.RemoveAll(dir); err == nil {
				return
			}
		}
		t.Logf("could not remove %s: %v", dir, err)
	})
	return dir
}

// startHolder starts a headless Chrome on profile, as a read that never
// finished would leave it; orphaned: its parent (sh) exits at once.
func startHolder(t *testing.T, profile string, orphan bool) int {
	t.Helper()
	args := []string{"--headless=new", "--no-first-run", "--user-data-dir=" + profile, "about:blank"}
	if orphan {
		q := []string{}
		for _, a := range append([]string{FindChrome()}, args...) {
			q = append(q, "'"+a+"'")
		}
		if err := exec.Command("sh", "-c", strings.Join(q, " ")+" >/dev/null 2>&1 &").Run(); err != nil {
			t.Fatal(err)
		}
	} else {
		c := exec.Command(FindChrome(), args...)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
	}
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if target, err := os.Readlink(filepath.Join(profile, "SingletonLock")); err == nil {
			var pid int
			fmt.Sscanf(target[strings.LastIndex(target, "-")+1:], "%d", &pid)
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			return pid
		}
	}
	t.Fatal("Chrome did not take the profile")
	return 0
}

// A Chrome left on the profile by a crash is stopped, and the read works
// (it failed with "Failed to create a ProcessSingleton for your profile").
func TestReadStopsOrphanedChrome(t *testing.T) {
	if testing.Short() || FindChrome() == "" {
		t.Skip("needs Chrome")
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><title>Space</title><body>Team space</body></html>`)
	}))
	defer site.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(site.URL, "http://"))
	b := New(chromeTempDir(t))
	if _, err := b.SetDomains([]string{"localhost"}); err != nil {
		t.Fatal(err)
	}
	pid := startHolder(t, b.profile(), true)
	p, err := b.Read(context.Background(), "http://localhost:"+port+"/", 0)
	if err != nil || p.Title != "Space" {
		t.Fatalf("%+v %v", p, err)
	}
	if err := syscall.Kill(pid, 0); err == nil {
		t.Fatal("the orphaned Chrome still runs")
	}
}

// A Chrome whose parent still runs (another Flow Studio window) is left
// alone: the read says the browser is in use.
func TestReadLeavesChromeInUse(t *testing.T) {
	if testing.Short() || FindChrome() == "" {
		t.Skip("needs Chrome")
	}
	b := New(chromeTempDir(t))
	if _, err := b.SetDomains([]string{"localhost"}); err != nil {
		t.Fatal(err)
	}
	pid := startHolder(t, b.profile(), false)
	_, err := b.Read(context.Background(), "http://localhost:1/", 0)
	if err == nil || !strings.Contains(err.Error(), "in use by another Flow Studio window") {
		t.Fatalf("%v", err)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatal("a Chrome in use was stopped")
	}
}
