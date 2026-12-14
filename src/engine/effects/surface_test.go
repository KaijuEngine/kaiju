package effects

import (
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/vfx"
)

func TestBakeSurface(t *testing.T) {
	for _, id := range []string{"", "quad", "cube", "plane", "texturable_cube", string(rendering.PrimitiveMeshSphere), string(rendering.PrimitiveMeshCapsule)} {
		points, err := BakeSurface(nil, id)
		if err != nil {
			t.Fatalf("%q: %v", id, err)
		}
		layer := vfx.Sparks("Surface")
		layer.Emission = vfx.Emission{Shape: "surface", Triangles: points, NormalSpeed: 2}
		if _, err = vfx.Compile(vfx.NewEffect("Bake", layer)); err != nil {
			t.Fatalf("%q: %v", id, err)
		}
	}
	if _, err := BakeSurface(nil, "not-a-builtin"); err == nil {
		t.Fatal("project mesh needs a host")
	}
	verts, ids := rendering.MeshPlaneData()
	for _, invalid := range [][]uint32{nil, {0, 1}, {0, 1, 4}, {1, 1, 1}, make([]uint32, 3*(vfx.MaxSurfaceTriangles+1))} {
		if _, err := BakeSurfaceData(verts, invalid); err == nil {
			t.Fatalf("accepted invalid mesh with %d indices", len(invalid))
		}
	}
	verts[0].Position[0] = matrix.NaN()
	if _, err := BakeSurfaceData(verts, ids); err == nil {
		t.Fatal("accepted nonfinite source mesh")
	}
}

func TestBakeProjectSurface(t *testing.T) {
	quad, idx := rendering.MeshQuadData()
	plane, planeIdx := rendering.MeshPlaneData()
	for i := range plane {
		plane[i].Position = plane[i].Position.Scale(3).Add(matrix.Vec3{1, 2, 3})
	}
	set := kaiju_mesh.KaijuMeshSet{Name: "Pieces", Meshes: []kaiju_mesh.KaijuMesh{
		{Key: "vertical", Verts: quad, Indexes: idx},
		{Key: "flat piece", Verts: plane, Indexes: planeIdx},
	}}
	data, err := set.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{"pieces": data})
	host := engine.NewHost("baked emission", nil, db)
	if _, err := BakeSurface(host, "pieces#mesh=missing"); err == nil {
		t.Fatal("accepted absent mesh key")
	}
	points, err := BakeSurface(host, kaiju_mesh.MeshRefString("pieces", "flat piece"))
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != len(planeIdx) {
		t.Fatalf("baked %d positions", len(points))
	}
	for i, id := range planeIdx {
		if points[i] != plane[id].Position {
			t.Fatalf("changed winding, scale or offset at %d", i)
		}
	}
	db.RemoveFile("pieces")
	layer := vfx.Sparks("Surface")
	layer.Emission = vfx.Emission{Shape: "surface", Triangles: points}
	e := vfx.NewEffect("Baked", layer)
	data, err = e.Encode()
	if err != nil {
		t.Fatal(err)
	}
	clear(points)
	restored, plan, err := vfx.DecodePlan(data)
	if err != nil || !slices.Equal(restored.Layers[0].Emission.Triangles, e.Layers[0].Emission.Triangles) {
		t.Fatalf("failed standalone round trip: %v", err)
	}
	p, _ := plan.NewPool(1).Acquire()
	p.Step(10*vfx.Tick, matrix.Vec3{})
	if p.Live(0) == 0 {
		t.Fatal("no births from baked snapshot")
	}
}
