package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// strs returns s, or an empty non-nil slice, so JSON shows [] not null.
func strs(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// maintRead reads a state file under prds/.
func maintRead(path string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(path))
}

// maintSetup parses the flags shared by config-check, upgrade and prune
// (--dir, --json) plus any added by extra, rejects stray arguments, and runs
// the preflight. On success it returns the prds path and code -1; otherwise
// code is the exit status (2 for usage errors, 1 for refusals) and the
// message is already on stderr.
func maintSetup(name string, args []string, stderr io.Writer, extra func(*flag.FlagSet)) (prds string, asJSON bool, code int) {
	var jsonOut *bool
	dir, fset, err := parseDirFlags(name, args, stderr, func(fs *flag.FlagSet) {
		jsonOut = fs.Bool("json", false, "emit JSON")
		if extra != nil {
			extra(fs)
		}
	})
	if err != nil {
		return "", false, 2
	}
	if fset.NArg() > 0 {
		fmt.Fprintf(stderr, "%s: unexpected arguments\n", name)
		return "", false, 2
	}
	_, prds, err = resolveRepo(dir)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return "", false, 1
	}
	return prds, *jsonOut, -1
}

// maintEmit prints v as JSON and returns the exit status.
func maintEmit(name string, v any, stdout, stderr io.Writer) int {
	if err := writeJSON(stdout, v); err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return 1
	}
	return 0
}
