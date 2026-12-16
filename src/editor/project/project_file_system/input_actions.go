package project_file_system

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"kaijuengine.com/platform/hid"
)

// InputActionsPath is embedded by the game host template at compile time.
const InputActionsPath = ProjectCodeGameHostFolder + "/input_actions.json"

func inputRevision(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// ReadInputActions also supports older projects without an input map. Opening
// Settings must never modify their game source.
func ReadInputActions(fs *FileSystem) (hid.ActionConfig, string, error) {
	data, err := fs.ReadFile(InputActionsPath)
	if errors.Is(err, os.ErrNotExist) {
		return hid.ActionConfig{}, "missing", nil
	}
	if err != nil {
		return nil, "", err
	}
	cfg, err := hid.ParseActionConfig(data)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", InputActionsPath, err)
	}
	return cfg, inputRevision(data), nil
}

// SaveInputActions serializes Settings and automation writes and rejects
// stale edits. Replace the entire file so builds never see partial JSON.
func SaveInputActions(fs *FileSystem, cfg hid.ActionConfig, expectedRevision string) (string, error) {
	if cfg == nil {
		cfg = hid.ActionConfig{}
	}
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	fs.Lock(InputActionsPath)
	defer fs.Unlock(InputActionsPath)
	_, current, err := ReadInputActions(fs)
	if err != nil {
		return "", err
	}
	if current != expectedRevision {
		return "", errors.New("input actions changed on disk, reload before saving")
	}
	if err := fs.MkdirAll(ProjectCodeGameHostFolder, 0755); err != nil {
		return "", err
	}
	tmp := InputActionsPath + "." + rand.Text() + ".tmp"
	defer fs.Remove(tmp)
	if err := fs.WriteFile(tmp, data, 0644); err != nil {
		return "", err
	}
	if err := fs.Rename(tmp, InputActionsPath); err != nil {
		return "", err
	}
	return inputRevision(data), nil
}
