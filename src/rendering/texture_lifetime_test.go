// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"image/color"
	"runtime"
	"sync/atomic"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/textures"
)

// Exercise the same generation and ownership transitions without requiring a
// live driver. Route release to a counted resource instead of Vulkan.
type textureLifetimeBackend struct{ frameBackend }
type countedTexture struct{ closes atomic.Int32 }

func (r *countedTexture) Close() { r.closes.Add(1) }

func stagedTexture(t *Texture, resource *countedTexture) textureUpload {
	pixels := []byte{1, 2, 3, 255}
	return textureUpload{texture: t, generation: t.uploadGeneration,
		id:    TextureId{native: resource, Width: 1, Height: 1},
		image: newRayImage(1, 1, pixels), mask: rayAlphaMask(1, 1, pixels)}
}

func TestTextureLifetimeReloadAndEviction(t *testing.T) {
	g := &GPUDevice{}
	g.LogicalDevice.backend = &textureLifetimeBackend{}
	const key = "donor.png"
	const filter = textures.TextureFilterLinear
	db := assets.NewMockDB(map[string][]byte{key: testPNG(t, []color.RGBA{{A: 255}}, 1, 1)})
	cache := NewTextureCache(g, db)
	tex := &Texture{Key: key, Filter: filter}
	cache.textures[filter][key] = tex
	first, second, third := &countedTexture{}, &countedTexture{}, &countedTexture{}
	upload := stagedTexture(tex, first)
	if !upload.publish(g) {
		t.Fatal("initial upload rejected")
	}
	mat := &Material{Textures: []*Texture{tex, tex, tex}}
	old, ok := surfaceFactors(mat, &latticeInstance{})
	if !ok || old.base == nil || tex.rayMask == nil {
		t.Fatal("missing initial donor or mask")
	}
	if err := cache.ReloadTexture(key, filter); err != nil {
		t.Fatal(err)
	}
	if _, ok := surfaceFactors(mat, &latticeInstance{}); ok || tex.rayMask != nil || tex.IsValid() ||
		tex.cleanup != (runtime.Cleanup{}) || tex.pendingDataSize() != 4 {
		t.Fatal("reload did not withdraw the old binding and CPU tiles")
	}
	if old.base.pixels[0] != 0xff030201 || upload.mask.bits[0] != 1 {
		t.Fatal("replacement mutated an existing snapshot")
	}
	tex.takePendingData()
	next := stagedTexture(tex, second)
	if !next.publish(g) || tex.contentRevision != 2 || tex.rayImage == old.base {
		t.Fatal("new upload did not replace donor identity")
	}
	cache.ForceRemoveTexture(key, filter)
	cache.ForceRemoveTexture(key, filter)
	if tex.IsValid() || tex.rayImage != nil || tex.rayMask != nil || tex.cleanup != (runtime.Cleanup{}) || len(cache.pendingFree) != 2 {
		t.Fatal("eviction retained a handle or duplicated a release")
	}
	current := &Texture{Key: key, Filter: filter}
	cache.textures[filter][key] = current
	final := stagedTexture(current, third)
	final.publish(g)
	cache.Destroy()
	cache.Destroy()
	if current.IsValid() || current.rayImage != nil || current.cleanup != (runtime.Cleanup{}) {
		t.Fatal("shutdown kept a live texture")
	}
	runtime.GC()
	for _, r := range []*countedTexture{first, second, third} {
		if n := r.closes.Load(); n != 1 {
			t.Fatalf("resource closed %d times", n)
		}
	}
}

func TestTextureLifetimeBatch(t *testing.T) {
	g := &GPUDevice{}
	g.LogicalDevice.backend = &textureLifetimeBackend{}
	for _, mode := range []string{"publish", "fail", "reload", "evict"} {
		t.Run(mode, func(t *testing.T) {
			tex, resource := &Texture{}, &countedTexture{}
			b := TextureUploadBatch{device: g, uploads: []textureUpload{stagedTexture(tex, resource)}}
			var err error
			switch mode {
			case "fail":
				err = errors.New("submission failed")
			case "reload":
				tex.replacePixels(&textures.TextureData{Width: 2, Height: 2})
			case "evict":
				tex.replacePixels(nil)
			}
			b.finish(err)
			if mode == "publish" {
				if !tex.IsValid() || tex.contentRevision != 1 || tex.rayImage == nil || tex.rayMask == nil || resource.closes.Load() != 0 {
					t.Fatal("successful transfer failed to publish")
				}
				releaseTexture(tex.replacePixels(nil))
			} else if tex.IsValid() || tex.contentRevision != 0 || tex.rayImage != nil || tex.rayMask != nil {
				t.Fatal("failed or superseded upload became visible")
			}
			if mode == "reload" && (tex.Width != 2 || tex.pendingData == nil) {
				t.Fatal("an old completion displaced the new request")
			}
			if resource.closes.Load() != 1 || len(b.uploads) != 0 {
				t.Fatal("batch did not release its retired image exactly once")
			}
		})
	}
}

func TestTextureLifetimeInvalidUpload(t *testing.T) {
	g, tex := &GPUDevice{}, &Texture{TextureId: TextureId{Width: 2, Height: 2}}
	g.surfaceInputs.Store(true)
	d := textures.TextureData{InputType: textures.FileFormatKTX, InternalFormat: textures.TextureInputTypeRgba8,
		Width: 1, Height: 1, Mem: make([]byte, 16)}
	if err := g.SetupTexture(tex, &d); err == nil || tex.IsValid() || tex.rayImage != nil || tex.contentRevision != 0 {
		t.Fatal("malformed upload supplied a donor")
	}
}
