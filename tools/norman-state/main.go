// Command norman-state reads and writes the norman state files under prds/
// (TASKS.md, TASKS-archive.md, config.md). Subcommands are added in later
// steps; for now the binary only reports usage.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: norman-state <command> [args]")
		fmt.Fprintln(os.Stderr, "no commands are implemented yet")
		os.Exit(2)
	}
	fmt.Fprintf(os.Stderr, "norman-state: unknown command %q\n", os.Args[1])
	os.Exit(2)
}
