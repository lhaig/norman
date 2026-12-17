package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const pruneTasks = `# Tasks

## Phase 1: Foundation

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 1.1 | One | [p.md](active/p.md) | DONE (2026-03-01) | |
| 1.2 | Two | [p.md](active/p.md) | DONE (2026-03-05) | needs: 1.1 |

## Phase 2: Mixed

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 2.1 | Three | [p.md](active/p.md) | DONE (2026-03-06) | |
| 2.2 | Four | [p.md](active/p.md) | PARTIAL | |

## Phase 3: Also done

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 3.1 | Five | [p.md](active/p.md) | DONE | |

## Phase 4: Already collapsed — 2 tasks completed 2026-01-02 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 5: Empty

No tasks yet.
`

const pruneArchive = `# Tasks Archive

## Phase 4: Already collapsed

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 4.1 | Old | [p.md](done/p.md) | DONE (2026-01-01) | |
| 4.2 | Old2 | [p.md](done/p.md) | DONE (2026-01-02) | |
`

func pruneFixedClock(t *testing.T) {
	t.Helper()
	old := pruneNow
	pruneNow = func() time.Time { return time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { pruneNow = old })
}

func readPrds(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "prds", name))
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

func TestPruneDryRunWritesNothing(t *testing.T) {
	pruneFixedClock(t)
	dir := maintRepo(t, map[string]string{"TASKS.md": pruneTasks, "TASKS-archive.md": pruneArchive})
	code, out, errOut := maintRun(t, "prune", "--dir", dir)
	if code != 0 || !strings.Contains(out, "would collapse: Phase 1: Foundation (2 tasks, completed 2026-03-05)") ||
		!strings.Contains(out, "Phase 3: Also done (1 tasks, completed 2026-12-17)") || strings.Contains(out, "Phase 2") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	if readPrds(t, dir, "TASKS.md") != pruneTasks || readPrds(t, dir, "TASKS-archive.md") != pruneArchive {
		t.Error("dry run wrote files")
	}
	_, jout, _ := maintRun(t, "prune", "--dir", dir, "--json")
	var res pruneResult
	if err := json.Unmarshal([]byte(jout), &res); err != nil || res.Applied || len(res.Phases) != 2 || len(res.Collapsed) != 0 || strings.Contains(jout, "null") {
		t.Errorf("json %q err %v", jout, err)
	}
}

func TestPruneApply(t *testing.T) {
	pruneFixedClock(t)
	dir := maintRepo(t, map[string]string{"TASKS.md": pruneTasks, "TASKS-archive.md": pruneArchive})
	code, _, errOut := maintRun(t, "prune", "--dir", dir, "--apply", "--phase", "1")
	if code != 0 {
		t.Fatal(errOut)
	}
	wantTasks := strings.Replace(pruneTasks, `## Phase 1: Foundation

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 1.1 | One | [p.md](active/p.md) | DONE (2026-03-01) | |
| 1.2 | Two | [p.md](active/p.md) | DONE (2026-03-05) | needs: 1.1 |
`, "## Phase 1: Foundation — 2 tasks completed 2026-03-05 (see [TASKS-archive.md](TASKS-archive.md))\n", 1)
	if got := readPrds(t, dir, "TASKS.md"); got != wantTasks {
		t.Errorf("TASKS.md:\n%s\nwant:\n%s", got, wantTasks)
	}
	wantArchive := pruneArchive + `
## Phase 1: Foundation

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 1.1 | One | [p.md](active/p.md) | DONE (2026-03-01) | |
| 1.2 | Two | [p.md](active/p.md) | DONE (2026-03-05) | needs: 1.1 |
`
	if got := readPrds(t, dir, "TASKS-archive.md"); got != wantArchive {
		t.Errorf("archive:\n%s\nwant:\n%s", got, wantArchive)
	}
	tf, err := LoadTasks(openRoot(t, filepath.Join(dir, "prds")), "TASKS.md")
	if err != nil {
		t.Fatal(err)
	}
	p := tf.phaseByNumber(1)
	if !p.Collapsed || p.CollapsedCount != 2 || p.CollapsedDate != "2026-03-05" || p.Name != "Foundation" {
		t.Errorf("phase 1 = %+v", p)
	}
	// Phase 2 (mixed) and phase 5 (no rows) are untouched; phase 3 not named.
	if tf.phaseByNumber(2).Collapsed || tf.phaseByNumber(3).Collapsed || tf.phaseByNumber(5).Collapsed {
		t.Error("unselected phase collapsed")
	}
}

func TestPruneApplyAllCreatesArchive(t *testing.T) {
	pruneFixedClock(t)
	dir := maintRepo(t, map[string]string{"TASKS.md": pruneTasks})
	_, jout, errOut := maintRun(t, "prune", "--dir", dir, "--apply", "--json")
	var res pruneResult
	if err := json.Unmarshal([]byte(jout), &res); err != nil || !res.Applied || len(res.Collapsed) != 2 {
		t.Fatalf("json %q err %v stderr %q", jout, err, errOut)
	}
	arch := readPrds(t, dir, "TASKS-archive.md")
	if !strings.HasPrefix(arch, "# Tasks Archive\n\n## Phase 1: Foundation\n") || !strings.Contains(arch, "\n\n## Phase 3: Also done\n") {
		t.Errorf("archive:\n%s", arch)
	}
	tf, err := LoadTasks(openRoot(t, filepath.Join(dir, "prds")), "TASKS.md")
	if err != nil {
		t.Fatal(err)
	}
	if p := tf.phaseByNumber(3); !p.Collapsed || p.CollapsedDate != "2026-12-17" || p.CollapsedCount != 1 {
		t.Errorf("phase 3 = %+v", p)
	}
	af, err := LoadTasks(openRoot(t, filepath.Join(dir, "prds")), "TASKS-archive.md")
	if err != nil || af.Row("1.2") == nil || af.Row("3.1") == nil {
		t.Errorf("archive rows missing: %v", err)
	}
	// Idempotent: nothing left to do.
	code, out, _ := maintRun(t, "prune", "--dir", dir, "--apply")
	if code != 0 || !strings.Contains(out, "no fully-DONE phases") {
		t.Errorf("second run code %d out %q", code, out)
	}
}

func TestPruneRefusals(t *testing.T) {
	pruneFixedClock(t)
	tests := []struct {
		name    string
		files   map[string]string
		args    []string
		code    int
		wantErr string
		wantOut string
	}{
		{"mixed phase", map[string]string{"TASKS.md": pruneTasks}, []string{"--apply", "--phase", "2"}, 1, "phase 2 is not eligible", ""},
		{"collapsed phase", map[string]string{"TASKS.md": pruneTasks}, []string{"--apply", "--phase", "4"}, 1, "phase 4 is not eligible", ""},
		{"unknown phase", map[string]string{"TASKS.md": pruneTasks}, []string{"--phase", "9"}, 1, "phase 9 is not eligible", ""},
		{"valid plus invalid writes nothing", map[string]string{"TASKS.md": pruneTasks}, []string{"--apply", "--phase", "1,2"}, 1, "phase 2", ""},
		{"bad phase flag", map[string]string{"TASKS.md": pruneTasks}, []string{"--phase", "x"}, 2, "invalid phase", ""},
		{"archive already holds phase", map[string]string{"TASKS.md": pruneTasks, "TASKS-archive.md": pruneArchive + "\n## Phase 3: Also done\n"}, []string{"--apply"}, 1, "already holds phase 3", ""},
		{"no TASKS.md", map[string]string{}, nil, 1, "TASKS.md", ""},
		{"nothing eligible", map[string]string{"TASKS.md": "# Tasks\n\n## Phase 1: A\n\n| # | Task | PRD | Status | Notes |\n|---|---|---|---|---|\n| 1.1 | x | [p](p) | TODO | |\n"}, nil, 0, "", "no fully-DONE phases"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := maintRepo(t, tt.files)
			code, out, errOut := maintRun(t, "prune", append([]string{"--dir", dir}, tt.args...)...)
			if code != tt.code || !strings.Contains(errOut, tt.wantErr) || !strings.Contains(out, tt.wantOut) {
				t.Fatalf("code %d out %q err %q", code, out, errOut)
			}
			for name, body := range tt.files {
				if got := readPrds(t, dir, name); got != body {
					t.Errorf("%s changed", name)
				}
			}
			if _, ok := tt.files["TASKS-archive.md"]; !ok && readPrds(t, dir, "TASKS-archive.md") != "<missing>" {
				t.Error("archive created despite refusal")
			}
		})
	}
}

func TestPruneRestoresArchiveWhenTasksWriteFails(t *testing.T) {
	pruneFixedClock(t)
	for _, existed := range []bool{true, false} {
		files := map[string]string{"TASKS.md": pruneTasks}
		if existed {
			files["TASKS-archive.md"] = pruneArchive
		}
		dir := maintRepo(t, files)
		calls := 0
		old := renameFile
		renameFile = func(r *os.Root, a, b string) error {
			calls++
			if calls == 2 { // the TASKS.md rename
				return errors.New("injected")
			}
			return old(r, a, b)
		}
		code, _, errOut := maintRun(t, "prune", "--dir", dir, "--apply")
		renameFile = old
		if code != 1 || !strings.Contains(errOut, "injected") {
			t.Fatalf("existed=%v: code %d err %q", existed, code, errOut)
		}
		if readPrds(t, dir, "TASKS.md") != pruneTasks {
			t.Error("TASKS.md changed")
		}
		want := "<missing>"
		if existed {
			want = pruneArchive
		}
		if got := readPrds(t, dir, "TASKS-archive.md"); got != want {
			t.Errorf("existed=%v: archive = %q, want %q", existed, got, want)
		}
	}
}

func TestCollapsePhaseLastPhaseNoFinalNewline(t *testing.T) {
	src := "## Phase 1: A\n\n| # | Task | PRD | Status | Notes |\n|---|---|---|---|---|\n| 1.1 | x | [p](p) | DONE (2026-02-02) | |"
	tf, _ := ParseTasks([]byte(src))
	af, _ := ParseTasks(nil)
	if err := CollapsePhase(tf, af, 1, "2026-09-09"); err != nil {
		t.Fatal(err)
	}
	want := "## Phase 1: A — 1 task completed 2026-02-02 (see [TASKS-archive.md](TASKS-archive.md))"
	if string(tf.Bytes()) != want {
		t.Errorf("tasks %q", tf.Bytes())
	}
	if again, err := ParseTasks(tf.Bytes()); err != nil || !again.Phases[0].Collapsed || again.Phases[0].CollapsedCount != 1 {
		t.Errorf("singular heading does not parse back as collapsed: %v", err)
	}
	if !strings.HasSuffix(string(af.Bytes()), "| 1.1 | x | [p](p) | DONE (2026-02-02) | |\n") {
		t.Errorf("archive %q", af.Bytes())
	}
}

func TestPruneArchiveAppearingDuringRunIsPreserved(t *testing.T) {
	pruneFixedClock(t)
	dir := maintRepo(t, map[string]string{"TASKS.md": pruneTasks})
	before := snap(t, dir)
	concurrent := "# Tasks Archive\n\n## Phase 9: someone else\n"
	setTestHook(t, "prune.before-recheck", func() {
		writeConcurrent(t, dir, "TASKS-archive.md", concurrent)
	})
	code, _, errOut := maintRun(t, "prune", "--dir", dir, "--apply")
	if code != 1 || !strings.Contains(errOut, "TASKS-archive.md changed") {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	requireRolledBack(t, dir, before, "TASKS-archive.md", concurrent, "", false)
}
