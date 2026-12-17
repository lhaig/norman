package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// newPrdsRepo makes a git repo with prds/ and the four PRD folders, each
// holding x.md.
func newPrdsRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	for _, d := range []string{"research", "backlog", "active", "done"} {
		p := filepath.Join(dir, "prds", d)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "x.md"), []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runAddPhaseCLI(dir, input string) (int, string, string) {
	var out, errb bytes.Buffer
	code := dispatch([]string{"add-phase", "--dir", dir}, strings.NewReader(input), &out, &errb)
	return code, out.String(), errb.String()
}

const phaseTable = "| 2.1 | t | | TODO | |\n"

func TestAddPhaseNumbering(t *testing.T) {
	tests := []struct {
		name    string
		tasks   string // "" means missing
		archive string // "" means missing
		want    int
	}{
		{"no files", "", "", 1},
		{"tasks only", "# Tasks\n\n## Phase 2: B\n\n" + phaseTable, "", 3},
		{"archive higher", "# Tasks\n\n## Phase 2: B\n\n" + phaseTable, "# Archive\n\n## Phase 5: E\n\n| 5.1 | t | | DONE (2026-01-01) | |\n", 6},
		{"collapsed heading counts", "# Tasks\n\n## Phase 4: Old — 3 tasks completed 2026-01-01 (see [TASKS-archive.md](TASKS-archive.md))\n", "", 5},
		{"empty file", " \n\n", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := newPrdsRepo(t)
			if tt.tasks != "" {
				writeTestFile(t, filepath.Join(dir, "prds", "TASKS.md"), tt.tasks)
			}
			if tt.archive != "" {
				writeTestFile(t, filepath.Join(dir, "prds", "TASKS-archive.md"), tt.archive)
			}
			code, out, errs := runAddPhaseCLI(dir, `{"name":"New","tasks":[{"task":"a"},{"task":"b"}]}`)
			if code != 0 {
				t.Fatalf("code %d: %s", code, errs)
			}
			var res struct {
				Phase int      `json:"phase"`
				IDs   []string `json:"ids"`
			}
			if err := json.Unmarshal([]byte(out), &res); err != nil {
				t.Fatalf("output %q: %v", out, err)
			}
			if res.Phase != tt.want || len(res.IDs) != 2 {
				t.Fatalf("got %+v, want phase %d with 2 ids", res, tt.want)
			}
			data, _ := os.ReadFile(filepath.Join(dir, "prds", "TASKS.md"))
			if !strings.HasPrefix(strings.TrimSpace(string(data)), "#") {
				t.Errorf("TASKS.md should start with a heading: %q", data)
			}
			tf, err := ParseTasks(data)
			if err != nil {
				t.Fatal(err)
			}
			last := tf.Phases[len(tf.Phases)-1]
			if last.Number != tt.want || last.Name != "New" || len(last.Rows) != 2 {
				t.Fatalf("last phase = %+v", last)
			}
			if last.Rows[1].ID != itoaID(tt.want, 2) || res.IDs[1] != last.Rows[1].ID {
				t.Errorf("row id %q, ids %v", last.Rows[1].ID, res.IDs)
			}
		})
	}
}

func itoaID(p, i int) string {
	b, _ := json.Marshal(p)
	c, _ := json.Marshal(i)
	return string(b) + "." + string(c)
}

func TestAddPhaseCreatesTitle(t *testing.T) {
	for _, initial := range []string{"", "   \n"} {
		dir := newPrdsRepo(t)
		path := filepath.Join(dir, "prds", "TASKS.md")
		if initial != "" {
			writeTestFile(t, path, initial)
		}
		if code, _, errs := runAddPhaseCLI(dir, `{"name":"P","tasks":[{"task":"a"}]}`); code != 0 {
			t.Fatalf("code %d: %s", code, errs)
		}
		data, _ := os.ReadFile(path)
		if !strings.HasPrefix(string(data), "# Tasks\n\n## Phase 1: P\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n| 1.1 | a |  | TODO |  |\n") {
			t.Errorf("unexpected content %q", data)
		}
	}
}

func TestAddPhaseNoFinalNewline(t *testing.T) {
	dir := newPrdsRepo(t)
	path := filepath.Join(dir, "prds", "TASKS.md")
	writeTestFile(t, path, "# Tasks\n\n## Phase 1: A\n\n"+strings.TrimSuffix(strings.Replace(phaseTable, "2.1", "1.1", 1), "\n"))
	if code, _, errs := runAddPhaseCLI(dir, `{"name":"B","tasks":[{"task":"a"}]}`); code != 0 {
		t.Fatalf("code %d: %s", code, errs)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "| TODO | |\n\n## Phase 2: B\n") {
		t.Errorf("want one blank line before heading: %q", data)
	}
	if !strings.HasSuffix(string(data), "\n") || strings.HasSuffix(string(data), "\n\n") {
		t.Errorf("want a single final newline: %q", data)
	}
}

func TestAddPhasePipeEscapeAndRoundTrip(t *testing.T) {
	dir := newPrdsRepo(t)
	in := `{"name":"P","tasks":[{"task":"a|b","prd":"backlog/x.md","notes":"needs: 1.1, 1.2 | more"},{"task":"already a\\|b"}]}`
	// the second JSON string decodes to: already a\|b
	if code, _, errs := runAddPhaseCLI(dir, in); code != 0 {
		t.Fatalf("code %d: %s", code, errs)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "prds", "TASKS.md"))
	if !strings.Contains(string(data), `a\|b`) || strings.Contains(string(data), `\\|`) {
		t.Errorf("escaping wrong: %q", data)
	}
	tf, err := ParseTasks(data)
	if err != nil {
		t.Fatal(err)
	}
	r := tf.Phases[0].Rows
	if r[0].Task != "a|b" || r[0].PRDPath != "backlog/x.md" || r[0].PRDText != "x.md" || r[0].Status != "TODO" {
		t.Errorf("row 0 = %+v", r[0])
	}
	if len(r[0].Needs) != 2 || r[0].Needs[0] != "1.1" || r[0].Needs[1] != "1.2" {
		t.Errorf("needs = %v", r[0].Needs)
	}
	if r[1].Task != "already a|b" {
		t.Errorf("row 1 task = %q", r[1].Task)
	}
}

func TestAddPhaseRejectsInvalid(t *testing.T) {
	tests := []struct{ name, input string }{
		{"invalid json", `{`},
		{"trailing json", `{"name":"P","tasks":[{"task":"a"}]} {}`},
		{"unknown field", `{"name":"P","tasks":[{"task":"a"}],"x":1}`},
		{"unknown task field", `{"name":"P","tasks":[{"task":"a","x":1}]}`},
		{"missing name", `{"tasks":[{"task":"a"}]}`},
		{"blank name", `{"name":"  ","tasks":[{"task":"a"}]}`},
		{"newline in name", `{"name":"a\nb","tasks":[{"task":"a"}]}`},
		{"collapsed-looking name", `{"name":"X — 3 tasks completed 2026-01-01 (see [TASKS-archive.md](TASKS-archive.md))","tasks":[{"task":"a"}]}`},
		{"empty tasks", `{"name":"P","tasks":[]}`},
		{"blank task", `{"name":"P","tasks":[{"task":" "}]}`},
		{"newline in task", `{"name":"P","tasks":[{"task":"a\n## Phase 9: x"}]}`},
		{"newline in notes", `{"name":"P","tasks":[{"task":"a","notes":"a\nb"}]}`},
		{"absolute prd", `{"name":"P","tasks":[{"task":"a","prd":"/etc/passwd"}]}`},
		{"dotdot prd", `{"name":"P","tasks":[{"task":"a","prd":"backlog/../../x.md"}]}`},
		{"unclean prd", `{"name":"P","tasks":[{"task":"a","prd":"backlog//x.md"}]}`},
		{"outside folders", `{"name":"P","tasks":[{"task":"a","prd":"other/x.md"}]}`},
		{"prds prefix", `{"name":"P","tasks":[{"task":"a","prd":"prds/backlog/x.md"}]}`},
		{"nonexistent prd", `{"name":"P","tasks":[{"task":"a","prd":"backlog/nope.md"}]}`},
		{"directory prd", `{"name":"P","tasks":[{"task":"a","prd":"backlog"}]}`},
		{"bracket in prd", `{"name":"P","tasks":[{"task":"a","prd":"backlog/a].md"}]}`},
		{"config.md prd", `{"name":"P","tasks":[{"task":"a","prd":"config.md"}]}`},
		{"TASKS.md prd", `{"name":"P","tasks":[{"task":"a","prd":"TASKS.md"}]}`},
		{"root x.md prd", `{"name":"P","tasks":[{"task":"a","prd":"x.md"}]}`},
		{"directory below folder", `{"name":"P","tasks":[{"task":"a","prd":"backlog/sub"}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := newPrdsRepo(t)
			path := filepath.Join(dir, "prds", "TASKS.md")
			writeTestFile(t, filepath.Join(dir, "prds", "config.md"), "# c\n")
			writeTestFile(t, filepath.Join(dir, "prds", "x.md"), "# x\n")
			if err := os.MkdirAll(filepath.Join(dir, "prds", "backlog", "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			const orig = "# Tasks\n\n## Phase 1: A\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n| 1.1 | t | | TODO | |\n"
			writeTestFile(t, path, orig)
			code, out, errs := runAddPhaseCLI(dir, tt.input)
			if code == 0 {
				t.Fatalf("expected failure, stdout %q", out)
			}
			if errs == "" {
				t.Error("expected a message on stderr")
			}
			if got, _ := os.ReadFile(path); string(got) != orig {
				t.Errorf("TASKS.md changed: %q", got)
			}
		})
	}
}

func TestAddPhaseRejectsOversizedInput(t *testing.T) {
	dir := newPrdsRepo(t)
	path := filepath.Join(dir, "prds", "TASKS.md")
	const orig = "# Tasks\n"
	writeTestFile(t, path, orig)
	input := `{"name":"P","tasks":[{"task":"a","notes":"` + strings.Repeat("a", maxPhaseInput) + `"}]}`
	code, out, errs := runAddPhaseCLI(dir, input)
	if code != 1 {
		t.Fatalf("exit %d, want 1; stdout %q", code, out)
	}
	if errs == "" {
		t.Error("expected a message on stderr")
	}
	if got, _ := os.ReadFile(path); string(got) != orig {
		t.Errorf("TASKS.md changed (%d bytes)", len(got))
	}
}

func TestAddPhaseRefusesBadParse(t *testing.T) {
	dir := newPrdsRepo(t)
	writeTestFile(t, filepath.Join(dir, "prds", "TASKS.md"), "# Tasks\n")
	bad := "## Phase 7: Z\n\n| # | Task | Notes | Status |\n|---|---|---|---|\n| 7.1 | a | b | c | d |\n"
	writeTestFile(t, filepath.Join(dir, "prds", "TASKS-archive.md"), bad)
	if code, _, _ := runAddPhaseCLI(dir, `{"name":"P","tasks":[{"task":"a"}]}`); code == 0 {
		t.Fatal("a broken archive must fail the command")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "prds", "TASKS.md")); string(got) != "# Tasks\n" {
		t.Errorf("TASKS.md changed: %q", got)
	}
}

func TestAddPhaseRepoChecks(t *testing.T) {
	t.Run("not a git repo", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "prds"), 0o755); err != nil {
			t.Fatal(err)
		}
		if code, _, _ := runAddPhaseCLI(dir, `{"name":"P","tasks":[{"task":"a"}]}`); code == 0 {
			t.Error("expected refusal outside a git repo")
		}
		if _, err := os.Stat(filepath.Join(dir, "prds", "TASKS.md")); err == nil {
			t.Error("TASKS.md must not be created")
		}
	})
	t.Run("no prds", func(t *testing.T) {
		dir := t.TempDir()
		if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if code, _, _ := runAddPhaseCLI(dir, `{"name":"P","tasks":[{"task":"a"}]}`); code == 0 {
			t.Error("expected refusal without prds/")
		}
	})
}
