package main

import (
	"fmt"
	"strings"
)

// EligiblePhases returns the phases of f that can be collapsed: not already
// collapsed, with at least one row, and every row DONE. They are returned in
// file order.
func EligiblePhases(f *TaskFile) []*Phase {
	var out []*Phase
	for _, p := range f.Phases {
		if phaseEligible(p) {
			out = append(out, p)
		}
	}
	return out
}

func phaseEligible(p *Phase) bool {
	if p.Collapsed || len(p.Rows) == 0 {
		return false
	}
	for _, r := range p.Rows {
		if r.Kind != StatusDone {
			return false
		}
	}
	return true
}

// PhaseDate returns the completion date to record for p: the latest
// StatusDate among its rows, or fallback when no row carries one. Dates are
// YYYY-MM-DD, so string order is date order.
func PhaseDate(p *Phase, fallback string) string {
	date := ""
	for _, r := range p.Rows {
		if r.StatusDate > date {
			date = r.StatusDate
		}
	}
	if date == "" {
		return fallback
	}
	return date
}

// phaseRange returns the line range [start, end) of the uncollapsed phase n:
// from its "## Phase" heading to the line before the next "# " or "## " heading (or
// the end of the file), minus trailing blank lines.
func (f *TaskFile) phaseRange(n int) (start, end int, ok bool) {
	start = -1
	for i, l := range f.lines {
		t := strings.TrimSpace(l.text)
		if start < 0 {
			if m := phaseHeadingRe.FindStringSubmatch(t); m != nil && m[1] == fmt.Sprint(n) {
				start = i
			}
			continue
		}
		if !l.fenced && (strings.HasPrefix(t, "## ") || strings.HasPrefix(t, "# ")) {
			end = i
			break
		}
	}
	if start < 0 {
		return 0, 0, false
	}
	if end == 0 {
		end = len(f.lines)
	}
	for end > start+1 && strings.TrimSpace(f.lineText(end-1)) == "" {
		end--
	}
	return start, end, true
}

func (f *TaskFile) lineText(i int) string {
	if f.lines[i].row != nil {
		return f.lines[i].row.raw
	}
	return f.lines[i].text
}

// CollapsePhase moves the completed phase n out of tasks and into archive.
//
// The phase block (heading, table and any other lines up to the next phase)
// is appended to archive, separated by a blank line, and replaced in tasks by
//
//	## Phase N: Name — X tasks completed YYYY-MM-DD (see [TASKS-archive.md](TASKS-archive.md))
//
// ("1 task completed" when the phase has a single task.)
//
// The date is PhaseDate(phase, today). A blank line between the phase and the
// next one is kept. archive may be an empty TaskFile (use ParseTasks(nil)) for
// a new archive; it then starts with a "# Tasks Archive" title.
//
// It returns an error, leaving both files untouched, when n is not an
// eligible phase (see EligiblePhases), when archive already holds phase n
// (an earlier run was interrupted), or when either result fails to re-parse.
// Callers write the files; this function only changes them in memory.
func CollapsePhase(tasks, archive *TaskFile, n int, today string) error {
	var phase *Phase
	for _, p := range tasks.Phases {
		if p.Number == n {
			phase = p
			break
		}
	}
	if phase == nil {
		return fmt.Errorf("phase %d not found in TASKS.md", n)
	}
	if !phaseEligible(phase) {
		return fmt.Errorf("phase %d is not eligible: it must be uncollapsed with every task DONE", n)
	}
	for _, p := range archive.Phases {
		if p.Number == n {
			return fmt.Errorf("TASKS-archive.md already holds phase %d; resolve it by hand", n)
		}
	}
	start, end, ok := tasks.phaseRange(n)
	if !ok {
		return fmt.Errorf("phase %d heading not found", n)
	}

	block := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		block = append(block, tasks.lineText(i))
	}
	noun := "tasks"
	if len(phase.Rows) == 1 {
		noun = "task"
	}
	summary := fmt.Sprintf("## Phase %d: %s — %d %s completed %s (see [TASKS-archive.md](TASKS-archive.md))",
		n, phase.Name, len(phase.Rows), noun, PhaseDate(phase, today))

	var arch []string
	if len(archive.lines) == 0 {
		arch = []string{"# Tasks Archive"}
	} else {
		for i := range archive.lines {
			arch = append(arch, archive.lineText(i))
		}
	}
	if arch[len(arch)-1] != "" {
		arch = append(arch, "")
	}
	arch = append(arch, block...)
	newArchive, err := ParseTasks(joinLines(arch, true))
	if err != nil {
		return fmt.Errorf("archive result does not parse: %w", err)
	}

	var out []string
	for i := range tasks.lines {
		switch {
		case i == start:
			out = append(out, summary)
		case i > start && i < end:
		default:
			out = append(out, tasks.lineText(i))
		}
	}
	newTasks, err := ParseTasks(joinLines(out, tasks.finalNewline))
	if err != nil {
		return fmt.Errorf("tasks result does not parse: %w", err)
	}
	if got := newTasks.phaseByNumber(n); got == nil || !got.Collapsed || got.CollapsedCount != len(phase.Rows) {
		return fmt.Errorf("collapsed heading for phase %d does not re-parse as collapsed", n)
	}
	*tasks, *archive = *newTasks, *newArchive
	return nil
}

func (f *TaskFile) phaseByNumber(n int) *Phase {
	for _, p := range f.Phases {
		if p.Number == n {
			return p
		}
	}
	return nil
}
