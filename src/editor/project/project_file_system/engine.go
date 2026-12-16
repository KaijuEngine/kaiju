package project_file_system

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

const EngineConfigFile = "engine.json"

type EngineConfig struct {
	Mode    string `json:"mode"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
}

func (fs *FileSystem) EngineConfig() (EngineConfig, error) {
	raw, err := fs.ReadFile(EngineConfigFile)
	if errors.Is(err, os.ErrNotExist) {
		// Projects created before SDK support own their kaiju directory.
		return EngineConfig{Mode: "embedded"}, nil
	}
	if err != nil {
		return EngineConfig{}, err
	}
	var c EngineConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("read engine.json: %w", err)
	}
	if c.Mode == "" || c.Mode == "managed" && c.Version == "" {
		return c, errors.New("engine.json must specify a mode and pin managed SDKs")
	}
	return c, nil
}

// ResolveEngine accepts a custom repository or module directory. Only an
// explicit install may create an embedded copy or select an unpinned SDK.
func (fs *FileSystem) ResolveEngine(c EngineConfig, install bool) (EngineConfig, string, error) {
	base, err := filepath.Abs(fs.Name())
	if err != nil {
		return c, "", err
	}
	var root string
	switch c.Mode {
	case "managed":
		if c.Path != "" || (!install && c.Version == "") {
			return c, "", errors.New("managed engines require a version and no custom path")
		}
		root, c.Version, err = ManagedSDK(c.Version)
		if err != nil {
			return c, "", err
		}
	case "embedded":
		if c.Path != "" || c.Version != "" {
			return c, "", errors.New("embedded engines use the project's kaiju directory")
		}
		root = filepath.Join(base, KaijuSrcFolder)
		if _, err := os.Lstat(root); install && errors.Is(err, os.ErrNotExist) {
			// If switching from managed, embed the same pinned runtime.
			var pin string
			if prev, e := fs.EngineConfig(); e == nil && prev.Mode == "managed" {
				pin = prev.Version
			}
			sdk, _, err := ManagedSDK(pin)
			if err != nil {
				return c, "", err
			}
			if err := EmbedSDK(base, sdk); err != nil {
				return c, "", err
			}
		}
	case "custom":
		if strings.TrimSpace(c.Path) == "" || c.Version != "" {
			return c, "", errors.New("custom engines require a checkout path and no version")
		}
		root = filepath.Clean(c.Path)
		if !filepath.IsAbs(root) {
			root = filepath.Join(base, root)
		}
		if _, err := os.Stat(filepath.Join(root, "go.mod")); errors.Is(err, os.ErrNotExist) {
			root = filepath.Join(root, "src")
		}
	default:
		return c, "", fmt.Errorf("unknown engine mode %q", c.Mode)
	}
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return c, "", fmt.Errorf("%s engine: %w", c.Mode, err)
	}
	if modfile.ModulePath(data) != "kaijuengine.com" {
		return c, "", fmt.Errorf("%s is not a kaijuengine.com module", root)
	}
	for _, name := range []string{"engine/host.go", "build/raw_game.go"} {
		if name == "build/raw_game.go" && c.Mode == "embedded" && fs.Exists(ProjectCodeGameTitle) {
			continue
		}
		if info, err := os.Stat(filepath.Join(root, name)); err != nil || !info.Mode().IsRegular() {
			return c, "", fmt.Errorf("incomplete %s engine at %s: missing %s", c.Mode, root, name)
		}
	}
	return c, root, nil
}

type activeEngine struct {
	config EngineConfig
	root   string
}

// SetActiveEngineRoot publishes the validated root after a successful switch.
// Template lookups and reference searches need not hash the whole SDK again.
func (fs *FileSystem) SetActiveEngineRoot(config EngineConfig, root string) {
	fs.activeEngine.Store(&activeEngine{config, root})
}

// ActiveEngineRoot only returns an already validated SDK. A cache lookup
// must not install a new SDK if engine.json changed outside the editor.
func (fs *FileSystem) ActiveEngineRoot(config EngineConfig) (string, bool) {
	if cached := fs.activeEngine.Load(); cached != nil && cached.config == config {
		return cached.root, true
	}
	return "", false
}

func (fs *FileSystem) EngineRoot() (string, error) {
	c, err := fs.EngineConfig()
	if err != nil {
		return "", err
	}
	if root, ok := fs.ActiveEngineRoot(c); ok {
		return root, nil
	}
	_, root, err := fs.ResolveEngine(c, false)
	return root, err
}

func (fs *FileSystem) HasEngineCode() bool {
	_, err := fs.EngineRoot()
	return err == nil
}

func (fs *FileSystem) ReadEngineFile(path string) ([]byte, error) {
	root, err := fs.EngineRoot()
	if err != nil {
		return nil, err
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.ReadFile(path)
}

// Workspace preserves extra modules, replacements and toolchain directives.
// The marker identifies our use line even after a checkout moves machines.
func (fs *FileSystem) Workspace(engineRoot string) ([]byte, error) {
	const marker = "// kaiju:engine"
	data, err := fs.ReadFile(ProjectWorkFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	w, err := modfile.ParseWork(ProjectWorkFile, data, nil)
	if err != nil {
		return nil, err
	}
	base, err := filepath.Abs(fs.Name())
	if err != nil {
		return nil, err
	}
	for _, root := range []string{fs.FullPath(ProjectCodeFolder), engineRoot} {
		path := filepath.Join(root, "go.mod")
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		m, err := modfile.ParseLax(path, raw, nil)
		if err != nil {
			return nil, err
		}
		if m.Go != nil && (w.Go == nil || version.Compare("go"+w.Go.Version, "go"+m.Go.Version) < 0) {
			if err := w.AddGoStmt(m.Go.Version); err != nil {
				return nil, err
			}
		}
	}
	target := filepath.ToSlash(engineRoot)
	if engineRoot == filepath.Join(base, KaijuSrcFolder) {
		target = "./kaiju"
	}
	hasGame, hasEngine := false, false
	for _, u := range w.Use {
		abs := u.Path
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(base, abs)
		}
		if abs == filepath.Join(base, ProjectCodeFolder) {
			hasGame = true
			continue
		}
		marked := false
		for _, comment := range u.Syntax.Suffix {
			if comment.Token == marker {
				marked = true
			}
		}
		if !marked && abs != filepath.Join(base, KaijuSrcFolder) && abs != engineRoot {
			// A legacy workspace may already use a local engine checkout.
			raw, err := os.ReadFile(filepath.Join(abs, "go.mod"))
			if err != nil || modfile.ModulePath(raw) != "kaijuengine.com" {
				continue
			}
		}
		if hasEngine {
			return nil, errors.New("go.work has multiple Kaiju engine modules")
		}
		hasEngine = true
		u.Syntax.Token[len(u.Syntax.Token)-1] = modfile.AutoQuote(target)
		if len(u.Syntax.Suffix) == 0 {
			u.Syntax.Suffix = []modfile.Comment{{Token: marker, Suffix: true}}
		}
	}
	if !hasGame {
		w.AddNewUse("./src", "")
	}
	if !hasEngine {
		w.AddNewUse(target, "")
		w.Use[len(w.Use)-1].Syntax.Suffix = []modfile.Comment{{Token: marker, Suffix: true}}
	}
	return modfile.Format(w.Syntax), nil
}
