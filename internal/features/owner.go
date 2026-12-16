package features

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
)

// The owner's public key, base64. The matching private key is kept by the
// Product Owner, outside the repository (scripts/edition makes the pair).
// An all-features release build is accepted only with a signature from
// it, so whoever builds the app without that key gets a restricted build,
// however the build options are set.
//
// This guards against an owner build made by mistake or by someone with
// the build scripts but not the key, and against unlocking a build without
// rebuilding it. It cannot stop someone who changes the source: they can
// remove the check. Keep the repository private for that.
var ownerKey = mustKey(ownerPublicKey)

func mustKey(s string) []byte {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil
	}
	return b
}

// Message is what the owner signs: the feature list and the commit, so a
// signature from one owner build does not make another build of other
// source an owner build.
func Message(list, commit string) []byte {
	return []byte("flow-studio-edition/v1\n" + list + "\n" + commit)
}

// Sign signs list and commit with the owner's private key (base64 seed or
// key, as scripts/edition writes it) and returns the signature, base64.
func Sign(private, list, commit string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(private))
	if err != nil {
		return "", errors.New("the owner key file is not a key made by scripts/edition")
	}
	var k ed25519.PrivateKey
	switch len(b) {
	case ed25519.SeedSize:
		k = ed25519.NewKeyFromSeed(b)
	case ed25519.PrivateKeySize:
		k = ed25519.PrivateKey(b)
	default:
		return "", errors.New("the owner key file is not a key made by scripts/edition")
	}
	return base64.StdEncoding.EncodeToString(ed25519.Sign(k, Message(list, commit))), nil
}

// PublicOf is the public key (base64) of a private key as Sign takes it.
func PublicOf(private string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(private))
	if err != nil || len(b) != ed25519.SeedSize {
		return "", errors.New("the owner key file is not a key made by scripts/edition")
	}
	pub := ed25519.NewKeyFromSeed(b).Public().(ed25519.PublicKey)
	return base64.StdEncoding.EncodeToString(pub), nil
}

// Verify checks sig against the owner's public key.
func Verify(pub []byte, list, commit, sig string) error {
	if len(pub) != ed25519.PublicKeySize {
		return errors.New("no owner key is set in this source")
	}
	if strings.TrimSpace(sig) == "" {
		return errors.New("no signature")
	}
	s, err := base64.StdEncoding.DecodeString(sig)
	if err != nil || !ed25519.Verify(pub, Message(list, commit), s) {
		return errors.New("the signature does not match")
	}
	return nil
}

// OwnerKey is the owner's public key set in this source (nil: none yet).
func OwnerKey() []byte { return ownerKey }
