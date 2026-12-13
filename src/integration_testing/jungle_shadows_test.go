//go:build debug && editor

package integration_testing

import (
	"image"
	"image/color"
	"testing"
	"time"

	"kaijuengine.com/rendering"
)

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
