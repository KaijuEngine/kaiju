package stage_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine/encoding/pod"
)

func TestRestoreComponentValueAfterSchemaRefresh(t *testing.T) {
	type OldLayout struct{ Speed int }
	type NewLayout struct {
		Extra int `default:"23"`
		Rate  int `field:"rate" formerly:"Speed"`
	}
	old := codegen.GeneratedTypeFromValue("movement", OldLayout{})
	next := codegen.GeneratedTypeFromValue("movement", NewLayout{})
	defer pod.UnregisterGenerated(old.Pkg, old.Name)
	defer pod.UnregisterGenerated(next.Pkg, next.Name)
	entry := new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(old)
	entry.SetFieldByName("Speed", 19)
	h := detailsDataChangeHistory{From: 3, To: 19, ValueChangeProcedure: func(value reflect.Value) {
		v, err := restoreComponentValue(entry, 0, "Speed", value.Interface())
		if err != nil || v.Interface() != value.Interface() {
			t.Fatalf("could not restore field: %v", err)
		}
	}}
	entry.Refresh(func(string) (codegen.GeneratedType, bool) { return next, true })
	h.Undo()
	if entry.FieldValueByName("rate") != 3 || entry.FieldValueByName("Extra") != 23 {
		t.Fatal("undo edited the wrong field")
	}
	h.Redo()
	if entry.FieldValueByName("rate") != 19 || entry.FieldValueByName("Extra") != 23 {
		t.Fatal("redo edited the wrong field")
	}
}
