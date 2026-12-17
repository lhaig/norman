package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runCmd runs dispatch with empty stdin and returns the exit code, stdout and
// stderr.
func runCmd(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = dispatch(args, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

// git runs git in dir and fails the test on error.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitRun(dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

// requireGit skips the test when git is missing.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
}

// checkGolden compares got with testdata/name; UPDATE_GOLDEN=1 rewrites it.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join("testdata", filepath.FromSlash(name))
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Fatalf("%s mismatch\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

// setTestHook installs fn for the named point only; other points stay no-ops.
// The hook is global, so tests that use it must not run in parallel.
func setTestHook(t *testing.T, point string, fn func()) {
	t.Helper()
	old := testHook
	testHook = func(p string) {
		if p == point {
			fn()
		}
	}
	t.Cleanup(func() { testHook = old })
}

// noStrayTemps fails when an atomic-write temp file is left under prds/.
func noStrayTemps(t *testing.T, s snapshot) {
	t.Helper()
	for name := range s.files {
		if strings.Contains(filepath.Base(name), ".tmp-") {
			t.Errorf("stray temp file %s", name)
		}
	}
}

// requireRolledBack checks a failed run against the snapshot taken before it.
// rel is the file the hook changed: it must hold concurrent byte for byte. It
// is then put back to orig (removed when !origExisted) so the whole tree, git
// status included, can be compared with before.
func requireRolledBack(t *testing.T, dir string, before snapshot, rel, concurrent, orig string, origExisted bool) {
	t.Helper()
	after := snap(t, dir)
	noStrayTemps(t, after)
	if got, ok := readFile(t, dir, rel); !ok || got != concurrent {
		t.Errorf("%s not preserved: %q", rel, got)
	}
	p := filepath.Join(dir, "prds", filepath.FromSlash(rel))
	var err error
	if origExisted {
		err = os.WriteFile(p, []byte(orig), 0o600)
	} else {
		err = os.Remove(p)
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := snap(t, dir); !got.equal(before) {
		t.Errorf("not rolled back:\n before %+v\n after %+v", before, got)
	}
}

// writeConcurrent plays the other writer: it replaces a prds/ file in place.
func writeConcurrent(t *testing.T, dir, rel, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "prds", rel), []byte(body), 0o600); err != nil {
		t.Error(err)
	}
}
