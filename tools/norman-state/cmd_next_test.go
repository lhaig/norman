package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

const nextFixture = `# Tasks

## Phase 1: Old — 2 tasks completed 2026-01-02 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 2: Current

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 2.1 | done row | [p.md](active/p.md) | DONE (2026-01-03) | |
| 2.2 | active row | [p.md](active/p.md) | ACTIVE | |
| 2.3 | needs done | [p.md](active/p.md) | TODO | needs: 2.1 |
| 2.4 | needs archived | [p.md](active/p.md) | TODO | needs: 1.2 |
| 2.5 | needs todo | [p.md](active/p.md) | TODO | needs: 2.6 |
| 2.6 | needs missing | [p.md](active/p.md) | TODO | needs: 9.9 |
| 2.7 | needs active and done | [p.md](active/p.md) | TODO | needs: 2.1, 2.2 |
| 2.8 | partly missing | [p.md](active/p.md) | TODO | needs: 2.1, 8.8 |
| 2.9 | blocked row | [p.md](active/p.md) | BLOCKED | vendor |
| 2.10 | needs blocked | [p.md](active/p.md) | TODO | needs: 2.9 |
| 2.11 | no needs | [p.md](active/p.md) | TODO | |
| 2.12 | partial row | [p.md](active/p.md) | PARTIAL | |
| 2.13 | self dependency | [p.md](active/p.md) | TODO | needs: 2.13 |
`

const nextArchive = `# Tasks Archive

## Phase 1: Old

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 1.1 | First | [p.md](done/p.md) | DONE (2026-01-01) | |
| 1.2 | Second | [p.md](done/p.md) | DONE (2026-01-02) | |
`

func ids(refs []taskRef) []string {
	out := []string{}
	for _, r := range refs {
		out = append(out, r.ID)
	}
	return out
}

func TestComputeNext(t *testing.T) {
	tasks := mustParse(t, nextFixture)
	archive := mustParse(t, nextArchive)
	tests := []struct {
		name        string
		archive     *TaskFile
		wantReady   []string
		wantResume  []string
		wantBlocked []string
		wantWaiting []string
		wantOther   []string
	}{
		{"with archive", archive,
			[]string{"2.3", "2.4", "2.11"}, []string{"2.2"}, []string{"2.9"},
			[]string{"2.5", "2.6", "2.7", "2.8", "2.10", "2.13"}, []string{"2.12"}},
		{"no archive", nil,
			[]string{"2.3", "2.11"}, []string{"2.2"}, []string{"2.9"},
			[]string{"2.4", "2.5", "2.6", "2.7", "2.8", "2.10", "2.13"}, []string{"2.12"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := computeNext(tasks, tt.archive)
			for _, c := range []struct {
				n         string
				got, want []string
			}{
				{"ready", ids(r.Ready), tt.wantReady},
				{"resume", ids(r.Resume), tt.wantResume},
				{"blocked", ids(r.Blocked), tt.wantBlocked},
				{"waiting", ids(r.Waiting), tt.wantWaiting},
				{"other", ids(r.Other), tt.wantOther},
			} {
				if !reflect.DeepEqual(c.got, c.want) {
					t.Errorf("%s = %v, want %v", c.n, c.got, c.want)
				}
			}
		})
	}
}

func TestComputeNextWaitingDetail(t *testing.T) {
	r := computeNext(mustParse(t, nextFixture), mustParse(t, nextArchive))
	byID := map[string]taskRef{}
	for _, w := range r.Waiting {
		byID[w.ID] = w
	}
	tests := []struct {
		id         string
		waitingOn  []string
		unresolved []string
	}{
		{"2.5", []string{"2.6"}, []string{}},
		{"2.6", []string{}, []string{"9.9"}},
		{"2.7", []string{"2.2"}, []string{}},
		{"2.8", []string{}, []string{"8.8"}},
		{"2.10", []string{"2.9"}, []string{}},
		{"2.13", []string{"2.13"}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			w := byID[tt.id]
			if !reflect.DeepEqual(w.WaitingOn, tt.waitingOn) || !reflect.DeepEqual(w.Unresolved, tt.unresolved) {
				t.Fatalf("waiting_on=%v unresolved=%v", w.WaitingOn, w.Unresolved)
			}
		})
	}
	ready := r.Ready[0]
	if ready.Phase != 2 || ready.PhaseName != "Current" || ready.PRDPath != "active/p.md" || ready.Task != "needs done" {
		t.Fatalf("ready entry = %+v", ready)
	}
}

func TestNextEndToEnd(t *testing.T) {
	root := makeRepo(t, nextFixture, nextArchive)
	tests := []struct {
		name   string
		args   []string
		golden string
	}{
		{"text", []string{"next", "--dir", root}, "next-fixture.txt"},
		{"json", []string{"next", "--dir", root, "--json"}, "next-fixture.json"},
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

func TestNextEmptyListsEncodeAsArrays(t *testing.T) {
	root := makeRepo(t, "# Tasks\n", "")
	code, out, _ := runCmd("next", "--dir", root, "--json")
	if code != 0 {
		t.Fatal(code)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"ready", "resume", "blocked", "waiting", "other"} {
		if string(m[k]) != "[]" {
			t.Errorf("%s = %s, want []", k, m[k])
		}
	}
}

func TestNextRealSnapshot(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "real-tasks.md"))
	if err != nil {
		t.Fatal(err)
	}
	root := makeRepo(t, string(data), "")
	code, out, errs := runCmd("next", "--dir", root, "--json")
	if code != 0 {
		t.Fatalf("code=%d err=%s", code, errs)
	}
	var r nextReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err)
	}
	// 1.1 and 2.1 are ACTIVE in the snapshot, so they resume and the rows
	// that need them wait.
	if got := ids(r.Resume); !reflect.DeepEqual(got, []string{"1.1", "2.1"}) {
		t.Fatalf("resume = %v", got)
	}
	found := false
	for _, w := range r.Waiting {
		if w.ID == "2.2" {
			found = true
			if !reflect.DeepEqual(w.WaitingOn, []string{"2.1"}) {
				t.Fatalf("2.2 waiting_on = %v", w.WaitingOn)
			}
		}
	}
	if !found {
		t.Fatalf("2.2 missing from waiting = %v", ids(r.Waiting))
	}
	if len(r.Ready) != 0 {
		t.Fatalf("ready = %v", ids(r.Ready))
	}
}

func TestComputeNextPartialDoesNotSatisfyNeeds(t *testing.T) {
	const tasks = `# Tasks

## Phase 1: P

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 1.1 | half done | | PARTIAL | |
| 1.2 | needs partial | | TODO | needs: 1.1 |
`
	r := computeNext(mustParse(t, tasks), mustParse(t, ""))
	if slices.Contains(ids(r.Ready), "1.2") {
		t.Errorf("1.2 must not be ready while 1.1 is PARTIAL: %v", ids(r.Ready))
	}
	var found bool
	for _, w := range r.Waiting {
		if w.ID != "1.2" {
			continue
		}
		found = true
		if !reflect.DeepEqual(w.WaitingOn, []string{"1.1"}) || len(w.Unresolved) != 0 {
			t.Errorf("waiting_on=%v unresolved=%v", w.WaitingOn, w.Unresolved)
		}
	}
	if !found {
		t.Errorf("1.2 not waiting: %+v", r.Waiting)
	}
}
