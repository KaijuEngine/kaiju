// Copyright (c) 2015-present Brent Farris. MIT License.

package data_binding_renderer

import (
	"testing"
	"weak"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	stage "kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	material "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func terrainWriter(t *testing.T, h *engine.Host) (*stage.StageEntity, *entity_data_binding.EntityDataEntry, *terrainRenderer) {
	t.Helper()
	e := &stage.StageEntity{}
	e.Init(h.WorkGroup())
	e.StageData.Description.Mesh = "plane"
	e.StageData.Mesh = &rendering.Mesh{}
	key := material.TerrainVTKey()
	g := codegen.GeneratedTypeFromValue(key, material.TerrainVT{})
	d := &entity_data_binding.EntityDataEntry{}
	if err := d.LoadSaved(g, 1, map[string]any{"Writer": true, "Receiver": false}, true); err != nil {
		t.Fatal(err)
	}
	e.AddDataBinding(d)
	Attached(d, weak.Make(h), nil, e)
	r := renderers[key].(*terrainRenderer)
	t.Cleanup(func() {
		if r.previews[d] != nil {
			Detatched(d, weak.Make(h), nil, e)
		}
	})
	cfg := material.DefaultTerrainVT()
	cfg.Writer, cfg.Receiver = true, false
	if p := r.previews[d]; p == nil || p.config != cfg || p.detach == nil {
		t.Fatalf("saved writer preview: %+v", p)
	}
	return e, d, r
}

func TestTerrainVTPreviewLifecycle(t *testing.T) {
	h := engine.NewHost("terrain preview", nil, nil)
	e, d, r := terrainWriter(t, h)
	preview := r.previews[d]
	wh := weak.Make(h)
	Attached(d, wh, nil, e)
	if r.previews[d] != preview || len(e.NamedData(engine.TextureWriterMeshKey)) != 0 {
		t.Fatal("duplicate preview or leaked mesh record")
	}
	e.Transform.SetPosition(matrix.Vec3{2, 1, 4})
	Updated(d, wh, e)
	Hide(wh, e)
	h.OnFrameEnd.Execute()
	if preview.detach == nil {
		t.Fatal("moving or deselecting a mesh removed the writer")
	}
	e.Deactivate()
	if preview.detach != nil {
		t.Fatal("undoable deletion retained the volume")
	}
	e.Activate()
	if preview.detach == nil {
		t.Fatal("undo did not restore the writer")
	}
	for _, enabled := range []bool{false, true} {
		if err := d.TrySetFieldByName("Enabled", enabled); err != nil {
			t.Fatal(err)
		}
		Updated(d, wh, e)
		if (preview.detach != nil) != enabled {
			t.Fatal("inspector enable", enabled)
		}
	}
	e.StageData.Mesh = nil
	e.StageMaterial(nil)
	if preview.detach != nil {
		t.Fatal("mesh removal retained writer")
	}
	e.StageData.Mesh = &rendering.Mesh{}
	e.StageData.Description.Mesh = "cube"
	ordinary := &rendering.Material{}
	if e.StageMaterial(ordinary) != ordinary || e.TerrainReceiver() != nil || preview.detach == nil {
		t.Fatal("writer failed to use replacement mesh or allocated a receiver")
	}
	Detatched(d, wh, nil, e)
	if r.previews[d] != nil || preview.detach != nil || !e.OnSurfaceChanged.IsEmpty() || !e.OnDestroy.IsEmpty() {
		t.Fatal("component removal retained preview callbacks")
	}
	Attached(d, wh, nil, e)
	e.ForceCleanup()
	if r.previews[d] != nil || !e.OnSurfaceChanged.IsEmpty() {
		t.Fatal("destroy retained preview")
	}
}

func TestTerrainVTPreviewVolumeResize(t *testing.T) {
	h := engine.NewHost("terrain preview", nil, nil)
	a, first, r := terrainWriter(t, h)
	b, second, _ := terrainWriter(t, h)
	for i, d := range []*entity_data_binding.EntityDataEntry{first, second} {
		if err := d.TrySetFieldByName("Maximum", matrix.Vec3{64, 16, 32}); err != nil {
			t.Fatal(err)
		}
		Updated(d, weak.Make(h), []*stage.StageEntity{a, b}[i])
		if i == 0 && !r.waiting[r.previews[first]] {
			t.Fatal("mismatched bounds should suspend preview")
		}
	}
	if r.previews[first].detach == nil || r.previews[second].detach == nil || r.waiting[r.previews[first]] {
		t.Fatal("matching volume bounds did not restore both writers")
	}
}
