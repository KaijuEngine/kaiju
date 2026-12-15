package rendering

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestRaycastSurface(t *testing.T) {
	mesh := NewMesh("steps", []Vertex{
		{Position: matrix.Vec3{-1, -1, 0}}, {Position: matrix.Vec3{1, -1, 0}}, {Position: matrix.Vec3{-1, 1, 0}},
		{Position: matrix.Vec3{-1, -1, 1}}, {Position: matrix.Vec3{1, -1, 1}}, {Position: matrix.Vec3{-1, 1, 1}},
	}, []uint32{0, 1, 2, 5, 4, 3})
	ray := geometry.Ray{Origin: matrix.Vec3{-.5, 0, 4}, Direction: matrix.Vec3Forward()}
	p, tri, ok := mesh.RaycastSurface(ray, 4)
	if !ok || !matrix.Vec3Approx(p, matrix.Vec3{-.5, 0, 1}) || tri[0][2] != 1 {
		t.Fatalf("expected nearest backface, got %v %v %v", p, tri, ok)
	}
	if _, _, hit := mesh.RaycastSurface(ray, 2); hit {
		t.Error("hit outside ray length")
	}
	ray.Origin[0] = .5
	if _, _, hit := mesh.RaycastSurface(ray, 4); hit {
		t.Error("bounds hit counted as surface")
	}
}
