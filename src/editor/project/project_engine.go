package project

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

type EngineConfig = pfs.EngineConfig

func (p *Project) EngineConfig() (EngineConfig, error) {
	return p.fileSystem.EngineConfig()
}

// ConfigureEngine works even when the previous SDK is unavailable. Do not
// open a second editor session or rewrite unrelated settings during repair.
func ConfigureEngine(projectRoot string, config EngineConfig) error {
	root, err := os.OpenRoot(projectRoot)
	if err != nil {
		return err
	}
	defer root.Close()
	var p Project
	p.fileSystem.Root = root
	data, err := root.ReadFile(pfs.ProjectConfigFile)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &p.Settings); err != nil {
		return err
	}
	return p.configureEngine(config, true)
}

func (p *Project) SetEngine(config EngineConfig) error {
	p.buildMu.Lock()
	err := p.configureEngine(config, true)
	p.buildMu.Unlock()
	if err == nil {
		p.ReadSourceCode()
	}
	return err
}

func (p *Project) configureEngine(config EngineConfig, install bool) error {
	fs := &p.fileSystem
	config, root, err := fs.ResolveEngine(config, install)
	if err != nil {
		return err
	}
	var launcher []engineFile
	if install {
		launcher, err = p.webLauncherUpgrade(root)
		if err != nil {
			return err
		}
	}
	return p.useEngine(config, root, launcher...)
}

// Projects own their launcher sources. Only migrate the unchanged, pre-split
// template on an explicit SDK update, in the same transaction as the SDK pin.
func (p *Project) webLauncherUpgrade(root string) ([]engineFile, error) {
	const std = pfs.ProjectCodeFolder + "/main.std.go"
	const web = pfs.ProjectCodeFolder + "/main_js.go"
	if _, err := p.fileSystem.Lstat(web); !errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	old, err := p.fileSystem.ReadFile(std)
	if err != nil || bytes.HasPrefix(old, []byte("//go:build")) {
		return nil, nil
	}
	sdk, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer sdk.Close()
	browser, err := sdk.ReadFile("main_js.go")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil // Older or custom SDK without a split launcher.
	}
	if err != nil {
		return nil, err
	}
	native, err := sdk.ReadFile("main.std.go")
	if err != nil {
		return nil, err
	}
	lf := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
	previous, ok := bytes.CutPrefix(lf(native), []byte("//go:build !js\n\n"))
	if !ok || !bytes.Equal(lf(old), previous) {
		return nil, nil
	}
	return []engineFile{{path: std, data: native}, {path: web, data: browser}}, nil
}

func (p *Project) useEngine(config EngineConfig, root string, launcher ...engineFile) error {
	fs := &p.fileSystem
	work, err := fs.Workspace(root)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	files := []engineFile{{path: pfs.ProjectWorkFile, data: work}}
	files = append(files, launcher...)
	files = append(files, p.titleFiles(config)...)
	files = append(files, engineFile{path: pfs.EngineConfigFile, data: append(data, '\n')})
	if err := publishEngineFiles(fs, files); err != nil {
		return err
	}
	fs.SetActiveEngineRoot(config, root)
	return nil
}

// The project-local workspace lets gopls and plain Go commands use the
// same engine as the editor. Override inherited workspaces for builds.
func (p *Project) buildEnvironment(env []string) []string {
	if !p.fileSystem.Exists(pfs.EngineConfigFile) {
		return env
	}
	work, err := filepath.Abs(p.fileSystem.FullPath(pfs.ProjectWorkFile))
	if err != nil {
		return env
	}
	return append(env, "GOWORK="+work)
}

type engineFile struct {
	path   string
	data   []byte
	old    []byte
	exists bool
}

func replaceEngineFile(fs *pfs.FileSystem, path string, data []byte) error {
	tmp := path + "." + rand.Text() + ".tmp"
	if err := fs.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	defer fs.Remove(tmp)
	return fs.Rename(tmp, path)
}

// Inspect every destination before replacing any, and publish the mode last.
// A failed switch should leave the previous workspace usable.
func publishEngineFiles(fs *pfs.FileSystem, files []engineFile) error {
	var pending []engineFile
	for _, f := range files {
		old, err := fs.ReadFile(f.path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if bytes.Equal(old, f.data) {
			continue
		}
		if f.path == gameConfigFile && err == nil && !bytes.HasPrefix(old, []byte(generatedHeader)) {
			return fmt.Errorf("refusing to replace user-owned %s", f.path)
		}
		f.old, f.exists = old, err == nil
		pending = append(pending, f)
	}
	for i, f := range pending {
		if err := replaceEngineFile(fs, f.path, f.data); err != nil {
			for _, prev := range pending[:i] {
				if prev.exists {
					err = errors.Join(err, replaceEngineFile(fs, prev.path, prev.old))
				} else {
					err = errors.Join(err, fs.Remove(prev.path))
				}
			}
			return fmt.Errorf("update %s: %w", f.path, err)
		}
	}
	return nil
}
