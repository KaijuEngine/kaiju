package settings_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/project"
)

// The same path drives display, search and writeback. Check that every
// editable field is represented exactly once and still has its original type.
func TestInspectorBindings(t *testing.T) {
	p := project.Settings{Name: "Test"}
	e := editor_settings.Settings{ShowGrid: false, RefreshRate: 0, WebAPI: editor_settings.WebAPISettings{Port: 1337}}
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
				if field.Tag.Get("visible") == "false" && field.Name != "WebAPI" {
					continue
				}
				path := prefix + field.Name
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
