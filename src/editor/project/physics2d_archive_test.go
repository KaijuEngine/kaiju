package project

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	body "kaijuengine.com/engine_entity_data/engine_entity_data_physics2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
)

func TestPhysics2DArchiveValidation(t *testing.T) {
	p := guidProject(t)
	p.ensureBuiltInEntityDataBindings()
	bindings := bindingsByID(p.entityData)
	type data = stages.EntityDataBinding
	shapeData := func(kind string, fields map[string]any) data {
		fields["Kind"] = kind
		return data{RegistraionKey: shape.BindingKey(), Fields: fields}
	}
	mover := data{RegistraionKey: body.BindingKey(), Fields: map[string]any{"Kind": "dynamic", "Velocity": matrix.Vec2{1, 2}, "Layer": 4}}
	rect := shapeData("rectangle", map[string]any{"Size": matrix.Vec2{1, 1}})
	edge := shapeData("edge", map[string]any{"Points": `[[0,0],[1,0]]`})
	circle := shapeData("circle", map[string]any{"Radius": -1})
	bad := data{RegistraionKey: body.BindingKey(), Fields: map[string]any{"Kind": "dynamic", "Mass": -1}}
	for _, tc := range []struct {
		name       string
		components []data
		want       string
	}{
		{"orphan", []data{mover}, "body2d requires shape2d"},
		{"duplicate-shape", []data{rect, mover, rect}, "multiple shapes"},
		{"duplicate-body", []data{mover, rect, mover}, "multiple bodies"},
		{"invalid-region", []data{mover, circle}, "radius"},
		{"invalid-body", []data{rect, bad}, "mass"},
		{"open-moving", []data{edge, mover}, "convex closed"},
		{"body-first", []data{mover, rect}, ""},
		{"shape-first", []data{rect, mover}, ""},
		{"query-only", []data{edge}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stage := stages.Stage{Id: "entry", Entities: []stages.EntityDescription{{Id: "test", Name: "Object", Scale: matrix.Vec3One(), DataBinding: tc.components}}}
			raw, err := json.Marshal(stage.ToMinimized())
			if err != nil {
				t.Fatal(err)
			}
			packed, err := bindings.stageArchiveSerializer(nil, raw)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("wanted %q, got %v", tc.want, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var saved stages.Stage
			if err := pod.NewDecoder(bytes.NewReader(packed)).Decode(&saved); err != nil {
				t.Fatal(err)
			}
			if len(saved.Entities) != 1 || len(saved.Entities[0].RawDataBinding) != len(tc.components) {
				t.Fatal("lost binding")
			}
			for _, component := range saved.Entities[0].RawDataBinding {
				if d, ok := component.(body.BodyEntityData); ok && (d.Mask != ^uint32(0) || d.Layer != 4 || d.Velocity != (matrix.Vec2{1, 2}) || d.Mass != 1) {
					t.Fatal("invalid defaults or field values", d)
				}
			}
		})
	}
}
