package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
)

func init() {
	register("migrate", command{
		summary: "bring an older prds/ to the current layout [--apply] [--diff] [--json] [--dir ROOT]",
		run:     runMigrate,
	})
}

const (
	migTasks   = "TASKS.md"
	migArchive = "TASKS-archive.md"
	migConfig  = "config.md"
)

// migrateFolders are the folders a current prds/ layout has.
var migrateFolders = []string{"research", "backlog", "active", "done"}

// migrateResult is the --json output of migrate:
//
//	{"changes":[{"file","line","kind","id","detail"}],
//	 "decisions":[...same shape...],
//	 "folders":["research",...],      folders created (or to create)
//	 "gitkeep":["research",...],      folders that get an empty .gitkeep
//	 "config_add":[{"section","key","value","comment"}],
//	 "config_notes":["..."],
//	 "stats":{"rows_before","rows_after","phases_added","headings_normalised",
//	          "stubs_linked","statuses_mapped","decisions"},
//	 "nothing_to_do":bool, "applied":bool, "diff":"..."}
//
// Line numbers refer to the input file. Arrays are never null. decisions
// never count as something to do: migrate leaves those rows as they are.
type migrateResult struct {
	Changes     []migrateChange `json:"changes"`
	Decisions   []migrateChange `json:"decisions"`
	Folders     []string        `json:"folders"`
	Gitkeep     []string        `json:"gitkeep"`
	ConfigAdd   []upgradeAdd    `json:"config_add"`
	ConfigNotes []string        `json:"config_notes"`
	Stats       migrateStats    `json:"stats"`
	NothingToDo bool            `json:"nothing_to_do"`
	Applied     bool            `json:"applied"`
	Diff        string          `json:"diff,omitempty"`
}

func runMigrate(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	var apply, diff bool
	sd, asJSON, code := maintSetup("migrate", args, stderr, func(fs *flag.FlagSet) {
		fs.BoolVar(&apply, "apply", false, "write the changes")
		fs.BoolVar(&diff, "diff", false, "also print a unified diff of TASKS.md and TASKS-archive.md")
	})
	if code >= 0 {
		return code
	}
	defer sd.Close()
	fail := failer("migrate", stderr)
	res, err := migrate(sd.r, apply, diff)
	if err != nil {
		return fail(err)
	}
	if asJSON {
		return maintEmit("migrate", res, stdout, stderr)
	}
	printMigrate(stdout, res, apply)
	return 0
}

// migrateState is everything migrate read before it decides anything.
type migrateState struct {
	tasks, archive, config []byte
	archiveOK, configOK    bool
	cfg                    *Config
	cfgPlan                upgradePlan
}

// readMigrateState reads the three files.
func readMigrateState(r *os.Root) (*migrateState, error) {
	s := &migrateState{}
	var err error
	if s.tasks, err = r.ReadFile(migTasks); err != nil {
		return nil, fmt.Errorf("read %s: %w", migTasks, err)
	}
	read := func(name string) ([]byte, bool, error) {
		b, err := r.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("read %s: %w", name, err)
		}
		return b, true, nil
	}
	if s.archive, s.archiveOK, err = read(migArchive); err != nil {
		return nil, err
	}
	if s.config, s.configOK, err = read(migConfig); err != nil {
		return nil, err
	}
	if s.configOK {
		s.cfg = ParseConfig(s.config)
		s.cfgPlan = buildUpgradePlan(s.cfg)
	}
	return s, nil
}

// unchanged reports whether the three files hold the bytes that were read.
func (s *migrateState) unchanged(r *os.Root) bool {
	for _, c := range []struct {
		name string
		want []byte
		ok   bool
	}{{migTasks, s.tasks, true}, {migArchive, s.archive, s.archiveOK}, {migConfig, s.config, s.configOK}} {
		got, err := r.ReadFile(c.name)
		switch {
		case c.ok && (err != nil || !bytes.Equal(got, c.want)):
			return false
		case !c.ok && !errors.Is(err, fs.ErrNotExist):
			return false
		}
	}
	return true
}

func migrate(r *os.Root, apply, wantDiff bool) (*migrateResult, error) {
	st, err := readMigrateState(r)
	if err != nil {
		return nil, err
	}
	plan, err := planMigrate(st.tasks, st.archive)
	if err != nil {
		return nil, err
	}
	res := &migrateResult{
		Changes: nonNil(plan.Changes), Decisions: nonNil(plan.Decisions), Folders: []string{}, Gitkeep: []string{},
		ConfigAdd: []upgradeAdd{}, ConfigNotes: []string{}, Stats: plan.Stats,
	}
	for _, d := range migrateFolders {
		if _, err := r.Lstat(d); errors.Is(err, fs.ErrNotExist) {
			res.Folders = append(res.Folders, d)
			res.Gitkeep = append(res.Gitkeep, d)
			continue
		} else if err != nil {
			return nil, fmt.Errorf("check %s/: %w", d, err)
		}
		if _, err := r.Lstat(d + "/.gitkeep"); errors.Is(err, fs.ErrNotExist) {
			res.Gitkeep = append(res.Gitkeep, d)
		} else if err != nil {
			return nil, fmt.Errorf("check %s/.gitkeep: %w", d, err)
		}
	}
	switch {
	case !st.configOK:
		res.ConfigNotes = append(res.ConfigNotes, "config.md not found; config step skipped (run norman plan or import to create it)")
	default:
		res.ConfigAdd = st.cfgPlan.Add
		if t := st.cfgPlan.TextLines; len(t) > 0 {
			res.ConfigNotes = append(res.ConfigNotes, textLinesNote(t))
		}
		for _, f := range st.cfgPlan.Correct {
			res.ConfigNotes = append(res.ConfigNotes, fmt.Sprintf("invalid value left alone: %s: %q (%s); run norman-state upgrade --apply --fix-invalid", f.Key, f.From, f.Reason))
		}
	}
	res.NothingToDo = !plan.changed() && len(res.Folders) == 0 && len(res.Gitkeep) == 0 && len(res.ConfigAdd) == 0
	if wantDiff {
		res.Diff = unifiedDiff(migTasks, st.tasks, plan.Tasks) + unifiedDiff(migArchive, st.archive, plan.Archive)
	}
	if !apply || res.NothingToDo {
		return res, nil
	}

	var newConfig []byte
	if st.configOK && len(res.ConfigAdd) > 0 {
		applyUpgradePlan(st.cfg, st.cfgPlan, false)
		newConfig = st.cfg.Bytes()
	}

	testHook("migrate.before-recheck")
	// WriteFileAtomic does not lock: recheck all three files before the first
	// write, so a concurrent edit leaves nothing half migrated.
	if !st.unchanged(r) {
		return nil, errors.New("prds/ changed while migrating; nothing written")
	}
	if err := writeMigrated(r, st, plan, res.Folders, res.Gitkeep, newConfig); err != nil {
		return nil, err
	}
	res.Applied = true
	return res, nil
}

func nonNil(c []migrateChange) []migrateChange {
	if c == nil {
		return []migrateChange{}
	}
	return c
}

// writeMigrated writes the archive, TASKS.md, the missing folders, the missing
// .gitkeep files and then config.md. When a step fails it undoes the earlier ones.
func writeMigrated(r *os.Root, st *migrateState, plan *migratePlan, folders, gitkeep []string, newConfig []byte) error {
	var undo []func() error
	rollback := func(cause error) error {
		var errs []string
		for _, u := range slices.Backward(undo) {
			if err := u(); err != nil {
				errs = append(errs, err.Error())
			}
		}
		if len(errs) > 0 {
			return fmt.Errorf("%w; also failed to undo: %s", cause, strings.Join(errs, "; "))
		}
		return fmt.Errorf("%w (earlier writes undone)", cause)
	}
	if st.archiveOK && !bytes.Equal(plan.Archive, st.archive) {
		if err := WriteFileAtomic(r, migArchive, plan.Archive, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", migArchive, err)
		}
		undo = append(undo, func() error { return restoreFile(r, migArchive, st.archive, true) })
	}
	if !bytes.Equal(plan.Tasks, st.tasks) {
		if err := WriteFileAtomic(r, migTasks, plan.Tasks, 0o644); err != nil {
			return rollback(fmt.Errorf("write %s: %w", migTasks, err))
		}
		undo = append(undo, func() error { return restoreFile(r, migTasks, st.tasks, true) })
	}
	for _, d := range folders {
		made, err := ensureDir(r, d)
		if err != nil {
			return rollback(err)
		}
		if made {
			undo = append(undo, func() error { return removeCreatedDir(r, d) })
		}
	}
	for _, d := range gitkeep {
		made, err := ensureGitkeep(r, d)
		if err != nil {
			return rollback(err)
		}
		if made {
			undo = append(undo, func() error { return r.Remove(d + "/.gitkeep") })
		}
	}
	if newConfig != nil {
		if err := WriteFileAtomic(r, migConfig, newConfig, 0o644); err != nil {
			return rollback(fmt.Errorf("write %s: %w", migConfig, err))
		}
	}
	return nil
}

func printMigrate(w io.Writer, res *migrateResult, apply bool) {
	verb := "would"
	if res.Applied {
		verb = "did"
	}
	byFile := map[string][]migrateChange{}
	var files []string
	for _, c := range res.Changes {
		if _, ok := byFile[c.File]; !ok {
			files = append(files, c.File)
		}
		byFile[c.File] = append(byFile[c.File], c)
	}
	for _, f := range files {
		fmt.Fprintf(w, "%s:\n", f)
		for _, kind := range changeKinds {
			for _, c := range byFile[f] {
				if c.Kind != kind {
					continue
				}
				id := ""
				if c.ID != "" {
					id = " " + c.ID
				}
				fmt.Fprintf(w, "  %s: line %d%s: %s\n", kind, c.Line, id, c.Detail)
			}
		}
	}
	for _, d := range res.Folders {
		fmt.Fprintf(w, "folder: %s create prds/%s/\n", verb, d)
	}
	for _, d := range res.Gitkeep {
		fmt.Fprintf(w, "file: %s create prds/%s/.gitkeep\n", verb, d)
	}
	for _, a := range res.ConfigAdd {
		fmt.Fprintf(w, "config: %s add %s: %s (under ## %s)\n", verb, a.Key, a.Value, a.Section)
	}
	for _, n := range res.ConfigNotes {
		fmt.Fprintf(w, "config: %s\n", n)
	}
	if len(res.Decisions) > 0 {
		fmt.Fprintln(w, "needs a decision (left as they are):")
		for _, d := range res.Decisions {
			id := ""
			if d.ID != "" {
				id = " " + d.ID
			}
			fmt.Fprintf(w, "  %s:%d%s: %s\n", d.File, d.Line, id, d.Detail)
		}
	}
	if res.Diff != "" {
		fmt.Fprint(w, res.Diff)
	}
	s := res.Stats
	switch {
	case res.NothingToDo:
		fmt.Fprintln(w, "nothing to do")
	case res.Applied:
		fmt.Fprintf(w, "migrated: %d task rows, %d statuses mapped, %d headings renumbered, %d phases added, %d stubs linked\n",
			s.RowsAfter, s.StatusesMapped, s.HeadingsNormalised, s.PhasesAdded, s.StubsLinked)
	case !apply:
		fmt.Fprintln(w, "dry run: re-run with --apply to write")
	}
}
