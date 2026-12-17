package main

import (
	"fmt"
	"io"
	"strings"
)

func init() {
	register("next", command{
		summary: "list ready, resumable, blocked and waiting tasks [--dir D] [--json]",
		run: func(args []string, _ io.Reader, stdout, stderr io.Writer) int {
			return runReadCommand("next", args, stdout, stderr,
				func(tasks, archive *TaskFile, asJSON bool, w io.Writer) error {
					r := computeNext(tasks, archive)
					if asJSON {
						return writeJSON(w, r)
					}
					_, err := io.WriteString(w, r.text())
					return err
				})
		},
	})
}

// nextReport is the JSON output of "norman-state next --json". Every list is
// always present and encodes as [] when empty. Rows are in TASKS.md order.
// DONE rows are not listed.
//
//	ready    TODO rows whose needs: ids are all DONE (in TASKS.md or the archive)
//	resume   ACTIVE rows, to be resumed
//	blocked  BLOCKED rows
//	waiting  TODO rows that are not ready, because a dependency is not DONE
//	         (waiting_on) or exists nowhere (unresolved)
//	other    PARTIAL and UNKNOWN rows, which are neither ready nor resumable
//	warnings array of string, present only when non-empty (task rows outside a phase)
//
// Each entry (taskRef) has the fields:
//
//	id          string    task id, for example "2.2"
//	phase       int       phase number
//	phase_name  string    phase name
//	task        string    task description
//	prd_path    string    PRD link target, empty when the PRD cell is no link
//	status      string    verbatim Status cell
//	notes       string    verbatim Notes cell, unescaped
//	waiting_on  []string  needs ids found but not DONE
//	unresolved  []string  needs ids found in neither file
type nextReport struct {
	Ready   []taskRef `json:"ready"`
	Resume  []taskRef `json:"resume"`
	Blocked []taskRef `json:"blocked"`
	Waiting []taskRef `json:"waiting"`
	Other   []taskRef `json:"other"`
	// Warnings is omitted when empty; see statusReport.
	Warnings []string `json:"warnings,omitempty"`
}

type taskRef struct {
	ID         string   `json:"id"`
	Phase      int      `json:"phase"`
	PhaseName  string   `json:"phase_name"`
	Task       string   `json:"task"`
	PRDPath    string   `json:"prd_path"`
	Status     string   `json:"status"`
	Notes      string   `json:"notes"`
	WaitingOn  []string `json:"waiting_on"`
	Unresolved []string `json:"unresolved"`
}

// computeNext classifies the rows of tasks. Dependencies are looked up once
// each in tasks and then archive (which may be nil); only DONE satisfies one.
func computeNext(tasks, archive *TaskFile) nextReport {
	r := nextReport{Ready: []taskRef{}, Resume: []taskRef{}, Blocked: []taskRef{}, Waiting: []taskRef{}, Other: []taskRef{}}
	for _, p := range tasks.Phases {
		for _, row := range p.Rows {
			ref := taskRef{
				ID: row.ID, Phase: p.Number, PhaseName: p.Name, Task: row.Task,
				PRDPath: row.PRDPath, Status: row.Status, Notes: row.Notes,
				WaitingOn: []string{}, Unresolved: []string{},
			}
			switch row.Kind {
			case StatusActive:
				r.Resume = append(r.Resume, ref)
			case StatusBlocked:
				r.Blocked = append(r.Blocked, ref)
			case StatusTodo:
				for _, id := range row.Needs {
					dep, _, found := FindTask(id, tasks, archive)
					switch {
					case !found:
						ref.Unresolved = append(ref.Unresolved, id)
					case dep.Kind != StatusDone:
						ref.WaitingOn = append(ref.WaitingOn, id)
					}
				}
				if len(ref.Unresolved) == 0 && len(ref.WaitingOn) == 0 {
					r.Ready = append(r.Ready, ref)
				} else {
					r.Waiting = append(r.Waiting, ref)
				}
			case StatusDone:
				// finished rows are not listed
			default:
				r.Other = append(r.Other, ref)
			}
		}
	}
	if w := tasks.UnphasedWarning(); w != "" {
		r.Warnings = []string{w}
	}
	return r
}

// text renders each non-empty section with one line per task.
func (r nextReport) text() string {
	var b strings.Builder
	section := func(title string, refs []taskRef, detail func(taskRef) string) {
		if len(refs) == 0 {
			return
		}
		fmt.Fprintf(&b, "%s:\n", title)
		for _, t := range refs {
			fmt.Fprintf(&b, "  %s  %s%s\n", t.ID, t.Task, detail(t))
		}
	}
	none := func(taskRef) string { return "" }
	section("Ready", r.Ready, none)
	section("Resume", r.Resume, none)
	section("Blocked", r.Blocked, func(t taskRef) string {
		if t.Notes == "" {
			return ""
		}
		return " (" + t.Notes + ")"
	})
	section("Waiting", r.Waiting, func(t taskRef) string {
		var parts []string
		if len(t.WaitingOn) > 0 {
			parts = append(parts, "waiting on "+strings.Join(t.WaitingOn, ", "))
		}
		if len(t.Unresolved) > 0 {
			parts = append(parts, "unresolved "+strings.Join(t.Unresolved, ", "))
		}
		return " (" + strings.Join(parts, "; ") + ")"
	})
	section("Other", r.Other, func(t taskRef) string { return " (" + t.Status + ")" })
	if b.Len() == 0 {
		b.WriteString("No tasks.\n")
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "Warning: %s\n", w)
	}
	return b.String()
}
