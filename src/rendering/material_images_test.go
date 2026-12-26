// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"image/color"
	"kaijuengine.com/rendering/textures"
	"testing"
)

func TestImmutableMaterialImages(t *testing.T) {
	png := func(v uint8) []byte { return testPNG(t, []color.RGBA{{R: v, A: 255}}, 1, 1) }
	a := png(17)
	db := &countingTextureDatabase{files: map[string][]byte{"a.png": a, "b.png": a, "c.png": png(18)}}
	for _, shared := range []bool{false, true} {
		tc := NewTextureCache(nil, db)
		if shared {
			tc.ShareImmutableMaterialImages()
		}
		get := func(id string, f textures.Filter) *Texture {
			tex, err := tc.materialTexture(id, f)
			if err != nil {
				t.Fatal(err)
			}
			return tex
		}
		first := get("a.png", textures.TextureFilterLinear)
		second := get("b.png", textures.TextureFilterLinear)
		if (first == second) != shared {
			t.Fatal("wrong sharing mode")
		}
		if first == get("c.png", textures.TextureFilterLinear) || first == get("b.png", textures.TextureFilterNearest) {
			t.Fatal("shared different pixels or sampler")
		}
		own, err := tc.Texture("b.png", textures.TextureFilterLinear)
		if err != nil || own == first || own.Key != "b.png" {
			t.Fatal("changed ordinary texture lookup")
		}
	}
}
