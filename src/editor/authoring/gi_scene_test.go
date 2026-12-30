package authoring

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kaijuengine.com/editor/gibake"
	"kaijuengine.com/engine/stages"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestGISceneStageRoundTrip(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	d.Name = "ProbeRoom"
	call(t, d, "stage.create", args{"kind": "entity", "name": "Rig", "position": matrix.Vec3{5, 2, 3}, "rotation": matrix.Vec3{0, 90, 0}, "scale": matrix.Vec3{2, 1, 1}})
	wall := call(t, d, "stage.create", args{"kind": "cube", "name": "Wall", "parent": "Rig", "position": matrix.Vec3{2, 1, 0}}).(args)
	call(t, d, "stage.create", args{"kind": "cube", "name": "Floor"})
	call(t, d, "stage.create", args{"kind": "cube", "name": "Door", "components": args{"giContribution": args{"Mode": "dynamic"}}})
	call(t, d, "stage.create", args{"kind": "light", "name": "Fixed", "fields": args{"Type": float64(1), "BakeMode": "baked"}})
	call(t, d, "stage.create", args{"kind": "light", "name": "Spot", "fields": args{"Type": float64(2), "BakeMode": "mixed"}})
	call(t, d, "stage.create", args{"kind": "light", "name": "Live"})
	call(t, d, "stage.create", args{"kind": "giVolume", "name": "Entrance", "position": matrix.Vec3{4, 3, 2}, "fields": args{"Mode": "density", "Spacing": .25, "Size": matrix.Vec3{6, 2, 4}}})
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	read := func(d *Document) *gibake.Scene {
		s, err := d.GIScene(t.Context(), lighting.Config{}, "android", false)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Instances) != 2 || len(s.Classifications) != 3 || len(s.Volumes) != 1 || len(s.Lights) != 2 {
			t.Fatalf("instances %d classes %+v volumes %+v lights %+v", len(s.Instances), s.Classifications, s.Volumes, s.Lights)
		}
		if got := s.Instances[0].Model.ExtractPosition(); got != wall["worldPosition"] {
			t.Fatalf("bake position %v, Stage %v", got, wall["worldPosition"])
		}
		if &s.Instances[0].Vertices[0] != &s.Instances[1].Vertices[0] {
			t.Fatal("duplicated shared mesh")
		}
		if s.Instances[0].Material.Fingerprint == "" {
			t.Fatal("missing material fingerprint")
		}
		if s.Classifications[2].Mode != "dynamic" || s.Classifications[2].Reason == "" {
			t.Fatal(s.Classifications)
		}
		if v := s.Volumes[0]; v.Mode != "density" || v.Spacing != .25 || v.Min != (matrix.Vec3{1, 2, 0}) || v.Max != (matrix.Vec3{7, 4, 4}) {
			t.Fatal(v)
		}
		if s.Lights[0].Mode != "baked" || s.Lights[0].Type != "point" || s.Lights[0].Range != 50 || s.Lights[1].Mode != "mixed" || s.Lights[1].Range != 10 || s.Lights[1].Direction != matrix.Vec3Down() {
			t.Fatal(s.Lights)
		}
		return s
	}
	before := read(d)
	d = open(t, root, "ProbeRoom")
	after := read(d)
	if !reflect.DeepEqual(before.Lights, after.Lights) || !reflect.DeepEqual(before.Volumes, after.Volumes) || before.Instances[0].Material.Fingerprint != after.Instances[0].Material.Fingerprint {
		t.Fatal("bake inputs changed after save and reopen")
	}
	for _, mode := range []string{"disabled", "dynamic"} {
		call(t, d, "stage.set", args{"id": "Door", "components": args{"giContribution": args{"Mode": mode}}})
		if err := d.Save(); err != nil {
			t.Fatal(err)
		}
		d = open(t, root, "ProbeRoom")
		cs, err := d.GIClassifications(t.Context())
		if err != nil || cs[2].Mode != mode {
			t.Fatalf("classifications %+v error %v", cs, err)
		}
	}
}

func TestGIClassificationPropagation(t *testing.T) {
	var d Document
	d.Stage.Entities = []entity{
		{Id: "root", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{
			{RegistraionKey: physics.BindingKey(), Fields: args{"BodyType": physics.BodyKinematic}},
			{RegistraionKey: light.GIContributionKey(), Fields: args{"Mode": "disabled"}},
		}, Children: []entity{
			{Id: "moving", Scale: matrix.Vec3One(), Mesh: "invalid-dynamic-mesh"},
			{Id: "fixed", Scale: matrix.Vec3One(), Mesh: "fixed", DataBinding: []stages.EntityDataBinding{{RegistraionKey: light.GIContributionKey(), Fields: args{"Mode": "static"}}}},
		}},
		{Id: "timeline", Scale: matrix.Vec3One(), Mesh: "animated", DataBinding: []stages.EntityDataBinding{{RegistraionKey: tween.TimelineBindingKey()}}},
	}
	cs, err := d.GIClassifications(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 4 || cs[0].Mode != "disabled" || cs[1].Mode != "dynamic" || cs[1].Reason != "moving parent" || cs[2].Mode != "static" || cs[3].Mode != "dynamic" {
		t.Fatal(cs)
	}
	d.Stage.Entities[0].Children = d.Stage.Entities[0].Children[:1]
	s, err := d.GIScene(t.Context(), lighting.Config{}, "", false)
	if err != nil || len(s.Instances) != 0 {
		t.Fatalf("dynamic mesh was loaded: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = d.GIScene(ctx, lighting.Config{}, "", false); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation %v", err)
	}
}

func TestGIInvalidBindings(t *testing.T) {
	d := open(t, fixture(t), "")
	for _, entry := range []args{
		{"kind": "giVolume", "fields": args{"Mode": "density", "Spacing": float64(0)}},
		{"kind": "giVolume", "fields": args{"Size": matrix.Vec3{1, -1, 1}}},
		{"kind": "giContribution", "fields": args{"Mode": "unknown"}},
		{"kind": "light", "fields": args{"BakeMode": "unknown"}},
	} {
		if _, err := d.Call("stage.create", entry); err == nil {
			t.Fatalf("accepted %+v", entry)
		}
	}
}
