package visual2d

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/matrix"
)

func TestFrameTrimAndFlip(t *testing.T) {
	// Logical 64x48 frame, asymmetric trim, off-center pivot. The visible
	// artwork spans [8,40) x [4,20) within the original logical image.
	f := Frame{Source: matrix.Vec4i{16, 8, 32, 16}, Size: matrix.Vec2i{64, 48},
		Trim: matrix.Vec2i{8, 4}, Pivot: matrix.Vec2{32, 28}}
	for _, tc := range []struct {
		x, y   bool
		center matrix.Vec2
		uv     matrix.Vec4
	}{
		{false, false, matrix.Vec2{-.5, 1}, matrix.Vec4{.125, .625, .25, .25}},
		{true, false, matrix.Vec2{.5, 1}, matrix.Vec4{.375, .625, -.25, .25}},
		{false, true, matrix.Vec2{-.5, -1}, matrix.Vec4{.125, .875, .25, -.25}},
		{true, true, matrix.Vec2{.5, -1}, matrix.Vec4{.375, .875, -.25, -.25}},
	} {
		q, err := f.Quad(matrix.Vec2i{128, 64}, 16, tc.x, tc.y)
		if err != nil || q.Center != tc.center || q.Size != (matrix.Vec2{2, 1}) || q.UVs != tc.uv {
			t.Errorf("flip (%v,%v): %+v, %v", tc.x, tc.y, q, err)
		}
	}
}

func TestFrameBounds(t *testing.T) {
	texture := matrix.Vec2i{128, 64}
	f := Frame{Source: matrix.Vec4i{0, 0, 128, 64}, Size: texture, Pivot: matrix.Vec2{64, 32}}
	if q, err := f.Quad(texture, 32, false, false); err != nil || q != (Quad{Size: matrix.Vec2{4, 2}, UVs: matrix.Vec4{0, 0, 1, 1}}) {
		t.Fatalf("full texture: %+v, %v", q, err)
	}
	for _, ppu := range []matrix.Float{0, -1, matrix.NaN(), matrix.Inf(1), matrix.FloatSmallestNonzero} {
		if _, err := f.Quad(texture, ppu, false, false); err == nil {
			t.Errorf("accepted pixels per unit %v", ppu)
		}
	}
	for _, edit := range []func(*Frame){
		func(f *Frame) { f.Source[0] = 1<<31 - 1 },
		func(f *Frame) { f.Source[1] = -1 },
		func(f *Frame) { f.Source[2] = 0 },
		func(f *Frame) { f.Source[3]++ },
		func(f *Frame) { f.Trim[0]++ },
		func(f *Frame) { f.Pivot[1] = matrix.NaN() },
	} {
		bad := f
		edit(&bad)
		if _, err := bad.Quad(texture, 32, false, false); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestGridCellAt(t *testing.T) {
	origin := matrix.Vec2{2, 1}
	for _, tc := range []struct {
		point matrix.Vec2
		want  matrix.Vec2i
	}{
		{origin, matrix.Vec2i{}},
		{matrix.Vec2{1.99, 0}, matrix.Vec2i{-1, -1}},
		{matrix.Vec2{0, -2}, matrix.Vec2i{-1, -1}},
		{matrix.Vec2{4, 7}, matrix.Vec2i{1, 2}},
	} {
		if got, ok := CellAt(tc.point, origin, matrix.Vec2{2, 3}); !ok || got != tc.want {
			t.Errorf("%v: %v, %v", tc.point, got, ok)
		}
	}
	for _, point := range []matrix.Vec2{{1 << 31, 0}, {matrix.NaN(), 1}, {0, matrix.Inf(-1)}} {
		if _, ok := CellAt(point, matrix.Vec2{}, matrix.Vec2{1, 1}); ok {
			t.Errorf("accepted %v", point)
		}
	}
	if _, ok := CellAt(origin, origin, matrix.Vec2{0, 1}); ok {
		t.Error("accepted zero cell width")
	}
}

func TestDocumentBoundary(t *testing.T) {
	for _, kind := range []string{"sprite", "tileset", "anim", "sequence", "atlas", "rig"} {
		var h Header
		if err := json.Unmarshal([]byte(`{"ContentID":"hero","version":1,"kind":"`+kind+`"}`), &h); err != nil {
			t.Fatal(err)
		}
		if err := h.Validate("hero", kind); err != nil {
			t.Fatal(err)
		}
		if h.Validate("other", kind) == nil || h.Validate("hero", "other") == nil {
			t.Error("accepted mismatched ID or extension")
		}
	}
	for _, h := range []Header{{"", "sprite", 1}, {"hero", "sprite", 0}, {"hero", "unknown", 1}, {"hero", "sprite", 2}, {"../img", "sprite", 1}, {"id#child", "sprite", 1}} {
		if h.Validate(h.ContentID, h.Kind) == nil {
			t.Errorf("accepted %+v", h)
		}
	}
}
