package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var dateRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// gitRun runs git with the given arguments in dir and returns its trimmed
// standard output. It is the only place the package starts a process: the
// binary is fixed, the arguments are a vector (never a shell string), and
// LC_ALL=C keeps git's messages independent of the user's locale. On failure
// the error text is git's standard error.
func gitRun(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return strings.TrimSpace(out.String()), nil
}

// repoDirFlag registers the --dir flag every command shares. It names the
// repository root (prds/ lives under it); empty means the work tree that
// contains the current directory.
func repoDirFlag(fs *flag.FlagSet, dir *string) {
	fs.StringVar(dir, "dir", "", "repository root (default: git repository containing the current directory)")
}

// parseDirFlags parses args with a FlagSet holding --dir plus whatever extra
// registers, and returns the --dir value and the parsed set.
func parseDirFlags(name string, args []string, stderr io.Writer, extra func(*flag.FlagSet)) (dir string, fset *flag.FlagSet, err error) {
	fset = flag.NewFlagSet(name, flag.ContinueOnError)
	fset.SetOutput(stderr)
	repoDirFlag(fset, &dir)
	if extra != nil {
		extra(fset)
	}
	err = fset.Parse(args)
	return dir, fset, err
}

// failer returns the error reporter of a command: it prints
// "norman-state <name>: err" and yields exit status 1.
func failer(name string, stderr io.Writer) func(error) int {
	return func(err error) int {
		fmt.Fprintf(stderr, "norman-state %s: %v\n", name, err)
		return 1
	}
}

// resolveRepo finds the top level of the git work tree for dir (the current
// directory when dir is empty) and returns it with its prds directory. It
// fails when dir does not exist, is outside a work tree, or the repository
// has no prds/ directory.
func resolveRepo(dir string) (root, prds string, err error) {
	if dir == "" {
		dir = "."
	} else if info, serr := os.Stat(dir); serr != nil || !info.IsDir() {
		return "", "", fmt.Errorf("directory %s does not exist", dir)
	}
	root, err = gitRun(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", fmt.Errorf("%s is not inside a git work tree: %w", dir, err)
	}
	prds = filepath.Join(root, "prds")
	info, err := os.Stat(prds)
	if err != nil || !info.IsDir() {
		return "", "", fmt.Errorf("no prds/ directory in %s", root)
	}
	return root, prds, nil
}

// gitMv runs "git mv from to" in the work tree at root, so the index follows
// the file. Both paths must be absolute.
func gitMv(root, from, to string) error {
	if !filepath.IsAbs(from) || !filepath.IsAbs(to) {
		return fmt.Errorf("git mv: paths must be absolute: %q, %q", from, to)
	}
	if _, err := gitRun(root, "mv", "--", from, to); err != nil {
		return fmt.Errorf("git mv %s %s: %w", from, to, err)
	}
	return nil
}

// loadState loads TASKS.md and TASKS-archive.md from prdsDir. A missing
// archive yields a nil archive; a missing TASKS.md or a malformed file is an
// error.
func loadState(prdsDir string) (tasks, archive *TaskFile, err error) {
	tasks, err = LoadTasks(filepath.Join(prdsDir, "TASKS.md"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("no TASKS.md in %s", prdsDir)
	}
	if err != nil {
		return nil, nil, err
	}
	archive, err = LoadTasks(filepath.Join(prdsDir, "TASKS-archive.md"))
	if errors.Is(err, os.ErrNotExist) {
		return tasks, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return tasks, archive, nil
}

// runReadCommand is the shared body of the read-only commands: it parses
// --dir and --json, locates and loads the state, and hands it to render. Flag
// errors return 2; state errors print "norman-state <name>: ..." and return 1.
func runReadCommand(name string, args []string, stdout, stderr io.Writer,
	render func(tasks, archive *TaskFile, asJSON bool, w io.Writer) error) int {
	var asJSON *bool
	dir, fset, err := parseDirFlags(name, args, stderr, func(fs *flag.FlagSet) {
		asJSON = fs.Bool("json", false, "print JSON")
	})
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fset.NArg() > 0 {
		fmt.Fprintf(stderr, "norman-state %s: unexpected argument %q\n", name, fset.Arg(0))
		return 2
	}
	_, prdsDir, err := resolveRepo(dir)
	if err == nil {
		var tasks, archive *TaskFile
		if tasks, archive, err = loadState(prdsDir); err == nil {
			err = render(tasks, archive, *asJSON, stdout)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "norman-state %s: %v\n", name, err)
		return 1
	}
	return 0
}

// writeJSON writes v as indented JSON with a trailing newline.
func writeJSON(w io.Writer, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

// stateOpts holds the flags shared by the state-changing commands.
type stateOpts struct {
	dir  string
	date string
	id   string
}

// stateFlags builds a FlagSet with --dir and --date. The caller adds its own
// flags, calls Parse, then validates with opts.finish.
func stateFlags(name string, stderr io.Writer) (*flag.FlagSet, *stateOpts) {
	o := &stateOpts{}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	repoDirFlag(fs, &o.dir)
	fs.StringVar(&o.date, "date", time.Now().Format("2006-01-02"), "date to record, YYYY-MM-DD")
	return fs, o
}

// parse parses args and validates the shared flags. It returns 0 on success
// or the exit code to use, after reporting the problem on stderr.
func (o *stateOpts) parse(fs *flag.FlagSet, args []string, stderr io.Writer) int {
	// The flag package stops at the first positional, so parse again after
	// each one to accept flags on either side of the task id.
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if err := o.finish(pos); err != nil {
		fmt.Fprintf(stderr, "norman-state %s: %v\n", fs.Name(), err)
		return 2
	}
	return 0
}

// finish validates the parsed flags and takes the single positional task id.
func (o *stateOpts) finish(pos []string) error {
	if !dateRe.MatchString(o.date) {
		return fmt.Errorf("--date must be YYYY-MM-DD, got %q", o.date)
	}
	if len(pos) != 1 {
		return fmt.Errorf("expected exactly one task id, got %d arguments", len(pos))
	}
	o.id = pos[0]
	return nil
}

// tasksState is TASKS.md as read at the start of a command.
type tasksState struct {
	root, path string
	raw        []byte
	file       *TaskFile
}

// loadTasksState resolves the repo for dir and reads prds/TASKS.md.
func loadTasksState(dir string) (*tasksState, error) {
	root, prds, err := resolveRepo(dir)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(prds, "TASKS.md")
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	f, err := ParseTasks(raw)
	if err != nil {
		return nil, err
	}
	return &tasksState{root: root, path: path, raw: raw, file: f}, nil
}

// loadTaskRow reads TASKS.md for dir and finds the row with the given id.
func loadTaskRow(dir, id string) (*tasksState, *Row, error) {
	s, err := loadTasksState(dir)
	if err != nil {
		return nil, nil, err
	}
	row := s.file.Row(id)
	if row == nil {
		return nil, nil, fmt.Errorf("task %s not found in TASKS.md", id)
	}
	return s, row, nil
}

// unchanged fails if TASKS.md no longer holds the bytes that were read.
func (s *tasksState) unchanged() error {
	now, err := os.ReadFile(filepath.Clean(s.path))
	if err != nil {
		return fmt.Errorf("re-read %s: %w", s.path, err)
	}
	if !bytes.Equal(now, s.raw) {
		return errors.New("TASKS.md changed while the command was running; nothing was written")
	}
	return nil
}
