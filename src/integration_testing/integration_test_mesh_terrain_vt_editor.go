//go:build debug && editor

package integration_testing

import (
	"weak"

	stage "kaijuengine.com/editor/editor_stage_manager"
	preview "kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Use Stage's ordinary import, component renderers and inspector field edits
// with the same geometry, material, camera and pixel checks as Play.
func previewTerrainVolume(h *engine.Host, s stages.Stage) []terrainVolumeStep {
	var manager stage.StageManager
	var history memento.History
	var p project.Project
	p.LoadBuiltInBindings()
	history.Initialize(32)
	manager.Initialize(h, &history, nil)
	wh := weak.Make(h)
	manager.OnBindingsReplaced.Add(func(change stage.BindingReplacement) {
		for _, old := range change.Previous {
			preview.Detatched(old, wh, &manager, change.Entity)
		}
		for _, entry := range change.Entity.DataBindings() {
			preview.Attached(entry, wh, &manager, change.Entity)
		}
	})
	if err := manager.ApplyStage(&p, s); err != nil {
		panic(err)
	}
	entities := manager.List()
	writer, rock := entities[0], entities[2]
	enable := func(e *stage.StageEntity, value bool) func() {
		return func() {
			entry := e.DataBindings()[0]
			if err := entry.TrySetFieldByName("Enabled", value); err != nil {
				panic(err)
			}
			preview.Updated(entry, wh, e)
		}
	}
	return []terrainVolumeStep{
		{"on", nil},
		{"moved", func() {
			draw := rock.StageData.ShaderData.(*rendering.PropertyDrawInstance)
			mat := rock.TerrainReceiver()
			if mat == nil || draw.BoundMaterial() != mat || mat.Textures[0] == mat.SelectRoot().Textures[0] {
				panic("receiver missing a private Stage drawing")
			}
			manager.SyncMaterialBindings(rock.StageData.Description.Material)
			if len(manager.Snapshot().Entities[2].Textures) != 0 {
				panic("transient page table leaked into Stage overrides")
			}
			writer.Transform.SetPosition(matrix.Vec3{0, -3, 0})
		}},
		{"returned", func() { writer.Transform.SetPosition(matrix.Vec3Zero()) }},
		{"writer-off", enable(writer, false)},
		{"writer-on", enable(writer, true)},
		{"receiver-off", enable(rock, false)},
		{"receiver-on", enable(rock, true)},
	}
}
