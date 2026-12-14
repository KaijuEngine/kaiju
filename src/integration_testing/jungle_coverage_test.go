//go:build debug && editor && jungleprofile

package integration_testing

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestJungleFootprint(t *testing.T) {
	// A 4 x 2 viewport maps one unit of NDC area to two square pixels.
	for _, tc := range []struct {
		name   string
		tri    [3]matrix.Vec4
		area   matrix.Float
		center bool
	}{
		{"full", [3]matrix.Vec4{{-1, -1, 0, 1}, {1, -1, 0, 1}, {-1, 1, 1, 1}}, 4, true},
		{"perspective", [3]matrix.Vec4{{-1, -1, 0, 1}, {-2, 2, 0, 2}, {4, -4, 4, 4}}, 4, true},
		{"outside", [3]matrix.Vec4{{2, 0, 0, 1}, {3, 0, 0, 1}, {2, 1, 0, 1}}, 0, false},
		{"edge on", [3]matrix.Vec4{{0, 0, 0, 1}, {0, 1, 1, 1}, {0, -1, 1, 1}}, 0, false},
		{"near", [3]matrix.Vec4{{-1, -1, -1, 1}, {1, -1, 1, 1}, {-1, 1, 1, 1}}, 3, true},
		{"far", [3]matrix.Vec4{{-1, -1, 2, 1}, {1, -1, 0, 1}, {-1, 1, 0, 1}}, 3, true},
		{"surrounding", [3]matrix.Vec4{{-4, -4, 0, 1}, {4, -4, 0, 1}, {0, 4, 0, 1}}, 8, true},
		{"thin", [3]matrix.Vec4{{-1, -.25, 0, 1}, {1, -.25, 0, 1}, {0, .25, 0, 1}}, 1, false},
		{"inclusive", [3]matrix.Vec4{{-1, -1, 0, 1}, {-.5, -1, 0, 1}, {-1, 0, 0, 1}}, .5, true},
		{"subpixel hit", [3]matrix.Vec4{{-.875, -.75, 0, 1}, {-.625, -.75, 0, 1}, {-.75, -.25, 0, 1}}, .125, true},
		{"subpixel miss", [3]matrix.Vec4{{-1, -1, 0, 1}, {-.75, -1, 0, 1}, {-1, -.5, 0, 1}}, .125, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			area, center := jungleFootprint(tc.tri, 4, 2)
			if matrix.Abs(area-tc.area) > 1e-5 || center != tc.center {
				t.Fatalf("area %v, center %v, want %v and %v", area, center, tc.area, tc.center)
			}
		})
	}
}

func TestJungleCoverage(t *testing.T) {
	vertices := []rendering.Vertex{
		{Position: matrix.Vec3{0, 0, 0}},
		{Position: matrix.Vec3{.25, 0, 0}},
		{Position: matrix.Vec3{0, .25, 0}},
	}
	models := []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity(), matrix.Mat4Identity()}
	models[1].Translate(matrix.Vec3{.125, .125, 0})
	models[2].Translate(matrix.Vec3{2, 0, 0})
	measure := func(ids []uint32) jungleCoverageStats {
		return jungleCoverage(136, matrix.Mat4Identity(), 4, 4, vertices, []uint32{0, 2, 1}, models, ids)
	}
	if got := measure(nil); got != (jungleCoverageStats{}) {
		t.Fatal(got)
	}
	want := jungleCoverageStats{Sampled: 2, ClippedAway: 1, UnderQuarterPixel: 1, UnderPixel: 1}
	if got := measure([]uint32{1, 2}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// A sorted stream of nearly equal strata should retain the proportions
	// even when the sample count does not divide the input count evenly.
	ids := make([]uint32, 6001)
	for i := range ids {
		ids[i] = uint32(i / 2001)
	}
	got := measure(ids)
	if got != measure(ids) || got.Sampled >= len(ids) ||
		matrix.Abs(3*got.NoCenter-got.Sampled) > 3 || matrix.Abs(3*got.ClippedAway-got.Sampled) > 3 {
		t.Fatalf("unexpected stratified sample %+v", got)
	}
}

func TestJungleCoverageProjection(t *testing.T) {
	const width, height = 16, 8
	var view, projection matrix.Mat4
	view.LookAt(matrix.Vec3{4, -2, 5}, matrix.Vec3{4, -2, 3}, matrix.Vec3Up())
	projection.Perspective(matrix.Deg2Rad(90), 2, .1, 100)
	model := matrix.Mat4Identity()
	model.Translate(matrix.Vec3{4, -2, 3})
	vertices := []rendering.Vertex{
		{Position: matrix.Vec3{-.125, -.125, 0}},
		{Position: matrix.Vec3{.125, -.125, 0}},
		{Position: matrix.Vec3{0, .125, 0}},
	}
	measure := func() jungleCoverageStats {
		vp := matrix.Mat4Multiply(view, projection)
		return jungleCoverage(24, vp, width, height, vertices, []uint32{0, 1, 2}, []matrix.Mat4{model}, []uint32{0})
	}
	// At distance two the triangle spans half a pixel in each dimension.
	// Shifting its origin from a pixel corner to a center changes coverage.
	want := jungleCoverageStats{Sampled: 1, UnderPixel: 1, UnderQuarterPixel: 1, NoCenter: 1}
	if got := measure(); got != want {
		t.Fatalf("no jitter: got %+v, want %+v", got, want)
	}
	projection[8] -= 1.0 / width
	projection[9] += 1.0 / height
	want.NoCenter = 0
	if got := measure(); got != want {
		t.Fatalf("with jitter: got %+v, want %+v", got, want)
	}
	// Check the combined VP against projection * view * model in pbr.vert.
	// Vulkan uses positive viewport height. The projection already flips Y.
	world := matrix.Mat4MultiplyVec4(model, vertices[2].Position.AsVec4())
	clip := matrix.Mat4MultiplyVec4(matrix.Mat4Multiply(view, projection), world)
	screen, ok := matrix.Mat4ToScreenSpace(world.AsVec3(), view, projection, matrix.Vec4{0, 0, width, height})
	if !ok || matrix.Abs(screen[0]-8.5) > 1e-5 || matrix.Abs(screen[1]-3.25) > 1e-5 ||
		matrix.Abs((1+clip[0]/clip[3])*width/2-screen[0]) > 1e-5 ||
		matrix.Abs((1+clip[1]/clip[3])*height/2-screen[1]) > 1e-5 {
		t.Fatalf("unexpected screen coordinates %v from clip %v", screen, clip)
	}
}
