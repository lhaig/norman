package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitInit makes dir a git work tree, skipping the test when git is missing.
func gitInit(t *testing.T, dir string) {
	t.Helper()
	requireGit(t)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
}

// makeRepo creates a git work tree with prds/TASKS.md (and prds/TASKS-archive.md
// when archive is not empty) and returns the repository root.
func makeRepo(t *testing.T, tasks, archive string) string {
	t.Helper()
	root := t.TempDir()
	gitInit(t, root)
	prds := filepath.Join(root, "prds")
	if err := os.MkdirAll(prds, 0o755); err != nil {
		t.Fatal(err)
	}
	if tasks != "" {
		if err := os.WriteFile(filepath.Join(prds, "TASKS.md"), []byte(tasks), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if archive != "" {
		if err := os.WriteFile(filepath.Join(prds, "TASKS-archive.md"), []byte(archive), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestResolveRepo(t *testing.T) {
	good := makeRepo(t, "# Tasks\n", "")
	noPrds := t.TempDir()
	gitInit(t, noPrds)
	notRepo := t.TempDir()
	tests := []struct {
		name    string
		dir     string
		wantErr string
	}{
		{"repo root", good, ""},
		{"subdirectory", filepath.Join(good, "prds"), ""},
		{"no prds dir", noPrds, "no prds/ directory"},
		{"outside git", notRepo, "not inside a git work tree"},
		{"missing dir", filepath.Join(notRepo, "nope"), "does not exist"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sd, err := resolveRepo(tt.dir)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				defer sd.Close()
				want, _ := filepath.EvalSymlinks(good)
				gotReal, _ := filepath.EvalSymlinks(sd.Root)
				if gotReal != want || sd.Prds != filepath.Join(sd.Root, "prds") {
					t.Fatalf("got %q %q", sd.Root, sd.Prds)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestResolveRepoDefault(t *testing.T) {
	root := makeRepo(t, "# Tasks\n", "")
	t.Chdir(filepath.Join(root, "prds"))
	sd, err := resolveRepo("")
	if err != nil {
		t.Fatal(err)
	}
	defer sd.Close()
	got := sd.Root
	// TempDir may sit behind a symlink (macOS /private), so compare real paths.
	want, _ := filepath.EvalSymlinks(root)
	gotReal, _ := filepath.EvalSymlinks(got)
	if gotReal != want {
		t.Fatalf("got %q want %q", gotReal, want)
	}

	t.Chdir(t.TempDir())
	if _, err := resolveRepo(""); err == nil {
		t.Fatal("expected error outside a git work tree")
	}
}

func TestLoadState(t *testing.T) {
	tests := []struct {
		name        string
		archive     string
		wantArchive bool
		wantErr     bool
	}{
		{"missing archive", "", false, false},
		{"archive present", "# Tasks Archive\n", true, false},
		{"malformed archive", "## Phase 1: X\n\n| # | Task | Notes | Status |\n|---|---|---|---|\n| 1.1 | a | b | c | d |\n", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := makeRepo(t, "# Tasks\n", tt.archive)
			sd, rerr := resolveRepo(root)
			if rerr != nil {
				t.Fatal(rerr)
			}
			defer sd.Close()
			tasks, archive, err := loadState(sd)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && (tasks == nil || (archive != nil) != tt.wantArchive) {
				t.Fatalf("tasks=%v archive=%v", tasks, archive)
			}
		})
	}
}

func TestMissingDirReportedByEveryCommand(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	for _, name := range []string{"status", "next", "start", "block", "add-phase", "import-prd", "config-check", "upgrade", "prune"} {
		t.Run(name, func(t *testing.T) {
			args := []string{name, "--dir", missing}
			switch name {
			case "start":
				args = append(args, "1.1")
			case "block":
				args = append(args, "--note", "x", "1.1")
			case "import-prd":
				args = append(args, "x.md")
			}
			code, _, errs := runCmd(args...)
			if code != 1 || !strings.Contains(errs, "does not exist") {
				t.Fatalf("code %d stderr %q", code, errs)
			}
		})
	}
}
