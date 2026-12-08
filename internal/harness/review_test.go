package harness

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestReviews(t *testing.T) {
	text := "Looks mostly fine.\n\n```json\n{\"summary\": \"Two problems.\", \"findings\": [" +
		"{\"severity\": \"low\", \"finding\": \"A typo\"}, {\"severity\": \"critical\", \"where\": \"plan.md\", \"finding\": \"No auth\", \"owner\": \"Architect\"}, " +
		"{\"severity\": \"odd\", \"finding\": \"Vague\"}, {\"severity\": \"HIGH\", \"finding\": \"  \"}]}\n```\n"
	sum, fs, err := ParseFindings(Developer, text)
	if err != nil || sum != "Two problems." || len(fs) != 3 {
		t.Fatal(sum, fs, err)
	}
	if fs[0].ID != "DEV-001" || fs[0].Severity != Critical || fs[1].Severity != Medium || fs[2].Severity != Low || fs[2].ID != "DEV-003" {
		t.Fatalf("%+v", fs)
	}
	if _, fs, err := ParseFindings(Reviewer, "```\n[]\n```"); err != nil || len(fs) != 0 {
		t.Fatal(fs, err)
	}
	for _, bad := range []string{"no block", "```json\n{nope\n```"} {
		if _, _, err := ParseFindings(Reviewer, bad); err == nil {
			t.Fatal("parsed:", bad)
		}
	}
	path := ReviewsPath(filepath.Join(t.TempDir(), "specs", "001", FileName))
	_, err = UpdateReviews(path, func(rs []Review) ([]Review, error) {
		return append(rs,
			Review{ID: "a", Step: "plan", Persona: Developer, PersonaName: "Developer", State: ReviewDone, Findings: fs},
			Review{ID: "b", Step: "plan", Persona: DevOps, PersonaName: "DevOps", State: ReviewRunning},
			Review{ID: "c", Step: "plan", Persona: Developer, PersonaName: "Developer", State: ReviewDone, Findings: fs},
			Review{ID: "d", Step: "tasks", Persona: Developer, PersonaName: "Developer", State: ReviewDone}), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rs, _ := LoadReviews(path)
	latest := LatestReviews(rs, "plan")
	if len(latest) != 2 || latest[0].ID != "b" || latest[1].ID != "c" {
		t.Fatalf("%+v", latest)
	}
	bl := Blocking(latest)
	if len(bl) != 2 || !strings.Contains(bl[0], "DevOps review is still running") || !strings.Contains(bl[1], "DEV-001") {
		t.Fatal(bl)
	}
	latest[1].Findings[0].Dismissed = &Dismissal{By: "Rita", Reason: "Auth is in the gateway"}
	if bl := Blocking(latest[1:]); len(bl) != 0 || latest[1].CountText() != "1 MEDIUM, 1 LOW" {
		t.Fatal(bl, latest[1].CountText())
	}
}
