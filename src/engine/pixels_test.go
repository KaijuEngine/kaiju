package engine

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestProjectPixelScale(t *testing.T) {
	a, b := &Host{}, &Host{}
	a.SetPixelsPerUnit(32)
	if b.PixelsPerUnit() != 100 {
		t.Fatal("shared PPU")
	}
	// A non-binary fraction exposes a reciprocal rounded to float32 in F64 builds.
	if size := b.PixelsToWorld(matrix.NewVec2(1, 1)); size != matrix.NewVec2(0.01, 0.01) {
		t.Fatalf("one pixel at 100 PPU: got %v", size)
	}
	px := matrix.NewVec2(48, 32)
	if size := a.PixelsToWorld(px); size != matrix.NewVec2(1.5, 1) || a.WorldToPixels(size) != px {
		t.Fatal(size)
	}
}
