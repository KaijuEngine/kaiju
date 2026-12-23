package surface

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

func TestPack(t *testing.T) {
	s := Surface{count: 1, pixels: make([]byte, 4)}
	v := gi.Sample{Direct: matrix.Vec3{.1, .2, .3}, Indirect: matrix.Vec3{.4, .3, .01}}
	for mode, want := range []matrix.Vec3{v.Direct.Add(v.Indirect), v.Direct, v.Indirect} {
		if err := s.Pack([]gi.Sample{v}, Mode(mode)); err != nil {
			t.Fatal(err)
		}
		step := math.Ldexp(1, int(s.pixels[3])-128) / 255
		for c, x := range want {
			if math.Abs(float64(x)-float64(s.pixels[c])*step) > .501*step {
				t.Fatalf("bad %d channel %d", mode, c)
			}
		}
	}
	if err := s.Pack([]gi.Sample{{}}, Combined); err != nil || s.pixels[0]|s.pixels[1]|s.pixels[2] != 0 {
		t.Fatal("blackout retained light")
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), -1} {
		v.Direct[0] = matrix.Float(bad)
		if s.Pack([]gi.Sample{v}, Direct) == nil {
			t.Fatal("accepted invalid light")
		}
	}
	if s.Pack(nil, Direct) == nil || s.Pack([]gi.Sample{v}, 99) == nil {
		t.Fatal("accepted invalid request")
	}
}
