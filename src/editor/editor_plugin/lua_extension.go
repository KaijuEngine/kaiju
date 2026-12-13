package editor_plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
)

const (
	maxLuaFile  = 64 << 10 // Same limit as a tool in session.Toolbox.
	luaDisabled = ".disabled"
	luaStaging  = ".kaiju-install-"
)

// LuaExtension is a snapshot of one installed tool. Path is the local
// directory. The manifest never controls paths outside it or activation.
type LuaExtension struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	Author      string `json:"author,omitempty"`
	Entry       string `json:"entry"`
	Repository  string `json:"repository,omitempty"`
	Commit      string `json:"commit,omitempty"`

	Path    string `json:"-"`
	Source  string `json:"-"`
	Enabled bool   `json:"-"`
	Project string `json:"-"` // Absolute project root, empty for global installations.
	Digest  string `json:"-"`
}

type luaManifest struct {
	Type       string `json:"type"`
	APIVersion int    `json:"apiVersion"`
	LuaExtension
}

var luaFileName = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*\.lua$`)

func parseLuaManifest(data []byte) (luaManifest, error) {
	var m luaManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return m, err
	}
	switch {
	case m.Type != "lua":
		return m, errors.New("expected a Lua extension")
	case m.APIVersion != 1:
		return m, fmt.Errorf("unsupported Lua extension API version %d (expected 1)", m.APIVersion)
	case !session.ValidExtensionID(m.ID):
		return m, fmt.Errorf("invalid Lua extension ID %q (expected e.g. com.example.stairs)", m.ID)
	case strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.Version) == "":
		return m, errors.New("extension name and version are required")
	case !luaFileName.MatchString(m.Entry) || !filepath.IsLocal(m.Entry):
		return m, errors.New("entry must be a Lua filename in the extension directory")
	}
	return m, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds %d bytes", limit)
	}
	return data, err
}

func readLuaFile(dir *os.Root, file string) ([]byte, error) {
	return readBoundedFile(dir, file, maxLuaFile)
}

func readBoundedFile(dir *os.Root, file string, limit int64) ([]byte, error) {
	info, err := dir.Stat(file)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular file", file)
	}
	f, err := dir.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readLimited(f, limit)
}

// ReadLuaExtension reads both files for explicit validation, even if disabled.
// Call session.PrepareExtension to validate the tool definition before use.
func ReadLuaExtension(path string) (LuaExtension, error) {
	dir, err := os.OpenRoot(path)
	if err != nil {
		return LuaExtension{}, err
	}
	defer dir.Close()
	return readLuaExtension(dir, false)
}

// Ignore native manifests before decoding Lua fields (native Version is a number).
func loadLuaExtension(path string) (LuaExtension, error) {
	dir, err := os.OpenRoot(path)
	if err != nil {
		return LuaExtension{}, err
	}
	defer dir.Close()
	return readLuaExtension(dir, true)
}

func readLuaExtension(dir *os.Root, discover bool) (LuaExtension, error) {
	data, err := readLuaFile(dir, pluginConfigFile)
	if discover && errors.Is(err, os.ErrNotExist) {
		return LuaExtension{}, nil
	}
	if err != nil {
		return LuaExtension{}, err
	}
	if discover {
		var header struct{ Type string }
		if err := json.Unmarshal(data, &header); err != nil || header.Type != "lua" {
			return LuaExtension{}, err
		}
	}
	m, err := parseLuaManifest(data)
	if err != nil {
		return LuaExtension{}, err
	}
	ext := m.LuaExtension
	ext.Path = dir.Name()
	if discover {
		if _, err := dir.Lstat(luaDisabled); err == nil {
			return ext, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return ext, err
		}
	}
	source, err := readLuaFile(dir, ext.Entry)
	if err != nil {
		return ext, err
	}
	ext.Enabled = true
	ext.Source = string(source)
	return ext, nil
}

// LuaExtensions returns all readable Lua extensions. A malformed neighbor
// yields a diagnostic alongside the usable results, never a partial source.
func LuaExtensions(previous []LuaExtension) ([]LuaExtension, error) {
	dir, err := PluginsFolder()
	if err != nil {
		return previous, err
	}
	extensions, _, err := scanLuaExtensions(dir, previous)
	return extensions, err
}

// Reserve every declared ID, even when a source file is currently broken.
// A duplicate must never win by virtue of directory enumeration order.
func scanLuaExtensions(dir string, previous []LuaExtension) ([]LuaExtension, map[string]int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return previous, nil, err
	}
	counts := make(map[string]int)
	var result []LuaExtension
	var problems []error
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), luaStaging) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		ext, err := loadLuaExtension(path)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", entry.Name(), err))
			// Preserve only the specific file being edited. Deleted, disabled
			// and conflicting extensions must still leave the active registry.
			for _, old := range previous {
				if old.Path == path && (ext.ID == "" || ext.ID == old.ID) {
					if _, disabled := os.Lstat(filepath.Join(path, luaDisabled)); !errors.Is(disabled, os.ErrNotExist) {
						old.Enabled, old.Source = false, ""
					}
					ext, err = old, nil
					break
				}
			}
		}
		if ext.ID != "" {
			counts[ext.ID]++
			if counts[ext.ID] == 2 {
				problems = append(problems, fmt.Errorf("duplicate extension ID %q", ext.ID))
			}
		}
		if err == nil && ext.ID != "" {
			result = append(result, ext)
		}
	}
	result = slices.DeleteFunc(result, func(e LuaExtension) bool { return counts[e.ID] > 1 })
	return result, counts, errors.Join(problems...)
}

// SetLuaEnabled keeps user preferences separate from the author's manifest.
func SetLuaEnabled(ext LuaExtension, enabled bool) error {
	if ext.Project != "" {
		return setProjectApproval(ext, enabled)
	}
	dir, err := os.OpenRoot(ext.Path)
	if err != nil {
		return err
	}
	defer dir.Close()
	if enabled {
		err = dir.Remove(luaDisabled)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	f, err := dir.OpenFile(luaDisabled, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}
