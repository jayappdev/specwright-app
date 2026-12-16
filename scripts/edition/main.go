// Command edition chooses which optional features a build of Flow Studio
// has. The build scripts run it and pass what it prints to `wails build`
// as -ldflags; you run it yourself once, to make the owner's key.
//
//	go run ./scripts/edition -list
//	go run ./scripts/edition -features chats,askai      the flags for that build
//	go run ./scripts/edition -features all -key <file>  an owner build, signed
//	go run ./scripts/edition -new-key <file>            make the owner's key
//
// The key file can also come from $SPECWRIGHT_OWNER_KEY (its path).
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"workflowstudio/internal/features"
)

const pkg = "workflowstudio/internal/features"

func main() {
	list := flag.Bool("list", false, "list the features")
	feats := flag.String("features", "", `the features to build with: ids separated by commas, "all", or "" for the core app`)
	key := flag.String("key", os.Getenv("SPECWRIGHT_OWNER_KEY"), "the owner's key file, for an all-features build")
	newKey := flag.String("new-key", "", "make the owner's key: write the private key to this file and the public key into the source")
	flag.Parse()
	var err error
	switch {
	case *list:
		for _, f := range features.All {
			fmt.Printf("%-11s %s\n", f.ID, f.Label)
		}
	case *newKey != "":
		err = makeKey(*newKey)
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
		if keyFile == "" {
			return "", errors.New("a build with every feature is the owner's build: give the owner's key file with -key or $SPECWRIGHT_OWNER_KEY")
		}
		b, err := os.ReadFile(keyFile)
		if err != nil {
			return "", fmt.Errorf("reading the owner's key: %w", err)
		}
		pub, err := features.PublicOf(string(b))
		if err != nil {
			return "", err
		}
		if pub != base64.StdEncoding.EncodeToString(features.OwnerKey()) {
			return "", errors.New("this key is not the owner key set in this source (internal/features/ownerkey.go)")
		}
		sig, err := features.Sign(string(b), list, commit)
		if err != nil {
			return "", err
		}
		flags = append(flags, "-X "+pkg+".sig="+sig)
	}
	return strings.Join(flags, " "), nil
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
