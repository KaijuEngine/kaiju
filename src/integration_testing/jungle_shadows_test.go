//go:build debug && editor

package integration_testing

import (
	"image"
	"image/color"
	"testing"
	"time"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestJungleShadowDiagonal(t *testing.T) {
	sun := matrix.Vec3{-.9866, -.1478, -.0690}.Normal()
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())
	cam.SetProperties(22.895193, .1, 1000, 1280, 720)
	cam.SetShadowDistance(128)
	proj := cam.LightFrustumCSMProjections()[0]
	split := matrix.Float(cam.CSMCascadeDistances()[0])
	extent := matrix.Vec3{split / proj[0], split / proj[5], (split - matrix.Float(cam.NearPlane())) / 2}
	page := 2 * extent.Length() * 128 / (4096 - 128 - 4)
	offset := jungleShadowDiagonal(sun, split)
	light := matrix.Mat4LookAt(matrix.Vec3Zero(), sun, matrix.Vec3Up())
	delta := matrix.Mat4MultiplyVec4(light, offset.AsVec4WithW(0))
	if matrix.Abs(delta[0]) <= page || matrix.Abs(delta[1]) <= page ||
		matrix.Abs(delta[2]) > 1e-5 || offset.Length() >= split/8 {
		t.Fatalf("expected both grid axes to move beyond %g without resetting the anchor at %g, got %v", page, split/8, delta)
	}
}

func TestJungleShadowPartialAccounting(t *testing.T) {
	const pages = 32 * 32
	r := jungleSceneReport{
		ShadowMode:  "incremental",
		IdleShadows: rendering.ShadowTotals{Frames: 1, CachedCascades: 3, ShadowPagesReused: 3 * pages},
		PathShadows: rendering.ShadowTotals{
			Frames: 1, CachedCascades: 1, ScrolledCascades: 1, DiagonalCascades: 1, LocalCascades: 1,
			ShadowStaticDispatches: 1, ShadowStripCandidates: 2, ShadowStripVisible: 1,
			ShadowPagesUpdated: 63 + 4, ShadowPagesReused: 3*pages - 67,
		},
	}
	validateJungleShadows(&r)
	r.PathShadows.DiagonalCascades++
	defer func() {
		if recover() == nil {
			t.Fatal("accepted more diagonal updates than scrolls")
		}
	}()
	validateJungleShadows(&r)
}

func TestJungleShadowTimingWindow(t *testing.T) {
	var samples [22]rendering.GPUFrameTiming
	for i := 1; i <= 20; i++ {
		samples[i].Sequence = uint64(i)
		samples[i].Count = 1
		samples[i].Passes[0] = rendering.GPUPassTiming{Name: "opaque", Duration: 24 * time.Millisecond}
	}
	samples[4].Count = 2
	samples[4].Passes[1] = rendering.GPUPassTiming{Name: "light_offscreen", Duration: 3 * time.Millisecond}
	samples[20].Count = 3
	samples[20].Passes[1] = rendering.GPUPassTiming{Name: "light_offscreen_csm1", Duration: 6 * time.Millisecond}
	samples[20].Passes[2] = rendering.GPUPassTiming{Name: "light_offscreen_csm2", Duration: 11 * time.Millisecond}
	samples[21] = samples[20]
	want := jungleShadowTimings{Samples: 20, ActiveSamples: 2, Passes: 3, MeanMS: 1, P95MS: 3, MaxMS: 17}
	if got := summarizeShadowGPU(samples[:]); got != want {
		t.Fatalf("shadow timing %+v, want %+v", got, want)
	}
	if got := summarizeShadowGPU(samples[:1]); got != (jungleShadowTimings{}) {
		t.Fatal("zero sequence counted as a frame")
	}
}

func TestJungleShadowImageIncludesBorders(t *testing.T) {
	r := image.Rect(0, 0, 16, 16)
	full, scroll := image.NewRGBA(r), image.NewRGBA(r)
	scroll.SetRGBA(0, 15, color.RGBA{R: 9, B: 8})
	var diff jungleShadowComparison
	diff.compare(scroll, full)
	if diff.Pixels != 256 || diff.LargeErrors != 1 || diff.MaxError != 9 || diff.RMSE <= 0 {
		t.Fatalf("border mismatch missed: %+v", diff)
	}
}
