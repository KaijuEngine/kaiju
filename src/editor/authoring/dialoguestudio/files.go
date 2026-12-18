// Package dialoguestudio owns the project-local Dialogue plugin's data files.
package dialoguestudio

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/systems/dialogue"
)

const (
	Folder      = "src/gameplay/dialogue"
	DefaultPath = Folder + "/Main.dialogue"
	Config      = "database/dialogue.json"
	maxBytes    = 8 << 20
)

type File struct {
	Path     string            `json:"path"`
	Revision string            `json:"revision"`
	Document dialogue.Document `json:"document"`
}

func Enabled(files *pfs.FileSystem) bool {
	if files == nil || !files.IsValid() {
		return false
	}
	data, err := read(files, Config)
	var cfg struct{ Enabled bool }
	return err == nil && json.Unmarshal(data, &cfg) == nil && cfg.Enabled
}

func SetEnabled(files *pfs.FileSystem, enabled bool) error {
	return write(files, Config, []byte(fmt.Sprintf("{\"enabled\":%t}\n", enabled)), nil)
}

func read(files *pfs.FileSystem, name string) ([]byte, error) {
	if files == nil {
		return nil, errors.New("open a project first")
	}
	if err := db.ValidateSourcePath(files, name); err != nil {
		return nil, err
	}
	f, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes || !utf8.Valid(data) {
		return nil, errors.New("expected UTF-8 text up to 8 MiB")
	}
	return data, nil
}

func revision(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func write(files *pfs.FileSystem, name string, data []byte, expected *string) error {
	if files == nil {
		return errors.New("open a project first")
	}
	if len(data) > maxBytes || !utf8.Valid(data) {
		return errors.New("expected UTF-8 text up to 8 MiB")
	}
	if err := db.ValidateSourcePath(files, name); err != nil {
		return err
	}
	files.Lock(name)
	defer files.Unlock(name)
	if expected != nil {
		old, err := read(files, name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err == nil && revision(old) != *expected || err != nil && *expected != "" {
			return errors.New("dialogue revision changed, reopen before saving")
		}
	}
	if err := files.MkdirAll(path.Dir(name), 0755); err != nil {
		return err
	}
	tmp := name + "." + rand.Text() + ".tmp"
	defer files.Remove(tmp)
	if err := files.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return files.Rename(tmp, name)
}

func checkName(name, folder, ext string) error {
	if path.Dir(name) != folder || !strings.HasSuffix(name, ext) || len(path.Base(name)) <= len(ext) || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
		return fmt.Errorf("choose a %s file in %s", ext, folder)
	}
	return nil
}

// CheckPath lets the workspace reject an invalid destination before editing a new draft.
func CheckPath(name string) error { return checkName(name, Folder, ".dialogue") }

func Open(files *pfs.FileSystem, name string) (File, error) {
	if err := CheckPath(name); err != nil {
		return File{}, err
	}
	data, err := read(files, name)
	if err != nil {
		return File{}, err
	}
	d, err := dialogue.Decode(data)
	if err != nil {
		return File{}, err
	}
	return File{Path: name, Revision: revision(data), Document: d}, nil
}

func Save(files *pfs.FileSystem, f File) (File, error) {
	if err := CheckPath(f.Path); err != nil {
		return File{}, err
	}
	data, err := f.Document.Encode()
	if err != nil {
		return File{}, err
	}
	if err := write(files, f.Path, data, &f.Revision); err != nil {
		return File{}, err
	}
	f.Revision = revision(data)
	return f, nil
}

func ReadScript(files *pfs.FileSystem, name string) (string, error) {
	if err := checkName(name, "Dialogue", ".txt"); err != nil {
		return "", err
	}
	data, err := read(files, name)
	return string(data), err
}
func WriteScript(files *pfs.FileSystem, name, script string) error {
	if err := checkName(name, "Dialogue", ".txt"); err != nil {
		return err
	}
	return write(files, name, []byte(script), nil)
}
