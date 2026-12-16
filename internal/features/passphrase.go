package features

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// MinPassphrase is the shortest passphrase accepted. The public key is in
// the repository, so anyone who can read it can try guesses offline: only
// a long passphrase (five or six random words) holds out.
const MinPassphrase = 24

// Argon2id's cost: about a second and 256 MiB a guess on a laptop, so
// guessing is slow too. Variables so the tests can make it cheap.
var (
	passTime    uint32 = 4
	passMemory  uint32 = 256 * 1024 // KiB
	passThreads uint8  = 4
)

// normalPassphrase: spaces at either end and runs of spaces do not count,
// so the same words typed on another laptop give the same key.
func normalPassphrase(p string) string { return strings.Join(strings.Fields(p), " ") }

// CheckPassphrase says why a new passphrase is too weak ("" when it will
// do).
func CheckPassphrase(p string) string {
	p = normalPassphrase(p)
	if n := len([]rune(p)); n < MinPassphrase {
		return fmt.Sprintf("the passphrase has %d characters: use at least %d, for example five or six random words", n, MinPassphrase)
	}
	if len(strings.Fields(p)) < 4 && len([]rune(p)) < 32 {
		return "use at least four words, or 32 characters"
	}
	return ""
}

// PassphraseSeed is the private key (base64 seed, as Sign takes it) that
// passphrase p and salt (base64) make.
func PassphraseSeed(p, salt string) (string, error) {
	s, err := base64.StdEncoding.DecodeString(salt)
	if err != nil || len(s) < 16 {
		return "", errors.New("no owner passphrase is set in this source")
	}
	seed := argon2.IDKey([]byte(normalPassphrase(p)), s, passTime, passMemory, passThreads, ed25519.SeedSize)
	return base64.StdEncoding.EncodeToString(seed), nil
}

// NewPassphraseKey makes a fresh salt for p and returns the public key and
// the salt, both base64, for the source.
func NewPassphraseKey(p string) (pub, salt string, err error) {
	if why := CheckPassphrase(p); why != "" {
		return "", "", errors.New(why)
	}
	s := make([]byte, 16)
	if _, err := rand.Read(s); err != nil {
		return "", "", err
	}
	salt = base64.StdEncoding.EncodeToString(s)
	seed, err := PassphraseSeed(p, salt)
	if err != nil {
		return "", "", err
	}
	pub, err = PublicOf(seed)
	return pub, salt, err
}

// PassphraseSalt is the salt set in this source ("" when no passphrase is
// set).
func PassphraseSalt() string { return ownerPassphraseSalt }
