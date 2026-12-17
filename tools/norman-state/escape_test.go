package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// symlinkDirOutside replaces prds/<name> in dir with a symlink to a new
// directory outside the repository that holds a copy of the old contents. It
// returns the outside directory.
func symlinkDirOutside(t *testing.T, dir, name string) string {
	t.Helper()
	outside := t.TempDir()
	link := filepath.Join(dir, "prds", name)
	entries, err := os.ReadDir(link)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(link, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(outside, e.Name()), string(b))
	}
	if err := os.RemoveAll(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("symlinks unavailable")
	}
	return outside
}

// dirNames lists the entry names of dir.
func dirNames(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, ",")
}

func TestStartRefusesPRDFolderSymlinkedOutside(t *testing.T) {
	for _, folder := range []string{"backlog", "active"} {
		t.Run(folder, func(t *testing.T) {
			dir := newRepo(t)
			outside := symlinkDirOutside(t, dir, folder)
			before, status, listing := readTasks(t, dir), git(t, dir, "status", "--porcelain"), dirNames(t, outside)

			code, out, errs := runCmd("start", "--dir", dir, "1.1")
			if code != 1 || out != "" || !strings.Contains(errs, "escapes") {
				t.Fatalf("code %d stdout %q stderr %q", code, out, errs)
			}
			if readTasks(t, dir) != before {
				t.Error("TASKS.md changed")
			}
			if got := git(t, dir, "status", "--porcelain"); got != status {
				t.Errorf("git status = %q, want %q", got, status)
			}
			if got := dirNames(t, outside); got != listing {
				t.Errorf("outside directory changed: %q, want %q", got, listing)
			}
		})
	}
}

func TestStartLeavesNonBacklogLinkAlone(t *testing.T) {
	dir := newRepo(t)
	symlinkDirOutside(t, dir, "backlog")
	code, _, errs := runCmd("start", "--dir", dir, "1.4")
	if code != 0 {
		t.Fatalf("code %d: %s", code, errs)
	}
}

func TestBlockRefusesTasksSymlinkedOutside(t *testing.T) {
	dir := newRepo(t)
	outside := t.TempDir()
	target := filepath.Join(outside, "TASKS.md")
	writeTestFile(t, target, readTasks(t, dir))
	link := filepath.Join(dir, "prds", "TASKS.md")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks unavailable")
	}
	before := readString(t, target)
	code, _, errs := runCmd("block", "--dir", dir, "--note", "x", "1.1")
	if code != 1 || errs == "" {
		t.Fatalf("code %d stderr %q", code, errs)
	}
	if got := readString(t, target); got != before {
		t.Error("file outside prds/ changed")
	}
}

func TestImportPrdRefusesFolderSymlinkedOutside(t *testing.T) {
	for _, folder := range []string{"research", "backlog"} {
		t.Run(folder, func(t *testing.T) {
			dir := newPrdsRepo(t)
			git(t, dir, "add", ".")
			git(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")
			outside := symlinkDirOutside(t, dir, folder)
			if folder == "backlog" {
				// Make the name free so only the escape can stop the command.
				if err := os.Remove(filepath.Join(outside, "x.md")); err != nil {
					t.Fatal(err)
				}
			}
			status, listing := git(t, dir, "status", "--porcelain"), dirNames(t, outside)

			code, out, errs := runImportPrdCLI(dir, "x.md")
			if code != 1 || out != "" || !strings.Contains(errs, "escapes") {
				t.Fatalf("code %d stdout %q stderr %q", code, out, errs)
			}
			if got := git(t, dir, "status", "--porcelain"); got != status {
				t.Errorf("git status = %q, want %q", got, status)
			}
			if got := dirNames(t, outside); got != listing {
				t.Errorf("outside directory changed: %q, want %q", got, listing)
			}
		})
	}
}

func TestAddPhaseRefusesBacklogSymlinkedOutside(t *testing.T) {
	dir := newPrdsRepo(t)
	symlinkDirOutside(t, dir, "backlog")
	in := `{"name":"P","tasks":[{"task":"t","prd":"backlog/x.md"}]}`
	code, _, errs := runAddPhaseCLI(dir, in)
	if code != 1 || !strings.Contains(errs, "does not exist") {
		t.Fatalf("code %d stderr %q", code, errs)
	}
	if exists(dir, "prds/TASKS.md") {
		t.Error("TASKS.md was written")
	}
}
