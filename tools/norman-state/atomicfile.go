package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// renameFile is the rename step of WriteFileAtomic. Tests replace it to
// inject a failure.
var renameFile = os.Rename

// WriteFileAtomic replaces path with data. It writes a temp file in the same
// directory, syncs it, and renames it over path, so a reader sees either the
// old or the new contents. The temp file is removed on any failure and the
// original is left untouched.
//
// If path already exists its permission bits are kept; perm applies only to a
// new file. A symlink at path is resolved first, so the link survives and its
// target is replaced.
//
// The helper does not lock: two processes that each read, modify and write
// will race, and the last rename wins. Commands that need stronger guarantees
// must check that the file is unchanged since they read it.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) (err error) {
	if resolved, rerr := filepath.EvalSymlinks(path); rerr == nil {
		path = resolved
	}
	if info, serr := os.Stat(path); serr == nil {
		perm = info.Mode().Perm()
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	closed := false
	defer func() {
		if err != nil {
			if !closed {
				_ = tmp.Close()
			}
			_ = os.Remove(tmpName)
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
	if err = renameFile(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// LoadConfig reads and parses the config file at path.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	return ParseConfig(data)
}

// SaveConfig writes c to path atomically.
func SaveConfig(path string, c *Config) error {
	return WriteFileAtomic(path, c.Bytes(), 0o644)
}

// LoadTasks reads and parses a TASKS.md or TASKS-archive.md file at path.
func LoadTasks(path string) (*TaskFile, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	return ParseTasks(data)
}

// SaveTasks writes f to path atomically.
func SaveTasks(path string, f *TaskFile) error {
	return WriteFileAtomic(path, f.Bytes(), 0o644)
}
