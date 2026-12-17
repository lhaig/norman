package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// openRoot opens dir as an os.Root closed at the end of the test.
func openRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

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
		if err := WriteFileAtomic(openRoot(t, dir), "TASKS.md", []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := readString(t, path); got != content {
			t.Errorf("contents = %q, want %q", got, content)
		}
	}
	noTempFiles(t, dir, 1)
}

func TestWriteFileAtomicKeepsExistingMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.md")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(openRoot(t, dir), "f.md", []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestWriteFileAtomicFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "sub", "real.md")
	link := filepath.Join(dir, "link.md")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sub/real.md", link); err != nil {
		t.Skip("symlinks unavailable")
	}
	if err := WriteFileAtomic(openRoot(t, dir), "link.md", []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink was replaced by a regular file")
	}
	if readString(t, target) != "new" {
		t.Error("target not updated")
	}
}

func TestWriteFileAtomicRefusesEscapes(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "prds")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{dir, outside} {
		if err := os.Mkdir(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	victim := filepath.Join(outside, "victim.md")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	links := map[string]string{
		"abs.md":    victim,
		"rel.md":    "../outside/victim.md",
		"dirlink":   "../outside",
		"chain1.md": "chain2.md",
		"chain2.md": "../outside/victim.md",
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Skip("symlinks unavailable")
		}
	}
	r := openRoot(t, dir)
	for _, name := range []string{"abs.md", "rel.md", "dirlink/victim.md", "chain1.md", "../outside/victim.md", victim} {
		t.Run(name, func(t *testing.T) {
			if err := WriteFileAtomic(r, name, []byte("pwned"), 0o644); err == nil {
				t.Fatal("expected refusal")
			}
			if got := readString(t, victim); got != "keep" {
				t.Errorf("outside file changed to %q", got)
			}
			noTempFiles(t, outside, 1)
		})
	}
}

func TestWriteFileAtomicSymlinkLoop(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink("b.md", filepath.Join(dir, "a.md")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if err := os.Symlink("a.md", filepath.Join(dir, "b.md")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(openRoot(t, dir), "a.md", []byte("x"), 0o644); err == nil {
		t.Fatal("expected error for a symlink loop")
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
	renameFile = func(*os.Root, string, string) error { return injected }

	err := WriteFileAtomic(openRoot(t, dir), "TASKS.md", []byte("replacement"), 0o644)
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
	if err := WriteFileAtomic(openRoot(t, dir), "f.md", []byte("new"), 0o644); err == nil {
		t.Fatal("expected error")
	}
	if got := readString(t, path); got != "original" {
		t.Errorf("original changed to %q", got)
	}
}

func TestSaveLoadHelpers(t *testing.T) {
	dir := t.TempDir()
	r := openRoot(t, dir)
	data := readFixture(t, "multi.md")
	tp := filepath.Join(dir, "TASKS.md")
	if err := os.WriteFile(tp, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := LoadTasks(r, "TASKS.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveTasks(r, "TASKS.md", f); err != nil || readString(t, tp) != string(data) {
		t.Errorf("tasks save changed file: %v", err)
	}
	cdata := readFixture(t, "real-config.md")
	cp := filepath.Join(dir, "config.md")
	if err := os.WriteFile(cp, cdata, 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := LoadConfig(r, "config.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(r, "config.md", c); err != nil || readString(t, cp) != string(cdata) {
		t.Errorf("config save changed file: %v", err)
	}
	if _, err := LoadTasks(r, "missing.md"); err == nil {
		t.Error("expected error for missing file")
	}
	if _, err := LoadConfig(r, "missing.md"); err == nil {
		t.Error("expected error for missing file")
	}
	if _, err := LoadTasks(r, "../TASKS.md"); err == nil {
		t.Error("expected error for a name that leaves the root")
	}
}
