package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const statusFixture = `# Tasks

## Phase 1: Old — 3 tasks completed 2026-01-02 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 2: Current

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 2.1 | A | [p.md](active/p.md) | DONE (2026-01-03) | |
| 2.2 | B | [p.md](active/p.md) | ACTIVE | |
| 2.3 | C | [p.md](active/p.md) | TODO | needs: 2.2 |
| 2.4 | D | [p.md](active/p.md) | BLOCKED | waiting on vendor |
| 2.5 | E | [p.md](active/p.md) | PARTIAL | |
| 2.6 | F | [p.md](active/p.md) | WEIRD | |
`

func mustParse(t *testing.T, s string) *TaskFile {
	t.Helper()
	f, err := ParseTasks([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestComputeStatus(t *testing.T) {
	r := computeStatus(mustParse(t, statusFixture))
	if len(r.Phases) != 2 {
		t.Fatalf("phases = %d", len(r.Phases))
	}
	tests := []struct {
		name string
		got  phaseStatus
		want phaseStatus
	}{
		{"collapsed", r.Phases[0], phaseStatus{Number: 1, Name: "Old", Collapsed: true, Total: 3,
			Counts: map[string]int{"TODO": 0, "ACTIVE": 0, "DONE": 3, "BLOCKED": 0, "PARTIAL": 0, "UNKNOWN": 0}}},
		{"open", r.Phases[1], phaseStatus{Number: 2, Name: "Current", Total: 6,
			Counts: map[string]int{"TODO": 1, "ACTIVE": 1, "DONE": 1, "BLOCKED": 1, "PARTIAL": 1, "UNKNOWN": 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !reflect.DeepEqual(tt.got, tt.want) {
				t.Fatalf("got %+v want %+v", tt.got, tt.want)
			}
		})
	}
	if r.Total != 9 || r.Counts["DONE"] != 4 || r.Counts["TODO"] != 1 {
		t.Fatalf("overall = %d %v", r.Total, r.Counts)
	}
}

func TestStatusEndToEnd(t *testing.T) {
	root := makeRepo(t, statusFixture, "")
	tests := []struct {
		name   string
		args   []string
		golden string
	}{
		{"text", []string{"status", "--dir", root}, "status-fixture.txt"},
		{"json", []string{"status", "--dir", root, "--json"}, "status-fixture.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errs := runCmd(tt.args...)
			if code != 0 || errs != "" {
				t.Fatalf("code=%d stderr=%q", code, errs)
			}
			checkGolden(t, tt.golden, out)
		})
	}
}

// checkGolden compares got with testdata/name; UPDATE_GOLDEN=1 rewrites it.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Fatalf("%s mismatch\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

func TestStatusErrors(t *testing.T) {
	notRepo := t.TempDir()
	noTasks := makeRepo(t, "", "")
	tests := []struct {
		name     string
		cmd      string
		args     []string
		wantCode int
		wantErr  string
	}{
		{"outside git", "status", []string{"--dir", notRepo}, 1, "norman-state status:"},
		{"no TASKS.md", "status", []string{"--dir", noTasks}, 1, "no TASKS.md"},
		{"bad flag", "status", []string{"--bogus"}, 2, "bogus"},
		{"extra arg", "status", []string{"--dir", noTasks, "x"}, 2, "unexpected argument"},
		{"next outside git", "next", []string{"--dir", notRepo}, 1, "norman-state next:"},
		{"next bad flag", "next", []string{"--bogus"}, 2, "bogus"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errs := runCmd(append([]string{tt.cmd}, tt.args...)...)
			if code != tt.wantCode || out != "" || !strings.Contains(errs, tt.wantErr) {
				t.Fatalf("code=%d out=%q err=%q", code, out, errs)
			}
		})
	}
}

func TestStatusRealSnapshot(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "real-tasks.md"))
	if err != nil {
		t.Fatal(err)
	}
	root := makeRepo(t, string(data), "")
	code, out, errs := runCmd("status", "--dir", root, "--json")
	if code != 0 {
		t.Fatalf("code=%d err=%s", code, errs)
	}
	var r statusReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Phases) != 3 || r.Phases[1].Number != 2 || r.Total != 15 {
		t.Fatalf("unexpected report: %+v", r)
	}
}
