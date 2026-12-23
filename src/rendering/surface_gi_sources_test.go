// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Check light conversion and every atlas sample before publication. The empty
// GPUDevice only marks Light instances valid. No driver functions are invoked.
func TestSurfaceSourceChannels(t *testing.T) {
	s := latticeFixture(6)
	top := s.scene.objects[1].mesh
	top.indices = []uint32{0, 2, 1, 3, 1, 2}
	for i := range top.corners {
		top.corners[i].normal[2] = -1
	}
	s.settings = SurfaceGISettings{Mode: SurfaceGILive, Directions: 168, Adaptive: true,
		VertexLattice: true, AreaSampling: true, RefinedSampling: true, CompactDonors: true,
		GuideOpenings: true, Orders: 16, TemporalPropagation: true, DonorCell: .35}
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	g := &GPUDevice{}
	sun := Light{device: g, lightType: LightTypeDirectional, intensity: 2, diffuse: matrix.Vec3{1, 0, 0}, direction: matrix.Vec3{-4, 0, 3}}
	spot := Light{device: g, lightType: LightTypeSpot, intensity: 3, diffuse: matrix.Vec3{0, 0, 1}, position: matrix.Vec3{.5, .5, .5}, direction: matrix.Vec3{0, 0, 1}, constant: 1, cutoff: .9, outerCutoff: .7, clusterRange: .45}
	check := func(name string, clustered bool, want [3]bool, lights ...Light) []uint32 {
		t.Helper()
		if err := s.update(LightsForRender{Lights: lights}, clustered); err != nil {
			t.Fatal(err)
		}
		values := slices.Clone(s.atlas.words[s.atlas.samples:])
		var count [3]int
		for i, v := range values {
			x := math.Float32frombits(v)
			if !(x >= 0 && x < math.MaxFloat32) {
				t.Fatalf("%s invalid %g", name, x)
			}
			if x > 0 {
				count[i%3]++
			}
		}
		t.Log(name, "lit RGB sites", count, "updates", s.stats.Updates, "age", s.stats.FeedbackAge)
		for i, n := range count {
			if (n > 0) != want[i] || s.stats.FeedbackAge != 0 {
				t.Fatal(name, count, s.stats)
			}
		}
		return values
	}
	both := [3]bool{true, false, true}
	day := check("day", false, both, sun, spot)
	sun.position = matrix.Vec3{100, 50, 400}
	if !slices.Equal(day, check("CSM", false, both, sun, spot)) || s.stats.Updates != 1 {
		t.Fatal("CSM")
	}
	check("cluster", true, [3]bool{true}, sun, spot)
	// The API treats any nonpositive cluster radius as unbounded.
	spot.SetClusterRange(-1)
	if !slices.Equal(day, check("unbounded", true, both, sun, spot)) {
		t.Fatal("negative range")
	}
	check("lamp", false, [3]bool{false, false, true}, spot)
	check("dark", false, [3]bool{})
	if !slices.Equal(day, check("restore", false, both, sun, spot)) {
		t.Fatal("restore")
	}
}

func TestWorldSurfaceSourceOverflow(t *testing.T) {
	s := latticeFixture(3)
	s.settings.Mode = SurfaceGILive
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	lamp := Light{device: &GPUDevice{}, lightType: LightTypePoint, position: matrix.Vec3{.5, .5, .5}, constant: 1, intensity: 1, diffuse: matrix.Vec3One()}
	var world SurfaceSources
	for range MaxLocalLights {
		world.Add(&lamp)
	}
	if err := s.updateSources(LightsForRender{}, false, &world, matrix.Vec3{}); err != nil || s.stats.Lights != MaxLocalLights {
		t.Fatal("world capacity", err, s.stats)
	}
	world.Add(&lamp)
	if err := s.updateSources(LightsForRender{}, false, &world, matrix.Vec3{}); err == nil {
		t.Fatal("source list silently truncated")
	}
	if s.stats.Updates != 1 {
		t.Fatal("published incomplete list")
	}
	v := RenderViewFrame{View: newRenderView(RenderViewOptions{}, 0), Enabled: true}
	if v.SetSurfaceSources(&world) {
		t.Fatal("disabled view accepted world")
	}
	v.Options.surfaceGI = s.settings
	if !v.SetSurfaceSources(&world) || v.surfaceSources != &world {
		t.Fatal("missing world sources")
	}
	v.Options.SkyLightOnly = true
	if v.SetSurfaceSources(&world) || v.surfaceSources != nil {
		t.Fatal("sky-only view retained scene lights")
	}
}
