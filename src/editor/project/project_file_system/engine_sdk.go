/******************************************************************************/
/* engine_sdk.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project_file_system

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"
)

// EditorModuleRoot supplies the editor packages that are deliberately absent
// from game SDKs. A rawsrc editor already has a checkout. Packaged editors
// share a content-addressed snapshot independent of the editor_build scratch
// directory, which is deleted on each plugin rebuild.
func EditorModuleRoot() (string, error) {
	switch src := EngineFS.EngineFileSystemInterface.(type) {
	case interface{ Name() string }:
		return filepath.Abs(src.Name())
	case nil:
		// Programs using CreatePluginProject directly from a checkout do
		// not run the editor's main package to initialize EngineFS.
		_, file, _, ok := runtime.Caller(0)
		if !ok || !filepath.IsAbs(file) {
			return "", errors.New("no editor sources loaded, create the plugin from the Kaiju editor")
		}
		return filepath.Join(filepath.Dir(file), "../../.."), nil
	default:
		root, _, err := managedSDK("", editorSDK)
		return root, err
	}
}

// ManagedSDK resolves a content pin without consulting the current editor
// when the SDK is installed. An empty pin selects the editor's own runtime.
// A missing pin can only be restored by an editor with identical sources.
func ManagedSDK(version string) (root string, resolvedVersion string, err error) {
	return managedSDK(version, runtimeSDK)
}

func managedSDK(version string, mode sdkMode) (root string, resolvedVersion string, err error) {
	base := os.Getenv("KAIJU_SDK_ROOT")
	if base == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return "", "", err
		}
		base = filepath.Join(cache, "Kaiju", "SDKs")
	}
	if mode == editorSDK {
		base = filepath.Join(base, "editor")
	}
	base, err = filepath.Abs(base)
	if err != nil {
		return "", "", err
	}
	if version != "" {
		if len(version) != sha256.Size*2 || strings.ToLower(version) != version {
			return "", "", fmt.Errorf("invalid managed SDK version %q", version)
		}
		if _, err := hex.DecodeString(version); err != nil {
			return "", "", fmt.Errorf("invalid managed SDK version %q", version)
		}
		root = filepath.Join(base, version)
		if installed, err := installedSDK(root, version); installed || err != nil {
			return root, version, err
		}
	}
	if EngineFS.EngineFileSystemInterface == nil {
		return "", "", fmt.Errorf("managed SDK %q is unavailable in %s and no editor sources are loaded", version, base)
	}
	files, current, err := readSDK(EngineFS, mode)
	if err != nil {
		return "", "", fmt.Errorf("read editor runtime: %w", err)
	}
	if version != "" && version != current {
		return "", "", fmt.Errorf("managed SDK %s is missing from %s (editor provides %s), restore it or explicitly upgrade the project", version, base, current)
	}
	root = filepath.Join(base, current)
	if version == "" {
		if installed, err := installedSDK(root, current); installed || err != nil {
			return root, current, err
		}
	}
	if err := os.MkdirAll(base, 0755); err != nil {
		return "", "", err
	}
	if err := installSDK(root, files, current); err != nil {
		// Another process may have published the same version concurrently.
		if installed, verifyErr := installedSDK(root, current); installed || verifyErr != nil {
			return root, current, verifyErr
		}
		return "", "", err
	}
	return root, current, nil
}

func installedSDK(root, version string) (bool, error) {
	info, err := os.Lstat(root)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("expected a managed SDK directory at %s", root)
	}
	// Take the snapshot before reading the contents. A later edit must not
	// be recorded as verified just because it happened after the read.
	stamp, err := sdkStamp(root, version)
	if err != nil {
		return false, fmt.Errorf("inspect managed SDK %s: %w", root, err)
	}
	if os.Getenv("KAIJU_VERIFY_SDK") != "1" && stamp.matches(root) {
		return true, nil
	}
	// A failed full check must not leave a previously trusted stamp behind.
	_ = os.Remove(sdkStampPath(root))
	_, actual, err := readSDK(os.DirFS(root), verifySDK)
	if err != nil {
		return false, fmt.Errorf("read managed SDK %s: %w", root, err)
	}
	if actual != version {
		return false, fmt.Errorf("managed SDK at %s was modified, restore the original or select a custom checkout", root)
	}
	stamp.save(root)
	return true, nil
}

// EmbedSDK creates an independent, editable copy. An existing kaiju directory
// may contain user changes and is never replaced, merged or removed.
func EmbedSDK(projectRoot, sdkRoot string) error {
	root := filepath.Join(projectRoot, KaijuSrcFolder)
	if _, err := os.Lstat(root); err == nil {
		return &os.PathError{Op: "install SDK", Path: root, Err: os.ErrExist}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	files, _, err := readSDK(os.DirFS(sdkRoot), runtimeSDK)
	if err != nil {
		return fmt.Errorf("read engine sources at %s: %w", sdkRoot, err)
	}
	return installSDK(root, files, "")
}

// Delve builds __debug_bin on Unix and __debug_bin.exe on Windows.
// A running executable can also leave a copy with a numeric suffix.
func sdkBinary(name string) bool {
	base := strings.TrimRight(name, "0123456789")
	return strings.EqualFold(base, "__debug_bin") || strings.EqualFold(filepath.Ext(base), ".exe")
}

type sdkFile struct {
	name string
	data []byte
}

type sdkMode int

const (
	verifySDK sdkMode = iota
	runtimeSDK
	editorSDK
)

// Snapshot the bytes used for the hash so a concurrent edit to a rawsrc
// checkout cannot change what gets published under the computed version.
func readSDK(source fs.FS, mode sdkMode) ([]sdkFile, string, error) {
	var files []sdkFile
	var module string
	hash := sha256.New()
	err := fs.WalkDir(source, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if mode != verifySDK {
			// Keep all platforms, assembly, templates and embedded assets.
			// build/raw_game.go supplies the defaults for a shared runtime.
			if (mode == runtimeSDK && name == "editor") || strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if slices.Contains(skipFiles, name) || name == "build/title.go" || name == "editor_plugin_registry.go" ||
				name == "go.work" || name == "go.work.sum" || name == "kaijuengine.com" || sdkBinary(d.Name()) {
				return nil
			}
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unsupported SDK file %s", name)
		}
		data, err := fs.ReadFile(source, name)
		if err != nil {
			return err
		}
		if name == "go.mod" {
			module = modfile.ModulePath(data)
		}
		// WalkDir is lexical. Frame both variable-length inputs explicitly.
		fmt.Fprintf(hash, "%d:%s%d:", len(name), name, len(data))
		hash.Write(data)
		if mode != verifySDK {
			files = append(files, sdkFile{name, data})
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	if module != "kaijuengine.com" {
		return nil, "", errors.New("expected a kaijuengine.com module in go.mod")
	}
	return files, hex.EncodeToString(hash.Sum(nil)), nil
}

// Publish only complete trees. Rename cannot replace an existing directory.
func installSDK(root string, files []sdkFile, version string) error {
	temp, err := os.MkdirTemp(filepath.Dir(root), ".kaiju-sdk-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	// Overlap small file writes without opening thousands of files at once.
	// All workers must finish before cleanup or publication of the tree.
	const workers = 8
	var wg sync.WaitGroup
	var errs [workers]error
	for i := range min(workers, len(files)) {
		wg.Go(func() {
			for j := i; j < len(files); j += workers {
				if err := writeSDKFile(temp, files[j]); err != nil {
					errs[i] = err
					return
				}
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		return err
	}
	// The private tree was written from the exact bytes that formed the
	// pin. Capture its metadata before publishing it to other processes.
	var stamp sdkVerification
	if version != "" {
		stamp, err = sdkStamp(temp, version)
		if err != nil {
			return err
		}
	}
	if err := os.Rename(temp, root); err != nil {
		return err
	}
	if version != "" {
		stamp.save(root)
	}
	return nil
}

func writeSDKFile(root string, file sdkFile) error {
	local, err := filepath.Localize(file.name)
	if err != nil {
		return err
	}
	path := filepath.Join(root, local)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, file.data, 0644)
}
