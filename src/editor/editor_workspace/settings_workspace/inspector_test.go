package settings_workspace

import (
	"bytes"
	"html/template"
	"os"
	"path"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
)

func TestLocalizedSettingsPreserveBindings(t *testing.T) {
	const root = "../../editor_embedded_content/editor_content/editor/"
	m, err := localization.Load(os.DirFS(root+"locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = m.SetLocale("fr-CA"); err != nil {
		t.Fatal(err)
	}
	p := project.Settings{Name: "Forest"}
	e := editor_settings.Settings{Language: "fr-CA", ShowGrid: true}
	before := append(projectGroups(&p), editorGroups(&e)...)
	after := append(localizedProjectGroups(&p, m), localizedEditorGroups(&e, m)...)
	if before[0].Title == after[0].Title || before[0].Fields[0].Help == after[0].Fields[0].Help {
		t.Fatal("expected translated group and field help")
	}
	for i, group := range after {
		if group.ID != before[i].ID {
			t.Fatalf("group ID changed to %q", group.ID)
		}
		for j, field := range group.Fields {
			orig := before[i].Fields[j]
			if field.Path != orig.Path || field.Kind() != orig.Kind() || field.Value != orig.Value {
				t.Fatalf("localization changed the binding for %s", orig.Path)
			}
		}
	}
	tmpl, err := template.New("always_package.go.html").Funcs(m.TemplateFuncs()).ParseFiles(root + "ui/overlay/always_package.go.html")
	if err != nil {
		t.Fatal(err)
	}
	var page strings.Builder
	if err := tmpl.Execute(&page, map[string]any{"Rows": nil, "Warnings": nil}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), `<option value="Folder">`+m.Text("editor.settings.folder")+`</option>`) {
		t.Error("translated package source label must preserve the filter value")
	}
	const warning = `always package "Content/é: {pattern}/*.wav" matches no content or stock assets`
	warnings := []string{warning, "I/O"}
	got := localizedPackageWarnings(m, warnings)
	if got[0] == warning || warnings[0] != warning || !strings.Contains(got[0], "Content/é: {pattern}/*.wav") || got[1] != "I/O" {
		t.Fatalf("package warning translation damaged data: %v", got)
	}
	p.PreviewPresets = "Portrait=9:16,Portrait=4:3"
	if err := p.ValidateDisplay(); err == nil || displayDiagnostic(m, err.Error()) == err.Error() || !strings.Contains(displayDiagnostic(m, err.Error()), "Portrait") {
		t.Errorf("duplicate preset diagnostic should preserve user name: %v", err)
	}

	const actionName = "Move {name} / 50%"
	draft := inputFields(hid.ActionConfig{{Name: actionName, Bindings: []hid.Binding{{Axis: "left_x", Deadzone: 1}}}}, "revision")
	if _, err := draft.localizedConfig(m); err == nil || !strings.Contains(err.Error(), actionName) || !strings.Contains(err.Error(), m.Text("editor.settings.input.deadzone")) {
		t.Errorf("expected a translated binding error preserving the authored action name: %v", err)
	}

	service := editor_action.NewService()
	def := editor_action.Definition{ID: "test.save", Label: "Save", RequiredWorkspace: "settings", Visible: true}
	if err := service.Register(def, func(editor_action.Context, editor_action.Request) editor_action.Result {
		return editor_action.Success("")
	}, nil); err != nil {
		t.Fatal(err)
	}
	service.Registry().SetPresentation(def.ID, "Enregistrer", "Enregistre les modifications.")
	w := SettingsWorkspace{editor: &shortcutTestEditor{service: service}, editorSettings: &e}
	w.Host = &engine.Host{Messages: m}
	sections := w.buildShortcutSections()
	if len(sections) != 2 || sections[1].Name != m.Text("editor.settings") || len(sections[1].Rows) != 1 {
		t.Fatal(sections)
	}
	row := sections[1].Rows[0]
	if row.Action != string(def.ID) || row.Workspace != def.RequiredWorkspace || row.Label != "Enregistrer" || row.Description != "Enregistre les modifications." {
		t.Fatal(row)
	}
}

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
