package main

import (
	"slices"
	"strings"
	"testing"
)

// A config.md with notes, prose, indented lists and code blocks between its
// keys. Lines that are not "key: value" are kept as text, not rejected.
const freeTextConfig = `# Norman Config

Migrated from an older layout on 2026-01-01.

## Session Limits
- max_tasks_per_session: 20
* warn_at_tasks: 12

## Commands (auto-detect from project)
build: make build
Run make check before pushing: it formats and vets.
  test: indented, so part of the note above
` + "```" + `
lint: inside a code block
## Not a heading
` + "```" + `

## Notes
Free text without a colon,
spread over two lines.
`

func TestConfigKeepsFreeText(t *testing.T) {
	c := ParseConfig([]byte(freeTextConfig))
	if got := string(c.Bytes()); got != freeTextConfig {
		t.Fatalf("round trip changed the file:\n%s", got)
	}
	keys := []string{}
	for _, e := range c.Entries() {
		keys = append(keys, e.Section+"/"+e.Key+"="+e.Value)
	}
	want := []string{
		"Session Limits/max_tasks_per_session=20",
		"Session Limits/warn_at_tasks=12",
		"Commands (auto-detect from project)/build=make build",
	}
	if !slices.Equal(keys, want) {
		t.Errorf("entries = %v, want %v", keys, want)
	}
	if got, want := c.TextLines(), []string{"3", "11-16", "19-20"}; !slices.Equal(got, want) {
		t.Errorf("TextLines = %v, want %v", got, want)
	}
}

func TestConfigTextLinesNoneIsEmptyNotNil(t *testing.T) {
	if got := ParseConfig([]byte("## A\nx: 1\n")).TextLines(); got == nil || len(got) != 0 {
		t.Errorf("TextLines = %#v, want empty", got)
	}
}

func TestConfigSetKeepsListMarker(t *testing.T) {
	c := ParseConfig([]byte("## Session Limits\n- max_tasks_per_session: 20  # mine\n"))
	c.Set("Session Limits", "max_tasks_per_session", "30")
	if got := string(c.Bytes()); got != "## Session Limits\n- max_tasks_per_session: 30  # mine\n" {
		t.Errorf("got %q", got)
	}
}

// Upgrading a config with free text adds only the missing keys: list-style
// keys count as present, the text and code block are untouched, and the
// "## Not a heading" line inside the code block is not a section.
func TestUpgradeFreeTextConfigAddsOnlyMissingKeys(t *testing.T) {
	c := ParseConfig([]byte(freeTextConfig))
	plan := buildUpgradePlan(c)
	added := []string{}
	for _, a := range plan.Add {
		added = append(added, a.Key)
	}
	for _, k := range []string{"max_tasks_per_session", "warn_at_tasks", "build", "lint"} {
		if slices.Contains(added, k) {
			t.Errorf("would add %s again", k)
		}
	}
	if !slices.Contains(added, "advisor_mode") {
		t.Errorf("advisor_mode not added: %v", added)
	}
	applyUpgradePlan(c, plan, false)
	out := string(c.Bytes())
	ins, removed := insertDiff(freeTextConfig, out)
	if len(removed) != 0 {
		t.Errorf("lines removed: %q", removed)
	}
	for _, l := range ins {
		if l != "" && !strings.HasPrefix(l, "## ") && !strings.Contains(l, ": ") {
			t.Errorf("unexpected added line %q", l)
		}
	}
	if strings.Count(out, "## Not a heading") != 1 || strings.Contains(out, "## Not a heading\nadvisor") {
		t.Error("a key was inserted into the code block")
	}
	for _, k := range ParseConfig([]byte(out)).Validate().Missing {
		if s, _ := specFor(k); s.Kind != kindProject {
			t.Errorf("still missing after upgrade: %s", k)
		}
	}
}

func TestConfigKeyWithSpaceBeforeColon(t *testing.T) {
	c := ParseConfig([]byte("## Cleanup\nsweep_mode : auto\n"))
	if v, ok := c.Get("sweep_mode"); !ok || v != "auto" {
		t.Errorf("sweep_mode = %q, %v; want auto read as a key", v, ok)
	}
}
