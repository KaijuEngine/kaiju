package settings_workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project"
)

type pluginTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	builds int
}

func (e *pluginTestEditor) Actions() *editor_action.Service { return editor_action.NewService() }

func (e *pluginTestEditor) RecompileWithPlugins(plugins []editor_plugin.PluginInfo, done func(error)) error {
	e.builds++
	if e.builds == 1 {
		return errors.New("build could not start")
	}
	return nil
}

func TestRecompilePluginWithoutToggling(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(root, "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	dir, err := editor_plugin.PluginsFolder()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "hello")
	if err := editor_plugin.CreatePluginProject(path); err != nil {
		t.Fatal(err)
	}
	plugins := editor_plugin.AvailablePlugins()
	if len(plugins) != 1 || plugins[0].Path != path {
		t.Fatalf("unexpected plugins: %+v", plugins)
	}
	plugin := plugins[0]
	plugin.Config.Enabled = true
	if err := editor_plugin.UpdatePluginConfigState(plugin); err != nil {
		t.Fatal(err)
	}
	ed := &pluginTestEditor{}
	w := SettingsWorkspace{editor: ed, editorSettings: &editor_settings.Settings{}, projectSettings: &project.Settings{}}
	w.uiData()
	if err := os.WriteFile(filepath.Join(path, "plugin.go"), []byte("package hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.recompileEditor(nil)
	if w.recompiling || ed.builds != 1 {
		t.Fatal("failed attempt should allow a retry")
	}
	w.recompileEditor(nil)
	w.recompileEditor(nil)
	if !w.recompiling || ed.builds != 2 {
		t.Fatalf("expected one retry and no overlapping builds, got %d builds", ed.builds)
	}
}
