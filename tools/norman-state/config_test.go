package main

import (
	"slices"
	"strings"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	for _, name := range []string{"real-config.md", "config-odd.md", "empty.md"} {
		t.Run(name, func(t *testing.T) {
			data := readFixture(t, name)
			c, err := ParseConfig(data)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Bytes(); string(got) != string(data) {
				t.Errorf("round trip differs:\n got %q\nwant %q", got, data)
			}
		})
	}
}

func TestConfigParseDetails(t *testing.T) {
	c, err := ParseConfig(readFixture(t, "real-config.md"))
	if err != nil {
		t.Fatal(err)
	}
	var adv *ConfigEntry
	for _, e := range c.Entries() {
		if e.Key == "advisor_mode" {
			adv = e
		}
	}
	if adv == nil || adv.Section != "Model Strategy" || adv.Value != "always" || adv.Comment != "always | auto | never — controls advisory review" {
		t.Errorf("advisor_mode = %+v", adv)
	}
	if v, _ := c.Get("build"); v != "cd tools/codex-agents && go build ./..." {
		t.Errorf("build = %q", v)
	}
	odd, err := ParseConfig(readFixture(t, "config-odd.md"))
	if err != nil {
		t.Fatal(err)
	}
	// "a#b" without a space before the marker is not a comment; " #" is.
	if v, _ := odd.Get("url"); v != "http://x.test/a#frag" {
		t.Errorf("url = %q", v)
	}
	if v, _ := odd.Get("warn_at_tasks"); v != "5" {
		t.Errorf("warn_at_tasks = %q", v)
	}
}

func TestConfigSplitCommentAtFirstSpaceHash(t *testing.T) {
	c, err := ParseConfig([]byte("x: a #b #c\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := c.Get("x"); v != "a" {
		t.Errorf("value = %q, want %q (cut at the first \" #\")", v, "a")
	}
	if string(c.Bytes()) != "x: a #b #c\n" {
		t.Errorf("round trip lost text: %q", c.Bytes())
	}
}

func TestConfigParseRejectsGarbage(t *testing.T) {
	if _, err := ParseConfig([]byte("## S\nnot a pair\n")); err == nil {
		t.Error("expected error")
	}
}

func TestConfigSetChangesOnlyThatLine(t *testing.T) {
	data := readFixture(t, "real-config.md")
	c, _ := ParseConfig(data)
	c.Set("Cleanup", "sweep_mode", "auto")
	diff := lineDiff(data, c.Bytes())
	if len(diff) != 1 {
		t.Fatalf("changed lines = %v, want one", diff)
	}
	got := string(c.Bytes())
	want := "sweep_mode: auto           # off | offer | auto — post-phase sweep (Mode 9)"
	if !strings.Contains(got, want) {
		t.Errorf("comment spacing lost; output:\n%s", got)
	}
}

func TestConfigSetAddsKeys(t *testing.T) {
	c, _ := ParseConfig([]byte("# T\n\n## A\nx: 1\n\n## B\ny: 2\n"))
	c.Set("A", "z", "3")
	c.Set("New", "n", "4")
	want := "# T\n\n## A\nx: 1\nz: 3\n\n## B\ny: 2\n\n## New\nn: 4\n"
	if string(c.Bytes()) != want {
		t.Errorf("got %q\nwant %q", c.Bytes(), want)
	}
	empty, _ := ParseConfig(nil)
	empty.Set("S", "k", "v")
	if string(empty.Bytes()) != "## S\nk: v\n" {
		t.Errorf("empty = %q", empty.Bytes())
	}
}

func TestConfigDefaultsAndAccessors(t *testing.T) {
	want := map[string]string{
		"max_tasks_per_session": "15", "warn_at_tasks": "12", "default_subagent": "general-purpose",
		"advisor_mode": "always", "advisor_model": "opus", "default_model": "sonnet", "quick_model": "haiku",
		"progress_compress_after": "10", "verify_rigor": "single", "security_max_reqs_per_prd": "8", "sweep_mode": "offer",
	}
	got := DefaultConfig()
	if len(got) != len(want) {
		t.Errorf("DefaultConfig has %d keys, want %d", len(got), len(want))
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("default %s = %q, want %q", k, got[k], v)
		}
	}
	c, _ := ParseConfig([]byte("## Session Limits\nmax_tasks_per_session: 20\nwarn_at_tasks: abc\n"))
	if c.Int("max_tasks_per_session") != 20 {
		t.Error("explicit value ignored")
	}
	if c.Int("warn_at_tasks") != 12 {
		t.Error("invalid int should fall back to default")
	}
	if c.Int("progress_compress_after") != 10 || c.String("sweep_mode") != "offer" || c.String("name") != "" {
		t.Error("missing keys should use defaults")
	}
}

func TestConfigValidate(t *testing.T) {
	real, _ := ParseConfig(readFixture(t, "real-config.md"))
	if r := real.Validate(); !r.OK() {
		t.Errorf("real config should be valid, got %+v", r)
	}

	tests := []struct {
		name    string
		in      string
		missing []string
		invalid []string
		unknown []string
	}{
		{"empty", "", []string{"max_tasks_per_session", "warn_at_tasks", "name", "repo", "created", "build", "test", "lint",
			"default_subagent", "advisor_mode", "advisor_model", "default_model", "quick_model", "progress_compress_after",
			"verify_rigor", "security_max_reqs_per_prd", "sweep_mode"}, nil, nil},
		{"bad values", "max_tasks_per_session: 0\nadvisor_mode: maybe\nverify_rigor: x\nsweep_mode: sometimes\nprogress_compress_after: -1\nsecurity_max_reqs_per_prd: many\n",
			nil, []string{"max_tasks_per_session", "progress_compress_after", "advisor_mode", "verify_rigor", "security_max_reqs_per_prd", "sweep_mode"}, nil},
		{"warn not below max", "max_tasks_per_session: 10\nwarn_at_tasks: 10\n", nil, []string{"warn_at_tasks"}, nil},
		{"warn vs default max", "warn_at_tasks: 15\n", nil, []string{"warn_at_tasks"}, nil},
		{"unknown", "bogus: 1\nbogus: 2\nother: x\n", nil, nil, []string{"bogus", "other"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := ParseConfig([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			r := c.Validate()
			var invalid []string
			for _, i := range r.Invalid {
				invalid = append(invalid, i.Key)
			}
			for _, m := range tt.missing {
				if !slices.Contains(r.Missing, m) {
					t.Errorf("missing %s not reported", m)
				}
			}
			if tt.missing != nil && len(r.Missing) != len(tt.missing) {
				t.Errorf("missing = %v", r.Missing)
			}
			if !slices.Equal(sorted(invalid), sorted(tt.invalid)) {
				t.Errorf("invalid = %v, want %v", invalid, tt.invalid)
			}
			if !slices.Equal(r.Unknown, tt.unknown) {
				t.Errorf("unknown = %v, want %v", r.Unknown, tt.unknown)
			}
		})
	}
}

func sorted(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

// emptyProjectKeys is the real config with name and repo left blank.
func emptyProjectKeys(t *testing.T) string {
	t.Helper()
	cfg := string(readFixture(t, "real-config.md"))
	cfg = strings.Replace(cfg, "name: norman\n", "name:\n", 1)
	cfg = strings.Replace(cfg, "repo: https://github.com/lhaig/norman\n", "repo: \n", 1)
	if strings.Contains(cfg, "norman\nrepo") || strings.Contains(cfg, "lhaig/norman\n") {
		t.Fatal("fixture replacement did not apply")
	}
	return cfg
}

func TestConfigValidateEmptyProjectKeyIsMissing(t *testing.T) {
	c, err := ParseConfig([]byte(emptyProjectKeys(t)))
	if err != nil {
		t.Fatal(err)
	}
	r := c.Validate()
	if r.OK() {
		t.Fatalf("empty project keys must not validate: %+v", r)
	}
	if !slices.Equal(r.Missing, []string{"name", "repo"}) || len(r.Invalid) != 0 || len(r.Unknown) != 0 {
		t.Errorf("report = %+v, want only name and repo missing", r)
	}
}
