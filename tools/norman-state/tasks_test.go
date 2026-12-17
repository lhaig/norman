package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestTasksRoundTrip(t *testing.T) {
	for _, name := range []string{"real-tasks.md", "multi.md", "collapsed.md", "archive.md", "noeol.md", "blanks.md", "empty.md"} {
		t.Run(name, func(t *testing.T) {
			data := readFixture(t, name)
			f, err := ParseTasks(data)
			if err != nil {
				t.Fatal(err)
			}
			if got := f.Bytes(); string(got) != string(data) {
				t.Errorf("round trip differs:\n got %q\nwant %q", got, data)
			}
		})
	}
}

func TestTasksModel(t *testing.T) {
	f, err := ParseTasks(readFixture(t, "multi.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Phases) != 3 {
		t.Fatalf("phases = %d, want 3", len(f.Phases))
	}
	p1, p2, p3 := f.Phases[0], f.Phases[1], f.Phases[2]
	if p1.Number != 1 || p1.Name != "Foundations" || p1.Collapsed || len(p1.Rows) != 3 {
		t.Errorf("phase 1 = %+v", p1)
	}
	if p2.Name != "Build   out" || len(p2.Rows) != 3 {
		t.Errorf("phase 2 = %+v", p2)
	}
	if !p3.Collapsed || p3.Name != "Ship" || p3.CollapsedCount != 4 || p3.CollapsedDate != "2026-04-01" || len(p3.Rows) != 0 {
		t.Errorf("phase 3 = %+v", p3)
	}

	tests := []struct {
		id         string
		kind       StatusKind
		date       string
		prdText    string
		prdPath    string
		task       string
		notes      string
		needs      []string
		phaseOfRow int
	}{
		{"1.1", StatusDone, "2026-03-29", "prd-a.md", "active/prd-a.md", "Plain task", "", nil, 1},
		{"1.2", StatusActive, "", "prd-a.md", "active/prd-a.md", "Task with escaped | pipe", "Started 2026-03-30", nil, 1},
		{"1.3", StatusBlocked, "", "prd-a.md", "active/prd-a.md", "Blocked one", "needs: 1.1 waiting", []string{"1.1"}, 1},
		{"2.1", StatusPartial, "", "prd-b.md", "backlog/prd-b.md", "Partial work", "2 of 3 done", nil, 2},
		{"2.2", StatusTodo, "", "", "", "Wide  spacing", "needs: 1.1, 1.4", []string{"1.1", "1.4"}, 2},
		{"2.3", StatusTodo, "", "x", "y.md", "Tight row", "", nil, 2},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			r := f.Row(tt.id)
			if r == nil {
				t.Fatal("row not found")
			}
			if r.Kind != tt.kind || r.StatusDate != tt.date || r.PRDText != tt.prdText || r.PRDPath != tt.prdPath ||
				r.Task != tt.task || r.Notes != tt.notes || !slices.Equal(r.Needs, tt.needs) || r.Phase != tt.phaseOfRow {
				t.Errorf("row = %+v", r)
			}
		})
	}
}

func TestStatusKindString(t *testing.T) {
	if StatusDone.String() != "DONE" || parseStatusKind("weird") != StatusUnknown {
		t.Error("status kind names wrong")
	}
}

func lineDiff(a, b []byte) []int {
	al, bl := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
	if len(al) != len(bl) {
		return []int{-1}
	}
	var out []int
	for i := range al {
		if al[i] != bl[i] {
			out = append(out, i)
		}
	}
	return out
}

func TestSetStatusChangesOnlyThatLine(t *testing.T) {
	for _, name := range []string{"real-tasks.md", "multi.md"} {
		t.Run(name, func(t *testing.T) {
			data := readFixture(t, name)
			f, err := ParseTasks(data)
			if err != nil {
				t.Fatal(err)
			}
			r := f.Phases[0].Rows[0]
			r.SetStatus("DONE (2026-12-17)")
			if r.Kind != StatusDone || r.StatusDate != "2026-12-17" {
				t.Errorf("derived fields stale: %+v", r)
			}
			diff := lineDiff(data, f.Bytes())
			if len(diff) != 1 {
				t.Fatalf("changed lines = %v, want exactly one", diff)
			}
			again, err := ParseTasks(f.Bytes())
			if err != nil || again.Row(r.ID).Status != "DONE (2026-12-17)" {
				t.Errorf("reparse failed: %v", err)
			}
		})
	}
}

func TestSetNotesEscapesPipes(t *testing.T) {
	f, err := ParseTasks(readFixture(t, "multi.md"))
	if err != nil {
		t.Fatal(err)
	}
	r := f.Row("2.3")
	r.SetNotes("a | b, needs: 1.1")
	again, err := ParseTasks(f.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got := again.Row("2.3")
	if got.Notes != "a | b, needs: 1.1" || !slices.Equal(got.Needs, []string{"1.1"}) {
		t.Errorf("row = %+v", got)
	}
}

func TestParseTasksRejectsBadRow(t *testing.T) {
	in := "## Phase 1: A\n\n| # | Task | PRD | Status | Notes |\n|---|---|---|---|---|\n| 1.1 | only | three |\n"
	if _, err := ParseTasks([]byte(in)); err == nil {
		t.Error("expected error for a row with the wrong cell count")
	}
}

func TestFindTaskAcrossArchive(t *testing.T) {
	tasks, err := ParseTasks(readFixture(t, "collapsed.md"))
	if err != nil {
		t.Fatal(err)
	}
	archive, err := ParseTasks(readFixture(t, "archive.md"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		id      string
		found   bool
		fileIdx int
		kind    StatusKind
	}{
		{"2.1", true, 0, StatusTodo},
		{"1.2", true, 2, StatusDone},
		{"9.9", false, -1, StatusUnknown},
	}
	for _, tt := range tests {
		r, idx, ok := FindTask(tt.id, tasks, nil, archive)
		if ok != tt.found || (ok && (idx != tt.fileIdx || r.Kind != tt.kind)) {
			t.Errorf("FindTask(%s) = %v, %d, %v", tt.id, r, idx, ok)
		}
	}
}

func TestRowsLinkingCleansBothSides(t *testing.T) {
	f, err := ParseTasks([]byte("## Phase 1: X\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n| 1.1 | a | [p](backlog/./p.md) | TODO | |\n| 1.2 | b | [q](backlog/q.md) | TODO | |\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.RowsLinking("backlog//p.md"); len(got) != 1 || got[0].ID != "1.1" {
		t.Fatalf("got %v", got)
	}
}

func TestParseSingularCollapsedHeading(t *testing.T) {
	f, err := ParseTasks([]byte("# Tasks\n\n## Phase 3: Solo — 1 task completed 2026-04-01 (see [TASKS-archive.md](TASKS-archive.md))\n"))
	if err != nil {
		t.Fatal(err)
	}
	p := f.Phases[0]
	if !p.Collapsed || p.Name != "Solo" || p.CollapsedCount != 1 || p.CollapsedDate != "2026-04-01" {
		t.Errorf("phase %+v", p)
	}
}
