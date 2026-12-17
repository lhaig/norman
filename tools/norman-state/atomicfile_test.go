package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func readString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func noTempFiles(t *testing.T, dir string, want int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != want {
		t.Errorf("dir has %d entries, want %d: %v", len(entries), want, entries)
	}
}

func TestWriteFileAtomicCreatesAndReplaces(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "TASKS.md")
	for _, content := range []string{"first\n", "second\n"} {
		if err := WriteFileAtomic(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := readString(t, path); got != content {
			t.Errorf("contents = %q, want %q", got, content)
		}
	}
	noTempFiles(t, dir, 1)
}

func TestWriteFileAtomicKeepsExistingMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.md")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestWriteFileAtomicFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.md")
	link := filepath.Join(dir, "link.md")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks unavailable")
	}
	if err := WriteFileAtomic(link, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink was replaced by a regular file")
	}
	if readString(t, target) != "new" {
		t.Error("target not updated")
	}
}

func TestWriteFileAtomicInjectedRenameFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "TASKS.md")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := renameFile
	t.Cleanup(func() { renameFile = orig })
	injected := errors.New("injected")
	renameFile = func(string, string) error { return injected }

	err := WriteFileAtomic(path, []byte("replacement"), 0o644)
	if !errors.Is(err, injected) {
		t.Fatalf("err = %v, want injected", err)
	}
	if got := readString(t, path); got != "original" {
		t.Errorf("original changed to %q", got)
	}
	noTempFiles(t, dir, 1)
}

func TestWriteFileAtomicUnwritableDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "f.md")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // test needs a read-only dir
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // restore so TempDir cleanup works
	if err := WriteFileAtomic(path, []byte("new"), 0o644); err == nil {
		t.Fatal("expected error")
	}
	if got := readString(t, path); got != "original" {
		t.Errorf("original changed to %q", got)
	}
}

func TestSaveLoadHelpers(t *testing.T) {
	dir := t.TempDir()
	data := readFixture(t, "multi.md")
	tp := filepath.Join(dir, "TASKS.md")
	if err := os.WriteFile(tp, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := LoadTasks(tp)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveTasks(tp, f); err != nil || readString(t, tp) != string(data) {
		t.Errorf("tasks save changed file: %v", err)
	}
	cdata := readFixture(t, "real-config.md")
	cp := filepath.Join(dir, "config.md")
	if err := os.WriteFile(cp, cdata, 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := LoadConfig(cp)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(cp, c); err != nil || readString(t, cp) != string(cdata) {
		t.Errorf("config save changed file: %v", err)
	}
	if _, err := LoadTasks(filepath.Join(dir, "missing.md")); err == nil {
		t.Error("expected error for missing file")
	}
	if _, err := LoadConfig(filepath.Join(dir, "missing.md")); err == nil {
		t.Error("expected error for missing file")
	}
}
