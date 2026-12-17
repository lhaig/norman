package main

import (
	"fmt"
	"io"
	"strings"
)

func init() {
	register("block", command{
		summary: "block N --note TEXT: set a task BLOCKED with a note",
		run:     runBlock,
	})
}

// blockNotes returns note followed by any "needs:" clause already in notes,
// so blocking a task does not drop its dependencies.
func blockNotes(notes, note string) string {
	if needs := needsRe.FindString(notes); needs != "" && !strings.Contains(note, needs) {
		return note + "; " + needs
	}
	return note
}

func runBlock(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	fs, o := stateFlags("block", stderr)
	note := fs.String("note", "", "why the task is blocked (required)")
	if code := o.parse(fs, args, stderr); code != 0 {
		return code
	}
	if strings.TrimSpace(*note) == "" {
		fmt.Fprintln(stderr, "norman-state block: --note is required")
		return 2
	}
	if strings.ContainsAny(*note, "\r\n") {
		fmt.Fprintln(stderr, "norman-state block: --note must be a single line")
		return 2
	}
	res, err := doBlock(o, strings.TrimSpace(*note))
	if err != nil {
		fmt.Fprintln(stderr, "norman-state block:", err)
		return 1
	}
	return printResult(stdout, stderr, res)
}

func doBlock(o *stateOpts, note string) (stateResult, error) {
	s, row, err := loadTaskRow(o.dir, o.id)
	if err != nil {
		return stateResult{}, err
	}
	defer s.Close()
	if row.Kind == StatusDone {
		return stateResult{}, fmt.Errorf("task %s is already %s", o.id, row.Status)
	}
	row.SetStatus("BLOCKED")
	row.SetNotes(blockNotes(row.Notes, note))
	if err := s.unchanged(); err != nil {
		return stateResult{}, err
	}
	if err := SaveTasks(s.r, tasksName, s.file); err != nil {
		return stateResult{}, err
	}
	return stateResult{ID: row.ID, Status: row.Status, PRDPath: row.PRDPath}, nil
}
