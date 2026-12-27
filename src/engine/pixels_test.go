package engine

import (
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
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

func TestProjectPixelScaleFromWindowAssets(t *testing.T) {
	db := assets.NewMockDB(map[string][]byte{})
	host := &Host{assetDatabase: db}
	host.SetPixelsPerUnit(64)
	if err := host.loadProjectPixelScale(); err != nil || host.PixelsPerUnit() != 64 {
		t.Fatal("missing setting must preserve configured scale", err)
	}
	db.AddFile(textures.ProjectPPUKey, []byte("48"))
	if err := host.loadProjectPixelScale(); err != nil || host.PixelsPerUnit() != 48 {
		t.Fatal("project scale unavailable after opening window assets", err)
	}
	for _, bad := range []string{"0", "-1", "broken"} {
		db.AddFile(textures.ProjectPPUKey, []byte(bad))
		if err := host.loadProjectPixelScale(); err == nil || host.PixelsPerUnit() != 48 {
			t.Errorf("bad setting %q must fail before changing the scale", bad)
		}
	}
}
