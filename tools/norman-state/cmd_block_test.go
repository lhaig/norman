package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestBlock(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"plain", []string{"--note", "waiting on API", "1.1"}, "| 1.1 | one | [prd-a.md](backlog/prd-a.md) | BLOCKED | waiting on API |"},
		{"keeps needs", []string{"--note", "waiting", "1.2"}, "| 1.2 | two | [prd-a.md](backlog/prd-a.md) | BLOCKED | waiting; needs: 1.1 |"},
		{"replaces started", []string{"--note", "stuck", "1.6"}, "| 1.6 | six | [prd-c.md](active/prd-c.md) | BLOCKED | stuck |"},
		{"escapes pipe", []string{"--note", "a|b", "1.1"}, `| 1.1 | one | [prd-a.md](backlog/prd-a.md) | BLOCKED | a\|b |`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := newRepo(t)
			head := git(t, dir, "rev-parse", "HEAD")
			code, out, errs := runCmd(append([]string{"block", "--dir", dir}, tt.args...)...)
			if code != 0 {
				t.Fatalf("code %d: %s", code, errs)
			}
			var res stateResult
			if err := json.Unmarshal([]byte(out), &res); err != nil {
				t.Fatal(err)
			}
			if res.Status != "BLOCKED" || res.PRDMoved {
				t.Errorf("result = %+v", res)
			}
			if !strings.Contains(readTasks(t, dir), tt.want+"\n") {
				t.Errorf("row missing; TASKS.md:\n%s", readTasks(t, dir))
			}
			if !exists(dir, "prds/backlog/prd-a.md") {
				t.Error("block must not move PRDs")
			}
			if git(t, dir, "rev-parse", "HEAD") != head {
				t.Error("HEAD changed")
			}
		})
	}
}

func TestBlockRefusalsChangeNothing(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"no note", []string{"1.1"}},
		{"empty note", []string{"--note", "  ", "1.1"}},
		{"newline note", []string{"--note", "a\nb", "1.1"}},
		{"done row", []string{"--note", "x", "1.5"}},
		{"missing id", []string{"--note", "x", "9.9"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := newRepo(t)
			before, status := readTasks(t, dir), git(t, dir, "status", "--porcelain")
			code, out, _ := runCmd(append([]string{"block", "--dir", dir}, tt.args...)...)
			if code == 0 || out != "" {
				t.Fatalf("code %d stdout %q", code, out)
			}
			if readTasks(t, dir) != before || git(t, dir, "status", "--porcelain") != status {
				t.Error("state changed")
			}
		})
	}
}

func TestBlockWriteFailureLeavesFileUntouched(t *testing.T) {
	dir := newRepo(t)
	before := readTasks(t, dir)
	orig := renameFile
	renameFile = func(*os.Root, string, string) error { return errors.New("injected") }
	t.Cleanup(func() { renameFile = orig })
	if code, _, _ := runCmd("block", "--dir", dir, "--note", "x", "1.1"); code != 1 {
		t.Errorf("code %d, want 1", code)
	}
	if readTasks(t, dir) != before {
		t.Error("TASKS.md changed")
	}
}

func TestBlockNotes(t *testing.T) {
	tests := []struct{ notes, note, want string }{
		{"", "n", "n"},
		{"needs: 1.1, 1.2", "n", "n; needs: 1.1, 1.2"},
		{"Started 2026-01-01; needs: 1.1", "n", "n; needs: 1.1"},
		{"needs: 1.1", "waiting for needs: 1.1", "waiting for needs: 1.1"},
	}
	for _, tt := range tests {
		if got := blockNotes(tt.notes, tt.note); got != tt.want {
			t.Errorf("blockNotes(%q, %q) = %q, want %q", tt.notes, tt.note, got, tt.want)
		}
	}
}

func TestFlagsAfterID(t *testing.T) {
	dir := newRepo(t)
	if code, _, errs := runCmd("block", "1.1", "--note", "x", "--dir", dir, "--date", "2026-01-02"); code != 0 {
		t.Fatalf("block with flags after id: code %d: %s", code, errs)
	}
	dir = newRepo(t)
	if code, _, errs := runCmd("start", "1.1", "--dir", dir, "--date", "2026-01-02"); code != 0 {
		t.Fatalf("start with flags after id: code %d: %s", code, errs)
	}
	if code, _, _ := runCmd("start", "1.1", "1.2", "--dir", dir); code != 2 {
		t.Errorf("two ids: code %d, want 2", code)
	}
}
