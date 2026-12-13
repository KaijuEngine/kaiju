package editor_plugin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
)

const (
	projectExtensions = "Extensions"
	extensionLock     = "extensions.lock"
	maxLockSize       = 1 << 20
)

// Check the lock and the two installed files into source control together.
// A pin identifies the version and origin also for offline installations.
type extensionPin struct {
	Version    string `json:"version"`
	Repository string `json:"repository,omitempty"`
	Commit     string `json:"commit,omitempty"`
	SHA256     string `json:"sha256"`
}

func pin(ext LuaExtension) extensionPin {
	// Hash the parsed manifest and normalized line endings so Git's checkout
	// settings on another OS do not invalidate an otherwise identical tool.
	data, _ := json.Marshal(luaManifest{"lua", 1, ext})
	hash := sha256.New()
	hash.Write(data)
	hash.Write([]byte{0})
	hash.Write([]byte(strings.ReplaceAll(ext.Source, "\r\n", "\n")))
	return extensionPin{ext.Version, ext.Repository, ext.Commit, fmt.Sprintf("%x", hash.Sum(nil))}
}

func readLock(root *os.Root) (map[string]extensionPin, error) {
	pins := make(map[string]extensionPin)
	data, err := readBoundedFile(root, extensionLock, maxLockSize)
	if errors.Is(err, os.ErrNotExist) {
		return pins, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &pins); err != nil {
		return nil, fmt.Errorf("%s: %w", extensionLock, err)
	}
	if pins == nil {
		return nil, errors.New("expected an object in extensions.lock")
	}
	return pins, nil
}

// Approvals belong to the current user, never to the checked-out project.
// Toggling a project extension only approves the exact version shown in Settings.
func approvalPath(ext LuaExtension) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(ext.Project + "\x00" + ext.ID))
	return filepath.Join(base, "kaiju", "extension-trust", fmt.Sprintf("%x", key)), nil
}

func setProjectApproval(ext LuaExtension, enabled bool) error {
	path, err := approvalPath(ext)
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if ext.Digest == "" {
		return errors.New("cannot approve an unverified extension")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(ext.Digest), 0o600)
}

func projectLua(root *os.Root, id string, expected extensionPin) (LuaExtension, error) {
	if !session.ValidExtensionID(id) {
		return LuaExtension{}, errors.New("invalid extension ID")
	}
	dir, err := root.OpenRoot(filepath.Join(projectExtensions, "lua_"+id))
	if err != nil {
		return LuaExtension{}, err
	}
	defer dir.Close()
	ext, err := readLuaExtension(dir, false)
	if err != nil {
		return LuaExtension{}, err
	}
	if id != ext.ID || pin(ext) != expected {
		return LuaExtension{}, errors.New("files differ from extensions.lock, review and reinstall the extension")
	}
	ext.Project, ext.Digest = root.Name(), expected.SHA256
	path, err := approvalPath(ext)
	if err != nil {
		return LuaExtension{}, err
	}
	approval, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return LuaExtension{}, err
	}
	ext.Enabled = string(approval) == ext.Digest
	if !ext.Enabled {
		ext.Source = ""
	}
	return ext, nil
}

// ProjectLuaExtensions never evaluates Lua. Only approved, locked versions
// expose source. Every pinned ID shadows an optional global installation,
// even if the project version is missing, unapproved or fails verification.
func ProjectLuaExtensions(projectRoot string, global ...LuaExtension) ([]LuaExtension, error) {
	project, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	pins, err := readLock(root)
	if err != nil {
		return nil, err
	}
	var extensions []LuaExtension
	var problems []error
	for _, ext := range global {
		if _, locked := pins[ext.ID]; !locked {
			extensions = append(extensions, ext)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(pins)) {
		ext, err := projectLua(root, id, pins[id])
		if err != nil {
			problems = append(problems, fmt.Errorf("project extension %q: %w", id, err))
			continue
		}
		extensions = append(extensions, ext)
	}
	return extensions, errors.Join(problems...)
}

// InstallProjectLua explicitly approves a local directory or public GitHub
// repository at the resolved revision. Reinstall from the installed directory
// to pin reviewed local edits. Never overwrite a developer's working files.
func InstallProjectLua(ctx context.Context, projectRoot, source string) (LuaExtension, error) {
	project, err := filepath.Abs(projectRoot)
	if err != nil {
		return LuaExtension{}, err
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return LuaExtension{}, err
	}
	defer root.Close()
	var ext LuaExtension
	if path, _ := parseGitURL(source); githubRepository.MatchString(path) {
		ext, err = fetchGitHubLua(ctx, githubLuaClient(), source)
	} else {
		ext, err = ReadLuaExtension(source)
	}
	if err != nil {
		return LuaExtension{}, err
	}
	if _, err := session.PrepareExtension(ctx, ext.ID, ext.Source); err != nil {
		return LuaExtension{}, fmt.Errorf("%s: %w", ext.Entry, err)
	}
	if err := ctx.Err(); err != nil {
		return LuaExtension{}, err
	}
	return installProjectLua(root, ext)
}

func installProjectLua(root *os.Root, ext LuaExtension) (LuaExtension, error) {
	// Serialize writers from the CLI and the editor. A reader only sees
	// complete locks. Unlisted folders do not participate in discovery.
	temp := extensionLock + ".tmp"
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return LuaExtension{}, err
	}
	published := false
	defer func() {
		if !published {
			root.Remove(temp)
		}
	}()
	pins, err := readLock(root)
	if err != nil {
		f.Close()
		return LuaExtension{}, err
	}
	pins[ext.ID] = pin(ext)
	data, err := json.MarshalIndent(pins, "", "  ")
	if err == nil && len(data) > maxLockSize {
		err = errors.New("extensions.lock exceeds 1 MiB")
	}
	if err == nil {
		_, err = f.Write(data)
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return LuaExtension{}, err
	}
	dest := filepath.Join(projectExtensions, "lua_"+ext.ID)
	if err := root.MkdirAll(projectExtensions, 0o755); err != nil {
		return LuaExtension{}, err
	}
	created := false
	if err := root.Mkdir(dest, 0o755); err == nil {
		created = true
		manifest, _ := json.MarshalIndent(luaManifest{"lua", 1, ext}, "", "  ")
		if len(manifest) > maxLuaFile {
			err = errors.New("installed manifest exceeds 64 KiB")
		} else if err = root.WriteFile(filepath.Join(dest, pluginConfigFile), manifest, 0o644); err == nil {
			err = root.WriteFile(filepath.Join(dest, ext.Entry), []byte(ext.Source), 0o644)
		}
		if err != nil {
			root.RemoveAll(dest)
			return LuaExtension{}, err
		}
	} else if errors.Is(err, os.ErrExist) {
		if _, err := projectLua(root, ext.ID, pins[ext.ID]); err != nil {
			return LuaExtension{}, fmt.Errorf("refusing to overwrite %s, review and reinstall from that directory: %w", dest, err)
		}
	} else {
		return LuaExtension{}, err
	}
	if err := root.Rename(temp, extensionLock); err != nil {
		if created {
			root.RemoveAll(dest)
		}
		return LuaExtension{}, err
	}
	published = true
	ext.Path = filepath.Join(root.Name(), dest)
	ext.Project, ext.Digest = root.Name(), pins[ext.ID].SHA256
	ext.Enabled = true
	if err := setProjectApproval(ext, true); err != nil {
		return LuaExtension{}, fmt.Errorf("installed but could not approve extension: %w", err)
	}
	return ext, nil
}
