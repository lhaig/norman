package main

import (
	"fmt"
	"io"
	"strings"
)

func init() {
	register("status", command{
		summary: "print a per-phase summary of prds/TASKS.md [--dir D] [--json]",
		run: func(args []string, _ io.Reader, stdout, stderr io.Writer) int {
			return runReadCommand("status", args, stdout, stderr,
				func(tasks, _ *TaskFile, asJSON bool, w io.Writer) error {
					r := computeStatus(tasks)
					if asJSON {
						return writeJSON(w, r)
					}
					_, err := io.WriteString(w, r.text())
					return err
				})
		},
	})
}

// statusReport is the JSON output of "norman-state status --json".
//
// Fields:
//
//	phases  array, one entry per phase in file order:
//	  number     int     phase number
//	  name       string  phase name, without the "N tasks completed" suffix
//	  collapsed  bool    true when the phase was collapsed into the archive
//	  counts     object  task counts keyed TODO, ACTIVE, DONE, BLOCKED,
//	                     PARTIAL, UNKNOWN (all keys always present); for a
//	                     collapsed phase DONE equals the collapsed task count
//	  total      int     sum of counts
//	counts  object  the same keys, summed over all phases
//	total   int     sum of all counts
//	warnings  array of string, present only when non-empty
type statusReport struct {
	Phases []phaseStatus  `json:"phases"`
	Counts map[string]int `json:"counts"`
	Total  int            `json:"total"`
	// Warnings lists problems that do not stop the command, such as task rows
	// outside any phase. Omitted when empty.
	Warnings []string `json:"warnings,omitempty"`
}

type phaseStatus struct {
	Number    int            `json:"number"`
	Name      string         `json:"name"`
	Collapsed bool           `json:"collapsed"`
	Counts    map[string]int `json:"counts"`
	Total     int            `json:"total"`
}

var statusKinds = []StatusKind{StatusTodo, StatusActive, StatusDone, StatusBlocked, StatusPartial, StatusUnknown}

func newCounts() map[string]int {
	m := make(map[string]int, len(statusKinds))
	for _, k := range statusKinds {
		m[k.String()] = 0
	}
	return m
}

// computeStatus summarises tasks per phase.
func computeStatus(tasks *TaskFile) statusReport {
	r := statusReport{Phases: []phaseStatus{}, Counts: newCounts()}
	for _, p := range tasks.Phases {
		ps := phaseStatus{Number: p.Number, Name: p.Name, Collapsed: p.Collapsed, Counts: newCounts()}
		if p.Collapsed {
			ps.Counts[StatusDone.String()] = p.CollapsedCount
		}
		for _, row := range p.Rows {
			ps.Counts[row.Kind.String()]++
		}
		for k, n := range ps.Counts {
			ps.Total += n
			r.Counts[k] += n
		}
		r.Total += ps.Total
		r.Phases = append(r.Phases, ps)
	}
	if w := tasks.UnphasedWarning(); w != "" {
		r.Warnings = []string{w}
	}
	return r
}

func countsText(c map[string]int) string {
	parts := make([]string, 0, len(statusKinds))
	for _, k := range statusKinds {
		parts = append(parts, fmt.Sprintf("%s=%d", strings.ToLower(k.String()), c[k.String()]))
	}
	return strings.Join(parts, " ")
}

// text renders one line per phase plus a total line.
func (r statusReport) text() string {
	var b strings.Builder
	for _, p := range r.Phases {
		name := p.Name
		if p.Collapsed {
			name += " (collapsed)"
		}
		fmt.Fprintf(&b, "Phase %d: %s  %d/%d done  %s\n", p.Number, name, p.Counts["DONE"], p.Total, countsText(p.Counts))
	}
	fmt.Fprintf(&b, "Total: %d/%d done  %s\n", r.Counts["DONE"], r.Total, countsText(r.Counts))
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "Warning: %s\n", w)
	}
	return b.String()
}
