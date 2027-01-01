// Copyright (c) 2015-present Brent Farris. MIT License.

package data_binding_renderer

import (
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	skin "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestDiscoveredMorphWeightsDriveStagePreview(t *testing.T) {
	// Opening an existing project discovers component layouts from Go source.
	// A generated layout must work just like the native binding on a new Stage.
	catalog, err := codegen.Discover(".", []string{"kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := codegen.MarshalDiscovery(catalog)
	if err != nil {
		t.Fatal(err)
	}
	cached, err := codegen.UnmarshalDiscovery(raw)
	if err != nil {
		t.Fatal(err)
	}
	for name, entries := range map[string][]codegen.GeneratedType{"fresh": catalog, "cached": cached} {
		t.Run(name, func(t *testing.T) {
			var entry entity_data_binding.EntityDataEntry
			saved := map[string]any{"MorphWeights": []any{map[string]any{"Name": "Width", "Weight": .875}}}
			for _, g := range entries {
				if g.RegisterKey == skin.BindingKey() {
					if err := entry.LoadSaved(g, 0, saved, false); err != nil {
						t.Fatal(err)
					}
					break
				}
			}
			if entry.BoundData == nil {
				t.Fatal("no skin binding")
			}
			db := assets.NewMockDB(nil)
			host := engine.NewHost("test", nil, db)
			cache := host.MeshCache()
			*cache = rendering.NewMeshCache(nil, db)
			verts, indices := rendering.MeshQuadData()
			src := cache.CharacterMesh("test", verts, indices, nil, nil, []rendering.MorphTarget{
				{Name: "Width", DefaultWeight: .25, Positions: []matrix.Vec3{{1}, {}, {}, {}}},
			})
			target := &editor_stage_manager.StageEntity{}
			target.Entity.Init(host.WorkGroup())
			target.StageData.Mesh = cache.Instantiate(src, nil, nil, nil)
			r := SkinAnimationEntityDataRenderer{Skins: map[*editor_stage_manager.StageEntity]*skinAnimationGizmo{}}
			r.Attached(host, nil, target, &entry)
			if got := cache.MorphWeights(target.StageData.Mesh)[0]; got != .875 {
				t.Fatalf("Stage used %g, want .875 from %T", got, entry.FieldValueByName("MorphWeights"))
			}
		})
	}
}
