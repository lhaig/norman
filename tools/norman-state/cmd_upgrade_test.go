package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// insertDiff returns the lines added and removed going from a to b, assuming
// the changes are pure insertions or replacements (it walks both in order).
func insertDiff(a, b string) (added, removed []string) {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	i, j := 0, 0
	for i < len(al) && j < len(bl) {
		if al[i] == bl[j] {
			i++
			j++
			continue
		}
		// Is al[i] later in b (insertion) or not (replacement)?
		if k := slices.Index(bl[j:], al[i]); k >= 0 {
			added = append(added, bl[j:j+k]...)
			j += k
			continue
		}
		removed = append(removed, al[i])
		added = append(added, bl[j])
		i++
		j++
	}
	removed = append(removed, al[i:]...)
	added = append(added, bl[j:]...)
	return added, removed
}

func TestUpgradeDryRunWritesNothing(t *testing.T) {
	cfg := "# Norman Config\n\n## Session Limits\nmax_tasks_per_session: 15\n"
	dir := maintRepo(t, map[string]string{"config.md": cfg})
	path := filepath.Join(dir, "prds", "config.md")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	code, out, _ := maintRun(t, "upgrade", "--dir", dir)
	if code != 0 || !strings.Contains(out, "would add: warn_at_tasks: 12") || !strings.Contains(out, "missing, needs operator value: name") {
		t.Fatalf("code %d out %q", code, out)
	}
	got, _ := os.ReadFile(path)
	if string(got) != cfg {
		t.Errorf("dry run changed the file: %q", got)
	}
	if fi, _ := os.Stat(path); !fi.ModTime().Equal(old) {
		t.Errorf("mtime changed")
	}
	_, jout, _ := maintRun(t, "upgrade", "--dir", dir, "--json")
	var plan upgradePlan
	if err := json.Unmarshal([]byte(jout), &plan); err != nil || plan.Applied || len(plan.Add) == 0 || strings.Contains(jout, "null") {
		t.Errorf("json %q err %v", jout, err)
	}
}

func TestUpgradeApplyOnlyInsertsLines(t *testing.T) {
	// Unknown key, odd spacing, and a comment-only section must all survive.
	cfg := `# Norman Config

## Session Limits
max_tasks_per_session: 20   # custom
custom_thing: yes

## Project
name: demo
repo:

## Model Strategy
# nothing here yet

## Cleanup
`
	dir := maintRepo(t, map[string]string{"config.md": cfg})
	path := filepath.Join(dir, "prds", "config.md")
	code, out, errOut := maintRun(t, "upgrade", "--dir", dir, "--apply")
	if code != 0 {
		t.Fatalf("code %d %s", code, errOut)
	}
	if !strings.Contains(out, "unknown (left alone): custom_thing") {
		t.Errorf("out %q", out)
	}
	gotB, _ := os.ReadFile(path)
	got := string(gotB)
	added, removed := insertDiff(cfg, got)
	if len(removed) != 0 {
		t.Errorf("removed lines: %q", removed)
	}
	wantAdded := []string{
		// 20 > 12, so the default warn value is kept
		"warn_at_tasks: 12  # positive integer below max_tasks_per_session - warn at this count",
		"default_subagent: general-purpose  # any valid subagent type",
	}
	for _, w := range wantAdded {
		if !slices.Contains(added, w) {
			t.Errorf("missing added line %q in %q", w, added)
		}
	}
	for _, a := range added {
		for _, proj := range []string{"name:", "repo:", "build:", "test:", "lint:", "created:"} {
			if strings.HasPrefix(a, proj) {
				t.Errorf("project key written: %q", a)
			}
		}
	}
	if strings.Count(got, "## Cleanup") != 1 || strings.Count(got, "## Model Strategy") != 1 {
		t.Errorf("duplicate headings:\n%s", got)
	}
	// The Cleanup key lands under the existing, empty heading.
	if !strings.Contains(got, "## Cleanup\nsweep_mode: offer  # off | offer | auto - post-phase sweep (Mode 9)\n") {
		t.Errorf("sweep_mode not under Cleanup:\n%s", got)
	}
	// Model Strategy keys go after its comment line, before the next heading.
	if !strings.Contains(got, "# nothing here yet\nadvisor_mode: always") {
		t.Errorf("model keys misplaced:\n%s", got)
	}
	// Second run is a no-op.
	_, out2, _ := maintRun(t, "upgrade", "--dir", dir, "--apply")
	if !strings.Contains(out2, "missing, needs operator value") || strings.Contains(out2, "added:") {
		t.Errorf("second run %q", out2)
	}
	again, _ := os.ReadFile(path)
	if string(again) != got {
		t.Errorf("second apply changed the file")
	}
}

func TestUpgradeFixInvalid(t *testing.T) {
	real := string(readFixture(t, "real-config.md"))
	bad := strings.Replace(real, "advisor_mode: always        # always", "advisor_mode: maybe         # always", 1)
	tests := []struct {
		name       string
		config     string
		args       []string
		wantLine   string // the single changed line, or "" for no change
		wantOutSub string
	}{
		{"without fix-invalid the value stays", bad, []string{"--apply"}, "", "add --fix-invalid"},
		{"with fix-invalid only that line changes", bad, []string{"--apply", "--fix-invalid"}, "advisor_mode: always         # always | auto | never - controls advisory review", "corrected: advisor_mode"},
		{"warn above a custom max", strings.Replace(real, "max_tasks_per_session: 15", "max_tasks_per_session: 10", 1), []string{"--apply", "--fix-invalid"}, "warn_at_tasks: 9", "corrected: warn_at_tasks"},
		{"bad max and warn", strings.Replace(strings.Replace(real, "max_tasks_per_session: 15", "max_tasks_per_session: abc", 1), "warn_at_tasks: 12", "warn_at_tasks: 20", 1), []string{"--apply", "--fix-invalid"}, "", "corrected: max_tasks_per_session"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := maintRepo(t, map[string]string{"config.md": tt.config})
			path := filepath.Join(dir, "prds", "config.md")
			code, out, errOut := maintRun(t, "upgrade", append([]string{"--dir", dir}, tt.args...)...)
			if code != 0 || !strings.Contains(out, tt.wantOutSub) {
				t.Fatalf("code %d out %q err %q", code, out, errOut)
			}
			gotB, _ := os.ReadFile(path)
			added, removed := insertDiff(tt.config, string(gotB))
			switch {
			case tt.wantLine == "" && tt.name == "bad max and warn":
				if len(added) != 2 || added[0] != "max_tasks_per_session: 15" || added[1] != "warn_at_tasks: 12" {
					t.Errorf("added %q removed %q", added, removed)
				}
			case tt.wantLine == "":
				if len(added)+len(removed) != 0 {
					t.Errorf("changed: +%q -%q", added, removed)
				}
			default:
				if len(added) != 1 || len(removed) != 1 || !strings.HasPrefix(added[0], strings.SplitN(tt.wantLine, ":", 2)[0]) {
					t.Fatalf("added %q removed %q", added, removed)
				}
				if tt.name == "warn above a custom max" && added[0] != tt.wantLine {
					t.Errorf("added %q, want %q", added[0], tt.wantLine)
				}
				if strings.Contains(tt.wantLine, "#") && !strings.Contains(added[0], "# always | auto | never") {
					t.Errorf("trailing comment lost: %q", added[0])
				}
			}
		})
	}
}

func TestUpgradeCreatesSectionAndRenamedSection(t *testing.T) {
	// "## Cleanup tasks" is a renamed section: Cleanup does not exist, so a
	// new exact-match section is created. No final newline on the input, so
	// creating the section adds one (the only change outside inserted lines).
	cfg := "## Session Limits\nmax_tasks_per_session: 15\nwarn_at_tasks: 12\n\n## Cleanup tasks\nsomething: else"
	dir := maintRepo(t, map[string]string{"config.md": cfg})
	code, _, errOut := maintRun(t, "upgrade", "--dir", dir, "--apply")
	if code != 0 {
		t.Fatal(errOut)
	}
	gotB, _ := os.ReadFile(filepath.Join(dir, "prds", "config.md"))
	got := string(gotB)
	if !strings.HasPrefix(got, cfg+"\n") {
		t.Errorf("original bytes not preserved as a prefix:\n%s", got)
	}
	for _, h := range []string{"\n## Model Strategy\n", "\n## Subagent Defaults\n", "\n## Cleanup\nsweep_mode: offer"} {
		if !strings.Contains(got, h) {
			t.Errorf("missing %q in\n%s", h, got)
		}
	}
	if !strings.HasSuffix(got, "\n") {
		t.Errorf("section creation should end with a newline")
	}
}

func TestUpgradeWarnAddedBelowCustomMax(t *testing.T) {
	cfg := "## Session Limits\nmax_tasks_per_session: 8\n"
	dir := maintRepo(t, map[string]string{"config.md": cfg})
	maintRun(t, "upgrade", "--dir", dir, "--apply")
	got, _ := os.ReadFile(filepath.Join(dir, "prds", "config.md"))
	if !strings.Contains(string(got), "warn_at_tasks: 7  #") {
		t.Errorf("warn not clamped:\n%s", got)
	}
}

// A config with free text upgrades: the missing keys are added, the text is
// kept as written and its lines are reported.
func TestUpgradeConfigWithFreeText(t *testing.T) {
	const cfg = "## Notes\nFree text without a colon\n\n## Session Limits\n- max_tasks_per_session: 20\n"
	dir := maintRepo(t, map[string]string{"config.md": cfg})
	code, out, errOut := maintRun(t, "upgrade", "--dir", dir, "--apply")
	if code != 0 || !strings.Contains(out, "kept as text (not key: value): config.md line 2\n") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	got := readPrds(t, dir, "config.md")
	added, removed := insertDiff(cfg, got)
	if len(removed) != 0 || !strings.HasPrefix(got, "## Notes\nFree text without a colon\n") {
		t.Errorf("text changed: removed %q\n%s", removed, got)
	}
	if strings.Count(got, "max_tasks_per_session:") != 1 || !slices.ContainsFunc(added, func(l string) bool { return strings.HasPrefix(l, "warn_at_tasks: 12") }) {
		t.Errorf("want warn_at_tasks added and the list-style max not duplicated:\n%s", got)
	}
	_, jout, _ := maintRun(t, "upgrade", "--dir", dir, "--json")
	var plan upgradePlan
	if err := json.Unmarshal([]byte(jout), &plan); err != nil || !slices.Equal(plan.TextLines, []string{"2"}) {
		t.Errorf("text_lines: %v %s", err, jout)
	}
}

func TestUpgradeErrors(t *testing.T) {
	dir := maintRepo(t, map[string]string{"config.md": "## A\nnot a key value\n"})
	if code, _, _ := maintRun(t, "upgrade", "--dir", dir, "--fix-invalid"); code != 2 {
		t.Errorf("--fix-invalid without --apply: code %d", code)
	}
	empty := maintRepo(t, nil)
	if code, _, errOut := maintRun(t, "upgrade", "--dir", empty); code != 1 || !strings.Contains(errOut, "not found") {
		t.Errorf("missing file: code %d %q", code, errOut)
	}
}

func TestConfigSetIntoEmptySection(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"heading only", "## Cleanup\n", "## Cleanup\nk: v\n"},
		{"comment only, then next section", "## Cleanup\n# note\n\n## Other\nx: 1\n", "## Cleanup\n# note\nk: v\n\n## Other\nx: 1\n"},
		// A "## " line inside a code block is text: a key never lands inside
		// the block, whether the block names the section or sits in it.
		{"code block names the section", "## Notes\n```\n## Cleanup\n```\n", "## Notes\n```\n## Cleanup\n```\n\n## Cleanup\nk: v\n"},
		{"code block inside the section", "## Cleanup\nnote\n```\n## Example\n```\n", "## Cleanup\nnote\n```\n## Example\n```\nk: v\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := ParseConfig([]byte(tt.in))
			c.Set("Cleanup", "k", "v")
			if got := string(c.Bytes()); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUpgradeConfigChangedDuringRunIsPreserved(t *testing.T) {
	cfg := "# Norman Config\n\n## Session Limits\nmax_tasks_per_session: 15\n"
	dir := maintRepo(t, map[string]string{"config.md": cfg})
	before := snap(t, dir)
	concurrent := cfg + "# edited by someone else\n"
	setTestHook(t, "upgrade.before-recheck", func() {
		writeConcurrent(t, dir, "config.md", concurrent)
	})
	code, _, errOut := maintRun(t, "upgrade", "--dir", dir, "--apply")
	if code != 1 || !strings.Contains(errOut, "changed while upgrading") {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	requireRolledBack(t, dir, before, "config.md", concurrent, cfg, true)
}
