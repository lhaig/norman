package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// maintRepo creates a git work tree with prds/ and the given files in it
// (name relative to prds/). It returns the repo directory.
func maintRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init failed: %v: %s", err, out)
	}
	if err := os.Mkdir(filepath.Join(dir, "prds"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, "prds", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func maintRun(t *testing.T, name string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var o, e bytes.Buffer
	code = dispatch(append([]string{name}, args...), nil, &o, &e)
	return code, o.String(), e.String()
}

func TestConfigCheck(t *testing.T) {
	real := string(readFixture(t, "real-config.md"))
	tests := []struct {
		name     string
		config   string // empty string means no file
		noFile   bool
		wantCode int
		wantOut  []string
		wantErr  string
		wantJSON configCheckResult
	}{
		{name: "real config is current", config: real, wantOut: []string{"config.md is current"},
			wantJSON: configCheckResult{Missing: []string{}, ProjectMissing: []string{}, Invalid: []invalidIssue{}, Unknown: []string{}, OK: true}},
		{name: "missing keys", config: "## Session Limits\nmax_tasks_per_session: 15\n",
			wantOut: []string{"missing: warn_at_tasks\n", "missing: name (project key, needs operator value)"}},
		{name: "invalid enum", config: strings.Replace(real, "advisor_mode: always", "advisor_mode: sometimes", 1),
			wantOut: []string{`invalid: advisor_mode = "sometimes" (must be one of always | auto | never)`}},
		{name: "unknown key", config: real + "extra_key: 1\n", wantOut: []string{"unknown: extra_key"}},
		// real-config.md has 30 lines, so the prose line is line 31; free text
		// does not make the config stale.
		{name: "free text is kept and reported", config: real + "this is prose\n",
			wantOut:  []string{"kept as text (not key: value): config.md line 31\n", "config.md is current"},
			wantJSON: configCheckResult{OK: true}},
		{name: "no file", noFile: true, wantCode: 1, wantErr: "prds/config.md not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{}
			if !tt.noFile {
				files["config.md"] = tt.config
			}
			dir := maintRepo(t, files)
			code, out, errOut := maintRun(t, "config-check", "--dir", dir)
			if code != tt.wantCode {
				t.Fatalf("code = %d, want %d (stderr %q)", code, tt.wantCode, errOut)
			}
			for _, w := range tt.wantOut {
				if !strings.Contains(out, w) {
					t.Errorf("stdout %q lacks %q", out, w)
				}
			}
			if !strings.Contains(errOut, tt.wantErr) {
				t.Errorf("stderr %q lacks %q", errOut, tt.wantErr)
			}
			if tt.wantCode != 0 {
				return
			}
			_, jout, _ := maintRun(t, "config-check", "--dir", dir, "--json")
			var got configCheckResult
			if err := json.Unmarshal([]byte(jout), &got); err != nil {
				t.Fatalf("bad json %q: %v", jout, err)
			}
			if strings.Contains(jout, "null") {
				t.Errorf("json contains null: %s", jout)
			}
			if tt.wantJSON.OK && !got.OK {
				t.Errorf("json ok = false: %s", jout)
			}
			if !tt.wantJSON.OK && got.OK {
				t.Errorf("json ok = true for a non-current config: %s", jout)
			}
		})
	}
}

func TestConfigCheckJSONProjectMissing(t *testing.T) {
	dir := maintRepo(t, map[string]string{"config.md": "## Session Limits\nmax_tasks_per_session: 15\n"})
	_, out, _ := maintRun(t, "config-check", "--dir", dir, "--json")
	var got configCheckResult
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.ProjectMissing) != 6 || got.ProjectMissing[0] != "name" {
		t.Errorf("project_missing = %v", got.ProjectMissing)
	}
}

func TestMaintPreflight(t *testing.T) {
	plain := t.TempDir() // not a git repo
	if err := os.Mkdir(filepath.Join(plain, "prds"), 0o755); err != nil {
		t.Fatal(err)
	}
	noPrds := maintRepo(t, nil)
	if err := os.Remove(filepath.Join(noPrds, "prds")); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{"not git": plain, "no prds": noPrds, "missing dir": filepath.Join(plain, "nope")} {
		for _, cmd := range []string{"config-check", "upgrade", "prune"} {
			if code, _, errOut := maintRun(t, cmd, "--dir", dir); code != 1 || errOut == "" {
				t.Errorf("%s/%s: code = %d, stderr %q", cmd, name, code, errOut)
			}
		}
	}
	if code, _, _ := maintRun(t, "config-check", "--bogus"); code != 2 {
		t.Errorf("bad flag code = %d, want 2", code)
	}
}

func TestConfigCheckEmptyProjectKeys(t *testing.T) {
	dir := maintRepo(t, map[string]string{"config.md": emptyProjectKeys(t)})
	code, out, errOut := maintRun(t, "config-check", "--dir", dir)
	if code != 0 {
		t.Fatalf("code = %d, stderr %q", code, errOut)
	}
	for _, w := range []string{"missing: name (project key", "missing: repo (project key"} {
		if !strings.Contains(out, w) {
			t.Errorf("stdout %q lacks %q", out, w)
		}
	}
	_, jout, _ := maintRun(t, "config-check", "--dir", dir, "--json")
	var got configCheckResult
	if err := json.Unmarshal([]byte(jout), &got); err != nil {
		t.Fatal(err)
	}
	if got.OK || !slices.Equal(got.Missing, []string{"name", "repo"}) || !slices.Equal(got.ProjectMissing, []string{"name", "repo"}) {
		t.Errorf("result = %+v", got)
	}
}
