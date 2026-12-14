package effects

import (
	"testing"

	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/vfx"
)

func TestBuiltinTextureBindings(t *testing.T) {
	cache := rendering.NewTextureCache(nil, nil)
	for _, info := range vfx.BuiltinTextures() {
		mask, err := vfx.DecodeTextureMask(info.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, rgba := range []bool{true, false} {
			tex, err := effectTexture(&cache, info.ID, rgba)
			if err != nil {
				t.Fatal(err)
			}
			if again, err := effectTexture(&cache, info.ID, rgba); err != nil || again != tex {
				t.Fatalf("binding not reused for %q", info.ID)
			}
			data, err := cache.TexturePixels(tex.Key, textures.TextureFilterLinear)
			if err != nil || tex.Width != mask.Rect.Dx() || tex.Height != mask.Rect.Dy() ||
				len(data.Mem) != len(mask.Pix)*4 || data.Format != textures.TextureColorFormatRgbaUnorm {
				t.Fatalf("invalid upload for %q, %v", info.ID, err)
			}
			for i, a := range mask.Pix {
				want := a
				if rgba {
					want = 255
				}
				if data.Mem[4*i] != want || data.Mem[4*i+3] != a {
					t.Fatalf("incorrect red/alpha channels for %q at %d", info.ID, i)
				}
			}
		}
	}
}
