package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func init() {
	register("import-prd", command{
		summary: "git mv a PRD from prds/research/ to prds/backlog/",
		run:     runImportPrd,
	})
}

// researchFileName reduces "prds/research/x.md", "research/x.md" or "x.md" to
// the bare file name and rejects anything that is not one.
func researchFileName(arg string) (string, error) {
	name := arg
	for _, prefix := range []string{"prds/research/", "research/"} {
		if rest, ok := strings.CutPrefix(arg, prefix); ok {
			name = rest
			break
		}
	}
	if name == "" || name == "." || name == ".." || filepath.IsAbs(name) || filepath.Base(name) != name || strings.ContainsAny(name, "\\\x00") {
		return "", fmt.Errorf("%q must name a file directly under prds/research/", arg)
	}
	return name, nil
}

func runImportPrd(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	fail := failer("import-prd", stderr)
	dir, rest, ok := phaseRepoDir("import-prd", args, stderr)
	if !ok {
		return 1
	}
	if len(rest) != 1 {
		return fail(errors.New("usage: import-prd [--dir DIR] PATH"))
	}
	name, err := researchFileName(rest[0])
	if err != nil {
		return fail(err)
	}
	from := filepath.Join(dir, "prds", "research", name)
	to := filepath.Join(dir, "prds", "backlog", name)
	info, err := os.Lstat(from)
	if err != nil || !info.Mode().IsRegular() {
		return fail(fmt.Errorf("prds/research/%s is not a regular file", name))
	}
	if _, err := os.Lstat(to); err == nil {
		return fail(fmt.Errorf("prds/backlog/%s already exists", name))
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return fail(err)
	}
	if err := gitMv(dir, from, to); err != nil {
		msg := err.Error()
		if strings.Contains(msg, "not under version control") {
			msg += " (the PRD is untracked: git add it first, or move it with a plain mv)"
		}
		return fail(errors.New(msg))
	}
	res, err := json.Marshal(struct {
		From string `json:"from"`
		To   string `json:"to"`
	}{"research/" + name, "backlog/" + name})
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "%s\n", res)
	return 0
}
