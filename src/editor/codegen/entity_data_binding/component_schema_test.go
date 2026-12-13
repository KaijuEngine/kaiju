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
