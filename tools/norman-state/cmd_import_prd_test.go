package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runImportPrdCLI(dir string, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	full := append([]string{"import-prd", "--dir", dir}, args...)
	code := dispatch(full, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

func TestImportPrdPathForms(t *testing.T) {
	for _, arg := range []string{"prds/research/y.md", "research/y.md", "y.md"} {
		t.Run(arg, func(t *testing.T) {
			dir := newPrdsRepo(t)
			writeTestFile(t, filepath.Join(dir, "prds", "research", "y.md"), "# y\n")
			git(t, dir, "add", ".")
			git(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")
			code, out, errs := runImportPrdCLI(dir, arg)
			if code != 0 {
				t.Fatalf("code %d: %s", code, errs)
			}
			var res struct{ From, To string }
			if err := json.Unmarshal([]byte(out), &res); err != nil {
				t.Fatal(err)
			}
			if res.From != "research/y.md" || res.To != "backlog/y.md" {
				t.Errorf("result %+v", res)
			}
			if _, err := os.Stat(filepath.Join(dir, "prds", "backlog", "y.md")); err != nil {
				t.Error(err)
			}
			if _, err := os.Stat(filepath.Join(dir, "prds", "research", "y.md")); err == nil {
				t.Error("source still present")
			}
			if st := git(t, dir, "status", "--porcelain"); !strings.Contains(st, "R") {
				t.Errorf("want a staged rename, got %q", st)
			}
		})
	}
}

func TestImportPrdErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"missing source", []string{"nope.md"}},
		{"target exists", []string{"x.md"}}, // newPrdsRepo has backlog/x.md
		{"traversal", []string{"../x.md"}},
		{"nested traversal", []string{"research/../../x.md"}},
		{"absolute", []string{"/etc/passwd"}},
		{"subdir", []string{"sub/x.md"}},
		{"dot", []string{"."}},
		{"no args", nil},
		{"two args", []string{"a.md", "b.md"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := newPrdsRepo(t)
			git(t, dir, "add", ".")
			before := git(t, dir, "status", "--porcelain")
			code, out, errs := runImportPrdCLI(dir, tt.args...)
			if code == 0 {
				t.Fatalf("expected failure, stdout %q", out)
			}
			if errs == "" {
				t.Error("expected stderr message")
			}
			if after := git(t, dir, "status", "--porcelain"); after != before {
				t.Errorf("state changed: %q -> %q", before, after)
			}
			if _, err := os.Stat(filepath.Join(dir, "prds", "research", "x.md")); err != nil {
				t.Errorf("source moved: %v", err)
			}
		})
	}
}

func TestImportPrdSymlinkRefused(t *testing.T) {
	dir := newPrdsRepo(t)
	if err := os.Symlink("x.md", filepath.Join(dir, "prds", "research", "link.md")); err != nil {
		t.Skip(err)
	}
	if code, _, _ := runImportPrdCLI(dir, "link.md"); code == 0 {
		t.Error("symlink source must be refused")
	}
}

func commitAll(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "add", ".")
	git(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")
}

func TestImportPrdRefusesSubdirName(t *testing.T) {
	dir := newPrdsRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, "prds", "research", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "prds", "research", "sub", "n.md"), "# n\n")
	commitAll(t, dir)
	if err := os.MkdirAll(filepath.Join(dir, "prds", "backlog", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := git(t, dir, "status", "--porcelain")
	if code, _, _ := runImportPrdCLI(dir, "sub/n.md"); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "prds", "research", "sub", "n.md")); err != nil {
		t.Errorf("source moved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "prds", "backlog", "sub", "n.md")); err == nil {
		t.Error("file landed in backlog/sub")
	}
	if after := git(t, dir, "status", "--porcelain"); after != before {
		t.Errorf("git status changed: %q -> %q", before, after)
	}
}

func TestImportPrdRefusesTrackedSymlink(t *testing.T) {
	dir := newPrdsRepo(t)
	research := filepath.Join(dir, "prds", "research")
	writeTestFile(t, filepath.Join(research, "real.md"), "# real\n")
	if err := os.Symlink("real.md", filepath.Join(research, "link.md")); err != nil {
		t.Skip(err)
	}
	commitAll(t, dir)
	if code, _, _ := runImportPrdCLI(dir, "link.md"); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if _, err := os.Lstat(filepath.Join(research, "link.md")); err != nil {
		t.Errorf("symlink moved: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "prds", "backlog", "link.md")); err == nil {
		t.Error("symlink landed in backlog")
	}
}

func TestImportPrdUntracked(t *testing.T) {
	dir := newPrdsRepo(t)
	writeTestFile(t, filepath.Join(dir, "prds", "research", "u.md"), "# u\n")
	code, _, errs := runImportPrdCLI(dir, "u.md")
	if code == 0 {
		t.Fatal("git mv of an untracked file should fail")
	}
	if !strings.Contains(errs, "untracked") {
		t.Errorf("error should name the untracked case: %q", errs)
	}
}

func TestImportPrdRepoChecks(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "prds", "research"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "prds", "research", "a.md"), "x")
	if code, _, _ := runImportPrdCLI(dir, "a.md"); code == 0 {
		t.Error("expected refusal outside a git repo")
	}
	d2 := t.TempDir()
	git(t, d2, "init", "-q")
	if code, _, _ := runImportPrdCLI(d2, "a.md"); code == 0 {
		t.Error("expected refusal without prds/")
	}
}
