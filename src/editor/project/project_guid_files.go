package project

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
)

// guidFS is the subset of the rooted project filesystem used during commit.
type guidFS interface {
	Lstat(string) (fs.FileInfo, error)
	ReadFile(string) ([]byte, error)
	OpenFile(string, int, fs.FileMode) (*os.File, error)
	Rename(string, string) error
	Remove(string) error
}

func (f *guidFile) stage(root guidFS) error {
	info, err := root.Lstat(f.path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular file: %s", f.path)
	}
	if f.data == nil {
		return nil
	}
	name := filepath.Join(filepath.Dir(f.path), ".guid-"+rand.Text())
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	f.temp = name
	_, err = file.Write(f.data)
	return errors.Join(err, file.Close())
}

func (f *guidFile) install(root guidFS) error {
	if err := f.unchanged(root); err != nil {
		return err
	}
	if f.path != f.dest {
		if _, err := root.Lstat(f.dest); !errors.Is(err, fs.ErrNotExist) {
			if err != nil {
				return err
			}
			return fmt.Errorf("destination already exists: %s", f.dest)
		}
	}
	src := f.path
	if f.data != nil {
		backup := filepath.Join(filepath.Dir(f.path), ".guid-backup-"+rand.Text())
		if err := root.Rename(f.path, backup); err != nil {
			return err
		}
		f.backup = backup
		src = f.temp
	}
	if err := root.Rename(src, f.dest); err != nil {
		return err
	}
	f.installed = true
	f.temp = ""
	return nil
}

func (f *guidFile) rollback(root guidFS) error {
	src := f.backup
	if f.installed {
		if src == "" {
			src = f.dest
		} else if err := root.Remove(f.dest); err != nil {
			return fmt.Errorf("restore %s from %s manually: %w", f.path, src, err)
		}
	}
	if src != "" {
		if err := root.Rename(src, f.path); err != nil {
			return fmt.Errorf("restore %s from %s manually: %w", f.path, src, err)
		}
	}
	return nil
}

func commitGuidFiles(root guidFS, files []guidFile, publish func() error) (err error) {
	defer func() {
		for i := len(files) - 1; i >= 0; i-- {
			f := &files[i]
			cleanup := f.backup
			if err != nil {
				err = errors.Join(err, f.rollback(root))
				cleanup = f.temp
			}
			if cleanup != "" {
				if e := root.Remove(cleanup); e != nil {
					slog.Warn("could not remove GUID transaction file", "path", cleanup, "error", e)
				}
			}
		}
	}()
	for i := range files {
		if err = files[i].stage(root); err != nil {
			return fmt.Errorf("preparing %s: %w", files[i].path, err)
		}
	}
	for i := range files {
		if err = files[i].install(root); err != nil {
			return fmt.Errorf("updating %s: %w", files[i].path, err)
		}
	}
	return publish()
}
