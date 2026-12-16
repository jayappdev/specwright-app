package features

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
)

func testKey(t *testing.T) (priv string, pub []byte) {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	k := ed25519.NewKeyFromSeed(seed)
	return base64.StdEncoding.EncodeToString(seed), k.Public().(ed25519.PublicKey)
}

func TestParse(t *testing.T) {
	on, err := Parse(" Dashboards, askai dashboards ")
	if err != nil || strings.Join(on, ",") != "askai,dashboards" {
		t.Fatal(on, err)
	}
	if on, _ := Parse("all"); !IsAll(on) || Canonical(on) != "all" {
		t.Fatal(on)
	}
	if on, _ := Parse(""); len(on) != 0 {
		t.Fatal(on)
	}
	if _, err := Parse("dashboard"); err == nil || !strings.Contains(err.Error(), "no feature dashboard") {
		t.Fatal(err)
	}
}

// What each kind of build gets.
func TestResolve(t *testing.T) {
	priv, pub := testKey(t)
	good, err := Sign(priv, "all", "abc123")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name               string
		list, sig, commit  string
		production         bool
		key                []byte
		want               string
		signed, hasProblem bool
	}{
		{"development: everything", "", "", "", false, nil, "all", false, false},
		{"development: a list is kept", "chats", "", "", false, nil, "chats", false, false},
		{"release, no list: core", "", "", "", true, pub, "", false, false},
		{"release, a list: no key needed", "chats,askai", "", "", true, pub, "askai,chats", false, false},
		{"release, every feature by name: needs the key", "dashboards,knowledge,chats,askai,automate,aidesigner", "", "abc123", true, pub, "", false, true},
		{"release, all, signed", "all", good, "abc123", true, pub, "all", true, false},
		{"release, all, signed for other source", "all", good, "def456", true, pub, "", false, true},
		{"release, all, no owner key in the source", "all", good, "abc123", true, nil, "", false, true},
		{"release, all, unsigned", "all", "", "abc123", true, pub, "", false, true},
		{"release, a typo: core", "dashbords", "", "", true, pub, "", false, true},
	} {
		var ks [][]byte
		if c.key != nil {
			ks = [][]byte{c.key}
		}
		e := resolve(c.list, c.sig, c.commit, c.production, ks)
		if Canonical(e.On) != c.want || e.Signed != c.signed || (e.Problem != "") != c.hasProblem {
			t.Errorf("%s: %+v", c.name, e)
		}
	}
}

func TestNeedAndSetForTest(t *testing.T) {
	if Need(Dashboards) != nil {
		t.Fatal("tests have every feature")
	}
	undo := SetForTest([]string{Chats})
	err := Need(Dashboards)
	if !IsOff(err) || err.Error() != "Dashboards is not part of this edition of Flow Studio." || !On(Chats) {
		t.Fatal(err)
	}
	if e := Current(); e.Name != "Custom" {
		t.Fatal(e)
	}
	undo()
	if !On(Dashboards) {
		t.Fatal("undone")
	}
}

func TestPublicOf(t *testing.T) {
	priv, pub := testKey(t)
	got, err := PublicOf(priv)
	if err != nil || got != base64.StdEncoding.EncodeToString(pub) {
		t.Fatal(got, err)
	}
	if _, err := Sign("not a key", "all", ""); err == nil {
		t.Fatal("a bad key")
	}
}
