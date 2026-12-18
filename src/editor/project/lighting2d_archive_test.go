package project

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
)

func TestLighting2DArchive(t *testing.T) {
	p := guidProject(t)
	p.ensureBuiltInEntityDataBindings()
	bindings := bindingsByID(p.entityData)
	type component = stages.EntityDataBinding
	region := component{RegistraionKey: shape.BindingKey(), Fields: map[string]any{"Kind": "polygon", "Points": "[[0,0],[1,0],[0,1]]"}}
	lamp := component{RegistraionKey: light.BindingKey(), Fields: map[string]any{"Kind": "polygon", "Shadows": true, "Softness": .5, "Layers": "-1,7"}}
	caster := component{RegistraionKey: light.OccluderBindingKey(), Fields: map[string]any{}}
	for _, tc := range []struct {
		name string
		data []component
		want string
	}{
		{"missing-polygon", []component{lamp}, "requires shape2d"},
		{"missing-occluder-shape", []component{caster}, "requires shape2d"},
		{"bad-layer", []component{{RegistraionKey: light.BindingKey(), Fields: map[string]any{"Layers": "x"}}}, "sorting layer"},
		{"duplicate", []component{region, lamp, lamp}, "multiple 2D lights"},
		{"light", []component{lamp, region}, ""},
		{"caster", []component{region, caster}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stage := stages.Stage{Id: "room", Entities: []stages.EntityDescription{{Id: "e", Name: "Entity", Scale: matrix.Vec3One(), DataBinding: tc.data}}}
			raw, err := json.Marshal(stage.ToMinimized())
			if err != nil {
				t.Fatal(err)
			}
			packed, err := bindings.stageArchiveSerializer(nil, raw)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("expected %q, got %v", tc.want, err)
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
			b := saved.Entities[0].RawDataBinding
			if tc.name == "light" {
				l := b[0].(light.Light2DEntityData)
				if l.Kind != "polygon" || !l.Shadows || l.Softness != .5 || l.Color != matrix.ColorWhite() || l.Height != 2 || l.Layers != "-1,7" {
					t.Fatal(l)
				}
			} else if b[1].(light.Occluder2DEntityData).Opacity != 1 {
				t.Fatal(b)
			}
		})
	}
}
