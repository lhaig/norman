package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// currentRepo is a migrated repo (all folders and .gitkeep files present).
func currentRepo(t *testing.T) string {
	t.Helper()
	dir := migrateFixture(t)
	if code, _, errOut := maintRun(t, "migrate", "--dir", dir, "--apply"); code != 0 {
		t.Fatalf("migrate: %s", errOut)
	}
	return dir
}

func migrateJSON(t *testing.T, dir string, args ...string) migrateResult {
	t.Helper()
	code, out, errOut := maintRun(t, "migrate", append([]string{"--dir", dir, "--json"}, args...)...)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	var res migrateResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestMigrateGitkeep(t *testing.T) {
	cases := []struct {
		name         string
		prep         func(t *testing.T, dir string)
		wantFolders  int
		wantGitkeep  int
		wantNothing  bool
		wantContents string // content every .gitkeep must hold after --apply
	}{
		{"missing folders", func(t *testing.T, dir string) {
			for _, d := range migrateFolders {
				if err := os.RemoveAll(filepath.Join(dir, "prds", d)); err != nil {
					t.Fatal(err)
				}
			}
		}, 4, 4, false, ""},
		{"folders without gitkeep", func(t *testing.T, dir string) {
			for _, d := range migrateFolders {
				if err := os.Remove(filepath.Join(dir, "prds", d, ".gitkeep")); err != nil {
					t.Fatal(err)
				}
			}
		}, 0, 4, false, ""},
		{"gitkeep with content is kept", func(t *testing.T, dir string) {
			for _, d := range migrateFolders {
				writeTestFile(t, filepath.Join(dir, "prds", d, ".gitkeep"), "keep me\n")
			}
		}, 0, 0, true, "keep me\n"},
		{"all current", func(t *testing.T, dir string) {}, 0, 0, true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := currentRepo(t)
			tc.prep(t, dir)
			res := migrateJSON(t, dir)
			if len(res.Folders) != tc.wantFolders || len(res.Gitkeep) != tc.wantGitkeep || res.NothingToDo != tc.wantNothing {
				t.Fatalf("folders %v gitkeep %v nothing %v", res.Folders, res.Gitkeep, res.NothingToDo)
			}
			if res.Gitkeep == nil {
				t.Error("gitkeep must not be null")
			}
			_, out, _ := maintRun(t, "migrate", "--dir", dir)
			if tc.wantGitkeep > 0 && !strings.Contains(out, "file: would create prds/research/.gitkeep") {
				t.Errorf("dry run output:\n%s", out)
			}
			if code, out, errOut := maintRun(t, "migrate", "--dir", dir, "--apply"); code != 0 {
				t.Fatalf("apply: %s %s", out, errOut)
			}
			for _, d := range migrateFolders {
				b, err := os.ReadFile(filepath.Join(dir, "prds", d, ".gitkeep"))
				if err != nil {
					t.Fatalf("%s: %v", d, err)
				}
				if string(b) != tc.wantContents {
					t.Errorf("%s/.gitkeep = %q, want %q", d, b, tc.wantContents)
				}
			}
			if again := migrateJSON(t, dir); !again.NothingToDo {
				t.Errorf("second run has work: %+v", again)
			}
		})
	}
}

func TestMigrateGitkeepRolledBackOnConfigFailure(t *testing.T) {
	dir := migrateFixture(t)
	if err := os.Mkdir(filepath.Join(dir, "prds", "research"), 0o755); err != nil { // exists, no .gitkeep
		t.Fatal(err)
	}
	before := snap(t, dir)
	orig := renameFile
	renameFile = func(r *os.Root, from, to string) error {
		if to == "config.md" {
			return errors.New("injected")
		}
		return orig(r, from, to)
	}
	t.Cleanup(func() { renameFile = orig })
	code, _, errOut := maintRun(t, "migrate", "--dir", dir, "--apply")
	if code != 1 || !strings.Contains(errOut, "injected") {
		t.Fatalf("code %d err %q", code, errOut)
	}
	for _, d := range []string{"backlog", "active", "done"} {
		if exists(dir, "prds/"+d) {
			t.Errorf("%s/ left behind", d)
		}
	}
	if !exists(dir, "prds/research") || exists(dir, "prds/research/.gitkeep") {
		t.Error("existing research/ must stay, without the new .gitkeep")
	}
	if after := snap(t, dir); !after.equal(before) {
		t.Errorf("state not restored:\n before %+v\n after  %+v", before, after)
	}
}

func TestMigrateGitkeepFolderIsFile(t *testing.T) {
	dir := migrateFixture(t)
	writeTestFile(t, filepath.Join(dir, "prds", "research"), "not a folder\n")
	code, _, errOut := maintRun(t, "migrate", "--dir", dir, "--apply")
	if code != 1 || !strings.Contains(errOut, "research") {
		t.Fatalf("code %d err %q", code, errOut)
	}
}

func TestEnsureDirCreatesGitkeep(t *testing.T) {
	dir := t.TempDir()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	created, err := ensureDir(r, "active")
	if err != nil || !created {
		t.Fatalf("created %v err %v", created, err)
	}
	if st, err := os.Stat(filepath.Join(dir, "active", ".gitkeep")); err != nil || st.Size() != 0 {
		t.Errorf("gitkeep: %v %v", st, err)
	}
	if created, err = ensureDir(r, "active"); err != nil || created {
		t.Errorf("second call created %v err %v", created, err)
	}
	if err := removeCreatedDir(r, "active"); err != nil || exists(dir, "active") {
		t.Errorf("remove: %v", err)
	}
	// an existing folder is left alone
	if err := os.Mkdir(filepath.Join(dir, "done"), 0o755); err != nil {
		t.Fatal(err)
	}
	if created, err = ensureDir(r, "done"); err != nil || created || exists(dir, "done/.gitkeep") {
		t.Errorf("existing dir: created %v err %v", created, err)
	}
}

func TestStartDoneCreateFolderWithGitkeep(t *testing.T) {
	requireGit(t)
	tasks := "# Tasks\n\n## Phase 1: One\n\n" + doneHeader + "| 1.1 | a | [p.md](backlog/p.md) | TODO | |\n"
	dir := doneRepo(t, map[string]string{"TASKS.md": tasks, "backlog/p.md": "p\n"})
	if code, _, errs := runCmd("start", "--dir", dir, "1.1"); code != 0 {
		t.Fatalf("start: %s", errs)
	}
	if !exists(dir, "prds/active/.gitkeep") {
		t.Error("start did not create active/.gitkeep")
	}
	if code, _, errs := runCmd("done", "--dir", dir, "--date", "2026-05-05", "1.1", "--note", "n"); code != 0 {
		t.Fatalf("done: %s", errs)
	}
	if !exists(dir, "prds/done/.gitkeep") {
		t.Error("done did not create done/.gitkeep")
	}
}

func TestStartDoneFailureRemovesGitkeepAndFolder(t *testing.T) {
	requireGit(t)
	tasks := "# Tasks\n\n## Phase 1: One\n\n" + doneHeader + "| 1.1 | a | [p.md](backlog/p.md) | %s | |\n"
	t.Run("start", func(t *testing.T) {
		dir := doneRepo(t, map[string]string{"TASKS.md": strings.Replace(tasks, "%s", "TODO", 1), "backlog/p.md": "p\n"})
		failNthRename(t, 1)
		if code, _, _ := runCmd("start", "--dir", dir, "1.1"); code != 1 {
			t.Fatalf("code %d", code)
		}
		if exists(dir, "prds/active") {
			t.Error("active/ or its .gitkeep left behind")
		}
	})
	t.Run("done", func(t *testing.T) {
		dir := doneRepo(t, map[string]string{"TASKS.md": strings.Replace(tasks, "%s", "ACTIVE", 1), "active/p.md": "p\n", "progress.md": "x\n"})
		failNthRename(t, 1)
		if code, _, _ := runCmd("done", "--dir", dir, "--date", "2026-05-05", "1.1", "--note", "n"); code != 1 {
			t.Fatalf("code %d", code)
		}
		if exists(dir, "prds/done") {
			t.Error("done/ or its .gitkeep left behind")
		}
	})
}

func TestImportPrdCreatesBacklogWithGitkeep(t *testing.T) {
	dir := newPrdsRepo(t)
	if err := os.RemoveAll(filepath.Join(dir, "prds", "backlog")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "prds", "research", "y.md"), "# y\n")
	git(t, dir, "add", ".")
	git(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")
	if code, _, errs := runImportPrdCLI(dir, "y.md"); code != 0 {
		t.Fatalf("code %d: %s", code, errs)
	}
	if !exists(dir, "prds/backlog/.gitkeep") {
		t.Error("backlog/.gitkeep missing")
	}
}
