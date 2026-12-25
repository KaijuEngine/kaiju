// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPackedBounds(t *testing.T) {
	c := Chart{X: 0x1234, Y: 0x5678, Width: 2, Height: 3}
	words, err := c.PackedBounds()
	if err != nil || words != [2]uint32{0x56781234, 0x567a1235} {
		t.Fatal(words, err)
	}
	c.X, c.Y = 65534, 65533
	words, err = c.PackedBounds()
	if err != nil || words[1] != 0xffffffff {
		t.Fatal(words, err)
	}
	lo, hi := UnpackBounds(words)
	if a, b := c.Bounds(); lo != a || hi != b {
		t.Fatal(lo, hi)
	}
	for _, x := range []int{-1, 65535, math.MaxInt} {
		c.X = x
		if _, err := c.PackedBounds(); err == nil {
			t.Fatal("accepted out-of-range bounds", c)
		}
	}
}

func TestAddresses(t *testing.T) {
	back := splitQuad()
	back.Indices = []uint32{5, 4, 3, 2, 1, 0}
	parts := []Placement{splitQuad(), back, splitQuad()}
	for _, build := range []func([]Placement, int, int, matrix.Float) (Layout, error){Build, BuildCompact} {
		l, err := build(parts, 16, 16, 3)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Addresses(parts, l, 16, 16)
		if err != nil || len(got) != 18 {
			t.Fatal(got, err)
		}
		for i, a := range got {
			m := parts[i/6]
			if a.Chart != uint32(i/6) || a.Texel != l.Charts[i/6].Texel(m.Positions[m.Indices[i%6]]) {
				t.Fatalf("corner %d: %v", i, a)
			}
		}
	}
}

func TestInvalidAddresses(t *testing.T) {
	for name, corrupt := range map[string]func([]Placement, *Layout){
		"reused":    func(_ []Placement, l *Layout) { l.FaceChart[2] = 0 },
		"swapped":   func(_ []Placement, l *Layout) { l.FaceChart = []uint32{1, 1, 0, 0} },
		"collision": func(_ []Placement, l *Layout) { l.Charts[1] = l.Charts[0] },
		"overflow":  func(_ []Placement, l *Layout) { l.Charts[1].Width = math.MaxInt },
		"absent":    func(_ []Placement, l *Layout) { l.FaceChart[3] = ^uint32(0) },
		"truncated": func(_ []Placement, l *Layout) { l.FaceChart = l.FaceChart[:3] },
		"extra":     func(_ []Placement, l *Layout) { l.FaceChart = append(l.FaceChart, 1) },
		"axis":      func(_ []Placement, l *Layout) { l.Charts[0].axis = -1 },
		"wrongSide": func(_ []Placement, l *Layout) { l.Charts[0].axis += 3 },
		"extent":    func(_ []Placement, l *Layout) { l.Charts[0].Scale[0] *= 2 },
		"nonfinite": func(_ []Placement, l *Layout) { l.Charts[0].Origin[1] = matrix.Float(math.NaN()) },
		"badIndex":  func(p []Placement, _ *Layout) { p[1].Indices[0] = 6 },
		"badDepth":  func(p []Placement, _ *Layout) { p[1].Positions[0][2] = matrix.Float(math.Inf(1)) },
		"trailing":  func(p []Placement, _ *Layout) { p[1].Indices = p[1].Indices[:5] },
		"reversed":  func(p []Placement, _ *Layout) { p[1].Indices[1], p[1].Indices[2] = 2, 1 },
	} {
		t.Run(name, func(t *testing.T) {
			parts := []Placement{splitQuad(), splitQuad()}
			l, err := BuildCompact(parts, 16, 16, 3)
			if err != nil {
				t.Fatal(err)
			}
			corrupt(parts, &l)
			if got, err := Addresses(parts, l, 16, 16); err == nil || got != nil {
				t.Fatal("published invalid stream", got)
			}
		})
	}
}

func TestOffsetCollapse(t *testing.T) {
	// The first narrow face is valid at the origin but collapses after
	// rounding at the far end of the atlas.
	parts := []Placement{{
		Positions: []matrix.Vec3{{0, 0, 0}, {.000001, 0, 0}, {0, 1, 0}, {1, 0, 0}},
		Indices:   []uint32{0, 1, 2, 2, 1, 3},
	}}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Addresses(parts, l, 512, 256); err != nil {
		t.Fatal(err)
	}
	l.Charts[0].X = 500
	if stream, err := Addresses(parts, l, 512, 256); err == nil || stream != nil {
		t.Fatal("accepted collapsed triangle", stream)
	}
}

// Diagnostic only. Compare FP32 against nearest UNORM16 atlas coordinates
// before interpolation. Do not promote a lossy stream to production.
func TestSavedAddresses(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the fixture directory")
	}
	for _, name := range []string{"ceramic", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var scene struct {
				Objects []struct {
					Placement
					Translation matrix.Vec3
				}
			}
			if err = json.Unmarshal(data, &scene); err != nil {
				t.Fatal(err)
			}
			parts := make([]Placement, len(scene.Objects))
			for i, m := range scene.Objects {
				for j, p := range m.Positions {
					m.Positions[j] = p.Add(m.Translation)
				}
				parts[i] = m.Placement
			}
			const w, h = 512, 256
			l, err := BuildCompact(parts, w, h, 4)
			if err != nil {
				t.Fatal(err)
			}
			stream, err := Addresses(parts, l, w, h)
			if err != nil {
				t.Fatal(err)
			}
			var collapsed, reversed int
			var maxError float64
			for i, id := range l.FaceChart {
				var p [3]matrix.Vec2
				for j, a := range stream[3*i : 3*i+3] {
					if a.Chart != id {
						t.Fatal("wrong chart", i, j)
					}
					for k, size := range [2]float64{w, h} {
						q := math.Round(float64(a.Texel[k])*65535/size) * size / 65535
						p[j][k] = matrix.Float(float32(q))
						maxError = max(maxError, math.Abs(float64(p[j][k]-a.Texel[k])))
					}
				}
				u, v := p[1].Subtract(p[0]), p[2].Subtract(p[0])
				area := u[0]*v[1] - u[1]*v[0]
				if area == 0 {
					collapsed++
				} else if (area < 0) != (l.Charts[id].axis >= 3) {
					reversed++
				}
			}
			t.Logf("%d FP32 corners, atlas UNORM16: %d collapsed, %d reversed, %.8g texels max component error",
				len(stream), collapsed, reversed, maxError)
		})
	}
}
