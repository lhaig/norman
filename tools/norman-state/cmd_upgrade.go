package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

func init() {
	register("upgrade", command{
		summary: "add missing keys to prds/config.md (dry run unless --apply)",
		run:     runUpgrade,
	})
}

// upgradeAdd is a missing key that --apply writes under its section.
type upgradeAdd struct {
	Section string `json:"section"`
	Key     string `json:"key"`
	Value   string `json:"value"`
	Comment string `json:"comment"`
}

// upgradeFix is an invalid value and its proposed replacement.
type upgradeFix struct {
	Key    string `json:"key"`
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
}

// upgradePlan is the --json output of upgrade:
//
//	{"add":[{"section","key","value","comment"}],
//	 "correct":[{"key","from","to","reason"}],
//	 "project_missing":[...], "unknown":[...], "text_lines":[...],
//	 "applied":bool, "fix_invalid":bool}
//
// project_missing keys are never written. unknown keys are only flagged.
// text_lines are the line ranges of free text, kept as written. Arrays are
// never null.
type upgradePlan struct {
	Add            []upgradeAdd `json:"add"`
	Correct        []upgradeFix `json:"correct"`
	ProjectMissing []string     `json:"project_missing"`
	Unknown        []string     `json:"unknown"`
	TextLines      []string     `json:"text_lines"`
	Applied        bool         `json:"applied"`
	FixInvalid     bool         `json:"fix_invalid"`
}

// warnBelow returns the warn_at_tasks value to use given the effective max:
// def when it is below max, else max-1, or "" when no value can satisfy it.
func warnBelow(def string, max int) string {
	if n, _ := strconv.Atoi(def); n < max {
		return def
	}
	if max > 1 {
		return strconv.Itoa(max - 1)
	}
	return ""
}

// buildUpgradePlan derives the changes needed to bring c in line with the
// schema. It does not modify c.
func buildUpgradePlan(c *Config) upgradePlan {
	r := c.Validate()
	p := upgradePlan{
		Add:            []upgradeAdd{},
		Correct:        []upgradeFix{},
		ProjectMissing: projectKeys(r.Missing),
		Unknown:        strs(slices.Clone(r.Unknown)),
		TextLines:      c.TextLines(),
	}
	fix := map[string]upgradeFix{}
	for _, i := range r.Invalid {
		s, _ := specFor(i.Key)
		fix[i.Key] = upgradeFix{i.Key, i.Value, s.Default, i.Reason}
	}
	// The effective max is its corrected value when it needs one, so the
	// warn_at_tasks proposal is checked against the value that will stand.
	max := c.Int("max_tasks_per_session")
	if f, ok := fix["max_tasks_per_session"]; ok {
		max, _ = strconv.Atoi(f.To)
	}
	warnSpec, _ := specFor("warn_at_tasks")
	if v, ok := c.Get("warn_at_tasks"); ok {
		f, bad := fix["warn_at_tasks"]
		cur := v
		if bad {
			cur = f.To
		}
		if n, err := strconv.Atoi(cur); err == nil && n >= max {
			if to := warnBelow(cur, max); to != "" {
				if !bad {
					f = upgradeFix{Key: "warn_at_tasks", From: v, Reason: "must be less than max_tasks_per_session"}
				}
				f.To = to
				fix["warn_at_tasks"] = f
			} else {
				delete(fix, "warn_at_tasks")
			}
		}
	}
	for _, s := range schema {
		if f, ok := fix[s.Key]; ok && f.To != f.From {
			p.Correct = append(p.Correct, f)
		}
		if s.Kind == kindProject || !slices.Contains(r.Missing, s.Key) {
			continue
		}
		val := s.Default
		if s.Key == warnSpec.Key {
			val = warnBelow(val, max)
			if val == "" {
				continue
			}
		}
		p.Add = append(p.Add, upgradeAdd{s.Section, s.Key, val, s.Comment})
	}
	return p
}

// applyUpgradePlan edits cfg in memory: it adds the missing keys and, when
// fixInvalid is set, replaces invalid values. It writes nothing.
func applyUpgradePlan(cfg *Config, plan upgradePlan, fixInvalid bool) {
	for _, a := range plan.Add {
		cfg.AddWithComment(a.Section, a.Key, a.Value, a.Comment)
	}
	if fixInvalid {
		for _, f := range plan.Correct {
			s, _ := specFor(f.Key)
			cfg.Set(s.Section, f.Key, f.To)
		}
	}
}

func runUpgrade(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	var apply, fixInvalid bool
	sd, asJSON, code := maintSetup("upgrade", args, stderr, func(fs *flag.FlagSet) {
		fs.BoolVar(&apply, "apply", false, "write the changes")
		fs.BoolVar(&fixInvalid, "fix-invalid", false, "with --apply, also correct invalid values")
	})
	if code >= 0 {
		return code
	}
	defer sd.Close()
	if fixInvalid && !apply {
		fmt.Fprintln(stderr, "upgrade: --fix-invalid requires --apply")
		return 2
	}
	const path = "config.md"
	orig, err := sd.r.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintln(stderr, "upgrade: prds/config.md not found; run norman plan/import")
		return 1
	}
	if err != nil {
		fmt.Fprintf(stderr, "upgrade: %v\n", err)
		return 1
	}
	cfg := ParseConfig(orig)
	plan := buildUpgradePlan(cfg)
	plan.FixInvalid = fixInvalid
	if apply {
		applyUpgradePlan(cfg, plan, fixInvalid)
		if out := cfg.Bytes(); !bytes.Equal(out, orig) {
			// WriteFileAtomic does not lock, so refuse if the file moved on.
			testHook("upgrade.before-recheck")
			now, err := sd.r.ReadFile(path)
			if err != nil || !bytes.Equal(now, orig) {
				fmt.Fprintln(stderr, "upgrade: prds/config.md changed while upgrading; nothing written")
				return 1
			}
			if err := SaveConfig(sd.r, path, cfg); err != nil {
				fmt.Fprintf(stderr, "upgrade: %v\n", err)
				return 1
			}
			plan.Applied = true
		}
	}
	if asJSON {
		return maintEmit("upgrade", plan, stdout, stderr)
	}
	printUpgradePlan(stdout, plan, apply)
	return 0
}

func printUpgradePlan(w io.Writer, p upgradePlan, apply bool) {
	verb := map[bool]string{false: "would add", true: "added"}[p.Applied]
	fixVerb := "proposed correction"
	if p.Applied && p.FixInvalid {
		fixVerb = "corrected"
	}
	for _, a := range p.Add {
		fmt.Fprintf(w, "%s: %s: %s  # %s (under ## %s)\n", verb, a.Key, a.Value, a.Comment, a.Section)
	}
	for _, f := range p.Correct {
		fmt.Fprintf(w, "%s: %s: %q -> %q (%s)\n", fixVerb, f.Key, f.From, f.To, f.Reason)
	}
	for _, k := range p.ProjectMissing {
		fmt.Fprintf(w, "missing, needs operator value: %s\n", k)
	}
	for _, k := range p.Unknown {
		fmt.Fprintf(w, "unknown (left alone): %s\n", k)
	}
	if len(p.TextLines) > 0 {
		fmt.Fprintln(w, textLinesNote(p.TextLines))
	}
	switch {
	case len(p.Add) == 0 && len(p.Correct) == 0:
		fmt.Fprintln(w, "nothing to change")
	case !apply:
		fmt.Fprintln(w, "dry run: re-run with --apply (and --fix-invalid for corrections) to write")
	case !p.FixInvalid && len(p.Correct) > 0:
		fmt.Fprintln(w, "invalid values left alone; add --fix-invalid to correct them")
	}
}

// textLinesNote reports the free-text lines of config.md, which are kept as
// written. A key missing its colon shows up here.
func textLinesNote(lines []string) string {
	return "kept as text (not key: value): config.md line " + strings.Join(lines, ", ")
}
