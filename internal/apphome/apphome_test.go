package apphome

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setup points the home and the user config folder at temporary folders.
func setup(t *testing.T) (home, conf string) {
	t.Helper()
	t.Setenv("FLOWWRIGHT_HOME", "")
	h, c := t.TempDir(), t.TempDir()
	oh, oc := homeDir, configDir
	homeDir = func() (string, error) { return h, nil }
	configDir = func() (string, error) { return c, nil }
	t.Cleanup(func() { homeDir, configDir = oh, oc })
	return filepath.Join(h, ".flowwright"), c
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestANewInstallStartsInTheHome(t *testing.T) {
	home, _ := setup(t)
	if DataDir() != filepath.Join(home, "data") || ProjectsDir() != filepath.Join(home, "projects") {
		t.Fatalf("data %s, projects %s", DataDir(), ProjectsDir())
	}
	if st := Current(); st.Legacy || st.Home != home {
		t.Fatalf("%+v", st)
	}
	if err := RequestMove(Request{By: "a"}); err == nil {
		t.Fatal("nothing to move, but a move was accepted")
	}
}

func TestAnEarlierInstallKeepsItsFoldersUntilMoved(t *testing.T) {
	_, conf := setup(t)
	write(t, filepath.Join(conf, "codegen", "usage.jsonl"), "x")
	write(t, filepath.Join(conf, "FlowWright", "projects", "shop-1", "flows", "a.json"), "{}")
	if DataDir() != filepath.Join(conf, "codegen") || ProjectsDir() != filepath.Join(conf, "FlowWright", "projects") {
		t.Fatalf("data %s, projects %s", DataDir(), ProjectsDir())
	}
	if !Current().Legacy {
		t.Fatal("not shown as earlier folders")
	}
	// no request: the start leaves them alone
	if err := Move(nil, nil); err != nil || DataDir() != filepath.Join(conf, "codegen") {
		t.Fatalf("%v, data %s", err, DataDir())
	}
}

func TestMoveCopiesChecksKeepsABackupAndLinks(t *testing.T) {
	home, conf := setup(t)
	oldData, oldProjects := filepath.Join(conf, "codegen"), filepath.Join(conf, "FlowWright", "projects")
	write(t, filepath.Join(oldData, "history.db"), "rows")
	write(t, filepath.Join(oldData, "speckit", "1.5.0", "SOURCE.txt"), "spec kit")
	write(t, filepath.Join(oldData, "windows", "app-1.lock"), "1") // a claim: not carried over
	write(t, filepath.Join(oldProjects, "shop-1", "flows", "a.json"), "{}")
	// a project's .codegen link to its folder, made by an earlier version
	proj := t.TempDir()
	if err := Link(filepath.Join(oldProjects, "shop-1"), filepath.Join(proj, ".codegen")); err != nil {
		t.Fatal(err)
	}

	if err := RequestMove(Request{By: "Platform team"}); err != nil {
		t.Fatal(err)
	}
	if r := Current().Requested; r == nil || r.By != "Platform team" {
		t.Fatalf("request %+v", r)
	}
	var lines []string
	if err := Move(func(string) bool { return false }, func(l string) { lines = append(lines, l) }); err != nil {
		t.Fatal(err)
	}
	if DataDir() != filepath.Join(home, "data") || ProjectsDir() != filepath.Join(home, "projects") {
		t.Fatalf("data %s, projects %s", DataDir(), ProjectsDir())
	}
	if read(t, filepath.Join(home, "data", "speckit", "1.5.0", "SOURCE.txt")) != "spec kit" {
		t.Fatal("the data was not copied")
	}
	if _, err := os.Stat(filepath.Join(home, "data", "windows")); err == nil {
		t.Fatal("the windows' claims were copied")
	}
	// the earlier folders: kept as backups, with links in their place
	st := Current()
	if st.Legacy || st.Requested != nil || st.Moved == nil || len(st.Moved.Backups) != 2 || len(lines) != 2 {
		t.Fatalf("%+v, log %q", st, lines)
	}
	for from, backup := range st.Moved.Backups {
		if !IsLink(from) || !strings.HasPrefix(backup, from+".moved-") {
			t.Fatalf("%s -> %s", from, backup)
		}
	}
	if read(t, filepath.Join(st.Moved.Backups[oldData], "history.db")) != "rows" {
		t.Fatal("the backup is not the earlier folder")
	}
	// the old paths still lead to the files: earlier versions and the
	// projects' .codegen links keep working
	if read(t, filepath.Join(oldData, "history.db")) != "rows" || read(t, filepath.Join(proj, ".codegen", "flows", "a.json")) != "{}" {
		t.Fatal("the old paths do not lead to the moved files")
	}
	write(t, filepath.Join(proj, ".codegen", "flows", "b.json"), "new")
	if read(t, filepath.Join(home, "projects", "shop-1", "flows", "b.json")) != "new" {
		t.Fatal("a file written through the project's link is not in the home")
	}
}

func TestMoveWaitsWhileAnotherWindowIsOpen(t *testing.T) {
	_, conf := setup(t)
	oldData := filepath.Join(conf, "codegen")
	write(t, filepath.Join(oldData, "history.db"), "rows")
	if err := RequestMove(Request{By: "a"}); err != nil {
		t.Fatal(err)
	}
	var asked string
	err := Move(func(d string) bool { asked = d; return true }, nil)
	if !errors.Is(err, ErrInUse) || asked != oldData {
		t.Fatalf("%v (asked about %q)", err, asked)
	}
	st := Current()
	if st.Requested == nil || !strings.Contains(st.LastError, "close every Workflow Studio window") || DataDir() != oldData {
		t.Fatalf("%+v", st)
	}
	// the next start, with the other window closed, moves them
	if err := Move(func(string) bool { return false }, nil); err != nil {
		t.Fatal(err)
	}
	if st := Current(); st.Legacy || st.LastError != "" || st.Requested != nil {
		t.Fatalf("%+v", st)
	}
	if err := CancelMove(); err != nil {
		t.Fatal(err)
	}
}

func TestMoveRefusesToOverwriteTheHome(t *testing.T) {
	home, conf := setup(t)
	write(t, filepath.Join(conf, "FlowWright", "projects", "p", "x"), "old")
	write(t, filepath.Join(home, "projects.moving", "junk"), "") // a move cut short earlier
	if err := RequestMove(Request{By: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := Move(nil, nil); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(home, "projects", "p", "x")) != "old" {
		t.Fatal("not moved")
	}
	if _, err := os.Stat(filepath.Join(home, "projects", "junk")); err == nil {
		t.Fatal("a cut-short copy was kept")
	}
	if _, err := moveTree(filepath.Join(home, "projects"), filepath.Join(home, "projects")); err == nil {
		t.Fatal("moved onto an existing folder")
	}
}

func TestFlowWrightHomeSetHasNoEarlierFolders(t *testing.T) {
	_, conf := setup(t)
	write(t, filepath.Join(conf, "codegen", "history.db"), "rows")
	h := t.TempDir()
	t.Setenv("FLOWWRIGHT_HOME", h)
	if Home() != h || DataDir() != filepath.Join(h, "data") || Current().Legacy {
		t.Fatalf("home %s, data %s", Home(), DataDir())
	}
}
