/******************************************************************************/
/* editor_plugin_manager.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_plugin

import (
	"encoding/json"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/profiler/tracing"
)

const (
	pluginConfigFile     = "plugin.json"
	pluginEntryPointFile = "plugin.go"
	pluginsFolder        = "plugins"
)

// Plugin registry-key convention (consumed by the editor's startup
// validator):
//
// pluginKey MUST equal the plugin's Go module path — the string declared
// on the `module` line of the plugin's go.mod. The
// `editor.MissingCompiledPlugins` startup check pairs each enabled entry
// in plugin.json with the compiled-in `editorPluginRegistry` by module
// path. Any plugin that registers under a different key (e.g. a slug, a
// URL with no path, a display name) is invisible to the validator and
// will trigger a recompile-modal false-positive on every launch.
//
// `editor.RegisterPlugin` emits a soft `slog.Warn` when the supplied key
// does not contain a "/" — module paths almost always do — but
// registration still proceeds. The warning is advisory; it lets plugin
// authors notice and fix the convention violation without bricking the
// editor.
//
// Example call:
//
//	const pluginKey = "github.com/example/my-plugin"
//	editor.RegisterPlugin(pluginKey, &Plugin{})
//
// Where `"github.com/example/my-plugin"` exactly matches the plugin's
// go.mod module declaration. See editor.RegisterPlugin's doc for the
// reasoning and how the validator surfaces mismatches.
const editorPluginGo = `package %s

import (
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_plugin"
)

// pluginKey MUST equal the plugin's Go module path (the string on the
// "module" line of this plugin's go.mod). The editor's startup validator
// matches plugin.json entries against the compiled-in registry by module
// path; a mismatched key here will produce a false-positive modal on
// every launch. editor.RegisterPlugin emits a slog.Warn if the key does
// not look like a module path (no "/") — that warning is advisory.
const pluginKey = %q

type Plugin struct{}

func init() {
	editor.RegisterPlugin(pluginKey, &Plugin{})
	// To register a workspace tab, also call:
	//   editor_workspace_registry.Register(&MyWorkspace{})
	// where MyWorkspace implements editor_workspace.Workspace
	// (see the built-in workspaces under editor/editor_workspace/* for examples).
}

func (p *Plugin) Launch(ed editor_plugin.EditorInterface) error {
	// TODO:  Implement. The ed interface gives you access to the host,
	// project, settings, events, history, stage view, and workspace
	// registry. To switch to a different workspace use ed.SelectWorkspace(id),
	// to query another workspace use ed.Workspace(id) and type-assert to a
	// well-known interface.
	return nil
}
`

type PluginConfig struct {
	Type        string `json:"type,omitempty"`
	Name        string
	PackageName string
	Description string
	Version     float64
	Author      string
	Website     string
	Enabled     bool
	GitModule   string `json:",omitempty"`
}

type PluginInfo struct {
	Path   string
	Config PluginConfig
}

func CreatePluginProject(path string) error {
	defer tracing.NewRegion("editor_plugin.CreatePluginProject").End()
	if err := createPluginFolder(path); err != nil {
		return err
	}
	root, err := project_file_system.EditorModuleRoot()
	if err != nil {
		return fmt.Errorf("prepare plugin workspace: %w", err)
	}
	version, err := editorGoVersion(root)
	if err != nil {
		return fmt.Errorf("prepare plugin workspace: %w", err)
	}
	name := filepath.Base(filepath.Clean(path))
	pkg := strings.ToLower(strings.Join(scaffoldWords.FindAllString(name, -1), "_"))
	if !token.IsIdentifier(pkg) || pkg == "main" {
		pkg = "plugin_" + pkg
	}
	modulePath := "example.com/kaiju-" + pkg
	mod := fmt.Sprintf("module %s\n\ngo %s\n", modulePath, version)
	if err := os.WriteFile(filepath.Join(path, "go.mod"), []byte(mod), 0o644); err != nil {
		return err
	}
	// Keep the machine-specific editor path out of the published module.
	// The editor rebuild uses its own module and imports this plugin by key.
	work := fmt.Sprintf("go %s\n\nuse (\n\t.\n\t%s\n)\n", version, modfile.AutoQuote(filepath.ToSlash(root)))
	if err := os.WriteFile(filepath.Join(path, "go.work"), []byte(work), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(path, ".gitignore"), []byte("/go.work\n/go.work.sum\n"), 0o644); err != nil {
		return err
	}
	source := fmt.Sprintf(editorPluginGo, pkg, modulePath)
	if err := os.WriteFile(filepath.Join(path, pluginEntryPointFile), []byte(source), 0o644); err != nil {
		return err
	}
	// Publish the manifest last so discovery only sees complete projects.
	return createConfigFile(path, name, pkg)
}

func editorGoVersion(root string) (string, error) {
	path := filepath.Join(root, "go.mod")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	mod, err := modfile.ParseLax(path, data, nil)
	if err != nil {
		return "", err
	}
	if mod.Module == nil || mod.Module.Mod.Path != "kaijuengine.com" || mod.Go == nil {
		return "", fmt.Errorf("expected a kaijuengine.com module with a Go version in %s", path)
	}
	for _, file := range []string{"editor/editor.go", "editor/editor_plugin/editor_plugin.go"} {
		if _, err := os.Stat(filepath.Join(root, file)); err != nil {
			return "", fmt.Errorf("need full Kaiju editor sources: %w", err)
		}
	}
	return mod.Go.Version, nil
}

func IsPluginFolder(path string) bool {
	defer tracing.NewRegion("editor_plugin.IsPluginFolder").End()
	if s, err := os.Stat(path); err != nil || !s.IsDir() {
		return false
	}
	cfgFile := filepath.Join(path, pluginConfigFile)
	if s, err := os.Stat(cfgFile); err != nil || s.IsDir() {
		return false
	}
	var cfg PluginConfig
	f, err := os.Open(cfgFile)
	if err != nil {
		return false
	}
	defer f.Close()
	if err = json.NewDecoder(f).Decode(&cfg); err != nil {
		return false
	}
	return cfg.native()
}

// Older native manifests do not specify a type. Never pass script
// extensions to the native registry generator or the Go module installer.
func (cfg PluginConfig) native() bool {
	return cfg.PackageName != "" && (cfg.Type == "" || cfg.Type == "go")
}

func PluginsFolder() (string, error) {
	defer tracing.NewRegion("editor_plugin.PluginsFolder").End()
	dir, err := filesystem.GameDirectory()
	if err != nil {
		return "", err
	}
	folder := filepath.Join(dir, pluginsFolder)
	os.MkdirAll(folder, os.ModePerm)
	if s, err := os.Stat(folder); err != nil {
		return "", err
	} else if !s.IsDir() {
		return "", fmt.Errorf("path is not a folder: %s", folder)
	}
	return folder, nil
}

func AvailablePlugins() []PluginInfo {
	plugins, _ := discoverPlugins(false)
	return plugins
}

// EnabledForUpdate never treats a discovery error as an empty plugin set.
func EnabledForUpdate() ([]PluginInfo, error) { return discoverPlugins(true) }

func discoverPlugins(strict bool) ([]PluginInfo, error) {
	defer tracing.NewRegion("editor_plugin.AvailablePlugins").End()
	plugs := []PluginInfo{}

	plugFolder, err := PluginsFolder()
	if err != nil {
		return plugs, err
	}
	dir, err := os.ReadDir(plugFolder)
	if err != nil {
		return plugs, err
	}
	folders := make([]string, 0, len(dir))
	for i := range dir {
		if !dir[i].IsDir() {
			continue
		}
		folders = append(folders, filepath.Join(plugFolder, dir[i].Name()))
	}
	for i := range folders {
		cfgPath := filepath.Join(folders[i], pluginConfigFile)
		if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
			continue
		}
		f, err := os.Open(cfgPath)
		if err != nil {
			if strict {
				return nil, err
			}
			continue
		}
		var cfg PluginConfig
		err = json.NewDecoder(f).Decode(&cfg)
		f.Close()
		if strict && err != nil {
			return nil, fmt.Errorf("%s: %w", cfgPath, err)
		}
		if err == nil && cfg.native() && (!strict || cfg.Enabled) {
			path := folders[i]
			if cfg.GitModule != "" {
				path = "git://" + cfg.GitModule
			}
			plugs = append(plugs, PluginInfo{
				Path:   path,
				Config: cfg,
			})
		}
	}

	return plugs, nil
}

func UpdatePluginConfigState(info PluginInfo) error {
	// Skip Git plugins - they don't have physical config files to update
	if strings.HasPrefix(info.Path, "git://") {
		return nil
	}

	f, err := os.Create(filepath.Join(info.Path, pluginConfigFile))
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(info.Config)
}

func createPluginFolder(path string) error {
	defer tracing.NewRegion("editor_plugin.createPluginFolder").End()
	if err := os.MkdirAll(path, os.ModePerm); err != nil {
		return err
	}
	dir, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	if len(dir) > 0 {
		return fmt.Errorf("failed to create the plugin folder, '%s' is not an empty folder", path)
	}
	return nil
}

func createConfigFile(path, name, pkg string) error {
	defer tracing.NewRegion("editor_plugin.createConfigFile").End()
	cfg := PluginConfig{
		Name:        name,
		PackageName: pkg,
		Description: "My cool plugin does things",
		Version:     0.001,
		Enabled:     false,
	}
	f, err := os.Create(filepath.Join(path, pluginConfigFile))
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(cfg)
}
