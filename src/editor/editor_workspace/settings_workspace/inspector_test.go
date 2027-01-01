package settings_workspace

import (
	"bytes"
	"html/template"
	"path"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/localization"
)

func TestSettingsRowTooltips(t *testing.T) {
	const secret = "private-test-value"
	data := settingsWorkspaceData{
		Project:    inspectorPage{"project", projectGroups(&project.Settings{ArchiveEncryptionKey: secret})},
		Editor:     inspectorPage{"editor", editorGroups(&editor_settings.Settings{MCP: editor_settings.MCPSettings{APIKey: secret}})},
		Workspaces: []workspaceRowData{{DisplayName: "Stage"}, {DisplayName: "Settings", IsRequired: true}},
		Shortcuts: []shortcutSectionData{{Rows: []shortcutRowData{
			{Label: "Save", Description: "Saves the current stage."}, {Label: "Custom action"},
		}}},
		Extensions: []editor_plugin.LuaExtension{{Name: "Global"}, {Name: "Local", Project: "test"}},
		Plugins: []editor_plugin.PluginInfo{
			{Config: editor_plugin.PluginConfig{Name: "Local"}},
			{Config: editor_plugin.PluginConfig{Name: "Git", GitModule: "example.com/plugin"}},
		},
	}
	page, err := template.New(path.Base(uiFile)).Funcs((*localization.Messages)(nil).TemplateFuncs()).ParseFiles("../../editor_embedded_content/editor_content/" + uiFile)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := page.Execute(&buf, data); err != nil {
		t.Fatal(err)
	}
	tree, err := html.Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for n := range tree.Descendants() {
		if n.Data != "div" {
			continue
		}
		var title, class string
		for _, a := range n.Attr {
			switch a.Key {
			case "title":
				title = a.Val
			case "class":
				class = a.Val
			}
		}
		for _, c := range strings.Fields(class) {
			switch c {
			case "propertyRow", "listRow", "shortcutRow", "actionRow":
				if strings.TrimSpace(title) == "" || strings.Contains(title, secret) {
					t.Errorf("missing tooltip or exposed secret on %s", class)
				}
			}
		}
	}
}

// The same path drives display, search and writeback. Check that every
// editable field is represented exactly once and still has its original type.
func TestInspectorBindings(t *testing.T) {
	p := project.Settings{Name: "Test", WebChunkSizeMB: 16}
	e := editor_settings.Settings{ShowGrid: false, RefreshRate: 0, MCP: editor_settings.MCPSettings{Port: editor_settings.DefaultMCPPort}}
	for _, page := range []struct {
		source any
		groups []inspectorGroup
	}{
		{p, projectGroups(&p)}, {e, editorGroups(&e)},
	} {
		expected := map[string]any{}
		var collect func(reflect.Value, string)
		collect = func(v reflect.Value, prefix string) {
			for i := range v.NumField() {
				field := v.Type().Field(i)
				if field.Tag.Get("visible") == "false" && field.Name != "MCP" {
					continue
				}
				path := prefix + field.Name
				if path == "EditorRenderer" && !editor_settings.SupportsD3D12 {
					continue
				}
				if v.Field(i).Kind() == reflect.Struct {
					collect(v.Field(i), path+".")
					continue
				}
				expected[path] = v.Field(i).Interface()
			}
		}
		collect(reflect.ValueOf(page.source), "")
		for _, group := range page.groups {
			for _, field := range group.Fields {
				if want, ok := expected[field.Path]; !ok || want != field.Value {
					t.Errorf("invalid or duplicate binding %s: got %v, want %v", field.Path, field.Value, want)
				}
				delete(expected, field.Path)
				if field.Label == "" || field.Help == "" {
					t.Errorf("missing inspector text for %s", field.Path)
				}
			}
		}
		for path := range expected {
			t.Errorf("missing inspector binding for %s", path)
		}
	}
}
