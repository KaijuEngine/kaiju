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

func TestCopiedAndDeletedSilhouetteOwner(t *testing.T) {
	for _, mode := range []string{"duplicate", "drag", "clipboard"} {
		t.Run(mode, func(t *testing.T) {
			m, p := newClipboardTestManager(t)
			p.PublishInspector(nil)
			key := pod.QualifiedNameForLayout(data.NavigationSilhouette{})
			door := m.AddEntityWithId("door", "Door", matrix.Vec3Zero())
			gate := m.AddEntityWithId("gate", "Gate", matrix.Vec3Zero())
			gate.loadDataBindings(p, []stages.EntityDataBinding{{
				RegistraionKey: key, Fields: map[string]any{"Owner": "door"},
			}})
			check := func(e *StageEntity, want string) {
				t.Helper()
				entries := e.DataBindingsByKey(key)
				if len(entries) != 1 || entries[0].FieldString(0) != want {
					t.Fatalf("gate %s should follow %q, got %v", e.StageData.Description.Id, want, m.entityToDescription(e).DataBinding)
				}
			}
			// Copy the reference before its target, across separate hierarchies.
			m.SelectEntity(gate)
			m.SelectEntity(door)
			var copies []*StageEntity
			switch mode {
			case "duplicate":
				m.DuplicateSelected(p)
				copies = m.Selection()
			case "drag":
				copies = m.DuplicateSelectionInPlace(p)
			case "clipboard":
				text, err := m.SerializeSelection()
				if err != nil {
					t.Fatal(err)
				}
				copies, err = m.PasteFromClipboardText(text, p)
				if err != nil {
					t.Fatal(err)
				}
			}
			if len(copies) != 2 {
				t.Fatalf("copied %d roots", len(copies))
			}
			newGate, newDoor := copies[0], copies[1]
			id := newDoor.StageData.Description.Id
			check(newGate, id)
			check(gate, "door")
			m.ClearSelection()
			m.SelectEntity(newDoor)
			newGate.Lock()
			if err := m.DestroySelected(); err == nil || newDoor.IsDeleted() || !m.IsSelected(newDoor) {
				t.Fatal("deleting an owner should respect a locked silhouette")
			}
			check(newGate, id)
			newGate.Unlock()
			if err := m.DestroySelected(); err != nil {
				t.Fatal(err)
			}
			check(newGate, "")
			check(gate, "door")
			m.history.Undo()
			check(newGate, id)
			m.history.Redo()
			check(newGate, "")
			check(gate, "door")
		})
	}
}

func TestRefreshTemplateSilhouettesRemainIndependent(t *testing.T) {
	m, p := undiscoveredStage(t)
	p.PublishInspector(nil)
	*p.CacheDatabase() = db.New()
	key := pod.QualifiedNameForLayout(data.NavigationSilhouette{})
	raw, err := json.Marshal(stages.EntityDescription{
		Id: "door", Name: "Door", Scale: matrix.Vec3One(),
		Children: []stages.EntityDescription{{
			Id: "gate", Name: "Gate", Scale: matrix.Vec3One(),
			DataBinding: []stages.EntityDataBinding{{RegistraionKey: key, Fields: map[string]any{"Owner": "door"}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cc, err := db.SaveDocument("Door", "", raw, db.Template{}, p.FileSystem(), p.CacheDatabase())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"east", "west"} {
		door := m.AddEntityWithId(id, "Door", matrix.Vec3Zero())
		door.StageData.Description.TemplateId = cc.Id()
	}
	if err := m.updateExistingTemplateInstances(nil, m.host, p, cc.Id(), nil); err != nil {
		t.Fatal(err)
	}
	var count int
	for _, door := range m.List() {
		if door.StageData.Description.TemplateId != cc.Id() {
			continue
		}
		if id := door.StageData.Description.Id; door.IsDestroyed() || id != "east" && id != "west" {
			t.Fatalf("lost external reference to %s", id)
		}
		count++
		child := EntityToStageEntity(door.Children[0])
		if owner := child.DataBindingsByKey(key)[0].FieldString(0); owner != door.StageData.Description.Id {
			t.Fatalf("gate follows %q instead of its instance %q", owner, door.StageData.Description.Id)
		}
	}
	if count != 2 {
		t.Fatalf("found %d door instances", count)
	}
}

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
