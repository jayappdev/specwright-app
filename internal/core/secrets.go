package core

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
)

// Secret sources (extension.Secret.Source):
//
//	auto (or "")  this session's value → environment variable → system keychain → ask the user
//	env           environment variable only (good for CI and headless runs)
//	keychain      the system keychain only (macOS Keychain, Linux Secret Service)
//	ask           ask the user every run, unless they chose "remember"
//	session       only a value entered in the app for this session
//
// Values are never written to disk. Every resolved value is registered with
// the redactor so it cannot reach events, run history or the model.

// SecretState tells the UI where a secret will come from right now.
type SecretState struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Env    string `json:"env"`    // variable that is read
	EnvSet bool   `json:"envSet"` // that variable is set
	Via    string `json:"via"`    // session | project | env | keychain | ask | missing | optional (not set, not needed)
	// Optional: passed when it has a value, never asked for or missing
	Optional bool `json:"optional,omitempty"`
}

// SecretRequest is published as a "secret.request" event when a tool
// needs values from the user before it can run.
type SecretRequest struct {
	ID      string             `json:"id"`
	Tool    string             `json:"tool"`
	Secrets []extension.Secret `json:"secrets"`
	Reason  string             `json:"reason"`
}

type secretAnswer struct {
	values   map[string]string
	remember bool
	cancel   bool
}

// AskSecretsTimeout is how long a tool call waits for the user.
var AskSecretsTimeout = 10 * time.Minute

// secretsService (P3 of the maintainability review) owns the app
// session's secret values: values typed with "remember for this session",
// values resolved for tool runs (for leak checks), prompts waiting for the
// UI, a flow run's secret inputs kept for trials, and the asker. It holds
// them under its own lock, so a keychain lookup or a waiting prompt does
// not hold the hub's lock. It needs only the redactor, the bus, the open
// project's saved secrets and which run a context belongs to; the Hub's
// secret methods are a façade over it.
type secretsService struct {
	mu       sync.RWMutex
	values   map[string]string                                               // session values ("remember for this session"), by name
	resolved map[string]string                                               // values resolved for tool runs, for leak checks
	pending  map[string]chan secretAnswer                                    // prompts waiting for the UI, by request id
	ask      func(context.Context, SecretRequest) (map[string]string, error) // non-UI asker (headless)
	// runs: a flow run's secret input values, by its first run (a trial's
	// base), kept in memory for this app session only, so trials on it do
	// not ask again (flowrun_secrets.go)
	runs map[string]map[string]string

	redactor *store.Redactor     // every value resolved or typed is masked from then on
	bus      *bus.Bus            // secret.request / secret.resolved
	project  projectSecretSource // the open project's saved secrets
	// runOf: the run and step a context belongs to (a flow run's, or a
	// workflow run's), to tag a request with
	runOf func(ctx context.Context) (run, step string)
}

// projectSecretSource is the open project's saved (encrypted) secrets
// (connections.go, projectsecrets.go).
type projectSecretSource interface {
	Root() string
	projectSecretNames() map[string]bool
	projectSecret(root, name string) (string, error)
}

func newSecretsService(red *store.Redactor, b *bus.Bus, project projectSecretSource, runOf func(context.Context) (string, string)) *secretsService {
	return &secretsService{values: map[string]string{}, redactor: red, bus: b, project: project, runOf: runOf}
}

// secretRunOf is the run and step a secret request is for: a flow run's
// step, or the workflow run a tool call comes from.
func (h *Hub) secretRunOf(ctx context.Context) (string, string) {
	if fr, step := flowRunFrom(ctx); fr != "" {
		return fr, step
	}
	if a := h.runOf(ctx); a != nil {
		return a.Session.ID, a.Session.Step
	}
	return "", ""
}

// sessionValue is the value kept for this session under name.
func (s *secretsService) sessionValue(name string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.values[name]
	return v, ok
}

// setSessionValue keeps value for this session ("" forgets it).
func (s *secretsService) setSessionValue(name, value string) {
	s.mu.Lock()
	if value == "" {
		delete(s.values, name)
	} else {
		s.values[name] = value
	}
	s.mu.Unlock()
	s.redactor.Add(value)
}

// moveSessionValue keeps the session value of from under to instead, when
// it is v (a value remembered for a flow's input, not as a tool secret).
func (s *secretsService) moveSessionValue(from, to, v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.values[from] == v {
		s.values[to] = v
		delete(s.values, from)
	}
}

// resolvedValue is the value last resolved for a tool run under name.
func (s *secretsService) resolvedValue(name string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.resolved[name]
}

// asker is how values are asked for: the one set (headless), or the UI.
func (s *secretsService) asker() func(context.Context, SecretRequest) (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.ask != nil {
		return s.ask
	}
	return s.askThroughUI
}

// keepRun remembers a run's secret input values for this app session
// (never saved), for trials on the run.
func (s *secretsService) keepRun(root string, vals map[string]string) {
	if root == "" || len(vals) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runs == nil {
		s.runs = map[string]map[string]string{}
	}
	if s.runs[root] == nil {
		s.runs[root] = map[string]string{}
	}
	for k, v := range vals {
		if v != "" {
			s.runs[root][k] = v
		}
	}
}

// runValue is a value keepRun kept.
func (s *secretsService) runValue(root, name string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.runs[root][name]
}

func envName(s extension.Secret) string {
	if s.Env != "" {
		return s.Env
	}
	return s.Name
}

// --- environment ---------------------------------------------------------

var (
	shellEnvOnce sync.Once
	shellEnv     map[string]string
)

// loginShellEnv reads the user's login-shell environment once. An app
// started from Finder or the Dock does not inherit variables exported in
// ~/.zshrc or ~/.bash_profile, so without this "read from the environment"
// would find nothing.
func loginShellEnv() map[string]string {
	shellEnvOnce.Do(func() {
		shellEnv = map[string]string{}
		if runtime.GOOS == "windows" {
			return
		}
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/zsh"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		// -i and -l load the user's rc files; the marker skips anything
		// they print before env runs
		out, err := procutil.CommandContext(ctx, sh, "-ilc", "printf '\\n__SPECWRIGHT_ENV__\\n'; env -0").Output()
		if err != nil && len(out) == 0 {
			return
		}
		if i := bytes.Index(out, []byte("__SPECWRIGHT_ENV__\n")); i >= 0 {
			out = out[i+len("__SPECWRIGHT_ENV__\n"):]
		}
		for _, kv := range bytes.Split(out, []byte{0}) {
			if k, v, ok := strings.Cut(string(kv), "="); ok && k != "" {
				shellEnv[k] = v
			}
		}
	})
	return shellEnv
}

// lookupEnv reads the app's own environment, then the login shell's.
func lookupEnv(name string) (string, bool) {
	if v, ok := os.LookupEnv(name); ok && v != "" {
		return v, true
	}
	v, ok := loginShellEnv()[name]
	return v, ok && v != ""
}

// loginPathFile keeps the login shell's PATH from the last start, so the
// next start can use it at once instead of waiting for the shell (test hook).
var loginPathFile = func() string { return filepath.Join(apphome.DataDir(), "login-path") }

// loginShellPath is the login shell's PATH (test hook).
var loginShellPath = func() string { return loginShellEnv()["PATH"] }

// UseLoginShellPath adds the login shell's PATH entries to this process,
// so a Finder-launched app finds claude, copilot, node, go and mvn.
//
// Starting the login shell can take seconds (slow rc files), and this runs
// before the window opens. So the PATH from the last start, kept on disk, is
// used at once and the shell is read in the background; its PATH is added
// and kept when it differs. Only the first start, with nothing kept, waits.
// It returns a channel that is closed when the shell's PATH has been applied.
func UseLoginShellPath() <-chan struct{} {
	done := make(chan struct{})
	file := loginPathFile()
	kept, _ := os.ReadFile(file)
	refresh := func() {
		defer close(done)
		sp := loginShellPath()
		if sp == "" {
			return
		}
		addToPath(sp)
		if sp != string(kept) {
			_ = os.MkdirAll(filepath.Dir(file), 0o700)
			if os.WriteFile(file+".tmp", []byte(sp), 0o600) == nil {
				_ = fsutil.Replace(file+".tmp", file)
			}
		}
	}
	if len(kept) == 0 {
		refresh()
		return done
	}
	addToPath(string(kept))
	go refresh()
	return done
}

// addToPath puts the entries of sp that PATH lacks in front of it.
func addToPath(sp string) {
	pathMu.Lock()
	defer pathMu.Unlock()
	have := map[string]bool{}
	cur := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))
	for _, p := range cur {
		have[p] = true
	}
	var add []string
	for _, p := range strings.Split(sp, string(os.PathListSeparator)) {
		if p != "" && !have[p] {
			add = append(add, p)
			have[p] = true
		}
	}
	if len(add) > 0 {
		_ = os.Setenv("PATH", strings.Join(append(add, cur...), string(os.PathListSeparator)))
	}
}

var pathMu sync.Mutex

// --- state for the UI ----------------------------------------------------

// SecretInfo reports, for each secret, where its value would come from.
func (h *Hub) SecretInfo(secrets []extension.Secret) []SecretState { return h.sec.info(secrets) }

func (s *secretsService) info(secrets []extension.Secret) []SecretState {
	inProject := s.project.projectSecretNames()
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SecretState, 0, len(secrets))
	for _, x := range secrets {
		st := SecretState{Name: x.Name, Source: textutil.FirstNonEmpty(x.Source, "auto"), Env: envName(x)}
		_, st.EnvSet = lookupEnv(st.Env)
		_, inSession := s.values[x.Name]
		inKeychain := false
		if !inSession && !st.EnvSet && (st.Source == "auto" || st.Source == "keychain") {
			_, inKeychain = kcGet(x.Name)
		}
		if extension.IsSecretFamily(x) { // its members are asked for when a call names them
			st.Optional, st.Via, st.EnvSet = true, "optional", false
			out = append(out, st)
			continue
		}
		switch st.Source {
		case "env":
			st.Via = map[bool]string{true: "env", false: "missing"}[st.EnvSet]
		case "keychain":
			st.Via = map[bool]string{true: "keychain", false: "missing"}[inKeychain || inSession]
			if inSession {
				st.Via = "session"
			}
		case "session":
			st.Via = map[bool]string{true: "session", false: "missing"}[inSession]
		case "ask":
			st.Via = map[bool]string{true: "session", false: "ask"}[inSession]
		default:
			switch {
			case inSession:
				st.Via = "session"
			case st.EnvSet:
				st.Via = "env"
			case inKeychain:
				st.Via = "keychain"
			default:
				st.Via = "ask"
			}
		}
		if !inSession && inProject[x.Name] && (st.Source == "auto" || st.Source == "ask" || st.Source == "session") {
			st.Via = "project"
		}
		if x.Optional {
			st.Optional = true
			if st.Via == "ask" || st.Via == "missing" {
				st.Via = "optional" // not set, and not needed: never asked for
			}
		}
		out = append(out, st)
	}
	return out
}

// SecretStatus reports which secrets will have a value without asking
// (kept for older callers; SecretInfo has the detail).
func (h *Hub) SecretStatus(names []string) map[string]bool {
	var ss []extension.Secret
	for _, n := range names {
		ss = append(ss, extension.Secret{Name: n})
	}
	out := map[string]bool{}
	for _, st := range h.SecretInfo(ss) {
		out[st.Name] = st.Via == "session" || st.Via == "env" || st.Via == "keychain"
	}
	return out
}

// --- resolution ----------------------------------------------------------

// ResolveSecrets implements extension.Provider: the values e needs, asking
// the user (through a "secret.request" event) for any that must be typed in.
func (h *Hub) ResolveSecrets(ctx context.Context, e extension.Extension) (map[string]string, error) {
	return h.sec.resolve(ctx, e)
}

func (s *secretsService) resolve(ctx context.Context, e extension.Extension) (map[string]string, error) {
	vals := map[string]string{}
	inProject := s.project.projectSecretNames() // connections.go: saved for the project, encrypted
	root := s.project.Root()
	var ask []extension.Secret
	var missing []string
	s.mu.RLock()
	for _, x := range e.Secrets {
		if extension.IsSecretFamily(x) { // its members are named by the call (WithArgSecrets)
			continue
		}
		if !extension.SecretNameOK(x.Name) || (x.Env != "" && !extension.SecretNameOK(x.Env)) {
			// a tool from a cloned project could name one of the app's own
			// keychain entries ("FlowWright trigger secrets key", the key
			// that opens every saved secret) or an odd variable; secret
			// names are plain words only
			continue
		}
		src := textutil.FirstNonEmpty(x.Source, "auto")
		sv, inSession := s.values[x.Name]
		if x.Optional { // passed when known, never asked for
			if inSession {
				vals[x.Name] = sv
			} else if v, ok := lookupEnv(envName(x)); ok && src != "keychain" {
				vals[x.Name] = v
			} else if v, ok := kcGet(x.Name); ok {
				vals[x.Name] = v
			}
			continue
		}
		if !inSession && inProject[x.Name] && (src == "auto" || src == "ask" || src == "session") {
			if v, err := s.project.projectSecret(root, x.Name); err == nil {
				vals[x.Name] = v
				continue
			}
		}
		switch {
		case (src == "auto" || src == "session" || src == "ask" || src == "keychain") && inSession:
			vals[x.Name] = sv
		case src == "keychain":
			if v, ok := kcGet(x.Name); ok {
				vals[x.Name] = v
			} else {
				missing = append(missing, fmt.Sprintf("no keychain entry for %s (service %q, account %q)", x.Name, keychainService, x.Name))
			}
		case src == "auto" || src == "env":
			if v, ok := lookupEnv(envName(x)); ok {
				vals[x.Name] = v
			} else if v, ok := kcGet(x.Name); ok && src == "auto" {
				vals[x.Name] = v
			} else if src == "env" {
				missing = append(missing, fmt.Sprintf("environment variable %s is not set (needed for %s)", envName(x), x.Name))
			} else {
				ask = append(ask, x)
			}
		case src == "ask":
			ask = append(ask, x)
		default: // session
			missing = append(missing, x.Name+" has no value for this session; enter it under Tools › Secrets")
		}
	}
	asker := s.ask
	s.mu.RUnlock()
	if len(missing) > 0 {
		return nil, errors.New(strings.Join(missing, "; "))
	}
	if len(ask) > 0 {
		if asker == nil {
			asker = s.askThroughUI
		}
		got, err := asker(ctx, SecretRequest{Tool: e.Name, Secrets: ask, Reason: e.Desc})
		if err != nil {
			return nil, err
		}
		for _, x := range ask {
			if v := got[x.Name]; v != "" {
				vals[x.Name] = v
			} else {
				return nil, fmt.Errorf("%s was not provided", x.Name)
			}
		}
	}
	s.mu.Lock()
	if s.resolved == nil {
		s.resolved = map[string]string{}
	}
	for k, v := range vals {
		s.redactor.Add(v)
		s.resolved[k] = v
	}
	s.mu.Unlock()
	return vals, nil
}

// SetSecretAsker replaces the UI prompt (the headless runner cannot show one).
func (h *Hub) SetSecretAsker(f func(context.Context, SecretRequest) (map[string]string, error)) {
	h.sec.mu.Lock()
	h.sec.ask = f
	h.sec.mu.Unlock()
}

func (s *secretsService) askThroughUI(ctx context.Context, req SecretRequest) (map[string]string, error) {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	req.ID = hex.EncodeToString(b)
	ch := make(chan secretAnswer, 1)
	s.mu.Lock()
	if s.pending == nil {
		s.pending = map[string]chan secretAnswer{}
	}
	s.pending[req.ID] = ch
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.pending, req.ID); s.mu.Unlock() }()

	var names []string
	for _, x := range req.Secrets {
		names = append(names, x.Name)
	}
	ev := bus.Event{Type: "secret.request", Summary: req.Tool + " needs " + strings.Join(names, ", "),
		Data: map[string]any{"id": req.ID, "tool": req.Tool, "secrets": req.Secrets, "reason": req.Reason}}
	ev.RunID, ev.Step = s.runOf(ctx)
	s.bus.Publish(ev)
	done := func(ok bool) {
		s.bus.Publish(bus.Event{Type: "secret.resolved", RunID: ev.RunID, Step: ev.Step, Summary: map[bool]string{true: "provided", false: "not provided"}[ok], Data: map[string]any{"id": req.ID, "ok": ok}})
	}
	t := time.NewTimer(AskSecretsTimeout)
	defer t.Stop()
	select {
	case a := <-ch:
		if a.cancel {
			done(false)
			return nil, fmt.Errorf("you declined to provide %s", strings.Join(names, ", "))
		}
		if a.remember {
			s.mu.Lock()
			for k, v := range a.values {
				if v != "" {
					s.values[k] = v
				}
			}
			s.mu.Unlock()
		}
		done(true)
		return a.values, nil
	case <-t.C:
		done(false)
		return nil, fmt.Errorf("no answer for %s within %s", strings.Join(names, ", "), AskSecretsTimeout)
	case <-ctx.Done():
		done(false)
		return nil, ctx.Err()
	}
}

// AnswerSecrets delivers the user's values for a pending request.
func (h *Hub) AnswerSecrets(id string, values map[string]string, remember bool) error {
	return h.sec.answer(id, values, remember)
}

func (s *secretsService) answer(id string, values map[string]string, remember bool) error {
	s.mu.RLock()
	ch := s.pending[id]
	s.mu.RUnlock()
	if ch == nil {
		return errors.New("that request is no longer waiting (it may have timed out)")
	}
	for _, v := range values {
		s.redactor.Add(v)
	}
	select {
	case ch <- secretAnswer{values: values, remember: remember}:
		return nil
	default:
		return errors.New("already answered")
	}
}

// CancelSecrets declines a pending request; the tool call fails.
func (h *Hub) CancelSecrets(id string) error { return h.sec.cancel(id) }

func (s *secretsService) cancel(id string) error {
	s.mu.RLock()
	ch := s.pending[id]
	s.mu.RUnlock()
	if ch == nil {
		return nil
	}
	select {
	case ch <- secretAnswer{cancel: true}:
	default:
	}
	return nil
}

// TerminalAsker asks for secrets on the controlling terminal (headless).
// Input is read from /dev/tty, so piped stdin is not consumed.
func TerminalAsker(ctx context.Context, req SecretRequest) (map[string]string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		var names []string
		for _, s := range req.Secrets {
			names = append(names, envName(s))
		}
		return nil, fmt.Errorf("%s needs %s: set it in the environment (no terminal to ask on)", req.Tool, strings.Join(names, ", "))
	}
	defer tty.Close()
	stty := func(arg string) {
		c := procutil.CommandContext(ctx, "stty", arg)
		c.Stdin = tty
		_ = c.Run()
	}
	stty("-echo") // do not show the value
	defer stty("echo")
	r := bufio.NewReader(tty)
	out := map[string]string{}
	for _, s := range req.Secrets {
		fmt.Fprintf(tty, "%s needs %s (%s): ", req.Tool, s.Name, s.Desc)
		line, err := r.ReadString('\n')
		fmt.Fprintln(tty)
		if err != nil {
			return nil, err
		}
		out[s.Name] = strings.TrimRight(line, "\r\n")
	}
	return out, nil
}
