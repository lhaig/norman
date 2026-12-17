package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

func init() {
	register("prune", command{
		summary: "collapse fully-DONE phases into TASKS-archive.md (dry run unless --apply)",
		run:     runPrune,
	})
}

// pruneNow supplies today's date for phases whose rows carry no DONE date.
// Tests replace it.
var pruneNow = time.Now

// prunePhase is one phase in the prune output.
type prunePhase struct {
	Number int    `json:"number"`
	Name   string `json:"name"`
	Tasks  int    `json:"tasks"`
	Date   string `json:"date"`
}

// pruneResult is the --json output of prune:
//
//	{"phases":[{"number","name","tasks","date"}],
//	 "collapsed":[{"number","name","tasks","date"}],
//	 "applied":bool}
//
// phases are the eligible (or --phase selected) phases; collapsed is the same
// list once written, else empty. The CLI never commits or runs the sweep: the
// orchestrator does both after a run with applied true.
type pruneResult struct {
	Phases    []prunePhase `json:"phases"`
	Collapsed []prunePhase `json:"collapsed"`
	Applied   bool         `json:"applied"`
}

// phaseList is a repeatable --phase flag that also accepts "1,2,3".
type phaseList []int

func (l *phaseList) String() string { return fmt.Sprint([]int(*l)) }

func (l *phaseList) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n < 0 {
			return fmt.Errorf("invalid phase number %q", part)
		}
		*l = append(*l, n)
	}
	return nil
}

func runPrune(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	var apply bool
	var only phaseList
	prds, asJSON, code := maintSetup("prune", args, stderr, func(fs *flag.FlagSet) {
		fs.BoolVar(&apply, "apply", false, "write the changes")
		fs.Var(&only, "phase", "phase number to collapse (repeatable or comma list; default all eligible)")
	})
	if code >= 0 {
		return code
	}
	res, err := prune(prds, only, apply, pruneNow().Format("2006-01-02"))
	if err != nil {
		fmt.Fprintf(stderr, "prune: %v\n", err)
		return 1
	}
	if asJSON {
		return maintEmit("prune", res, stdout, stderr)
	}
	if len(res.Phases) == 0 {
		fmt.Fprintln(stdout, "no fully-DONE phases to collapse")
		return 0
	}
	verb := "would collapse"
	if res.Applied {
		verb = "collapsed"
	}
	for _, p := range res.Phases {
		fmt.Fprintf(stdout, "%s: Phase %d: %s (%d tasks, completed %s)\n", verb, p.Number, p.Name, p.Tasks, p.Date)
	}
	if !res.Applied {
		fmt.Fprintln(stdout, "dry run: re-run with --apply to write")
	}
	return 0
}

// prune implements Mode 6 steps 1-3 for the prds directory. Both new files
// are built and validated in memory before either is written.
func prune(prds string, only []int, apply bool, today string) (pruneResult, error) {
	res := pruneResult{Phases: []prunePhase{}, Collapsed: []prunePhase{}}
	tasksPath := filepath.Join(prds, "TASKS.md")
	archivePath := filepath.Join(prds, "TASKS-archive.md")

	tasksOrig, err := maintRead(tasksPath)
	if err != nil {
		return res, fmt.Errorf("read TASKS.md: %w", err)
	}
	archiveOrig, err := maintRead(archivePath)
	archiveExisted := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return res, fmt.Errorf("read TASKS-archive.md: %w", err)
	}
	tasks, err := ParseTasks(tasksOrig)
	if err != nil {
		return res, fmt.Errorf("TASKS.md: %w", err)
	}
	archive, err := ParseTasks(archiveOrig)
	if err != nil {
		return res, fmt.Errorf("TASKS-archive.md: %w", err)
	}

	var chosen []*Phase
	eligible := EligiblePhases(tasks)
	if len(only) == 0 {
		chosen = eligible
	} else {
		for _, n := range only {
			i := slices.IndexFunc(eligible, func(p *Phase) bool { return p.Number == n })
			if i < 0 {
				return res, fmt.Errorf("phase %d is not eligible: it must exist, be uncollapsed, and have every task DONE", n)
			}
			if !slices.Contains(chosen, eligible[i]) {
				chosen = append(chosen, eligible[i])
			}
		}
	}
	for _, p := range chosen {
		res.Phases = append(res.Phases, prunePhase{p.Number, p.Name, len(p.Rows), PhaseDate(p, today)})
	}
	if !apply || len(chosen) == 0 {
		return res, nil
	}

	for _, p := range res.Phases {
		if err := CollapsePhase(tasks, archive, p.Number, today); err != nil {
			return res, err
		}
	}

	// WriteFileAtomic does not lock, so refuse if either file moved on.
	if cur, err := maintRead(tasksPath); err != nil || !bytes.Equal(cur, tasksOrig) {
		return res, errors.New("TASKS.md changed while pruning; nothing written")
	}
	cur, err := maintRead(archivePath)
	if archiveExisted && (err != nil || !bytes.Equal(cur, archiveOrig)) ||
		!archiveExisted && !errors.Is(err, fs.ErrNotExist) {
		return res, errors.New("TASKS-archive.md changed while pruning; nothing written")
	}

	if err := SaveTasks(archivePath, archive); err != nil {
		return res, fmt.Errorf("write TASKS-archive.md: %w", err)
	}
	if err := SaveTasks(tasksPath, tasks); err != nil {
		var rerr error
		if archiveExisted {
			rerr = WriteFileAtomic(archivePath, archiveOrig, 0o644)
		} else {
			rerr = os.Remove(archivePath)
		}
		if rerr != nil {
			return res, fmt.Errorf("write TASKS.md: %w; also failed to restore TASKS-archive.md: %v", err, rerr)
		}
		return res, fmt.Errorf("write TASKS.md: %w (archive restored)", err)
	}
	res.Applied = true
	res.Collapsed = slices.Clone(res.Phases)
	return res, nil
}
