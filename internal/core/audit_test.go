package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditRecordsApprovalsAndExports(t *testing.T) {
	stubKeychain(t)
	h, ws := flowHub(t) // approves the echo-arg tool
	saveTool(t, h, "lister", "ls")
	if err := h.SetProjectSecret("JIRA_TOKEN", "abc-secret-value-123", "Jira"); err != nil {
		t.Fatal(err)
	}
	if err := h.AddProjectPermission(PermissionRule{Tool: "WebFetch", Match: "example.com", Kind: "host"}); err != nil {
		t.Fatal(err)
	}
	if err := h.RemoveProjectPermission("WebFetch", "example.com"); err != nil {
		t.Fatal(err)
	}
	h.LockAdmin()

	v, err := h.AuditRecord(AuditQuery{})
	if err != nil || !v.Intact {
		t.Fatal(v.Problem, err)
	}
	got := map[string]bool{}
	for _, e := range v.Entries {
		got[e.Action+" "+e.Subject] = true
		if e.Actor == "" {
			t.Errorf("no actor: %+v", e)
		}
	}
	for _, want := range []string{"tool.approved echo-arg", "tool.approved lister", "secret.project-saved JIRA_TOKEN",
		"permission.rule-added WebFetch", "permission.rule-removed WebFetch", "admin.lock the admin key"} {
		if !got[want] {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	if v.Entries[0].Action != "admin.lock" {
		t.Errorf("newest first: %+v", v.Entries[0])
	}
	// filters
	if v, _ = h.AuditRecord(AuditQuery{Kind: "permission"}); v.Total != 2 {
		t.Errorf("kind: %+v", v.Entries)
	}
	if v, _ = h.AuditRecord(AuditQuery{Text: "lister"}); v.Total != 1 {
		t.Errorf("text: %+v", v.Entries)
	}
	// export: oldest first, never a secret's value
	out := filepath.Join(t.TempDir(), "audit.csv")
	n, err := h.WriteAudit(out, AuditQuery{}, "csv")
	if err != nil || n < 6 {
		t.Fatal(n, err)
	}
	b, _ := os.ReadFile(out)
	if !strings.HasPrefix(string(b), "time,project,who,action") || strings.Contains(string(b), "abc-secret-value-123") || !strings.Contains(string(b), filepath.Base(filepath.Dir(ws))) {
		t.Fatalf("%s", b)
	}
	if lines := strings.Split(strings.TrimSpace(string(b)), "\n"); !strings.Contains(lines[len(lines)-1], "admin.lock") {
		t.Errorf("oldest first: %s", lines[len(lines)-1])
	}
	if _, err := h.WriteAudit(filepath.Join(t.TempDir(), "a.jsonl"), AuditQuery{}, "jsonl"); err != nil {
		t.Fatal(err)
	}
	// the export itself is recorded
	if v, _ = h.AuditRecord(AuditQuery{Kind: "audit"}); v.Total != 2 {
		t.Errorf("exports: %+v", v.Entries)
	}
}
