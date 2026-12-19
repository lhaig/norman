package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// testHook is a test seam, a no-op in production. Tests replace it to change
// a file at a named point and so race a command's compare-before-write
// rechecks. The points are:
//
//	done.before-checks          done: state read, nothing written yet
//	done.before-progress-check  done: archive and TASKS.md written, progress.md not
//	migrate.before-recheck      migrate: TASKS.md, archive and config.md built, before the recheck of all three
//	prune.before-recheck        prune: both files built, before the recheck
//	start.before-recheck        start: PRD moved, before the TASKS.md recheck
//	upgrade.before-recheck      upgrade: config.md built, before the recheck
var testHook = func(point string) {}

var dateRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// gitRun runs git with the given arguments in dir and returns its trimmed
// standard output. It is the only place the package starts a process: the
// binary is fixed, the arguments are a vector (never a shell string), and
// LC_ALL=C keeps git's messages independent of the user's locale. On failure
// the error text is git's standard error.
func gitRun(dir string, args ...string) (string, error) {
	// #nosec G204 G702 -- fixed git binary, argument vector, no shell; arguments are subcommands and repo-relative or repo-resolved paths
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(errBuf.String()); msg != "" {
			return "", errors.New(msg)
		}
		// No stderr: git never ran, e.g. cmd.Dir does not exist. Keep the
		// cause so callers can test it with errors.Is.
		return "", err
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

// stateDir is an open prds/ directory. Every read and write of a state file
// goes through r, an os.Root, so a name that is absolute, contains "..", or
// passes through a symlink that leaves prds/ is refused instead of followed.
// Names given to r are relative to prds/ and slash separated.
type stateDir struct {
	Root string // git work tree top level
	Prds string // absolute path of prds/ (used for messages and for git)
	r    *os.Root
}

// Close releases the directory handle.
func (sd *stateDir) Close() error { return sd.r.Close() }

// resolveRepo finds the top level of the git work tree for dir (the current
// directory when dir is empty) and opens its prds directory. Everything after
// the top level is found works from git's answer, not from dir. It fails when
// dir does not exist, is outside a work tree, or the repository has no prds/
// directory. The caller must Close the result.
func resolveRepo(dir string) (*stateDir, error) {
	if dir == "" {
		dir = "."
	}
	// git runs with dir as its working directory, so a missing or non-directory
	// dir fails here; no separate stat of the raw flag value is needed.
	root, err := gitRun(dir, "rev-parse", "--show-toplevel")
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, fmt.Errorf("directory %s does not exist", dir)
	}
	if err != nil {
		return nil, fmt.Errorf("%s is not inside a git work tree: %w", dir, err)
	}
	prds := filepath.Join(root, "prds")
	r, err := os.OpenRoot(prds)
	if err != nil {
		return nil, fmt.Errorf("no prds/ directory in %s", root)
	}
	return &stateDir{Root: root, Prds: prds, r: r}, nil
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

// loadState loads TASKS.md and TASKS-archive.md from sd. A missing
// archive yields a nil archive; a missing TASKS.md or a malformed file is an
// error.
func loadState(sd *stateDir) (tasks, archive *TaskFile, err error) {
	tasks, err = LoadTasks(sd.r, "TASKS.md")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("no TASKS.md in %s", sd.Prds)
	}
	if err != nil {
		return nil, nil, err
	}
	archive, err = LoadTasks(sd.r, "TASKS-archive.md")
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
	sd, err := resolveRepo(dir)
	if err == nil {
		defer sd.Close()
		var tasks, archive *TaskFile
		if tasks, archive, err = loadState(sd); err == nil {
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

// tasksState is TASKS.md as read at the start of a command. It owns the
// open prds/ directory; the caller must Close it.
type tasksState struct {
	*stateDir
	raw  []byte
	file *TaskFile
}

// tasksName is TASKS.md relative to prds/.
const tasksName = "TASKS.md"

// loadTasksState resolves the repo for dir and reads prds/TASKS.md.
func loadTasksState(dir string) (*tasksState, error) {
	sd, err := resolveRepo(dir)
	if err != nil {
		return nil, err
	}
	raw, err := sd.r.ReadFile(tasksName)
	if err != nil {
		_ = sd.Close()
		return nil, fmt.Errorf("read %s: %w", filepath.Join(sd.Prds, tasksName), err)
	}
	f, err := ParseTasks(raw)
	if err != nil {
		_ = sd.Close()
		return nil, err
	}
	return &tasksState{stateDir: sd, raw: raw, file: f}, nil
}

// loadTaskRow reads TASKS.md for dir and finds the row with the given id.
func loadTaskRow(dir, id string) (*tasksState, *Row, error) {
	s, err := loadTasksState(dir)
	if err != nil {
		return nil, nil, err
	}
	row := s.file.Row(id)
	if row == nil {
		_ = s.Close()
		if s.file.IsUnphased(id) {
			return nil, nil, fmt.Errorf("task %s is outside a '## Phase N:' heading in TASKS.md and cannot be edited; run norman-state migrate", id)
		}
		return nil, nil, fmt.Errorf("task %s not found in TASKS.md", id)
	}
	return s, row, nil
}

// unchanged fails if TASKS.md no longer holds the bytes that were read.
func (s *tasksState) unchanged() error {
	now, err := s.r.ReadFile(tasksName)
	if err != nil {
		return fmt.Errorf("re-read %s: %w", filepath.Join(s.Prds, tasksName), err)
	}
	if !bytes.Equal(now, s.raw) {
		return errors.New("TASKS.md changed while the command was running; nothing was written")
	}
	return nil
}

// ensureDir creates the directory name under r when it is missing (git does
// not track empty directories, so a fresh clone may lack prds/active/ or
// prds/done/) and puts an empty .gitkeep in it so git keeps the folder.
// created reports whether this call made the directory, so a caller that
// later fails can remove it again with removeCreatedDir. An existing
// directory is left as it is, with no .gitkeep added.
func ensureDir(r *os.Root, name string) (created bool, err error) {
	if _, err := r.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := r.Mkdir(name, 0o755); err != nil {
		return false, fmt.Errorf("create %s/: %w", name, err)
	}
	if _, err := ensureGitkeep(r, name); err != nil {
		_ = removeCreatedDir(r, name)
		return false, err
	}
	return true, nil
}

// ensureGitkeep creates an empty name/.gitkeep unless an entry of any kind is
// already there; an existing entry is never rewritten. created reports
// whether this call made the file.
func ensureGitkeep(r *os.Root, name string) (created bool, err error) {
	p := name + "/.gitkeep"
	if _, err := r.Lstat(p); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("check %s: %w", p, err)
	}
	f, err := r.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return false, nil // another writer made it first
	}
	if err != nil {
		return false, fmt.Errorf("create %s: %w", p, err)
	}
	if err := f.Close(); err != nil {
		_ = r.Remove(p) // nothing is left behind for the caller to undo
		return false, fmt.Errorf("create %s: %w", p, err)
	}
	return true, nil
}

// removeCreatedDir undoes ensureDir: it removes name/.gitkeep and then name.
// The directory is removed only while it is otherwise empty.
func removeCreatedDir(r *os.Root, name string) error {
	if err := r.Remove(name + "/.gitkeep"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return r.Remove(name)
}
