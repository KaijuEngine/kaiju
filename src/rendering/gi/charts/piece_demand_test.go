// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPieceDemandClampedSupport(t *testing.T) {
	lo, hi := cacheUV{-1, -1}, cacheUV{17, 19}
	r := PieceRect{W: 3, H: 5, U: 3, V: 5}
	b := demandSupport(lo, hi, r, 0, 4)
	if b[0] > -8 || b[1] >= 8*8 || b[2] <= 4*8 || b[3] < 19*8 {
		t.Fatal("lost clamped or bilinear support", b)
	}
	b = demandSupport(lo, hi, PieceRect{W: 1, H: 1}, 0, 0)
	if b[0] > -8 || b[1] > -8 || b[2] < 17*8 || b[3] < 19*8 {
		t.Fatal("constant leaf narrowed to anchor", b)
	}
}

func TestPieceDemandCutAndReturn(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{
		{[]matrix.Vec3{{-4, -1, -2}, {4, -1, -2}, {0, 1, -2}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.375, -2, -3}, {.375, 2, -3}, {.375, 0, -1}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	a, err := BuildPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	d, err := a.BuildDemand(parts)
	if err != nil || d == nil || d.Bytes() < 9*len(a.Taps) {
		t.Fatal("invalid bounds", err)
	}
	proj := matrix.Mat4Identity()
	proj.Perspective(matrix.Deg2Rad(60), 1, .05, 40)
	view := matrix.Mat4Identity()
	initial := slices.Clone(d.Mask(view, proj))
	if !slices.Contains(initial, true) || !slices.Contains(initial, false) {
		t.Fatal("partial face not culled")
	}
	for _, shift := range []matrix.Float{0, -2, 1.5, 0} {
		view[12] = shift
		mask := d.Mask(view, proj)
		if shift == 0 && !slices.Equal(mask, initial) {
			t.Fatal("stale return")
		}
		// The public triangle extends beyond both sides. Sample on both
		// sides of a finite divider and across the screen boundary.
		for i := -180; i <= 180; i++ {
			x := matrix.Float(i) / 50
			if matrix.Abs((x+shift)*proj[0]) > 2 {
				continue
			}
			point := matrix.Vec3{x, -.85, -2}
			key := a.owner(0, point, nil)
			if key == cacheUnknown {
				continue
			}
			rect := a.Rects[key]
			delta := point.Subtract(a.Axes[0].Origin)
			u := min(max(delta.Dot(a.Axes[0].U)-matrix.Float(rect.U), 0), matrix.Float(rect.W-1))
			v := min(max(delta.Dot(a.Axes[0].V)-matrix.Float(rect.V), 0), matrix.Float(rect.H-1))
			for y := int(v); y <= int(math.Ceil(float64(v))); y++ {
				for x := int(u); x <= int(math.Ceil(float64(u))); x++ {
					row := slices.Index(a.Taps, uint32((rect.Y+y)*a.Width+rect.X+x))
					if row < 0 || !mask[row] {
						t.Fatal("missing support", point, shift, row)
					}
				}
			}
		}
	}
	view[14] = 10
	if slices.Contains(d.Mask(view, proj), true) {
		t.Fatal("behind-eye receiver")
	}
	proj[8] = matrix.Float(math.NaN())
	if d.Mask(view, proj) != nil {
		t.Fatal("invalid camera must gather all")
	}
	a.Taps[0] = ^uint32(0)
	if _, err := a.BuildDemand(parts); err == nil {
		t.Fatal("invalid row accepted")
	}
}
