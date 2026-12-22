package rendering

import (
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/textures"
)

func TestRawPixelsResemblingSVG(t *testing.T) {
	tex, err := NewTextureFromMemory("pixels", []byte("<svg"), 1, 1, textures.TextureFilterLinear)
	if err != nil || tex.Width != 1 || tex.Height != 1 || tex.pendingData.InputType != textures.FileFormatRaw {
		t.Fatal(tex, err)
	}
}

func TestSVGTextureVariantsAndReload(t *testing.T) {
	const id = "opaque-asset-id"
	const filter = textures.TextureFilterLinear
	db := assets.NewMockDB(map[string][]byte{id: []byte(`<svg viewBox="0 0 32 16"><path d="M0 0H32V16H0Z" fill="red" opacity=".5"/></svg>`)})
	cache := NewTextureCache(nil, db)
	base, err := cache.Texture(id, filter)
	if err != nil || base.Width != 32 || base.Height != 16 || !base.ReadPendingDataForTransparency() {
		t.Fatal(base, err)
	}
	large, err := cache.SVG(id, 64, 0, filter)
	if err != nil || large == base || large.Width != 64 || large.Height != 32 {
		t.Fatal(large, err)
	}
	again, err := cache.SVG(id, 64, 0, filter)
	if err != nil || again != large {
		t.Fatal("didn't reuse sized raster", err)
	}
	pixels := large.takePendingData()
	if pixels.Mem[0] != 255 || pixels.Mem[3] < 127 || pixels.Mem[3] > 128 {
		t.Fatalf("alpha applied twice: %v", pixels.Mem[:4])
	}
	pixels.Mem[0] = 0
	decoded, err := cache.TexturePixels(large.Key, filter)
	if err != nil || decoded.Width != 64 || decoded.Mem[0] != 255 {
		t.Fatal("upload mutated cached pixels", err)
	}
	db.AddFile(id, []byte("<svg>"))
	if err := cache.ReloadTexture(id, filter); err == nil || base.Width != 32 || large.Width != 64 {
		t.Fatal("invalid edit replaced valid texture", err)
	}
	cache.RenameTexture(id, "renamed")
	db.AddFile("renamed", []byte(`<svg width="8" height="8"><rect width="8" height="8" fill="blue"/></svg>`))
	if err := cache.ReloadTexture("renamed", filter); err != nil {
		t.Fatal(err)
	}
	if base.Width != 8 || large.Width != 64 || large.Height != 64 || len(cache.pendingTextures) != 2 {
		t.Fatal("reload lost dimensions or duplicated pending uploads")
	}
	for _, tex := range []*Texture{large, base} {
		d, err := cache.TexturePixels(tex.Key, filter)
		if err != nil || d.Mem[2] != 255 || d.Mem[0] != 0 || tex.ReadPendingDataForTransparency() {
			t.Fatal("reload lost texture or transparency state", err)
		}
	}
	cache.ForceRemoveTexture(large.Key, filter)
	if len(cache.svgVariants[filter]) != 0 {
		t.Fatal("evicted variant still indexed")
	}
}
