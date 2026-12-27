package engine_entity_data_physics

import (
	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"testing"
)

func TestTerrainMeshSurfaceHits(t *testing.T) {
	mesh := kaiju_mesh.KaijuMesh{Name: "ground"}
	for i, c := range []matrix.Color{{1, 0, 0, 0}, {0, 1, 0, 0}, {0.2, 0, 0, 0}} {
		x := matrix.Float(i * 4)
		for _, p := range []matrix.Vec3{{x - 1, 0, -1}, {x, 0, 1}, {x + 1, 0, -1}} {
			mesh.Indexes = append(mesh.Indexes, uint32(len(mesh.Verts)))
			mesh.Verts = append(mesh.Verts, rendering.Vertex{Position: p, Color: c})
		}
	}
	raw, err := mesh.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	host := engine.NewHost("surface", nil, assets.NewMockDB(map[string][]byte{"ground": raw}))
	p := host.Physics()
	p.Start()
	t.Cleanup(p.Destroy)
	e := engine.NewEntity(host.WorkGroup())
	Box3DBodyEntityData{Shape: ShapeMesh, AssetKey: "ground", MeshSurfaces: "R:11:0.7:0.1:0.5,G:21:0.1:0.2", Friction: .6}.Init(e, host)
	for i, id := range []uint64{11, 21, 0} {
		hit := box3d.WorldCastRayClosest(p.World(), box3d.Pos{X: float32(i * 4), Y: 1}, box3d.Vec3{Y: -2}, box3d.DefaultQueryFilter())
		if !hit.Hit || hit.UserMaterialId != id {
			t.Fatalf("expected surface %d, got %+v", id, hit)
		}
		index := (i + 1) % 3
		material := box3d.ShapeGetMeshSurfaceMaterial(hit.ShapeId, index)
		if material.Friction != []float32{.7, .1, .6}[i] || material.Restitution != []float32{.1, .2, 0}[i] {
			t.Fatal(material)
		}
	}
	for _, bad := range []string{"R:0:1:0", "R:1:NaN:0", "X:1:0:1", "R:2:1:1,R:3:1:1", "R:1:-1:1", "G:2:1:2"} {
		if _, err := ParseMeshSurfaces(bad); err == nil {
			t.Fatal("invalid mapping accepted", bad)
		}
	}
}
