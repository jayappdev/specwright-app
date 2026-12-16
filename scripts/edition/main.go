// Command edition chooses which optional features a build of Flow Studio
// has. The build scripts run it and pass what it prints to `wails build`
// as -ldflags; you run it yourself once, to make the owner's key.
//
//	go run ./scripts/edition -list
//	go run ./scripts/edition -features chats,askai      the flags for that build
//	go run ./scripts/edition -features all -key <file>  an owner build, signed
//	go run ./scripts/edition -features all               an owner build, signed with the passphrase
//	go run ./scripts/edition -new-key <file>            make the owner's key
//	go run ./scripts/edition -new-passphrase            set the owner's passphrase
//
// The key file can also come from $SPECWRIGHT_OWNER_KEY (its path). The
// passphrase is only ever typed when asked for, never given as an option
// or a variable, so it stays out of the shell's history.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"workflowstudio/internal/features"
)

const pkg = "workflowstudio/internal/features"

func main() {
	list := flag.Bool("list", false, "list the features")
	feats := flag.String("features", "", `the features to build with: ids separated by commas, "all", or "" for the core app`)
	key := flag.String("key", os.Getenv("SPECWRIGHT_OWNER_KEY"), "the owner's key file, for an all-features build")
	newKey := flag.String("new-key", "", "make the owner's key: write the private key to this file and the public key into the source")
	newPass := flag.Bool("new-passphrase", false, "set the owner's passphrase: type it twice; its public key goes into the source")
	flag.Parse()
	var err error
	switch {
	case *list:
		for _, f := range features.All {
			fmt.Printf("%-11s %s\n", f.ID, f.Label)
		}
	case *newKey != "":
		err = makeKey(*newKey)
	case *newPass:
		err = makePassphrase()
	default:
		var flags string
		if flags, err = ldflags(*feats, *key); err == nil {
			fmt.Println(flags)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "edition:", err)
		os.Exit(1)
	}
}

// ldflags are the -ldflags for a build with these features: the list, the
// commit, and for an all-features build the owner's signature over both.
func ldflags(feats, keyFile string) (string, error) {
	on, err := features.Parse(feats)
	if err != nil {
		return "", err
	}
	list := features.Canonical(on)
	commit := gitCommit()
	flags := []string{"-X " + pkg + ".list=" + list, "-X " + pkg + ".commit=" + commit}
	if features.IsAll(on) {
		private, err := ownerPrivate(keyFile)
		if err != nil {
			return "", err
		}
		sig, err := features.Sign(private, list, commit)
		if err != nil {
			return "", err
		}
		flags = append(flags, "-X "+pkg+".sig="+sig)
	}
	return strings.Join(flags, " "), nil
}

// ownerPrivate is the owner's private key: from the key file when one is
// given, else from the passphrase, typed now.
func ownerPrivate(keyFile string) (string, error) {
	if keyFile != "" {
		b, err := os.ReadFile(keyFile)
		if err != nil {
			return "", fmt.Errorf("reading the owner's key: %w", err)
		}
		pub, err := features.PublicOf(string(b))
		if err != nil {
			return "", err
		}
		if !features.IsOwnerKey(pub) {
			return "", errors.New("this key is not the owner key set in this source (internal/features/ownerkey.go)")
		}
		return string(b), nil
	}
	salt := features.PassphraseSalt()
	if salt == "" {
		return "", errors.New("a build with every feature is the owner's build: give the owner's key file with -key or $SPECWRIGHT_OWNER_KEY, or set a passphrase once with -new-passphrase")
	}
	p, err := readSecret("Owner passphrase: ")
	if err != nil {
		return "", err
	}
	seed, err := features.PassphraseSeed(p, salt)
	if err != nil {
		return "", err
	}
	pub, err := features.PublicOf(seed)
	if err != nil {
		return "", err
	}
	if !features.IsOwnerKey(pub) {
		return "", errors.New("that is not the owner's passphrase")
	}
	return seed, nil
}

// readSecret asks on the terminal without showing what is typed. The
// question goes to stderr: the build scripts read the flags from stdout.
func readSecret(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("the passphrase is typed in a terminal: run the build from one (or use the key file, -key)")
	}
	fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return string(b), err
}

// makePassphrase sets the owner's passphrase: typed twice, it becomes a
// key whose public half and salt go into internal/features/ownerpass.go.
// A passphrase set before stops signing new owner builds; builds already
// made keep their features.
func makePassphrase() error {
	src := filepath.Join("internal", "features", "ownerpass.go")
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("run this from the repository's folder: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Choose a passphrase of at least %d characters, for example five or six random words.\n", features.MinPassphrase)
	fmt.Fprintln(os.Stderr, "Its public key goes into the repository, so a guessable one can be found: let a password manager pick the words.")
	p, err := readSecret("New owner passphrase: ")
	if err != nil {
		return err
	}
	if why := features.CheckPassphrase(p); why != "" {
		return errors.New(why)
	}
	again, err := readSecret("The same again: ")
	if err != nil {
		return err
	}
	if again != p {
		return errors.New("the two passphrases differ: nothing was changed")
	}
	fmt.Fprintln(os.Stderr, "Making the key (a few seconds)…")
	pub, salt, err := features.NewPassphraseKey(p)
	if err != nil {
		return err
	}
	if err := setConsts(src, map[string]string{"ownerPassphraseKey": pub, "ownerPassphraseSalt": salt}); err != nil {
		return err
	}
	fmt.Printf("The owner passphrase is set: its public key is now in %s. Commit that file.\n", src)
	fmt.Println("Builds with every feature then ask for the passphrase. Forgotten, it cannot be recovered: set a new one the same way.")
	return nil
}

// setConsts rewrites the named constants in a Go source file, keeping the
// rest of it.
func setConsts(src string, vals map[string]string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	found := 0
	for i, l := range lines {
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "const "))
		for name, v := range vals {
			if f := strings.Fields(t); len(f) > 0 && f[0] == name {
				indent := l[:len(l)-len(strings.TrimLeft(l, " \t"))]
				prefix := ""
				if strings.HasPrefix(strings.TrimSpace(l), "const ") {
					prefix = "const "
				}
				lines[i] = fmt.Sprintf("%s%s%s = %q", indent, prefix, name, v)
				found++
			}
		}
	}
	if found != len(vals) {
		return fmt.Errorf("%s does not have the constants to set", src)
	}
	out, err := format.Source([]byte(strings.Join(lines, "\n")))
	if err != nil {
		return err
	}
	return os.WriteFile(src, out, 0o644)
}

// gitCommit is the commit being built, with "+changes" when the working
// tree differs from it ("unknown" outside git).
func gitCommit() string {
	out, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	c := strings.TrimSpace(string(out))
	if d, err := exec.Command("git", "status", "--porcelain", "--untracked-files=no").Output(); err == nil && len(strings.TrimSpace(string(d))) > 0 {
		c += "+changes"
	}
	return c
}

// makeKey writes a new private key to file (never over an existing one)
// and its public key into internal/features/ownerkey.go.
func makeKey(file string) error {
	if _, err := os.Stat(file); err == nil {
		return fmt.Errorf("%s already exists: a new key would make every earlier owner build's key useless, so remove it yourself first if you mean it", file)
	}
	if inRepo(file) {
		return errors.New("keep the owner's key outside the repository (for example in your home folder or a password manager)")
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	seed := base64.StdEncoding.EncodeToString(priv.Seed())
	if err := os.WriteFile(file, []byte(seed+"\n"), 0o600); err != nil {
		return err
	}
	src := filepath.Join("internal", "features", "ownerkey.go")
	b, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("run this from the repository's folder: %w", err)
	}
	p := base64.StdEncoding.EncodeToString(pub)
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "const ownerPublicKey") {
			lines[i] = fmt.Sprintf("const ownerPublicKey = %q", p)
		}
	}
	if err := os.WriteFile(src, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return err
	}
	fmt.Printf("The owner's private key is in %s. Keep it safe and private: whoever has it can make owner builds.\n", file)
	fmt.Printf("Its public key is now in %s. Commit that file.\n", src)
	return nil
}

func inRepo(file string) bool {
	abs, err := filepath.Abs(file)
	if err != nil {
		return true
	}
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(strings.TrimSpace(string(top)), abs)
	return err == nil && !strings.HasPrefix(rel, "..")
}
