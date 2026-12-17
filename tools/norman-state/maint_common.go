package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// strs returns s, or an empty non-nil slice, so JSON shows [] not null.
func strs(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// maintSetup parses the flags shared by config-check, upgrade and prune
// (--dir, --json) plus any added by extra, rejects stray arguments, and runs
// the preflight. On success it returns the open prds directory (the caller
// must Close it) and code -1; otherwise code is the exit status (2 for usage
// errors, 1 for refusals) and the message is already on stderr.
func maintSetup(name string, args []string, stderr io.Writer, extra func(*flag.FlagSet)) (sd *stateDir, asJSON bool, code int) {
	var jsonOut *bool
	dir, fset, err := parseDirFlags(name, args, stderr, func(fs *flag.FlagSet) {
		jsonOut = fs.Bool("json", false, "emit JSON")
		if extra != nil {
			extra(fs)
		}
	})
	if err != nil {
		return nil, false, 2
	}
	if fset.NArg() > 0 {
		fmt.Fprintf(stderr, "%s: unexpected arguments\n", name)
		return nil, false, 2
	}
	sd, err = resolveRepo(dir)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return nil, false, 1
	}
	return sd, *jsonOut, -1
}

// maintEmit prints v as JSON and returns the exit status.
func maintEmit(name string, v any, stdout, stderr io.Writer) int {
	if err := writeJSON(stdout, v); err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return 1
	}
	return 0
}

// restoreFile puts name back to its state before a command wrote it: the
// original bytes when it existed, removed when it did not.
func restoreFile(r *os.Root, name string, orig []byte, existed bool) error {
	if existed {
		return WriteFileAtomic(r, name, orig, 0o644)
	}
	if err := r.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
