// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"slices"
	"testing"
)

func checkPack(t *testing.T, input []rect, width, height int) {
	t.Helper()
	got := slices.Clone(input)
	if !pack(got, width, height) {
		t.Fatalf("failed to pack %d charts in %dx%d", len(got), width, height)
	}
	occupied := make([]bool, width*height)
	for i, r := range got {
		if r.w != input[i].w || r.h != input[i].h {
			t.Fatalf("rotated or reordered chart %d: %+v, want %+v", i, r, input[i])
		}
		if r.x < 0 || r.y < 0 || r.x+r.w > width || r.y+r.h > height {
			t.Fatalf("chart %d out of bounds: %+v", i, r)
		}
		for y := r.y; y < r.y+r.h; y++ {
			for x := r.x; x < r.x+r.w; x++ {
				if occupied[y*width+x] {
					t.Fatalf("chart %d overlaps at (%d,%d)", i, x, y)
				}
				occupied[y*width+x] = true
			}
		}
	}
	// Old origins must have no influence on the result.
	again := slices.Clone(input)
	for i := range again {
		again[i].x, again[i].y = math.MaxInt, -1
	}
	if !pack(again, width, height) || !slices.Equal(again, got) {
		t.Fatal("non-deterministic placement")
	}
}

func TestPackDense(t *testing.T) {
	tiles := make([]rect, 512*256/16)
	for i := range tiles {
		tiles[i] = rect{w: 4, h: 4}
	}
	checkPack(t, tiles[:1000], 512, 256)
	checkPack(t, tiles, 512, 256)
	checkPack(t, []rect{{w: maxPackAxis, h: 1}}, maxPackAxis, 1)
	checkPack(t, []rect{{w: 1, h: maxPackAxis}}, 1, maxPackAxis)
	checkPack(t, nil, 1, 1)
}

func TestPackVaried(t *testing.T) {
	// A vertical sweep fills the cavity above the two narrow charts.
	checkPack(t, []rect{{w: 1, h: 1}, {w: 1, h: 2}, {w: 4, h: 3}, {w: 5, h: 1}}, 5, 4)
	var charts []rect
	for i := range 500 {
		charts = append(charts, rect{w: 3 + i*13%26, h: 3 + i*23%21})
	}
	checkPack(t, charts, 512, 256)
}

func TestPackRejectsWithoutMutation(t *testing.T) {
	for _, test := range []struct {
		w, h int
		in   []rect
	}{
		{0, 8, nil}, {1, -1, nil}, {math.MaxInt, 2, nil}, {1, maxPackAxis + 1, nil},
		{2, 2, []rect{{w: 0, h: 1}}}, {2, 2, []rect{{w: 1, h: -1}}},
		{2, 2, []rect{{w: math.MaxInt, h: math.MaxInt}}},
		{4, 3, []rect{{w: 3, h: 4}}}, // would require rotation
		{3, 3, []rect{{w: 3, h: 2}, {w: 3, h: 2}}},
		{4, 4, []rect{{x: 8, y: 7, w: 3, h: 3}, {x: 4, y: 1, w: 2, h: 2}}},
		{512, 512, slices.Repeat([]rect{{w: 1, h: 1}}, maxPackRects+1)},
	} {
		got := slices.Clone(test.in)
		if pack(got, test.w, test.h) || !slices.Equal(got, test.in) {
			t.Fatalf("expected unchanged failure for %d charts in %dx%d", len(got), test.w, test.h)
		}
	}
}

func TestLowestSpan(t *testing.T) {
	// Exhaust small skylines with plateaus, isolated peaks and deep gaps.
	var sky, queue [7]uint16
	for pattern := range 2187 { // 3^7
		v := pattern
		for i := range sky {
			sky[i] = uint16(v % 3)
			v /= 3
		}
		for w := 1; w <= len(sky); w++ {
			wantX, wantY := 0, 3
			for i := 0; i+w <= len(sky); i++ {
				if y := int(slices.Max(sky[i : i+w])); y < wantY {
					wantX, wantY = i, y
				}
			}
			if x, y := lowestSpan(sky[:], queue[:], w); x != wantX || y != wantY {
				t.Fatalf("sky %v width %d got %d,%d want %d,%d", sky, w, x, y, wantX, wantY)
			}
		}
	}
}
