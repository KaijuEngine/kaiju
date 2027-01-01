package stage_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/engine/navdebug"
)

func TestNavigationPanelOptions(t *testing.T) {
	var options navdebug.Options
	fields := reflect.ValueOf(&options).Elem()
	for _, page := range navigationPages(&options, nil) {
		for _, row := range page.Rows {
			for _, opt := range row {
				if opt.Name == "" || opt.Help == "" || *opt.value {
					t.Fatalf("undocumented or duplicate control %q", opt.Key)
				}
				*opt.value = true
				if !fields.FieldByName(opt.Key).Bool() {
					t.Errorf("%s updates wrong option", opt.Key)
				}
			}
		}
	}
	for i := 0; i < fields.NumField(); i++ {
		name := fields.Type().Field(i).Name
		if name != "Visible" && name != "XRay" && fields.Field(i).Kind() == reflect.Bool && !fields.Field(i).Bool() {
			t.Errorf("missing navigation display control for %s", name)
		}
	}
}
