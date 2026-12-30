package entity_data_binding

import (
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
)

func TestComponentInspectorDefaultsAndSavedOverrides(t *testing.T) {
	type Mode int8
	type Movement struct {
		private int
		Mode    Mode         `default:"2" clamp:"1,0,3"`
		Mask    uint64       `default:"18446744073709551615"`
		Axis    matrix.Vec3  `default:"0,1,0" visible:"false"`
		Tint    matrix.Color `default:"1,0,0,1"`
		Count   int          `default:"bad"`
	}
	g := codegen.GeneratedTypeFromValue("entity_data_binding.Movement", Movement{})
	defer pod.UnregisterGenerated(g.Pkg, g.Name)
	g.FieldGens[1].EnumValues = map[string]any{"Running": 2}
	entry := new(EntityDataEntry).ReadEntityDataBindingType(g)
	if len(entry.Fields) != 5 || entry.Fields[0].Idx != 1 {
		t.Fatalf("incorrect inspector field slots: %+v", entry.Fields)
	}
	mode := entry.Fields[0]
	if mode.Min != Mode(0) || mode.Max != Mode(3) || string(mode.Schema.Enum["Running"]) != "2" ||
		entry.FieldInteger(0) != 2 || entry.FieldNumberAsString(0) != "2" {
		t.Fatalf("incorrect enum metadata or default: %+v", mode)
	}
	if entry.FieldUnsignedInteger(1) != ^uint64(0) {
		t.Fatal("lost precision applying uint64 default")
	}
	axis := entry.Fields[2].Schema
	if !axis.Hidden || axis.Kind != component_schema.Vec3 || entry.FieldValueByName("Axis") != matrix.Vec3Up() {
		t.Fatal("hidden vector metadata or default missing")
	}
	if !entry.Fields[3].IsColor() || entry.FieldValueByName("Tint") != matrix.ColorRed() {
		t.Fatal("missing color default")
	}
	if err := entry.TrySetFieldByName("Mode", float64(0)); err != nil || entry.FieldValueByName("Mode") != Mode(0) {
		t.Fatalf("explicit zero should override default: %v", err)
	}
	if err := entry.TrySetFieldByName("Count", 5); err != nil || entry.FieldValueByName("Count") != 5 {
		t.Fatalf("bad tag should not prevent loading saved field: %v", err)
	}
}

func TestStableFieldKeySurvivesGoRename(t *testing.T) {
	type Renamed struct {
		MovementSpeed matrix.Float `field:"speed" default:"5"`
	}
	g := codegen.GeneratedTypeFromValue("controller", Renamed{})
	defer pod.UnregisterGenerated(g.Pkg, g.Name)
	entry := new(EntityDataEntry).ReadEntityDataBindingType(g)
	if entry.Fields[0].Name != "speed" || entry.FieldValueByName("speed") != matrix.Float(5) {
		t.Fatal("editor did not resolve the authored key or its default")
	}
	if err := entry.TrySetFieldByName("speed", 10); err != nil || entry.BoundData.(*Renamed).MovementSpeed != 10 {
		t.Fatalf("unable to restore authored field: %v", err)
	}
}

func TestReflectedInspectorLeavesExistingValuesIntact(t *testing.T) {
	data := struct {
		UV   matrix.Vec4  `default:"0,0,1,1"`
		Gain matrix.Float `default:"1"`
	}{Gain: 5}
	binding := ToDataBinding("Shader", &data)
	if data.UV != (matrix.Vec4{}) || !binding.RunTagParserOnField(0) {
		t.Fatal("shader defaults should be applied on demand")
	}
	binding.SetField(0, binding.Fields[0].Value)
	if data.UV != (matrix.Vec4{0, 0, 1, 1}) || binding.RunTagParserOnField(1) || data.Gain != 5 {
		t.Fatalf("unexpected shader initialization: %+v", data)
	}
}

func TestNestedFieldKeysAndAtomicLoad(t *testing.T) {
	type Point struct {
		Count   uint64 `field:"count" formerly:"quantity" json:"n" default:"10"`
		Enabled bool   `default:"true"`
		private int
	}
	type Route struct {
		Lines   [2][]Point
		Default []int `default:"[2,4]"`
	}
	g := codegen.GeneratedTypeFromValue("route", Route{})
	defer pod.UnregisterGenerated(g.Pkg, g.Name)
	var entry EntityDataEntry
	saved := map[string]any{"Lines": []any{[]any{map[string]any{"quantity": uint64(1) << 63, "Enabled": false}, map[string]any{"n": 0}}, []any{map[string]any{}}}}
	if err := entry.LoadSaved(g, 1, saved, true); err != nil {
		t.Fatal(err)
	}
	got := entry.BoundData.(*Route)
	if got.Lines[0][0].Count != uint64(1)<<63 || got.Lines[0][0].Enabled || got.Lines[0][1].Count != 0 || got.Lines[1][0].Count != 10 || !got.Lines[1][0].Enabled || got.Default[1] != 4 {
		t.Fatal(got)
	}
	snapshot := entry.SavedFields()
	got.Lines[0][0].Count = 1
	row := snapshot["Lines"].([]any)[0].([]any)[0].(map[string]any)
	if len(row) != 2 || row["count"] != uint64(1)<<63 {
		t.Fatal(row)
	}
	for _, bad := range []any{
		[]any{[]any{}},
		[]any{[]any{}, []any{map[string]any{"count": -1}}},
		[]any{[]any{}, []any{map[string]any{"count": 2, "quantity": 3}}},
		[]any{[]any{}, []any{map[string]any{"removed": 2}}},
	} {
		if err := entry.LoadSaved(g, 1, map[string]any{"Lines": bad}, true); err == nil || entry.BoundData != got || got.Lines[0][0].Count != 1 {
			t.Fatal("changed on failed load", bad)
		}
	}
}

func TestNestedTagErrorPreservesLayout(t *testing.T) {
	type invalid struct {
		Rows []struct {
			Bad int `default:"invalid"`
			OK  int `default:"6"`
		}
	}
	g := codegen.GeneratedTypeFromValue("invalid", invalid{})
	defer pod.UnregisterGenerated(g.Pkg, g.Name)
	if _, err := g.ComponentSchema(); err == nil {
		t.Fatal("expected bad default diagnostic")
	}
	e := new(EntityDataEntry).ReadEntityDataBindingType(g)
	if err := e.TrySetFieldByName("Rows", []any{map[string]any{"Bad": 5}}); err != nil {
		t.Fatal(err)
	}
	row := e.BoundData.(*invalid).Rows[0]
	if row.Bad != 5 || row.OK != 6 {
		t.Fatal(row)
	}
}
