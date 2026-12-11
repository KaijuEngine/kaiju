package paint

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestNESShadowCacheSharesIdenticalStyle(t *testing.T) {
	var cache EffectCache
	s := []Shadow{{X: 4, Color: matrix.ColorRed()}}
	a, err := cache.Shadows(s, 1, 1, matrix.Vec4{}, false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := cache.Shadows(s, 1, 1, matrix.Vec4{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("identical shadow styles rasterized twice")
	}
	s[0].Color = matrix.ColorBlue()
	c, err := cache.Shadows(s, 1, 1, matrix.Vec4{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if c == a || a.NRGBAAt(4, 0).R != 255 {
		t.Fatal("style mutation corrupted another cached raster")
	}
}
