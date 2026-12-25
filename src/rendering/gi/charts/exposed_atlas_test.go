// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestExposedAtlasGuards(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	plate := Placement{[]matrix.Vec3{{-.5, -.5, 0}, {.5, -.5, 0}, {0, .5, 0}}, []uint32{0, 1, 2}}
	parts := []Placement{plate, exteriorBox()}
	build := func() PieceAtlas {
		l, err := BuildCompact(parts, 512, 256, 4)
		if err != nil {
			t.Fatal(err)
		}
		a, err := BuildExposedPieceAtlas(parts, l)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := build()
	if len(a.volumes) != 1 || a.ExteriorBytes() == 0 || a.Rects[a.Regions.Roots[0]] != (PieceRect{}) {
		t.Fatal("missing burial")
	}
	for _, q := range a.Queries {
		if q.Face == 0 {
			t.Fatal("buried sample")
		}
	}
	eye := matrix.Vec3{0, 0, 3}
	near := [4]matrix.Vec3{{-1, -1, 2}, {1, -1, 2}, {1, 1, 2}, {-1, 1, 2}}
	if !a.ExteriorSafe(eye, near, []matrix.Vec3{{-2, 0, 0}, {2, 0, 0}}) || a.ExteriorSafe(matrix.Vec3{}, near, nil) {
		t.Fatal("eye guard")
	}
	for _, lamp := range []matrix.Vec3{{}, {0, 0, 1}, {2, matrix.Float(math.NaN()), 0}} {
		if a.ExteriorSafe(eye, near, []matrix.Vec3{{0, 2, 0}, lamp}) {
			t.Fatal("source guard", lamp)
		}
	}
	near[1] = matrix.Vec3{0, 0, -2}
	if a.ExteriorSafe(eye, near, nil) {
		t.Fatal("near pyramid crosses solid")
	}
	// The fixed 10 µm lift crosses this shell even though the polygon
	// itself is strictly inside. The full query set must survive.
	for i := range plate.Positions {
		plate.Positions[i][2] = 1 - 5e-6
	}
	if b := build(); b.ExteriorBytes() != 0 || b.Rects[b.Regions.Roots[0]] == (PieceRect{}) {
		t.Fatal("lifted polygon removed")
	}
	for i := range plate.Positions {
		plate.Positions[i][2] = 0
	}
	parts[1].Indices = parts[1].Indices[:30]
	if b := build(); b.ExteriorBytes() != 0 || b.Rects[b.Regions.Roots[0]] == (PieceRect{}) {
		t.Fatal("open solid")
	}
}

func TestExposedAtlasPublic(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			full, err := BuildPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			a, err := BuildExposedPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(full.Regions.Roots, a.Regions.Roots) || !slices.Equal(full.Regions.Nodes, a.Regions.Nodes) ||
				!slices.Equal(full.Regions.Faces, a.Regions.Faces) || !slices.Equal(full.Regions.Anchors, a.Regions.Anchors) ||
				!slices.Equal(full.Axes, a.Axes) || a.DepthExhausted != full.DepthExhausted || a.Unrepresented != 0 {
				t.Fatal("changed partition or ownership")
			}
			var dropped, area, i, j int
			for k, r := range full.Rects {
				s := a.Rects[k]
				missing := s == (PieceRect{})
				if missing {
					dropped++
				} else if r.W != s.W || r.H != s.H || r.U != s.U || r.V != s.V {
					t.Fatal("changed patch", k)
				}
				area += s.W * s.H
				for i < len(full.Taps) {
					tx, ty := int(full.Taps[i])%full.Width-r.X, int(full.Taps[i])/full.Width-r.Y
					if tx < 0 || ty < 0 || tx >= r.W || ty >= r.H {
						break
					}
					if !missing {
						if j >= len(a.Queries) || a.Queries[j] != full.Queries[i] || int(a.Taps[j]) != (s.Y+ty)*a.Width+s.X+tx {
							t.Fatal("retained tap changed", k, i, j)
						}
						j++
					}
					i++
				}
			}
			want := 0
			if name == "nocturne" {
				want = 45006 + 12917
			}
			if i != len(full.Taps) || j != len(a.Taps) || dropped != want {
				t.Fatal("wrong coverage", i, j, dropped)
			}
			for tick := 10; tick <= 372; tick++ {
				v := visibleTourView(name, tick)
				lamp, _ := visibleLamp(name, tick)
				var corners [4]matrix.Vec3
				for k := range corners {
					x := (float64(k%2) - .5) * float64(v.width) / v.focal
					y := (float64(k/2) - .5) * float64(v.height) / v.focal
					p := v.origin.Add(v.forward.Add(v.right.Scale(x)).Add(v.down.Scale(y)).Scale(v.near))
					corners[k] = matrix.NewVec3(p[0], p[1], p[2])
				}
				if !a.ExteriorSafe(matrix.NewVec3(v.origin[0], v.origin[1], v.origin[2]), corners, []matrix.Vec3{lamp.Position}) {
					t.Fatal("unsafe tour", tick)
				}
			}
			t.Logf("leaves=%d removed=%d taps=%d->%d area=%d %dx%d RGBA16F=%d B query+tap capacity=%d B fallback=%d guard=%d volumes %d B; 363 exterior poses", len(a.Rects), dropped, i, j, area, a.Width, a.Height, 8*a.Width*a.Height, 12*cap(a.Queries)+4*cap(a.Taps), a.Fallback, len(a.volumes), a.ExteriorBytes())
		})
	}
}
