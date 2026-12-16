package features

import (
	"encoding/base64"
	"strings"
	"testing"
)

// cheapArgon makes the passphrase's stretching fast for a test.
func cheapArgon(t *testing.T) {
	t.Helper()
	tm, mem, th := passTime, passMemory, passThreads
	passTime, passMemory, passThreads = 1, 64, 1
	t.Cleanup(func() { passTime, passMemory, passThreads = tm, mem, th })
}

func TestCheckPassphrase(t *testing.T) {
	for p, ok := range map[string]bool{
		"correct horse battery staple":       true,
		"  correct   horse battery staple  ": true, // spaces do not count, so not too short either
		"hunter2":                            false,
		"onelongwordwithoutanyspacesatall":   true, // 32 characters
		"three words only here":              false,
	} {
		if got := CheckPassphrase(p) == ""; got != ok {
			t.Errorf("%q: %v (%s)", p, got, CheckPassphrase(p))
		}
	}
	if _, _, err := NewPassphraseKey("too short"); err == nil {
		t.Fatal("a weak passphrase was taken")
	}
}

// The passphrase signs an owner build that the source's passphrase key
// accepts, next to the key file's; the same words typed with other spacing
// work, other words do not.
func TestPassphraseSignsOwnerBuilds(t *testing.T) {
	cheapArgon(t)
	const pass = "violet ladder orbit pickle summer"
	pub, salt, err := NewPassphraseKey(pass)
	if err != nil {
		t.Fatal(err)
	}
	_, filePub := testKey(t)
	both := keys(base64.StdEncoding.EncodeToString(filePub), pub)
	if len(both) != 2 {
		t.Fatal(both)
	}
	sign := func(p string) string {
		t.Helper()
		seed, err := PassphraseSeed(p, salt)
		if err != nil {
			t.Fatal(err)
		}
		sig, err := Sign(seed, "all", "abc123")
		if err != nil {
			t.Fatal(err)
		}
		return sig
	}
	if e := resolve("all", sign(pass), "abc123", true, both); !e.Signed || !IsAll(e.On) {
		t.Fatalf("signed with the passphrase: %+v", e)
	}
	if e := resolve("all", sign("  violet ladder  orbit pickle summer "), "abc123", true, both); !e.Signed {
		t.Fatalf("the same words, other spacing: %+v", e)
	}
	if e := resolve("all", sign("violet ladder orbit pickle autumn"), "abc123", true, both); e.Signed || len(e.On) != 0 || !strings.Contains(e.Problem, "not signed") {
		t.Fatalf("other words: %+v", e)
	}
	// a new salt is a new key: the same passphrase set again is not the old key
	pub2, _, _ := NewPassphraseKey(pass)
	if pub2 == pub {
		t.Fatal("each passphrase key has its own salt")
	}
	if _, err := PassphraseSeed(pass, ""); err == nil {
		t.Fatal("no salt: no passphrase set")
	}
}

// The real cost holds: a guess takes the memory it says.
func TestPassphraseCost(t *testing.T) {
	if passMemory < 64*1024 || passTime < 3 {
		t.Fatalf("Argon2id too cheap for a public key: %d KiB, %d passes", passMemory, passTime)
	}
}
