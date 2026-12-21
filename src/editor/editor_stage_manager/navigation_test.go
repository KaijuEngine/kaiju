package editor_stage_manager

import (
	"encoding/json"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/navigation/navasset"
	data "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	"kaijuengine.com/matrix"
)

func TestNavigationInspectorCookRoundTrip(t *testing.T) {
	m, p := undiscoveredStage(t)
	p.PublishInspector(nil)
	root := p.FileSystem()
	cache := db.New()
	settings := pod.QualifiedNameForLayout(data.NavigationSettings{})
	profile := pod.QualifiedNameForLayout(data.NavigationProfile{})
	gate := pod.QualifiedNameForLayout(data.NavigationSilhouette{})
	s := stages.Stage{Entities: []stages.EntityDescription{
		{Id: "world", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{RegistraionKey: settings}, {RegistraionKey: profile}}},
		{Id: "box", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{RegistraionKey: gate, Fields: map[string]any{"Owner": "world"}}}},
	}}
	raw, err := json.Marshal(s.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	cc, err := db.SaveDocument("Navigation", "", raw, db.Stage{}, root, &cache)
	if err != nil {
		t.Fatal(err)
	}
	load := func(speed float32, open bool) {
		t.Helper()
		if err := m.LoadStage(cc.Id(), m.host, &cache, p); err != nil {
			t.Fatal(err)
		}
		var found int
		for _, e := range m.List() {
			for _, entry := range e.DataBindingsByKey(profile) {
				found++
				if v := entry.FieldValueByName("Speed"); v != speed {
					t.Fatalf("inspector speed %v want %v", v, speed)
				}
			}
			for _, entry := range e.DataBindingsByKey(gate) {
				found++
				if entry.FieldValueByName("Disabled") != open || entry.FieldString(0) != "world" {
					t.Fatal("silhouette fields lost")
				}
			}
		}
		if found != 2 {
			t.Fatal("missing navigation inspector bindings")
		}
		asset, err := navasset.Load(func(k string) ([]byte, error) { return root.ReadFile(".kaiju/" + k) }, cc.Id())
		if err != nil || asset.Mesh.Profiles[0].Speed != speed {
			t.Fatalf("runtime profile did not match inspector: %v", err)
		}
	}
	load(2, false)
	for _, speed := range []float32{4, 2} {
		for _, e := range m.List() {
			for _, b := range e.DataBindingsByKey(profile) {
				if err := b.TrySetFieldByName("Speed", speed); err != nil {
					t.Fatal(err)
				}
			}
			for _, b := range e.DataBindingsByKey(gate) {
				if err := b.TrySetFieldByName("Disabled", speed == 4); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := m.SaveStage(&cache, root); err != nil {
			t.Fatal(err)
		}
		load(speed, speed == 4)
	}
}
