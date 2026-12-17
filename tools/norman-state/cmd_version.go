package main

import (
	"fmt"
	"io"
)

// version is set at build time with -ldflags "-X main.version=...". The
// Makefile's uninstall and status targets rely on the "norman-state " prefix.
var version = "dev"

func init() {
	register("version", command{
		summary: "print the norman-state build version",
		run:     runVersion,
	})
}

func runVersion(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "norman-state version: takes no arguments")
		return 2
	}
	fmt.Fprintf(stdout, "norman-state %s\n", version)
	return 0
}
