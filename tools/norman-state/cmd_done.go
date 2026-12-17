package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func init() {
	register("done", command{
		summary: "done N --note TEXT [--pattern TEXT]...: set a task DONE, move its PRD, collapse the phase, log progress",
		run:     runDone,
	})
}

// doneResult is the one-line JSON done prints: the stateResult fields plus
// whether the phase was collapsed and which phase the task is in.
type doneResult struct {
	stateResult
	Collapsed bool `json:"collapsed"`
	Phase     int  `json:"phase"`
}

// patternList is a repeatable string flag.
type patternList []string

func (p *patternList) String() string { return strings.Join(*p, "; ") }

func (p *patternList) Set(v string) error {
	*p = append(*p, v)
	return nil
}

const (
	progressName = "progress.md"
	archiveName  = "TASKS-archive.md"
)

func runDone(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	fs, o := stateFlags("done", stderr)
	note := fs.String("note", "", "summary of what was done (required)")
	var patterns patternList
	fs.Var(&patterns, "pattern", "pattern learned, recorded in progress.md (repeatable)")
	if code := o.parse(fs, args, stderr); code != 0 {
		return code
	}
	if strings.TrimSpace(*note) == "" {
		fmt.Fprintln(stderr, "norman-state done: --note is required")
		return 2
	}
	if strings.ContainsAny(*note, "\r\n") {
		fmt.Fprintln(stderr, "norman-state done: --note must be a single line")
		return 2
	}
	for i, p := range patterns {
		patterns[i] = strings.TrimSpace(p)
		if patterns[i] == "" || strings.ContainsAny(p, "\r\n") {
			fmt.Fprintln(stderr, "norman-state done: --pattern must be a non-empty single line")
			return 2
		}
	}
	res, err := doDone(o, strings.TrimSpace(*note), patterns)
	if err != nil {
		fmt.Fprintln(stderr, "norman-state done:", err)
		return 1
	}
	if err := json.NewEncoder(stdout).Encode(res); err != nil {
		fmt.Fprintln(stderr, "norman-state:", err)
		return 1
	}
	return 0
}

// gitMvFunc is gitMv; tests replace it to inject a failure.
var gitMvFunc = gitMv

// readExisting reads name, reporting whether it existed.
func readExisting(r *os.Root, name string) (data []byte, existed bool, err error) {
	data, err = r.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", name, err)
	}
	return data, true, nil
}

// unchangedFile fails if name no longer holds orig (or no longer is absent).
func unchangedFile(r *os.Root, name string, orig []byte, existed bool) error {
	cur, now, err := readExisting(r, name)
	if err != nil || now != existed || !bytes.Equal(cur, orig) {
		return fmt.Errorf("%s changed while the command was running; nothing was written", name)
	}
	return nil
}

func progressBlock(date string, row *Row, note string, patterns []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n## %s — %s %s — DONE\n\n- %s\n", date, row.ID, row.Task, note)
	for _, p := range patterns {
		fmt.Fprintf(&b, "- PATTERN: %s\n", p)
	}
	return b.String()
}

func doDone(o *stateOpts, note string, patterns []string) (doneResult, error) {
	s, row, err := loadTaskRow(o.dir, o.id)
	if err != nil {
		return doneResult{}, err
	}
	defer s.Close()
	switch row.Kind {
	case StatusActive, StatusTodo, StatusBlocked, StatusPartial:
	case StatusDone:
		return doneResult{}, fmt.Errorf("task %s is already %s", o.id, row.Status)
	default:
		return doneResult{}, fmt.Errorf("task %s has unrecognised status %q", o.id, row.Status)
	}

	archiveOrig, archiveExisted, err := readExisting(s.r, archiveName)
	if err != nil {
		return doneResult{}, err
	}
	archive, err := ParseTasks(archiveOrig)
	if err != nil {
		return doneResult{}, fmt.Errorf("%s: %w", archiveName, err)
	}
	progressOrig, progressExisted, err := readExisting(s.r, progressName)
	if err != nil {
		return doneResult{}, err
	}

	// Decide the PRD move in memory. Only TASKS.md rows keep a PRD open;
	// archived rows are DONE. Archive rows that still link active/ are not
	// rewritten.
	var oldRel, newRel string
	if row.PRDPath != "" {
		clean := path.Clean(filepath.ToSlash(row.PRDPath))
		if strings.HasPrefix(clean, "active/") && path.Dir(clean) == "active" {
			open := false
			for _, r := range s.file.RowsLinking(clean) {
				if r != row && r.Kind != StatusDone {
					open = true
				}
			}
			if !open {
				oldRel, newRel = clean, "done/"+path.Base(clean)
				if _, err := s.r.Lstat(newRel); err == nil {
					return doneResult{}, fmt.Errorf("%s already exists; refusing to overwrite it", newRel)
				} else if !errors.Is(err, fs.ErrNotExist) {
					return doneResult{}, fmt.Errorf("%s: %w", newRel, err)
				}
				if _, err := s.r.Lstat(oldRel); errors.Is(err, fs.ErrNotExist) {
					return doneResult{}, fmt.Errorf("PRD %s is missing; restore it or fix the link in TASKS.md, then run done again", oldRel)
				} else if err != nil {
					return doneResult{}, fmt.Errorf("%s: %w", oldRel, err)
				}
			}
		}
	}

	row.SetStatus("DONE (" + o.date + ")")
	row.SetNotes(note)
	if oldRel != "" {
		for _, r := range s.file.RowsLinking(oldRel) {
			r.SetPRD(r.PRDText, newRel)
		}
	}
	// CollapsePhase replaces *s.file, leaving row stale, so capture first.
	res := doneResult{
		stateResult: stateResult{ID: row.ID, Status: row.Status, PRDMoved: oldRel != "", PRDPath: row.PRDPath},
		Phase:       row.Phase,
	}
	block := progressBlock(o.date, row, note, patterns)
	if p := s.file.phaseByNumber(row.Phase); p != nil && phaseEligible(p) {
		if err := CollapsePhase(s.file, archive, row.Phase, o.date); err != nil {
			return doneResult{}, err
		}
		res.Collapsed = true
	}
	progress := progressOrig
	if len(progress) > 0 && progress[len(progress)-1] != '\n' {
		progress = append(progress[:len(progress):len(progress)], '\n')
	}
	progress = append(progress[:len(progress):len(progress)], block...)

	// Writes, with undo steps for everything already done.
	var undo []func() error
	rollback := func(cause error) error {
		var errs []error
		for i := len(undo) - 1; i >= 0; i-- {
			if uerr := undo[i](); uerr != nil {
				errs = append(errs, uerr)
			}
		}
		if len(errs) > 0 {
			return fmt.Errorf("%w; rollback also failed: %w", cause, errors.Join(errs...))
		}
		return cause
	}

	if err := s.unchanged(); err != nil {
		return doneResult{}, err
	}
	if err := unchangedFile(s.r, archiveName, archiveOrig, archiveExisted); err != nil {
		return doneResult{}, err
	}
	if oldRel != "" {
		// Git does not track empty directories, so done/ may be missing.
		if _, err := s.r.Lstat("done"); errors.Is(err, fs.ErrNotExist) {
			if err := s.r.Mkdir("done", 0o755); err != nil {
				return doneResult{}, fmt.Errorf("create done/: %w", err)
			}
			undo = append(undo, func() error { return s.r.Remove("done") })
		}
		oldAbs := filepath.Join(s.Prds, filepath.FromSlash(oldRel))
		newAbs := filepath.Join(s.Prds, filepath.FromSlash(newRel))
		if err := gitMvFunc(s.Root, oldAbs, newAbs); err != nil {
			return doneResult{}, rollback(err)
		}
		undo = append(undo, func() error {
			if err := gitMvFunc(s.Root, newAbs, oldAbs); err != nil {
				return fmt.Errorf("moving the PRD back: %w", err)
			}
			return nil
		})
		if err := s.unchanged(); err != nil {
			return doneResult{}, rollback(err)
		}
	}
	if res.Collapsed {
		if err := SaveTasks(s.r, archiveName, archive); err != nil {
			return doneResult{}, rollback(fmt.Errorf("write %s: %w", archiveName, err))
		}
		undo = append(undo, func() error { return restoreFile(s.r, archiveName, archiveOrig, archiveExisted) })
	}
	if err := SaveTasks(s.r, tasksName, s.file); err != nil {
		return doneResult{}, rollback(fmt.Errorf("write %s: %w", tasksName, err))
	}
	undo = append(undo, func() error { return WriteFileAtomic(s.r, tasksName, s.raw, 0o644) })
	if err := unchangedFile(s.r, progressName, progressOrig, progressExisted); err != nil {
		return doneResult{}, rollback(err)
	}
	if err := WriteFileAtomic(s.r, progressName, progress, 0o644); err != nil {
		return doneResult{}, rollback(fmt.Errorf("write %s: %w", progressName, err))
	}
	return res, nil
}
