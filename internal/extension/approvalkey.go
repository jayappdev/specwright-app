package extension

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"

	"workflowstudio/internal/apphome"
)

// An approval is kept with the tool in extensions.json, which lives in the
// project (or the shared library) and so can come from a cloned repository
// or be written by an AI's file tools. A plain hash of the tool could be
// computed by anyone, so the fingerprint is keyed with a secret that only
// this computer's data folder holds: a tool marked approved anywhere else
// does not match, and needs a person's approval here.
var (
	keyOnce sync.Once
	keyVal  []byte
)

const approvalKeyFile = "approval.key"

func approvalKey() []byte {
	keyOnce.Do(func() {
		if testing.Testing() {
			// Tests never touch the real data folder; any key works as
			// long as it stays the same for the whole test binary.
			keyVal = make([]byte, 32)
			_, _ = rand.Read(keyVal)
			return
		}
		k, err := loadApprovalKey(apphome.DataDir())
		if err != nil {
			slog.Warn("tool approvals: no key of this computer's own; approvals are checked unkeyed", "err", err)
			return
		}
		keyVal = k
	})
	return keyVal
}

// loadApprovalKey reads dir's approval key, making one the first time.
func loadApprovalKey(dir string) ([]byte, error) {
	p := filepath.Join(dir, approvalKeyFile)
	if b, err := os.ReadFile(p); err == nil && len(b) == 32 {
		return b, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) { // another window made it first
		b, rerr := os.ReadFile(p)
		if rerr == nil && len(b) == 32 {
			return b, nil
		}
		return nil, errors.New("the approval key file is damaged")
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.Write(k); err != nil {
		return nil, err
	}
	return k, nil
}

// sum is the fingerprint's hash: keyed when this computer has a key.
func sum(b []byte) []byte {
	if k := approvalKey(); len(k) > 0 {
		m := hmac.New(sha256.New, k)
		m.Write(b)
		return m.Sum(nil)
	}
	h := sha256.Sum256(b)
	return h[:]
}

// Sign is a keyed signature of data with this computer's approval key, for
// other choices kept in project files ("always allow" rules) that must not
// count when they come from somewhere else.
func Sign(data string) string {
	return hexString(sum([]byte("sign\x00" + data))[:16])
}

// SignedHere says whether sig is Sign(data) on this computer.
func SignedHere(data, sig string) bool {
	return sig != "" && hmac.Equal([]byte(Sign(data)), []byte(sig))
}

func hexString(b []byte) string { return hex.EncodeToString(b) }

// secretNameShape: what a tool's secret (and the variable it comes from)
// may be called, as in Settings › Secrets.
var secretNameShape = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,99}$`)

// SecretNameOK says whether name may be a tool's secret.
func SecretNameOK(name string) bool { return secretNameShape.MatchString(name) }
