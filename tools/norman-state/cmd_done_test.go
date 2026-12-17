package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const doneHeader = "| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n"

// doneRepo makes a committed repo holding the given prds-relative files.
// done/ is deliberately absent, as in a fresh clone.
func doneRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := newRepo(t)
	for _, f := range []string{"TASKS.md", "backlog/prd-a.md", "backlog/prd-b.md", "backlog/prd-d.md", "active/prd-c.md", "active/prd-d.md"} {
		git(t, dir, "rm", "-q", "-f", filepath.Join("prds", f))
	}
	for name, body := range files {
		p := filepath.Join(dir, "prds", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "fixture")
	return dir
}

func readFile(t *testing.T, dir, rel string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "prds", filepath.FromSlash(rel)))
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

type snapshot struct {
	files  map[string]string
	status string
}

func snap(t *testing.T, dir string) snapshot {
	t.Helper()
	s := snapshot{files: map[string]string{}, status: git(t, dir, "status", "--porcelain", "-uall")}
	root := filepath.Join(dir, "prds")
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			s.files[rel+"/"] = ""
			return nil
		}
		b, _ := os.ReadFile(p)
		s.files[rel] = string(b)
		return nil
	})
	return s
}

func (a snapshot) equal(b snapshot) bool {
	if a.status != b.status || len(a.files) != len(b.files) {
		return false
	}
	for k, v := range a.files {
		if w, ok := b.files[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func runDoneCmd(t *testing.T, dir string, extra ...string) (int, doneResult, string) {
	t.Helper()
	args := append([]string{"done", "--dir", dir, "--date", "2026-05-05"}, extra...)
	code, out, errs := runCmd(args...)
	var res doneResult
	if code == 0 {
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("output %q: %v", out, err)
		}
	}
	return code, res, errs
}

const sharedTasks = "# Tasks\n\n## Phase 1: One\n\n" + doneHeader +
	"| 1.1 | a | [prd-x.md](active/prd-x.md) | ACTIVE | Started 2026-05-01 |\n" +
	"| 1.2 | b \\| pipe | [prd-x.md](active/prd-x.md) | TODO | |\n" +
	"| 1.3 | c | [prd-y.md](active/prd-y.md) | DONE (2026-05-02) | old |\n" +
	"\n## Phase 2: Two\n\n" + doneHeader +
	"| 2.1 | d | [prd-y.md](active/prd-y.md) | ACTIVE | |\n"

func sharedRepo(t *testing.T) string {
	return doneRepo(t, map[string]string{"TASKS.md": sharedTasks, "active/prd-x.md": "x\n", "active/prd-y.md": "y\n"})
}

func TestDoneSharedPRDStaysOpen(t *testing.T) {
	requireGit(t)
	dir := sharedRepo(t)
	code, res, errs := runDoneCmd(t, dir, "1.1", "--note", "did a | b")
	if code != 0 {
		t.Fatal(errs)
	}
	if res.ID != "1.1" || res.Status != "DONE (2026-05-05)" || res.PRDMoved || res.Collapsed || res.Phase != 1 || res.PRDPath != "active/prd-x.md" {
		t.Errorf("result %+v", res)
	}
	tasks, _ := readFile(t, dir, "TASKS.md")
	if !strings.Contains(tasks, "| 1.1 | a | [prd-x.md](active/prd-x.md) | DONE (2026-05-05) | did a \\| b |") {
		t.Errorf("tasks:\n%s", tasks)
	}
	if !exists(dir, "prds/active/prd-x.md") || exists(dir, "prds/done") {
		t.Error("PRD must stay in active/")
	}
	prog, _ := readFile(t, dir, "progress.md")
	if prog != "\n## 2026-05-05 — 1.1 a — DONE\n\n- did a | b\n" {
		t.Errorf("progress %q", prog)
	}
}

func TestDoneMovesPRDAndRewritesLinks(t *testing.T) {
	requireGit(t)
	dir := sharedRepo(t)
	// 2.1 is the last open row linking prd-y; DONE row 1.3 links it too.
	code, res, errs := runDoneCmd(t, dir, "--note", "ok", "2.1", "--pattern", "p one", "--pattern", "p two")
	if code != 0 {
		t.Fatal(errs)
	}
	if !res.PRDMoved || res.PRDPath != "done/prd-y.md" || !res.Collapsed || res.Phase != 2 {
		t.Errorf("result %+v", res)
	}
	if exists(dir, "prds/active/prd-y.md") || !exists(dir, "prds/done/prd-y.md") {
		t.Error("PRD not moved")
	}
	tasks, _ := readFile(t, dir, "TASKS.md")
	if strings.Contains(tasks, "active/prd-y.md") {
		t.Errorf("stale link:\n%s", tasks)
	}
	if !strings.Contains(tasks, "| 1.3 | c | [prd-y.md](done/prd-y.md) |") {
		t.Errorf("row 1.3 link not rewritten:\n%s", tasks)
	}
	if !strings.Contains(tasks, "## Phase 2: Two — 1 task completed 2026-05-05 (see [TASKS-archive.md](TASKS-archive.md))") {
		t.Errorf("no singular collapsed heading:\n%s", tasks)
	}
	if _, err := ParseTasks([]byte(tasks)); err != nil {
		t.Fatal(err)
	}
	arch, ok := readFile(t, dir, "TASKS-archive.md")
	if !ok || !strings.HasPrefix(arch, "# Tasks Archive") || !strings.Contains(arch, "| 2.1 | d | [prd-y.md](done/prd-y.md) | DONE (2026-05-05) | ok |") {
		t.Errorf("archive %q", arch)
	}
	prog, _ := readFile(t, dir, "progress.md")
	if prog != "\n## 2026-05-05 — 2.1 d — DONE\n\n- ok\n- PATTERN: p one\n- PATTERN: p two\n" {
		t.Errorf("progress %q", prog)
	}
	if st := git(t, dir, "status", "--porcelain"); !strings.Contains(st, "R  prds/active/prd-y.md -> prds/done/prd-y.md") {
		t.Errorf("git status %q", st)
	}
}

func TestDonePhaseCollapseAppendsToArchive(t *testing.T) {
	requireGit(t)
	tasks := "# Tasks\n\n## Phase 1: One\n\n" + doneHeader +
		"| 1.1 | a | [prd-x.md](done/prd-x.md) | DONE (2026-05-07) | n |\n" +
		"| 1.2 | b | none | ACTIVE | |\n\n## Phase 2: Two\n\n" + doneHeader + "| 2.1 | z | none | TODO | |\n"
	arch := "# Tasks Archive\n\n## Phase 0: Old\n\n" + doneHeader + "| 0.1 | o | none | DONE (2026-01-01) | |\n"
	dir := doneRepo(t, map[string]string{"TASKS.md": tasks, "TASKS-archive.md": arch, "progress.md": "# Progress"})
	code, res, errs := runDoneCmd(t, dir, "1.2", "--note", "n2")
	if code != 0 {
		t.Fatal(errs)
	}
	if !res.Collapsed || res.PRDMoved {
		t.Errorf("%+v", res)
	}
	gotTasks, _ := readFile(t, dir, "TASKS.md")
	// Heading date is the latest row date, not --date... both are 2026-05-0x; the max is 2026-05-07.
	if !strings.Contains(gotTasks, "## Phase 1: One — 2 tasks completed 2026-05-07 (") || !strings.Contains(gotTasks, "## Phase 2: Two") {
		t.Errorf("tasks:\n%s", gotTasks)
	}
	gotArch, _ := readFile(t, dir, "TASKS-archive.md")
	if !strings.HasPrefix(gotArch, arch) || !strings.Contains(gotArch, "## Phase 1: One") || !strings.Contains(gotArch, "| 1.2 | b | none | DONE (2026-05-05) | n2 |") {
		t.Errorf("archive:\n%s", gotArch)
	}
	prog, _ := readFile(t, dir, "progress.md")
	if prog != "# Progress\n\n## 2026-05-05 — 1.2 b — DONE\n\n- n2\n" {
		t.Errorf("progress %q", prog)
	}
}

func TestDoneRefusals(t *testing.T) {
	requireGit(t)
	dir := sharedRepo(t)
	run := func(args ...string) int {
		c, _, _ := runCmd(append([]string{"done", "--dir", dir}, args...)...)
		return c
	}
	before := snap(t, dir)
	for name, tc := range map[string]struct {
		args []string
		want int
	}{
		"already DONE": {[]string{"1.3", "--note", "x"}, 1},
		"unknown id":   {[]string{"9.9", "--note", "x"}, 1},
		"no note":      {[]string{"1.1"}, 2},
		"blank note":   {[]string{"1.1", "--note", "  "}, 2},
		"multi note":   {[]string{"1.1", "--note", "a\nb"}, 2},
		"empty pat":    {[]string{"1.1", "--note", "x", "--pattern", ""}, 2},
		"multi pat":    {[]string{"1.1", "--note", "x", "--pattern", "a\nb"}, 2},
		"bad date":     {[]string{"1.1", "--note", "x", "--date", "x"}, 2},
	} {
		if got := run(tc.args...); got != tc.want {
			t.Errorf("%s: exit %d, want %d", name, got, tc.want)
		}
	}
	if !snap(t, dir).equal(before) {
		t.Error("refusals changed files")
	}
	if c, _, _ := runCmd("done", "--dir", t.TempDir(), "1.1", "--note", "x"); c != 1 {
		t.Errorf("outside git: exit %d", c)
	}
}

func TestDoneAllowsBlockedAndPartial(t *testing.T) {
	requireGit(t)
	tasks := "# Tasks\n\n## Phase 1: One\n\n" + doneHeader +
		"| 1.1 | a | none | BLOCKED | stuck; needs: 1.2 |\n| 1.2 | b | none | PARTIAL | |\n| 1.3 | c | none | TODO | |\n"
	dir := doneRepo(t, map[string]string{"TASKS.md": tasks})
	for _, id := range []string{"1.1", "1.2", "1.3"} {
		if c, _, errs := runDoneCmd(t, dir, id, "--note", "n"); c != 0 {
			t.Fatalf("%s: %s", id, errs)
		}
	}
	got, _ := readFile(t, dir, "TASKS.md")
	if strings.Contains(got, "needs:") || !strings.Contains(got, "1 tasks completed") && !strings.Contains(got, "3 tasks completed") {
		t.Errorf("tasks:\n%s", got)
	}
}

// failNthRename makes the nth WriteFileAtomic rename fail.
func failNthRename(t *testing.T, n int) {
	t.Helper()
	orig := renameFile
	calls := 0
	renameFile = func(r *os.Root, from, to string) error {
		calls++
		if calls == n {
			return errors.New("injected rename failure")
		}
		return orig(r, from, to)
	}
	t.Cleanup(func() { renameFile = orig })
}

func TestDoneRollsBackOnEachWriteFailure(t *testing.T) {
	requireGit(t)
	cases := []struct {
		name   string
		inject func(t *testing.T)
		id     string
	}{
		{"archive write", func(t *testing.T) { failNthRename(t, 1) }, "2.1"},
		{"tasks write", func(t *testing.T) { failNthRename(t, 2) }, "2.1"},
		{"progress write", func(t *testing.T) { failNthRename(t, 3) }, "2.1"},
		{"tasks write no collapse", func(t *testing.T) { failNthRename(t, 1) }, "1.1"},
		{"progress write no collapse", func(t *testing.T) { failNthRename(t, 2) }, "1.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := sharedRepo(t)
			before := snap(t, dir)
			tc.inject(t)
			if c, _, _ := runCmd("done", "--dir", dir, "--date", "2026-05-05", tc.id, "--note", "n"); c != 1 {
				t.Fatalf("exit %d, want 1", c)
			}
			if after := snap(t, dir); !after.equal(before) {
				t.Errorf("state changed:\n before %+v\n after  %+v", before, after)
			}
			if !exists(dir, "prds/active/prd-y.md") || exists(dir, "prds/done") {
				t.Error("PRD not back in active/ or done/ left behind")
			}
		})
	}
}

func TestDoneRollbackRestoresExistingArchive(t *testing.T) {
	requireGit(t)
	tasks := "# Tasks\n\n## Phase 1: One\n\n" + doneHeader + "| 1.1 | a | none | ACTIVE | |\n"
	arch := "# Tasks Archive\n"
	dir := doneRepo(t, map[string]string{"TASKS.md": tasks, "TASKS-archive.md": arch, "progress.md": "keep\n"})
	failNthRename(t, 3)
	failsUnchanged(t, dir, "1.1")
}

func TestDoneUntrackedPRDFailsCleanly(t *testing.T) {
	requireGit(t)
	dir := sharedRepo(t)
	git(t, dir, "rm", "-q", "--cached", "prds/active/prd-y.md")
	failsUnchanged(t, dir, "2.1")
}

func TestDoneRefusesExistingDestination(t *testing.T) {
	requireGit(t)
	dir := doneRepo(t, map[string]string{
		"TASKS.md":    "# Tasks\n\n## Phase 1: One\n\n" + doneHeader + "| 1.1 | a | [p.md](active/p.md) | ACTIVE | |\n",
		"active/p.md": "a\n",
		"done/p.md":   "b\n",
	})
	failsUnchanged(t, dir, "1.1")
}

func TestDoneAbortsWhenArchiveHoldsPhase(t *testing.T) {
	requireGit(t)
	tasks := "# Tasks\n\n## Phase 1: One\n\n" + doneHeader + "| 1.1 | a | none | ACTIVE | |\n"
	arch := "# Tasks Archive\n\n## Phase 1: Old\n\n" + doneHeader + "| 1.1 | o | none | DONE (2026-01-01) | |\n"
	dir := doneRepo(t, map[string]string{"TASKS.md": tasks, "TASKS-archive.md": arch})
	before := snap(t, dir)
	if c, _, errs := runCmd("done", "--dir", dir, "1.1", "--note", "n"); c != 1 || !strings.Contains(errs, "resolve it by hand") {
		t.Fatalf("exit %d: %s", c, errs)
	}
	if !snap(t, dir).equal(before) {
		t.Error("state changed")
	}
}

func TestStartThenDoneEndToEnd(t *testing.T) {
	requireGit(t)
	tasks := "# Tasks\n\n## Phase 1: Only\n\n" + doneHeader +
		"| 1.1 | build \\| thing | [prd-a.md](backlog/prd-a.md) | TODO | |\n"
	dir := doneRepo(t, map[string]string{"TASKS.md": tasks, "backlog/prd-a.md": "a\n", "active/keep.md": "k\n"})
	if c, _, errs := runCmd("start", "--dir", dir, "--date", "2026-05-04", "1.1"); c != 0 {
		t.Fatal(errs)
	}
	if !exists(dir, "prds/active/prd-a.md") {
		t.Fatal("not started")
	}
	code, res, errs := runDoneCmd(t, dir, "1.1", "--note", "shipped", "--pattern", "use the root")
	if code != 0 {
		t.Fatal(errs)
	}
	if !res.PRDMoved || !res.Collapsed || res.PRDPath != "done/prd-a.md" {
		t.Errorf("%+v", res)
	}
	gotTasks, _ := readFile(t, dir, "TASKS.md")
	if gotTasks != "# Tasks\n\n## Phase 1: Only — 1 task completed 2026-05-05 (see [TASKS-archive.md](TASKS-archive.md))\n" {
		t.Errorf("tasks %q", gotTasks)
	}
	arch, _ := readFile(t, dir, "TASKS-archive.md")
	if arch != "# Tasks Archive\n\n## Phase 1: Only\n\n"+doneHeader+"| 1.1 | build \\| thing | [prd-a.md](done/prd-a.md) | DONE (2026-05-05) | shipped |\n" {
		t.Errorf("archive %q", arch)
	}
	prog, _ := readFile(t, dir, "progress.md")
	if prog != "\n## 2026-05-05 — 1.1 build | thing — DONE\n\n- shipped\n- PATTERN: use the root\n" {
		t.Errorf("progress %q", prog)
	}
	if st := git(t, dir, "status", "--porcelain"); !strings.Contains(st, "R  prds/backlog/prd-a.md -> prds/done/prd-a.md") || strings.Contains(st, "??") && !strings.Contains(st, "?? prds/TASKS-archive.md") {
		t.Errorf("status %q", st)
	}
}

func TestDoneUndoesMoveWhenTasksChangeMidRun(t *testing.T) {
	requireGit(t)
	dir := sharedRepo(t)
	before := snap(t, dir)
	orig := gitMvFunc
	calls := 0
	gitMvFunc = func(root, from, to string) error {
		calls++
		if err := orig(root, from, to); err != nil {
			return err
		}
		if calls == 1 {
			p := filepath.Join(dir, "prds", "TASKS.md")
			b, _ := os.ReadFile(p)
			return os.WriteFile(p, append(b, "\nconcurrent edit\n"...), 0o600)
		}
		return nil
	}
	t.Cleanup(func() { gitMvFunc = orig })
	if c, _, errs := runCmd("done", "--dir", dir, "2.1", "--note", "n"); c != 1 || !strings.Contains(errs, "changed while") {
		t.Fatalf("exit %d: %s", c, errs)
	}
	after := snap(t, dir)
	after.files["TASKS.md"] = strings.TrimSuffix(after.files["TASKS.md"], "\nconcurrent edit\n")
	delete(before.files, "done/")
	delete(after.files, "done/")
	after.status = strings.ReplaceAll(after.status, "M prds/TASKS.md", "")
	if !after.equal(before) {
		t.Errorf("not restored:\n before %+v\n after %+v", before, after)
	}
}

// failsUnchanged runs done for id, expects exit 1, and checks nothing changed.
func failsUnchanged(t *testing.T, dir, id string) {
	t.Helper()
	before := snap(t, dir)
	if c, _, _ := runCmd("done", "--dir", dir, id, "--note", "n"); c != 1 {
		t.Fatalf("exit %d, want 1", c)
	}
	if !snap(t, dir).equal(before) {
		t.Error("state changed")
	}
}

func TestDoneRefusesMissingPRD(t *testing.T) {
	requireGit(t)
	dir := doneRepo(t, map[string]string{
		"TASKS.md": "# Tasks\n\n## Phase 1: One\n\n" + doneHeader + "| 1.1 | a | [p.md](active/p.md) | ACTIVE | |\n",
	})
	before := snap(t, dir)
	if c, _, errs := runCmd("done", "--dir", dir, "1.1", "--note", "n"); c != 1 || !strings.Contains(errs, "PRD active/p.md is missing") {
		t.Fatalf("exit %d: %s", c, errs)
	}
	if !snap(t, dir).equal(before) {
		t.Error("state changed")
	}
}

// collapseTasks finishes phase 1 with the last task, so done collapses the
// phase (writing the archive) and moves prd-x.md to done/.
const collapseTasks = "# Tasks\n\n## Phase 1: One\n\n" + doneHeader +
	"| 1.1 | a | [prd-x.md](active/prd-x.md) | DONE (2026-05-02) | |\n" +
	"| 1.2 | b | [prd-x.md](active/prd-x.md) | ACTIVE | |\n" +
	"\n## Phase 2: Two\n\n" + doneHeader + "| 2.1 | z | none | TODO | |\n"

func TestDoneArchiveChangedBeforeWritesIsPreserved(t *testing.T) {
	requireGit(t)
	const arch = "# Tasks Archive\n"
	tests := []struct {
		name    string
		archive map[string]string
		orig    string
		exists  bool
	}{
		{"archive absent then created", nil, "", false},
		{"archive present then edited", map[string]string{"TASKS-archive.md": arch}, arch, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{"TASKS.md": collapseTasks, "active/prd-x.md": "x\n", "progress.md": "# Progress\n"}
			for k, v := range tt.archive {
				files[k] = v
			}
			dir := doneRepo(t, files)
			before := snap(t, dir)
			concurrent := tt.orig + "\n## Phase 9: someone else\n"
			setTestHook(t, "done.before-checks", func() {
				writeConcurrent(t, dir, "TASKS-archive.md", concurrent)
			})
			if c, _, errs := runCmd("done", "--dir", dir, "1.2", "--note", "n"); c != 1 || !strings.Contains(errs, "TASKS-archive.md changed") {
				t.Fatalf("exit %d: %s", c, errs)
			}
			requireRolledBack(t, dir, before, "TASKS-archive.md", concurrent, tt.orig, tt.exists)
		})
	}
}

func TestDoneProgressChangedBeforeWriteRollsBackEverything(t *testing.T) {
	requireGit(t)
	const arch = "# Tasks Archive\n"
	for _, withArchive := range []bool{false, true} {
		name := "archive absent"
		files := map[string]string{"TASKS.md": collapseTasks, "active/prd-x.md": "x\n", "progress.md": "# Progress\n"}
		if withArchive {
			name = "archive present"
			files["TASKS-archive.md"] = arch
		}
		t.Run(name, func(t *testing.T) {
			dir := doneRepo(t, files)
			before := snap(t, dir)
			concurrent := "# Progress\n\nsomeone else's note\n"
			setTestHook(t, "done.before-progress-check", func() {
				if !exists(dir, "prds/done/prd-x.md") {
					t.Error("hook ran before the PRD move")
				}
				writeConcurrent(t, dir, "progress.md", concurrent)
			})
			if c, _, errs := runCmd("done", "--dir", dir, "1.2", "--note", "n"); c != 1 || !strings.Contains(errs, "progress.md changed") {
				t.Fatalf("exit %d: %s", c, errs)
			}
			requireRolledBack(t, dir, before, "progress.md", concurrent, "# Progress\n", true)
		})
	}
}
