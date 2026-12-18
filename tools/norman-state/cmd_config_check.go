package main

import (
	"errors"
	"fmt"
	"io"
	iofs "io/fs"
	"slices"
)

func init() {
	register("config-check", command{
		summary: "report missing, invalid and unknown keys in prds/config.md (advisory)",
		run:     runConfigCheck,
	})
}

// configCheckResult is the --json output of config-check:
//
//	{"missing":[...],"project_missing":[...],"invalid":[{"key","value","reason"}],
//	 "unknown":[...],"text_lines":[...],"ok":bool}
//
// missing lists every absent schema key; project_missing is the subset that
// are project keys (name, repo, created, build, test, lint) and have no
// default. text_lines are the free-text line ranges, which never affect ok.
// Arrays are never null.
type configCheckResult struct {
	Missing        []string       `json:"missing"`
	ProjectMissing []string       `json:"project_missing"`
	Invalid        []invalidIssue `json:"invalid"`
	Unknown        []string       `json:"unknown"`
	TextLines      []string       `json:"text_lines"`
	OK             bool           `json:"ok"`
}

type invalidIssue struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Reason string `json:"reason"`
}

func projectKeys(keys []string) []string {
	out := []string{}
	for _, k := range keys {
		if s, ok := specFor(k); ok && s.Kind == kindProject {
			out = append(out, k)
		}
	}
	return out
}

func newConfigCheckResult(c *Config) configCheckResult {
	r := c.Validate()
	res := configCheckResult{
		TextLines:      c.TextLines(),
		Missing:        strs(slices.Clone(r.Missing)),
		ProjectMissing: projectKeys(r.Missing),
		Invalid:        []invalidIssue{},
		Unknown:        strs(slices.Clone(r.Unknown)),
		OK:             r.OK(),
	}
	for _, i := range r.Invalid {
		res.Invalid = append(res.Invalid, invalidIssue(i))
	}
	return res
}

func runConfigCheck(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	sd, asJSON, code := maintSetup("config-check", args, stderr, nil)
	if code >= 0 {
		return code
	}
	defer sd.Close()
	cfg, err := LoadConfig(sd.r, "config.md")
	if errors.Is(err, iofs.ErrNotExist) {
		fmt.Fprintln(stderr, "config-check: prds/config.md not found; run norman plan/import")
		return 1
	}
	if err != nil {
		fmt.Fprintf(stderr, "config-check: %v\n", err)
		return 1
	}
	res := newConfigCheckResult(cfg)
	if asJSON {
		return maintEmit("config-check", res, stdout, stderr)
	}
	if len(res.TextLines) > 0 {
		fmt.Fprintln(stdout, textLinesNote(res.TextLines))
	}
	if res.OK {
		fmt.Fprintln(stdout, "config.md is current")
		return 0
	}
	for _, k := range res.Missing {
		if slices.Contains(res.ProjectMissing, k) {
			fmt.Fprintf(stdout, "missing: %s (project key, needs operator value)\n", k)
		} else {
			fmt.Fprintf(stdout, "missing: %s\n", k)
		}
	}
	for _, i := range res.Invalid {
		fmt.Fprintf(stdout, "invalid: %s = %q (%s)\n", i.Key, i.Value, i.Reason)
	}
	for _, k := range res.Unknown {
		fmt.Fprintf(stdout, "unknown: %s\n", k)
	}
	return 0
}
