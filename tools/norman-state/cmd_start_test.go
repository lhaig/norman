package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureTasks = `# Tasks

## Phase 1: Demo

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 1.1 | one | [prd-a.md](backlog/prd-a.md) | TODO | |
| 1.2 | two | [prd-a.md](backlog/prd-a.md) | TODO | needs: 1.1 |
| 1.3 | three | [prd-b.md](backlog/prd-b.md) | TODO | |
| 1.4 | four | [prd-c.md](active/prd-c.md) | TODO | |
| 1.5 | five | [prd-c.md](active/prd-c.md) | DONE (2026-01-02) | |
| 1.6 | six | [prd-c.md](active/prd-c.md) | ACTIVE | Started 2026-01-03 |
| 1.7 | seven | [prd-b.md](backlog/prd-b.md) | BLOCKED | Started 2026-01-01; needs: 1.3 |
| 1.8 | eight | [prd-d.md](backlog/prd-d.md) | TODO | |
| 1.9 | nine | none | TODO | |
`

// newRepo creates a git repository in a temp dir with prds/TASKS.md and a
// few PRD files, all committed. The host git config is ignored.
func newRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
	dir := t.TempDir()
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	files := map[string]string{
		"prds/TASKS.md":         fixtureTasks,
		"prds/backlog/prd-a.md": "a\n",
		"prds/backlog/prd-b.md": "b\n",
		"prds/backlog/prd-d.md": "d\n",
		"prds/active/prd-c.md":  "c\n",
		"prds/active/prd-d.md":  "already here\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "init", "-q")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func readTasks(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "prds", "TASKS.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(dir, rel string) bool {
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

func TestStartMovesPRDAndUpdatesSharedLinks(t *testing.T) {
	dir := newRepo(t)
	head := git(t, dir, "rev-parse", "HEAD")
	code, out, errs := runCmd("start", "--dir", dir, "--date", "2026-03-04", "1.2")
	if code != 0 {
		t.Fatalf("code %d: %s", code, errs)
	}
	var res stateResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	want := stateResult{ID: "1.2", Status: "ACTIVE", PRDMoved: true, PRDPath: "active/prd-a.md"}
	if res != want {
		t.Errorf("result = %+v, want %+v", res, want)
	}
	if strings.Count(out, "\n") != 1 {
		t.Errorf("want one line of output, got %q", out)
	}
	if exists(dir, "prds/backlog/prd-a.md") || !exists(dir, "prds/active/prd-a.md") {
		t.Error("PRD was not moved")
	}
	got := readTasks(t, dir)
	want2 := strings.NewReplacer(
		"| 1.1 | one | [prd-a.md](backlog/prd-a.md)", "| 1.1 | one | [prd-a.md](active/prd-a.md)",
		"| 1.2 | two | [prd-a.md](backlog/prd-a.md) | TODO | needs: 1.1 |", "| 1.2 | two | [prd-a.md](active/prd-a.md) | ACTIVE | Started 2026-03-04; needs: 1.1 |",
	).Replace(fixtureTasks)
	// A rewritten row is re-rendered in canonical spacing (empty notes -> two spaces).
	want2 = strings.Replace(want2, "| 1.1 | one | [prd-a.md](active/prd-a.md) | TODO | |", "| 1.1 | one | [prd-a.md](active/prd-a.md) | TODO |  |", 1)
	if got != want2 {
		t.Errorf("TASKS.md =\n%s\nwant\n%s", got, want2)
	}
	if strings.Contains(got, "backlog/prd-a.md") {
		t.Error("a link to the moved PRD was left behind")
	}
	if git(t, dir, "rev-parse", "HEAD") != head {
		t.Error("HEAD changed; command must not commit")
	}
	if st := git(t, dir, "status", "--porcelain"); !strings.Contains(st, "R  prds/backlog/prd-a.md -> prds/active/prd-a.md") {
		t.Errorf("index does not show the rename:\n%s", st)
	}
}

func TestStartVariants(t *testing.T) {
	tests := []struct {
		id        string
		wantNotes string
		wantMoved bool
		wantPath  string
	}{
		{"1.4", "| 1.4 | four | [prd-c.md](active/prd-c.md) | ACTIVE | Started 2026-03-04 |", false, "active/prd-c.md"},
		{"1.7", "| 1.7 | seven | [prd-b.md](active/prd-b.md) | ACTIVE | Started 2026-03-04; needs: 1.3 |", true, "active/prd-b.md"},
		{"1.9", "| 1.9 | nine | none | ACTIVE | Started 2026-03-04 |", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			dir := newRepo(t)
			sub := filepath.Join(dir, "prds", "backlog") // --dir inside a subdirectory
			code, out, errs := runCmd("start", "--dir", sub, "--date", "2026-03-04", tt.id)
			if code != 0 {
				t.Fatalf("code %d: %s", code, errs)
			}
			var res stateResult
			if err := json.Unmarshal([]byte(out), &res); err != nil {
				t.Fatal(err)
			}
			if res.PRDMoved != tt.wantMoved || res.PRDPath != tt.wantPath || res.Status != "ACTIVE" {
				t.Errorf("result = %+v", res)
			}
			if !strings.Contains(readTasks(t, dir), tt.wantNotes+"\n") {
				t.Errorf("row missing; TASKS.md:\n%s", readTasks(t, dir))
			}
			if tt.id == "1.7" && strings.Contains(readTasks(t, dir), "backlog/prd-b.md") {
				t.Error("1.3 link to prd-b.md not rewritten")
			}
		})
	}
}

func TestStartNotes(t *testing.T) {
	tests := []struct{ notes, want string }{
		{"", "Started D"},
		{"needs: 1.1", "Started D; needs: 1.1"},
		{"Started 2026-01-01", "Started D"},
		{"Started 2026-01-01; needs: 1.1", "Started D; needs: 1.1"},
		{"Started 2026-01-01;needs: 1.1", "Started D; needs: 1.1"},
		{"waiting on review", "Started D; waiting on review"},
	}
	for _, tt := range tests {
		if got := startNotes(tt.notes, "D"); got != tt.want {
			t.Errorf("startNotes(%q) = %q, want %q", tt.notes, got, tt.want)
		}
	}
}

func TestStartRefusalsChangeNothing(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"active row", []string{"1.6"}},
		{"done row", []string{"1.5"}},
		{"missing id", []string{"9.9"}},
		{"target exists in active", []string{"1.8"}},
		{"bad date", []string{"--date", "yesterday", "1.1"}},
		{"no id", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := newRepo(t)
			before, status := readTasks(t, dir), git(t, dir, "status", "--porcelain")
			code, out, _ := runCmd(append([]string{"start", "--dir", dir}, tt.args...)...)
			if code == 0 {
				t.Fatal("want non-zero exit")
			}
			if out != "" {
				t.Errorf("stdout = %q", out)
			}
			if readTasks(t, dir) != before {
				t.Error("TASKS.md changed")
			}
			if git(t, dir, "status", "--porcelain") != status {
				t.Error("git status changed")
			}
		})
	}
}

func TestStartRefusesOutsideRepoOrWithoutPrds(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	plain := t.TempDir()
	if code, _, _ := runCmd("start", "--dir", plain, "1.1"); code != 1 {
		t.Errorf("outside repo: code %d, want 1", code)
	}
	noPrds := t.TempDir()
	git(t, noPrds, "init", "-q")
	if code, _, errs := runCmd("start", "--dir", noPrds, "1.1"); code != 1 || !strings.Contains(errs, "prds/") {
		t.Errorf("no prds: code %d, stderr %q", code, errs)
	}
}

func TestStartLinkOutsideBacklogRejected(t *testing.T) {
	dir := newRepo(t)
	p := filepath.Join(dir, "prds", "TASKS.md")
	body := strings.Replace(fixtureTasks, "backlog/prd-d.md", "backlog/sub/../../../x.md", 1)
	body = strings.Replace(body, "| 1.9 | nine | none |", "| 1.9 | nine | [x](backlog/sub/x.md) |", 1)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	before := readTasks(t, dir)
	if code, _, _ := runCmd("start", "--dir", dir, "1.9"); code != 1 {
		t.Errorf("nested backlog link: code %d, want 1", code)
	}
	if readTasks(t, dir) != before {
		t.Error("TASKS.md changed")
	}
}

func TestStartWriteFailureMovesPRDBack(t *testing.T) {
	dir := newRepo(t)
	before, status := readTasks(t, dir), git(t, dir, "status", "--porcelain")
	orig := renameFile
	renameFile = func(*os.Root, string, string) error { return errors.New("injected") }
	t.Cleanup(func() { renameFile = orig })

	code, _, errs := runCmd("start", "--dir", dir, "1.1")
	if code != 1 || !strings.Contains(errs, "injected") {
		t.Fatalf("code %d stderr %q", code, errs)
	}
	if !exists(dir, "prds/backlog/prd-a.md") || exists(dir, "prds/active/prd-a.md") {
		t.Error("PRD was not moved back")
	}
	if readTasks(t, dir) != before {
		t.Error("TASKS.md changed")
	}
	if got := git(t, dir, "status", "--porcelain"); got != status {
		t.Errorf("git status = %q, want %q", got, status)
	}
	entries, _ := filepath.Glob(filepath.Join(dir, "prds", ".TASKS.md.tmp-*"))
	if len(entries) != 0 {
		t.Errorf("temp files left: %v", entries)
	}
}

func TestStartConcurrentTasksChangePreserved(t *testing.T) {
	dir := newRepo(t)
	path := filepath.Join(dir, "prds", "TASKS.md")
	before := readTasks(t, dir)
	concurrent := before + "\n<!-- edited by someone else -->\n"
	orig := renameFile
	// TASKS.md changes after the PRD move and before the write lands.
	renameFile = func(*os.Root, string, string) error {
		if err := os.WriteFile(path, []byte(concurrent), 0o600); err != nil {
			t.Error(err)
		}
		return errors.New("write lost the race")
	}
	t.Cleanup(func() { renameFile = orig })

	code, _, errs := runCmd("start", "--dir", dir, "1.1")
	if code != 1 {
		t.Fatalf("code %d stderr %q", code, errs)
	}
	if !exists(dir, "prds/backlog/prd-a.md") || exists(dir, "prds/active/prd-a.md") {
		t.Error("PRD was not moved back to backlog/")
	}
	if got := readTasks(t, dir); got != concurrent {
		t.Errorf("concurrent change not preserved:\n%s", got)
	}
}

func TestStartRealTasksSharedPRD(t *testing.T) {
	// The real TASKS.md links one PRD from many rows; all must be rewritten
	// and rows for other PRDs must stay byte for byte.
	raw, err := os.ReadFile("testdata/real-tasks.md")
	if err != nil {
		t.Fatal(err)
	}
	dir := newRepo(t)
	body := strings.ReplaceAll(string(raw), "](active/prd-lean-context.md)", "](backlog/prd-lean-context.md)")
	if err := os.WriteFile(filepath.Join(dir, "prds", "TASKS.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "prds", "backlog", "prd-lean-context.md"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	f, err := ParseTasks([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(f.RowsLinking("backlog/prd-lean-context.md")); n < 10 {
		t.Fatalf("fixture has only %d sharing rows", n)
	}
	if code, _, errs := runCmd("start", "--dir", dir, "--date", "2026-03-04", "2.2"); code != 0 {
		t.Fatalf("code %d: %s", code, errs)
	}
	got := readTasks(t, dir)
	if strings.Contains(got, "backlog/prd-lean-context.md") {
		t.Error("a sharing row still links backlog/")
	}
	gl, wl := strings.Split(got, "\n"), strings.Split(strings.ReplaceAll(body, "](backlog/prd-lean-context.md)", "](active/prd-lean-context.md)"), "\n")
	diff := 0
	for i := range wl {
		if gl[i] != wl[i] {
			diff++
		}
	}
	if diff != 1 {
		t.Errorf("%d lines differ beyond the link rewrite, want exactly 1 (row 2.2)", diff)
	}
}

// A fresh clone has no prds/active/ (git does not track empty directories).
func TestStartCreatesMissingActiveDir(t *testing.T) {
	requireGit(t)
	tasks := "# Tasks\n\n## Phase 1: One\n\n" + doneHeader + "| 1.1 | a | [p.md](backlog/p.md) | TODO | |\n"
	t.Run("moves the PRD", func(t *testing.T) {
		dir := doneRepo(t, map[string]string{"TASKS.md": tasks, "backlog/p.md": "p\n"})
		if exists(dir, "prds/active") {
			t.Fatal("fixture should have no active/")
		}
		if code, _, errs := runCmd("start", "--dir", dir, "1.1"); code != 0 {
			t.Fatalf("code %d: %s", code, errs)
		}
		if !exists(dir, "prds/active/p.md") {
			t.Error("PRD not in active/")
		}
	})
	t.Run("removes the dir it created on failure", func(t *testing.T) {
		dir := doneRepo(t, map[string]string{"TASKS.md": tasks, "backlog/p.md": "p\n"})
		orig := renameFile
		renameFile = func(*os.Root, string, string) error { return errors.New("injected") }
		t.Cleanup(func() { renameFile = orig })
		if code, _, _ := runCmd("start", "--dir", dir, "1.1"); code != 1 {
			t.Fatalf("code %d, want 1", code)
		}
		if exists(dir, "prds/active") || !exists(dir, "prds/backlog/p.md") {
			t.Error("rollback left active/ behind or did not restore the PRD")
		}
	})
}
