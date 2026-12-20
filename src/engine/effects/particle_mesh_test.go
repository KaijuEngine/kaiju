package effects

import (
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestParticleMeshSourceAndCache(t *testing.T) {
	quad, idx := rendering.MeshQuadData()
	plane, planeIdx := rendering.MeshPlaneData()
	set := kaiju_mesh.KaijuMeshSet{Name: "Pieces", Meshes: []kaiju_mesh.KaijuMesh{
		{Key: "vertical", Verts: quad, Indexes: idx},
		{Key: "flat piece", Verts: plane, Indexes: planeIdx},
	}}
	data, err := set.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{"pieces": data})
	host := engine.NewHost("mesh particles", nil, db)
	*host.MeshCache() = rendering.NewMeshCache(nil, db)
	base := host.MeshCache().Mesh("pieces", quad, idx)
	projected, err := particleMesh(host, "pieces")
	if err != nil || projected == base || projected.Bounds().Extent[2] != 0 {
		t.Fatalf("default mesh must preserve the original cache entry: %v", err)
	}
	ref := kaiju_mesh.MeshRefString("pieces", "flat piece")
	flat, err := particleMesh(host, ref)
	if err != nil || flat == projected || flat.Bounds().Extent[1] != 0 {
		t.Fatalf("expected the selected submesh: %v", err)
	}
	if _, err := particleMesh(host, "pieces#mesh=missing"); err == nil {
		t.Fatal("accepted absent mesh key")
	}
	if err := RefreshParticleMeshes(host, "pieces", []string{"vertical", "flat piece"}); err != nil {
		t.Fatal(err)
	}
	db.RemoveFile("pieces")
	for _, id := range []string{ref, "", "texturable_cube", string(rendering.PrimitiveMeshSphere), string(rendering.PrimitiveMeshCapsule)} {
		first, err := particleMesh(host, id)
		if err != nil {
			t.Fatalf("%q: %v", id, err)
		}
		if again, err := particleMesh(host, id); err != nil || again != first {
			t.Fatalf("failed to reuse %q: %v", id, err)
		}
	}
}

func TestParticleMeshRefreshSubmeshOnly(t *testing.T) {
	verts, indices := rendering.MeshPlaneData()
	set := kaiju_mesh.KaijuMeshSet{Name: "Pieces", Meshes: []kaiju_mesh.KaijuMesh{
		{Key: "flat piece", Verts: verts, Indexes: indices},
	}}
	data, err := set.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{"pieces": data})
	host := engine.NewHost("refresh", nil, db)
	*host.MeshCache() = rendering.NewMeshCache(nil, db)
	ref := kaiju_mesh.MeshRefString("pieces", "flat piece")
	m, err := particleMesh(host, ref)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{"flat piece"}
	if err := RefreshParticleMeshes(host, "pieces", keys); err != nil {
		t.Fatal(err)
	}
	db.RemoveFile("pieces")
	if err := RefreshParticleMeshes(host, "unused", keys); err != nil {
		t.Fatalf("decoded an unused asset: %v", err)
	}
	if err := RefreshParticleMeshes(host, "pieces", keys); err == nil {
		t.Fatal("missed failed reimport of named submesh")
	}
	if live, err := particleMesh(host, ref); err != nil || live != m {
		t.Fatalf("discarded live mesh on failed refresh: %v", err)
	}
}

func TestParticleMeshFitsSpriteBounds(t *testing.T) {
	verts, indices := rendering.MeshQuadData()
	for i := range verts {
		verts[i].Position = verts[i].Position.Scale(10).Add(matrix.Vec3{1, 2, 3})
		verts[i].Normal = matrix.Vec3{}
	}
	if err := prepareParticleMesh(verts, indices); err != nil {
		t.Fatal(err)
	}
	for i, v := range verts {
		if !matrix.ApproxTo(v.Position.Length(), .5, matrix.FloatEpsilon) || v.Normal != (matrix.Vec3{0, 0, 1}) {
			t.Fatalf("vertex %d: position %v normal %v", i, v.Position, v.Normal)
		}
	}
	for _, bad := range [][]uint32{nil, {0, 1}, {0, 1, 4}, {0, 1, 1}} {
		if err := prepareParticleMesh(slices.Clone(verts), bad); err == nil {
			t.Fatalf("accepted malformed geometry %v", bad)
		}
	}
}
