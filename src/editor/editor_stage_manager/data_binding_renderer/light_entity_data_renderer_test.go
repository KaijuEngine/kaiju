/******************************************************************************/
/* light_entity_data_renderer_test.go                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package data_binding_renderer

import (
	"testing"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestLightBindingReplacementThenStageDelete(t *testing.T) {
	host := engine.NewHost("light-renderer-test", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{GpuInstance: &rendering.GPUApplicationInstance{Devices: make([]rendering.GPUDevice, 1)}}
	setHostField(host, "materialCache", rendering.NewMaterialCache(nil, host.AssetDatabase()))
	setHostField(host, "meshCache", rendering.NewMeshCache(nil, host.AssetDatabase()))
	host.MaterialCache().AddMaterial(&rendering.Material{
		Id:     assets.MaterialDefinitionEdTransformWire,
		Shader: rendering.NewShader(rendering.ShaderDataCompiled{Name: "ed_transform_wire"}),
	})
	var history memento.History
	history.Initialize(16)
	var manager editor_stage_manager.StageManager
	manager.Initialize(host, &history, nil)
	target := manager.AddEntityWithId("light", "Light", matrix.Vec3Zero())
	r := LightEntityDataRenderer{Lights: make(map[*editor_stage_manager.StageEntity]*lightEntityDataDrawing)}

	// StageView detaches the previous bindings and reattaches on the same entity.
	old := entity_data_binding.ToDataBinding("Light", &engine_entity_data_light.LightEntityData{})
	r.Attached(host, &manager, target, &old)
	r.Detatched(host, &manager, target, &old)
	current := entity_data_binding.ToDataBinding("Light", &engine_entity_data_light.LightEntityData{
		Type: engine_entity_data_light.LightTypePoint,
	})
	r.Attached(host, &manager, target, &current)

	current.SetFieldByName("Range", float32(7))
	current.SetFieldByName("ShadowPriority", float32(2))
	r.Update(host, target, &current)
	preview := r.Lights[target].light
	if preview.EffectiveRange() != 7 || preview.ShadowPriority() != 2 {
		t.Fatal("Stage preview did not apply light overrides")
	}
	current.SetFieldByName("Range", float32(0))
	current.SetFieldByName("ShadowPriority", float32(0))
	r.Update(host, target, &current)
	if preview.Range() != 0 || preview.EffectiveRange() <= 0 || preview.ShadowPriority() != 0 {
		t.Fatal("Stage preview did not restore automatic lighting")
	}

	checkLights := func(want int) {
		t.Helper()
		count := 0
		for _, light := range host.Lighting().Lights.UpdateCache(matrix.Vec3Zero()) {
			if light.IsValid() {
				count++
				if light.Type() != rendering.LightTypePoint {
					t.Fatal("stale light from previous binding")
				}
			}
		}
		if count != want {
			t.Fatalf("got %d active lights, want %d", count, want)
		}
	}
	checkLights(1)
	if err := manager.ApplyStage(nil, stages.Stage{}); err != nil {
		t.Fatal(err)
	}
	checkLights(0)
	history.Undo()
	checkLights(1)
	history.Redo()
	checkLights(0)

	// Rebinding while inactive must wait for undo before adding the light.
	r.Detatched(host, &manager, target, &current)
	r.Attached(host, &manager, target, &current)
	checkLights(0)
	history.Undo()
	checkLights(1)
	destroyed := false
	target.OnDestroy.Add(func() { destroyed = true })
	target.ForceCleanup()
	checkLights(0)
	if !destroyed || len(r.Lights) != 0 {
		t.Fatal("destruction must release the light and run later listeners")
	}
}

func TestNormalizeLegacyLightColorsUpdatesSavedBinding(t *testing.T) {
	bound := &engine_entity_data_light.LightEntityData{}
	entry := entity_data_binding.ToDataBinding("Light", bound)

	normalizeLegacyLightColors(&entry)

	if want := matrix.NewVec3(0.1, 0.1, 0.1); bound.Ambient != want {
		t.Fatalf("bound ambient = %v, want %v", bound.Ambient, want)
	}
	if bound.Diffuse != matrix.Vec3One() || bound.Specular != matrix.Vec3One() {
		t.Fatalf("bound direct colors = %v, %v; want white", bound.Diffuse, bound.Specular)
	}
}
