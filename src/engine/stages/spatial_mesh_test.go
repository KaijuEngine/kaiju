package stages_test

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestTerrainSpatialDeferredLoad(t *testing.T) {
	mesh := kaiju_mesh.KaijuMesh{Name: "distant", Verts: []rendering.Vertex{{Position: matrix.Vec3Zero()}, {Position: matrix.Vec3{1, 0, 0}}, {Position: matrix.Vec3Up()}}, Indexes: []uint32{0, 1, 2}}
	raw, err := mesh.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{"distant": raw})
	host := engine.NewHost("spatial", nil, db)
	*host.MeshCache() = rendering.NewMeshCache(nil, db)
	*host.MaterialCache() = rendering.NewMaterialCache(nil, db)
	host.MaterialCache().AddMaterial(&rendering.Material{Id: "rock", Shader: rendering.NewShader(rendering.ShaderDataCompiled{Name: "basic"}), Textures: []*rendering.Texture{{Key: "solid"}}})
	host.PrimaryCamera().SetPosition(matrix.Vec3{121, 0, 0})
	bounds := response.SpatialMesh{Center: matrix.Vec3{4, 0, 0}, Radius: 1, Distance: 10}
	section := stages.EntityDescription{
		Id: "section", Mesh: "distant", Material: "rock", Scale: matrix.Vec3{2, 1, 1},
		DataBinding:    []stages.EntityDataBinding{{RegistraionKey: response.SpatialMeshKey(), Fields: map[string]any{"Distance": bounds.Distance, "Radius": bounds.Radius, "Center": bounds.Center}}},
		RawDataBinding: []any{bounds},
	}
	stage := stages.Stage{Entities: []stages.EntityDescription{{Scale: matrix.Vec3One(), Position: matrix.Vec3{100, 0, 0}, Children: []stages.EntityDescription{section}}}}
	e := stage.Load(host).EntitiesById["section"]
	host.OnFrameEnd.Execute()
	if _, cached := host.MeshCache().FindMesh("distant"); cached || e.ShaderData() != nil {
		t.Fatal("distant drawing resolved at load")
	}
	host.PrimaryCamera().SetPosition(matrix.Vec3{120, 0, 0})
	host.OnFrameEnd.Execute()
	if _, cached := host.MeshCache().FindMesh("distant"); !cached || e.ShaderData() == nil {
		t.Fatal("near section was not loaded")
	}
	for _, tc := range []struct {
		x       matrix.Float
		visible bool
	}{{120.5, true}, {123, false}, {119, true}} {
		host.PrimaryCamera().SetPosition(matrix.Vec3{tc.x, 0, 0})
		host.OnFrameEnd.Execute()
		if e.ShaderData().IsInView() != tc.visible {
			t.Fatal("wrong range or hysteresis", tc)
		}
	}
	if len(e.NamedData("ShaderData")) != 1 {
		t.Fatal("duplicate drawing on reentry")
	}
	e.OnDestroy.Execute()
	if !host.OnFrameEnd.IsEmpty() {
		t.Fatal("spatial queue survived owner")
	}
}
