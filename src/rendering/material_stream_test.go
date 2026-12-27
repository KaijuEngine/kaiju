// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"image/color"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/rendering/textures"
)

func TestRasterImageReserve(t *testing.T) {
	makeImage := func(key string, epoch, size uint64) *Texture {
		return &Texture{Key: key, stream: &streamedImage{lastUsed: epoch, bytes: size}}
	}
	old := makeImage("a", 1, 2)
	b := makeImage("b", 2, 3)
	c := makeImage("c", 2, 3)
	large := makeImage("d", 3, 10)
	unknown := makeImage("e", 4, 0)
	for _, test := range []struct {
		budget uint64
		want   []*Texture
	}{
		{0, []*Texture{unknown, large, b, c, old}},
		{5, []*Texture{unknown, large, c}},
		{6, []*Texture{unknown, large, old}},
		{10, []*Texture{unknown, b, c, old}},
		{18, []*Texture{unknown}},
	} {
		for _, idle := range [][]*Texture{{c, old, b, large, unknown}, {unknown, b, large, old, c}} {
			if got := rasterEvictions(idle, test.budget); !slices.Equal(got, test.want) {
				t.Fatalf("reserve %d: got %v, want %v", test.budget, got, test.want)
			}
		}
	}
}

func TestRasterImageReserveKeepsVisibleAndPinned(t *testing.T) {
	g := &GPUDevice{residentImages: make(map[*Texture]*streamedImage)}
	cache := NewTextureCache(g, nil)
	if g.rasterReserve.Load() != 0 {
		t.Fatal("unexpected default reserve")
	}
	cache.SetRasterImageReserve(5)
	visible, pinned, hidden := &Texture{}, &Texture{}, &Texture{}
	for _, tex := range []*Texture{visible, pinned, hidden} {
		tex.stream = &streamedImage{bytes: 5, raster: new(Texture), generation: 1}
		g.residentImages[tex] = tex.stream
	}
	pinned.stream.pinned = true
	g.releaseRasterImages(map[*Texture]bool{visible: true})
	if len(g.residentImages) != 3 || visible.stream.lastUsed == 0 || hidden.stream.lastUsed != 0 {
		t.Fatal("charged visible or pinned image against reserve")
	}
	got, err := g.rasterImage(hidden, false)
	if err != nil || got == nil || got != hidden.stream.raster || hidden.stream.generation != 1 {
		t.Fatal("unexpected reupload of retained image")
	}
}

func TestStreamedImagePreservesOffscreenDonor(t *testing.T) {
	pixels := make([]color.RGBA, 256*256)
	for i := range pixels {
		pixels[i] = color.RGBA{uint8(i), uint8(i >> 8), 255, 255}
	}
	data := testPNG(t, pixels, 256, 256)
	db := &countingTextureDatabase{files: map[string][]byte{"a.png": data, "b.png": data}}
	for _, enabled := range []bool{false, true} {
		g := &GPUDevice{}
		g.surfaceInputs.Store(enabled)
		cache := NewTextureCache(g, db)
		cache.StreamRigidMaterialImages()
		tex, err := cache.materialTexture("a.png", textures.TextureFilterLinear)
		if err != nil {
			t.Fatal(err)
		}
		if tex.stream == nil {
			t.Fatal("no deferred upload")
		}
		want, _ := g.rayTextureInputs(tex.pendingData, tex.Width, tex.Height)
		tex.DelayedCreate(g)
		alias, err := cache.materialTexture("b.png", textures.TextureFilterLinear)
		if err != nil || alias != tex {
			t.Fatal("lost image identity")
		}
		if tex.pendingData != nil || tex.IsValid() || tex.stream.raster != nil {
			t.Fatal("retained full image before raster demand")
		}
		if (tex.rayImage != nil) != enabled || !reflect.DeepEqual(want, tex.rayImage) {
			t.Fatal("offscreen donor mismatch")
		}
		before := tex.rayImage
		delete(db.files, "a.png")
		if _, err = g.rasterImage(tex, false); err == nil || tex.stream.raster != nil || before != tex.rayImage {
			t.Fatal("failed restore changed donor or published a texture")
		}
		db.files["a.png"] = data
	}
}
