// Command norman-state reads and writes the norman state files under prds/
// (TASKS.md, TASKS-archive.md, config.md).
//
// Each subcommand lives in its own cmd_<name>.go file and registers itself
// from an init function, so commands can be added without touching this file.
package main

import (
	"fmt"
	"io"
	"os"
	"sort"
)

// command is one subcommand. args excludes the program and command names.
type command struct {
	summary string
	run     func(args []string, stdin io.Reader, stdout, stderr io.Writer) int
}

var commands = map[string]command{}

// register adds a subcommand. It panics on a duplicate name, which can only
// happen through a programming error.
func register(name string, c command) {
	if _, dup := commands[name]; dup {
		panic("norman-state: duplicate command " + name)
	}
	commands[name] = c
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: norman-state <command> [args]")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(w, "  %-14s %s\n", n, commands[n].summary)
	}
}

// dispatch runs the named command and returns the process exit code.
func dispatch(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 1 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(stderr)
		return 2
	}
	c, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "norman-state: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
	return c.run(args[1:], stdin, stdout, stderr)
}

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
