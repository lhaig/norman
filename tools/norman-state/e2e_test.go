package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestE2EAddPhaseToCollapse drives a fixture prds/ through add-phase, start,
// done (up to a collapse) and next, and compares the files to golden files.
func TestE2EAddPhaseToCollapse(t *testing.T) {
	requireGit(t)
	dir := doneRepo(t, map[string]string{"backlog/prd-e2e.md": "# e2e\n"})

	step := func(args ...string) string {
		t.Helper()
		code, out, errs := runCmd(args...)
		if code != 0 {
			t.Fatalf("%v: code=%d stderr=%q", args, code, errs)
		}
		return out
	}
	phase := func(input string) {
		t.Helper()
		if code, _, errs := runAddPhaseCLI(dir, input); code != 0 {
			t.Fatalf("add-phase: code=%d stderr=%q", code, errs)
		}
	}
	prd := func(folder string) bool { return exists(dir, "prds/"+folder+"/prd-e2e.md") }
	done := func(id, note string, extra ...string) doneResult {
		t.Helper()
		args := append([]string{"done", "--dir", dir, "--date", "2026-06-02", "--note", note}, extra...)
		var res doneResult
		if err := json.Unmarshal([]byte(step(append(args, id)...)), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}

	phase(`{"name":"Build","tasks":[{"task":"a","prd":"backlog/prd-e2e.md"},{"task":"b","prd":"backlog/prd-e2e.md"}]}`)
	phase(`{"name":"Ship","tasks":[{"task":"c","notes":"needs: 1.1, 1.2"}]}`)

	step("start", "--dir", dir, "--date", "2026-06-01", "1.1")
	if !prd("active") || prd("backlog") {
		t.Fatal("start 1.1 did not move the PRD to active/")
	}
	if res := done("1.1", "first"); res.PRDMoved || res.Collapsed || !prd("active") {
		t.Fatalf("done 1.1 moved the PRD or collapsed with 1.2 open: %+v", res)
	}
	step("start", "--dir", dir, "--date", "2026-06-02", "1.2")
	res := done("1.2", "second", "--pattern", "share one PRD")
	if !res.PRDMoved || !res.Collapsed || res.PRDPath != "done/prd-e2e.md" {
		t.Fatalf("done 1.2: %+v", res)
	}
	if !prd("done") || prd("active") || prd("backlog") {
		t.Fatal("PRD not in done/ only")
	}
	if st := git(t, dir, "status", "--porcelain"); !strings.Contains(st, "R  prds/backlog/prd-e2e.md -> prds/done/prd-e2e.md") {
		t.Fatalf("no rename in git status: %q", st)
	}

	next := step("next", "--dir", dir, "--json")
	var n struct {
		Ready []struct {
			ID         string   `json:"id"`
			WaitingOn  []string `json:"waiting_on"`
			Unresolved []string `json:"unresolved"`
		} `json:"ready"`
	}
	if err := json.Unmarshal([]byte(next), &n); err != nil {
		t.Fatalf("next output %q: %v", next, err)
	}
	if len(n.Ready) != 1 || n.Ready[0].ID != "2.1" || len(n.Ready[0].WaitingOn) != 0 || len(n.Ready[0].Unresolved) != 0 {
		t.Fatalf("2.1 not ready through the archive: %+v", n.Ready)
	}

	for _, f := range []string{"TASKS.md", "TASKS-archive.md", "progress.md"} {
		got, ok := readFile(t, dir, f)
		if !ok {
			t.Fatalf("%s missing", f)
		}
		checkGolden(t, "e2e/"+f, got)
	}
	checkGolden(t, "e2e/next.json", next)
}
