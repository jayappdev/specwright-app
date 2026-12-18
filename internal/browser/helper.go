package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"workflowstudio/internal/procutil"

	"workflowstudio/internal/secretscan"
)

// A page is read by a helper process: this program run again with
// SetHelper's arguments. Chrome's driver runs goroutines the app cannot
// recover from; if one fails, or Chrome itself does, only the helper stops,
// and the read is an error that says why. The app stays open.

// helperRequest is what the app sends the helper (on its stdin).
type helperRequest struct {
	URL     string   `json:"url"`
	Domains []string `json:"domains"`
	SignIn  []string `json:"signIn"`
	Chrome  string   `json:"chrome"`
	Profile string   `json:"profile"`
	WaitMS  int64    `json:"waitMs"`
	// how long the helper may take; it stops itself after it
	TimeoutMS int64 `json:"timeoutMs"`
	// Shot: take a screenshot (screenshot.go) instead of reading
	Shot *ShotOptions `json:"shot,omitempty"`
	// Render: make a PDF or PNG of HTML (render.go)
	Render *RenderOptions `json:"render,omitempty"`
	HTML   string         `json:"html,omitempty"`
}

// helperReply is its answer (on its stdout).
type helperReply struct {
	Page  Page   `json:"page"`
	Error string `json:"error,omitempty"`
	Kind  string `json:"kind,omitempty"` // signin, blocked or other
	Site  string `json:"site,omitempty"` // blocked: as BlockedError
	Host  string `json:"host,omitempty"`
	PNG   []byte `json:"png,omitempty"` // a screenshot, or a rendered PDF or PNG
}

// SetHelper makes reads run in a process of their own: exe with args (the
// app passes its own executable and "browser-read"). Without it, a read
// runs in this process (the tests).
func (b *Browser) SetHelper(exe string, args ...string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.helper = append([]string{exe}, args...)
}

// crashLog: what the helper wrote when it last stopped unexpectedly.
func (b *Browser) crashLog() string { return filepath.Join(b.dir, "reader-crash.log") }

func (b *Browser) readInHelper(ctx context.Context, u *url.URL, wait time.Duration) (Page, error) {
	set := b.Settings()
	req := helperRequest{URL: u.String(), Domains: set.Domains, SignIn: set.SignInHosts, Chrome: b.chrome(),
		Profile: b.profile(), WaitMS: wait.Milliseconds(), TimeoutMS: (90 * time.Second).Milliseconds()}
	if d, ok := ctx.Deadline(); ok {
		req.TimeoutMS = max(time.Until(d).Milliseconds(), 1000)
	}
	in, _ := json.Marshal(req)
	cmd := procutil.CommandContext(ctx, b.helper[0], b.helper[1:]...)
	cmd.Stdin = bytes.NewReader(in)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &limited{w: &stderr, n: 256 << 10}
	// stopped (the read was cancelled): asked to close Chrome first
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 8 * time.Second
	hideWindow(cmd)
	runErr := cmd.Run()

	var r helperReply
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		// no answer: the helper stopped unexpectedly. Its Chrome may still
		// hold the profile; the next read needs it.
		killStray(b.profile())
		if ctx.Err() != nil {
			return Page{}, fmt.Errorf("reading %s was stopped", u)
		}
		why := crashReason(stderr.String())
		if why == "" && runErr != nil {
			why = runErr.Error()
		}
		// without the address's query (it may hold an access token) and
		// with token shapes masked in the browser's own output
		bare := *u
		bare.RawQuery, bare.Fragment, bare.User = "", "", nil
		_ = os.WriteFile(b.crashLog(), []byte(time.Now().Format(time.RFC3339)+" "+bare.String()+"\n\n"+secretscan.Redact(stderr.String())), 0o600)
		return Page{}, fmt.Errorf("could not read %s: the browser stopped unexpectedly (%s). Flow Studio is fine; the details are in %s", u, why, b.crashLog())
	}
	switch r.Kind {
	case "":
		return r.Page, nil
	case "signin":
		return Page{}, fmt.Errorf("%w%s", ErrSignIn, strings.TrimPrefix(r.Error, ErrSignIn.Error()))
	case "blocked":
		return Page{}, &BlockedError{Site: r.Site, Host: r.Host}
	default:
		return Page{}, errors.New(r.Error)
	}
}

// shotInHelper takes a screenshot in the helper process.
func (b *Browser) shotInHelper(ctx context.Context, u *url.URL, chrome string, o ShotOptions) ([]byte, error) {
	r, err := b.askHelper(ctx, helperRequest{URL: u.String(), Chrome: chrome, Shot: &o, TimeoutMS: (90 * time.Second).Milliseconds()})
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("the screenshot of %s was stopped", u)
		}
		return nil, fmt.Errorf("could not picture %s: %v", u, err)
	}
	return r.PNG, nil
}

// askHelper runs one request in the helper process: an error says why it
// stopped unexpectedly, or what it answered went wrong.
func (b *Browser) askHelper(ctx context.Context, req helperRequest) (helperReply, error) {
	if d, ok := ctx.Deadline(); ok {
		req.TimeoutMS = max(time.Until(d).Milliseconds(), 1000)
	}
	in, _ := json.Marshal(req)
	cmd := procutil.CommandContext(ctx, b.helper[0], b.helper[1:]...)
	cmd.Stdin = bytes.NewReader(in)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &limited{w: &stderr, n: 256 << 10}
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 8 * time.Second
	hideWindow(cmd)
	runErr := cmd.Run()
	var r helperReply
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		if ctx.Err() != nil {
			return r, errors.New("it was stopped")
		}
		why := crashReason(stderr.String())
		if why == "" && runErr != nil {
			why = runErr.Error()
		}
		return r, fmt.Errorf("the browser stopped unexpectedly (%s)", why)
	}
	if r.Error != "" {
		return r, errors.New(r.Error)
	}
	return r, nil
}

// crashReason: the line that says why a Go program or Chrome stopped
func crashReason(stderr string) string {
	for _, l := range strings.Split(stderr, "\n") {
		l = strings.TrimSpace(l)
		for _, p := range []string{"panic:", "fatal error:", "SIGSEGV", "SIGBUS", "Check failed", "FATAL"} {
			if strings.Contains(l, p) {
				return cut(l, 300)
			}
		}
	}
	lines := strings.Fields(strings.ReplaceAll(strings.TrimSpace(stderr), "\n", " ⏎ "))
	if len(lines) == 0 {
		return ""
	}
	return cut(strings.Join(lines[max(0, len(lines)-30):], " "), 300)
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// limited keeps the first n bytes written, and drops the rest.
type limited struct {
	w io.Writer
	n int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		_, _ = l.w.Write(p[:k])
		l.n -= k
	}
	return len(p), nil
}

// HelperMain is the helper process: it reads one page as the request on
// stdin says and writes the reply on stdout. The exit code is 0 when a
// reply was written.
func HelperMain(stdin io.Reader, stdout io.Writer) int {
	var req helperRequest
	if err := json.NewDecoder(stdin).Decode(&req); err != nil {
		fmt.Fprintln(os.Stderr, "browser-read: bad request:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(req.TimeoutMS)*time.Millisecond)
	defer cancel()
	var r helperReply
	u, err := url.Parse(req.URL)
	switch {
	case req.Render != nil:
		r.PNG, err = renderChrome(ctx, req.HTML, req.Chrome, *req.Render)
	case err != nil:
	case req.Shot != nil:
		if _, err = checkLocal(req.URL); err == nil {
			r.PNG, err = shootChrome(ctx, u, req.Chrome, *req.Shot)
		}
	default:
		r.Page, err = readChrome(ctx, u, req.Domains, req.SignIn, req.Chrome, req.Profile, time.Duration(req.WaitMS)*time.Millisecond)
	}
	if err != nil {
		var blocked *BlockedError
		switch {
		case errors.Is(err, ErrSignIn):
			r.Kind = "signin"
		case errors.As(err, &blocked):
			r.Kind, r.Site, r.Host = "blocked", blocked.Site, blocked.Host
		default:
			r.Kind = "other"
		}
		r.Error = err.Error()
	}
	if err := json.NewEncoder(stdout).Encode(r); err != nil {
		return 1
	}
	return 0
}
