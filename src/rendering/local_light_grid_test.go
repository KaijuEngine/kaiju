// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Read only the serialized words, matching the GPU's projection, depth
// mapping and lookup. This independently tests both passes of the builder.
func gridTestCell(g *LocalLightGrid, u *GlobalShaderData, pos matrix.Vec3) []uint32 {
	h := g.Words
	eye := matrix.Mat4MultiplyVec4(u.View, pos.AsVec4WithW(1))
	clip := matrix.Mat4MultiplyVec4(u.Projection, eye)
	x := uint32(matrix.Clamp((clip[0]/clip[3]+1)*.5*matrix.Float(h[2]), 0, matrix.Float(h[2]-1)))
	y := uint32(matrix.Clamp((clip[1]/clip[3]+1)*.5*matrix.Float(h[3]), 0, matrix.Float(h[3]-1)))
	d := -eye[2]
	if u.CameraPosition[3] == 0 {
		d = matrix.Log2(d)
	}
	z := uint32(matrix.Clamp(float32(d)*math.Float32frombits(h[5])+math.Float32frombits(h[6]), 0, float32(h[4]-1)))
	at := h[1] + 2*(x+h[2]*(y+h[3]*z))
	return h[h[at] : h[at]+h[at+1]]
}

func gridTestLights(n int) LightsForRender {
	dev := &GPUDevice{}
	templates := [2]Light{NewLight(dev, nil, nil, LightTypePoint), NewLight(dev, nil, nil, LightTypeSpot)}
	lights := LightsForRender{Lights: make([]Light, n)}
	for i := range lights.Lights {
		l := &lights.Lights[i]
		*l = templates[i%2]
		l.SetStableID(uint64(i + 1))
		l.SetPosition(matrix.Vec3{matrix.Float(i%32)*.375 - 5.8, matrix.Float((i/32)%16)*.375 - 2.8, -8})
		l.SetAmbient(matrix.Vec3{})
		l.SetDirection(matrix.Vec3{0, 0, -1})
		l.SetOuterCutoff([]float32{.4, .9}[i/2%2])
		l.SetRange(.88)
	}
	return lights
}

func gridTestCamera(ortho bool) *cameras.StandardCamera {
	makeCamera := cameras.NewStandardCamera
	if ortho {
		makeCamera = cameras.NewStandardCameraOrthographic
	}
	cam := makeCamera(16, 8, 16, 8, matrix.Vec3Zero())
	cam.SetPositionAndLookAt(matrix.Vec3{}, matrix.Vec3{0, 0, -1})
	cam.SetFOV(90)
	cam.SetNearPlane(.125)
	cam.SetFarPlane(64)
	return cam
}

func TestLocalLightGridLayoutAndCapacity(t *testing.T) {
	if localLightLayout.size != 28*4 {
		t.Fatal("packed light record no longer matches shader stride")
	}
	cam := gridTestCamera(false)
	u := globalShaderDataForCamera(cam, nil, LightsForRender{}, 0, matrix.Vec2{16, 8})
	var grid LocalLightGrid
	for _, n := range []int{0, 1, 4, 5, 20, 21, 512, 4096, 4, 0} {
		lights := gridTestLights(n)
		grid.Build(&u, cam, lights)
		h := grid.Words
		if int(h[0]) != n || len(grid.Sources) != n || (h[1] == 0) != (n <= 4) ||
			int(h[7]) != len(h) || len(h)%4 != 0 {
			t.Fatalf("wrong header for %d lights: %v", n, h[:16])
		}
		for i := range n {
			rec := h[16+i*28 : 16+(i+1)*28]
			l := &lights.Lights[i]
			if rec[0] != floatWord(l.position[0]) || rec[3] != math.Float32bits(l.intensity) || rec[23] != uint32(l.Type()) ||
				rec[24] != ^uint32(0) || rec[25] != math.Float32bits(l.EffectiveRange()) || rec[26] != uint32(i) || rec[27] != 0 {
				t.Fatalf("record %d disagrees with source or retains stale shadow data: %v", i, rec)
			}
			if h[1] != 0 && !slices.Contains(gridTestCell(&grid, &u, l.position.Add(matrix.Vec3{0, 0, -.25})), uint32(i)) {
				t.Fatalf("visible lamp %d of %d missing from its own cell", i, n)
			}
			rec[27] = 101 // ensure the next build clears appended shadow references
		}
		if n > 4 {
			before := uint32(16+28*n) + 2*h[2]*h[3]*h[4]
			for at := h[1]; at < h[1]+2*h[2]*h[3]*h[4]; at += 2 {
				if h[at] != before {
					t.Fatal("cell range overlaps or leaves a gap")
				}
				before += h[at+1]
				cell := h[h[at]:before]
				for j, id := range cell {
					if id >= h[0] || j > 0 && cell[j-1] >= id {
						t.Fatal("out-of-range or duplicate light")
					}
				}
			}
			if before > h[7] || h[7]-before > 3 {
				t.Fatal("cell indices overrun or underfill the packet")
			}
		}
	}
}

func TestLocalLightGridConservativeCoverage(t *testing.T) {
	lights := gridTestLights(512)
	lights.Lights[0].SetPosition(matrix.Vec3{0, 0, .1})     // eye-crossing sphere
	lights.Lights[1].SetClusterRange(0)                     // unbounded, even outside the spotlight cone
	lights.Lights[2].SetPosition(matrix.Vec3{-8.25, 0, -4}) // off-screen center
	lights.Lights[3].SetPosition(matrix.Vec3{0, 0, -120})   // outside far plane
	lights.Lights[4].SetPosition(matrix.Vec3{0, 0, -64.1})  // straddles far plane
	var grid LocalLightGrid
	for _, ortho := range []bool{false, true} {
		cam := gridTestCamera(ortho)
		u := globalShaderDataForCamera(cam, nil, LightsForRender{}, 0, matrix.Vec2{16, 8})
		u.Projection[8] += .0005
		u.Projection[9] -= .0005
		grid.Build(&u, cam, lights)
		if len(grid.Sources) != 511 || slices.Contains(grid.Sources, 3) {
			t.Fatalf("ortho=%v: wrong lights culled, count=%d", ortho, len(grid.Sources))
		}
		check := func(point matrix.Vec3) {
			t.Helper()
			cell := gridTestCell(&grid, &u, point)
			for i, l := range lights.Lights {
				delta := point.Subtract(l.position)
				if r := matrix.Float(l.EffectiveRange()); r > 0 {
					if delta.LengthSquared() > r*r || (l.Type() == LightTypeSpot && delta.Dot(l.direction) < matrix.Float(l.outerCutoff)*delta.Length()) {
						continue
					}
				}
				got := false
				for _, id := range cell {
					if grid.Sources[id] == i {
						got = true
						break
					}
				}
				if !got {
					t.Fatalf("ortho=%v: source %d missing at %v", ortho, i, point)
				}
			}
		}
		check(matrix.Vec3{0, 0, -.125})
		check(matrix.Vec3{-7.9, 0, -4})
		check(matrix.Vec3{0, 0, -64})
		for x := -12; x <= 12; x++ {
			for y := -6; y <= 6; y++ {
				for _, z := range []matrix.Float{-7.9, -8, -8.25, -8.75} {
					check(matrix.Vec3{matrix.Float(x) * .5, matrix.Float(y) * .5, z})
				}
			}
		}
	}
}

func TestLocalLightGridLegacyViews(t *testing.T) {
	cam := gridTestCamera(false)
	lights := gridTestLights(64)
	lights.Lights[59] = NewLight(&GPUDevice{}, nil, nil, LightTypeDirectional)
	lights.Lights[10] = Light{}
	var left, right LocalLightGrid
	cam.SetPositionAndLookAt(matrix.Vec3{-6, -3, 0}, matrix.Vec3{-6, -3, -8})
	subset := left.Legacy(cam, lights)
	u := globalShaderDataForCamera(cam, nil, subset, 0, matrix.Vec2{16, 8})
	left.Build(&u, cam, lights)
	cam.SetPositionAndLookAt(matrix.Vec3{6, -3, 0}, matrix.Vec3{6, -3, -8})
	right.Legacy(cam, lights)
	if left.LegacySlots[59] != 0 || right.LegacySlots[59] != 0 || left.Words[8] != 1 ||
		left.LegacySlots[0] != 1 || left.LegacySlots[31] != -1 || right.LegacySlots[31] != 1 || right.LegacySlots[0] != -1 ||
		left.LegacySlots[10] != -1 || left.Words[0] != 62 {
		t.Fatalf("unexpected view selections %v / %v, local count %d", left.LegacySlots, right.LegacySlots, left.Words[0])
	}
	u.LightInfos[1].FarPlane = -7
	left.SyncLegacy(&u)
	for i, source := range left.Sources {
		if (math.Float32frombits(left.Record(i)[22]) < 0) != (source == 0) || int(left.Record(i)[26]) != source {
			t.Fatalf("ray marker on the wrong light %d", source)
		}
	}
}

func TestLocalLightGridVisibleShadows(t *testing.T) {
	cam := gridTestCamera(false)
	lights := gridTestLights(3)
	lights.Lights[0] = NewLight(&GPUDevice{}, nil, nil, LightTypeDirectional)
	lights.Lights[0].SetCastsShadows(true)
	spot := &lights.Lights[1]
	spot.SetCastsShadows(true)
	var grid LocalLightGrid
	subset := grid.Legacy(cam, lights)
	u := globalShaderDataForCamera(cam, nil, subset, 0, matrix.Vec2{16, 8})
	grid.Build(&u, cam, lights)
	u.LightInfos[grid.LegacySlots[1]].FarPlane = -10
	grid.SyncLegacy(&u)
	if !grid.hasShadowCaster {
		t.Fatal("visible ray-selected spot lost its raster fallback")
	}
	spot.SetPosition(matrix.Vec3{0, 0, -120})
	grid.Build(&u, cam, lights)
	if grid.hasShadowCaster || !slices.Equal(grid.Sources, []int{2}) {
		t.Fatal("a sun and an offscreen spot triggered local caster tracking")
	}
	lights.Lights[2].SetCastsShadows(true)
	grid.Build(&u, cam, lights)
	if !grid.hasShadowCaster {
		t.Fatal("visible point light did not trigger caster tracking")
	}
	grid.Build(&u, cam, LightsForRender{})
	if grid.hasShadowCaster {
		t.Fatal("empty view retained local shadow state")
	}
}

func TestLocalLightGridDenseFallback(t *testing.T) {
	lights := gridTestLights(localGridMaxIndices/localGridCells + 3)
	for i := 1; i < len(lights.Lights); i++ {
		lights.Lights[i].SetClusterRange(0)
	}
	cam := gridTestCamera(false)
	u := globalShaderDataForCamera(cam, nil, LightsForRender{}, 0, matrix.Vec2{16, 8})
	var grid LocalLightGrid
	grid.Build(&u, cam, lights)
	if int(grid.Words[0]) != len(lights.Lights) || grid.Words[1] != 0 || len(grid.Words) != 16+len(lights.Lights)*28 {
		t.Fatal("dense fallback truncated a visible light or allocated an oversized table")
	}
}

func TestLocalLightGridNoWarmAllocations(t *testing.T) {
	cam := gridTestCamera(false)
	u := globalShaderDataForCamera(cam, nil, LightsForRender{}, 0, matrix.Vec2{16, 8})
	lights := gridTestLights(512)
	var grid LocalLightGrid
	if allocs := testing.AllocsPerRun(25, func() {
		grid.Legacy(cam, lights)
		grid.Build(&u, cam, lights)
		grid.SyncLegacy(&u)
	}); allocs != 0 {
		t.Fatalf("%v allocations per frame", allocs)
	}
}

func TestLocalLightGridCinematicVFXBindings(t *testing.T) {
	for _, name := range []string{"vfx_cinematic_transparent", "vfx_cinematic_additive", "vfx_cinematic_distortion"} {
		raw, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/shaders/" + name + ".shader")
		if err != nil {
			t.Fatal(err)
		}
		var shader ShaderData
		if err := json.Unmarshal(raw, &shader); err != nil {
			t.Fatal(err)
		}
		compiled := shader.Compile()
		if compiled.layoutError != nil {
			t.Fatal(compiled.layoutError)
		}
		// Ranking in the vertex stage and detailed scattering in the
		// fragment stage share one view-owned grid. Never bind it per sprite.
		stages := vc.ShaderStageVertexBit | vc.ShaderStageFragmentBit
		if name == "vfx_cinematic_distortion" {
			stages = vc.ShaderStageVertexBit // distortion only shares the vertex stage
		}
		found := 0
		for _, b := range compiled.ToDescriptorSetLayoutStructure().Types {
			if b.Binding == localLightBinding && b.Set == 0 && b.Type == vc.DescriptorTypeStorageBuffer &&
				b.Count == 1 && b.Flags == stages {
				found++
			}
		}
		if found != 1 || len(compiled.DrawBuffers()) != 0 {
			t.Fatalf("%s needs one shared grid and no sprite-owned buffers", name)
		}
	}
}

func BenchmarkLocalLightGrid(b *testing.B) {
	cam := gridTestCamera(false)
	u := globalShaderDataForCamera(cam, nil, LightsForRender{}, 0, matrix.Vec2{16, 8})
	for _, tc := range []struct {
		name string
		n    int
	}{{"empty", 0}, {"four", 4}, {"five", 5}, {"512", 512}, {"4096", 4096}} {
		b.Run(tc.name, func(b *testing.B) {
			lights := gridTestLights(tc.n)
			var grid LocalLightGrid
			grid.Legacy(cam, lights)
			grid.Build(&u, cam, lights)
			b.ReportAllocs()
			for b.Loop() {
				grid.Legacy(cam, lights)
				grid.Build(&u, cam, lights)
			}
			b.ReportMetric(float64(len(grid.Words)*4), "bytes/upload")
			if table := int(grid.Words[1]); table != 0 {
				var longest, total uint32
				for i := range localGridCells {
					count := grid.Words[table+2*i+1]
					longest = max(longest, count)
					total += count
				}
				b.ReportMetric(float64(longest), "max-lights/cell")
				b.ReportMetric(float64(total)/localGridCells, "lights/cell")
			}
		})
	}
}
