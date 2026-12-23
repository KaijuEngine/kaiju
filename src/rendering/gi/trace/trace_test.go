package trace

import (
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
	"os"
	"slices"
	"testing"
)

func TestBounds(t *testing.T) {
	for _, s := range [][3]int{{0, 1, 5}, {1, 1, 65537}, {2048, 2048, 65536}, {1, -1, 3}} {
		if Bytes(s[0], s[1], s[2]) != 0 {
			t.Fatal("bad size accepted", s)
		}
	}
	if Run(1, 1, 1, nil) == nil {
		t.Fatal("no driver")
	}
	t.Log(Bytes(320, 200, 36308), Bytes(640, 400, 36308), Bytes(320, 200, 864))
}
func TestSession(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("Vulkan disabled")
	}
	var expired Draw
	c := raster.Camera{Eye: vec{0, 0, 1}, FovY: 50}
	tris := []gi.Triangle{{P: [3]vec{{-5, -5, 0}, {5, -5, 0}, {0, 5, 0}}}}
	l := gi.Lighting{Emission: []vec{{1, 0, 0}}}
	err := Run(17, 13, 1, func(draw Draw) error {
		expired = draw
		base, err := draw(c, tris, l, 0, false)
		if err != nil {
			return err
		}
		base = slices.Clone(base)
		for _, v := range base {
			if v != 0xffba0000 {
				t.Fatalf("emission %x", v)
			}
		}
		tris[0].Albedo[0] = 2
		if _, err = draw(c, tris, l, 0, false); err == nil {
			t.Fatal("amplifying gain")
		}
		tris[0].Albedo[0] = 0
		if _, err = draw(c, tris, gi.Lighting{Points: make([]gi.Light, 33)}, 0, false); err == nil {
			t.Fatal("light cap")
		}
		if _, err = draw(c, tris, gi.Lighting{Sky: vec{-1}}, 0, false); err == nil {
			t.Fatal("negative sky")
		}
		after, err := draw(c, tris, l, 0, false)
		if err != nil || !slices.Equal(base, after) {
			t.Fatal("invalid frame changed output", err)
		}
		tris[0] = gi.Triangle{}
		pix, err := draw(c, tris, l, 0, false)
		if err != nil {
			return err
		}
		for _, v := range pix {
			if v != 0xff000000 {
				t.Fatalf("removed emitter %x", v)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := expired(c, tris, l, 0, false); err == nil {
		t.Fatal("expired mapped storage")
	}
}
