package editor

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"

	"kaijuengine.com/automation/session"
)

// Never write into the extension, project, or lock. A project extension
// shadowing a global ID must not inherit its settings.
func extensionPreferencePath(id, project string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(project + "\x00" + id))
	return filepath.Join(base, "kaiju", "extension-preferences", fmt.Sprintf("%x.json", key)), nil
}

func (ed *Editor) extensionPreferences(id string) session.Args {
	r := ed.extensions.runtimes[id]
	if r == nil {
		return session.Args{}
	}
	if r.preferences == nil {
		prefs, err := loadExtensionPreferences(id, r.project)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				slog.Warn("Could not read extension preferences", "extension", id, "error", err)
			}
			prefs = session.Args{}
		}
		r.preferences = prefs
	}
	return maps.Clone(r.preferences)
}

func loadExtensionPreferences(id, project string) (session.Args, error) {
	path, err := extensionPreferencePath(id, project)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (16<<10)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 16<<10 {
		return nil, errors.New("extension preferences exceed 16 KiB")
	}
	var prefs session.Args
	if err := json.Unmarshal(data, &prefs); err != nil {
		return nil, err
	}
	return prefs, session.ValidateExtensionPreferences(prefs)
}

func saveExtensionPreferences(id, project string, prefs session.Args) error {
	path, err := extensionPreferencePath(id, project)
	if err != nil {
		return err
	}
	data, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".preferences-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
