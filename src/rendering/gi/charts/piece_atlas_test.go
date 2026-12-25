// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPieceAtlasDivider(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.375, -1, -1}, {.375, 1, -1}, {.375, 0, 2}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{0, 0, 3}, {.125, 0, 3}, {0, .125, 3}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	a, err := BuildPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	key := func(x matrix.Float) uint32 { return a.owner(0, matrix.Vec3{x, .13, 0}, nil) }
	lo, hi := key(.35), key(.4)
	if lo == hi || lo == cacheUnknown || hi == cacheUnknown || key(.375) != cacheUnknown || a.Unrepresented != 0 {
		t.Fatal("missing divider", lo, hi)
	}
	small := a.Rects[a.Regions.Roots[2]]
	if small.W != 1 || small.H != 1 {
		t.Fatal("oversampled small piece", small)
	}
	used := map[uint32]bool{}
	for i, q := range a.Queries {
		f := parts[q.Face].Positions
		p := f[0].Add(f[1].Subtract(f[0]).Scale(q.U)).Add(f[2].Subtract(f[0]).Scale(q.V))
		r := a.Rects[a.owner(q.Face, p, nil)]
		tap := a.Taps[i]
		x, y := int(tap)%a.Width, int(tap)/a.Width
		if used[tap] || x < r.X || x >= r.X+r.W || y < r.Y || y >= r.Y+r.H {
			t.Fatal("tap outside private piece", q, r, tap)
		}
		used[tap] = true
	}
	for _, budget := range []int{0, 2, 65536} {
		if _, err := BuildPieceDonors(parts, l, budget); err == nil {
			t.Fatal("invalid donor budget", budget)
		}
	}
	v, err := BuildPieceDonors(parts, l, 63)
	if err != nil || len(v) > 63 {
		t.Fatal(err, len(v))
	}
	seen := [3]bool{}
	for _, q := range v {
		seen[q.Face] = true
	}
	if seen != [3]bool{true, true, true} {
		t.Fatal("dropped small face", seen)
	}
	if w, err := BuildPieceDonors(parts, l, 63); err != nil || !slices.Equal(w, v) {
		t.Fatal("unstable basis", err)
	}
}
