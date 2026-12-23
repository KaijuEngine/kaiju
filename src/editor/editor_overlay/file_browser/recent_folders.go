package file_browser

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"kaijuengine.com/editor/internal/userfiles"
	"kaijuengine.com/platform/filesystem"
)

const maxRecentFolders = 5

// Keep picker history separate from settings so a selection in one editor
// window can't overwrite preferences or recent projects in another.
func recentFolders(edit func([]string) []string) ([]string, error) {
	dir, err := filesystem.GameDirectory()
	if err != nil {
		return nil, err
	}
	unlock, err := userfiles.Lock(filepath.Join(dir, "recent_folders.lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	path := filepath.Join(dir, "recent_folders.json")
	var folders []string
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &folders); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if edit == nil {
		return folders, nil
	}
	updated := edit(folders)
	if slices.Equal(updated, folders) {
		return folders, nil
	}
	data, err = json.Marshal(updated)
	if err != nil {
		return nil, err
	}
	return updated, os.WriteFile(path, data, 0600)
}

func (c Config) selectionFolders(paths []string) []string {
	var folders []string
	for _, path := range paths {
		if path == "" {
			continue
		}
		isFolder := c.OnlyFolders
		if !c.OnlyFolders && !c.OnlyFiles {
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			isFolder = info.IsDir()
		}
		if !isFolder {
			path = filepath.Dir(path)
		}
		folders = append(folders, path)
	}
	return folders
}

func mergeRecentFolders(selected, previous []string) []string {
	folders := make([]string, 0, maxRecentFolders)
	for _, paths := range [][]string{selected, previous} {
		for _, path := range paths {
			abs, err := filepath.Abs(path)
			if err != nil || slices.ContainsFunc(folders, func(p string) bool {
				return p == abs || runtime.GOOS == "windows" && strings.EqualFold(p, abs)
			}) {
				continue
			}
			folders = append(folders, abs)
			if len(folders) == maxRecentFolders {
				return folders
			}
		}
	}
	return folders
}

// Wrap the callback once for the built-in, direct system and nested pickers.
// Resolve relative paths before the callback can change the working directory.
func (c Config) withRecentFolders() Config {
	if confirm := c.OnConfirm; confirm != nil {
		c.OnConfirm = func(paths []string) {
			selected := c.selectionFolders(paths)
			if _, err := recentFolders(func(previous []string) []string {
				return mergeRecentFolders(selected, previous)
			}); err != nil {
				slog.Warn("Cannot save recent folders", "error", err)
			}
			confirm(paths)
		}
	}
	return c
}
