// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

func padTestBlock(lo, hi matrix.Vec3) []Triangle {
	var out []Triangle
	for k := range 3 {
		u, v := (k+1)%3, (k+2)%3
		for side := range 2 {
			var pts [4]matrix.Vec3
			for j, t := range [4][2]int{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
				pick := [2]matrix.Vec3{lo, hi}
				x := t[0]
				if side == 0 {
					x = 1 - x
				}
				pts[j][k], pts[j][u], pts[j][v] = pick[side][k], pick[x][u], pick[t[1]][v]
			}
			for j := 1; j < 3; j++ {
				out = append(out, Triangle{P: [3]matrix.Vec3{pts[0], pts[j], pts[j+1]}})
			}
		}
	}
	return out
}

func TestPaddingSupport(t *testing.T) {
	const eps = 1e-5
	ok := padTestBlock(matrix.Vec3{-3, 0, -3}, matrix.Vec3{.5, 1, 3})
	screen := Triangle{P: [3]matrix.Vec3{{.75, -1, -2}, {.75, 2, 0}, {.75, -1, 2}}}
	for _, tc := range []struct {
		name   string
		faces  []Triangle
		accept bool
	}{
		{"single wall", ok, true},
		{"gap above receiver", padTestBlock(matrix.Vec3{-3, eps, -3}, matrix.Vec3{.5, 1, 3}), false},
		{"thin wall", padTestBlock(matrix.Vec3{-.5, 0, -3}, matrix.Vec3{.5, 1, 3}), false},
		{"corner", padTestBlock(matrix.Vec3{-3, 0, -3}, matrix.Vec3{.5, 1, .5}), false},
		{"foreign partition", append(ok, screen), false},
		{"open mesh", ok[:11], false},
		{"fully buried", padTestBlock(matrix.Vec3{-3, 0, -3}, matrix.Vec3{3, 1, 3}), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x, y, a := paddingNeighbor(tc.faces, -1, paddingSolids(tc.faces, eps), matrix.Vec3{}, matrix.Vec3{1, 0, 0}, matrix.Vec3{0, 0, 1}, matrix.Vec3{0, 1, 0}, eps)
			if a != tc.accept || a && (x != 1 || y != 0) {
				t.Fatalf("wrong candidate %d %d %t", x, y, a)
			}
		})
	}
}

func TestRefinedPadding(t *testing.T) {
	floor := Triangle{P: [3]matrix.Vec3{{-3, 0, -3}, {-3, 0, 7}, {7, 0, -3}}}
	other := Triangle{P: [3]matrix.Vec3{floor.P[2], floor.P[1], {7, 0, 7}}}
	faces := append([]Triangle{floor, other}, padTestBlock(matrix.Vec3{-3, 0, -3}, matrix.Vec3{.5, 1, 3})...)
	levels := make([]uint8, len(faces))
	for i := range levels {
		levels[i] = 2
	}
	levels[0], levels[1] = 10, 10
	plain, err := NewAreaLevels(faces, levels, 8, nil)
	if err != nil || len(plain.padding) > 0 {
		t.Fatalf("area control must remain unchanged: %v", err)
	}
	f, err := NewRefinedLevels(faces, levels, 8, nil)
	if err != nil {
		t.Fatal(err)
	}
	wanted := chartPad{uint16(gi.Index(10, 3, 3)), uint16(gi.Index(10, 3, 4))}
	if !slices.Contains(f.padding, wanted) {
		t.Fatalf("missing extension %v in %v", wanted, f.padding)
	}
	if f.Bytes()-plain.Bytes() != 4*cap(f.padding) {
		t.Fatal("unaccounted padding")
	}
	f.values[wanted.src] = matrix.Vec3One()
	f.resolveChart()
	if f.values[wanted.dst] != matrix.Vec3One() {
		t.Fatal("missing source value")
	}
	v, changed, err := f.Update(nil)
	if err != nil || !changed {
		t.Fatal("blackout update failed", err)
	}
	dark(t, v)
}
