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
	px := matrix.NewVec2(48, 32)
	if size := a.PixelsToWorld(px); size != matrix.NewVec2(1.5, 1) || a.WorldToPixels(size) != px {
		t.Fatal(size)
	}
}
