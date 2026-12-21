//go:build windows && amd64

package rendering

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
)

func TestDirectStaticPages(t *testing.T) {
	mesh := NewMesh("paged", testVerts(), []uint32{0, 1})
	models := make([]matrix.Mat4, 65)
	for i := range models {
		models[i] = matrix.Mat4Identity()
		models[i][12] = matrix.Float(i)
	}
	base, err := NewSpatiallyOrderedLOD(mesh, models, geometry.AABB{Extent: matrix.Vec3One()}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	field, err := base.NewPagedBand(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	field.IncludePages(0, 32, false)
	field.IncludeShadowPages(32, 32)
	field.IncludePages(64, 1, true)
	cache := directStatic{field: field, stride: mat4Size}
	p := make([]byte, mat4Size)
	key := directVisibilityKey{}
	check := func(first, last, n int) {
		t.Helper()
		got := cache.placements(key, p)
		if len(got) != n*mat4Size || readMat4(got) != models[first] || readMat4(got[len(got)-mat4Size:]) != models[last] {
			t.Fatalf("expected %d placements between %d and %d, got %d", n, first, last, len(got)/mat4Size)
		}
	}
	check(0, 64, 33)
	key.shadow = true
	check(32, 64, 33)
	key.frustum.Planes[0] = geometry.Plane{Normal: matrix.Vec3{1}, Dot: -60}
	check(59, 64, 6)
	key.twoStrips = true
	key.otherSides[0] = -58
	// Both strips include 59..64. Only 57 and 58 are new.
	check(59, 64, 8)
	plain := directStatic{field: base, stride: mat4Size}
	if got := len(plain.placements(key, p)) / mat4Size; got != 8 {
		t.Fatalf("two strips selected %d plain placements", got)
	}
	key.twoStrips = false
	key.detail = scene_visibility.DetailBand{Eye: matrix.Vec3{64}, PixelScale: 1, MinPixels: 1}
	check(63, 64, 2)
	key.version++
	field.ResetPages()
	field.IncludeShadowPages(64, 1)
	check(64, 64, 1)
	if cache.cpu != nil {
		t.Fatal("paged view allocated a full placement query")
	}
}
