package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

func init() {
	register("start", command{
		summary: "start N: set a task ACTIVE and move its PRD from backlog/ to active/",
		run:     runStart,
	})
}

// stateResult is the one-line JSON a state-changing command prints.
type stateResult struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	PRDMoved bool   `json:"prdMoved"`
	PRDPath  string `json:"prdPath"`
}

var startedPrefixRe = regexp.MustCompile(`^Started [0-9]{4}-[0-9]{2}-[0-9]{2}(?:; ?|$)`)

// startNotes returns notes with a leading "Started date" segment. An existing
// leading "Started" segment is replaced, not stacked.
func startNotes(notes, date string) string {
	rest := strings.TrimSpace(startedPrefixRe.ReplaceAllString(notes, ""))
	if rest == "" {
		return "Started " + date
	}
	return "Started " + date + "; " + rest
}

func runStart(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	fs, o := stateFlags("start", stderr)
	if code := o.parse(fs, args, stderr); code != 0 {
		return code
	}
	res, err := doStart(o)
	if err != nil {
		fmt.Fprintln(stderr, "norman-state start:", err)
		return 1
	}
	return printResult(stdout, stderr, res)
}

func printResult(stdout, stderr io.Writer, res stateResult) int {
	if err := json.NewEncoder(stdout).Encode(res); err != nil {
		fmt.Fprintln(stderr, "norman-state:", err)
		return 1
	}
	return 0
}

func doStart(o *stateOpts) (stateResult, error) {
	s, row, err := loadTaskRow(o.dir, o.id)
	if err != nil {
		return stateResult{}, err
	}
	defer s.Close()
	switch row.Kind {
	case StatusTodo, StatusBlocked, StatusPartial:
	default:
		return stateResult{}, fmt.Errorf("task %s is %s; only TODO, BLOCKED or PARTIAL tasks can be started", o.id, row.Status)
	}

	var oldRel, newRel string // prds-relative, slash separated
	if row.PRDPath != "" {
		clean := path.Clean(filepath.ToSlash(row.PRDPath))
		if strings.HasPrefix(clean, "backlog/") {
			if path.Dir(clean) != "backlog" {
				return stateResult{}, fmt.Errorf("PRD link %q must name a file directly under backlog/", row.PRDPath)
			}
			oldRel, newRel = clean, "active/"+path.Base(clean)
			// The root checks refuse a backlog/ or active/ that is a symlink
			// leaving prds/. git mv below works by absolute path outside the
			// root, so these checks are advisory against a symlink swapped in
			// after them.
			if _, err := s.r.Lstat(newRel); err == nil {
				return stateResult{}, fmt.Errorf("%s already exists; refusing to overwrite it", newRel)
			} else if !errors.Is(err, os.ErrNotExist) {
				return stateResult{}, fmt.Errorf("%s: %w", newRel, err)
			}
			// A missing source is left to git mv to report.
			if _, err := s.r.Lstat(oldRel); err != nil && !errors.Is(err, os.ErrNotExist) {
				return stateResult{}, fmt.Errorf("%s: %w", oldRel, err)
			}
		}
	}

	row.SetStatus("ACTIVE")
	row.SetNotes(startNotes(row.Notes, o.date))
	if oldRel != "" {
		for _, r := range s.file.RowsLinking(oldRel) {
			r.SetPRD(r.PRDText, newRel)
		}
	}
	if err := s.unchanged(); err != nil {
		return stateResult{}, err
	}
	prds := s.Prds
	createdActive := false
	removeActive := func() {
		if createdActive {
			_ = s.r.Remove("active") // only succeeds when still empty
		}
	}
	if oldRel != "" {
		if createdActive, err = ensureDir(s.r, "active"); err != nil {
			return stateResult{}, err
		}
		if err := gitMv(s.Root, filepath.Join(prds, filepath.FromSlash(oldRel)), filepath.Join(prds, filepath.FromSlash(newRel))); err != nil {
			removeActive()
			return stateResult{}, err
		}
	}
	// Re-check right before writing; any failure from here undoes the move.
	testHook("start.before-recheck")
	err = s.unchanged()
	if err == nil {
		err = SaveTasks(s.r, tasksName, s.file)
	}
	if err != nil {
		if oldRel != "" {
			if rerr := gitMv(s.Root, filepath.Join(prds, filepath.FromSlash(newRel)), filepath.Join(prds, filepath.FromSlash(oldRel))); rerr != nil {
				return stateResult{}, fmt.Errorf("%w; moving the PRD back also failed: %v", err, rerr)
			}
			removeActive()
		}
		return stateResult{}, err
	}
	return stateResult{ID: row.ID, Status: row.Status, PRDMoved: oldRel != "", PRDPath: row.PRDPath}, nil
}
