//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/textures"
)

type referenceFixture struct {
	surfaceGPU
	parts  []charts.Placement
	meshes []*skySurface
	layout charts.Layout
	pixels []byte
}

// A small upward triangle faces a square one unit above it. The sun
// illuminates only the square, clearing the triangle even at its edges.
func newReferenceFixture(t *testing.T) *referenceFixture {
	t.Helper()
	f := &referenceFixture{
		parts: []charts.Placement{
			{Positions: []matrix.Vec3{{-.25, -.25, 0}, {.25, -.25, 0}, {0, .25, 0}}, Indices: []uint32{0, 1, 2}},
			{Positions: []matrix.Vec3{{1, 1, 1}, {-1, -1, 1}, {1, -1, 1}, {-1, 1, 1}}, Indices: []uint32{1, 3, 0, 1, 0, 2}},
		},
		pixels: make([]byte, chartWidth*chartHeight*8),
	}
	l, err := charts.BuildCompact(f.parts, chartWidth, chartHeight, 4)
	if err != nil {
		t.Fatal(err)
	}
	f.layout = l
	for _, c := range l.Charts {
		f.stats.Sites += c.Width * c.Height
	}
	f.settings = SurfaceGISettings{Mode: SurfaceGILookup, ChartCheck: SurfaceChartReference, Directions: 1024}
	f.reference = &SurfaceSources{count: 1}
	f.reference.values[0] = incident.Source{Kind: incident.DirectionalSource, Direction: matrix.Vec3{4, 0, 3}, Radiance: matrix.Vec3One().Scale(math.Pi / .6)}
	f.scene = &surfaceSnapshotGI{}
	white := newRayImage(1, 1, []byte{255, 255, 255, 255})
	for i, p := range f.parts {
		m := &skySurface{points: p.Positions, indices: p.Indices, rayUV: make([]matrix.Vec2, len(p.Positions)), chartSource: make([]Vertex, len(p.Positions))}
		mat := surfaceMaterial{base: white, orm: white, tint: matrix.Vec3One()}
		if i == 1 {
			// Only the second texel is white. A missing UV halves the
			// encoded base before decoding to linear.
			mat.base = newRayImage(2, 1, []byte{0, 0, 0, 255, 255, 255, 255, 255})
			mat.metal = .5
		}
		for j, v := range p.Positions {
			m.rayUV[j] = matrix.Vec2{.75, .5}
			// The receiver is black. Incident light must not include its BRDF.
			if i == 1 {
				r := float32(v[0]+1) * .5
				m.chartSource[j].Color = matrix.Color{r, 1 - r, 0, 1}
			}
		}
		f.meshes = append(f.meshes, m)
		f.scene.objects = append(f.scene.objects, surfacePlacement{mesh: m, material: mat})
	}
	return f
}

func (f *referenceFixture) fill() error {
	return f.fillReference(f.parts, f.meshes, f.layout, f.pixels)
}

func TestSurfaceChartReference(t *testing.T) {
	f := newReferenceFixture(t)
	r, d := f.layout.Charts[0], f.layout.Charts[1]
	if r.Width != 3 || r.Height != 3 || d.Width != 9 || d.Height != 9 {
		t.Fatal("unexpected reference chart dimensions")
	}
	check := func(lit bool) {
		t.Helper()
		if err := f.fill(); err != nil {
			t.Fatal(err)
		}
		if f.stats.Orders != 1 || f.stats.Lights != f.reference.count {
			t.Fatalf("incorrect reference stats %+v", f.stats)
		}
		// Direct support on the triangle is three centers along the
		// base, one at its center and one at its tip. No dilation.
		for i := range chartWidth * chartHeight {
			x, y := i%chartWidth, i/chartWidth
			receiver := y == r.Y && x >= r.X && x < r.X+3 || x == r.X+1 && y > r.Y && y < r.Y+3
			donor := x >= d.X && x < d.X+9 && y >= d.Y && y < d.Y+9
			word := binary.LittleEndian.Uint64(f.pixels[i*8:])
			if !receiver && !donor {
				if word != 0 {
					t.Fatalf("unsupported texel (%d,%d) = %x", x, y, word)
				}
				continue
			}
			if word>>48 != 0x3c00 || (!lit || donor) && word<<16 != 0 {
				t.Fatalf("bad validity or unexpected bounce at (%d,%d) = %x", x, y, word)
			}
			if lit && receiver {
				v := textures.BakedPixel("rgba16f", f.pixels[i*8:])
				if !(v[0] > 0 && v[1] > 0 && v[2] == 0) {
					t.Fatalf("lost original paint at (%d,%d) = %v", x, y, v)
				}
				if x == r.X && v[0] >= v[1] || x == r.X+2 && v[0] <= v[1] {
					t.Fatalf("paint gradient reversed or missing at (%d,%d) = %v", x, y, v)
				}
				if x == r.X+1 && y == r.Y+1 {
					// Centered square form factor, half red/green by
					// symmetry, .96 dielectric and .5 metal factors.
					want := 4 * math.Atan(1/math.Sqrt2) / (math.Pi * math.Sqrt2) * .5 * .96 * .5
					for _, c := range v[:2] {
						if math.Abs(float64(c)-want) > .01 {
							t.Fatalf("center %v, expected %.5f in red and green", v, want)
						}
					}
				}
			}
		}
	}
	check(true)
	original := bytes.Clone(f.pixels)
	for _, m := range f.meshes {
		m.chartVertices = make([]gpuVertex, len(m.chartSource))
		copyGPUVertices(m.chartVertices, m.chartSource)
		m.chartSource = nil
	}
	// A reused destination might contain light and validity from an old layout.
	for i := range f.pixels {
		f.pixels[i] = 0xff
	}
	check(true)
	if !bytes.Equal(f.pixels, original) {
		t.Fatal("packed vertices changed the reference atlas")
	}
	f.reference.count = 0
	check(false)
}

func TestSurfaceChartReferenceEmissionOnly(t *testing.T) {
	f := newReferenceFixture(t)
	f.reference.count = 0
	mat := &f.scene.objects[1].material
	// The donor's original paint has no blue. Its outgoing emission
	// comes from the second texel and is independent of paint and metal.
	mat.emission = newRayImage(2, 1, []byte{255, 0, 0, 255, 0, 0, 128, 255})
	mat.strength = 2
	if err := f.fill(); err != nil {
		t.Fatal(err)
	}
	if f.stats.Orders != 1 || f.stats.Lights != 0 {
		t.Fatalf("unexpected emission-only stats %+v", f.stats)
	}
	r := f.layout.Charts[0]
	center := f.pixels[8*((r.Y+1)*chartWidth+r.X+1):]
	got := textures.BakedPixel("rgba16f", center)
	linear := math.Pow((128.0/255+.055)/1.055, 2.4)
	want := 2 * linear * 4 * math.Atan(1/math.Sqrt2) / (math.Pi * math.Sqrt2)
	if got[0] != 0 || got[1] != 0 || !(math.Abs(float64(got[2])-want) < .01) || got[3] != 1 {
		t.Fatalf("emission-only center %v, expected %.5f blue", got, want)
	}
	mat.strength = 0
	if err := f.fill(); err != nil {
		t.Fatal(err)
	}
	if got := textures.BakedPixel("rgba16f", center); got != [4]float32{0, 0, 0, 1} {
		t.Fatalf("extinguished emission retained at center %v", got)
	}
}

func TestSurfaceChartReferenceRejectsInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*referenceFixture)
	}{
		{"missing sources", func(f *referenceFixture) { f.reference = nil }},
		{"source failure", func(f *referenceFixture) { f.reference.failure = "overflow" }},
		{"negative source count", func(f *referenceFixture) { f.reference.count = -1 }},
		{"source count overflow", func(f *referenceFixture) { f.reference.count = MaxLocalLights + 1 }},
		{"invalid light", func(f *referenceFixture) { f.reference.values[0].Direction = matrix.Vec3{} }},
		{"missing scene", func(f *referenceFixture) { f.scene = nil }},
		{"missing placement", func(f *referenceFixture) { f.scene.objects = f.scene.objects[:1] }},
		{"missing mesh", func(f *referenceFixture) { f.meshes[1] = nil }},
		{"short output", func(f *referenceFixture) { f.pixels = f.pixels[:len(f.pixels)-1] }},
		{"bad index", func(f *referenceFixture) { f.parts[1].Indices[2] = 4 }},
		{"missing chart", func(f *referenceFixture) { f.layout.FaceChart = nil }},
		{"missing UV", func(f *referenceFixture) { f.meshes[1].rayUV = nil }},
		{"missing paint", func(f *referenceFixture) { f.meshes[1].chartSource = nil }},
		{"missing base", func(f *referenceFixture) { f.scene.objects[1].material.base = nil }},
		{"missing ORM", func(f *referenceFixture) { f.scene.objects[1].material.orm = nil }},
		{"missing active emission", func(f *referenceFixture) { f.scene.objects[1].material.strength = 1 }},
		{"too few samples", func(f *referenceFixture) { f.settings.Directions = 1 }},
		{"too many samples", func(f *referenceFixture) { f.settings.Directions = 65537 }},
		{"ray budget", func(f *referenceFixture) { f.settings.Directions = 65536; f.reference.count = MaxLocalLights }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReferenceFixture(t)
			tc.change(f)
			if err := f.fill(); err == nil || f.stats.Orders != 0 {
				t.Fatal("accepted invalid reference")
			}
		})
	}
}
