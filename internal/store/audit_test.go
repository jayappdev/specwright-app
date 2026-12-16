package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditChainAndRedaction(t *testing.T) {
	dir := t.TempDir()
	s, err := openForTest(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	s.Redactor().Add("hunter2-very-secret")
	for _, a := range []string{"tool.approved", "permission.answered", "admin.lock"} {
		if err := s.Audit(AuditEntry{Action: a, Subject: "x", Detail: "token hunter2-very-secret"}); err != nil {
			t.Fatal(err)
		}
	}
	// a second store on the same folder (the background runner) follows the chain
	s2, _ := openForTest(t, dir)
	if err := s2.Audit(AuditEntry{Action: "flow.review"}); err != nil {
		t.Fatal(err)
	}
	es, err := s.AuditEntries()
	if err != nil || len(es) != 4 || es[0].Prev != "" || es[1].Prev != es[0].Hash || es[3].Prev != es[2].Hash {
		t.Fatalf("%+v %v", es, err)
	}
	if strings.Contains(es[0].Detail, "hunter2") {
		t.Fatal("values must be redacted:", es[0].Detail)
	}
	if p := VerifyAudit(es); p != "" {
		t.Fatal(p)
	}
	// an entry changed afterwards, or removed, breaks the chain
	b, _ := os.ReadFile(filepath.Join(dir, auditFile))
	changed := strings.Replace(string(b), `"admin.lock"`, `"admin.nothing"`, 1)
	_ = os.WriteFile(filepath.Join(dir, auditFile), []byte(changed), 0o600)
	es, _ = s.AuditEntries()
	if p := VerifyAudit(es); !strings.Contains(p, "entry 3") || !strings.Contains(p, "changed") {
		t.Fatal(p)
	}
	lines := strings.SplitAfter(string(b), "\n")
	_ = os.WriteFile(filepath.Join(dir, auditFile), []byte(lines[0]+lines[2]+lines[3]), 0o600)
	es, _ = s.AuditEntries()
	if p := VerifyAudit(es); !strings.Contains(p, "entry 2") || !strings.Contains(p, "removed") {
		t.Fatal(p)
	}
}
