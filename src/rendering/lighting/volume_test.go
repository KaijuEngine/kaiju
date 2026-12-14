package lighting

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSkylightTransmissionAndDirection(t *testing.T) {
	s := SkyPreset("balanced")
	var v Volume
	v.Reset(s.Grid(matrix.Vec3Zero(), 0))
	trace := func() uint32 { return v.Trace(16, 16, 16, 16) }
	if trace()>>24 != 255 {
		t.Fatal("blocked empty sky")
	}
	v.Box(matrix.Vec3{-11, 3, -11}, matrix.Vec3{11, 6, 11}, Opacity(s, true))
	if c := trace() >> 24; c < 182 || c > 185 {
		t.Fatalf("one canopy attenuated repeatedly: %d", c)
	}
	v.Box(matrix.Vec3{-11, 3, -11}, matrix.Vec3{-1, 3, 11}, 255)
	if c := trace() & 255; c <= 128 {
		t.Fatalf("expected moment towards right: %d", c)
	}
	v.Box(matrix.Vec3{-11, 3, -11}, matrix.Vec3{11, 3, 11}, 255)
	if trace()>>24 != 0 {
		t.Fatal("solid roof leaked")
	}
}

func TestSkyBakeScopes(t *testing.T) {
	c := Default()
	p := c.Default
	p.Skylight.Mode = "baked"
	bake := func() *Bake { return BakeVisibility(p.Skylight, matrix.Vec3{}, func(v *Volume) {}) }
	a := bake()
	c = c.With("room", "", p, false).WithBake("room", "", a)
	p.Skylight.Resolution = 16
	b := bake()
	d := c.With("room", "android", p, false).WithBake("room", "android", b)
	if d.BakeFor("room", "windows") != a || d.BakeFor("room", "android") != b || c.BakeFor("room", "android") != a {
		t.Fatal("overlapping or mutated bakes")
	}
	data, _ := json.Marshal(d)
	if _, err := Decode(data); err != nil {
		t.Fatal(err)
	}
	data, _ = json.Marshal(d.WithBake("room", "android", nil))
	if _, err := Decode(data); err == nil {
		t.Fatal("accepted mismatched visibility")
	}
}
