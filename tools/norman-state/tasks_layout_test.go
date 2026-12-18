package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func parseShape(t *testing.T, name string) (*TaskFile, []byte) {
	t.Helper()
	data := readFixture(t, filepath.Join("shapes", name))
	f, err := ParseTasks(data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if got := f.Bytes(); string(got) != string(data) {
		t.Errorf("%s: round trip differs:\n got %q\nwant %q", name, got, data)
	}
	return f, data
}

func TestShapes(t *testing.T) {
	type want struct {
		counts   map[int][]StatusKind // phase -> row kinds
		unphased int
	}
	tests := []struct {
		file string
		want want
	}{
		{"a-folded-pipes.md", want{map[int][]StatusKind{1: {StatusTodo, StatusDone, StatusTodo}}, 0}},
		{"b-four-column.md", want{map[int][]StatusKind{1: {StatusDone, StatusTodo, StatusTodo}, 2: {StatusTodo}}, 0}},
		{"c-needs.md", want{map[int][]StatusKind{1: {StatusDone, StatusTodo, StatusTodo}}, 0}},
		{"d-short-rows.md", want{map[int][]StatusKind{1: {StatusTodo, StatusUnknown}}, 0}},
		{"e-non-task-tables.md", want{map[int][]StatusKind{1: {StatusTodo}}, 1}},
		{"f-unphased.md", want{map[int][]StatusKind{1: {StatusTodo}}, 4}},
		{"g-collapsed-extra.md", want{map[int][]StatusKind{3: nil, 4: nil, 5: {StatusDone}}, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			f, _ := parseShape(t, tt.file)
			if len(f.Phases) != len(tt.want.counts) {
				t.Fatalf("phases = %d, want %d", len(f.Phases), len(tt.want.counts))
			}
			for _, p := range f.Phases {
				var kinds []StatusKind
				for _, r := range p.Rows {
					kinds = append(kinds, r.Kind)
				}
				if !slices.Equal(kinds, tt.want.counts[p.Number]) {
					t.Errorf("phase %d kinds = %v, want %v", p.Number, kinds, tt.want.counts[p.Number])
				}
			}
			if got := len(f.UnphasedLines()); got != tt.want.unphased {
				t.Errorf("unphased = %d, want %d (%v)", got, tt.want.unphased, f.UnphasedLines())
			}
		})
	}
}

func TestShapeDetails(t *testing.T) {
	t.Run("folded notes kept verbatim", func(t *testing.T) {
		f, _ := parseShape(t, "a-folded-pipes.md")
		if got := f.Row("1.1").Notes; got != "use `a | b` here, then `c | d | e`" {
			t.Errorf("notes = %q", got)
		}
	})
	t.Run("short rows pad", func(t *testing.T) {
		f, _ := parseShape(t, "d-short-rows.md")
		if r := f.Row("1.2"); r.Status != "" || r.Notes != "" || r.PRDPath != "backlog/p.md" {
			t.Errorf("row = %+v", r)
		}
	})
	t.Run("needs column", func(t *testing.T) {
		f, _ := parseShape(t, "c-needs.md")
		if got := f.Row("1.3").Needs; !slices.Equal(got, []string{"1.1", "1.2"}) {
			t.Errorf("needs = %v", got)
		}
		if got := f.Row("1.1").Needs; got != nil {
			t.Errorf("needs = %v", got)
		}
		nx := mustNext(t, f)
		if !slices.Equal(nx, []string{"1.2"}) {
			t.Errorf("ready = %v, want [1.2]", nx)
		}
	})
	t.Run("unphased rows are not looked up", func(t *testing.T) {
		f, _ := parseShape(t, "f-unphased.md")
		if f.Row("P.6") != nil || !f.IsUnphased("P.6") || !f.IsUnphased("B.47") {
			t.Error("unphased lookup wrong")
		}
		if got := f.Row("1.1"); got == nil || got.Phase != 1 || got.Task != "Tracked" {
			t.Errorf("1.1 = %+v", got)
		}
		if w := f.UnphasedWarning(); !strings.Contains(w, "4 task row") || !strings.Contains(w, "norman-state migrate") || !strings.Contains(w, "lines 13-15, 21") {
			t.Errorf("warning = %q", w)
		}
		if got := len(f.RowsLinking("backlog/q.md")); got != 0 {
			t.Errorf("RowsLinking reached %d unphased rows", got)
		}
	})
	t.Run("collapsed with extra text", func(t *testing.T) {
		f, _ := parseShape(t, "g-collapsed-extra.md")
		p3, p4, p5 := f.phaseByNumber(3), f.phaseByNumber(4), f.phaseByNumber(5)
		if !p3.Collapsed || p3.CollapsedCount != 13 || p3.CollapsedDate != "2026-07-02" || p3.Name != "Name" {
			t.Errorf("p3 = %+v", p3)
		}
		if !p4.Collapsed || p4.CollapsedCount != 2 {
			t.Errorf("p4 = %+v", p4)
		}
		if p5.Collapsed || len(p5.Rows) != 1 {
			t.Errorf("p5 = %+v", p5)
		}
	})
}

func mustNext(t *testing.T, f *TaskFile) (ready []string) {
	t.Helper()
	for _, r := range computeNext(f, nil).Ready {
		ready = append(ready, r.ID)
	}
	return ready
}

func TestParseOverflowRules(t *testing.T) {
	notLast := "## Phase 1: A\n\n| # | Task | Notes | Status |\n|---|---|---|---|\n| 1.1 | a | b | c | d |\n"
	if _, err := ParseTasks([]byte(notLast)); err == nil || !strings.Contains(err.Error(), "line 5") {
		t.Errorf("err = %v, want one naming line 5", err)
	}
	noNotes := "## Phase 1: A\n\n| ID | Task | Status |\n|---|---|---|\n| 1 | a | TODO | x |\n"
	if _, err := ParseTasks([]byte(noNotes)); err == nil {
		t.Error("expected error for overflow with no Notes column")
	}
	outside := strings.Replace(noNotes, "## Phase 1: A", "## Backlog", 1)
	f, err := ParseTasks([]byte(outside))
	if err != nil || len(f.UnphasedLines()) != 1 {
		t.Errorf("outside a phase: err=%v unphased=%v", err, f.UnphasedLines())
	}
}

func TestHeadingEndsPhase(t *testing.T) {
	in := "## Phase 1: A\n\n| # | Task | PRD | Status | Notes |\n|---|---|---|---|---|\n| 1.1 | a | | TODO | |\n\n### Sub\n\n| # | Task | PRD | Status | Notes |\n|---|---|---|---|---|\n| 1.2 | b | | TODO | |\n\n## Phase 9 follow-up\n\n| # | Task | PRD | Status | Notes |\n|---|---|---|---|---|\n| 9.1 | c | | TODO | |\n"
	f, err := ParseTasks([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(f.Phases[0].Rows); n != 2 {
		t.Errorf("phase 1 rows = %d, want 2 (### does not end a phase)", n)
	}
	if !f.IsUnphased("9.1") || f.Row("9.1") != nil {
		t.Error("row under a non-phase ## heading must be unphased")
	}
}

func TestFencedHeadingDoesNotEndPhase(t *testing.T) {
	in := "## Phase 1: A\n\n```sh\n# install\n## not a heading\n```\n\n| # | Task | PRD | Status | Notes |\n|---|---|---|---|---|\n| 1.1 | a | | DONE (2026-01-02) | |\n"
	f, err := ParseTasks([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if f.Row("1.1") == nil || f.IsUnphased("1.1") {
		t.Fatal("a # line inside a code block must not end the phase")
	}
	if _, end, ok := f.phaseRange(1); !ok || end != len(f.lines) {
		t.Errorf("phaseRange end = %d, want %d (whole phase)", end, len(f.lines))
	}
	if !bytes.Equal(f.Bytes(), []byte(in)) {
		t.Error("round trip changed the file")
	}
}

func TestNeedsColumnIgnoresNonIDs(t *testing.T) {
	for _, cell := range []string{"none", "n/a", "TBD", "[1.1]", "-", "—", ""} {
		r := &Row{lay: &layout{id: 0, task: 1, prd: -1, needs: 2, status: 3, notes: -1, width: 4}, cells: []string{"x", "y", cell, "TODO"}}
		r.derive()
		if len(r.Needs) != 0 {
			t.Errorf("Needs cell %q: needs = %v, want none", cell, r.Needs)
		}
	}
	r := &Row{lay: &layout{id: 0, task: 1, prd: -1, needs: 2, status: 3, notes: -1, width: 4}, cells: []string{"x", "y", "1.1, P.6 B.47", "TODO"}}
	r.derive()
	if want := []string{"1.1", "P.6", "B.47"}; !slices.Equal(r.Needs, want) {
		t.Errorf("needs = %v, want %v", r.Needs, want)
	}
}

func TestNeedsIDs(t *testing.T) {
	tests := []struct {
		notes string
		want  []string
	}{
		{"needs: 1.1, 1.4", []string{"1.1", "1.4"}},
		{"needs: P.6, B.47", []string{"P.6", "B.47"}},
		{"needs: NAP-03a", []string{"NAP-03a"}},
		{"needs: more review", nil},
		{"needs: follow-up work", nil},
	}
	for _, tt := range tests {
		r := &Row{lay: &layout{id: 0, task: 1, prd: -1, needs: -1, status: 2, notes: 3, width: 4}, cells: []string{"x", "y", "TODO", tt.notes}}
		r.derive()
		if !slices.Equal(r.Needs, tt.want) {
			t.Errorf("%q: needs = %v, want %v", tt.notes, r.Needs, tt.want)
		}
	}
}

func TestStatusAndNextWarnings(t *testing.T) {
	f, _ := parseShape(t, "f-unphased.md")
	s := computeStatus(f)
	if len(s.Warnings) != 1 || !strings.Contains(s.text(), "Warning: 4 task row") {
		t.Errorf("status warnings = %v", s.Warnings)
	}
	if s.Total != 1 {
		t.Errorf("total = %d, unphased rows must not be counted", s.Total)
	}
	n := computeNext(f, nil)
	b, _ := json.Marshal(n)
	if !strings.Contains(string(b), `"warnings"`) || !strings.Contains(n.text(), "norman-state migrate") {
		t.Errorf("next output lacks warning: %s", b)
	}
	clean, _ := parseShape(t, "b-four-column.md")
	for _, v := range []any{computeStatus(clean), computeNext(clean, nil)} {
		if b, _ := json.Marshal(v); strings.Contains(string(b), "warnings") {
			t.Errorf("warnings must be omitted when empty: %s", b)
		}
	}
}

func TestRerenderKeepsLayout(t *testing.T) {
	tests := []struct {
		file, id string
		want     string
	}{
		{"b-four-column.md", "1.2", "| 1.2 | Test the thing | ACTIVE | later |"},
		{"c-needs.md", "1.2", "| 1.2 | Second | [p.md](backlog/p.md) | 1.1 | ACTIVE |  |"},
		{"d-short-rows.md", "1.2", "| 1.2 | Three cells | [p.md](backlog/p.md) | ACTIVE |  |"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			f, data := parseShape(t, tt.file)
			f.Row(tt.id).SetStatus("ACTIVE")
			out := f.Bytes()
			diff := lineDiff(data, out)
			if len(diff) != 1 {
				t.Fatalf("changed lines = %v", diff)
			}
			if got := strings.Split(string(out), "\n")[diff[0]]; got != tt.want {
				t.Errorf("line = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMarkStartedFoldedNotes(t *testing.T) {
	f, data := parseShape(t, "a-folded-pipes.md")
	f.Row("1.1").MarkStarted("2026-02-03")
	out := f.Bytes()
	diff := lineDiff(data, out)
	if len(diff) != 1 {
		t.Fatalf("changed lines = %v", diff)
	}
	want := "| 1.1 | Split the input | [p.md](backlog/p.md) | TODO | Started 2026-02-03; use `a | b` here, then `c | d | e` |"
	if got := strings.Split(string(out), "\n")[diff[0]]; got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
}

func TestNoNotesColumnIsLeftAlone(t *testing.T) {
	f, err := ParseTasks([]byte("## Phase 1: A\n\n| ID | Task | Status |\n|---|---|---|\n| 1 | a | TODO |\n"))
	if err != nil {
		t.Fatal(err)
	}
	r := f.Row("1")
	r.MarkStarted("2026-01-01")
	r.SetNotes("x")
	r.SetPRD("t", "p")
	if got := r.raw; got != "| 1 | a | TODO |" {
		t.Errorf("raw = %q", got)
	}
}

// project builds a repo whose prds/TASKS.md is tasks and runs start/done.
func shapeRepo(t *testing.T, tasks string) string {
	t.Helper()
	requireGit(t)
	root := t.TempDir()
	git(t, root, "init", "-q")
	git(t, root, "config", "user.email", "t@example.com")
	git(t, root, "config", "user.name", "t")
	for _, d := range []string{"backlog", "active", "done"} {
		if err := os.MkdirAll(filepath.Join(root, "prds", d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "prds", "backlog", "p.md"), []byte("prd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "prds", "TASKS.md"), []byte(tasks), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "init")
	return root
}

func TestStartDoneOnOlderLayouts(t *testing.T) {
	tests := []struct {
		file, id  string
		prdMoves  bool
		wantStart string
		wantDone  string
	}{
		{"b-four-column.md", "1.2", false,
			"| 1.2 | Test the thing | ACTIVE | Started 2026-05-06; later |",
			"| 1.2 | Test the thing | DONE (2026-05-06) | finished |"},
		{"c-needs.md", "1.2", true,
			"| 1.2 | Second | [p.md](active/p.md) | 1.1 | ACTIVE | Started 2026-05-06 |",
			"| 1.2 | Second | [p.md](done/p.md) | 1.1 | DONE (2026-05-06) | finished |"},
		{"a-folded-pipes.md", "1.1", true,
			"| 1.1 | Split the input | [p.md](active/p.md) | ACTIVE | Started 2026-05-06; use `a | b` here, then `c | d | e` |",
			"| 1.1 | Split the input | [p.md](done/p.md) | DONE (2026-05-06) | finished |"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			orig := string(readFixture(t, filepath.Join("shapes", tt.file)))
			root := shapeRepo(t, orig)
			path := filepath.Join(root, "prds", "TASKS.md")
			code, out, errs := runCmd("start", tt.id, "--dir", root, "--date", "2026-05-06")
			if code != 0 {
				t.Fatalf("start: %d %s %s", code, out, errs)
			}
			if got := strings.Contains(out, `"prdMoved":true`); got != tt.prdMoves {
				t.Errorf("prdMoved = %v, want %v: %s", got, tt.prdMoves, out)
			}
			b, _ := os.ReadFile(path)
			oneLineChanged(t, orig, string(b), tt.wantStart)
			mid := string(b)
			code, out, errs = runCmd("done", tt.id, "--dir", root, "--date", "2026-05-06", "--note", "finished")
			if code != 0 {
				t.Fatalf("done: %d %s %s", code, out, errs)
			}
			b, _ = os.ReadFile(path)
			oneLineChanged(t, mid, string(b), tt.wantDone)
		})
	}
}

// oneLineChanged checks that exactly one line differs and that it is want.
func oneLineChanged(t *testing.T, before, after, want string) {
	t.Helper()
	diff := lineDiff([]byte(before), []byte(after))
	if len(diff) != 1 || diff[0] < 0 {
		t.Fatalf("changed lines = %v, want exactly one\n%s", diff, after)
	}
	if got := strings.Split(after, "\n")[diff[0]]; got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
}

func TestStartRefusesUnphasedRow(t *testing.T) {
	orig := string(readFixture(t, filepath.Join("shapes", "f-unphased.md")))
	root := shapeRepo(t, orig)
	code, _, errs := runCmd("start", "P.6", "--dir", root, "--date", "2026-05-06")
	if code == 0 || !strings.Contains(errs, "norman-state migrate") {
		t.Errorf("code=%d err=%q", code, errs)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "prds", "TASKS.md")); string(b) != orig {
		t.Error("TASKS.md changed")
	}
}

// A "|" inside a backtick code span that would push the row past its header
// is read as text, so the PRD and Status cells stay where they are.
func TestPipeInCodeSpanReadsAsText(t *testing.T) {
	tf, err := ParseTasks([]byte("## Phase 1: X\n\n| # | Task | PRD | Status | Notes |\n|---|---|---|---|---|\n" +
		"| 1.1 | Add `tool --agent <name> | --all` | [p.md](backlog/p.md) | TODO | n |\n" +
		"| 1.2 | Stray ` backtick | | DONE (2026-01-02) | note | extra |\n"))
	if err != nil {
		t.Fatal(err)
	}
	r := tf.Row("1.1")
	if r == nil || r.Task != "Add `tool --agent <name> | --all`" || r.PRDPath != "backlog/p.md" || r.Status != "TODO" || r.Notes != "n" {
		t.Fatalf("1.1 = %+v", r)
	}
	if r := tf.Row("1.2"); r == nil || r.Status != "DONE (2026-01-02)" || r.Notes != "note | extra" {
		t.Fatalf("1.2 = %+v", r)
	}
}
