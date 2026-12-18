package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// renameFile is the rename step of WriteFileAtomic. Tests replace it to
// inject a failure.
var renameFile = func(r *os.Root, from, to string) error { return r.Rename(from, to) }

// maxSymlinkHops bounds the symlink chain WriteFileAtomic follows.
const maxSymlinkHops = 40

// shownPath is the path used in error messages for name inside r.
func shownPath(r *os.Root, name string) string {
	return filepath.Join(r.Name(), filepath.FromSlash(name))
}

// resolveLink follows symlinks at name inside r by hand (os.Root has no
// EvalSymlinks). An absolute target, or one that leaves the root, is refused.
// A missing name is returned unchanged.
func resolveLink(r *os.Root, name string) (string, error) {
	for range maxSymlinkHops {
		info, err := r.Lstat(name)
		if err != nil || info.Mode()&fs.ModeSymlink == 0 {
			return name, nil
		}
		target, err := r.Readlink(name)
		if err != nil {
			return "", fmt.Errorf("read link %s: %w", shownPath(r, name), err)
		}
		target = filepath.ToSlash(target)
		if path.IsAbs(target) {
			return "", fmt.Errorf("%s is a symlink to %s: absolute targets are refused", shownPath(r, name), target)
		}
		name = path.Join(path.Dir(name), target)
		if !filepath.IsLocal(name) {
			return "", fmt.Errorf("%s is a symlink that leaves the prds directory", shownPath(r, name))
		}
	}
	return "", fmt.Errorf("%s: too many levels of symbolic links", shownPath(r, name))
}

// WriteFileAtomic replaces name (relative to the root r) with data. It writes
// a temp file in the same directory, syncs it, and renames it over name, so a
// reader sees either the old or the new contents. The temp file is removed on
// any failure and the original is left untouched.
//
// If name already exists its permission bits are kept; perm applies only to a
// new file. A symlink at name is resolved first, so the link survives and its
// target is replaced. A symlink that is absolute or leaves the root is
// refused, as is any name that escapes the root.
//
// The helper does not lock: two processes that each read, modify and write
// will race, and the last rename wins. Commands that need stronger guarantees
// must check that the file is unchanged since they read it.
func WriteFileAtomic(r *os.Root, name string, data []byte, perm os.FileMode) (err error) {
	name = filepath.ToSlash(name)
	if name, err = resolveLink(r, name); err != nil {
		return err
	}
	if info, serr := r.Stat(name); serr == nil {
		perm = info.Mode().Perm()
	}
	dir, base := path.Dir(name), path.Base(name)
	var tmp *os.File
	var tmpName string
	for range 10 {
		tmpName = path.Join(dir, "."+base+".tmp-"+rand.Text())
		tmp, err = r.OpenFile(tmpName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	closed := false
	defer func() {
		if err != nil {
			if !closed {
				_ = tmp.Close()
			}
			_ = r.Remove(tmpName)
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err = tmp.Chmod(perm); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	closed = true
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err = renameFile(r, tmpName, name); err != nil {
		return fmt.Errorf("replace %s: %w", shownPath(r, name), err)
	}
	return nil
}

// LoadConfig reads and parses the config file name inside r.
func LoadConfig(r *os.Root, name string) (*Config, error) {
	data, err := r.ReadFile(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	return ParseConfig(data), nil
}

// SaveConfig writes c to name inside r atomically.
func SaveConfig(r *os.Root, name string, c *Config) error {
	return WriteFileAtomic(r, name, c.Bytes(), 0o644)
}

// LoadTasks reads and parses a TASKS.md or TASKS-archive.md file inside r.
func LoadTasks(r *os.Root, name string) (*TaskFile, error) {
	data, err := r.ReadFile(filepath.FromSlash(name))
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", shownPath(r, name), err)
	}
	return ParseTasks(data)
}

// SaveTasks writes f to name inside r atomically.
func SaveTasks(r *os.Root, name string, f *TaskFile) error {
	return WriteFileAtomic(r, name, f.Bytes(), 0o644)
}
