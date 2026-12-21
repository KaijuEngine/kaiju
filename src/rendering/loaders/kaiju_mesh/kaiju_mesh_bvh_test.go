package kaiju_mesh

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestArchiveBVHUpgradesToTriangleQueries(t *testing.T) {
	mesh := KaijuMesh{
		Verts: []rendering.Vertex{
			{Position: matrix.Vec3{0, 0, 0}}, {Position: matrix.Vec3{1, 0, 0}}, {Position: matrix.Vec3{0, 1, 0}},
			{Position: matrix.Vec3{0, 0, 1}}, {Position: matrix.Vec3{1, 0, 1}}, {Position: matrix.Vec3{0, 1, 1}},
		},
		Indexes: []uint32{0, 1, 2, 3, 4, 5, 0, 1, 2},
	}
	mesh.EnsureBVH()
	blob, err := deserializeTriangleBVHBlob(serializeTriangleBVHBlob(mesh.BVH))
	if err != nil {
		t.Fatal(err)
	}
	buf, err := serializeNative(mesh)
	if err != nil {
		t.Fatal(err)
	}
	native, err := deserializeNative(buf)
	if err != nil {
		t.Fatal(err)
	}

	for _, archive := range []*geometry.TriangleBVH{blob, native.BVH} {
		var count func(*geometry.TriangleBVH) int
		count = func(n *geometry.TriangleBVH) int {
			if n == nil {
				return 0
			}
			if n.HasTriangle {
				return 1
			}
			return count(n.Left) + count(n.Right)
		}
		if n := count(archive); n != 3 {
			t.Fatalf("archived %d of 3 triangles", n)
		}
		tree := archive.ToBVH(nil, "mesh")
		ray := geometry.Ray{Origin: matrix.Vec3{.25, .25, 2}, Direction: matrix.Vec3Forward()}
		if id, p, ok := tree.RayIntersect(ray, 1); !ok || id != "mesh" || p[2] != 1 {
			t.Fatalf("nearest: %v %v %v", id, p, ok)
		}
		ray.Origin = matrix.Vec3{.75, .75, 2}
		if _, _, ok := tree.RayIntersect(ray, 2); ok {
			t.Fatal("empty space inside bounds hit a triangle")
		}
	}
	mesh.Indexes[0] = 1000
	if mesh.GenerateBVHArchive() != nil {
		t.Fatal("invalid indices accepted")
	}
}
